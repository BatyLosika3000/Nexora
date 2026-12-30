package main

import (
	"math"
	"testing"
	"time"
)

func TestLastFileToIndicator(t *testing.T) {
	for _, online := range []bool{false, true} {
		start := time.Unix(1, 0)
		var m islandMotion
		m.seed(islandCompactFrame(1, 1))
		m.retarget(start, panelCompactFrame(0, 0, online), islandClose, false)
		lastBG, lastIcon := 1., 1.
		for i := 0; i <= 60; i++ {
			f, _ := m.sample(start.Add(islandClose * time.Duration(i) / 60))
			bg, icon := surfaceOpacity(f.H), badgeOpacity(f.H)
			if bg > lastBG+1e-8 || icon > lastIcon+1e-8 || lastBG-bg > .10 || lastIcon-icon > .12 {
				t.Fatal(i, f, bg, icon)
			}
			lastBG, lastIcon = bg, icon
		}
		if lastBG != 0 || lastIcon != 0 {
			t.Fatal(lastBG, lastIcon)
		}
	}
}
func TestDragHandoffInterrupted(t *testing.T) {
	now := time.Unix(1, 0)
	var m zoneBlend
	for _, stage := range []zoneStage{zoneReady, zoneReturn, zoneReady, zoneProgressCard, zoneOutcome, zoneReturn} {
		prev, _ := m.sample(now)
		m.set(now, stage, islandClose, false)
		current, _ := m.sample(now)
		if prev != current {
			t.Fatal("jump", prev, current)
		}
		for i := 0; i < 10; i++ {
			now = now.Add(16 * time.Millisecond)
			f, _ := m.sample(now)
			sum := 0.
			for j, x := range f {
				if x < 0 || x > 1 || math.Abs(x-current[j]) > .08 {
					t.Fatal(f)
				}
				sum += x
			}
			if math.Abs(sum-1) > 1e-8 {
				t.Fatal("empty or doubled frame", f)
			}
			current = f
		}
	}
	if end, moving := m.sample(now.Add(islandClose)); moving || end[zoneReturn] != 1 {
		t.Fatal(end)
	}
	m.set(now, zoneReady, islandOpen, true)
	if end, moving := m.sample(now); moving || end[zoneReady] != 1 {
		t.Fatal(end)
	}
}
