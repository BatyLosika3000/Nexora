package main

import (
	"math"
	"time"
)

// All distances in this viewport are physical pixels, including fractional wheel input.
type detailScroll struct {
	historyScroll
	extent, view int
}

func (s *detailScroll) resize(extent, view int) {
	s.extent, s.view = max(0, extent), max(1, view)
	s.target = max(0, min(s.target, s.limit()))
	s.from = max(0, min(s.from, s.limit()))
}
func (s detailScroll) limit() float64 { return float64(max(0, s.extent-s.view)) }
func (s *detailScroll) move(now time.Time, delta float64, reduce bool) {
	v := max(0, min(s.limit(), s.target+delta))
	if v == s.target {
		return
	}
	from, _ := s.sample(now)
	d := 158 * time.Millisecond
	if reduce {
		d = 0
	}
	s.historyScroll = historyScroll{from: from, target: v, at: now, duration: d}
}
func (s detailScroll) thumb(now time.Time, track int) (int, int) {
	if s.limit() == 0 || track < 1 {
		return 0, 0
	}
	h := min(track, max(18, int(math.Round(float64(track*s.view)/float64(s.extent)))))
	pos, _ := s.sample(now)
	return int(math.Round(float64(track-h) * pos / s.limit())), h
}
