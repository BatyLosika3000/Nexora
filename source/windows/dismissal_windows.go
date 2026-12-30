package main

import (
	"github.com/lxn/win"
	"time"
)

func (e *edgeNotice) phoneDismissed(ids map[string]bool, history []Note) {
	now := time.Now()
	gone := func(v *edgeEvent) bool { return v != nil && v.Source != "" && ids[v.ID] }
	e.unread = historyEdgeEvents(e.unread, history, e.popup.localActions)
	if gone(e.previous) {
		e.previous = nil
	}
	if gone(e.pending) {
		e.pending = nil
	}
	if gone(e.activation) {
		e.activation = nil
		e.activateAt = time.Time{}
	}
	if gone(e.pressed) {
		e.pressed = nil
		e.press.cancel(now, e.zone.reduce)
		if hwnd, _, _ := dropUser.NewProc("GetCapture").Call(); win.HWND(hwnd) == e.hwnd {
			win.ReleaseCapture()
		}
	}
	if gone(e.active) {
		// Do not leave a dismissed call in the priority slot, or a stale click target.
		e.active = &e.idle
		e.icon = nil
		e.retreat(now)
	}
	e.dirty = true
}
