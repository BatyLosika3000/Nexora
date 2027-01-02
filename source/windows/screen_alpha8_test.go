package main

import (
	"testing"
	"time"
)

type retrySource []byte

func (r retrySource) rawScreen(int, []byte) ([]byte, bool) { return r, r != nil }
func TestScreenTransientFrameDoesNotClearOrRenew(t *testing.T) {
	d, _, _ := newTestDesk(t)
	raw := retrySource{1, 0, 0, 0, 1, 0, 0, 0, 100, 90, 80, 0}
	read := func(b retrySource) map[string]string { return d.patchFrame(b, remoteRequest{}, map[string]string{}) }
	if read(raw)["Type"] != "Frame" {
		t.Fatal("missing initial frame")
	}
	prev := d.lastRead
	r := read(retrySource("RT"))
	if r["Retry"] != "1" || r["Data"] != "" || d.lastRead != prev || d.patch.last == nil {
		t.Fatal(r)
	}
	if read(raw)["Same"] != "1" {
		t.Fatal("lost frame after retry")
	}
	d.lastRead = time.Now().Add(-time.Second)
	if read(retrySource("RT"))["Error"] != "screenPaused" || !d.lastRead.IsZero() || d.patch.last != nil {
		t.Fatal("did not pause")
	}
	if read(raw)["Type"] != "Frame" {
		t.Fatal("no refresh")
	}
	if read(nil)["Error"] != "screenPaused" || d.patch.last != nil {
		t.Fatal("privacy failure")
	}
}
