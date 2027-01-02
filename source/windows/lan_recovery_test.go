package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"
)

func staleLAN(t *testing.T) (*Server, Identity) {
	t.Helper()
	id := generate()
	id.LAN = true
	id.Install = "00000000-0000-0000-0000-000000000001"
	s := new(Server)
	s.set(id)
	s.save = func(Identity) bool { return true }
	s.lanChanged = make(chan struct{}, 1)
	s.lanDemand = make(chan struct{}, 1)
	s.radio.info = Beacon{LAN: true, Session: "old", DropVersion: 1, ClipboardVersion: 1}
	s.radio.quiet = true
	s.radio.last = time.Now().Add(-quietLease - time.Second)
	return s, id
}
func TestLANWaitForAuthenticatedRadio(t *testing.T) {
	s, id := staleLAN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- s.sendLink(ctx, "https://example.com/") }()
	select {
	case <-s.lanDemand:
	case err := <-result:
		t.Fatalf("ended instead of recovering: %v", err)
	case <-ctx.Done():
		t.Fatal("no recovery demand")
	}
	if _, ok := s.radioInfo(); ok {
		t.Fatal("fake online")
	}
	s.mu.Lock()
	if s.drop != nil {
		t.Fatal("offer before fresh status")
	}
	s.mu.Unlock()
	pc, phone := net.Pipe()
	defer phone.Close()
	defer pc.Close()
	phone.SetDeadline(time.Now().Add(2 * time.Second))
	go s.session(&lanChannel{Conn: pc})
	g := aead(id)
	exchange := func(b Beacon) map[string]string {
		c := make([]byte, 32)
		if _, e := io.ReadFull(phone, c); e != nil {
			t.Fatal(e)
		}
		raw, _ := json.Marshal(packet{Install: id.Install, Radio: &b})
		n := make([]byte, 12)
		copy(n, c[:12])
		frame := g.Seal(n, n, raw, append([]byte{1}, c...))
		if e := binary.Write(phone, binary.BigEndian, uint32(len(frame))); e != nil {
			t.Fatal(e)
		}
		if _, e := phone.Write(frame); e != nil {
			t.Fatal(e)
		}
		var size uint32
		if e := binary.Read(phone, binary.BigEndian, &size); e != nil {
			t.Fatal(e)
		}
		out := make([]byte, size)
		if _, e := io.ReadFull(phone, out); e != nil {
			t.Fatal(e)
		}
		plain, e := g.Open(nil, out[:12], out[12:], append(append([]byte{2}, c...), n...))
		if e != nil {
			t.Fatal(e)
		}
		var r map[string]string
		if e = json.Unmarshal(plain, &r); e != nil {
			t.Fatal(e)
		}
		return r
	}
	b := Beacon{Session: "new", DropVersion: 1, ClipboardVersion: 1}
	for i := 0; i < 30; i++ {
		r := exchange(b)
		if r["Drop"] != "" {
			var d DropOffer
			if e := json.Unmarshal([]byte(r["Drop"]), &d); e != nil || d.URL != "https://example.com/" {
				t.Fatal(d, e)
			}
			if d.Bluetooth {
				t.Fatal("Bluetooth fallback")
			}
			b.DropAck = d.ID
			b.DropResult = "ok"
			exchange(b)
			if e := <-result; e != nil {
				t.Fatal(e)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("no offer after reconnect")
}
func TestLANWaitCancelAndPairChange(t *testing.T) {
	for _, reset := range []bool{false, true} {
		s, _ := staleLAN(t)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		result := make(chan error, 1)
		go func() { result <- s.waitLANRadio(ctx) }()
		select {
		case <-s.lanDemand:
		case <-ctx.Done():
			t.Fatal("no demand")
		}
		if reset {
			next := generate()
			next.LAN = true
			s.set(next)
			s.mu.Lock()
			s.dropHeartbeat(Beacon{LAN: true, Session: "other", DropVersion: 1})
			s.mu.Unlock()
		} else {
			cancel()
		}
		if err := <-result; err == nil {
			t.Fatal("continued after cancel or unpair")
		}
		cancel()
	}
}
func TestLANAuthenticatedIdleDeadline(t *testing.T) {
	pc, phone := net.Pipe()
	defer pc.Close()
	defer phone.Close()
	c := &lanChannel{Conn: pc, idle: 35 * time.Millisecond}
	c.markAuthenticated()
	go phone.Write([]byte{1})
	if n, e := c.Read(make([]byte, 1)); n != 1 || e != nil {
		t.Fatal(n, e)
	}
	if lanIdleTimeout >= quietLease || lanIdleTimeout <= 60*time.Second {
		t.Fatal(lanIdleTimeout)
	}
	before := time.Now()
	if _, e := c.Read(make([]byte, 1)); e == nil {
		t.Fatal("idle never closed")
	}
	if time.Since(before) > 200*time.Millisecond {
		t.Fatal("deadline not honoured")
	}
}
func TestLANWakeClosesOnlyPreviouslyAuthenticatedConnection(t *testing.T) {
	s, _ := staleLAN(t)
	pc, phone := net.Pipe()
	defer phone.Close()
	defer pc.Close()
	phone.SetDeadline(time.Now().Add(time.Second))
	c := &lanChannel{Conn: pc}
	s.lanLink = c
	s.mu.Lock()
	s.kickLANLocked()
	s.mu.Unlock()
	if c.auth.Load() {
		t.Fatal("wrong state")
	}
	c.markAuthenticated()
	s.mu.Lock()
	s.kickLANLocked()
	s.mu.Unlock()
	if _, e := phone.Read(make([]byte, 1)); e != io.EOF {
		t.Fatal("stale connection was not interrupted", e)
	}
}
func TestLANRecoveryHealthyTransferAndCoalescedDemand(t *testing.T) {
	s, _ := staleLAN(t)
	pc, phone := net.Pipe()
	defer pc.Close()
	defer phone.Close()
	c := &lanChannel{Conn: pc}
	s.lanLink = c
	c.markAuthenticated()
	s.mu.Lock()
	s.drop = &dropJob{}
	s.kickLANLocked()
	s.kickLANLocked()
	s.kickLANLocked()
	if !c.auth.Load() {
		t.Fatal("interrupted an existing transfer")
	}
	s.mu.Unlock()
	if len(s.lanDemand) != 1 {
		t.Fatal("not coalesced")
	}
	<-s.lanDemand
	s.mu.Lock()
	s.drop = nil
	s.radio.last = time.Now()
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.waitLANRadio(ctx); err != nil || len(s.lanDemand) != 0 || !c.auth.Load() {
		t.Fatal(err, "healthy link interrupted")
	}
}
func TestLANRecoveryTimeoutDoesNotQueueOffer(t *testing.T) {
	s, _ := staleLAN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := s.sendClipboard(ctx, "hello"); err == nil {
		t.Fatal("accepted offline clipboard")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.drop != nil || s.radio.fresh(time.Now()) {
		t.Fatal("fake success")
	}
}
func TestLANWaitDoesNotAffectBluetooth(t *testing.T) {
	s := new(Server)
	s.set(generate())
	if err := s.waitLANRadio(context.Background()); err != nil {
		t.Fatal(err)
	}
}
func TestLANRejectNewPairBeforeOffer(t *testing.T) {
	s, _ := staleLAN(t)
	old := s.lanRequestIdentity()
	next := generate()
	next.LAN = true
	next.Install = "00000000-0000-0000-0000-000000000002"
	s.set(next)
	s.mu.Lock()
	s.dropHeartbeat(Beacon{LAN: true, Session: "new", DropVersion: 1})
	s.mu.Unlock()
	if j, e := s.prepareDropForLAN(DropOffer{Kind: "link"}, nil, false, false, old); e == nil || j != nil {
		t.Fatal("transferred to another pairing")
	}
}
func TestLANWaitFreshLeaseButReconnecting(t *testing.T) {
	s, _ := staleLAN(t)
	s.radio.last = time.Now()
	s.lanCancel = func() {}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- s.waitLANRadio(ctx) }()
	select {
	case <-s.lanDemand:
	case err := <-result:
		t.Fatal("accepted old lease during reconnect", err)
	case <-ctx.Done():
		t.Fatal("no demand")
	}
	pc, phone := net.Pipe()
	defer pc.Close()
	defer phone.Close()
	c := &lanChannel{Conn: pc}
	s.lanMu.Lock()
	s.lanLink = c
	s.lanMu.Unlock()
	s.mu.Lock()
	c.markAuthenticated()
	s.dropHeartbeat(Beacon{LAN: true, Session: "reconnected", DropVersion: 1})
	s.mu.Unlock()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
func TestLANRejectModeSwitchBeforeOffer(t *testing.T) {
	s := new(Server)
	s.set(generate())
	old := s.lanRequestIdentity()
	next := generate()
	next.LAN = true
	next.Install = "00000000-0000-0000-0000-000000000001"
	s.set(next)
	s.mu.Lock()
	s.dropHeartbeat(Beacon{LAN: true, Session: "new", DropVersion: 1})
	s.mu.Unlock()
	if j, e := s.prepareDropForLAN(DropOffer{Kind: "link"}, nil, false, false, old); e == nil || j != nil {
		t.Fatal("cross-mode offer")
	}
}

func TestLANRecoveryRetriesAfterLostDemand(t *testing.T) {
	s, _ := staleLAN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- s.waitLANRadio(ctx) }()
	for i := 0; i < 2; i++ {
		select {
		case <-s.lanDemand:
		case <-time.After(1100 * time.Millisecond):
			t.Fatal("worker still backing off", i)
		}
	}
	cancel()
	if err := <-result; err != context.Canceled {
		t.Fatal(err)
	}
	s.lanMu.Lock()
	defer s.lanMu.Unlock()
	if s.lanWaiters != 0 {
		t.Fatal("fast retry leaked into standby")
	}
}
