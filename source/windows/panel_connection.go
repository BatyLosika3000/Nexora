package main

import "time"

// The idle state is not a notification. It never increments the count or
// enters the history, and can be disabled independently from notifications.
func panelCompactFrame(count, apps int, enabled bool) islandFrame {
	if count > 0 {
		return islandCompactFrame(count, apps)
	}
	if enabled {
		return islandFrame{W: 36, H: 7, Badge: 1}
	}
	return islandFrame{}
}

type panelConnectionState struct {
	enabled, online bool
	from, to        uint32
	changed         time.Time
}

func (s panelConnectionState) color(now time.Time, reduce bool) uint32 {
	if reduce || s.changed.IsZero() {
		return s.to
	}
	return edgeTint(s.from, s.to, islandEase(float64(now.Sub(s.changed))/float64(180*time.Millisecond)))
}
func (s *panelConnectionState) update(enabled, online bool, now time.Time, reduce bool) bool {
	if s.enabled == enabled && s.online == online && !s.changed.IsZero() {
		return false
	}
	from := s.color(now, reduce)
	to := uint32(0x9ca5b8)
	if online {
		to = islandGreen
	}
	if s.changed.IsZero() {
		from = to
	}
	*s = panelConnectionState{enabled: enabled, online: online, from: from, to: to, changed: now}
	return true
}
func (s panelConnectionState) moving(now time.Time, reduce bool) bool {
	return s.enabled && !reduce && s.from != s.to && now.Sub(s.changed) < 180*time.Millisecond
}
