package main

import (
	"strings"
	"testing"
	"time"
)

func TestTrackSeekAndSync(t *testing.T) {
	m := mediaSnapshot{Session: strings.Repeat("a", 36), Track: strings.Repeat("b", 36), Playing: true, CanSeek: true, Duration: 240000, Position: 30000, Speed: 1.5}
	if m.positionAt(2*time.Second) != 33000 || m.positionAt(time.Hour) != 240000 {
		t.Fatal("playback estimate")
	}
	m.Playing = false
	if m.positionAt(time.Minute) != 30000 {
		t.Fatal("pause")
	}
	for x, want := range map[float64]int64{-500: 0, -143: 0, 0: 120000, 143: 240000, 999: 240000} {
		a := sliderAction(m, x, true)
		v, ok := seekPosition(a, m)
		if !ok || v != want || !m.allows(a) {
			t.Fatal(a, v)
		}
	}
	for _, a := range []string{"seek:" + m.Track + ":-1", "seek:" + m.Track + ":240001", "seek:other:30", "seek::", "seek:abc"} {
		if m.allows(a) {
			t.Fatal(a)
		}
	}
	var s Server
	s.set(generate())
	r := Beacon{Session: "radio", PersistentRadio: true}
	s.process(packet{Radio: &r, Media: &m})
	if !s.enqueueMedia(m.Session, sliderAction(m, 0, true)) {
		t.Fatal("queue")
	}
	m.Track = strings.Repeat("c", 36)
	if s.process(packet{Radio: &r, Media: &m})["MediaCommandID"] != "" {
		t.Fatal("stale track")
	}
	m.CanSeek = false
	if sliderAction(m, 1, true) != "" {
		t.Fatal("unsupported")
	}
}
func TestPlayerGeometryAndButtons(t *testing.T) {
	f := islandCardFrame(&edgeEvent{Note: Note{Kind: "media"}})
	if f.W != 416 || f.H != 164 || f.H > noticeSurfaceHeight {
		t.Fatal(f)
	}
	for _, a := range []string{"play", "pause", "prev", "next", "history", "sound", "media", "clear", "close"} {
		for _, scale := range []float64{.8, 1, 1.25, 1.5, 2} {
			b := edgeBuffer{make([]uint32, 80*80), 80, 80, scale}
			playerGlyph(b, a, 20, 20, islandAccent, 1)
			n := 0
			for _, p := range b.pix {
				if p>>24 > 0 && p>>24 < 255 {
					n++
				}
			}
			if n < 3 {
				t.Fatal(a, scale, n)
			}
		}
	}
}

func TestPlayerKeepsSizeAcrossTracks(t *testing.T) {
	now := time.Unix(100, 0)
	for _, mini := range []bool{false, true} {
		var p playerVisibility
		m := mediaSnapshot{Session: "a", Track: "1"}
		p.observe(m, now)
		if p.mediaShown {
			t.Fatal("paused before first start")
		}
		m.Playing = true
		p.observe(m, now)
		if !p.mediaShown || p.mediaMini {
			t.Fatal("first start")
		}
		p.mediaMini = mini
		m.Playing = false
		p.observe(m, now)
		m.Playing = true
		m.Track = "2"
		p.observe(m, now)
		if !p.mediaShown || p.mediaMini != mini {
			t.Fatal("track or pause changed size")
		}
		if p.observe(mediaSnapshot{}, now) || p.expire(now.Add(2*time.Second)) {
			t.Fatal("temporary gap")
		}
		m.Session = "b"
		p.observe(m, now.Add(2*time.Second))
		if p.expire(now.Add(4*time.Second)) || !p.mediaShown || p.mediaMini != mini {
			t.Fatal("session replacement")
		}
		p.observe(mediaSnapshot{}, now.Add(5*time.Second))
		p.observe(mediaSnapshot{}, now.Add(7*time.Second))
		if !p.expire(now.Add(8*time.Second)) || p.mediaShown {
			t.Fatal("stop")
		}
		p.observe(m, now.Add(9*time.Second))
		if !p.mediaShown || p.mediaMini {
			t.Fatal("restart")
		}
	}
}
func TestMiniControls(t *testing.T) {
	m := mediaSnapshot{Session: "a", Playing: true, CanPause: true, CanNext: true, CanPrev: true, CanPlay: true}
	for i, want := range []string{"prev", "pause", "next"} {
		if got := m.miniHit(float64(i-1)*48, 32); got != want {
			t.Fatal(got)
		}
	}
	m.Playing = false
	m.CanNext = false
	if m.miniHit(0, 32) != "play" || m.miniHit(48, 32) != "" || m.miniHit(0, 5) != "expand" {
		t.Fatal("mini hit")
	}
	if f := playerFrame(true); f.Card != 1 || f.W != 164 || f.H != 58 {
		t.Fatal(f)
	}
}

