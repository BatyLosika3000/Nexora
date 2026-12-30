package main

import (
	"strings"
	"time"
)

const (
	noticeArrival   = 420 * time.Millisecond
	noticeReveal    = 460 * time.Millisecond
	noticeHoverTime = 245 * time.Millisecond
	navigationOut   = 105 * time.Millisecond
)

// Retain the current amount for every interrupted transition. Moving from
// a card to its close icon keeps the parent card illuminated.
type hoverTracks map[string]*noticeHover

func (h hoverTracks) move(now time.Time, hit string, reduce bool) {
	parent := ""
	if strings.HasPrefix(hit, "remove:") {
		parent = "note:" + strings.TrimPrefix(hit, "remove:")
	}
	for key, v := range h {
		v.set(now, key == hit || key == parent, reduce)
		if a, moving := v.amount(now, reduce); !moving && a == 0 {
			delete(h, key)
		}
	}
	for _, key := range []string{hit, parent} {
		if key != "" && h[key] == nil {
			v := new(noticeHover)
			v.set(now, true, reduce)
			h[key] = v
		}
	}
}
func (h hoverTracks) value(now time.Time, key string, reduce bool) float64 {
	if v := h[key]; v != nil {
		a, _ := v.amount(now, reduce)
		return a
	}
	return 0
}
func revealAmount(elapsed, duration time.Duration) float64 {
	if duration <= 0 {
		return 1
	}
	return islandEase((float64(elapsed)/float64(duration) - .08) / .88)
}

// Cross-fade only the surface. Its contents belong to mutually exclusive
// stages, so a badge can never be composited into an expanding title.
func noticeLayers(elapsed, duration time.Duration) (compact, detail float64) {
	if duration <= 0 {
		return 0, 1
	}
	t := float64(elapsed) / float64(duration)
	return 1 - smoothStep(t/.14), smoothStep((t - .53) / .42)
}

func detailActionAt(px, py, width, dpi int, id string) string {
	if id != "" && panelHit(px, py, width-45, 13, 32, 34, dpi) {
		return "dismiss:" + id
	}
	if panelHit(px, py, width-81, 13, 32, 34, dpi) {
		return "history"
	}
	return ""
}

func detailDismissID(action, selected string, history, media bool) string {
	if selected != "" && !history && !media && action == "dismiss:"+selected {
		return selected
	}
	return ""
}
