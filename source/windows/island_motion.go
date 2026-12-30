package main

import (
	"math"
	"time"
)

// Shared, finite-duration motion for all edge-attached surfaces. A retarget
// samples the actual current geometry, so bursts/reversal never reset to zero.
const (
	islandOpen       = 280 * time.Millisecond
	islandExpand     = 300 * time.Millisecond
	islandCenter     = 320 * time.Millisecond
	islandRemove     = 200 * time.Millisecond
	islandResult     = 300 * time.Millisecond
	islandCall       = 300 * time.Millisecond
	islandClose      = 420 * time.Millisecond
	islandBackground = 0x29263c
	islandRaised     = 0x37334b
	islandButton     = 0x4c4569
	islandAccent     = 0xc3b3ff
	islandInk        = 0xf6f1ff
	islandMuted      = 0xc5bdd9
	islandGreen      = 0x78d5a5
	islandRed        = 0xf28a9b
)

type islandFrame struct{ W, H, Card, Badge float64 }
type islandMotion struct {
	from, to, velocity islandFrame
	start              time.Time
	duration           time.Duration
	balanced           bool
}

func islandEase(t float64) float64 {
	t = max(0, min(1, t))
	return t * t * t * (10 + t*(-15+6*t))
}
func (m islandMotion) sample(now time.Time) (islandFrame, bool) {
	if m.duration <= 0 || now.Sub(m.start) >= m.duration {
		return m.to, false
	}
	t := max(0, min(1, float64(now.Sub(m.start))/float64(m.duration)))
	// Smooth acceleration and a long, damped settling tail.
	u := 1 - t
	q := t * t * (10 + t*(-20+t*(15-4*t)))
	if m.balanced {
		q = islandEase(t)
	}
	v := t * u * u * u * u
	mix := func(a, b, vel float64) float64 { return a + (b-a)*q + vel*v }
	return islandFrame{mix(m.from.W, m.to.W, m.velocity.W), mix(m.from.H, m.to.H, m.velocity.H), mix(m.from.Card, m.to.Card, m.velocity.Card), mix(m.from.Badge, m.to.Badge, m.velocity.Badge)}, true
}
func (m *islandMotion) retarget(now time.Time, to islandFrame, duration time.Duration, reduce bool) {
	if m.to == to && !reduce {
		return
	}
	from, moving := m.sample(now)
	vel := islandFrame{}
	if moving && duration > 0 && m.duration > 0 {
		t := max(0, min(1, float64(now.Sub(m.start))/float64(m.duration)))
		f := func(a, b, v, target, current float64) float64 {
			d := target - current
			if d == 0 {
				return 0
			}
			u := 1 - t
			slope := 20 * t * u * u * u
			if m.balanced {
				slope = 30 * t * t * u * u
			}
			rate := ((b-a)*slope + v*u*u*u*(1-5*t)) * float64(duration) / float64(m.duration)
			return d * max(0, min(2.5, rate/d))
		}
		vel = islandFrame{f(m.from.W, m.to.W, m.velocity.W, to.W, from.W), f(m.from.H, m.to.H, m.velocity.H, to.H, from.H), f(m.from.Card, m.to.Card, m.velocity.Card, to.Card, from.Card), f(m.from.Badge, m.to.Badge, m.velocity.Badge, to.Badge, from.Badge)}
	}
	if reduce {
		duration = 0
	}
	*m = islandMotion{from: from, to: to, velocity: vel, start: now, duration: duration, balanced: from.H > 0}
}
func (m *islandMotion) seed(f islandFrame) { *m = islandMotion{from: f, to: f} }

func islandCompactFrame(count, apps int) islandFrame {
	if count <= 0 {
		return islandFrame{}
	}
	return islandFrame{W: 80 + float64(min(3, max(1, apps)))*34, H: 42, Badge: 1}
}
func islandCardFrame(n *edgeEvent) islandFrame {
	if n == nil {
		return islandFrame{}
	}
	if n.Note.Kind == "media" {
		return playerFrame(false)
	}
	if n.progress {
		return transferFrame()
	}
	if n.Note.Kind == "call" {
		return islandFrame{W: 416, H: 88, Card: 1}
	}
	if n.FileCount > 0 || n.action != nil {
		return islandFrame{W: 426, H: 80, Card: 1}
	}
	return islandFrame{W: 398, H: 78, Card: 1}
}

func islandPulse(t time.Duration, reduce bool) float64 {
	if reduce || t < 0 || t >= islandCall {
		return 0
	}
	return math.Sin(math.Pi * float64(t) / float64(islandCall))
}
func islandProgress(msg string) int {
	// Both upload and download use a known integer followed by a percent sign.
	for i := range msg {
		if msg[i] != '%' {
			continue
		}
		j := i
		for j > 0 && msg[j-1] >= '0' && msg[j-1] <= '9' {
			j--
		}
		if j == i {
			continue
		}
		n := 0
		for k := j; k < i; k++ {
			n = n*10 + int(msg[k]-'0')
			if n > 100 {
				break
			}
		}
		if n <= 100 {
			return n
		}
	}
	return -1
}

func islandAppNotes(list []*edgeEvent) []Note {
	var out []Note
	seen := map[string]bool{}
	for i := len(list) - 1; i >= 0 && len(out) < 3; i-- {
		n := list[i].Note
		if seen[n.App] {
			continue
		}
		seen[n.App] = true
		out = append(out, n)
	}
	return out
}

// These are presentation values. The last notification can lose its action
// immediately without erasing the still-visible pixels of a shrinking panel.
func surfaceOpacity(h float64) float64 { return smoothStep((h - 7) / 29) }
func badgeOpacity(h float64) float64   { return smoothStep((h - 19) / 22) }
func transferFrame() islandFrame       { return islandFrame{W: 420, H: 74, Card: 1} }
