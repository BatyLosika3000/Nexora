package main

import (
	"encoding/base64"
	"regexp"
	"time"
)

// Called with Server.mu held. Only the authenticated radio may issue wake tickets.
func (s *Server) wakeAllowed(session string) bool {
	b := s.radio.info
	ticket, err := base64.StdEncoding.DecodeString(b.WakeTicket)
	return err == nil && len(ticket) == 16 && len(b.WakeTicket) == 24 && session != "" && b.Session == session && s.proximity.enabled && b.Proximity && s.radio.fresh(time.Now())
}
func (s *Server) ring() {
	if s.identity.LAN || s.radio.info.LAN {
		if s.radio.fresh(time.Now()) {
			s.notifyLAN()
		} else {
			s.kickLANLocked()
		}
		return
	}
	if s.wakeReady && s.radio.info.WakeLinked {
		select {
		case s.wakeCh <- struct{}{}:
		default:
		}
	}
}

func wakeRetryDelay(failures int) time.Duration {
	return time.Second * time.Duration(1<<min(3, max(0, failures)))
}

var wakeError = regexp.MustCompile("^FAIL ([a-z]+) ([a-zA-Z0-9_-]+) (0x[A-F0-9]{8})$")

func wakeDiagnostic(line string) string {
	m := wakeError.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	stage := map[string]string{
		"init": localText("запуск"), "address": localText("адрес BLE"), "service": localText("поиск службы"), "channel": localText("характеристика"),
		"result": localText("результат поиска"), "target": localText("объект GATT"), "adapter": localText("адаптер GATT"), "length": localText("размер буфера"), "session": localText("сеанс"), "binding": localText("метод записи"), "input": localText("чтение сигнала"), "buffer": localText("буфер"),
		"write": localText("отправка"), "response": localText("ожидание ответа"), "status": localText("результат записи"),
	}[m[1]]
	if stage == "" {
		stage = localText("ошибка")
	}
	return stage + " · " + m[2] + " · " + m[3]
}
