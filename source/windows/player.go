package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func (m mediaSnapshot) positionAt(elapsed time.Duration) int64 {
	pos := m.Position
	if m.Playing && elapsed > 0 && m.Speed > 0 {
		pos += int64(float64(elapsed.Milliseconds()) * m.Speed)
	}
	return max(int64(0), min(m.Duration, pos))
}
func trackTime(ms int64) string {
	seconds := max(int64(0), ms/1000)
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}
func sliderAction(m mediaSnapshot, x float64, seek bool) string {
	if seek {
		if !m.CanSeek || m.Duration <= 0 {
			return ""
		}
		return "seek:" + m.Track + ":" + strconv.FormatInt(int64(math.Round(float64(m.Duration)*max(0, min(1, (x+143)/286)))), 10)
	}
	if !m.CanVolume {
		return ""
	}
	return "volume:" + strconv.Itoa(int(math.Round(100*max(0, min(1, (x-26)/116)))))
}
func seekPosition(action string, m mediaSnapshot) (int64, bool) {
	fields := strings.Split(action, ":")
	if len(fields) != 3 || fields[0] != "seek" || fields[1] != m.Track || len(m.Track) != 36 || !m.CanSeek || m.Duration <= 0 {
		return 0, false
	}
	pos, err := strconv.ParseInt(fields[2], 10, 64)
	return pos, err == nil && pos >= 0 && pos <= m.Duration
}

// A track change can briefly remove or replace the Android media session.
type playerVisibility struct {
	mediaShown, mediaMini bool
	mediaGoneAt, foldAt   time.Time
}

const playerIdleTimeout = 10 * time.Second

func (p *playerVisibility) showFull(now time.Time) {
	p.mediaShown = true
	p.mediaMini = false
	p.activity(now)
}

func (p *playerVisibility) activity(now time.Time) {
	if p.mediaShown && !p.mediaMini {
		p.foldAt = now.Add(playerIdleTimeout)
	}
}

func (p *playerVisibility) minimize() {
	p.mediaMini = p.mediaShown
	p.foldAt = time.Time{}
}

// Only local input extends this deadline. Playback updates arrive even when idle.
func (p *playerVisibility) foldIfIdle(now time.Time, held bool) bool {
	if !p.mediaShown || p.mediaMini {
		return false
	}
	if held || p.foldAt.IsZero() {
		p.activity(now)
		return false
	}
	if now.Before(p.foldAt) {
		return false
	}
	p.minimize()
	return true
}

func (p *playerVisibility) observe(m mediaSnapshot, now time.Time) bool {
	if m.Session == "" && p.mediaShown {
		if p.mediaGoneAt.IsZero() {
			p.mediaGoneAt = now
		}
		return false
	}
	p.mediaGoneAt = time.Time{}
	if m.Session != "" && m.Playing && !p.mediaShown {
		*p = playerVisibility{mediaShown: true}
	}
	return true
}
func (p *playerVisibility) expire(now time.Time) bool {
	if p.mediaGoneAt.IsZero() || now.Sub(p.mediaGoneAt) < 3*time.Second {
		return false
	}
	*p = playerVisibility{}
	return true
}
func playerFrame(mini bool) islandFrame {
	if mini {
		return islandFrame{W: 164, H: 58, Card: 1}
	}
	return islandFrame{W: 416, H: 164, Card: 1}
}
func (m mediaSnapshot) transport() [3]string {
	toggle := "play"
	if m.Playing {
		toggle = "pause"
	}
	return [3]string{"prev", toggle, "next"}
}
func (m mediaSnapshot) miniHit(x, y float64) string {
	if y <= 12 {
		return "expand"
	}
	for i, a := range m.transport() {
		if math.Abs(x-float64(i-1)*48) <= 20 && math.Abs(y-32) <= 20 {
			if m.allows(a) {
				return a
			}
			return ""
		}
	}
	return "expand"
}

// Keep the background attached while the old foreground fades out.
func (p playerVisibility) returnFrame(link bool) islandFrame {
	if p.mediaShown {
		return playerFrame(p.mediaMini)
	}
	return panelCompactFrame(0, 0, link)
}
func popupExitFrame(f islandFrame, ratio float64) islandFrame {
	f.W *= ratio
	f.H *= ratio
	f.Card = 0
	return f
}

// A single layout is sampled in both directions. Controls keep their identity
// and travel between their mini and full positions instead of being replaced.
type playerMorph struct{ Detail, Info, Sliders, Controls float64 }

func playerMorphAt(w, h float64) playerMorph {
	q := max(0, min(1, min((w-164)/252, (h-58)/106)))
	return playerMorph{
		Detail:   q,
		Info:     smoothStep((q - .23) / .65),
		Sliders:  smoothStep((q - .53) / .47),
		Controls: smoothStep((min(w/164, h/58) - .5) / .5),
	}
}

func morphMix(a, b, q float64) float64 { return a + (b-a)*q }

func contentBlend(q float64) (old, next float64) {
	next = islandEase(q)
	return 1 - next, next
}

func mediaTrackChanged(a, b mediaSnapshot) bool {
	return a.Session != b.Session || a.Track != b.Track || a.Title != b.Title || a.Artist != b.Artist || a.Cover != b.Cover
}

// Small clock corrections from periodic device snapshots are absorbed
// gradually; an actual seek or a new track is never delayed.
func mediaPositionCorrection(old, next mediaSnapshot, visual int64) float64 {
	if old.Session != next.Session || old.Track != next.Track || old.Session == "" || math.Abs(float64(visual-next.Position)) > 1500 {
		return 0
	}
	return float64(visual - next.Position)
}
