package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// This configuration contains appearance only, never pairing information.
type panelAppearance struct {
	phoneStyle
	dockStyle
	Floating   bool   `json:"floating,omitempty"`
	Theme      string `json:"theme,omitempty"`
	ModeScale  [6]int `json:"modeScale"`
	Scale      int    `json:"scale"`
	Opacity    int    `json:"opacity"`
	Position   int    `json:"position"`
	Offset     int    `json:"offset"`
	Corners    int    `json:"corners"`
	Speed      int    `json:"speed"`
	Monitor    string `json:"monitor,omitempty"`
	Primary    bool   `json:"primaryMonitor"`
	Background uint32 `json:"background"`
	Accent     uint32 `json:"accent"`
	Text       uint32 `json:"text"`
}

func defaultPanelAppearance() panelAppearance {
	return panelAppearance{Theme: "MD3", Scale: 100, Opacity: 100, Position: 50, Corners: 100, Speed: 100, Background: islandBackground, Accent: islandAccent, Text: islandInk}
}
func (a panelAppearance) normalized() panelAppearance {
	a.dockStyle = a.dockStyle.bounded()
	a.phoneStyle = a.phoneStyle.boundedPhone()
	a.Scale = max(50, min(140, a.Scale))
	for i, x := range a.ModeScale {
		if x != 0 {
			a.ModeScale[i] = max(50, min(140, x))
		}
	}
	a.Opacity = max(45, min(100, a.Opacity))
	a.Position = max(0, min(100, a.Position))
	a.Offset = max(0, min(32, a.Offset))
	a.Corners = max(0, min(100, a.Corners))
	a.Speed = max(50, min(200, a.Speed))
	a.Theme = presetByName(a.Theme).name
	a.Background &= 0xffffff
	a.Accent &= 0xffffff
	a.Text &= 0xffffff
	return a
}
func readPanelAppearance(path string) panelAppearance {
	a := defaultPanelAppearance()
	if data, err := os.ReadFile(path); err == nil && len(data) <= 8192 {
		if json.Unmarshal(data, &a) == nil {
			return a.normalized()
		}
	}
	return defaultPanelAppearance()
}
func writePanelAppearance(path string, a panelAppearance) error {
	data, err := json.MarshalIndent(a.normalized(), "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "panel-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func parsePanelColor(s string) (uint32, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return 0, fmt.Errorf("%s", localText("цвет должен быть в формате #RRGGBB"))
	}
	n, e := strconv.ParseUint(s, 16, 24)
	return uint32(n), e
}
func panelHex(n uint32) string { return fmt.Sprintf("#%06X", n&0xffffff) }
func (a panelAppearance) raised() uint32 {
	if a.Background == islandBackground && a.Text == islandInk {
		return islandRaised
	}
	return edgeTint(a.Background, a.Text, .09)
}
func (a panelAppearance) button() uint32 {
	if a.Background == islandBackground && a.Text == islandInk && a.Accent == islandAccent {
		return islandButton
	}
	return edgeTint(a.Background, a.Accent, .25)
}
func (a panelAppearance) muted() uint32 {
	if a.Background == islandBackground && a.Text == islandInk {
		return islandMuted
	}
	return edgeTint(a.Text, a.Background, .25)
}
func (a panelAppearance) contour(w, h float64) noticeContour {
	c := newNoticeContour(w, h)
	q := float64(a.Corners) / 100
	c.r *= q
	c.flare *= q
	if a.Floating {
		c.flare = 0
		c.r = min(w/2, h/2, 36.) * q
		c.top = c.r
	}
	return c
}
func (a panelAppearance) duration(d time.Duration) time.Duration {
	return d * 150 / time.Duration(max(50, a.Speed))
}
func (a panelAppearance) center(left, right, reserve int32) int32 {
	span := max(int32(0), right-left-reserve)
	return left + (right-left-span)/2 + int32(int64(span)*int64(a.Position)/100)
}

// Shared logical size and reserved shoulders for every state of the panel.
const panelReserveWidth = max(noticeSurfaceWidth, popupWidth+68)

func panelPixels(logical, dpi int) int { return int(math.Round(float64(logical) * float64(dpi) / 96)) }
func panelPixelBounds(x, y, w, h, dpi int) (int, int, int, int) {
	left, top := panelPixels(x, dpi), panelPixels(y, dpi)
	return left, top, panelPixels(x+w, dpi) - left, panelPixels(y+h, dpi) - top
}
func panelHit(px, py, x, y, w, h, dpi int) bool {
	l, t, w, h := panelPixelBounds(x, y, w, h, dpi)
	return px >= l && px < l+w && py >= t && py < t+h
}

// Zero means the saved global size, including for settings from Alpha 9.
func (a panelAppearance) forMode(mode int) panelAppearance {
	if mode >= 0 && mode < len(a.ModeScale) && a.ModeScale[mode] != 0 {
		a.Scale = a.ModeScale[mode]
	}
	return a
}
func (a panelAppearance) scaledDPI(dpi, width int) int {
	// Keep the entire layered surface inside a narrow monitor.
	scale := (max(1, dpi)*a.Scale + 50) / 100
	if width > 0 {
		scale = min(scale, width*96/panelReserveWidth)
	}
	return max(1, scale)
}

func (a panelAppearance) flowContour(w, h, card float64) noticeContour {
	c := a.contour(w, h)
	q := max(0, min(1, card))
	// Limit the inward bend so the shoulders stay wider than the body.
	c.neck = min(.20, .58*c.flare/max(1., w/2-12)) * math.Sin(math.Pi*q) * smoothStep(h/28) * float64(a.Corners) / 100
	return c
}

func orbitDefault() panelAppearance {
	a := applyPreset(defaultPanelAppearance(), "Orbit")
	a.Floating = true
	a.Offset = 8
	a.Speed = 150
	a.dockStyle = dockStyle{Glass: 64, Shine: 48, Rim: 38, Tint: 42, Light: 27, Shadow: 45, Softness: 18, Lift: 6, Glow: 12, GlowColor: 0x75d5ff}
	a.Opacity = 94
	return a
}
