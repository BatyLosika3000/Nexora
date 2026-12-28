package main

import (
	"math"
	"testing"
	"time"
)

func TestHistoryTransition117(t *testing.T) {
	start := time.Unix(1, 0)
	var m islandMotion
	m.seed(playerFrame(false))
	m.retarget(start, islandFrame{W: 448, H: historyHeightFloat(), Card: 1}, time.Second, false)
	m.balanced = true
	for i := 0; i <= 100; i++ {
		q := float64(i) / 100
		f, _ := m.sample(start.Add(time.Duration(i) * 10 * time.Millisecond))
		if math.Abs((f.W-416)/32-islandEase(q)) > 1e-8 {
			t.Fatal(i, f)
		}
		if q >= .68 && removalOpacity(q) != 0 {
			t.Fatal(q)
		}
	}
}
func historyHeightFloat() float64 { return float64(historyHeight(1)) }
