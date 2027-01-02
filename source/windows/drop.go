package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

type DropOffer struct {
	ClipPhoto                                          bool `json:",omitempty"`
	LANOnly                                            bool `json:",omitempty"`
	ReverseOnly                                        bool `json:",omitempty"`
	ReverseUpload                                      bool `json:",omitempty"`
	NativeP2P                                          bool
	DirectSSID, DirectKey, DirectLease                 string
	WiFiRoutes                                         string
	Confirm                                            bool
	Bluetooth                                          bool
	ID, Kind, Name, URL, SHA256, Pin, Token, Addresses string
	Text                                               string `json:",omitempty"`
	VideoTime                                          *int64 `json:",omitempty"`
	Size                                               int64
	Port                                               int
}
type dropJob struct {
	batch           string
	fastWarm        bool
	fastUntil       time.Time
	nativeTried     bool
	lastPhoneError  string
	lastDirectState string
	lastUplinkState string
	directAuth      chan struct{}
	reuseStop       func()
	seenOffer       bool
	reverse         chan string
	file            io.ReaderAt
	progress        chan int64
	canBT           bool
	offer           DropOffer
	session         string
	expires         time.Time
	result          chan string
}

func validLink(v string) bool {
	if len(v) > 4096 || strings.IndexFunc(v, unicode.IsControl) >= 0 {
		return false
	}
	u, e := url.Parse(v)
	return e == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}
func (s *Server) dropHeartbeat(b Beacon) map[string]string {
	out := s.radio.heartbeat(b)
	if b.LAN && b.LanTicket != "" {
		// A slow heartbeat is negotiated only after Android has actually
		// received a test datagram through this network's firewall.
		if b.LanProbe {
			s.notifyLAN()
		} else if _, ok := takeLANHint(&b); ok {
			out["LanEvents"] = "1"
		}
	}
	if s.wakeReady && b.WakeLinked && s.wakeAllowed(b.Session) {
		out["WakeReady"] = "1"
		if b.EventRadio {
			out["EventRadio"] = "1"
			s.radio.eventLease = true
		}
	}
	s.quietMode(b, out)
	// Hint only. Replies still require the matching live Android action ID.
	out["ReplyPending"] = "0"
	for _, slot := range s.slots {
		if !slot.claimed && slot.text != "" {
			out["ReplyPending"] = "1"
			break
		}
	}
	if tag := s.proximity.heartbeat(b, time.Now()); tag != "" {
		out["ProximityTag"] = tag
		if s.proximity.powerSaving(time.Now()) {
			out["ProximityLowPower"] = "1"
		}
	}
	if d := s.idleDirect; d != nil {
		if d.valid(b) {
			out["DirectHold"] = d.id
			if d.refreshBatch(b, time.Now()) {
				out["DirectHoldBatch"] = "1"
			}
		} else {
			s.discardIdleLocked()
		}
	}
	if b.DropVersion != 1 {
		return out
	}
	if b.DropAck != "" {
		out["DropAcked"] = b.DropAck
	}
	j := s.drop
	if j == nil || j.session != b.Session || time.Now().After(j.expires) {
		return out
	}
	if (j.offer.Kind == "file" || j.offer.Kind == "upload") && !j.offer.Bluetooth {
		state := directUplinkStatus(b)
		if state != j.lastUplinkState {
			s.trace.log(state)
			j.lastUplinkState = state
		}
	}
	if b.DropErrorID == j.offer.ID && b.DropError != "" && b.DropError != j.lastPhoneError {
		switch b.DropError {
		case "timeout", "eof", "io", "security", "integrity", "cancelled", "other":
			s.trace.log(localText("Телефон: ошибка приёма · ") + b.DropError)
			j.lastPhoneError = b.DropError
		}
	}
	if b.DirectID == j.offer.ID && b.DirectState != j.lastDirectState {
		j.lastDirectState = b.DirectState
		switch b.DirectState {
		case "lost", "protected", "denied", "unavailable", "timeout", "p2pFailed":
			s.trace.log(localText("Телефон: состояние Direct · ") + b.DirectState)
		}
	}
	if j.fastWarm && time.Now().Before(j.fastUntil) && j.offer.DirectKey == "" && !j.offer.Bluetooth {
		out["Preparing"] = "1"
		return out // allow a prepared publisher to be attached before first LAN offer
	}
	if !j.seenOffer && j.offer.Kind == "file" {
		s.trace.log(localText("Команда отправлена в ответ на запрос телефона"))
		j.seenOffer = true
	}
	if b.ReverseID == j.offer.ID && !j.offer.Bluetooth && b.ReversePort > 1023 && b.ReversePort <= 65535 {
		if ip := net.ParseIP(b.ReverseIP); ip.To4() != nil && ip.IsPrivate() && (!b.LAN || b.LANPeer == ip.String()) {
			select {
			case j.reverse <- fmt.Sprintf("%s:%d", ip.String(), b.ReversePort):
			default:
			}
		}
	}
	if b.DropAck == j.offer.ID && j.offer.Kind != "upload" {
		if b.ReuseDirect && b.DropResult == "ok" && b.DirectID == j.offer.ID && b.DirectState == "ready" && j.offer.DirectKey != "" && !j.offer.Bluetooth {
			out["DirectHold"] = j.offer.ID
		}
		select {
		case j.result <- b.DropResult:
		default:
		}
		s.drop = nil
	} else {
		data, _ := json.Marshal(j.offer)
		out["Drop"] = string(data)
	}
	return out
}

