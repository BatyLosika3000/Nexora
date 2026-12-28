package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"
)

const directIdleLimit = 30 * time.Second

func (s *Server) directName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Android 0.7.9 expects two hex digits. Only the public installation
	// identifier contributes to this label. Authentication uses a separate per-pair PSK.
	digest := sha256.Sum256([]byte("PhoneBridge network/" + s.identity.Install))
	return fmt.Sprintf("DIRECT-%02x-PhoneBridge", digest[0])
}

// A distinct WPA2 key per paired installation; TLS and file tokens still rotate
// on every transfer. No credentials are persisted separately or logged.
func (s *Server) directPassword() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, err := base64.RawURLEncoding.DecodeString(s.identity.Token)
	if err != nil || len(key) != 32 || s.identity.Install == "" {
		return secret(16)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("PhoneBridge Wi-Fi Direct PSK v1\x00" + s.identity.Install))
	return fmt.Sprintf("%x", mac.Sum(nil)[:16])
}
func (s *Server) checkIdleLocked(now time.Time) {
	if s.idleDirect != nil && s.uploadAddresses != nil {
		ips, _ := s.uploadAddresses()
		if preferLAN(s.radio.info, ips, physicalWiFiSource) {
			s.discardIdleLocked()
			return
		}
	}

	if s.idleDirect != nil && (!s.radio.fresh(now) || !now.Before(s.idleDirect.until)) {
		s.discardIdleLocked()
	}
}
func (s *Server) directDelay() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.radio.info
	if !b.DirectEnabled || !s.radio.fresh(time.Now()) {
		return 10 * time.Second
	}
	if !b.DirectSafe {
		// Start a bounded preflight rather than waiting 10s on a possibly
		// transient Android validation result. The preflight does not create
		// a radio publisher until Android explicitly confirms a safe uplink.
		if b.DirectReason == "unvalidated" {
			return 3 * time.Second
		}
		return 10 * time.Second
	}
	if b.Session != "" && (b.MobileOnly || b.NativeCapable || s.lastDirectSession == b.Session) {
		return 1500 * time.Millisecond
	}
	return 3 * time.Second
}

func directReason(b Beacon, online bool) string {
	if !online {
		return localText("Нет связи с телефоном по Bluetooth")
	}
	if !b.DirectEnabled {
		return localText("Обнови APK и включи Wi-Fi Direct в Nexora на телефоне")
	}
	if !b.DirectSafe {
		switch b.DirectReason {
		case "single":
			return localText("Android не подтвердил два подключения Wi-Fi. Сохраняю текущую сеть телефона")
		case "unvalidated":
			return localText("Android не подтвердил интернет телефона. Пропускаю Wi-Fi Direct")
		case "wifiOff":
			return localText("На телефоне выключен Wi-Fi. Для Direct оставь модуль включённым")
		case "vpnUnknown":
			return localText("Android не показывает, через какую сеть работает VPN. Сохраняю текущую сеть телефона")
		case "vpn":
			return localText("Обнови Nexora на телефоне до 0.7.8 для поддержки VPN")
		}
		return localText("Сохраняю интернет телефона. Проверь Wi-Fi, доступ в интернет, VPN и поддержку двух одновременных Wi-Fi подключений.")
	}
	return ""
}

// A BLE/GATT idle lease is a transport-liveness lease, not evidence that
// the uplink is unchanged. For a transfer, wait for recent authenticated
// Android beacons. Never treat internet connectivity or a SIM's presence as
// permission to disturb the current route.
const directStatusFresh = 3 * time.Second

func directUplinkStatus(b Beacon) string {
	msg := "Android · Direct: "
	if !b.DirectEnabled {
		msg += localText("выключен/нет разрешения")
	} else if b.DirectSafe {
		msg += localText("разрешён")
		if b.MobileOnly {
			msg += localText(" · мобильный интернет")
		}
	} else {
		switch b.DirectReason {
		case "unvalidated":
			msg += localText("интернет не подтверждён")
		case "single":
			msg += localText("одиночный Wi-Fi")
		case "wifiOff":
			msg += localText("Wi-Fi выключен")
		case "vpnUnknown":
			msg += localText("маршрут VPN неизвестен")
		case "vpn":
			msg += localText("VPN не поддерживается")
		default:
			msg += localText("сеть не подтверждена")
		}
	}
	if b.PhoneVPN {
		msg += " · VPN"
	}
	return msg
}

