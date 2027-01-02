package main

import (
	"errors"
	"time"
)

// A WGC frame pool can outlive a half-open TCP connection. Close it even
// when the phone vanishes without sending "leave", independently of TCP.
func (w *winRemote) readPicture(t remoteTarget, token string) ([]byte, error) {
	w.captureLock.Lock()
	defer w.captureLock.Unlock()
	w.captureSeq++
	seq := w.captureSeq
	if w.captureIdle != nil {
		w.captureIdle.Stop()
		w.captureIdle = nil
	}
	raw, ok := w.call("frame", t, token, "", 0, 0, 8+900*960*4)
	w.captureOwner = token
	w.captureIdle = time.AfterFunc(2500*time.Millisecond, func() {
		w.captureLock.Lock()
		defer w.captureLock.Unlock()
		if w.captureSeq == seq {
			w.call("endframe", t, token, "", 0, 0, 1)
			w.captureIdle = nil
			w.captureOwner = ""
		}
	})
	if !ok {
		return nil, errDenied
	}
	if len(raw) == 1 {
		return nil, captureFault(raw[0])
	}
	img := remoteImage(raw, false)
	if len(img) == 0 || len(img) > 480<<10 {
		return nil, errors.New("capture_unavailable")
	}
	return img, nil
}
func (w *winRemote) stopPicture(t remoteTarget, token string) {
	w.captureLock.Lock()
	defer w.captureLock.Unlock()
	if w.captureOwner == token && w.captureIdle != nil {
		w.captureSeq++
		w.captureIdle.Stop()
		w.captureIdle = nil
		w.captureOwner = ""
	}
	// Native endframe only matches its creating grant and stream token. A late
	// disconnect cannot cancel a different stream or its idle timer.
	w.call("endframe", t, token, "", 0, 0, 1)
}
func captureFault(code byte) error {
	switch code {
	case 'D':
		return errors.New("capture_sensitive")
	case 'L':
		return errors.New("capture_limit")
	case 'A':
		return errors.New("capture_tree")
	case 'P':
		return errors.New("capture_access")
	case 'W':
		return errors.New("frame_pending")
	case 'F':
		return errors.New("capture_focus")
	case 'U':
		return errors.New("capture_unsupported")
	case 'S':
		return errors.New("capture_size")
	case 'G':
		return errors.New("capture_geometry")
	case 'C':
		return errors.New("capture_unavailable")
	default:
		return errDenied
	}
}
