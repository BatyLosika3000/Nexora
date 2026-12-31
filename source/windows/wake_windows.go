package main

import (
	"context"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

func (s *Server) wakeReport(msg string) {
	s.mu.Lock()
	s.wakeStage = msg
	s.mu.Unlock()
}
func (s *Server) wakeLoop(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	failures := 0
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		s.mu.Lock()
		addr, kind, session := s.proximity.address, s.proximity.kind, s.proximity.session
		ok := s.proximity.fresh(time.Now()) && s.wakeAllowed(session) && addr != 0
		s.mu.Unlock()
		if !ok {
			continue
		}
		s.wakeReport(localText("подключение…"))
		started := time.Now()
		s.wakeSession(ctx, session, addr, kind)
		if time.Since(started) > 30*time.Second {
			failures = 0
		}
		delay := wakeRetryDelay(failures)
		failures++
		s.mu.Lock()
		if s.wakeStage == localText("подключение…") || s.wakeStage == localText("ожидание подтверждения") {
			s.wakeStage = localText("соединение прервано")
		}
		s.wakeStage += localText(" · автоматическое восстановление")
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
func (s *Server) wakeSession(parent context.Context, session string, addr uint64, kind string) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	radio, err := openRadio(radioGatt, strconv.FormatUint(addr, 10), kind)
	if err != nil {
		s.wakeReport("WinRT: " + err.Error())
		return
	}
	defer func() { cancel(); radio.stop() }()
	ack := make(chan bool, 1)
	go func() {
		defer close(ack)
		var stream *bleStream
		for line := range radio.lines {
			switch {
			case line == "PIPE":
				if stream != nil {
					return
				}
				stream = &bleStream{ctx: ctx, chunks: make(chan []byte, 64), send: radio.send}
				go func(b *bleStream) { s.session(b); cancel() }(stream)
				continue
			case line == "LEGACY":
				continue
			case strings.HasPrefix(line, "RX "):
				if stream == nil {
					return
				}
				chunk, e := base64.StdEncoding.DecodeString(line[3:])
				if e != nil {
					return
				}
				select {
				case stream.chunks <- chunk:
				case <-ctx.Done():
					return
				default:
					return
				}
				continue
			}
			if msg := wakeDiagnostic(line); msg != "" {
				s.wakeReport(msg)
			}
			select {
			case ack <- line == "OK":
			case <-ctx.Done():
				return
			}
		}
	}()
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.wakeCh = ch
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.wakeCh = nil
		s.wakeReady = false
		if s.radio.info.bleData {
			s.radio.quiet = false
		}
		s.mu.Unlock()
	}()
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	last := ""
	subscribed := false
	for {
		s.mu.Lock()
		ok := s.wakeAllowed(session)
		ticket := s.radio.info.WakeTicket
		s.mu.Unlock()
		if !ok {
			return
		}
		if ticket != last {
			if e := radio.send(ticket); e != nil {
				s.wakeReport(e.Error())
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(25 * time.Second):
				s.wakeReport(localText("нет ответа от Windows за 25 с"))
				return
			case good := <-ack:
				if !good {
					return
				}
			}
			last = ticket
			s.mu.Lock()
			if !s.wakeAllowed(session) {
				s.mu.Unlock()
				return
			}
			s.wakeReady = true
			if !subscribed && s.radio.info.Eco {
				subscribed = true
				if radio.send("SUB") != nil {
					s.mu.Unlock()
					return
				}
			}
			s.wakeStage = localText("ожидание подтверждения")
			ticker.Reset(12 * time.Second)
			s.mu.Unlock()
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-ack:
				return
			case <-ticker.C:
				s.mu.Lock()
				alive := s.wakeAllowed(session) && s.radio.info.WakeLinked
				legacy := !s.radio.info.Eco
				rotated := s.radio.info.WakeTicket != last
				s.mu.Unlock()
				if !alive {
					return
				}
				if rotated && legacy {
					break
				}
				continue
			case <-ch:
				// A GATT write rotates the ticket before the classic heartbeat.
				// Coalesce rings until that new ticket arrives instead of losing
				// a command that arrives between the write and the heartbeat.
				deadline := time.Now().Add(5 * time.Second)
				for {
					s.mu.Lock()
					fresh := s.wakeAllowed(session)
					rotated := s.radio.info.WakeTicket != last
					s.mu.Unlock()
					if !fresh {
						return
					}
					if rotated {
						break
					}
					if time.Now().After(deadline) {
						s.wakeReport(localText("нет нового билета GATT"))
						return
					}
					select {
					case <-ctx.Done():
						return
					case <-ack:
						return
					case <-time.After(100 * time.Millisecond):
					}
				}
			}
			break
		}
	}
}