func (s *Server) awaitDirectPreflight(ctx context.Context, j *dropJob, budget, interval time.Duration, log func(string)) bool {
	deadline := time.Now().Add(budget)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	waiting := false
	for {
		if ctx.Err() != nil {
			return false
		}
		now := time.Now()
		s.mu.Lock()
		b, last := s.radio.info, s.radio.last
		online := s.radio.fresh(now)
		active := s.drop == j && b.Session == j.session && !j.offer.LANOnly && !preferLAN(b, j.offer.Addresses, physicalWiFiSource) && !j.offer.Bluetooth && !(s.upload != nil && s.upload.drop == j && s.upload.conn != nil)
		fresh := online && now.Sub(last) <= directStatusFresh
		reason := directReason(b, online)
		allowed := active && fresh && reason == ""
		if active && !allowed && !waiting && (!fresh || b.DirectReason == "unvalidated") {
			s.ring()
		}
		s.mu.Unlock()
		if !active {
			return false
		}
		if allowed {
			if waiting {
				log(localText("Android подтвердил безопасную сеть · начинаю Wi-Fi Direct"))
			}
			return true
		}
		// A recent explicit refusal (e.g. single Wi-Fi or disabled radio)
		// is not transient validation. Respect it immediately.
		if fresh && (!b.DirectEnabled || b.DirectReason != "unvalidated") {
			log(reason)
			return false
		}
		if !waiting {
			age := localText("нет данных")
			if !last.IsZero() {
				age = fmt.Sprintf(localText("%.1f с"), now.Sub(last).Seconds())
			}
			log(localText("Запрашиваю свежий статус интернета телефона · возраст статуса: ") + age)
			waiting = true
		}
		if !now.Before(deadline) {
			log(directUplinkStatus(b))
			if reason != "" {
				log(reason)
			} else {
				log(localText("Android не прислал свежего подтверждения · сохраняю интернет телефона"))
			}
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}

func (s *Server) publishDirect(j *dropJob, ssid, key, ips string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.radio.info
	if s.drop != j || j.session != b.Session || !s.radio.fresh(time.Now()) || !b.DirectEnabled || !b.DirectSafe || j.offer.Bluetooth || j.offer.LANOnly || (j.offer.DirectKey == "" && preferLAN(b, j.offer.Addresses, physicalWiFiSource)) || (j.offer.Kind != "file" && j.offer.Kind != "upload") {
		return false
	}
	if j.offer.DirectKey == "" && s.upload != nil && s.upload.drop == j && s.upload.conn != nil {
		return false
	}
	if j.offer.DirectKey == "" && !j.nativeTried && b.NativeCapable {
		j.offer.NativeP2P = true
		j.nativeTried = true
	}
	if j.offer.DirectLease == "" {
		j.offer.DirectLease = secret(16)
		s.ring()
	}
	j.offer.DirectSSID, j.offer.DirectKey = ssid, key
	j.offer.Addresses = ips
	j.offer.WiFiRoutes = ""
	return true
}
func (s *Server) clearDirect(j *dropJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j.fastUntil = time.Time{}
	j.offer.DirectSSID, j.offer.DirectKey, j.offer.DirectLease = "", "", ""
	j.offer.NativeP2P = false
}

// An idle publisher belongs only to the same authenticated phone session.
// Never reuse file tokens, TLS keys or the previous transfer ID.
type idleDirect struct {
	native                        bool
	session, id, ssid, key, lease string
	until                         time.Time
	batch                         string
	batchLimit                    time.Time
	batchActive                   bool
	stop                          func()
	timer                         *time.Timer
}

func (s *Server) discardIdleLocked() {
	d := s.idleDirect
	if d == nil {
		return
	}
	s.idleDirect = nil
	d.timer.Stop()
	go d.stop()
}
func (s *Server) parkDirect(j *dropJob, stop func(), ttl time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.parkDirectLocked(j, stop, ttl)
}
func (s *Server) parkDirectLocked(j *dropJob, stop func(), ttl time.Duration) bool {
	b := s.radio.info
	if s.drop != nil || s.idleDirect != nil || j.offer.Bluetooth || j.offer.DirectKey == "" || b.Session != j.session || !directMatches(b, j.offer.ID, j.offer.DirectLease) || b.DirectState != "ready" || !b.DirectSafe || !b.DirectEnabled || !b.ReuseDirect {
		return false
	}
	if ttl > directIdleLimit {
		ttl = directIdleLimit
	}
	d := &idleDirect{batch: j.batch, batchLimit: time.Now().Add(5 * time.Minute), until: time.Now().Add(ttl), lease: j.offer.DirectLease, native: j.offer.NativeP2P, session: j.session, id: j.offer.ID, ssid: j.offer.DirectSSID, key: j.offer.DirectKey, stop: stop}
	s.idleDirect = d
	s.lastDirectSession = b.Session
	d.timer = time.AfterFunc(ttl, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.idleDirect == d {
			if left := time.Until(d.until); left > 0 {
				d.timer.Reset(left)
			} else {
				s.discardIdleLocked()
			}
		}
	})
	return true
}

// Only the authenticated active batch can prolong the idle lease; a
// stalled batch has a hard five-minute inter-file preparation limit.
func (d *idleDirect) refreshBatch(b Beacon, now time.Time) bool {
	busy := d.batch != "" && b.UploadBatch == d.batch && now.Before(d.batchLimit)
	if busy {
		d.batchActive = true
		d.until = minTime(now.Add(directIdleLimit), d.batchLimit)
	} else if d.batchActive {
		d.batchActive = false
		d.batch = ""
		d.until = now.Add(directIdleLimit)
	}
	return busy
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
func directMatches(b Beacon, id, lease string) bool {
	return b.DirectID == id || (lease != "" && b.ActiveLease == lease && b.DirectState == "ready")
}
func (d *idleDirect) valid(b Beacon) bool {
	return (d.until.IsZero() || time.Now().Before(d.until)) && (!d.native || (b.NativeCapable && b.PeerStatus == "linked")) && b.ReuseDirect && b.DirectEnabled && b.DirectSafe && b.Session == d.session && directMatches(b, d.id, d.lease) && b.DirectState == "ready"
}

func (s *Server) nativeActive(j *dropJob) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.drop == j && j.offer.NativeP2P
}
func (s *Server) switchToLegacy(j *dropJob) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.drop != j || !j.offer.NativeP2P || j.offer.Bluetooth {
		return false
	}
	j.offer.NativeP2P = false
	return true
}
func peerFailure(code string) string {
	switch code {
	case "busy":
		return localText("P2P занят другой группой")
	case "channel":
		return localText("служба P2P недоступна")
	case "connect":
		return localText("Android не принял запрос P2P")
	case "permission":
		return localText("проверь разрешения P2P")
	case "timeout":
		return localText("не получен адрес P2P за 9 с")
	case "lost":
		return localText("связь P2P потеряна")
	case "unsupported":
		return localText("P2P недоступен")
	default:
		return localText("нет ответа P2P")
	}
}

// A cancelled Android request may still report its final state over Bluetooth.
// Only restart a pending search for this transfer and this network generation.
func searchingDirect(b Beacon, id, lease string) bool {
	return lease != "" && b.ActiveLease == lease && b.DirectID == id && b.DirectState == "waiting" && b.DirectEnabled && b.DirectSafe
}
func directSearchLimit(retry bool) time.Duration {
	if retry {
		return 30 * time.Second
	}
	return 18 * time.Second
}
