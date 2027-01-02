package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type screenStub struct {
	frame []byte
	calls int
}

func (s *screenStub) desktop(op, text string, x, y int) ([]byte, bool) {
	if op == "screen" {
		return s.frame, s.frame != nil
	}
	s.calls++
	return nil, true
}
func TestScreenProtocol(t *testing.T) {
	d, f, _ := newTestDesk(t)
	p := &screenStub{frame: bytes.Repeat([]byte{9}, 40000)}
	cmd := func(op string) map[string]string { return d.screenHandle(p, remoteRequest{Op: op, Rev: 1}) }
	if cmd("frame")["Error"] != "denied" || cmd("desktop")["OK"] != "1" || cmd("home")["Error"] != "unsupported" || cmd("click")["Error"] != "stale" {
		t.Fatal("handshake")
	}
	r := cmd("frame")
	encoded := r["Data"]
	for r["More"] == "1" {
		r = cmd("part")
		encoded += r["Data"]
	}
	if r["More"] != "" || encoded != base64.StdEncoding.EncodeToString(p.frame) || cmd("frame")["Same"] != "1" {
		t.Fatal("chunks")
	}
	for _, op := range []string{"click", "right", "type", "wheelUp", "wheelDown", "erase", "enter"} {
		if cmd(op)["OK"] != "1" {
			t.Fatal(op)
		}
	}
	d.lastRead = time.Now().Add(-5 * time.Second)
	if cmd("click")["Error"] != "stale" {
		t.Fatal("old")
	}
	p.frame = nil
	if cmd("frame")["Error"] != "screenPaused" || cmd("type")["Error"] != "stale" {
		t.Fatal("paused")
	}
	f.locked.Store(true)
	if cmd("frame") != nil || p.calls != 7 {
		t.Fatal("locked")
	}
}
func TestClipBitmapData(t *testing.T) {
	path := t.TempDir() + "/clip.png"
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{1, 2, 3, 255})
	if png.Encode(f, img) != nil || f.Close() != nil {
		t.Fatal("write")
	}
	if !bytes.Equal(decodePhoto(path), []byte{1, 0, 0, 0, 1, 0, 0, 0, 3, 2, 1, 255}) {
		t.Fatal("BGRA")
	}
	os.WriteFile(path, []byte("broken"), 0600)
	if decodePhoto(path) != nil {
		t.Fatal("invalid")
	}
}
func (f *remoteFixture) desktop(op, text string, x, y int) ([]byte, bool) {
	switch op {
	case "cursor":
		return []byte{10, 0, 0, 0, 20, 0, 0, 0}, true
	case "move":
		return nil, true
	case "screen":
		return bytes.Repeat([]byte{9}, 40000), true
	case "click":
		return nil, x == 347 && y == 9570
	case "type":
		return nil, text == "Привет"
	}
	return nil, false
}
func TestPhotoOnlyAfterVerifiedUpload(t *testing.T) {
	for _, tc := range []struct{ flag, corrupt bool }{{true, false}, {false, false}, {true, true}} {
		s := handoffServer(t)
		var data bytes.Buffer
		if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data.Bytes())
		if tc.corrupt {
			sum[0] ^= 1
		}
		id := strings.Repeat("3", 32)
		copied := false
		s.photoReceived = func(path, install string) { copied = len(decodePhoto(path)) == 24 }
		s.mu.Lock()
		r := s.beginUploadLocked(uploadRequest{ID: id, Name: "test.png", Size: int64(data.Len()), SHA256: hex.EncodeToString(sum[:]), Session: "phone", ClipPhoto: tc.flag})
		if r["Status"] != "ready" {
			s.mu.Unlock()
			t.Fatal(r)
		}
		s.uploadChunkLocked(uploadChunk{ID: id, Data: base64.StdEncoding.EncodeToString(data.Bytes())})
		result := s.finishBluetoothUploadLocked(id)
		s.mu.Unlock()
		if copied != (tc.flag && !tc.corrupt) || (result["Status"] == "ok") == tc.corrupt {
			t.Fatal(tc, result)
		}
	}
}

func TestIndependentScreenAndPointer(t *testing.T) {
	d, _, _ := newTestDesk(t)
	recent := new(atomic.Pointer[time.Time])
	display, phone := net.Pipe()
	input, pad := net.Pipe()
	defer phone.Close()
	defer pad.Close()
	phone.SetDeadline(time.Now().Add(4 * time.Second))
	pad.SetDeadline(time.Now().Add(4 * time.Second))
	videoKey, mouseKey := generate(), generate()
	go func() { defer display.Close(); d.g.serveDisplay(d.ctx, display, videoKey, recent) }()
	go func() { defer input.Close(); d.g.serveInput(d.ctx, input, mouseKey, recent) }()
	frames := testControlPeer(t, videoKey, phone)
	controls := testControlPeer(t, mouseKey, pad)
	q := func(op string) packet {
		return packet{Install: d.g.id.Install, Remote: &remoteRequest{Op: op, X: 347, Y: 9570, Rev: 1}}
	}
	if controls(q("move"), 1)["Error"] != "stale" {
		t.Fatal("input before first frame")
	}
	if frames(q("desktop"), 1)["OK"] != "1" {
		t.Fatal("open")
	}
	request := q("frame")
	request.Remote.Y = 1
	request.Remote.X = 1200
	if r := frames(request, 2); r["CX"] != "10" || r["CY"] != "20" || r["Data"] == "" {
		t.Fatal("cursor metadata missing")
	}
	// No more reads from video. Its next challenge blocks on net.Pipe.
	if controls(q("move"), 2)["OK"] != "1" || controls(q("click"), 3)["OK"] != "1" {
		t.Fatal("independent input")
	}
	if controls(request, 4)["Error"] != "unsupported" {
		t.Fatal("frame on input channel")
	}
	if frames(q("click"), 3)["Error"] != "unsupported" {
		t.Fatal("click on video channel")
	}
	if r := frames(request, 4); r["Same"] != "1" || r["CX"] != "10" || r["Data"] != "" {
		t.Fatal("idle cursor update")
	}
	recent.Store(nil)
	if controls(q("click"), 5)["Error"] != "stale" {
		t.Fatal("paused")
	}
}
