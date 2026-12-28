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
