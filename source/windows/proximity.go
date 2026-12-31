package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"time"
)

const defaultNearRSSI = -67
const proximityFreshness = 12 * time.Second
const proximityCalibrationMargin = 3
const proximityMinSamples = 3

func (p *proximityState) enterThreshold() int {
	if p.threshold == 0 || p.threshold-proximityCalibrationMargin > defaultNearRSSI {
		return defaultNearRSSI
	}
	return p.threshold - proximityCalibrationMargin
}
func (p *proximityState) fresh(now time.Time) bool {
	return p.enabled && p.samples > 0 && now.Sub(p.last) < proximityFreshness
}
func (p *proximityState) position(now time.Time) string {
	if !p.fresh(now) {
		return localText("ожидание маяка")
	}
	if p.samples < proximityMinSamples {
		return localText("уточняю близость")
	}
	if p.nearby(now) {
		return localText("рядом")
	}
	return localText("далеко")
}

// All fields are protected by Server.mu. The advertisement token is sent only
// through the authenticated Bluetooth channel, and is rotated periodically.
type proximityState struct {
	address                         uint64
	kind                            string
	enabled                         bool
	threshold                       int
	session, tag                    string
	issued, last, sampleAt, arrival time.Time
	rssi                            int
	filtered                        float64
	samples                         int
	near                            bool
	lowPower                        bool
}

func (p *proximityState) reset() {
	enabled, threshold := p.enabled, p.threshold
	*p = proximityState{enabled: enabled, threshold: threshold}
}
func (p *proximityState) heartbeat(b Beacon, now time.Time) string {
	if !p.enabled || !b.Proximity || b.Session == "" {
		p.reset()
		return ""
	}
	if p.session != b.Session {
		p.reset()
		p.session = b.Session
	}
	rotation := 60 * time.Second
	if b.EventRadio && b.WakeLinked {
		rotation = 3 * time.Minute
	}
	if p.tag == "" || now.Sub(p.issued) >= rotation {
		var token [16]byte
		if _, err := rand.Read(token[:]); err != nil {
			p.reset()
			return ""
		}
		// A recognizable prefix is used only for diagnostics. The complete rotating
		// value is still matched against the paired phone's current token.
		token[0], token[1] = 0x50, 0x42
		token[6] = (token[6] & 0x0f) | 0x40
		token[8] = (token[8] & 0x3f) | 0x80
		p.tag, p.issued = base64.RawURLEncoding.EncodeToString(token[:]), now
	}
	return p.tag
}
func (p *proximityState) sample(tag string, dbm int, now time.Time) {
	if !p.enabled || tag == "" || tag != p.tag || dbm > -10 || dbm < -110 {
		return
	}
	if now.Sub(p.last) >= proximityFreshness {
		p.samples = 0
		p.near = false
	}
	// At most one sample per 700 ms: bursts must not count as sustained presence.
	if !p.sampleAt.IsZero() && now.Sub(p.sampleAt) < 700*time.Millisecond {
		return
	}
	p.last, p.sampleAt = now, now
	p.rssi = dbm
	if p.samples == 0 {
		p.filtered = float64(dbm)
	} else {
		p.filtered = .65*p.filtered + .35*float64(dbm)
	}
	p.samples++
	threshold := p.enterThreshold()
	if p.samples >= proximityMinSamples && p.filtered >= float64(threshold) {
		if !p.near {
			p.arrival = now
		}
		p.near = true
	}
	if p.filtered < float64(threshold-10) {
		p.near = false
	}
}
func (p *proximityState) nearby(now time.Time) bool {
	return p.fresh(now) && p.near
}

// UUID text from Windows uses canonical byte order; Android constructs the
// UUID from the same two big-endian longs. Do not use GUID.ToByteArray().
func proximityUUIDToken(uuid string) string {
	raw, e := hex.DecodeString(uuid)
	if e != nil || len(raw) != 16 || raw[0] != 0x50 || raw[1] != 0x42 {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// Keep the proven balanced advertisement mode until the receiver sees a
// stable signal, then reduce advertising frequency. Fall back on missing RSSI.
func (p *proximityState) powerSaving(now time.Time) bool {
	if !p.enabled || !p.fresh(now) || now.Sub(p.last) > 8*time.Second {
		p.lowPower = false
	}
	if p.samples >= proximityMinSamples && p.fresh(now) && now.Sub(p.last) < 3*time.Second {
		p.lowPower = true
	}
	return p.lowPower
}