const smallFileLimit = 1 << 20

func bluetoothAllowed(n int64, small, large bool) bool {
	if n <= smallFileLimit {
		return small
	}
	return large
}

func (s *Server) beginDrop(offer DropOffer) (*dropJob, error) {
	return s.prepareDrop(offer, nil, false)
}
func (s *Server) prepareDrop(offer DropOffer, file io.ReaderAt, allowBT bool) (*dropJob, error) {
	return s.prepareDropMode(offer, file, allowBT, false)
}
func (s *Server) prepareDropMode(offer DropOffer, file io.ReaderAt, allowBT, fast bool) (*dropJob, error) {
	return s.prepareDropForLAN(offer, file, allowBT, fast, nil)
}
func (s *Server) prepareDropForLAN(offer DropOffer, file io.ReaderAt, allowBT, fast bool, id *Identity) (*dropJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.sameLANLocked(id) {
		return nil, fmt.Errorf("%s", localText("Открой Nexora на телефоне и включи автосвязь"))
	}
	if s.drop != nil {
		return nil, fmt.Errorf("%s", localText("Уже идёт передача"))
	}
	b := s.radio.info
	if b.DropVersion != 1 || b.Session == "" || !s.radio.fresh(time.Now()) {
		return nil, fmt.Errorf("%s", localText("Открой Nexora на телефоне и включи автосвязь"))
	}
	offer.ID = secret(16)
	j := &dropJob{offer: offer, session: b.Session, expires: time.Now().Add(6 * time.Minute), result: make(chan string, 1)}
	j.reverse = make(chan string, 1)
	j.directAuth = make(chan struct{}, 1)
	j.canBT = b.Chunked
	j.file = file
	j.offer.LANOnly = file != nil && (b.LAN || preferLAN(b, offer.Addresses, physicalWiFiSource))
	j.offer.ReverseOnly = file != nil && b.LAN
	if j.offer.ReverseOnly {
		j.offer.Port = 0
	}
	if j.offer.LANOnly {
		s.discardIdleLocked()
		fast = false
	}
	j.offer.Bluetooth = !j.offer.LANOnly && file != nil && allowBT && b.Chunked && (offer.Size <= smallFileLimit || (offer.Addresses == "" && !(b.DirectEnabled && b.DirectSafe)))
	if d := s.idleDirect; d != nil && offer.Kind == "file" && !j.offer.Bluetooth && !j.offer.LANOnly {
		if d.valid(b) {
			s.idleDirect = nil
			d.timer.Stop()
			j.reuseStop = d.stop
			j.offer.NativeP2P = d.native
			j.nativeTried = d.native
			j.offer.DirectSSID, j.offer.DirectKey, j.offer.DirectLease = d.ssid, d.key, d.lease
			j.offer.WiFiRoutes = ""
		} else {
			s.discardIdleLocked()
		}
	}
	if fast && !j.offer.Bluetooth && j.reuseStop == nil && offer.Kind == "file" && directReason(b, true) == "" {
		j.fastWarm = true
		j.fastUntil = time.Now().Add(2200 * time.Millisecond)
	}
	j.progress = make(chan int64, 1)
	s.drop = j
	s.ring()
	return j, nil
}
func (s *Server) finishDrop(j *dropJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.drop == j {
		s.drop = nil
		s.ring()
	}
}
func waitDrop(ctx context.Context, j *dropJob) error {
	select {
	case r := <-j.result:
		if r == "ok" {
			return nil
		}
		return fmt.Errorf("%s", localText("Телефон не принял передачу"))
	case <-ctx.Done():
		return fmt.Errorf("%s", localText("Нет подтверждения от телефона"))
	}
}

