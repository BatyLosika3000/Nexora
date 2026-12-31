package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type publisherCache struct {
	mu        sync.Mutex
	pub       *directPublisher
	session   string
	status    atomic.Value
	retry     time.Time
	requestAt time.Time
}

var nearPublisher publisherCache
var arrived = make(chan struct{}, 1)

func init() {
	warmReady = func() bool { return nearPublisher.label() == localText("сеть подготовлена") }
}

func (w *publisherCache) label() string {
	if v := w.status.Load(); v != nil {
		return v.(string)
	}
	return ""
}
func (w *publisherCache) stopLocked() {
	if w.pub != nil {
		w.pub.stop()
		w.pub = nil
	}
	w.session = ""
	w.status.Store("")
}
func (w *publisherCache) take(s *Server, session string) *directPublisher {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pub == nil {
		return nil
	}
	snapshot, _ := s.prewarmSnapshot(time.Now())
	if w.session != session || snapshot.beacon.Session != session || snapshot.reason(addresses(), wifiRoutes(), physicalWiFiSource, localWiFiSource) != "" || w.pub.routes != wifiRoutes() || w.pub.key != s.directPassword() {
		w.stopLocked()
		return nil
	}
	select {
	case <-w.pub.done:
		w.stopLocked()
		return nil
	default:
	}
	p := w.pub
	w.pub = nil
	w.session = ""
	w.status.Store("")
	return p
}
func (w *publisherCache) loop(ctx context.Context, s *Server) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	defer func() { w.mu.Lock(); w.stopLocked(); w.mu.Unlock() }()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-arrived:
		}
		now := time.Now()
		p, busy := s.prewarmSnapshot(now)
		w.mu.Lock()
		// Avoid enumerating adapters for idle, far away or LAN-only peers.
		if !p.approaching(now) {
			if w.pub != nil {
				w.stopLocked()
			}
			status := localText("ожидание близости BLE")
			if !p.enabled {
				status = localText("выключена")
			} else if p.present() {
				status = localText("по запросу")
			}
			w.status.Store(status)
			w.mu.Unlock()
			continue
		}
		if w.pub == nil && !busy && p.age > directStatusFresh && !now.Before(w.retry) {
			// A quiet phone may have moved without a new network report.
			// Ring only once per approach, then wait for a real response.
			if w.requestAt.Before(p.arrival) {
				s.mu.Lock()
				if s.radio.info.Session == p.beacon.Session && s.prewarmEnabled && !s.radio.info.LAN {
					s.ring()
				}
				s.mu.Unlock()
				w.requestAt = now
			}
			w.status.Store(localText("уточняю сеть телефона"))
			w.mu.Unlock()
			continue
		}
		ips, routes := addresses(), wifiRoutes()
		reason := p.reason(ips, routes, physicalWiFiSource, localWiFiSource)
		if w.pub != nil {
			dead := false
			select {
			case <-w.pub.done:
				dead = true
			default:
			}
			if reason != "" || dead || w.session != p.beacon.Session || w.pub.routes != routes || w.pub.key != s.directPassword() {
				w.stopLocked()
				w.retry = time.Now().Add(3 * time.Second)
			}
		}
		if w.pub != nil {
			w.mu.Unlock()
			continue
		}
		if reason != "" {
			w.status.Store(reason)
			w.mu.Unlock()
			continue
		}
		if busy || len(publisherGate) != 0 {
			w.status.Store(localText("активная передача / удержание сети"))
			w.mu.Unlock()
			continue
		}
		if now.Before(w.retry) {
			w.status.Store(localText("ожидание повторной подготовки"))
			w.mu.Unlock()
			continue
		}
		if p.age > directStatusFresh {
			w.mu.Unlock()
			continue
		}
		w.status.Store(localText("подготовка"))
		sub, cancel := context.WithTimeout(ctx, 11*time.Second)
		// Abort even while WinRT is starting if the phone switches network,
		// moves away or the user disables background preparation.
		watchDone := make(chan struct{})
		go func() {
			defer close(watchDone)
			t := time.NewTicker(500 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-sub.Done():
					return
				case <-t.C:
					fresh, _ := s.prewarmSnapshot(time.Now())
					if fresh.beacon.Session != p.beacon.Session ||
						fresh.reason(addresses(), wifiRoutes(), physicalWiFiSource, localWiFiSource) != "" {
						cancel()
						return
					}
				}
			}
		}()
		pub := openPublisher(sub, s.directName(), s.directPassword(), func(string) {})
		cancel()
		<-watchDone
		if pub != nil {
			// A Wi-Fi transition, pairing reset, disabled option or loss of
			// BLE during the WinRT startup must not leave the publisher running.
			fresh, _ := s.prewarmSnapshot(time.Now())
			if ctx.Err() != nil || fresh.beacon.Session != p.beacon.Session ||
				fresh.reason(addresses(), wifiRoutes(), physicalWiFiSource, localWiFiSource) != "" ||
				pub.routes != wifiRoutes() || pub.key != s.directPassword() {
				pub.stop()
				w.status.Store(localText("сеть изменилась · подготовка отменена"))
				w.retry = time.Now().Add(3 * time.Second)
			} else {
				w.pub = pub
				w.session = p.beacon.Session
				w.status.Store(localText("сеть подготовлена"))
			}
		} else {
			w.status.Store(localText("не удалось подготовить"))
			w.retry = time.Now().Add(20 * time.Second)
		}
		w.mu.Unlock()
	}
}

