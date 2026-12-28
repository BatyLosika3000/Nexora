package main

import (
	"testing"
	"time"
)

func TestPanelIdleConnection(t *testing.T) {
	if panelCompactFrame(0, 0, false) != (islandFrame{}) {
		t.Fatal("disabled indicator must not show idle")
	}
	idle := panelCompactFrame(0, 0, true)
	if idle.W <= 0 || idle.H != 7 || idle.Badge != 1 || idle.Card != 0 {
		t.Fatal("invalid idle frame", idle)
	}
	for _, count := range []int{1, 2, 9} {
		if panelCompactFrame(count, 3, true) != islandCompactFrame(count, 3) {
			t.Fatal("indicator changed unread count geometry")
		}
	}
	now := time.Unix(1, 0)
	var m islandMotion
	m.seed(idle)
	m.retarget(now, islandCardFrame(&edgeEvent{progress: true}), islandOpen, false)
	f, _ := m.sample(now.Add(islandOpen))
	m.retarget(now.Add(islandOpen), idle, islandClose, false)
	for i := 0; i <= 250; i++ {
		g, _ := m.sample(now.Add(islandOpen + time.Duration(i)*time.Millisecond))
		if g.H < idle.H || g.W < idle.W || g.W > f.W {
			t.Fatal("indicator disappears", g)
		}
	}
}
func TestPanelConnectionStatus(t *testing.T) {
	now := time.Unix(10, 0)
	var s panelConnectionState
	if !s.update(true, false, now, false) || s.color(now, false) == islandGreen {
		t.Fatal("offline rendered online")
	}
	old := s.color(now, false)
	if !s.update(true, true, now.Add(time.Second), false) || !s.moving(now.Add(time.Second), false) {
		t.Fatal("missing connection transition")
	}
	if s.color(now.Add(time.Second), false) != old {
		t.Fatal("color jump")
	}
	if s.color(now.Add(2*time.Second), false) != islandGreen || s.moving(now.Add(2*time.Second), false) {
		t.Fatal("connection never settles")
	}
	if s.update(true, true, now.Add(2*time.Second), false) {
		t.Fatal("unnecessary repaint")
	}
	if !s.update(true, false, now.Add(3*time.Second), true) || s.color(now.Add(3*time.Second), true) == islandGreen || s.moving(now.Add(3*time.Second), true) {
		t.Fatal("reduced motion or false green")
	}
}
