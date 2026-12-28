package main

import (
	"bytes"
	"testing"
	"time"
)

func TestTabGesture(t *testing.T) {
	now := time.Now()
	g := tabGesture{start: now.Add(-time.Second)}
	if g.claim(now, now) != "" {
		t.Fatal("no release")
	}
	g.release = now
	if g.claim(now.Add(-2*time.Second), now) != "" {
		t.Fatal("old move")
	}
	v := g.claim(now, now)
	if v == "" || g.claim(now, now) != "" || g.use("invalid", now) || !g.use(v, now) || g.use(v, now) {
		t.Fatal("single use")
	}
	g.release = now
	if g.claim(now, now.Add(3*time.Second)) != "" {
		t.Fatal("stale")
	}
}
func TestNativeMessage(t *testing.T) {
	var buf bytes.Buffer
	msg := browserMessage{Kind: "send", URL: "https://www.youtube.com/watch?v=abc&t=87s"}
	if writeBrowser(&buf, msg) != nil {
		t.Fatal()
	}
	if v, e := readBrowser(&buf); v != msg || e != nil {
		t.Fatal(v, e)
	}
	for _, data := range [][]byte{{0, 0, 0, 0}, {255, 255, 255, 255}, {1, 0, 0, 0, '['}} {
		if _, e := readBrowser(bytes.NewReader(data)); e == nil {
			t.Fatal("framing")
		}
	}
}