type scannerState struct{ status atomic.Value }

func (r *scannerState) label() string {
	if v := r.status.Load(); v != nil {
		return v.(string)
	}
	return localText("выключен")
}
func (r *scannerState) run(ctx context.Context, s *Server) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		s.mu.Lock()
		enabled := s.proximity.enabled && s.radio.info.Proximity && s.radio.fresh(time.Now()) && !(s.radio.quiet && s.wakeReady && !s.prewarmEnabled)
		s.mu.Unlock()
		if !enabled {
			r.status.Store(localText("ожидание телефона / разрешения"))
			continue
		}
		sub, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { defer close(done); r.scan(sub, s) }()
		alive := true
		for alive {
			select {
			case <-done:
				alive = false
			case <-ctx.Done():
				cancel()
				<-done
				return
			case <-tick.C:
				s.mu.Lock()
				enabled = s.proximity.enabled && s.radio.info.Proximity && s.radio.fresh(time.Now()) && !(s.radio.quiet && s.wakeReady && !s.prewarmEnabled)
				s.mu.Unlock()
				if !enabled {
					cancel()
					<-done
					alive = false
				}
			}
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(1 * time.Second):
		}
	}
}
func (r *scannerState) scan(ctx context.Context, s *Server) {
	r.status.Store(localText("запуск BLE"))
	radio, err := openRadio(radioScanner, "", "")
	if err != nil {
		r.status.Store("BLE: " + err.Error())
		return
	}
	defer radio.stop()
	failure := ""
	accepted := 0
	for {
		var line string
		select {
		case <-ctx.Done():
			r.status.Store(localText("сканер отключён"))
			return
		case value, ok := <-radio.lines:
			if !ok {
				if failure != "" {
					r.status.Store(failure)
				} else {
					r.status.Store(localText("сканер остановлен без статуса"))
				}
				return
			}
			line = value
		}
		if strings.HasPrefix(line, "ERROR ") {
			failure = strings.TrimPrefix(line, "ERROR ")
			continue
		}
		parts := strings.Fields(line)
		if len(parts) == 1 && parts[0] == "READY" {
			r.status.Store(localText("сканирование"))
			continue
		}
		if len(parts) == 4 && parts[0] == "COUNT" {
			r.status.Store(fmt.Sprintf(localText("пакеты %s · UUID %s · PB %s · свой %d"), parts[1], parts[3], parts[2], accepted))
			continue
		}
		if len(parts) < 3 || (parts[0] != "RSSI" && parts[0] != "UUID") {
			continue
		}
		dbm, e := strconv.Atoi(parts[2])
		if e != nil {
			continue
		}
		s.mu.Lock()
		before := s.proximity.last
		previousArrival := s.proximity.arrival
		tag := parts[1]
		if parts[0] == "UUID" {
			tag = proximityUUIDToken(tag)
		}
		s.proximity.sample(tag, dbm, time.Now())
		if s.proximity.last != before {
			if len(parts) >= 4 {
				if addr, err := strconv.ParseUint(parts[3], 10, 48); err == nil && addr != 0 {
					s.proximity.address = addr
					s.proximity.kind = "Unknown"
					if len(parts) == 5 && (parts[4] == "Random" || parts[4] == "Public") {
						s.proximity.kind = parts[4]
					}
				}
			}
			if previousArrival != s.proximity.arrival && s.prewarmEnabled {
				select {
				case arrived <- struct{}{}:
				default:
				}
			}
			accepted++
		}
		s.mu.Unlock()
	}
}
