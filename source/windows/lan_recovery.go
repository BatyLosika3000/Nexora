package main

import (
	"context"
	"fmt"
	"time"
)

// Called under Server.mu. The existing LAN worker owns the only connection.
// Interrupt only a previously authenticated, stale idle channel, not an
// in-progress reconnect or live transfer. Repeated demand is coalesced.
func (s *Server) kickLANLocked() {
	if !s.identity.LAN {
		return
	}
	s.lanMu.Lock()
	defer s.lanMu.Unlock()
	if c := s.lanLink; c != nil && s.drop == nil && s.upload == nil {
		if !c.auth.Load() {
			// Shorten the first read only. markAuthenticated restores the idle
			// timeout under the same server lock. Repeated demand must not extend it.
			if !c.expedited {
				c.expedited = true
				c.SetReadDeadline(time.Now().Add(2400 * time.Millisecond))
			}
		} else if !s.radio.fresh(time.Now()) {
			c.auth.Store(false)
			c.Close()
		}
	}
	select {
	case s.lanDemand <- struct{}{}:
	default:
	}
}

// Do not switch to a different pairing between wait and offer creation.
func (s *Server) lanRequestIdentity() *Identity {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.identity
	return &id
}
func (s *Server) sameLANLocked(id *Identity) bool {
	return id == nil || (s.identity.Token == id.Token && s.identity.Install == id.Install && s.identity.LAN == id.LAN)
}

// A worker can be reconnecting while its previous status is still within the
// 135s lease. An offer needs the new authenticated TCP radio, not that grace
// interval. Calls in pure protocol tests without a worker use the radio alone.
func (s *Server) lanRadioReadyLocked() bool {
	if !s.radio.info.LAN || s.radio.info.Session == "" || !s.radio.fresh(time.Now()) {
		return false
	}
	s.lanMu.Lock()
	defer s.lanMu.Unlock()
	return s.lanCancel == nil || (s.lanLink != nil && s.lanLink.auth.Load())
}

func (s *Server) lanNeedsRecovery() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.identity.LAN && !s.lanRadioReadyLocked()
}

// These entry points already run inside operation goroutines, not UI timers.
// Wait for fresh authenticated Radio, preserve current pairing, never fake green.
func (s *Server) waitLANRadio(ctx context.Context) error {
	s.mu.Lock()
	id := s.identity
	if !id.LAN || s.lanRadioReadyLocked() {
		s.mu.Unlock()
		return ctx.Err()
	}
	if id.Install == "" {
		s.mu.Unlock()
		return fmt.Errorf("%s", localText("Открой Nexora на телефоне и включи автосвязь"))
	}
	if err := ctx.Err(); err != nil {
		s.mu.Unlock()
		return err
	}
	s.lanMu.Lock()
	s.lanWaiters++
	s.lanMu.Unlock()
	defer func() { s.lanMu.Lock(); s.lanWaiters--; s.lanMu.Unlock() }()
	s.kickLANLocked()
	nextKick := time.Now().Add(600 * time.Millisecond)
	s.mu.Unlock()
	wait, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-wait.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%s", localText("Телефон не отвечает по локальной сети. Проверь Wi-Fi и автосвязь Nexora."))
		case <-tick.C:
		}
		s.mu.Lock()
		same := s.sameLANLocked(&id)
		fresh := s.lanRadioReadyLocked()
		if same && !fresh && time.Now().After(nextKick) {
			s.kickLANLocked()
			nextKick = time.Now().Add(600 * time.Millisecond)
		}
		s.mu.Unlock()
		if !same {
			return fmt.Errorf("%s", localText("Открой Nexora на телефоне и включи автосвязь"))
		}
		if fresh {
			return ctx.Err()
		}
	}
}
