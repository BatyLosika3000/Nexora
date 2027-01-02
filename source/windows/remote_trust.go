package main

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"path/filepath"
	"time"
)

var errRemoteManual = errors.New("manual")
var errRemoteStore = errors.New("remote consent could not be saved")

// This is ONLY a selector within the local, protected pairing record; it is
// not an authentication credential. Existing frame authentication and the
// pinned installation ID remain mandatory before the request reaches here.
func (id Identity) trustTag() string {
	if id.Install == "" || len(id.Token) != 43 {
		return ""
	}
	sum := sha256.Sum256([]byte("Nexora.Screen.LocalConsent.v1\x00" + id.Install + "\x00" + id.Token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
func (id Identity) trustedRemote() bool {
	return id.RemoteTrust != "" && id.RemoteTrust == id.trustTag()
}
func (s *Server) remoteRemembered() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.identity.trustedRemote()
}
func (s *Server) signalRemoteStatus() {
	select {
	case s.remoteUpdates <- struct{}{}:
	default:
	}
}

// Only the Windows owner's settings UI can enroll. Persist atomically through
// the existing DPAPI identity writer, keep old users opt-out on upgrade, and
// recheck the same pairing after the local confirmation UI returns.
func (s *Server) setRemoteTrust(expected Identity, enable bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if expected != s.identity || expected.Install == "" || expected.trustTag() == "" {
		return errDenied
	}
	next := s.identity
	if enable {
		next.RemoteTrust = next.trustTag()
	} else {
		next.RemoteTrust = ""
	}
	if next == s.identity && !s.remoteRevokePending {
		if !enable {
			s.stopRemote()
		}
		return nil
	}
	if s.save == nil || !s.save(next) {
		if !enable {
			s.identity = next
			s.remoteRevokePending = true
			s.stopRemote()
		} // fail closed until restart; local UI reports disk failure
		return errRemoteStore
	}
	s.identity = next
	s.remoteRevokePending = false
	s.stopRemote()
	return nil
}
func (s *Server) revokeRemoteTrust() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopRemote() // revoke in-flight operations before disk I/O
	if s.identity.RemoteTrust == "" && !s.remoteRevokePending {
		return nil
	}
	s.identity.RemoteTrust = ""
	s.remoteRevokePending = true
	if s.save == nil || !s.save(s.identity) {
		return errRemoteStore
	}
	s.remoteRevokePending = false
	return nil
}

// Called only on the already authenticated and installation-checked primary
// link. Idle sessions may expire normally. Lazy creation avoids a clipboard,
// capture or polling process while an enrolled phone is away.
func (s *Server) remoteForRequest(id Identity, install, op string) *remoteGrant {
	if install == "" || id.Install != install {
		return nil
	}
	s.mu.Lock()
	if id != s.identity {
		s.mu.Unlock()
		return nil
	}
	g := s.remote.Load()
	if g != nil && g.ctx.Err() == nil {
		s.mu.Unlock()
		return g
	}
	if g != nil {
		s.remote.CompareAndSwap(g, nil)
	}
	factory := s.remoteSystem
	eligible := id.trustedRemote() && factory != nil && (op == "join" || mediaVerb(op))
	s.mu.Unlock()
	if !eligible {
		return nil
	}
	sys := factory()
	if sys == nil {
		return nil
	}
	// Rechecks current pairing/setting under the same mutex after platform lookup.
	s.startRemote(id, sys)
	g = s.remote.Load()
	if g == nil || g.id != id || g.ctx.Err() != nil {
		return nil
	}
	return g
}

// Classify at call sites; adding a new request never inherits blanket consent.
type remoteScope uint8

const (
	scopeUnknown remoteScope = iota
	scopeField
	scopePicture
	scopeLaunch
	scopeClose
	scopeTabClose
	scopeFolder
	scopeReveal
	scopeCreate
	scopeShow
	scopeDownload
	scopeFileChange
)

func (scope remoteScope) standing() bool {
	switch scope {
	case scopeField, scopePicture, scopeLaunch, scopeClose, scopeTabClose, scopeFolder, scopeReveal, scopeCreate, scopeShow, scopeDownload, scopeFileChange:
		return true
	}
	return false
}

// A persistent grant covers the paired owner's personal folders, not entire
// volumes or another user's profile. Roots originate on the PC, never on wire.
func (d *remoteDesk) trustedFolder(dir string) bool {
	if !d.g.id.trustedRemote() {
		return true
	}
	for _, root := range d.g.native.roots() {
		root = filepath.Clean(root)
		if !filepath.IsAbs(root) || filepath.Dir(root) == root {
			continue
		}
		if rel, err := filepath.Rel(root, dir); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

func (s *Server) remotePending() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.remoteRevokePending }

// Owned only by the desktop dashboard dispatcher. Consume on any attempt.
type remoteConsent struct {
	id          Identity
	mode, nonce string
	until       time.Time
}

func (c *remoteConsent) take(mode, nonce string, id Identity, now time.Time) bool {
	old := *c
	*c = remoteConsent{}
	return nonce != "" && old.nonce == nonce && (mode == "on" || mode == "always") && old.mode == mode && now.Before(old.until) && id == old.id && id.trustTag() != ""
}
