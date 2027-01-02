package main

import (
	"strconv"
	"sync/atomic"
	"time"
)

// Optional per-session adapter: the native Windows capture object is never
// selected using a handle supplied by the phone. The token is local-only;
// it keeps a late disconnect from closing the next authenticated session.
type selectedWindowStream interface {
	readPicture(remoteTarget, string) ([]byte, error)
	stopPicture(remoteTarget, string)
}

var captureSequence atomic.Uint64

func (d *remoteDesk) releasePicture() {
	if d.captureToken != "" {
		if cap, ok := d.g.native.(selectedWindowStream); ok {
			cap.stopPicture(d.window, d.captureToken)
		}
		d.captureToken = ""
	}
	d.approved = false
	d.firstFrame = time.Time{}
	d.lastImage = [32]byte{}
}
func (d *remoteDesk) readPicture(q remoteRequest) ([]byte, error) {
	if q.Op == "tap" {
		return d.g.native.picture(d.window, q.X, q.Y, true)
	}
	if cap, ok := d.g.native.(selectedWindowStream); ok {
		if d.captureToken == "" {
			d.captureToken = strconv.FormatUint(captureSequence.Add(1), 10)
		}
		return cap.readPicture(d.window, d.captureToken)
	}
	return d.g.native.picture(d.window, 0, 0, false)
}
func (d *remoteDesk) frameFailure(code string) map[string]string {
	d.releasePicture()
	d.view = "controls"
	d.live = nil
	d.parts = ""
	out := remoteError(code)
	out["Recover"] = "controls"
	return out
}
