package main

import (
	"sync"
	"time"
)

// The input connection owns at most one pressed button. Never accept a raw
// release from another connection or rely on the client to finish a drag.
type screenDrag struct {
	sync.Mutex
	provider desktopProvider
	held     bool
	timer    *time.Timer
	expires  time.Time
}

func (d *screenDrag) releaseLocked() {
	if d.timer != nil {
		d.timer.Stop()
	}
	if d.held {
		_, ok := d.provider.desktop("releaseLeft", "", 0, 0)
		if !ok {
			d.provider.desktop("releaseLeft", "", 0, 0)
		}
		d.held = false
	}
}
func (d *screenDrag) release() { d.Lock(); defer d.Unlock(); d.releaseLocked() }
func (d *screenDrag) renew() {
	const ttl = 1300 * time.Millisecond
	d.expires = time.Now().Add(ttl)
	if d.timer == nil {
		d.timer = time.AfterFunc(ttl, func() {
			d.Lock()
			defer d.Unlock()
			if !time.Now().Before(d.expires) {
				d.releaseLocked()
			}
		})
	} else {
		d.timer.Reset(ttl)
	}
}
func (d *screenDrag) handle(q remoteRequest, when *time.Time) map[string]string {
	d.Lock()
	defer d.Unlock()
	ok := map[string]string{"ID": "remote", "OK": "1"}
	if q.Op == "up" {
		d.releaseLocked()
		return ok
	}
	if when == nil || q.Rev != 1 || time.Since(*when) > 2*time.Second || q.X < 0 || q.X >= 10000 || q.Y < 0 || q.Y >= 10000 {
		d.releaseLocked()
		return remoteError("stale")
	}
	if q.Op == "down" {
		if d.held {
			return remoteError("busy")
		}
		if _, good := d.provider.desktop("pressLeft", "", q.X, q.Y); !good {
			return remoteError("blocked")
		}
		d.held = true
		d.renew()
		return ok
	}
	if q.Op == "hold" || q.Op == "drag" {
		if !d.held {
			return remoteError("stale")
		}
		if q.Op == "drag" {
			if _, good := d.provider.desktop("dragMove", "", q.X, q.Y); !good {
				d.releaseLocked()
				return remoteError("blocked")
			}
		}
		d.renew()
		return ok
	}
	if d.held {
		return remoteError("busy")
	}
	return screenCommand(d.provider, q, *when)
}
