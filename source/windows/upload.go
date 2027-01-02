package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type uploadRequest struct {
	ClipPhoto                          bool
	ID, Name, SHA256, Session, BatchID string
	Size                               int64
	WiFiIPv4Known                      bool
	WiFiIPv4                           string
}
type uploadChunk struct {
	ID, Data string
	Offset   int64
}
type uploadJob struct {
	photo                   bool
	id, name, digest, batch string
	size, written           int64
	drop                    *dropJob
	file                    *os.File
	temp                    string
	hash                    hash.Hash
	listener                net.Listener
	tlsConfig               *tls.Config
	trace                   *wifiTrace
	conn                    net.Conn
	cancel                  context.CancelFunc
	last                    time.Time
	started                 time.Time
	lastUI                  time.Time
}

func validID(s string) bool { return len(s) == 32 && hexLower(s) }
func hexLower(s string) bool {
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func uploadName(name string) string {
	name = fileName(name)
	stem := strings.ToUpper(strings.TrimRight(strings.SplitN(name, ".", 2)[0], " "))
	reserved := stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" || stem == "CONIN$" || stem == "CONOUT$"
	for _, prefix := range []string{"COM", "LPT"} {
		for _, n := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
			reserved = reserved || stem == prefix+n
		}
	}
	if reserved {
		name = "_" + name
	}
	return name
}

