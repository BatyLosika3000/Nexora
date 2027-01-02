package main

import (
	"encoding/json"
	"io"
	"testing"
	"time"
)

// Deliberately keep a request in-flight over the actual serialized RPC pipe.
// A hung status/control action (e.g. a foreground consent dialog) must not
// prevent the child process from beginning its Wails shutdown on X or Alt+F4.
func TestCloseDashboardWhileWorkerRPCIsBusy(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	defer r.Close()
	d := dashboardTransport{replies: make(chan json.RawMessage)}
	release := make(chan json.RawMessage)
	started := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		var q dashboardRequest
		dec := json.NewDecoder(r)
		if dec.Decode(&q) != nil {
			return
		}
		close(started)
		reply, ok := <-release
		if !ok {
			return
		}
		d.replies <- reply
		if dec.Decode(&q) == nil {
			data, _ := json.Marshal(dashboardResponse{Seq: q.Seq})
			d.replies <- data
		}
	}()
	defer func() { close(release) }()
	go d.request(w, "remote_toggle", "on", "", 30*time.Second)
	// Wait until a real request holds the lock, not a scheduler timing guess.
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("ordinary request did not start")
	}

	var closer dashboardCloser
	quit := make(chan struct{}, 2)
	notify := func() { _, _ = d.request(w, "dashboard_hidden", "", "", 30*time.Second) }
	stop := func() { quit <- struct{}{} }
	closer.request(notify, stop)
	closer.request(notify, stop)
	select {
	case <-quit:
	case <-time.After(1500 * time.Millisecond):
		t.Error("dashboard close is stuck behind a busy worker RPC")
	}
	release <- json.RawMessage(`{"Seq":1}`)
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("test worker did not finish")
	}
	closer.quit(stop)
	if len(quit) > 0 && !t.Failed() {
		t.Fatal("duplicate dashboard quit")
	}
}
