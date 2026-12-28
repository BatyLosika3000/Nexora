package main

import (
	"context"
	"testing"
	"time"
)

func preflightServer(t *testing.T, b Beacon) (*Server, *dropJob) {
	t.Helper()
	s := new(Server)
	s.dropHeartbeat(b)
	j, e := s.prepareDrop(DropOffer{Kind: "file", Size: 2 << 20}, nil, false)
	if e != nil {
		t.Fatal(e)
	}
	return s, j
}
func safeBeacon() Beacon {
	return Beacon{Session: "phone", DropVersion: 1, DirectEnabled: true, DirectSafe: true, MobileOnly: true}
}
func TestDirectPreflightFreshAndTransient(t *testing.T) {
	b := safeBeacon()
	s, j := preflightServer(t, b)
	if !s.awaitDirectPreflight(context.Background(), j, 100*time.Millisecond, time.Millisecond, func(string) {}) {
		t.Fatal("fresh safe mobile denied")
	}
	b.DirectSafe = false
	b.MobileOnly = false
	b.DirectReason = "unvalidated"
	s, j = preflightServer(t, b)
	if s.directDelay() != 3*time.Second {
		t.Fatal("transient should preflight early")
	}
	go func() {
		time.Sleep(20 * time.Millisecond)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.dropHeartbeat(safeBeacon())
	}()
	if !s.awaitDirectPreflight(context.Background(), j, 300*time.Millisecond, 5*time.Millisecond, func(string) {}) {
		t.Fatal("fresh confirmed network not used")
	}
}
func TestDirectPreflightNeverBypassesGuard(t *testing.T) {
	for _, reason := range []string{"unvalidated", "single", "wifiOff", "vpnUnknown"} {
		b := safeBeacon()
		b.DirectSafe = false
		b.DirectReason = reason
		s, j := preflightServer(t, b)
		if s.awaitDirectPreflight(context.Background(), j, 30*time.Millisecond, 5*time.Millisecond, func(string) {}) {
			t.Fatal("unsafe network allowed", reason)
		}
	}
}
func TestDirectPreflightRejectsStaleAndOtherSession(t *testing.T) {
	b := safeBeacon()
	s, j := preflightServer(t, b)
	s.mu.Lock()
	s.radio.last = time.Now().Add(-4 * time.Second)
	s.mu.Unlock()
	if s.awaitDirectPreflight(context.Background(), j, 30*time.Millisecond, 5*time.Millisecond, func(string) {}) {
		t.Fatal("stale safety status accepted")
	}
	b.Session = "other"
	s.mu.Lock()
	s.dropHeartbeat(b)
	s.mu.Unlock()
	if s.awaitDirectPreflight(context.Background(), j, 30*time.Millisecond, 5*time.Millisecond, func(string) {}) {
		t.Fatal("different phone accepted")
	}
}
