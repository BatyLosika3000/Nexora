package main

import (
	"testing"
	"time"
)

func TestPrewarmOnlyWhenNoSharedNetwork(t *testing.T) {
	b := Beacon{Session: "phone", DirectEnabled: true, DirectSafe: true, WiFiIPv4Known: true, LocalIPv4Known: true, LocalIPv4: "10.16.0.4", MobileOnly: true}
	p := prewarmState{enabled: true, paired: true, linked: true, nearby: true, online: true, age: time.Second, beacon: b}
	ips := "192.168.245.178"
	routes := "192.168.245.1=192.168.245.178"
	physical := func(host string) string {
		switch host {
		case "192.168.245.138", "192.168.245.1":
			return ips
		}
		return ""
	}
	onLink := physical
	reason := func(p prewarmState) string { return p.reason(ips, routes, physical, onLink) }
	if v := reason(p); v != "" {
		t.Fatal("mobile prep blocked", v)
	}
	for _, test := range []struct {
		name string
		vary func(*prewarmState)
	}{
		{"same Wi-Fi", func(p *prewarmState) {
			p.beacon.WiFiIPv4 = "192.168.245.138"
			p.beacon.LocalIPv4 = "192.168.245.138"
			p.beacon.MobileOnly = false
		}},
		{"same Wi-Fi even though local list is stale", func(p *prewarmState) { p.beacon.WiFiIPv4 = "192.168.245.138" }},
		{"phone hotspot", func(p *prewarmState) { p.beacon.LocalIPv4 = "10.16.0.4,192.168.245.1" }},
		{"on-link ethernet or hotspot", func(p *prewarmState) { p.beacon.LocalIPv4 = "192.168.245.138" }},
		{"unknown Wi-Fi", func(p *prewarmState) { p.beacon.WiFiIPv4Known = false }},
		{"unknown local IP", func(p *prewarmState) { p.beacon.LocalIPv4Known = false }},
		{"invalid address", func(p *prewarmState) { p.beacon.LocalIPv4 = "invalid" }},
		{"unsafe uplink", func(p *prewarmState) { p.beacon.DirectSafe = false }},
		{"disabled Direct", func(p *prewarmState) { p.beacon.DirectEnabled = false }},
		{"disabled preparation", func(p *prewarmState) { p.enabled = false }},
		{"no GATT", func(p *prewarmState) { p.linked = false }},
		{"phone far", func(p *prewarmState) { p.nearby = false }},
		{"unpaired", func(p *prewarmState) { p.paired = false }},
		{"offline", func(p *prewarmState) { p.online = false }},
		{"stale status", func(p *prewarmState) { p.age = prewarmFreshness }},
	} {
		t.Run(test.name, func(t *testing.T) {
			q := p
			test.vary(&q)
			if reason(q) == "" {
				t.Fatal("unexpected background Direct")
			}
		})
	}
	q := p
	q.beacon.LocalIPv4 = "192.168.5.8"
	q.beacon.WiFiIPv4 = "192.168.5.8"
	q.beacon.MobileOnly = false
	if reason(q) != "" {
		t.Fatal("different safe Wi-Fi blocked", reason(q))
	}
	if p.reason("", routes, physical, onLink) == "" {
		t.Fatal("unknown PC network permitted")
	}
	if p.reason(ips, routes, nil, onLink) == "" {
		t.Fatal("unknown adapter permitted")
	}
}

func TestPrewarmSnapshotDoesNotMistakeOtherSessionOrActiveTransfer(t *testing.T) {
	now := time.Now()
	s := new(Server)
	s.identity = Identity{Install: "paired"}
	s.prewarmEnabled = true
	s.wakeReady = true
	s.radio.info = Beacon{Session: "current", WakeLinked: true, Proximity: true}
	s.radio.last = now
	s.proximity = proximityState{enabled: true, session: "different", near: true, samples: 3, last: now}
	p, busy := s.prewarmSnapshot(now)
	if p.nearby || busy {
		t.Fatal(p, busy)
	}
	s.proximity.session = "current"
	s.drop = &dropJob{}
	p, busy = s.prewarmSnapshot(now)
	if !p.nearby || !p.linked || !busy {
		t.Fatal(p, busy)
	}
	s.wakeReady = false
	p, _ = s.prewarmSnapshot(now)
	if p.linked {
		t.Fatal("stale GATT")
	}
}

func TestNearArrivalThenFastTransfer(t *testing.T) {
	now := time.Now()
	b := Beacon{Session: "phone", Proximity: true, WakeLinked: true, DirectEnabled: true, DirectSafe: true, WiFiIPv4Known: true, LocalIPv4Known: true, LocalIPv4: "10.16.0.4", MobileOnly: true}
	s := new(Server)
	s.identity = Identity{Install: "paired"}
	s.prewarmEnabled = true
	s.wakeReady = true
	s.radio.heartbeat(b)
	s.radio.quiet = true
	s.proximity.enabled = true
	tag := s.proximity.heartbeat(b, now)
	for i := 0; i < 3; i++ {
		at := now.Add(time.Duration(i-2) * time.Second)
		s.proximity.sample(tag, -50, at)
		p, _ := s.prewarmSnapshot(at)
		if p.approaching(at) != (i == 2) {
			t.Fatal("approach", i)
		}
	}
	for i := 1; i <= 30; i++ {
		at := now.Add(time.Duration(i) * time.Second)
		s.proximity.sample(tag, -50, at)
		p, _ := s.prewarmSnapshot(at)
		if !p.present() || p.approaching(at) != (i < 12) {
			t.Fatal("stationary", i)
		}
	}
	// Move the simulation clock back to the real transfer time.
	s.proximity.last = now
	s.proximity.arrival = now.Add(-time.Minute)
	oldPhysical, oldLocal := physicalWiFiSource, localWiFiSource
	defer func() { physicalWiFiSource, localWiFiSource = oldPhysical, oldLocal }()
	physicalWiFiSource = func(host string) string {
		if host == "192.168.245.1" {
			return "192.168.245.178"
		}
		return ""
	}
	localWiFiSource = physicalWiFiSource
	fast := func() bool { return s.nearbyDirect(b, "192.168.245.178", "192.168.245.1=192.168.245.178") }
	if !fast() {
		t.Fatal("near phone should skip cold route delay after standby")
	}
	s.radio.last = now.Add(-4 * time.Second)
	if fast() {
		t.Fatal("stale route")
	}
	s.radio.last = now
	b.LAN = true
	if fast() {
		t.Fatal("LAN only")
	}
	b.LAN = false
	b.DirectSafe = false
	if fast() {
		t.Fatal("unsafe uplink")
	}
	b.DirectSafe = true
	b.LocalIPv4 = "192.168.245.1"
	if fast() {
		t.Fatal("phone is the hotspot")
	}
	b.LocalIPv4 = "10.16.0.4"
	s.proximity.session = "other"
	if fast() {
		t.Fatal("different phone")
	}
	s.proximity.session = b.Session
	s.proximity.near = false
	if fast() {
		t.Fatal("far")
	}
	s.proximity.near = true
	s.prewarmEnabled = false
	if fast() {
		t.Fatal("preparation disabled")
	}
}