// Decode only the bounded local timestamp suffix emitted by our extension.
// Never send this marker to an external site or overwrite an existing hash.
func splitVideoTime(link string) (string, *int64) {
	const marker = "#phonebridge-media-v1="
	i := strings.LastIndex(link, marker)
	if i < 0 || !validLink(link) || !validLink(link[:i]) {
		return link, nil
	}
	value := link[i+len(marker):]
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 0 || n > 604800 || strconv.FormatInt(n, 10) != value {
		return link, nil
	}
	return link[:i], &n
}
func (s *Server) sendLink(parent context.Context, link string) error {
	id := s.lanRequestIdentity()
	if !validLink(link) {
		return fmt.Errorf("%s", localText("Поддерживаются только ссылки HTTP и HTTPS"))
	}
	if e := s.waitLANRadio(parent); e != nil {
		return e
	}
	link, videoTime := splitVideoTime(link)
	j, e := s.prepareDropForLAN(DropOffer{Kind: "link", URL: link, VideoTime: videoTime}, nil, false, false, id)
	if e != nil {
		return e
	}
	defer s.finishDrop(j)
	ctx, cancel := context.WithTimeout(parent, 50*time.Second)
	defer cancel()
	return waitDrop(ctx, j)
}

func filePercent(n, total int64) int {
	if total <= 0 || n >= total {
		return 100
	}
	return min(99, int(100*float64(n)/float64(total)))
}
func hashSource(ctx context.Context, f io.ReaderAt, n int64, report func(string)) (string, error) {
	hash := sha256.New()
	buf := make([]byte, 256<<10)
	last := time.Now()
	for pos := int64(0); pos < n; {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		part := buf[:min(n-pos, int64(len(buf)))]
		if count, e := f.ReadAt(part, pos); e != nil || count != len(part) {
			return "", fmt.Errorf("%s", localText("Не удалось прочитать файл. Проверь, не изменился ли он"))
		}
		hash.Write(part)
		pos += int64(len(part))
		if time.Since(last) > 250*time.Millisecond {
			report(fmt.Sprintf(localText("Подготовка · SHA-256 · %d%%"), filePercent(pos, n)))
			last = time.Now()
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

type progressWriter struct {
	pulse    func()
	channel  string
	w        io.Writer
	n, total int64
	last     time.Time
	started  time.Time
	report   func(string)
}

const wifiWriteTimeout = 8 * time.Second

func (p *progressWriter) Write(b []byte) (int, error) {
	// Limit each blocked write, rather than letting a dead Wi-Fi link stall the
	// whole 100-second transfer deadline. Successful writes refresh the limit.
	if d, ok := p.w.(interface{ SetWriteDeadline(time.Time) error }); ok {
		if e := d.SetWriteDeadline(time.Now().Add(wifiWriteTimeout)); e != nil {
			return 0, e
		}
	}
	n, e := p.w.Write(b)
	p.n += int64(n)
	if time.Since(p.last) > 200*time.Millisecond || p.n == p.total {
		p.last = time.Now()
		if n > 0 && p.pulse != nil {
			p.pulse()
		}
		if p.total > 0 {
			p.report(fmt.Sprintf(localText("Передача… %d%% · %s · %.1f МиБ/с"), filePercent(p.n, p.total), p.channel, float64(p.n)/1048576/time.Since(p.started).Seconds()))
		}
	}
	return n, e
}
func (s *Server) sendFile(parent context.Context, path, ips string, allowBT bool, report func(string)) error {
	return s.sendRoutedFile(parent, path, ips, "", allowBT, false, report)
}
func (s *Server) sendRoutedFile(parent context.Context, path, ips, routes string, smallBT, largeBT bool, report func(string)) error {
	if parent.Err() != nil {
		return parent.Err()
	}
	id := s.lanRequestIdentity()
	tr := &wifiTrace{start: time.Now()}
	s.mu.Lock()
	s.trace = tr
	s.mu.Unlock()
	if ips == "" {
		tr.log(localText("Нет частного IPv4 на ПК"))
	} else {
		tr.log(fmt.Sprintf(localText("Локальных IPv4 на ПК: %d"), strings.Count(ips, ",")+1))
	}
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s", localText("Выбери обычный файл"))
	}
	n := info.Size()
	// Begin reconnecting before reading a large file. No metadata leaves the PC
	// until the original pairing is authenticated and the digest is complete.
	if id.LAN {
		s.mu.Lock()
		if s.sameLANLocked(id) && !s.lanRadioReadyLocked() {
			s.kickLANLocked()
		}
		s.mu.Unlock()
	}
	digest, e := hashSource(parent, f, n, report)
	if e != nil {
		return e
	}
	if after, err := f.Stat(); err != nil || after.Size() != n || !after.ModTime().Equal(info.ModTime()) {
		return fmt.Errorf("%s", localText("Файл изменился во время подготовки"))
	}
	tr.log(localText("Файл прочитан · SHA-256 готов"))
	if s.lanNeedsRecovery() {
		tr.log(localText("Восстановление защищённого канала LAN"))
		report(localText("Восстанавливаю локальную связь с телефоном…"))
	}
	if e := s.waitLANRadio(parent); e != nil {
		return e
	}
	if id.LAN {
		tr.log(localText("Защищённый канал LAN готов"))
	} else {
		tr.log(localText("Проверка маршрута телефона"))
		s.refreshFileRadio(parent, ips)
		tr.log(localText("Проверка маршрута завершена"))
	}
	if parent.Err() != nil {
		return parent.Err()
	}
	allowBT := bluetoothAllowed(n, smallBT, largeBT)
	var cfg *tls.Config
	var l net.Listener
	var invite string
	port := 0
	b, online := s.radioInfo()
	if b.LAN {
		cfg, invite, e = makeTransferTLS()
	} else {
		l, invite, e = makeFileListener(&cfg)
		if e == nil {
			defer l.Close()
			port = l.Addr().(*net.TCPAddr).Port
		}
	}
	if e != nil {
		return e
	}
	parts := strings.Split(invite, "|")
	tr.log(localText("Подготовлены параметры TLS"))
	shared := b.LAN || preferLAN(b, ips, physicalWiFiSource)
	warm := !shared && warmReady != nil && warmReady() && prewarmRouteReason(b, ips, routes, physicalWiFiSource, localWiFiSource) == ""
	near := !shared && online && s.nearbyDirect(b, ips, routes)
	fast := online && !shared && (near || warm || (routes != "" && b.MobileOnly)) && preferPrepared(b, routes, localWiFiSource)
	j, e := s.prepareDropForLAN(DropOffer{Kind: "file", ClipPhoto: parent.Value(photoFlag{}) == true, WiFiRoutes: routes, Confirm: true, Name: fileName(info.Name()), Size: n, SHA256: digest, Pin: parts[1], Token: parts[2], Addresses: ips, Port: port, ReverseOnly: b.LAN}, f, allowBT, fast, id)
	if e != nil {
		return e
	}
	defer s.finishDrop(j)
	initialBT := j.offer.Bluetooth
	lanOnly := j.offer.LANOnly
	if lanOnly {
		allowBT = false
		tr.log(localText("Общий Wi-Fi · любой размер файла, без подготовки Direct"))
	}
	if initialBT {
		tr.log(localText("Сразу выбран Bluetooth"))
	} else {
		if j.fastWarm {
			if warm {
				tr.log(localText("BLE · заранее подготовленная сеть, общий Wi-Fi не обнаружен"))
			} else if near {
				tr.log(localText("BLE · телефон рядом, сразу запускаю Direct"))
			} else {
				tr.log(localText("Мобильная сеть телефона · сразу запускаю Direct"))
			}
		} else if lanOnly {
			tr.log(localText("Прямое подключение по локальной сети"))
		} else if routes != "" {
			tr.log(localText("Проверяю, служит ли телефон шлюзом Wi-Fi"))
		} else {
			tr.log(localText("Шлюз Wi-Fi не найден, проверяю локальную сеть"))
		}
		tr.log(localText("Ожидание адреса телефона или входящего подключения"))
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	type wifiEvent struct {
		channel  string
		finished bool
		written  int64
		err      error
	}
	activity := make(chan struct{}, 1)
	events := make(chan wifiEvent, 4)
	tell := func(v wifiEvent) {
		select {
		case events <- v:
		case <-ctx.Done():
		}
	}
	done := make(chan struct{})
	var connMu sync.Mutex
	var active net.Conn
	stopping := false
	incoming := make(chan net.Conn)
	var gate = make(chan struct{}, 8)
	enqueue := func(c net.Conn) {
		if !authenticateTransfer(ctx, c, j.offer.Token) {
			c.Close()
			return
		}
		select {
		case incoming <- c:
		case <-ctx.Done():
			c.Close()
		}
	}
	go func() {
		if l == nil {
			return
		}
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			tr.log(localText("Телефон → ПК: TCP подключён"))
			select {
			case gate <- struct{}{}:
				go func() { defer func() { <-gate }(); enqueue(c) }()
			default:
				c.Close()
			}
		}
	}()
	go func() {
		last := ""
		for {
			select {
			case <-ctx.Done():
				return
			case addr := <-j.reverse:
				if addr == last {
					continue
				}
				last = addr
				if j.offer.ReverseOnly {
					tr.log(localText("Получен адрес телефона по локальной сети"))
				} else {
					tr.log(localText("Получен адрес телефона по Bluetooth"))
				}
				d := net.Dialer{Timeout: 2200 * time.Millisecond}
				host, _, _ := net.SplitHostPort(addr)
				if j.offer.ReverseOnly && s.lanFileDial == nil {
					if lanOnLink == nil {
						continue
					}
					source := lanOnLink(host)
					if source == "" {
						continue
					}
					d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(source)}
				} else if !j.offer.ReverseOnly {
					if client := routeClient(s.currentRoutes(j), host); client != "" {
						d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(client)}
						tr.log(localText("Адрес телефона совпал со шлюзом Wi-Fi"))
					} else if localWiFiSource != nil {
						if source := localWiFiSource(host); source != "" {
							d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(source)}
							tr.log(localText("Выбран локальный IPv4 Wi-Fi ноутбука"))
						}
					}
				}
				var c net.Conn
				var err error
				if j.offer.ReverseOnly && s.lanFileDial != nil {
					c, err = s.lanFileDial(ctx, addr)
				} else {
					c, err = d.DialContext(ctx, "tcp4", addr)
				}
				if err == nil {
					tr.log(localText("ПК → телефон: TCP подключён"))
					enqueue(tls.Server(c, cfg))
				} else {
					tr.log(localText("ПК → телефон: ") + wifiFailure(err))
				}
			}
		}
	}()
	go func() {
		defer close(done)
		for {
			var c net.Conn
			select {
			case <-ctx.Done():
				return
			case c = <-incoming:
			}
			connMu.Lock()
			if stopping {
				connMu.Unlock()
				c.Close()
				return
			}
			active = c
			connMu.Unlock()
			tr.log(localText("TLS 1.3 установлен"))
			channel := "Wi-Fi"
			if b, _ := s.radioInfo(); b.DirectID == j.offer.ID && b.DirectState == "ready" {
				channel = "Wi-Fi Direct"
				if b.PeerStatus == "linked" {
					channel = "Wi-Fi Direct P2P"
				}
				select {
				case j.directAuth <- struct{}{}:
				default:
				}
			} else if isPhoneGateway(s.currentRoutes(j), c.LocalAddr(), c.RemoteAddr()) {
				channel = localText("Точка телефона")
				tr.log(localText("Подтверждено: ноутбук подключён к точке телефона"))
			}
			s.mu.Lock()
			bt := j.offer.Bluetooth
			s.mu.Unlock()
			if bt {
				c.Close()
				continue
			}
			tell(wifiEvent{channel: channel})
			c.SetDeadline(time.Time{})
			tr.log(localText("Токен принят · ") + channel)

			startedTLS := time.Now()
			written, copyErr := io.CopyBuffer(&progressWriter{channel: channel, w: c, total: n, report: report, started: startedTLS, pulse: func() {
				select {
				case activity <- struct{}{}:
				default:
				}
			}}, io.NewSectionReader(f, 0, n), make([]byte, 128<<10))
			if copyErr == nil && written != n {
				copyErr = io.ErrUnexpectedEOF
			}
			elapsedTLS := time.Since(startedTLS).Seconds()
			c.Close()
			if copyErr == nil {
				tr.log(fmt.Sprintf(localText("Отправлено по TLS · %.2f МиБ за %.3f с · %.1f МиБ/с"), float64(n)/1048576, elapsedTLS, float64(n)/1048576/elapsedTLS))
			} else {
				tr.log(fmt.Sprintf(localText("Обрыв записи TLS · %d/%d байт · %s"), written, n, wifiFailure(copyErr)))
			}
			tell(wifiEvent{channel: channel, finished: true, written: written, err: copyErr})
		}
	}()
	defer func() {
		cancel()
		if l != nil {
			l.Close()
		}
		connMu.Lock()
		stopping = true
		if active != nil {
			active.Close()
		}
		connMu.Unlock()
		<-done
	}()
	var extraDone chan func()
	release := j.reuseStop
	delivered := false
	var extraCancel context.CancelFunc
	triedExtra := false
	established := false
	copyRetries := 0
	retryPending := false
	waitingAck := false
	stopExtra := func() {
		if extraCancel != nil {
			extraCancel()
			extraCancel = nil
		}
		if extraDone != nil {
			release = <-extraDone
			extraDone = nil
		}
		s.clearDirect(j)
		if release != nil {
			release()
			release = nil
		}
	}
	defer func() {
		if extraCancel != nil {
			extraCancel()
		}
		if extraDone != nil {
			release = <-extraDone
		}
		if release != nil {
			if delivered && ctx.Err() == nil && s.parkDirect(j, release, directIdleLimit) {
				tr.log(localText("Wi-Fi Direct доступен ещё 30 секунд"))
				return
			}
			release()
		}
	}()
	delay := s.directDelay()
	if lanOnly {
		delay = 12 * time.Second
	}
	if j.fastWarm {
		delay = time.Millisecond
	}
	if release != nil {
		delay = 8 * time.Second
		tr.log(localText("Повторное использование Wi-Fi Direct"))
	}
	timer := time.NewTimer(delay)
	idle := time.NewTimer(50 * time.Second)
	defer idle.Stop()
	if initialBT {
		timer.Stop()
		report(localText("Передача по Bluetooth"))
	} else {
		report(localText("Проверяю Wi-Fi в обоих направлениях…"))
	}
	lastPercent := -1
	started := time.Now()
	var received int64
	defer timer.Stop()
	for {
		select {
		case r := <-j.result:
			if r == "ok" {
				delivered = true
				tr.log(localText("Телефон подтвердил сохранение"))
				return nil
			}
			return fmt.Errorf("%s", localText("Телефон не смог сохранить файл"))
		case <-ctx.Done():
			return ctx.Err()
		case <-idle.C:
			if waitingAck {
				tr.log(localText("Нет подтверждения сохранения после передачи"))
				return fmt.Errorf("%s", localText("Байты переданы, но телефон не подтвердил сохранение. Проверь полученные файлы"))
			}
			tr.log(localText("Таймаут без прогресса"))
			return fmt.Errorf("%s", localText("Нет прогресса · см. «Диагностика»"))
		case <-activity:
			if established && !waitingAck {
				idle.Reset(120 * time.Second)
			}
			s.mu.Lock()
			if s.drop == j {
				j.expires = time.Now().Add(6 * time.Minute)
			}
			s.mu.Unlock()
		case pos := <-j.progress:
			idle.Reset(50 * time.Second)
			if n > 0 && pos > received {
				received = pos
				pc := filePercent(pos, n)
				if pc != lastPercent {
					lastPercent = pc
					report(fmt.Sprintf(localText("Передача… %d%% · Bluetooth · %.0f КиБ/с"), pc, float64(pos)/1024/time.Since(started).Seconds()))
				}
			}
		case release = <-extraDone:
			extraDone = nil
			if established || retryPending || waitingAck {
				continue
			}
			if release != nil {
				idle.Reset(50 * time.Second)
				timer.Reset(14 * time.Second)
			} else {
				if j.fastWarm {
					timer.Reset(8 * time.Second)
					tr.log(localText("Direct недоступен · проверяю локальную сеть"))
				} else {
					timer.Reset(time.Millisecond)
				}
			}
		case event := <-events:
			if !event.finished {
				retryPending = false
				waitingAck = false
				established = true
				report(event.channel + localText(" · защищённое соединение установлено"))
				timer.Stop()
				idle.Reset(120 * time.Second)
				continue
			}
			if event.err == nil {
				waitingAck = true
				report(localText("Файл передан · жду подтверждение"))
				idle.Reset(25 * time.Second)
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			waitingAck = false
			established = false
			if copyRetries == 0 {
				copyRetries++
				retryPending = true
				tr.log(localText("Один повтор: ожидаю восстановление Wi-Fi до 5 с"))
				report(localText("Соединение прервано · повтор подключения"))
				timer.Reset(5 * time.Second)
				idle.Reset(20 * time.Second)
				continue
			}
			stopExtra()
			if allowBT && j.canBT {
				s.mu.Lock()
				j.offer.Bluetooth = true
				s.mu.Unlock()
				tr.log(localText("Повтор Wi-Fi не удался · Bluetooth разрешён"))
				report(localText("Wi-Fi недоступен · Bluetooth"))
				started = time.Now()
				idle.Reset(50 * time.Second)
				continue
			}
			return fmt.Errorf("%s", localText("Wi-Fi прерван повторно · см. «Диагностика»"))
		case <-timer.C:
			if retryPending {
				retryPending = false
				tr.log(localText("Старый маршрут не восстановился · пересоздаю Direct один раз"))
				stopExtra()
				s.mu.Lock()
				j.offer.Addresses, j.offer.WiFiRoutes = ips, routes
				s.mu.Unlock()
				triedExtra = false
				delay = 7 * time.Second
				idle.Reset(120 * time.Second)
			}
			if established {
				continue
			}
			if lanOnly {
				tr.log(localText("Локальная сеть не ответила · Direct не запускаю"))
				return fmt.Errorf("%s", localText("Общий Wi-Fi недоступен. Проверь изоляцию клиентов и брандмауэр"))
			}
			if !triedExtra && tryExtra != nil {
				if release != nil {
					s.clearDirect(j)
					release()
					release = nil
					tr.log(localText("Повторно создаю сеть Wi-Fi Direct"))
				}
				if !j.fastWarm && delay <= 3*time.Second {
					if b, _ := s.radioInfo(); b.ReverseID == j.offer.ID || b.DropAck == j.offer.ID {
						timer.Reset(7*time.Second - delay)
						delay = 7 * time.Second
						continue
					}
				}
				triedExtra = true
				sub, finishAttempt := context.WithCancel(ctx)
				extraCancel = finishAttempt
				extraDone = make(chan func(), 1)
				idle.Reset(275 * time.Second)
				go func(out chan func()) {
					defer finishAttempt()
					out <- tryExtra(sub, s, j, func(msg string) { tr.log(msg); report(msg) })
				}(extraDone)
				continue
			}
			if release != nil {
				release()
				release = nil
			}
			tr.log(localText("Защищённый канал не установлен"))
			if b, _ := s.radioInfo(); b.PhoneVPN {
				tr.log(localText("VPN активен · причина сбоя не установлена"))
			}
			if !allowBT {
				return fmt.Errorf("%s", localText("Wi-Fi не подключён · см. «Диагностика»"))
			}
			if j.canBT {
				s.mu.Lock()
				j.offer.Bluetooth = true
				s.mu.Unlock()
				started = time.Now()
				idle.Reset(50 * time.Second)
				tr.log(localText("Переход на Bluetooth"))
				report(localText("Wi-Fi недоступен · Bluetooth"))
			} else {
				report(localText("Нет связи по Wi-Fi · проверь версию Nexora"))
			}
		}
	}
}

