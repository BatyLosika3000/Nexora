package main

import (
	"encoding/json"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

type dashboardRequest struct {
	Seq               uint64
	Action, Value, ID string
}
type dashboardResponse struct {
	Seq    uint64
	State  any    `json:"state,omitempty"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}
type dashboardMessage struct {
	Shutdown bool            `json:"shutdown,omitempty"`
	Show     bool            `json:"show,omitempty"`
	Reply    json.RawMessage `json:"reply,omitempty"`
}

// X/Alt+F4 closes the dashboard child, not the synchronization worker.
// Give the worker a brief chance to acknowledge the close (for immediate reopen),
// but never tie the close deadline to its serial RPC queue or to a modal dialog.
// The worker also cleans up preview state when the child process exits.
const dashboardCloseGrace = 500 * time.Millisecond

type dashboardCloser struct {
	requested atomic.Bool
	quitting  atomic.Bool
}

func (c *dashboardCloser) request(notify, quit func()) {
	if !c.requested.CompareAndSwap(false, true) {
		return
	}
	fallback := time.AfterFunc(dashboardCloseGrace, func() { c.quit(quit) })
	go func() {
		notify()
		fallback.Stop()
		c.quit(quit)
	}()
}

func (c *dashboardCloser) quit(quit func()) {
	if c.quitting.CompareAndSwap(false, true) {
		quit()
	}
}

type dashboardTransport struct {
	serial  sync.Mutex
	seq     uint64
	replies chan json.RawMessage
}

func (d *dashboardTransport) request(out io.Writer, action, value, id string, timeout time.Duration) (string, error) {
	d.serial.Lock()
	defer d.serial.Unlock()
	d.seq++
	req := dashboardRequest{Seq: d.seq, Action: action, Value: value, ID: id}
	if err := json.NewEncoder(out).Encode(req); err != nil {
		return "", err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case msg := <-d.replies:
			var header struct{ Seq uint64 }
			if json.Unmarshal(msg, &header) == nil && header.Seq == req.Seq {
				return string(msg), nil
			}
		case <-timer.C:
			return "", errors.New("Nexora: UI request timed out")
		}
	}
}
