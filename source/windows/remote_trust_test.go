package main

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// This interface describes what ONLY the local PC settings may do.
type localTrustPolicy interface {
	setRemoteTrust(Identity, bool) error
	remoteRemembered() bool
}

func TestRemoteTrustedOptInAndStorage(t *testing.T) {
	var saved []byte
	s := &Server{save: func(i Identity) bool { saved, _ = json.Marshal(i); return true }}
	id := generate()
	id.Install = "00000000-0000-4000-8000-000000000001"
	s.set(id)
	api, ok := any(s).(localTrustPolicy)
	if !ok {
		t.Fatal("no local persistent paired-phone policy; only a time-limited grant exists")
	}
	if api.remoteRemembered() {
		t.Fatal("old/default pairing was opted in")
	}
	if err := api.setRemoteTrust(id, true); err != nil || !api.remoteRemembered() {
		t.Fatal("one explicit local grant should persist", err)
	}
	var restored Identity
	if json.Unmarshal(saved, &restored) != nil {
		t.Fatal("missing record")
	}
	restarted := new(Server)
	restarted.set(restored)
	if !any(restarted).(localTrustPolicy).remoteRemembered() {
		t.Fatal("did not survive app restart")
	}
	wrong := restored
	wrong.Token = generate().Token
	restarted.set(wrong)
	if any(restarted).(localTrustPolicy).remoteRemembered() {
		t.Fatal("grant survived pairing key rotation")
	}
	wrong = restored
	wrong.Install = "different-phone"
	restarted.set(wrong)
	if any(restarted).(localTrustPolicy).remoteRemembered() {
		t.Fatal("grant followed a different phone")
	}
	s.set(generate())
	if api.remoteRemembered() || api.setRemoteTrust(id, true) == nil {
		t.Fatal("unpair or stale consent")
	}
}

// Keep routine test fixtures small; exercise the real production session entry.
func trustPeer(t *testing.T, s *Server, id Identity) func(any, byte) map[string]string {
	t.Helper()
	pc, phone := net.Pipe()
	t.Cleanup(func() { phone.Close() })
	phone.SetDeadline(time.Now().Add(10 * time.Second))
	go func() {
		defer pc.Close()
		if id.LAN {
			s.session(&lanChannel{Conn: pc})
		} else {
			s.session(pc)
		}
	}()
	return testControlPeer(t, id, phone)
}

