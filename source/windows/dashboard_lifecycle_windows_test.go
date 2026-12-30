package main

import (
	"os/exec"
	"sync/atomic"
	"testing"
	"time"
)

func TestDashboardCloseOnceAfterNotification(t *testing.T) {
	var c dashboardCloser
	var calls atomic.Int32
	notified := make(chan struct{})
	release := make(chan struct{})
	quit := make(chan struct{}, 2)
	notify := func() { calls.Add(1); close(notified); <-release }
	closeUI := func() { quit <- struct{}{} }
	c.request(notify, closeUI)
	select {
	case <-notified:
	case <-time.After(time.Second):
		t.Fatal("close notification not sent")
	}
	c.request(notify, closeUI)
	if c.quitting.Load() {
		t.Fatal("quit before parent acknowledges close")
	}
	close(release)
	select {
	case <-quit:
	case <-time.After(time.Second):
		t.Fatal("dashboard did not quit")
	}
	c.quit(closeUI)
	if !c.quitting.Load() || calls.Load() != 1 || len(quit) != 0 {
		t.Fatal("duplicate close or quit")
	}
}

func TestDashboardReopenQueuedWhileClosing(t *testing.T) {
	h := dashboardHost{cmd: &exec.Cmd{}, out: make(chan dashboardMessage, 4), closing: true}
	h.open("settings", nil, nil, nil, nil)
	if !h.reopen || h.route != "settings" || len(h.out) != 0 {
		t.Fatal("reopen lost or sent to exiting child")
	}
	h.open("graphics", nil, nil, nil, nil)
	if !h.reopen || h.route != "graphics" || len(h.out) != 0 {
		t.Fatal("did not preserve latest route")
	}
}

func TestDashboardOpenExistingShowsWithoutRestart(t *testing.T) {
	h := dashboardHost{cmd: &exec.Cmd{}, out: make(chan dashboardMessage, 4)}
	h.open("home", nil, nil, nil, nil)
	if h.reopen || len(h.out) != 1 || !(<-h.out).Show {
		t.Fatal("existing dashboard should be restored")
	}
}
