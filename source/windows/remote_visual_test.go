package main

import (
	"fmt"
	"testing"
)

// Exercise the same wire operations as the Android activity, not just slice arithmetic.
type visualFixture struct {
	remoteFixture
	count, lastIconSize int
}

func (f *visualFixture) home() ([]remoteTarget, error) {
	r, e := f.remoteFixture.home()
	r[0].Icon = "appicon"
	return r, e
}
func (f *visualFixture) inspect(remoteTarget) ([]remoteTarget, error) {
	var out []remoteTarget
	for i := 0; i < f.count; i++ {
		id := fmt.Sprintf("c%d", i)
		out = append(out, remoteTarget{remoteRow: remoteRow{ID: id, Kind: "button", Name: id, Actions: "press"}})
	}
	return out, nil
}
func (f *visualFixture) iconAt(t remoteTarget, n int) []byte {
	f.lastIconSize = n
	return []byte("validFixture")
}
func newVisualDesk(t *testing.T, f *visualFixture) *remoteDesk {
	s := new(Server)
	id := generate()
	id.Install = "test-install"
	s.set(id)
	if !s.startRemote(id, f) {
		t.Fatal("enable")
	}
	t.Cleanup(s.stopRemote)
	g := s.remote.Load()
	return &remoteDesk{ctx: g.ctx, g: g, view: "home", icons: map[string]remoteTarget{}}
}
func TestVisualIconSizeOnWire(t *testing.T) {
	f := new(visualFixture)
	d := newVisualDesk(t, f)
	decodeRemote(t, d, d.handle(remoteRequest{Op: "home"}))
	for _, tc := range []struct{ size, want int }{{128, 128}, {160, 160}, {1000000, 160}, {0, 96}} {
		r := d.handle(remoteRequest{Op: "icon", ID: "appicon", X: tc.size})
		if r["Type"] != "Icon" || f.lastIconSize != tc.want {
			t.Fatalf("icon(%d): delivered=%s, source pixels=%d want %d", tc.size, r["Type"], f.lastIconSize, tc.want)
		}
	}
	if d.handle(remoteRequest{Op: "icon", ID: "unlisted"})["Error"] != "stale" {
		t.Fatal("unlisted icon")
	}
}
func TestVisualAllControlsReachable(t *testing.T) {
	f := &visualFixture{count: 350}
	d := newVisualDesk(t, f)
	decodeRemote(t, d, d.handle(remoteRequest{Op: "home"}))
	decodeRemote(t, d, d.handle(remoteRequest{Op: "inspect", ID: "A", Rev: d.rev}))
	seen := map[string]bool{}
	for p := 0; p < 10; p++ {
		next := ""
		for id, r := range d.live {
			if r.Kind == "button" {
				if seen[id] {
					t.Fatalf("duplicate %s", id)
				}
				seen[id] = true
			}
			if r.Actions == "later" {
				next = id
			}
		}
		if next == "" {
			break
		}
		if len(d.live) > 102 {
			t.Fatalf("unbounded phone page: %d", len(d.live))
		}
		decodeRemote(t, d, d.handle(remoteRequest{Op: "later", ID: next, Rev: d.rev}))
	}
	if len(seen) != f.count {
		t.Fatalf("only %d of %d controls reachable", len(seen), f.count)
	}
	if d.handle(remoteRequest{Op: "press", ID: "c0", Rev: d.rev})["Error"] != "stale" {
		t.Fatal("accepted off-page control")
	}
	f.count = 3
	decodeRemote(t, d, d.handle(remoteRequest{Op: "refresh", Rev: d.rev}))
	if len(d.live) != 3 {
		t.Fatal("shrinking UIA tree should clamp last page")
	}
}

func TestVisualPartialNoticeNotActionable(t *testing.T) {
	d := remoteDesk{}
	rows := []remoteTarget{{remoteRow: remoteRow{ID: "a", Kind: "label"}}, {remoteRow: remoteRow{Kind: "_uia_limit"}}}
	out := d.controlPageRows(rows)
	if len(out) != 1 || out[0].ID != "a" || d.status != "uia:partial" {
		t.Fatalf("rows=%+v notice=%q", out, d.status)
	}
}
