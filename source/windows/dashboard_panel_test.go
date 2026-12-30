package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"os"
	"strings"
	"testing"
)

func TestPanelEditorDraftAndRollback(t *testing.T) {
	original := applyPreset(defaultPanelAppearance(), "Smoke")
	var edit panelEditSession
	if edit.begin(original) != original {
		t.Fatal("incorrect initial value")
	}
	v := original
	v.Scale = 80
	v.Opacity = 88
	v.Position = 75
	if edit.begin(v) != original {
		t.Fatal("opened over original preview")
	}
	raw, _ := json.Marshal(v)
	parsed, err := decodePanelDraft(string(raw))
	if err != nil || parsed != v {
		t.Fatalf("roundtrip: %#v %v", parsed, err)
	}
	if got, ok := edit.finish(false, v); !ok || got != original {
		t.Fatal("cancel failed")
	}
	edit.begin(original)
	if got, ok := edit.finish(true, v); !ok || got != v {
		t.Fatal("save failed")
	}
	if _, ok := edit.finish(false, v); ok {
		t.Fatal("saved change must not be rolled back")
	}
	v.Scale = 141
	raw, _ = json.Marshal(v)
	if _, err = decodePanelDraft(string(raw)); err == nil {
		t.Fatal("invalid scale accepted")
	}
	v = original
	v.Primary = true
	v.Monitor = "DISPLAY2"
	raw, _ = json.Marshal(v)
	if _, err = decodePanelDraft(string(raw)); err == nil {
		t.Fatal("ambiguous monitor accepted")
	}
}
func TestDashboardPreviewAllModes(t *testing.T) {
	for _, theme := range []string{"Smoke", "Frost", "Ink", "Orbit"} {
		for _, scale := range []int{80, 100, 140} {
			v := applyPreset(defaultPanelAppearance(), theme)
			v.Scale = scale
			v.Opacity = 93
			if theme == "Orbit" {
				v = orbitDefault()
				v.Scale = scale
			}
			for mode := 0; mode < 6; mode++ {
				data := dashboardPanelImage(v, mode)
				const prefix = "data:image/png;base64,"
				if !strings.HasPrefix(data, prefix) {
					t.Fatalf("no preview for %s/%d/%d", theme, scale, mode)
				}
				raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(data, prefix))
				if err != nil {
					t.Fatal(err)
				}
				img, err := png.Decode(bytes.NewReader(raw))
				if err != nil {
					t.Fatal(err)
				}
				if img.Bounds().Dx() != 640 || img.Bounds().Dy() != 174 {
					t.Fatal("incorrect preview size")
				}
				if p := os.Getenv("NEXORA_PREVIEW_FIXTURE"); p != "" && theme == "Orbit" && scale == 100 && mode == 1 {
					if err = os.WriteFile(p, raw, 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
}
func TestIndependentDockSizes(t *testing.T) {
	a := defaultPanelAppearance()
	a.Scale = 87
	a.ModeScale = [6]int{50, 83, 0, 119, 65, 140}
	raw, _ := json.Marshal(a)
	v, e := decodePanelDraft(string(raw))
	if e != nil || v != a {
		t.Fatal(v, e)
	}
	for i, want := range []int{50, 83, 87, 119, 65, 140} {
		if v.forMode(i).scaledDPI(100, 3000) != want {
			t.Fatal(i)
		}
	}
	if v.Scale != 87 {
		t.Fatal("changed default")
	}
	for _, size := range []int{49, 141, -1} {
		v.ModeScale[2] = size
		raw, _ = json.Marshal(v)
		if _, e = decodePanelDraft(string(raw)); e == nil {
			t.Fatal(size)
		}
	}
}

func TestDockSizesPersistAtFifty(t *testing.T) {
	path := t.TempDir() + "/panel.json"
	a := orbitDefault()
	for i := range a.ModeScale {
		a.ModeScale[i] = 50
		if e := writePanelAppearance(path, a); e != nil {
			t.Fatal(e)
		}
		b := readPanelAppearance(path)
		if b != a {
			t.Fatal("draft lost on disk", i, b)
		}
		for mode := 0; mode < 6; mode++ {
			want := 100
			if mode <= i {
				want = 50
			}
			if b.forMode(mode).Scale != want {
				t.Fatal(i, mode, b)
			}
		}
	}
}
