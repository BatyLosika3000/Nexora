package main

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func TestDirectPolicy(t *testing.T) {
	for _, test := range []struct {
		enabled, safe bool
		size          int64
		wantBT        bool
	}{
		{true, true, smallFileLimit, true},
		{true, true, smallFileLimit + 1, false},
		{false, true, smallFileLimit + 1, true},
		{true, false, smallFileLimit + 1, true},
	} {
		s := new(Server)
		b := Beacon{Session: "phone", DropVersion: 1, Chunked: true, DirectEnabled: test.enabled, DirectSafe: test.safe}
		s.dropHeartbeat(b)
		j, e := s.prepareDrop(DropOffer{Kind: "file", Size: test.size}, bytes.NewReader(nil), true)
		if e != nil || j.offer.Bluetooth != test.wantBT {
			t.Fatal(test, e)
		}
		if s.publishDirect(j, "ssid", "key", "192.168.11.1") == test.wantBT {
			t.Fatal("unexpected Direct", test)
		}
		if (directReason(b, true) == "") != (test.enabled && test.safe) {
			t.Fatal(test)
		}
	}
}
func TestDirectSessionAndRelease(t *testing.T) {
	s := new(Server)
	b := Beacon{Session: "phone", DropVersion: 1, Chunked: true, DirectEnabled: true, DirectSafe: true}
	s.dropHeartbeat(b)
	j, e := s.prepareDrop(DropOffer{Kind: "file", Size: smallFileLimit + 1}, bytes.NewReader(nil), true)
	if e != nil {
		t.Fatal(e)
	}
	if !s.publishDirect(j, "ssid", "key", "192.168.11.1") {
		t.Fatal("offer")
	}
	var offer DropOffer
	if json.Unmarshal([]byte(s.dropHeartbeat(b)["Drop"]), &offer) != nil || offer.DirectKey != "key" {
		t.Fatal("no offer")
	}
	other := b
	other.Session = "second"
	if s.dropHeartbeat(other)["Drop"] != "" || s.publishDirect(j, "ssid", "key", "") {
		t.Fatal("session")
	}
	s.clearDirect(j)
	if json.Unmarshal([]byte(s.dropHeartbeat(b)["Drop"]), &offer) != nil || offer.DirectKey != "" || offer.DirectSSID != "" {
		t.Fatal("cleanup")
	}
	s.finishDrop(j)
	if s.publishDirect(j, "ssid", "key", "") {
		t.Fatal("cancel")
	}
}
func TestIndependentBTPreferences(t *testing.T) {
	for _, small := range []bool{false, true} {
		for _, large := range []bool{false, true} {
			if bluetoothAllowed(1<<20, small, large) != small || bluetoothAllowed((1<<20)+1, small, large) != large || bluetoothAllowed(40<<20, small, large) != large {
				t.Fatal(small, large)
			}
		}
	}
}
func TestReuseDirectAndExpiry(t *testing.T) {
	s := new(Server)
	b := Beacon{Session: "phone", DropVersion: 1, DirectEnabled: true, DirectSafe: true, ReuseDirect: true}
	s.dropHeartbeat(b)
	newJob := func() *dropJob {
		j, e := s.prepareDrop(DropOffer{Kind: "file", Size: 40 << 20, Token: secret(32)}, bytes.NewReader(nil), false)
		if e != nil {
			t.Fatal(e)
		}
		return j
	}
	ack := func(j *dropJob) {
		b.DirectID, b.DirectState, b.DropAck, b.DropResult = j.offer.ID, "ready", j.offer.ID, "ok"
		if s.dropHeartbeat(b)["DirectHold"] != j.offer.ID {
			t.Fatal("not held on ack")
		}
		b.DropAck = ""
	}
	j := newJob()
	if !s.publishDirect(j, "ssid", "key", "192.168.1.1") {
		t.Fatal("publish")
	}
	ack(j)
	stopped := make(chan bool, 2)
	if !s.parkDirect(j, func() { stopped <- true }, time.Minute) {
		t.Fatal("not parked")
	}
	if s.dropHeartbeat(b)["DirectHold"] != j.offer.ID {
		t.Fatal("not held while idle")
	}
	next := newJob()
	if next.reuseStop == nil || next.offer.DirectKey != "key" || next.offer.DirectLease != j.offer.DirectLease || next.offer.ID == j.offer.ID || next.offer.Token == j.offer.Token {
		t.Fatal("unsafe reuse")
	}
	if s.dropHeartbeat(b)["DirectHold"] != "" {
		t.Fatal("idle after claim")
	}
	ack(next)
	if !s.parkDirect(next, next.reuseStop, 20*time.Millisecond) {
		t.Fatal("second hold")
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("expiry")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idleDirect != nil {
		t.Fatal("expired credentials")
	}
}
func TestDirectLeaseRejectsUnsafePhone(t *testing.T) {
	d := idleDirect{session: "phone", id: "a"}
	b := Beacon{Session: "phone", DirectID: "a", DirectState: "ready", DirectEnabled: true, DirectSafe: true, ReuseDirect: true}
	for i := 0; i < 6; i++ {
		x := b
		switch i {
		case 0:
			x.Session = "other"
		case 1:
			x.DirectID = "b"
		case 2:
			x.DirectState = "lost"
		case 3:
			x.DirectEnabled = false
		case 4:
			x.DirectSafe = false
		case 5:
			x.ReuseDirect = false
		}
		if d.valid(x) {
			t.Fatal(i)
		}
	}
}
func TestQuickDirectAndName(t *testing.T) {
	s := new(Server)
	s.identity.Install = "test-install"
	first := s.directName()
	if len(first) != len("DIRECT-00-PhoneBridge") || s.directName() != first {
		t.Fatal("unstable SSID")
	}
	b := Beacon{Session: "phone", DirectEnabled: true, DirectSafe: true}
	s.dropHeartbeat(b)
	if s.directDelay() != 3*time.Second {
		t.Fatal("cold")
	}
	s.lastDirectSession = b.Session
	if s.directDelay() != 1500*time.Millisecond {
		t.Fatal("warm")
	}
	b.Session = "other"
	s.dropHeartbeat(b)
	if s.directDelay() != 3*time.Second {
		t.Fatal("unrelated session")
	}
	b.NativeCapable = true
	s.dropHeartbeat(b)
	if s.directDelay() != 1500*time.Millisecond {
		t.Fatal("fast P2P")
	}
	b.DirectSafe = false
	s.dropHeartbeat(b)
	if s.directDelay() != 10*time.Second {
		t.Fatal("unsafe P2P")
	}
}
func TestFixedIdleLimit(t *testing.T) {
	s := new(Server)
	b := Beacon{Session: "phone", DropVersion: 1, DirectEnabled: true, DirectSafe: true, ReuseDirect: true, DirectState: "ready", DirectID: "ok"}
	s.dropHeartbeat(b)
	stopped := make(chan bool, 1)
	j := &dropJob{session: b.Session, offer: DropOffer{ID: "ok", DirectKey: "temporary"}}
	if !s.parkDirect(j, func() { stopped <- true }, 20*time.Millisecond) {
		t.Fatal("not held")
	}
	for i := 0; i < 5; i++ {
		s.mu.Lock()
		s.dropHeartbeat(b)
		s.mu.Unlock()
		time.Sleep(8 * time.Millisecond)
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("lease extended despite fixed timeout")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idleDirect != nil {
		t.Fatal("idle network remains")
	}
	if directIdleLimit != 30*time.Second {
		t.Fatal("wrong max TTL")
	}
}
func TestStablePSKAndLease(t *testing.T) {
	s := new(Server)
	s.identity = generate()
	s.identity.Install = "phone-id"
	k := s.directPassword()
	if len(k) != 32 || k != s.directPassword() {
		t.Fatal("unstable PSK")
	}
	s.identity.Install = "other-phone"
	if k == s.directPassword() {
		t.Fatal("same PSK for another installation")
	}
	s.identity.Install = "phone-id"
	s.identity.Token = generate().Token
	if k == s.directPassword() {
		t.Fatal("same PSK after pairing reset")
	}
	b := Beacon{Session: "phone", DropVersion: 1, DirectEnabled: true, DirectSafe: true}
	s.dropHeartbeat(b)
	j, e := s.prepareDrop(DropOffer{Kind: "file", Size: 40 << 20}, bytes.NewReader(nil), false)
	if e != nil || !s.publishDirect(j, "ssid", k, "192.168.10.1") {
		t.Fatal(e)
	}
	lease := j.offer.DirectLease
	if len(lease) != 32 || !s.publishDirect(j, "ssid", k, "192.168.10.2") || j.offer.DirectLease != lease {
		t.Fatal("lease changed during connection")
	}
	s.clearDirect(j)
	if j.offer.DirectLease != "" || !s.publishDirect(j, "ssid", k, "192.168.10.3") || j.offer.DirectLease == lease {
		t.Fatal("lease reused after teardown")
	}
}
func TestP2PNegotiation(t *testing.T) {
	for _, capable := range []bool{false, true} {
		s := new(Server)
		b := Beacon{Session: "phone", DropVersion: 1, DirectEnabled: true, DirectSafe: true, NativeCapable: capable}
		s.dropHeartbeat(b)
		j, e := s.prepareDrop(DropOffer{Kind: "file", Size: 40 << 20, Token: "unique"}, bytes.NewReader(nil), false)
		if e != nil {
			t.Fatal(e)
		}
		if !s.publishDirect(j, "ssid", "psk", "192.168.137.1") || s.nativeActive(j) != capable {
			t.Fatal("mode")
		}
		var o DropOffer
		if json.Unmarshal([]byte(s.dropHeartbeat(b)["Drop"]), &o) != nil || o.NativeP2P != capable {
			t.Fatal("wire mode")
		}
		if s.switchToLegacy(j) != capable {
			t.Fatal("fallback guard")
		}
		if !s.publishDirect(j, "ssid", "psk", "192.168.137.1") || s.nativeActive(j) {
			t.Fatal("fallback loop")
		}
		if json.Unmarshal([]byte(s.dropHeartbeat(b)["Drop"]), &o) != nil || o.NativeP2P || o.DirectKey != "psk" || o.Bluetooth || o.ID != j.offer.ID || o.Token != "unique" {
			t.Fatal("fallback changed transfer")
		}
		s.finishDrop(j)
		if s.switchToLegacy(j) {
			t.Fatal("late fallback")
		}
	}
}
func TestNativeReuse(t *testing.T) {
	s := new(Server)
	b := Beacon{Session: "phone", DropVersion: 1, DirectEnabled: true, DirectSafe: true, NativeCapable: true, ReuseDirect: true, PeerStatus: "linked", DirectState: "ready", DirectID: "a"}
	s.dropHeartbeat(b)
	j := &dropJob{session: b.Session, offer: DropOffer{NativeP2P: true, ID: "a", DirectSSID: "ssid", DirectKey: "psk"}}
	if !s.parkDirect(j, func() {}, time.Minute) {
		t.Fatal("park")
	}
	next, e := s.prepareDrop(DropOffer{Kind: "file", Size: 40 << 20}, bytes.NewReader(nil), false)
	if e != nil || !next.offer.NativeP2P || next.reuseStop == nil || next.offer.ID == "a" {
		t.Fatal("reuse")
	}
	next.reuseStop()
	s.finishDrop(next)
	if !s.parkDirect(j, func() {}, time.Minute) {
		t.Fatal("park again")
	}
	b.PeerStatus = "lost"
	if s.dropHeartbeat(b)["DirectHold"] != "" || s.idleDirect != nil {
		t.Fatal("kept lost peer")
	}
}

func TestPreparedDirectPriority(t *testing.T) {
	b := Beacon{Session: "phone", DropVersion: 1, DirectSafe: true, DirectEnabled: true, LocalIPv4Known: true, LocalIPv4: "192.168.5.8"}
	routes := "192.168.1.1=192.168.1.22"
	src := func(ip string) string {
		if ip == "192.168.1.33" {
			return "192.168.1.22"
		}
		return ""
	}
	if !preferPrepared(b, routes, src) {
		t.Fatal("different networks should prefer prepared Direct")
	}
	same := b
	same.LocalIPv4 = "192.168.1.33"
	if preferPrepared(same, routes, src) {
		t.Fatal("LAN priority lost")
	}
	same.LocalIPv4 = "192.168.1.1"
	if preferPrepared(same, routes, src) {
		t.Fatal("hotspot priority lost")
	}
	same.LocalIPv4Known = false
	if preferPrepared(same, routes, src) {
		t.Fatal("unknown LAN")
	}
	s := new(Server)
	s.dropHeartbeat(b)
	j, e := s.prepareDropMode(DropOffer{Kind: "file", Size: 2 << 20, Addresses: "192.168.1.22"}, bytes.NewReader(nil), false, true)
	if e != nil || !j.fastWarm {
		t.Fatal(e)
	}
	if s.dropHeartbeat(b)["Drop"] != "" {
		t.Fatal("LAN offer exposed before fast Direct")
	}
	if !s.publishDirect(j, "ssid", "key", "192.168.49.1") {
		t.Fatal("publish")
	}
	var o DropOffer
	if json.Unmarshal([]byte(s.dropHeartbeat(b)["Drop"]), &o) != nil || o.DirectSSID != "ssid" {
		t.Fatal("prepared offer missing")
	}
	s.clearDirect(j)
	if s.dropHeartbeat(b)["Drop"] == "" {
		t.Fatal("LAN fallback blocked")
	}
	s.finishDrop(j)
	b.Chunked = true
	s.dropHeartbeat(b)
	small, e := s.prepareDropMode(DropOffer{Kind: "file", Size: 500, Addresses: "192.168.1.22"}, bytes.NewReader(nil), true, true)
	if e != nil || small.fastWarm || !small.offer.Bluetooth {
		t.Fatal("small file policy changed")
	}
}

func TestAdaptiveBLEPower(t *testing.T) {
	p := proximityState{enabled: true}
	now := time.Now()
	tag := p.heartbeat(Beacon{Session: "phone", Proximity: true}, now)
	if p.powerSaving(now) {
		t.Fatal("must start balanced")
	}
	for i := 0; i < 3; i++ {
		p.sample(tag, -50, now.Add(time.Duration(i)*time.Second))
	}
	if !p.powerSaving(now.Add(2 * time.Second)) {
		t.Fatal("must save after discovery")
	}
	if !p.powerSaving(now.Add(8 * time.Second)) {
		t.Fatal("avoid mode churn")
	}
	if p.powerSaving(now.Add(11 * time.Second)) {
		t.Fatal("must recover signal")
	}
	p.reset()
	if p.powerSaving(now.Add(12 * time.Second)) {
		t.Fatal("stale power state")
	}
}

func TestSearchRestart(t *testing.T) {
	b := Beacon{DirectID: "current", ActiveLease: "new", DirectState: "waiting", DirectEnabled: true, DirectSafe: true}
	if !searchingDirect(b, "current", "new") || searchingDirect(b, "current", "old") || searchingDirect(b, "other", "new") {
		t.Fatal("lease guard")
	}
	for _, state := range []string{"ready", "denied", "unavailable", "protected", "lost"} {
		b.DirectState = state
		if searchingDirect(b, "current", "new") {
			t.Fatal(state)
		}
	}
	b.DirectState = "waiting"
	b.DirectSafe = false
	if searchingDirect(b, "current", "new") {
		t.Fatal("unsafe retry")
	}
	if directSearchLimit(false)+directSearchLimit(true) >= 90*time.Second {
		t.Fatal("search budget")
	}
}

func TestPowerHints(t *testing.T) {
	s := new(Server)
	s.set(generate())
	b := Beacon{Session: "phone", DropVersion: 1, DirectEnabled: true, DirectSafe: true, MobileOnly: true}
	if s.dropHeartbeat(b)["ReplyPending"] != "0" || s.directDelay() != 1500*time.Millisecond {
		t.Fatal("idle/mobile")
	}
	s.slots["x"] = &slot{text: "hello", until: time.Now().Add(time.Minute)}
	if s.dropHeartbeat(b)["ReplyPending"] != "1" || s.slots["x"].claimed {
		t.Fatal("hint claimed a reply")
	}
	s.slots["x"].claimed = true
	if s.dropHeartbeat(b)["ReplyPending"] != "0" {
		t.Fatal("already claimed")
	}
	j, e := s.prepareDropMode(DropOffer{Kind: "file", Size: 2 << 20}, bytes.NewReader(nil), false, true)
	if e != nil || s.dropHeartbeat(b)["Preparing"] != "1" {
		t.Fatal("missing fast poll hint")
	}
	s.clearDirect(j)
	if s.dropHeartbeat(b)["Preparing"] != "" {
		t.Fatal("stale hint")
	}
	b.LocalIPv4Known = true
	b.LocalIPv4 = "bad"
	if preferPrepared(b, "", nil) {
		t.Fatal("unknown route")
	}
}
