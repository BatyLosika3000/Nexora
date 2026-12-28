package main

import (
	"context"
	"fmt"
	"regexp"
	"sync"
	"time"
)

func init() { tryExtra = startDirect }

func startDirect(ctx context.Context, s *Server, j *dropJob, log func(string)) func() {
	timedOut := false
	stop := directAttempt(ctx, s, j, log, false, &timedOut)
	if stop != nil || !timedOut || ctx.Err() != nil {
		return stop
	}
	log(localText("Повтор 1/1 · перезапускаю сеть Wi-Fi Direct на ноутбуке"))
	select {
	case <-ctx.Done():
		return nil
	case <-time.After(850 * time.Millisecond):
	}
	return directAttempt(ctx, s, j, log, true, &timedOut)
}
func directAttempt(ctx context.Context, s *Server, j *dropJob, log func(string), retry bool, timedOut *bool) func() {
	if !s.awaitDirectPreflight(ctx, j, 8*time.Second, 150*time.Millisecond, log) {
		return nil
	}
	pub := nearPublisher.take(s, j.session)
	if pub == nil {
		pub = openPublisher(ctx, s.directName(), s.directPassword(), log)
	} else {
		log(localText("Wi-Fi Direct заранее подготовлен по BLE"))
	}
	if pub == nil {
		return nil
	}
	ssid, key, routes, done := pub.ssid, pub.key, pub.routes, pub.done
	stop := func() { s.clearDirect(j); pub.stop() }
	success := false
	defer func() {
		if !success {
			stop()
		}
	}()
	if ctx.Err() != nil {
		return nil
	}
	if !s.publishDirect(j, ssid, key, addresses()) {
		return nil
	}
	s.mu.Lock()
	lease := j.offer.DirectLease
	s.mu.Unlock()
	native := s.nativeActive(j)
	peerUntil := time.Now().Add(12 * time.Second)
	linked := false
	if native {
		log(localText("P2P · подключаю телефон по параметрам из Bluetooth"))
	} else {
		log(localText("Параметры переданы по Bluetooth · подтверди сеть, если Android запросит"))
	}
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	deadline := time.NewTimer(103 * time.Second)
	waitingSeen := false
	var searchUntil time.Time
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-done:
			log(localText("Windows остановила Wi-Fi Direct"))
			return nil
		case <-j.directAuth:
			success = true
			return stop
		case <-deadline.C:
			log(localText("Нет подтверждения Android"))
			return nil
		case <-tick.C:
			b, ok := s.radioInfo()
			if !ok || b.Session != j.session {
				log(localText("Прервалась связь с телефоном по Bluetooth"))
				return nil
			}
			if !b.DirectSafe || !b.DirectEnabled || b.DirectState == "protected" {
				log(localText("Останавливаю Direct для сохранения интернета телефона"))
				return nil
			}
			if routes != wifiRoutes() {
				log(localText("Изменилась сеть ноутбука, останавливаю Direct"))
				return nil
			}
			if native {
				current := b.DirectID == j.offer.ID
				if current && b.PeerStatus == "linked" && !linked {
					linked = true
					peerUntil = time.Now().Add(7 * time.Second)
					log(localText("P2P · адрес получен, проверяю TLS"))
				}
				if current && b.DirectState == "p2pFailed" || time.Now().After(peerUntil) {
					why := peerFailure(b.PeerStatus)
					if linked {
						why = localText("нет подтверждения TLS по P2P")
					}
					if !s.switchToLegacy(j) {
						return nil
					}
					native = false
					deadline.Reset(103 * time.Second)
					log(why + localText(" · перехожу к выбору сети Android"))
				} else {
					if !s.publishDirect(j, ssid, key, addresses()) {
						return nil
					}
					continue
				}
			}
			if b.PeerStatus != "" && b.DirectID == j.offer.ID {
				continue
			}
			if !s.publishDirect(j, ssid, key, addresses()) {
				return nil
			}
			if b.DirectID != j.offer.ID || (b.ActiveLease != "" && b.ActiveLease != lease) {
				continue
			}
			switch b.DirectState {
			case "waiting":
				if !waitingSeen {
					waitingSeen = true
					if searchingDirect(b, j.offer.ID, lease) {
						limit := directSearchLimit(retry)
						log(fmt.Sprintf(localText("Android ищет сеть · до %d с"), int(limit.Seconds())))
						searchUntil = time.Now().Add(limit)
					} else {
						log(localText("Android ищет сеть · до 90 с"))
					}
					deadline.Reset(100 * time.Second)
				}
				if !searchUntil.IsZero() && time.Now().After(searchUntil) && searchingDirect(b, j.offer.ID, lease) {
					select {
					case <-j.directAuth:
						success = true
						return stop
					default:
					}
					*timedOut = !retry
					log(localText("Android не подтвердил подключение за время поиска"))
					return nil
				}
			case "timeout":
				log(localText("Истекло время запроса сети на телефоне"))
				return nil
			case "ready":
				log(localText("Телефон подключён к Wi-Fi Direct · проверяю TLS"))
				success = true
				return stop
			case "denied", "lost", "unavailable":
				log(localText("Android не подключился · ") + b.DirectState)
				return nil
			}
		}
	}
}

type directPublisher struct {
	ssid, key, routes string
	done              chan struct{}
	stop              func()
}

var publisherGate = make(chan struct{}, 1)

func openPublisher(ctx context.Context, ssid, key string, log func(string)) *directPublisher {
	select {
	case publisherGate <- struct{}{}:
	case <-ctx.Done():
		return nil
	}
	gateOwned := true
	defer func() {
		if gateOwned {
			<-publisherGate
		}
	}()
	routes := wifiRoutes()
	log(localText("Запускаю Wi-Fi Direct на ноутбуке (WinRT)"))
	radio, err := openRadio(radioPublisher, ssid, key)
	if err != nil {
		log(localText("Не удалось запустить Wi-Fi Direct: ") + err.Error())
		return nil
	}
	var once sync.Once
	stop := func() { once.Do(func() { defer func() { <-publisherGate }(); radio.stop() }) }
	done := radio.done
	gateOwned = false
	success := false
	defer func() {
		if !success {
			stop()
		}
	}()
	select {
	case <-ctx.Done():
		return nil
	case <-time.After(10 * time.Second):
		log(localText("Windows не ответила на запуск Wi-Fi Direct"))
		return nil
	case status := <-radio.lines:
		if status != "READY" {
			msg := localText("Windows не запустила Wi-Fi Direct. Проверь мобильный хот-спот")
			if regexp.MustCompile("^ERR [A-F0-9]{8}$").MatchString(status) {
				msg += " · " + status
			}
			log(msg)
			return nil
		}
	}
	if routes != wifiRoutes() {
		log(localText("Изменилась основная сеть ноутбука, останавливаю Direct"))
		return nil
	}
	success = true
	return &directPublisher{ssid: ssid, key: key, routes: routes, done: done, stop: stop}
}
