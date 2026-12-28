package main

import (
	"math"
	"testing"
	"time"
)

func TestIslandSpecifiedTimings(t *testing.T) {
	for _, c := range []struct {
		d  time.Duration
		ms int
	}{
		{islandOpen, 280}, {islandExpand, 220}, {islandCenter, 320}, {islandRemove, 200}, {islandResult, 300}, {islandCall, 300}, {islandClose, 320},
	} {
		if c.d != time.Duration(c.ms)*time.Millisecond {
			t.Fatal(c)
		}
		now := time.Unix(100, 0)
		var m islandMotion
		target := islandFrame{420, 86, 1, 0}
		m.retarget(now, target, c.d, false)
		var last islandFrame
		for tt := time.Duration(0); tt <= c.d; tt += time.Millisecond {
			f, moving := m.sample(now.Add(tt))
			if f.W < last.W || f.H < last.H || f.W > target.W || f.H > target.H || f.Card < last.Card || moving != (tt < c.d) {
				t.Fatal("invalid transition", c, tt, f, moving)
			}
			if f.H > 0 && !newNoticeContour(f.W, f.H).hit(0, 0, 0) {
				t.Fatal("detached")
			}
			last = f
		}
		if last != target {
			t.Fatal("endpoint", last)
		}
	}
}

func TestIslandBurstReverseAndReducedMotion(t *testing.T) {
	now := time.Unix(123, 0)
	var m islandMotion
	m.retarget(now, islandCardFrame(&edgeEvent{}), islandOpen, false)
	for _, c := range []struct {
		delay  int
		target islandFrame
		d      time.Duration
	}{
		{75, islandCompactFrame(2, 2), islandExpand},
		{25, islandCompactFrame(5, 3), islandExpand},
		{90, islandFrame{448, 310, 1, 0}, islandCenter},
		{70, islandFrame{}, islandClose},
		{90, islandCardFrame(&edgeEvent{progress: true}), islandOpen},
	} {
		now = now.Add(time.Duration(c.delay) * time.Millisecond)
		current, _ := m.sample(now)
		m.retarget(now, c.target, c.d, false)
		f, _ := m.sample(now)
		if f != current {
			t.Fatal("geometry jumped", current, f)
		}
		end, moving := m.sample(now.Add(c.d))
		if end != c.target || moving {
			t.Fatal("wrong endpoint", end)
		}
	}
	m.retarget(now, islandFrame{}, islandClose, true)
	if f, moving := m.sample(now); f != (islandFrame{}) || moving {
		t.Fatal("reduce motion", f)
	}
}

func TestIslandAppsProgressPulseAndOutcome(t *testing.T) {
	list := []*edgeEvent{{Note: Note{App: "VK"}}, {Note: Note{App: "TG"}}, {Note: Note{App: "VK"}}, {Note: Note{App: "Mail"}}}
	apps := islandAppNotes(list)
	if len(apps) != 3 || apps[0].App != "Mail" || apps[1].App != "VK" || apps[2].App != "TG" {
		t.Fatal(apps)
	}
	if islandCompactFrame(2, 2).W <= islandCompactFrame(1, 1).W || islandCompactFrame(5, 5) != islandCompactFrame(3, 3) {
		t.Fatal("compact widths")
	}
	for _, v := range []struct {
		s    string
		want int
	}{{"Wi-Fi 78%", 78}, {"100% · Wi-Fi", 100}, {"0%", 0}, {"Подготовка", -1}, {"999%", -1}} {
		if islandProgress(v.s) != v.want {
			t.Fatal(v)
		}
	}
	if math.Abs(islandPulse(150*time.Millisecond, false)-1) > 1e-8 || islandPulse(islandCall, false) != 0 || islandPulse(150*time.Millisecond, true) != 0 {
		t.Fatal("pulse")
	}
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		w, h := int(496*scale), int(116*scale)
		for _, q := range []float64{0, .25, .5, .75, 1} {
			b := edgeBuffer{make([]uint32, w*h), w, h, scale}
			transferGlyph(b, 248, 49, 275, 248, 21, q, islandGreen, 1, false, false)
			visible, partial := 0, 0
			for _, p := range b.pix {
				if p>>24 > 0 {
					visible++
				}
				if p>>24 > 0 && p>>24 < 255 {
					partial++
				}
			}
			if visible < 10 || partial < 4 {
				t.Fatal("invisible or aliased", scale, q, visible, partial)
			}
		}
	}
}
