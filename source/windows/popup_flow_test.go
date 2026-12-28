package main

import (
	"math"
	"testing"
	"time"
)

func TestPopupFlowAttachedAndReversible(t *testing.T) {
	for _, start := range [][2]float64{{0, 0}, {noticeBadgeWidth, noticeBadgeHeight}, {noticeWidth, noticeHeight}} {
		for _, height := range []float64{140, 320, 420} {
			last, lastAlpha := popupFlow(0, start[0], start[1], popupWidth, height)
			for i := 1; i <= 200; i++ {
				q := float64(i) / 200
				c, a := popupFlow(q, start[0], start[1], popupWidth, height)
				if c.w < last.w-1e-8 || c.h < last.h-1e-8 || a < lastAlpha-1e-8 || a > 1 || c.flare < 0 || c.r < 0 {
					t.Fatal("non-monotone flow", start, height, i, c, a)
				}
				if c.h > 0 && c.w > 0 && (!c.hit(0, 0, 0) || c.halfWidth(0) < c.w/2 || c.halfWidth(c.h/2) > c.halfWidth(0)) {
					t.Fatal("detached or invalid", start, height, i, c)
				}
				rc, ra := popupFlow(1-float64(200-i)/200, start[0], start[1], popupWidth, height)
				if math.Abs(rc.w-c.w) > 1e-7 || math.Abs(rc.h-c.h) > 1e-7 || math.Abs(ra-a) > 1e-7 {
					t.Fatal("reverse mismatch")
				}
				last, lastAlpha = c, a
			}
			if last.w != popupWidth || last.h != height || lastAlpha != 1 || last.flare != 29 {
				t.Fatal("wrong endpoint", last, lastAlpha)
			}
		}
	}
}

func TestPopupInteriorAndAntialiasedBacking(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		w, h := int32(math.Round(popupWidth*scale)), int32(math.Round(200*scale))
		m := int32(math.Ceil(34 * scale))
		for _, q := range []float64{0, .2, .4, .7, 1} {
			c, _ := popupFlow(q, noticeBadgeWidth, noticeBadgeHeight, float64(w)/scale, float64(h)/scale)
			bw := int(w + 2*m)
			b := edgeBuffer{make([]uint32, bw*int(h)), bw, int(h), scale}
			b.attached(float64(bw)/2/scale, c, 0x151b30, 1)
			if b.pix[bw/2]>>24 != 255 {
				t.Fatal("top gap", scale, q)
			}
			var partial int
			for _, p := range b.pix {
				if a := p >> 24; a > 0 && a < 255 {
					partial++
				}
			}
			if partial < 4 {
				t.Fatal("aliased backing", scale, q)
			}
			// Every native-window pixel must reside wholly inside the
			// antialiased background, never overwrite an edge pixel.
			bands := popupInterior(c, w, h, scale)
			if len(bands) == 0 {
				t.Fatal("empty interior", scale, q)
			}
			for _, r := range bands {
				for y := r.top; y < r.bottom; y++ {
					for _, x := range []int32{r.left, r.right - 1} {
						if b.pix[int(y)*bw+int(x+m)]>>24 != 255 {
							t.Fatal("region exceeds opaque silhouette", scale, q, r, x, y)
						}
					}
				}
			}
		}
	}
}

func TestNoticeHoverIsVisualOnlyAndReversible(t *testing.T) {
	now := time.Unix(100, 0)
	var hover noticeHover
	var press noticePress
	if !hover.set(now, true, false) {
		t.Fatal("hover enter missed")
	}
	mid, moving := hover.amount(now.Add(95*time.Millisecond), false)
	if mid <= 0 || mid >= 1 || !moving || press.held || press.target {
		t.Fatal("hover press side effect")
	}
	hover.set(now.Add(95*time.Millisecond), false, false)
	a, _ := hover.amount(now.Add(95*time.Millisecond), false)
	if a != mid {
		t.Fatal("hover jumped on leave")
	}
	if a, moving = hover.amount(now.Add(400*time.Millisecond), false); a != 0 || moving {
		t.Fatal("hover did not settle")
	}
	hover.set(now.Add(time.Second), true, true)
	if a, moving = hover.amount(now.Add(time.Second), true); a != 1 || moving {
		t.Fatal("reduced motion hover")
	}
}

func TestPopupBackingMaterialOpacity(t *testing.T) {
	for _, o := range []float64{.6, .9, .93, 1} {
		for i := 0; i <= 100; i++ {
			f := float64(i) / 100
			b := popupBackingFraction(o, f)
			total := o*f + o*b*(1-o*f)
			if math.Abs(total-o) > 1e-8 || b < 0 || b > 1 {
				t.Fatalf("opacity doubled o=%g f=%g got %g", o, f, total)
			}
		}
	}
}
func TestHistoryCompactHandoff(t *testing.T) {
	original := []*edgeEvent{{Note: Note{ID: "first", App: "A"}, persistent: true}}
	history := []Note{{ID: "new", App: "B"}, {ID: "first", App: "A"}}
	retained := historyEdgeEvents(original, history, nil)
	if len(retained) != 2 || retained[0] != original[0] || edgeUnreadCount(retained) != 2 {
		t.Fatal("viewing lost history")
	}
	f := compactReturnFrame(playerVisibility{}, true, 2, 2, true)
	if f.Badge != 1 || f.W <= 36 {
		t.Fatal("lost compact counter", f)
	}
	p := playerVisibility{mediaShown: true, mediaMini: true}
	if compactReturnFrame(p, true, 2, 2, true) != f {
		t.Fatal("history is not retained")
	}
	if compactReturnFrame(p, false, 2, 2, true) != playerFrame(true) {
		t.Fatal("mini player")
	}
	if compactReturnFrame(p, true, 0, 0, true) != playerFrame(true) {
		t.Fatal("empty history must restore player")
	}
	if compactReturnFrame(playerVisibility{}, true, 0, 0, true).W != 36 {
		t.Fatal("empty history must leave link")
	}
	now := time.Unix(100, 0)
	var m islandMotion
	m.seed(islandFrame{W: 448, H: 281, Card: 1})
	end := popupExitFrame(f, 1)
	m.retarget(now, end, islandClose, false)
	for i := 0; i <= 320; i++ {
		frame, _ := m.sample(now.Add(time.Duration(i) * time.Millisecond))
		if frame.W < end.W || frame.H < end.H || frame.Badge < 0 || frame.Badge > 1 {
			t.Fatal(frame)
		}
		if !newNoticeContour(frame.W, frame.H).hit(0, 0, 0) {
			t.Fatal("lost edge attachment")
		}
	}
	if got, _ := m.sample(now.Add(islandClose)); got != end {
		t.Fatal("handoff mismatch", got, end)
	}
}
