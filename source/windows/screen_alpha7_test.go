package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"sync"
	"testing"
	"time"
)

type buttonTrace struct {
	sync.Mutex
	ops []string
}

func (p *buttonTrace) desktop(op, text string, x, y int) ([]byte, bool) {
	p.Lock()
	defer p.Unlock()
	p.ops = append(p.ops, op)
	return nil, true
}
func TestDragReleaseAndCancel(t *testing.T) {
	p := &buttonTrace{}
	d := screenDrag{provider: p}
	defer d.release()
	now := time.Now()
	for _, s := range []string{"down", "drag", "hold", "up", "up", "down"} {
		if d.handle(remoteRequest{Op: s, Rev: 1}, &now)["OK"] != "1" {
			t.Fatal(s)
		}
	}
	d.release()
	if d.handle(remoteRequest{Op: "drag", Rev: 1}, &now)["Error"] != "stale" {
		t.Fatal("orphan drag")
	}
	p.Lock()
	defer p.Unlock()
	want := []string{"pressLeft", "dragMove", "releaseLeft", "pressLeft", "releaseLeft"}
	if len(p.ops) != len(want) {
		t.Fatal(p.ops)
	}
	for i, v := range want {
		if p.ops[i] != v {
			t.Fatal(p.ops)
		}
	}
}
func TestDragWatchdog(t *testing.T) {
	p := &buttonTrace{}
	d := screenDrag{provider: p}
	defer d.release()
	now := time.Now()
	d.handle(remoteRequest{Op: "down", Rev: 1}, &now)
	for time.Since(now) < 2300*time.Millisecond {
		p.Lock()
		released := len(p.ops) == 2 && p.ops[1] == "releaseLeft"
		p.Unlock()
		if released {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("no automatic release")
}
func TestDesktopPatchStream(t *testing.T) {
	var p desktopPatch
	w, h := 1199, 675
	full := image.Rect(0, 0, w, h)
	a := make([]byte, 8+w*h*4)
	binary.LittleEndian.PutUint32(a, uint32(w))
	binary.LittleEndian.PutUint32(a[4:], uint32(h))
	box, b, ok := p.encode(a)
	if !ok || box != full {
		t.Fatal(box)
	}
	size := len(b)
	copyFrame := bytes.Clone(a)
	if r, _, ok := p.encode(copyFrame); !ok || !r.Empty() {
		t.Fatal("unchanged")
	}
	for x := 346; x < 565; x++ {
		copyFrame[8+4*(w*134+x)] = 255
	}
	box, b, ok = p.encode(copyFrame)
	if !ok || !image.Rect(346, 134, 565, 135).In(box) || len(b) >= size {
		t.Fatal(box)
	}
	t.Logf("full %d bytes; changed strip %d bytes", size, len(b))
	im, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil || im.Bounds().Size() != box.Size() {
		t.Fatal(err)
	}
	updated := bytes.Clone(copyFrame)
	updated[len(updated)-4] = 72
	if r, _, ok := p.encode(updated); !ok || !image.Pt(w-1, h-1).In(r) {
		t.Fatal("edge", r)
	}
	if _, _, ok := p.encode(nil); ok {
		t.Fatal("malformed")
	}
}