// Same real framed link before grant, after grant, after an idle disconnect
// and after revoke. Neither access nor its removal interrupts notifications.
func TestRemoteTrustEffectiveOnExistingAuthenticatedLink(t *testing.T) {
	for _, lan := range []bool{false, true} {
		t.Run(map[bool]string{true: "LAN", false: "Bluetooth"}[lan], func(t *testing.T) {
			id := generate()
			id.LAN = lan
			id.Install = "00000000-0000-4000-8000-000000000001"
			sys := &remoteFixture{folderPath: t.TempDir()}
			var notes atomic.Int32
			s := &Server{remoteSystem: func() remoteNative { return sys }, save: func(Identity) bool { return true }, send: func(n Note) {
				if n.App == "Example" {
					notes.Add(1)
				}
			}}
			s.set(id)
			defer s.stopRemote()
			call := trustPeer(t, s, id)
			media := packet{Install: id.Install, Remote: &remoteRequest{Op: "play"}}
			if call(media, 1)["Error"] != "denied" {
				t.Fatal("not opt-in")
			}
			msg := map[string]any{"Install": id.Install, "ID": "11111111-2222-3333-4444-555555555555", "App": "Example", "Body": "hello"}
			call(msg, 2)
			if err := s.setRemoteTrust(id, true); err != nil {
				t.Fatal(err)
			}
			if call(media, 3)["OK"] != "1" {
				t.Fatal("pre-existing primary link did not honor current opt-in")
			}
			g := s.remote.Load()
			if g == nil {
				t.Fatal("not active")
			}
			if _, timed := g.ctx.Deadline(); timed {
				t.Fatal("standing grant still 15-minute limited")
			}
			if g.handshake(g.id, "other-phone", "", remoteRequest{Op: "play"})["Error"] != "denied" || sys.actions != 1 {
				t.Fatal("wrong installation")
			}
			sys.locked.Store(true)
			if call(media, 4)["Error"] != "denied" || g.ctx.Err() == nil {
				t.Fatal("secure desktop")
			}
			if call(media, 5)["Error"] != "denied" {
				t.Fatal("reconnect while locked")
			}
			sys.locked.Store(false)
			if call(media, 6)["OK"] != "1" || s.remote.Load() == g {
				t.Fatal("no new session after unlock")
			}
			idle := s.remote.Load()
			idle.last.Store(time.Now().Add(-120 * time.Second).Unix())
			select {
			case <-idle.ctx.Done():
			case <-time.After(2300 * time.Millisecond):
				t.Fatal("idle active session not cleared")
			}
			if call(media, 7)["OK"] != "1" || s.remote.Load() == idle {
				t.Fatal("no fresh session after idle")
			}
			active := s.remote.Load()
			if err := s.revokeRemoteTrust(); err != nil || call(media, 8)["Error"] != "denied" || active.ctx.Err() == nil || s.remoteRemembered() {
				t.Fatal("revoke", err)
			}
			msg["ID"] = "11111111-2222-3333-4444-555555555556"
			call(msg, 9)
			if notes.Load() != 2 || sys.actions != 3 {
				t.Fatal("expected 2 ordinary notifications, 3 authorized actions", notes.Load(), sys.actions)
			}
		})
	}
}
func TestRemoteTrustScopedAndFailClosed(t *testing.T) {
	root := t.TempDir()
	sys := &remoteFixture{folderPath: root}
	s := &Server{save: func(Identity) bool { return true }, remoteSystem: func() remoteNative { return sys }}
	id := generate()
	id.Install = "00000000-0000-4000-8000-000000000001"
	s.set(id)
	defer s.stopRemote()
	if s.setRemoteTrust(id, true) != nil {
		t.Fatal("opt in")
	}
	trusted := s.identity
	if s.remoteForRequest(trusted, trusted.Install, "shell") != nil || s.remoteForRequest(id, id.Install, "join") != nil || s.remoteForRequest(trusted, "different-phone", "join") != nil {
		t.Fatal("creation from stale/invalid context")
	}
	g := s.remoteForRequest(trusted, trusted.Install, "join")
	if g == nil {
		t.Fatal("no grant")
	}
	d := &remoteDesk{ctx: g.ctx, g: g, view: "home", icons: map[string]remoteTarget{}}
	if d.approve(scopeUnknown, "anything") || d.approve(255, "new feature") {
		t.Fatal("unknown scope inherited standing permission")
	}
	decodeRemote(t, d, d.handle(remoteRequest{Op: "home"}))
	if err := d.action(remoteRequest{Op: "close", ID: "A"}); err != nil || sys.actions != 1 {
		t.Fatal("ordinary close asked desktop", err)
	}
	if err := d.action(remoteRequest{Op: "inspect", ID: "A"}); err != nil {
		t.Fatal(err)
	}
	d.live = map[string]remoteTarget{"bad": {remoteRow: remoteRow{ID: "bad", Name: "Delete", Kind: "button", Actions: "press"}}}
	if err := d.action(remoteRequest{Op: "press", ID: "bad"}); !errors.Is(err, errRemoteManual) {
		t.Fatal("sensitive control", err)
	}
	if err := d.action(remoteRequest{Op: "picture"}); err != nil {
		t.Fatal("selected window preview", err)
	}
	if d.frame(remoteRequest{Op: "tap", Rev: d.rev})["Error"] != "manual" {
		t.Fatal("unreviewable coordinate click")
	}
	if err := d.allowFolder(root); err != nil {
		t.Fatal("personal root", err)
	}
	if d.allowFolder(filepath.Dir(root)) != errRemoteManual || d.trustedFolder(t.TempDir()) {
		t.Fatal("escaped personal roots")
	}
	bad := filepath.Join(root, "secrets")
	if e := os.Mkdir(bad, 0700); e != nil {
		t.Fatal(e)
	}
	if d.allowFolder(bad) == nil {
		t.Fatal("sensitive folder")
	}
	s.set(generate())
	if s.remoteRemembered() || d.alive() {
		t.Fatal("continued after unpair")
	}
}
func TestRemoteTrustFailingPersistence(t *testing.T) {
	accepted := false
	var saved Identity
	s := &Server{save: func(i Identity) bool {
		if accepted {
			saved = i
		}
		return accepted
	}}
	id := generate()
	id.Install = "paired-phone"
	s.set(id)
	if s.setRemoteTrust(id, true) != errRemoteStore || s.remoteRemembered() {
		t.Fatal("standing enabled despite disk failure")
	}
	accepted = true
	if s.setRemoteTrust(id, true) != nil {
		t.Fatal("enroll")
	}
	accepted = false
	if s.revokeRemoteTrust() != errRemoteStore || s.remoteRemembered() || !s.remotePending() {
		t.Fatal("revoke failure not actionable")
	}
	accepted = true
	if s.revokeRemoteTrust() != nil || saved.trustedRemote() || s.remotePending() {
		t.Fatal("did not retry failed durable revoke")
	}
}

func TestLocalUnpairAndEmergencyRevokeSerialize(t *testing.T) {
	id := generate()
	id.Install = "trusted-install"
	newID := generate()
	entered := make(chan struct{})
	release := make(chan struct{})
	result := make(chan bool, 1)
	var saved Identity
	s := &Server{save: func(v Identity) bool {
		if v.Token == newID.Token {
			close(entered)
			<-release
		}
		saved = v
		return true
	}}
	s.set(id)
	if s.setRemoteTrust(id, true) != nil {
		t.Fatal("setup")
	}
	go func() { result <- s.replacePairing(newID) }()
	<-entered
	done := make(chan error, 1)
	go func() { done <- s.revokeRemoteTrust() }()
	close(release)
	if !<-result || <-done != nil || saved.Token != newID.Token || saved.Install != "" || s.remoteRemembered() {
		t.Fatal("stale pairing saved")
	}
}
