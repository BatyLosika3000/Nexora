package main

import (
	"errors"
	"testing"
)

type captureFixture struct {
	*remoteFixture
	next         []byte
	problem      error
	reads, stops int
}

func (f *captureFixture) picture(remoteTarget, int, int, bool) ([]byte, error) {
	f.reads++
	return f.next, f.problem
}
func (f *captureFixture) stopPicture(remoteTarget, string) { f.stops++ }
func (f *captureFixture) readPicture(t remoteTarget, token string) ([]byte, error) {
	if token == "" {
		panic("blank stream token")
	}
	return f.picture(t, 0, 0, false)
}

func TestWindowCaptureStatusAndCleanup(t *testing.T) {
	d, s, _ := newTestDesk(t)
	f := &captureFixture{remoteFixture: s}
	d.g.native = f
	d.handle(remoteRequest{Op: "home"})
	d.handle(remoteRequest{Op: "inspect", Rev: d.rev, ID: "A"})
	f.permit = true
	d.handle(remoteRequest{Op: "picture", Rev: d.rev})
	f.problem = errors.New("frame_pending")
	if out := d.handle(remoteRequest{Op: "frame", Rev: d.rev}); out["Same"] != "1" || d.view != "picture" {
		t.Fatalf("transient frame destroyed stream: %v", out)
	}
	f.problem = nil
	f.next = []byte("first")
	if out := d.handle(remoteRequest{Op: "frame", Rev: d.rev}); out["Type"] != "Frame" {
		t.Fatal(out)
	}
	f.problem = errors.New("capture_focus")
	if out := d.handle(remoteRequest{Op: "frame", Rev: d.rev}); out["Error"] != "capture_focus" || f.stops != 1 || d.approved {
		t.Fatalf("stale pixels/incorrect reason: %v, stops=%v", out, f.stops)
	}
	if !d.alive() {
		t.Fatal("failed frame disconnected whole remote session")
	}
}
func TestWindowCaptureRejectsEmptyPayload(t *testing.T) {
	d, s, _ := newTestDesk(t)
	f := &captureFixture{remoteFixture: s}
	d.g.native = f
	d.handle(remoteRequest{Op: "home"})
	d.handle(remoteRequest{Op: "inspect", Rev: d.rev, ID: "A"})
	f.permit = true
	d.handle(remoteRequest{Op: "picture", Rev: d.rev})
	if out := d.handle(remoteRequest{Op: "frame", Rev: d.rev}); out["Error"] != "capture_unavailable" || d.approved {
		t.Fatal(out)
	}
}
