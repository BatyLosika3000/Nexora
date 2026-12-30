package main

import (
	"math"
	"testing"
	"time"
)

func TestDetailViewport(t *testing.T) {
	for _, dpi := range []int{77, 96, 120, 144, 168, 192, 240} {
		var s detailScroll
		now := time.Unix(1, 0)
		view := panelPixels(144, dpi)
		s.resize(panelPixels(48, dpi), view)
		if _, h := s.thumb(now, 144); h != 0 {
			t.Fatal("short message", dpi)
		}
		s.resize(view*7, view)
		s.move(now, 61.25, false)
		now = now.Add(50 * time.Millisecond)
		before, _ := s.sample(now)
		s.move(now, 1e5, false)
		after, _ := s.sample(now)
		if math.Abs(before-after) > 1e-6 || before <= 0 {
			t.Fatal("jump", dpi)
		}
		y, h := s.thumb(now.Add(time.Second), 144)
		if y+h != 144 || h < 18 {
			t.Fatal(y, h)
		}
		s.move(now, -1e5, true)
		if v, active := s.sample(now); v != 0 || active {
			t.Fatal("reduced motion")
		}
	}
}
func TestFloatingContour(t *testing.T) {
	a := orbitDefault()
	for _, wh := range [][2]float64{{36, 7}, {398, 78}, {448, 320}, {164, 58}} {
		c := a.flowContour(wh[0], wh[1], .5)
		if c.hit(c.w/2-1, 0, 0) || !c.hit(0, c.h/2, 0) {
			t.Fatal(c)
		}
		for k := 1; k < 100; k++ {
			y := c.h * float64(k) / 100
			if math.Abs(c.halfWidth(y)-c.halfWidth(c.h-y)) > 1e-5 {
				t.Fatal(c, y)
			}
		}
	}
}
