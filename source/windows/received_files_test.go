package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestReceivedFileLifecycle(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "one.txt"), filepath.Join(dir, "two.txt")
	for _, path := range []string{a, b} {
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	first := addReceived(nil, "received", a, 1)
	pair := addReceived([]Note{first}, "received", b, 2)
	if data, err := json.Marshal(pair); err != nil || bytes.Contains(data, []byte(filepath.Base(dir))) {
		t.Fatal("private path exposed")
	}
	if n, ok := checkReceived(pair); !ok || n != pair || n.FileCount != 2 || first.FileCount != 1 {
		t.Fatal(n)
	}
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	n, ok := checkReceived(pair)
	if !ok || n.FileCount != 1 || n.Body != "one.txt" || n.Time != 2 {
		t.Fatal(n)
	}
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	if x, ok := checkReceived(n); ok || x != (Note{}) {
		t.Fatal("stale launch", x)
	}
	if err := os.Mkdir(a, 0700); err != nil {
		t.Fatal(err)
	}
	if x, ok := checkReceived(n); ok || x != (Note{}) {
		t.Fatal("directory treated as file")
	}
}
func TestFractionalPanelEdge(t *testing.T) {
	for _, s := range []float64{.8, 1, 1.25, 1.5, 2} {
		for _, width := range []float64{112, 450} {
			b := edgeBuffer{make([]uint32, 1100*250), 1100, 250, s}
			c := newNoticeContour(width, 41.37)
			b.attachedMaterial(550/s, c, 0x444444, 1, .1, .12)
			y := int(c.h * s)
			want := math.Round((c.h*s - float64(y)) * 255)
			if got := b.pix[y*b.w+550] >> 24; float64(got) != want {
				t.Fatal(s, got, want)
			}
			for i := 0; i <= y; i++ {
				for x := 0; x < 550; x++ {
					if b.pix[i*b.w+x] != b.pix[i*b.w+1099-x] {
						t.Fatal("asymmetric rim", s, i, x)
					}
				}
			}
		}
	}
}

func TestViewedDownloadsPreservesOtherCards(t *testing.T) {
	first := addReceived(nil, "received", "file1", 1)
	other := Note{ID: "other", Title: "file1", FileCount: 2}
	all := []Note{other, first}
	seen := receivedSnapshot(all)
	if len(seen) != 1 || currentFileIndex(all, seen[0]) != 1 {
		t.Fatal("wrong notification selected")
	}
	second := addReceived(all, first.ID, "file2", 2)
	all[1] = second
	if currentFileIndex(all, seen[0]) != -1 {
		t.Fatal("late folder result dismissed a new transfer")
	}
	if currentFileIndex(all, other) != -1 {
		t.Fatal("unrelated alert dismissed")
	}
}
