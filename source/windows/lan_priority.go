package main

import (
	"context"
	"net"
	"strings"
	"time"
)

var physicalWiFiSource func(string) string

// A candidate is a physical, on-link Wi-Fi address on both peers. This is
// not proof of reachability; the pinned TLS connection decides that.
// Conservatively do not create Direct while this shared-LAN candidate exists.
func preferLAN(b Beacon, ips string, source func(string) string) bool {
	if !b.WiFiIPv4Known || source == nil {
		return false
	}
	for _, host := range strings.Split(b.WiFiIPv4, ",") {
		h := net.ParseIP(host)
		if h.To4() == nil || !h.IsPrivate() {
			continue
		}
		pc := source(host)
		if pc == "" || pc == host {
			continue
		}
		for _, ip := range strings.Split(ips, ",") {
			if ip == pc {
				return true
			}
		}
	}
	return false
}

// A sleeping peer may have changed Wi-Fi since the last heartbeat. Request
// a fresh, authenticated status before picking the small-file transport.
func (s *Server) refreshFileRadio(ctx context.Context) {
	s.mu.Lock()
	last := s.radio.last
	need := !s.radio.info.LAN && s.radio.info.PersistentRadio && s.radio.fresh(time.Now()) && time.Since(last) > 2*time.Second
	if need {
		s.ring()
	}
	s.mu.Unlock()
	if !need {
		return
	}
	timer := time.NewTimer(4500 * time.Millisecond)
	defer timer.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			return
		case <-tick.C:
			s.mu.Lock()
			updated := s.radio.last.After(last)
			s.mu.Unlock()
			if updated {
				return
			}
		}
	}
}
