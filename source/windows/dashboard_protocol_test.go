package main

import (
	"bufio"
	"encoding/json"
	"io"
	"testing"
	"time"
)

func TestDashboardTransportMatchesReplies(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	d := dashboardTransport{replies: make(chan json.RawMessage, 8)}
	done := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			var req dashboardRequest
			if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
				done <- err
				return
			}
			// A previous reply must not satisfy the next request.
			stale, _ := json.Marshal(dashboardResponse{Seq: req.Seq - 1, Error: "stale"})
			d.replies <- stale
			valid, _ := json.Marshal(dashboardResponse{Seq: req.Seq, Result: req.Action})
			d.replies <- valid
		}
		done <- sc.Err()
	}()
	for _, a := range []string{"", "panel_preview", "panel_save", "panel_cancel", "dashboard_hidden"} {
		response, err := d.request(w, a, "test", "1", time.Second)
		if err != nil {
			t.Fatal(err)
		}
		var data dashboardResponse
		if err = json.Unmarshal([]byte(response), &data); err != nil || data.Result != a || data.Error != "" {
			t.Fatalf("incorrect response: %#v %v", data, err)
		}
	}
	w.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
func TestDashboardTransportTimeout(t *testing.T) {
	d := dashboardTransport{replies: make(chan json.RawMessage)}
	if _, err := d.request(io.Discard, "panel_preview", "", "", 10*time.Millisecond); err == nil {
		t.Fatal("missing response accepted")
	}
}