// Publish a completed file without overwriting an existing file. NTFS supports
// same-directory hard links. Only the private temporary name is written first.
func publishUpload(temp, dir, name string) (string, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" {
		base = "file"
	}
	for i := 0; i < 1000; i++ {
		candidate := name
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		final := filepath.Join(dir, candidate)
		if e := os.Link(temp, final); e == nil {
			return final, nil
		} else if !os.IsExist(e) {
			return "", e
		}
	}
	return "", fmt.Errorf("file exists")
}
func (s *Server) uploadStatusLocked(id string) map[string]string {
	status := "unknown"
	if u := s.upload; u != nil && u.id == id {
		status = "pending"
	} else if v := s.uploadResults[id]; v != "" {
		status = v
	}
	return map[string]string{"ID": id, "Status": status}
}
func (s *Server) uploadReply(u *uploadJob) map[string]string {
	b, _ := json.Marshal(u.drop.offer)
	reply := map[string]string{"ID": u.id, "Status": "ready", "Offer": string(b), "Offset": fmt.Sprint(u.written)}
	if u.drop.offer.Bluetooth {
		reply["ChunkBytes"] = fmt.Sprint(chunkBytes)
	}
	return reply
}
func (s *Server) beginUploadLocked(r uploadRequest) map[string]string {
	fail := func(status string) map[string]string { return map[string]string{"ID": r.ID, "Status": status} }
	if !validID(r.ID) || r.Size < 0 || len(r.SHA256) != 64 || !hexLower(r.SHA256) || len(r.Name) == 0 || len(r.Name) > 600 || s.uploadRoot == "" || s.uploadAddresses == nil {
		return fail("error")
	}
	b := s.radio.info
	if r.BatchID != "" && !validID(r.BatchID) {
		return fail("error")
	}
	if b.UploadVersion != 1 || r.Session == "" || r.Session != b.Session || !s.radio.fresh(time.Now()) {
		return fail("offline")
	}
	if v := s.uploadResults[r.ID]; v != "" {
		return fail(v)
	}
	if u := s.upload; u != nil && u.id == r.ID && u.size == r.Size && u.digest == r.SHA256 && u.name == uploadName(r.Name) {
		return s.uploadReply(u)
	}
	if s.drop != nil || s.upload != nil {
		return fail("busy")
	}
	if e := os.MkdirAll(s.uploadRoot, 0700); e != nil {
		return fail("storage")
	}
	if !receiveSpaceOK(s.uploadRoot, r.Size) {
		return fail("storage")
	}
	f, e := os.CreateTemp(s.uploadRoot, ".nexora-*.partial")
	if e != nil {
		return fail("storage")
	}
	u := &uploadJob{photo: r.ClipPhoto, id: r.ID, name: uploadName(r.Name), digest: r.SHA256, batch: r.BatchID, size: r.Size, file: f, temp: f.Name(), hash: sha256.New(), last: time.Now(), started: time.Now()}
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel = cancel
	if r.WiFiIPv4Known {
		b.WiFiIPv4Known = true
		b.WiFiIPv4 = r.WiFiIPv4
	}
	ips, routes := s.uploadAddresses()
	lanOnly := b.LAN || preferLAN(b, ips, physicalWiFiSource)
	d := s.idleDirect
	reuse := !lanOnly && d != nil && d.valid(b)
	batchWiFi := r.BatchID != "" && b.DirectEnabled && b.DirectSafe
	offer := DropOffer{ID: r.ID, Kind: "upload", Name: u.name, Size: r.Size, SHA256: r.SHA256, Bluetooth: !lanOnly && !reuse && !batchWiFi && r.Size <= smallFileLimit, LANOnly: lanOnly}
	if r.BatchID != "" && s.uploadTraceBatch == r.BatchID && s.uploadBatchTrace != nil {
		u.trace = s.uploadBatchTrace
	} else {
		u.trace = &wifiTrace{start: time.Now()}
	}
	s.uploadTraceBatch, s.uploadBatchTrace, s.trace = r.BatchID, u.trace, u.trace
	u.trace.log(localText("Файл: ") + u.name)
	if offer.Bluetooth {
		u.trace.log(localText("Приём файла · Bluetooth"))
	}
	if !offer.Bluetooth {
		var invite string
		if b.LAN {
			u.tlsConfig, invite, e = makeTransferTLS()
			offer.ReverseOnly = true
		} else {
			var listener net.Listener
			listener, invite, e = makeFileListener(&u.tlsConfig)
			if e == nil {
				u.listener = listener
				offer.Port = listener.Addr().(*net.TCPAddr).Port
			}
		}
		if e != nil {
			cancel()
			f.Close()
			os.Remove(f.Name())
			return fail("network")
		}
		parts := strings.Split(invite, "|")
		offer.Pin, offer.Token = parts[1], parts[2]
		offer.Addresses, offer.WiFiRoutes = ips, routes
		offer.ReverseUpload = true
		u.trace.log(localText("Приём файла · ожидание защищённого Wi-Fi в обоих направлениях"))
		if lanOnly {
			u.trace.log(localText("Общий Wi-Fi · любой размер файла, без подготовки Direct"))
		}
	}
	j := &dropJob{offer: offer, session: b.Session, expires: time.Now().Add(6 * time.Minute), result: make(chan string, 1), directAuth: make(chan struct{}, 1), reverse: make(chan string, 1), progress: make(chan int64, 1)}
	u.drop = j
	j.batch = r.BatchID
	if reuse {
		s.idleDirect = nil
		d.timer.Stop()
		j.reuseStop = d.stop
		j.offer.NativeP2P, j.nativeTried = d.native, d.native
		j.offer.DirectSSID, j.offer.DirectKey, j.offer.DirectLease = d.ssid, d.key, d.lease
		j.offer.WiFiRoutes = ""
		u.trace.log(localText("Повторное использование Wi-Fi Direct · новый TLS и токен"))
	} else {
		s.discardIdleLocked()
	}
	s.drop = j
	s.upload = u
	s.ring()
	s.reportUploadLocked(u, true)
	go s.uploadWatch(ctx, u)
	if !offer.Bluetooth {
		go s.receiveUploadTLS(ctx, u)
	}
	return s.uploadReply(u)
}
func (s *Server) reportUploadLocked(u *uploadJob, force bool) {
	if s.uploadProgress == nil {
		return
	}
	now := time.Now()
	if !force && now.Sub(u.lastUI) < 300*time.Millisecond {
		return
	}
	u.lastUI = now
	channel := "Wi-Fi"
	if u.drop.offer.Bluetooth {
		channel = "Bluetooth"
	}
	if !u.drop.offer.Bluetooth && u.conn == nil {
		s.uploadProgress(localText("Приём · поиск Wi-Fi…"), true)
		return
	}
	s.uploadProgress(fmt.Sprintf(localText("Приём · %s · %d%%"), channel, filePercent(u.written, u.size)), true)
}
func (s *Server) noteUploadResultLocked(id, status string) {
	if s.uploadResults == nil {
		s.uploadResults = make(map[string]string)
	}
	s.uploadResults[id] = status
	s.uploadOrder = append(s.uploadOrder, id)
	if len(s.uploadOrder) > 64 {
		delete(s.uploadResults, s.uploadOrder[0])
		s.uploadOrder = s.uploadOrder[1:]
	}
}
func (s *Server) abortUploadLocked(u *uploadJob, status string) {
	if s.upload != u {
		return
	}
	s.upload = nil
	if s.drop == u.drop {
		s.drop = nil
	}
	u.cancel()
	if u.listener != nil {
		u.listener.Close()
	}
	if u.conn != nil && status != "ok" {
		u.conn.Close()
	}
	u.file.Close()
	os.Remove(u.temp)
	s.noteUploadResultLocked(u.id, status)
	if s.uploadProgress != nil {
		msg := localText("Получено")
		if status != "ok" {
			switch status {
			case "network":
				msg = localText("Wi-Fi · соединение прервано")
			case "timeout":
				msg = localText("Не удалось подключиться вовремя")
			case "cancelled":
				msg = localText("Передача отменена")
			case "storage":
				msg = localText("Не удалось сохранить файл")
			case "integrity":
				msg = localText("Проверка целостности не пройдена")
			default:
				msg = localText("Не удалось принять файл")
			}
		}
		s.uploadProgress(msg, false)
	}
	s.ring()
}
func (s *Server) uploadDoneLocked(u *uploadJob, digest string) string {
	if s.upload != u {
		return "cancelled"
	}
	if digest != u.digest {
		s.abortUploadLocked(u, "integrity")
		return "integrity"
	}
	if e := u.file.Sync(); e != nil {
		s.abortUploadLocked(u, "storage")
		return "storage"
	}
	if e := u.file.Close(); e != nil {
		s.abortUploadLocked(u, "storage")
		return "storage"
	}
	path, e := publishUpload(u.temp, s.uploadRoot, u.name)
	if e != nil {
		s.abortUploadLocked(u, "storage")
		return "storage"
	}
	s.abortUploadLocked(u, "ok")
	if u.photo && s.photoReceived != nil {
		s.photoReceived(path, s.identity.Install)
	}
	if s.uploadNotice != nil {
		s.uploadNotice(filepath.Base(path), path, u.batch)
	}
	return "ok"
}
func (s *Server) uploadWatch(ctx context.Context, u *uploadJob) {
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.mu.Lock()
			if s.upload != u {
				s.mu.Unlock()
				return
			}
			if time.Since(u.last) > 2*time.Minute {
				s.abortUploadLocked(u, "timeout")
				s.mu.Unlock()
				return
			}
			s.mu.Unlock()
		}
	}
}
func (s *Server) uploadChunkLocked(r uploadChunk) map[string]string {
	fail := func(status string) map[string]string { return map[string]string{"ID": r.ID, "Status": status} }
	u := s.upload
	if u == nil || u.id != r.ID || !u.drop.offer.Bluetooth {
		return fail("unknown")
	}
	if len(r.Data) > base64.StdEncoding.EncodedLen(chunkBytes) || r.Offset < 0 {
		return fail("error")
	}
	// URL-safe base64 avoids escaped slashes in Android JSONObject.
	encoding := base64.StdEncoding
	if strings.ContainsAny(r.Data, "-_") {
		encoding = base64.URLEncoding
	}
	b, e := encoding.DecodeString(r.Data)
	if e != nil || len(b) == 0 || len(b) > chunkBytes || r.Offset > u.size || int64(len(b)) > u.size-r.Offset {
		return fail("error")
	}
	if r.Offset == u.written {
		if n, e := u.file.Write(b); e != nil || n != len(b) {
			s.abortUploadLocked(u, "storage")
			return fail("storage")
		}
		u.hash.Write(b)
		u.written += int64(len(b))
	} else if r.Offset > u.written || r.Offset+int64(len(b)) > u.written {
		return fail("offset")
	}
	u.last = time.Now()
	u.drop.expires = u.last.Add(6 * time.Minute)
	s.reportUploadLocked(u, false)
	return map[string]string{"ID": r.ID, "Status": "ok", "Offset": fmt.Sprint(u.written)}
}
func (s *Server) finishBluetoothUploadLocked(id string) map[string]string {
	u := s.upload
	if u == nil || u.id != id {
		return s.uploadStatusLocked(id)
	}
	if !u.drop.offer.Bluetooth || u.written != u.size {
		return map[string]string{"ID": id, "Status": "incomplete"}
	}
	elapsed := time.Since(u.started).Seconds()
	u.trace.log(fmt.Sprintf(localText("Принято по Bluetooth · %.2f МиБ за %.3f с · %.2f МиБ/с"), float64(u.size)/(1<<20), elapsed, float64(u.size)/(1<<20)/max(elapsed, .001)))
	status := s.uploadDoneLocked(u, hex.EncodeToString(u.hash.Sum(nil)))
	u.trace.log(localText("Сохранение: ") + status)
	return map[string]string{"ID": id, "Status": status}
}
func dialUploadReverse(ctx context.Context, addr, routes string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	ip := net.ParseIP(host)
	if err != nil || ip.To4() == nil || !ip.IsPrivate() {
		return nil, fmt.Errorf("non-local upload address")
	}
	d := net.Dialer{Timeout: 2200 * time.Millisecond}
	if source := routeClient(routes, host); source != "" {
		d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(source)}
	} else if localWiFiSource != nil {
		source := localWiFiSource(host)
		if source == "" {
			return nil, fmt.Errorf("no eligible on-link adapter")
		}
		d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(source)}
	}
	return d.DialContext(ctx, "tcp4", addr)
}
func (s *Server) receiveUploadTLS(ctx context.Context, u *uploadJob) {
	connected := make(chan struct{})
	delay := s.directDelay()
	b, _ := s.radioInfo()
	// Give the reverse LAN route several seconds before starting a separate network.
	if !b.MobileOnly {
		delay = max(delay, 7*time.Second)
	}
	if !u.drop.offer.LANOnly && !b.LAN && s.uploadAddresses != nil {
		ips, routes := s.uploadAddresses()
		if s.nearbyDirect(b, ips, routes) {
			delay = 50 * time.Millisecond
			u.trace.log(localText("BLE · телефон рядом, сразу запускаю Direct"))
		} else if warmReady != nil && warmReady() && prewarmRouteReason(b, ips, routes, physicalWiFiSource, localWiFiSource) == "" && directReason(b, true) == "" {
			delay = 50 * time.Millisecond
			u.trace.log(localText("BLE · проверяю заранее подготовленный Wi-Fi Direct"))
		}
	}
	if u.drop.offer.LANOnly {
		delay = 12 * time.Second
	}
	// Only the receiving goroutine owns the stop function after the worker
	// hands it back. A successful file can park the publisher before its ACK.
	extraCtx, extraCancel := context.WithCancel(ctx)
	extraDone := make(chan func(), 1)
	go func() {
		release := u.drop.reuseStop
		if release != nil {
			delay = 8 * time.Second
		}
		select {
		case <-extraCtx.Done():
			extraDone <- release
			return
		case <-connected:
			extraDone <- release
			return
		case <-time.After(delay):
		}
		if release != nil {
			s.mu.Lock()
			if s.upload != u || u.conn != nil {
				s.mu.Unlock()
				extraDone <- release
				return
			}
			u.drop.offer.DirectSSID, u.drop.offer.DirectKey, u.drop.offer.DirectLease = "", "", ""
			u.drop.offer.NativeP2P = false
			s.mu.Unlock()
			release()
			u.trace.log(localText("Сохранённый Direct не ответил · переподключение"))
		}
		if u.drop.offer.LANOnly {
			s.mu.Lock()
			if s.upload == u && u.conn == nil {
				u.trace.log(localText("Локальная сеть не ответила · Direct не запускаю"))
				s.abortUploadLocked(u, "network")
			}
			s.mu.Unlock()
			extraDone <- nil
			return
		}
		var stop func()
		if tryExtra != nil {
			stop = tryExtra(extraCtx, s, u.drop, u.trace.log)
		}
		if stop == nil {
			s.mu.Lock()
			if s.upload == u && u.conn == nil {
				u.drop.offer.Addresses, u.drop.offer.WiFiRoutes = s.uploadAddresses()
				s.ring()
			}
			s.mu.Unlock()
		}
		extraDone <- stop
	}()
	var release func()
	defer func() {
		extraCancel()
		if extraDone != nil {
			release = <-extraDone
		}
		if release != nil {
			release()
		}
	}()

	defer func() {
		s.mu.Lock()
		if s.upload == u {
			s.abortUploadLocked(u, "network")
		}
		s.mu.Unlock()
	}()
	incoming := make(chan net.Conn)
	var gate = make(chan struct{}, 8)
	enqueue := func(c net.Conn) {
		if !authenticateTransfer(ctx, c, u.drop.offer.Token) {
			c.Close()
			return
		}
		select {
		case incoming <- c:
		case <-ctx.Done():
			c.Close()
		case <-connected:
			c.Close()
		}
	}
	go func() {
		if u.listener == nil {
			return
		}
		for {
			c, e := u.listener.Accept()
			if e != nil {
				return
			}
			u.trace.log(localText("Телефон → ПК: TCP подключён"))
			select {
			case gate <- struct{}{}:
				go func() { defer func() { <-gate }(); enqueue(c) }()
			default:
				c.Close()
			}
		}
	}()
	go func() {
		var last string
		var lastAt time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case <-connected:
				return
			case addr := <-u.drop.reverse:
				if addr == last && time.Since(lastAt) < 2*time.Second {
					continue
				}
				last, lastAt = addr, time.Now()
				host, _, e := net.SplitHostPort(addr)
				ip := net.ParseIP(host)
				if e != nil || ip.To4() == nil || !ip.IsPrivate() {
					continue
				}
				dial := s.uploadDial
				if dial == nil {
					dial = dialUploadReverse
					if u.drop.offer.ReverseOnly {
						dial = func(ctx context.Context, addr, routes string) (net.Conn, error) {
							host, _, _ := net.SplitHostPort(addr)
							if lanOnLink == nil {
								return nil, fmt.Errorf("no on-link adapter")
							}
							source := net.ParseIP(lanOnLink(host))
							if source.To4() == nil {
								return nil, fmt.Errorf("no on-link adapter")
							}
							d := net.Dialer{Timeout: 2200 * time.Millisecond, LocalAddr: &net.TCPAddr{IP: source}}
							return d.DialContext(ctx, "tcp4", addr)
						}
					}
				}
				raw, e := dial(ctx, addr, s.currentRoutes(u.drop))
				if e != nil {
					u.trace.log(localText("ПК → телефон: ") + wifiFailure(e))
					continue
				}
				u.trace.log(localText("ПК → телефон: TCP подключён"))
				enqueue(tls.Server(raw, u.tlsConfig))
			}
		}
	}()
	for {
		var c net.Conn
		select {
		case <-ctx.Done():
			return
		case c = <-incoming:
		}
		var e error
		s.mu.Lock()
		if s.upload != u {
			s.mu.Unlock()
			c.Close()
			return
		}
		u.conn = c
		channel := "Wi-Fi"
		usingDirect := u.drop.offer.DirectKey != "" && directMatches(s.radio.info, u.id, u.drop.offer.DirectLease)
		if usingDirect {
			channel = "Wi-Fi Direct"
		}
		if !usingDirect && u.drop.offer.LANOnly {
			channel = localText("общий Wi-Fi")
		}
		u.trace.log(localText("TLS 1.3 · токен принят · ") + channel)
		u.last = time.Now()
		s.reportUploadLocked(u, true)
		if usingDirect {
			select {
			case u.drop.directAuth <- struct{}{}:
			default:
			}
		}
		s.mu.Unlock()
		close(connected)
		transferStart := time.Now()
		if u.listener != nil {
			u.listener.Close()
		}
		defer c.Close()
		c.SetWriteDeadline(time.Now().Add(8 * time.Second))
		if _, e = c.Write([]byte{1}); e != nil {
			return
		}
		buf := make([]byte, 128<<10)
		remain := u.size
		for remain > 0 {
			c.SetReadDeadline(time.Now().Add(35 * time.Second))
			n, e := io.ReadFull(c, buf[:min(int64(len(buf)), remain)])
			if n > 0 {
				if w, we := u.file.Write(buf[:n]); we != nil || w != n {
					return
				}
				u.hash.Write(buf[:n])
				remain -= int64(n)
				s.mu.Lock()
				if s.upload != u {
					s.mu.Unlock()
					return
				}
				u.last = time.Now()
				u.written += int64(n)
				s.reportUploadLocked(u, false)
				u.drop.expires = u.last.Add(6 * time.Minute)
				s.mu.Unlock()
			}
			if e != nil {
				return
			}
		}
		seconds := max(time.Since(transferStart).Seconds(), .001)
		u.trace.log(fmt.Sprintf(localText("Принято по %s · %.2f МиБ за %.3f с · %.2f МиБ/с"), channel, float64(u.size)/(1<<20), seconds, float64(u.size)/(1<<20)/seconds))
		if usingDirect {
			select {
			case release = <-extraDone:
				extraDone = nil
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
				u.trace.log(localText("Direct не подтвердил удержание сети"))
			}
		} else {
			extraCancel()
		}
		s.mu.Lock()
		status := s.uploadDoneLocked(u, hex.EncodeToString(u.hash.Sum(nil)))
		if status == "ok" && release != nil && s.parkDirectLocked(u.drop, release, directIdleLimit) {
			release = nil
			u.trace.log(localText("Wi-Fi Direct сохранён для следующего файла · 30 с после группы"))
		}
		u.trace.log(localText("Сохранение: ") + status)
		s.mu.Unlock()
		c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if status == "ok" {
			c.Write([]byte{1})
		} else {
			c.Write([]byte{0})
		}
		return
	}
}
