package main

import (
	"encoding/base64"
	"fmt"
	qr "github.com/skip2/go-qrcode"
	"strings"
)

type dashboardMonitor struct{ ID, Label string }

func dashboardMonitors(a panelAppearance) []dashboardMonitor {
	result := []dashboardMonitor{{"", localText("Экран под курсором")}, {"primary", localText("Основной монитор")}}
	found := a.Monitor == ""
	for _, m := range panelMonitors() {
		result = append(result, dashboardMonitor{m.id, m.label})
		if m.id == a.Monitor {
			found = true
		}
	}
	if !found {
		result = append(result, dashboardMonitor{a.Monitor, localText("Отключённый экран (") + a.Monitor + ")"})
	}
	return result
}
func dashboardQR(s *Server, network bool) (map[string]any, error) {
	s.mu.Lock()
	key := s.identity.Token
	bound := s.identity.Install != ""
	s.mu.Unlock()
	if bound {
		return nil, fmt.Errorf("%s", localText("Телефон уже привязан. Для замены сбрось связь на обоих устройствах."))
	}
	code := "PBB2|" + key
	instructions := localText("Сопряги устройства по Bluetooth. В Nexora на телефоне выбери этот ПК и отсканируй код.")
	if network {
		ips := strings.Split(addressesLAN(), ",")
		if len(ips) == 0 || ips[0] == "" {
			return nil, fmt.Errorf("%s", localText("Нет локального IPv4. Подключи ПК к роутеру."))
		}
		code = "PBL1|" + ips[0] + "|" + key
		instructions = localText("Подключи телефон по Wi-Fi к тому же роутеру, что и ПК. Отсканируй QR. Если автообнаружение не сработает, введи IP телефона в настройках Nexora.")
	}
	if err := s.selectLAN(network); err != nil {
		return nil, fmt.Errorf("%s%w", localText("Не удалось запустить локальное подключение: "), err)
	}
	q, err := qr.Encode(code, qr.Medium, 300)
	if err != nil {
		return nil, err
	}
	return map[string]any{"image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(q), "instructions": instructions, "network": network}, nil
}
