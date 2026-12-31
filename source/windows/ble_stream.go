package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"time"
)

// GATT only transports bytes. The existing ControlFrame challenge, peer
// authorization, replay protection and response binding remain mandatory.
type bleStream struct {
	ctx    context.Context
	send   func(string) error
	chunks chan []byte
	rest   []byte
	next   uint16
	used   int
}

func (b *bleStream) Write(p []byte) (int, error) {
	if b.ctx.Err() != nil {
		return 0, b.ctx.Err()
	}
	if len(p) < 1 || len(p) > 32772 {
		return 0, io.ErrShortWrite
	}
	if err := b.send("D" + base64.StdEncoding.EncodeToString(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}
func (b *bleStream) Read(p []byte) (int, error) {
	if len(b.rest) == 0 {
		select {
		case <-b.ctx.Done():
			return 0, b.ctx.Err()
		case part := <-b.chunks:
			if len(part) < 3 || len(part) > 512 {
				return 0, io.ErrUnexpectedEOF
			}
			tag := binary.BigEndian.Uint16(part)
			if tag&32767 != b.next {
				return 0, errors.New("BLE sequence")
			}
			b.next++
			b.used += len(part) - 2
			if b.used > 32772 {
				return 0, errors.New("BLE size")
			}
			if tag&32768 != 0 {
				b.next = 0
				b.used = 0
			}
			b.rest = part[2:]
		}
	}
	n := copy(p, b.rest)
	b.rest = b.rest[n:]
	return n, nil
}

const quietLease = 135 * time.Second

func (s *Server) quietMode(b Beacon, out map[string]string) {
	if !b.Eco || b.Session == "" {
		return
	}
	if b.LAN && out["LanEvents"] == "1" || !b.LAN && b.bleData && out["EventRadio"] == "1" {
		s.radio.quiet = true
		out["Eco"] = "1"
		if !b.LAN && !s.prewarmEnabled {
			out["PauseBeacon"] = "1"
		}
	}
}
func (s *Server) phoneState() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.radio.info
	if !s.radio.fresh(time.Now()) || !b.Eco {
		return nil
	}
	return map[string]any{"ble": b.bleData && s.wakeReady, "percent": b.Battery, "charging": b.Charging, "locked": b.Locked, "eco": s.radio.quiet}
}
