package main

import (
	"strings"
	"time"
)

// Plain, bounded text: no control characters, no hidden-preview leakage.
func noticeText(n Note, hide bool) (string, string) {
	clean := func(s string, max int) string {
		r := []rune(strings.Join(strings.Fields(strings.ReplaceAll(s, "\x00", "")), " "))
		if len(r) > max {
			return string(r[:max-1]) + "…"
		}
		return string(r)
	}
	app := clean(n.App, 40)
	if app == "" {
		app = localText("Телефон")
	}
	if hide {
		if n.FileCount > 0 {
			return app, n.Title
		}
		return app, localText("Новое уведомление")
	}
	title, body := clean(n.Title, 60), clean(n.Body, 180)
	if title != "" && title != app {
		app += " · " + title
	}
	if body == "" {
		body = localText("Новое уведомление")
	}
	return app, body
}

const noticeTravel = 82

// A two-stage overshoot: drop out of the top edge, then settle upward.
// Each segment has zero endpoint velocity at the turn and at rest.
func noticeMotion(t time.Duration, exiting, reduce bool) (offset, opacity float64, done bool) {
	duration := islandOpen
	if exiting {
		duration = islandClose
	}
	q := islandEase(float64(t) / float64(duration))
	if reduce {
		q = 1
	}
	if exiting {
		return -noticeTravel * q, 1 - q, q >= 1
	}
	return -noticeTravel * (1 - q), q, q >= 1
}

func smoothStep(t float64) float64 { t = max(0, min(1, t)); return t * t * (3 - 2*t) }

const (
	noticeWidth         = 398
	noticeHeight        = 78
	noticeBadgeWidth    = 114
	noticeBadgeHeight   = 42
	noticeSurfaceWidth  = 496
	noticeSurfaceHeight = 184
)

// Card and badge share the same attachment to the top edge, including
// throughout the morph. Their shoulders and bottom radius vary continuously.
func noticeMorph(t float64) (w, h, top, body, badge float64) {
	v := smoothStep(t)
	return noticeWidth + (noticeBadgeWidth-noticeWidth)*v, noticeHeight + (noticeBadgeHeight-noticeHeight)*v, 0,
		1 - smoothStep(t/.55), smoothStep((t - .45) / .55)
}

// The pointer state is separate from the unread event and from the renderer.
// The caller captures the mouse only after an actual hit on the notification.
type noticePress struct {
	held, target bool
	from         float64
	at           time.Time
}

func (p noticePress) amount(now time.Time, reduce bool) (float64, bool) {
	end := 0.
	duration := 130 * time.Millisecond
	if p.target {
		end = 1
		duration = 90 * time.Millisecond
	}
	if reduce || p.at.IsZero() || now.Sub(p.at) >= duration {
		return end, false
	}
	return p.from + (end-p.from)*smoothStep(float64(now.Sub(p.at))/float64(duration)), true
}
func (p *noticePress) transition(now time.Time, down, reduce bool) {
	if p.target == down {
		return
	}
	p.from, _ = p.amount(now, reduce)
	p.target = down
	p.at = now
}
func (p *noticePress) down(now time.Time, inside, reduce bool) bool {
	if p.held || !inside {
		return false
	}
	p.held = true
	p.transition(now, true, reduce)
	return true
}
func (p *noticePress) move(now time.Time, inside, reduce bool) {
	if p.held {
		p.transition(now, inside, reduce)
	}
}
func (p *noticePress) up(now time.Time, inside, reduce bool) bool {
	if !p.held {
		return false
	}
	p.held = false
	hit := inside
	p.transition(now, false, reduce)
	// Even a very quick click gets a short compression/release frame.
	if hit && !reduce {
		p.from = max(.64, p.from)
		p.at = now
	}
	return hit
}
func (p *noticePress) cancel(now time.Time, reduce bool) {
	p.held = false
	p.transition(now, false, reduce)
}

type edgeEvent struct {
	Note
	action     func()
	persistent bool
	status     bool
	progress   bool
	failed     bool
	outcome    bool
	cancelled  bool
}

// A transient status never erases a real unread card. An event with the
// same ID replaces its prior revision; a deliberate click removes only it.
func rememberEdgeEvent(list []*edgeEvent, a *edgeEvent) []*edgeEvent {
	if a == nil || !a.persistent {
		return list
	}
	list = readEdgeEvent(list, a)
	return append(list, a)
}
func readEdgeEvent(list []*edgeEvent, a *edgeEvent) []*edgeEvent {
	if a == nil {
		return list
	}
	for i, v := range list {
		if v == a || (a.ID != "" && a.ID == v.ID) {
			return append(list[:i], list[i+1:]...)
		}
	}
	return list
}

// Hover changes only appearance; never creates a press or activation.
type noticeHover struct {
	target bool
	from   float64
	at     time.Time
}

func (p noticeHover) amount(now time.Time, reduce bool) (float64, bool) {
	end := 0.
	if p.target {
		end = 1
	}
	duration := 190 * time.Millisecond
	if reduce || p.at.IsZero() || now.Sub(p.at) >= duration {
		return end, false
	}
	return p.from + (end-p.from)*smoothStep(float64(now.Sub(p.at))/float64(duration)), true
}
func (p *noticeHover) set(now time.Time, target, reduce bool) bool {
	if p.target == target {
		return false
	}
	p.from, _ = p.amount(now, reduce)
	p.target, p.at = target, now
	return true
}

// The counter counts files within a grouped card, plus other unread cards.
func edgeUnreadCount(list []*edgeEvent) int {
	n := 0
	for _, e := range list {
		n += max(1, e.FileCount)
	}
	return n
}

// The compact counter represents cards still present in history, including
// cards received while the center was open. Viewing never removes a card.
func historyEdgeEvents(old []*edgeEvent, history []Note, actions map[string]func()) []*edgeEvent {
	byID := make(map[string]*edgeEvent, len(old))
	for _, a := range old {
		if a != nil {
			byID[a.ID] = a
		}
	}
	out := make([]*edgeEvent, 0, len(history))
	for i := len(history) - 1; i >= 0; i-- {
		n := history[i]
		a := byID[n.ID]
		if a == nil || a.Note != n {
			a = &edgeEvent{Note: n, persistent: true}
		}
		if action := actions[n.ID]; action != nil {
			a.action = action
		}
		out = append(out, a)
	}
	return out
}
func compactReturnFrame(media playerVisibility, historyFirst bool, count, apps int, link bool) islandFrame {
	if media.mediaShown && !(historyFirst && count > 0) {
		return playerFrame(media.mediaMini)
	}
	return panelCompactFrame(count, apps, link)
}
