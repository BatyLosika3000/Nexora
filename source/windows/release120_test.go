package main

import (
	"testing"
	"time"
)

func TestNoticeHandoffExclusive(t *testing.T) {
	for _, d := range []time.Duration{noticeReveal, islandClose, 50 * time.Millisecond, 0} {
		a, b := 1., 0.
		for i := 0; i <= 1000; i++ {
			x, y := noticeLayers(d*time.Duration(i)/1000, d)
			if x*y != 0 || x > a || y < b || x < 0 || y > 1 || i >= 150 && x != 0 || i == 1000 && y != 1 {
				t.Fatalf("frame %d: %v %v", i, x, y)
			}
			a, b = x, y
		}
	}
}
func TestDismissDetailOnly(t *testing.T) {
	for _, dpi := range []int{48, 72, 96, 120, 144, 192, 288} {
		hit := func(x int) string { return detailActionAt(panelPixels(x, dpi), panelPixels(30, dpi), 448, dpi, "a:b") }
		a := hit(418)
		if hit(383) != "history" || hit(340) != "" || detailDismissID(a, "a:b", false, false) != "a:b" || detailDismissID(a, "c", false, false) != "" || detailDismissID(a, "a:b", true, false) != "" || detailDismissID(a, "a:b", false, true) != "" {
			t.Fatal(dpi, a)
		}
	}
}