func TestIdlePlayerMinimizesWithoutInterruptingPlayback(t *testing.T) {
	t0 := time.Unix(100, 0)
	var p playerVisibility
	m := mediaSnapshot{Session: "a", Playing: true, Track: "one"}
	p.observe(m, t0)
	for i := 0; i <= 10; i++ {
		now := t0.Add(time.Duration(i) * time.Second)
		if i == 6 {
			m.Track = "two"
		}
		m.Position = int64(i) * 1000
		p.observe(m, now)
		if p.foldIfIdle(now, false) != (i == 10) {
			t.Fatalf("incorrect timeout at %ds", i)
		}
	}
	if !p.mediaShown || !p.mediaMini {
		t.Fatal("expected compact player")
	}
	p.showFull(t0)
	p.activity(t0.Add(9 * time.Second))
	if p.foldIfIdle(t0.Add(10*time.Second), false) {
		t.Fatal("ignored input")
	}
	if p.foldIfIdle(t0.Add(19*time.Second), true) {
		t.Fatal("folded during drag")
	}
	if p.foldIfIdle(t0.Add(28*time.Second), false) || !p.foldIfIdle(t0.Add(29*time.Second), false) {
		t.Fatal("deadline after drag")
	}
}
func TestPlayerHistoryReturn(t *testing.T) {
	now := time.Unix(100, 0)
	var p playerVisibility
	p.showFull(now)
	p.minimize()
	p.observe(mediaSnapshot{Session: "a", Playing: true}, now)
	p.foldIfIdle(now.Add(time.Second), false)
	if !p.mediaShown || !p.mediaMini || !p.foldAt.IsZero() {
		t.Fatal("history must return to mini")
	}
	p.showFull(now.Add(time.Minute))
	if p.mediaMini || p.foldIfIdle(now.Add(time.Minute), false) {
		t.Fatal("explicit expansion")
	}
}

func TestHistoryMorphStaysAttached(t *testing.T) {
	now := time.Unix(100, 0)
	for _, mini := range []bool{false, true} {
		p := playerVisibility{mediaShown: true, mediaMini: mini}
		for _, ratio := range []float64{.8, 1, 1.4} {
			target := popupExitFrame(p.returnFrame(true), ratio)
			var motion islandMotion
			motion.seed(islandFrame{W: 450, H: 134, Card: 1})
			motion.retarget(now, target, time.Second, false)
			for i := 0; i <= 100; i++ {
				f, _ := motion.sample(now.Add(time.Duration(i) * 10 * time.Millisecond))
				if f.Badge != 0 || f.H < min(134., target.H)-.001 || f.W < min(450., target.W)-.001 {
					t.Fatal("gap", f)
				}
			}
			if target.Card != 0 || target.H != playerFrame(mini).H*ratio {
				t.Fatal(target)
			}
		}
	}
}

func TestPlayerShouldersAtTop(t *testing.T) {
	a := defaultPanelAppearance()
	for _, mini := range []bool{false, true} {
		end := playerFrame(mini)
		for i := 1; i <= 100; i++ {
			q := float64(i) / 100
			c := a.flowContour(36+(end.W-36)*q, 7+(end.H-7)*q, q)
			if c.halfWidth(0) < c.w/2 || c.halfWidth(0) < c.halfWidth(c.h*.6) {
				t.Fatal("pinched top", c)
			}
		}
	}
}

func TestPlayerMorphContinuous(t *testing.T) {
	mini, full := playerFrame(true), playerFrame(false)
	if a := playerMorphAt(mini.W, mini.H); a.Detail != 0 || a.Info != 0 || a.Sliders != 0 || a.Controls != 1 {
		t.Fatal(a)
	}
	if a := playerMorphAt(full.W, full.H); a.Detail != 1 || a.Info != 1 || a.Sliders != 1 || a.Controls != 1 {
		t.Fatal(a)
	}
	last := playerMorphAt(mini.W, mini.H)
	for i := 1; i <= 200; i++ {
		q := float64(i) / 200
		a := playerMorphAt(morphMix(mini.W, full.W, q), morphMix(mini.H, full.H, q))
		if a.Detail < last.Detail || a.Info < last.Info || a.Sliders < last.Sliders || a.Controls != 1 || a.Info-last.Info > .04 || a.Sliders-last.Sliders > .04 {
			t.Fatal(q, a, last)
		}
		last = a
	}
}
func TestContentBlendNoBlankPhase(t *testing.T) {
	for i := 0; i <= 100; i++ {
		a, b := contentBlend(float64(i) / 100)
		if a+b < .999 || a < 0 || b < 0 || a > 1 || b > 1 {
			t.Fatal(a, b)
		}
	}
}
func TestMetadataAnimationNotTriggeredByHeartbeat(t *testing.T) {
	a := mediaSnapshot{Session: "session", Track: "track", Title: "title", Position: 100}
	b := a
	b.Position = 200
	b.Volume = 50
	b.Playing = true
	if mediaTrackChanged(a, b) {
		t.Fatal("heartbeat must not animate metadata")
	}
	b.Title = "next"
	if !mediaTrackChanged(a, b) {
		t.Fatal("title must animate")
	}
}

func TestToggleMorphCoverage(t *testing.T) {
	for i := 0; i <= 20; i++ {
		buf := edgeBuffer{make([]uint32, 32*32), 32, 32, 1}
		toggleMorphGlyph(buf, 16, 16, float64(i)/20, 0xffffff, 1)
		n := 0
		for _, v := range buf.pix {
			if v>>24 > 0 {
				n++
			}
		}
		if n < 70 || n > 250 {
			t.Fatalf("toggle coverage %d: %d", i, n)
		}
	}
}

func TestPositionCorrectionBounded(t *testing.T) {
	a := mediaSnapshot{Session: "s", Track: "t", Position: 1000}
	b := a
	b.Position = 1200
	if mediaPositionCorrection(a, b, 1300) != 100 {
		t.Fatal("small correction")
	}
	if mediaPositionCorrection(a, b, 10000) != 0 {
		t.Fatal("seek must be immediate")
	}
	b.Track = "different"
	if mediaPositionCorrection(a, b, 1300) != 0 {
		t.Fatal("new track stays immediate")
	}
}
