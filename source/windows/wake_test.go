package main

import (
	"encoding/base64"
	"testing"
	"time"
)

func TestWakeChannel(t *testing.T) {
	s := new(Server)
	s.set(generate())
	s.proximity.enabled = true
	s.wakeCh = make(chan struct{}, 1)
	b := Beacon{Session: "A", Proximity: true, WakeLinked: true, WakeTicket: base64.StdEncoding.EncodeToString(make([]byte, 16))}
	if s.dropHeartbeat(b)["WakeReady"] != "" {
		t.Fatal("unconfirmed")
	}
	s.wakeReady = true
	if s.dropHeartbeat(b)["WakeReady"] != "1" || s.wakeAllowed("B") {
		t.Fatal("session")
	}
	s.ring()
	s.ring()
	if len(s.wakeCh) != 1 {
		t.Fatal("duplicate wake")
	}
	<-s.wakeCh
	b.WakeLinked = false
	s.dropHeartbeat(b)
	s.ring()
	if len(s.wakeCh) != 0 {
		t.Fatal("disconnected")
	}
	b.WakeLinked = true
	b.WakeTicket = "short"
	if s.dropHeartbeat(b)["WakeReady"] != "" {
		t.Fatal("invalid")
	}
	s.radio.last = time.Time{}
	if s.wakeAllowed("A") {
		t.Fatal("stale")
	}
}

func TestWakeDiagnostic(t *testing.T) {
	for line, expected := range map[string]string{
		"FAIL write MethodException-L53 0x80131501":      "отправка · MethodException-L53 · 0x80131501",
		"FAIL status ProtocolError-ATT05-L70 0x80131501": "результат записи · ProtocolError-ATT05-L70 · 0x80131501",
		"FAIL buffer InvalidLength-L61 0x80000000":       "буфер · InvalidLength-L61 · 0x80000000",
		"OK": "", "FAIL write token=abc 0x80131501": "",
	} {
		if got := wakeDiagnostic(line); got != expected {
			t.Fatalf("%q -> %q", line, got)
		}
	}
}

func TestWakeTicketSizes(t *testing.T) {
	s := new(Server)
	s.proximity.enabled = true
	for n := 0; n < 40; n++ {
		raw := make([]byte, n)
		for i := range raw {
			raw[i] = byte(255 - i)
		}
		s.dropHeartbeat(Beacon{Session: "A", Proximity: true, WakeTicket: base64.StdEncoding.EncodeToString(raw)})
		if s.wakeAllowed("A") != (n == 16) {
			t.Fatalf("ticket size %d", n)
		}
	}
}

func TestEventRadioNegotiation(t *testing.T) {
	s := new(Server)
	s.set(generate())
	s.proximity.enabled = true
	s.wakeReady = true
	s.wakeCh = make(chan struct{}, 1)
	b := Beacon{Session: "A", Proximity: true, WakeLinked: true, WakeTicket: base64.StdEncoding.EncodeToString(make([]byte, 16)), DropVersion: 1}
	if v := s.dropHeartbeat(b); v["EventRadio"] != "" || s.radio.eventLease {
		t.Fatal("legacy phone must not get an extended lease")
	}
	now := time.Now()
	s.radio.last = now.Add(-20 * time.Second)
	if s.radio.fresh(now) {
		t.Fatal("legacy stale")
	}
	b.EventRadio = true
	if v := s.dropHeartbeat(b); v["EventRadio"] != "1" || !s.radio.eventLease {
		t.Fatal("negotiation")
	}
	s.radio.last = now.Add(-30 * time.Second)
	if !s.radio.fresh(now) || !s.wakeAllowed("A") {
		t.Fatal("idle heartbeat incorrectly expired")
	}
	if _, err := s.beginDrop(DropOffer{Kind: "link", URL: "https://example.com"}); err != nil || len(s.wakeCh) != 1 {
		t.Fatal("sleeping peer must be woken", err)
	}
	s.radio.last = now.Add(-46 * time.Second)
	if s.radio.fresh(now) || s.wakeAllowed("A") {
		t.Fatal("expired event lease")
	}
	b.WakeLinked = false
	if v := s.dropHeartbeat(b); v["EventRadio"] != "" || s.radio.eventLease {
		t.Fatal("no extended lease without GATT")
	}
}
