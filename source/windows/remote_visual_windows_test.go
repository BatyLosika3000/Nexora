package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Optional real Windows Shell smoke. Creates only a temporary icon and does
// not enumerate/act on personal windows. Requires the matching updated DLL.
func TestVisualShellHighRes(t *testing.T) {
	if os.Getenv("NEXORA_VISUAL_CHECK") != "1" {
		t.Skip("requires explicit opt-in on a Windows desktop")
	}
	sys := newWinRemote(new(Server))
	if sys == nil || !sys.unlocked() {
		t.Fatal("matching DLL and an unlocked, non-elevated session required")
	}
	// The large and small ICO entries have different colours: a scaled-up
	// 16px asset must not pass even if the outer response nominally says 128px.
	var frames [2]bytes.Buffer
	for i, n := range []int{16, 128} {
		im := image.NewRGBA(image.Rect(0, 0, n, n))
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				c := color.RGBA{R: 245, A: 255}
				if i == 1 {
					c = color.RGBA{G: 248, A: 255}
				}
				im.SetRGBA(x, y, c)
			}
		}
		if err := png.Encode(&frames[i], im); err != nil {
			t.Fatal(err)
		}
	}
	var ico bytes.Buffer
	ico.Write([]byte{0, 0, 1, 0, 2, 0})
	offset := uint32(38)
	for i, n := range []byte{16, 128} {
		ico.Write([]byte{n, n, 0, 0, 1, 0, 32, 0})
		binary.Write(&ico, binary.LittleEndian, uint32(frames[i].Len()))
		binary.Write(&ico, binary.LittleEndian, offset)
		offset += uint32(frames[i].Len())
	}
	for _, buf := range frames {
		ico.Write(buf.Bytes())
	}
	path := filepath.Join(t.TempDir(), "Nexora-test.ico")
	if err := os.WriteFile(path, ico.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	data := sys.iconAt(remoteTarget{path: path}, 128)
	im, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	n := im.Bounds().Dx()
	if n < 96 || n > 128 || im.Bounds().Dy() != n {
		t.Fatalf("expected native high-resolution artwork, got %v", im.Bounds())
	}
	r, g, _, _ := im.At(n/2, n/2).RGBA()
	if g < r || g < 0xaaaa {
		t.Fatal("shell returned low-resolution source")
	}
}
