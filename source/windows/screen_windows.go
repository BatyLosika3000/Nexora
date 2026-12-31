package main

import (
	"context"
	"fmt"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"net"
	"net/http"
	"strings"
	"time"
)

func launch(url string) bool {
	op, _ := windows.UTF16PtrFromString("open")
	target, _ := windows.UTF16PtrFromString(url)
	return win.ShellExecute(0, op, target, nil, nil, win.SW_SHOWNORMAL)
}
func (s *Server) stream(ctx context.Context, auto bool, report func(string)) error {
	id := s.lanRequestIdentity()
	if e := s.waitLANRadio(ctx); e != nil {
		return e
	}
	b, active := s.radioInfo()
	if !active {
		return fmt.Errorf("%s", localText("Включи автоматическую связь в Nexora на телефоне и дождись подключения"))
	}
	if b.Screen != "" {
		return fmt.Errorf("%s", b.Screen)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	listener, fileListener, invite, e := newVideoListener()
	if e != nil {
		return e
	}
	defer listener.Close()
	defer fileListener.Close()
	box, e := newFileBox(strings.Split(invite, "|")[2])
	if e != nil {
		return e
	}
	defer box.close()
	fileServer := &http.Server{Handler: http.HandlerFunc(box.phone), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 120 * time.Second, WriteTimeout: 120 * time.Second, MaxHeaderBytes: 8192}
	defer fileServer.Close()
	go fileServer.Serve(fileListener)
	filePort := fmt.Sprint(fileListener.Addr().(*net.TCPAddr).Port)
	ch := make(chan net.Conn)
	go acceptVideo(ctx, listener, invite, ch)
	publish := func(action string) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.sameLANLocked(id) || s.radio.info.Session != b.Session || !s.radio.fresh(time.Now()) {
			return false
		}
		s.radio.offer = invite + "|" + addresses() + "|" + filePort
		s.radio.request = action
		s.radio.selected = b.Session
		s.radio.until = time.Now().Add(40 * time.Second)
		s.ring()
		return true
	}
	var wifi *wifiClient
	defer func() {
		s.want(b.Session, "")
		if wifi != nil {
			wifi.close()
		}
	}()
	action := "view"
	if !publish(action) {
		return fmt.Errorf("%s", localText("Нет связи Bluetooth"))
	}
	report(localText("Ищу телефон по Wi-Fi…"))
	started := time.Now()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case c := <-ch:
			defer c.Close()
			report(localText("Запускаю захват через Shizuku…"))
			go func() {
				for {
					select {
					case <-ctx.Done():
						return
					case <-tick.C:
						if !publish(action) {
							c.Close()
							return
						}
					}
				}
			}()
			return display(ctx, c, box, report, launch)
		case <-tick.C:
			if !publish(action) {
				return fmt.Errorf("%s", localText("Нет ответа по Bluetooth"))
			}
			state, _ := s.radioInfo()
			if state.Screen != "" {
				return fmt.Errorf("%s", state.Screen)
			}
			if time.Since(started) > 18*time.Second && wifi == nil {
				if !auto {
					return fmt.Errorf("%s", localText("Проверь общую сеть и доступ Nexora через брандмауэр Windows"))
				}
				wifi, e = openWiFi()
				if e != nil {
					return e
				}
				report(localText("Запрашиваю точку доступа…"))
				action = "start"
				publish(action)
			}
			if wifi != nil && action == "start" {
				state, _ := s.radioInfo()
				if state.Problem != "" {
					return fmt.Errorf("%s", state.Problem)
				}
				if state.SSID != "" && state.Password != "" {
					report(localText("Подключаю Wi-Fi…"))
					publish("hold")
					if _, e = wifi.join(ctx, state); e != nil {
						return e
					}
					action = "hold"
					publish(action)
				}
			}
			if time.Since(started) > 65*time.Second {
				return fmt.Errorf("%s", localText("Телефон недоступен. Проверь Wi-Fi и брандмауэр"))
			}
		}
	}
}
