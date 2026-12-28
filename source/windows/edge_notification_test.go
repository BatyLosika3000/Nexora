package main

import (
	"strings"
	"testing"
	"time"
)

func TestEdgeNoticePrivacy(t *testing.T) {
	n := Note{App: "VK", Title: "Личный чат", Body: "Очень личное\nсообщение\x00"}
	a, b := noticeText(n, true)
	if a != "VK" || b != "Новое уведомление" {
		t.Fatalf("privacy: %q %q", a, b)
	}
	a, b = noticeText(n, false)
	if a != "VK · Личный чат" || b != "Очень личное сообщение" {
		t.Fatalf("preview: %q %q", a, b)
	}
	_, b = noticeText(Note{Body: strings.Repeat("я", 200)}, false)
	if len([]rune(b)) != 180 || !strings.HasSuffix(b, "…") {
		t.Fatal("unicode length")
	}
}
func TestEdgeNoticeMotion(t *testing.T) {
	for _, exit := range []bool{false, true} {
		x, a, done := noticeMotion(0, exit, false)
		if done || exit && (x != 0 || a != 1) || !exit && (x != -noticeTravel || a != 0) {
			t.Fatal("start", x, a, done)
		}
		last := a
		for i := 1; i < 460; i++ {
			_, a, _ = noticeMotion(time.Duration(i)*time.Millisecond, exit, false)
			if a < 0 || a > 1 || exit && a > last || !exit && a < last {
				t.Fatal("monotonicity", i, a)
			}
			last = a
		}
		_, a, done = noticeMotion(time.Second, exit, false)
		if !done || exit && a != 0 || !exit && a != 1 {
			t.Fatal("end", a, done)
		}
		_, a, done = noticeMotion(0, exit, true)
		if !done || exit && a != 0 || !exit && a != 1 {
			t.Fatal("reduce motion")
		}
	}
}

func TestEdgeUnreadLifecycle(t *testing.T) {
	a := &edgeEvent{Note: Note{ID: "first"}, persistent: true}
	b := &edgeEvent{Note: Note{ID: "second"}, persistent: true}
	status := &edgeEvent{Note: Note{ID: "status"}, status: true}
	list := rememberEdgeEvent(nil, a)
	list = rememberEdgeEvent(list, b)
	list = rememberEdgeEvent(list, status)
	if len(list) != 2 || list[0] != a || list[1] != b {
		t.Fatal("unread status retention")
	}
	revision := &edgeEvent{Note: Note{ID: "second", Title: "revision"}, persistent: true}
	list = rememberEdgeEvent(list, revision)
	if len(list) != 2 || list[1] != revision {
		t.Fatal("same ID duplicate")
	}
	list = readEdgeEvent(list, revision)
	if len(list) != 1 || list[0] != a {
		t.Fatal("click clears only selected")
	}
	list = readEdgeEvent(list, a)
	if len(list) != 0 {
		t.Fatal("last click clears badge")
	}
}

func TestNoticeContinuousAttachedMorph(t *testing.T) {
	previous := -float64(noticeTravel)
	for i := 0; i <= 280; i++ {
		y, _, done := noticeMotion(time.Duration(i)*time.Millisecond, false, false)
		if y < previous-1e-8 || y > 0 || done != (i == 280) {
			t.Fatal("opening timing or continuity", i, y, done)
		}
		previous = y
	}
	w, h, top, body, badge := noticeMorph(0)
	if w != noticeWidth || h != noticeHeight || top != 0 || body != 1 || badge != 0 {
		t.Fatal("card geometry")
	}
	for i := 1; i <= 100; i++ {
		nw, nh, nt, nb, nd := noticeMorph(float64(i) / 100)
		if nw > w || nh > h || nt > top || nb > body || nd < badge {
			t.Fatal("non-continuous morph", i)
		}
		w, h, top, body, badge = nw, nh, nt, nb, nd
	}
	if w != noticeBadgeWidth || h != noticeBadgeHeight || top != 0 || body != 0 || badge != 1 {
		t.Fatal("badge geometry", w, h, top, body, badge)
	}
}

func TestNoticeCircleHasFractionalPixelCoverage(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		w := int(50 * scale)
		b := edgeBuffer{pix: make([]uint32, w*w), w: w, h: w, scale: scale}
		b.box(25, 25, 34, 34, 17, 0x151b30, 1)
		partial := 0
		for _, p := range b.pix {
			if p>>24 > 0 && p>>24 < 255 {
				partial++
			}
		}
		if partial < 8 {
			t.Fatal("aliased circle", scale, partial)
		}
	}
}