const chunkBytes = 22528

func (s *Server) readChunk(p packet) map[string]string {
	j := s.drop
	if j == nil || !j.offer.Bluetooth || j.file == nil || p.Fetch != j.offer.ID || p.FetchSession != j.session || time.Now().After(j.expires) || p.Offset < 0 || p.Offset >= j.offer.Size {
		return map[string]string{"ID": "expired"}
	}
	data := make([]byte, min(int64(chunkBytes), j.offer.Size-p.Offset))
	if n, e := j.file.ReadAt(data, p.Offset); e != nil || n != len(data) {
		return map[string]string{"ID": "read_error"}
	}
	j.expires = time.Now().Add(6 * time.Minute)
	select {
	case j.progress <- p.Offset + int64(len(data)):
	default:
	}
	return map[string]string{"ID": p.Fetch, "Bytes": base64.StdEncoding.EncodeToString(data)}
}

func validRoute(ip, gw net.IP, bits int) bool {
	return bits > 0 && bits <= 31 && ip.To4() != nil && gw.To4() != nil && ip.IsPrivate() && gw.IsPrivate() && !ip.Equal(gw) && ip.To4().Mask(net.CIDRMask(bits, 32)).Equal(gw.To4().Mask(net.CIDRMask(bits, 32)))
}
func routeClient(routes, gw string) string {
	for _, r := range strings.Split(routes, ",") {
		a, b, ok := strings.Cut(r, "=")
		if ok && a == gw && net.ParseIP(b).IsPrivate() && net.ParseIP(b).To4() != nil {
			return b
		}
	}
	return ""
}
func isPhoneGateway(routes string, local, remote net.Addr) bool {
	l, ok := local.(*net.TCPAddr)
	r, ok2 := remote.(*net.TCPAddr)
	return ok && ok2 && routeClient(routes, r.IP.String()) == l.IP.String()
}