func TestNoticePointerPressAndRelease(t *testing.T) {
	now := time.Unix(100, 0)
	var p noticePress
	if p.down(now, false, false) || p.held {
		t.Fatal("outside down captured")
	}
	if !p.down(now, true, false) || !p.held {
		t.Fatal("inside down missed")
	}
	a, moving := p.amount(now.Add(45*time.Millisecond), false)
	if !moving || a <= 0 || a >= 1 {
		t.Fatal("missing compression", a)
	}
	if !p.up(now.Add(50*time.Millisecond), true, false) || p.held {
		t.Fatal("inside release missed")
	}
	a, _ = p.amount(now.Add(50*time.Millisecond), false)
	if a < .64 {
		t.Fatal("quick release no visible press", a)
	}
	a, moving = p.amount(now.Add(180*time.Millisecond), false)
	if a != 0 || moving {
		t.Fatal("release not settled", a)
	}
	if p.up(now.Add(time.Second), true, false) {
		t.Fatal("mouse-up without down activated")
	}
	if !p.down(now.Add(time.Second), true, false) {
		t.Fatal("second press")
	}
	p.move(now.Add(1050*time.Millisecond), false, false)
	if p.up(now.Add(1100*time.Millisecond), false, false) {
		t.Fatal("outside release activated")
	}
	if !p.down(now.Add(2*time.Second), true, false) {
		t.Fatal("third press")
	}
	p.cancel(now.Add(2100*time.Millisecond), false)
	if p.up(now.Add(2200*time.Millisecond), true, false) {
		t.Fatal("capture loss activated")
	}
}

func TestNoticeReducedMotionAndPopup(t *testing.T) {
	now := time.Unix(100, 0)
	var p noticePress
	p.down(now, true, true)
	if a, b := p.amount(now, true); a != 1 || b {
		t.Fatal("reduced motion on press")
	}
	if !p.up(now, true, true) {
		t.Fatal("reduced motion release")
	}
	if a, b := p.amount(now, true); a != 0 || b {
		t.Fatal("reduced motion release")
	}
	c, alpha := popupFlow(0, noticeBadgeWidth, noticeBadgeHeight, 398, 200)
	if c.w != noticeBadgeWidth || c.h != noticeBadgeHeight || alpha != 0 {
		t.Fatal("popup start", c, alpha)
	}
	c, alpha = popupFlow(1, noticeBadgeWidth, noticeBadgeHeight, 398, 200)
	if c.w != 398 || c.h != 200 || alpha != 1 {
		t.Fatal("popup end", c, alpha)
	}
}

func TestAttachedContourAndHit(t *testing.T) {
	for _, size := range [][2]float64{{noticeWidth, noticeHeight}, {noticeBadgeWidth, noticeBadgeHeight}, {100, 44}} {
		c := newNoticeContour(size[0], size[1])
		if c.halfWidth(0) <= c.halfWidth(c.flare) {
			t.Fatal("missing outward shoulder", c)
		}
		if c.halfWidth(c.h-.1) >= c.halfWidth(c.flare) {
			t.Fatal("bottom not rounded", c)
		}
		if !c.hit(0, c.h/2, 0) || !c.hit(c.w/2+c.flare-.1, 0, 0) {
			t.Fatal("visible region not hit", c)
		}
		if c.hit(c.w/2+c.flare+1, 0, 0) || c.hit(0, c.h+1, 0) {
			t.Fatal("transparent region hit", c)
		}
		for _, scale := range []float64{1, 1.25, 1.5, 2} {
			w, h := int(noticeSurfaceWidth*scale), int(noticeSurfaceHeight*scale)
			b := edgeBuffer{pix: make([]uint32, w*h), w: w, h: h, scale: scale}
			mid := float64(w) / 2 / scale
			b.attached(mid, c, 0x151b30, 1)
			if b.pix[w/2]>>24 != 255 {
				t.Fatal("gap at screen edge", scale, c)
			}
			if b.pix[0] != 0 || b.pix[(h-1)*w+w/2] != 0 {
				t.Fatal("transparent pixels filled", scale, c)
			}
			partial := 0
			for _, p := range b.pix {
				if p>>24 > 0 && p>>24 < 255 {
					partial++
				}
			}
			if partial < 8 {
				t.Fatal("aliased attached shape", scale, c)
			}
		}
	}
}

func TestNoticeReleaseUsesUncompressedShape(t *testing.T) {
	c := newNoticeContour(noticeBadgeWidth, noticeBadgeHeight)
	squeeze := newNoticeContour(noticeBadgeWidth*.955, noticeBadgeHeight*.87)
	y := noticeBadgeHeight - 1.
	if !c.hit(0, y, 0) || squeeze.hit(0, y, 0) {
		t.Fatal("test point is not in original-only hit area")
	}
	now := time.Unix(100, 0)
	var p noticePress
	if !p.down(now, c.hit(0, y, 0), false) || !p.up(now.Add(150*time.Millisecond), c.hit(0, y, 5), false) {
		t.Fatal("compression changed release target")
	}
}