// WlanEnumInterfaces reports primary WLAN interfaces. Only disconnected (4)
// interfaces are eligible. Never connect on an associated or roaming one.
func freeWLAN(states []uint32) int {
	for i, v := range states {
		if v == 4 {
			return i
		}
	}
	return -1
}

var tryExtra func(context.Context, *Server, *dropJob, func(string)) func()
var warmReady func() bool

// Avoid skipping LAN/hotspot if the phone reports an on-link address.
// Older clients or missing address diagnostics use the normal path.
func preferPrepared(b Beacon, routes string, source func(string) string) bool {
	if !b.LocalIPv4Known || directReason(b, true) != "" {
		return false
	}
	valid := false
	for _, host := range strings.Split(b.LocalIPv4, ",") {
		ip := net.ParseIP(host)
		if ip.To4() == nil || !ip.IsPrivate() {
			continue
		}
		valid = true
		if routeClient(routes, host) != "" || (source != nil && source(host) != "") {
			return false
		}
	}
	return valid
}

func (s *Server) currentRoutes(j *dropJob) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return j.offer.WiFiRoutes
}

// Prefer an on-link Wi-Fi source. Leave ties to Windows.
var localWiFiSource func(string) string

func onLinkSource(addrs []net.IPNet, host string) string {
	dest := net.ParseIP(host)
	best := ""
	prefix := 0
	for _, addr := range addrs {
		n, width := addr.Mask.Size()
		if width != 32 || n < prefix || !validRoute(addr.IP, dest, n) {
			continue
		}
		if n == prefix && best != addr.IP.String() {
			best = ""
			continue
		}
		best = addr.IP.String()
		prefix = n
	}
	return best
}
