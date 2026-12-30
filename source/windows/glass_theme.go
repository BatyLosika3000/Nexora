package main

type glassPreset struct {
	name                    string
	background, accent, ink uint32
	opacity                 int
	rim, tint               float64
}

var glassPresets = []glassPreset{
	{"MD3", islandBackground, islandAccent, islandInk, 100, 0, 0},
	{"Air", 0xf4f6fb, 0x0053ba, 0x161b24, 97, .52, .06},
	{"Graphite", 0x181818, 0xe2e2e2, 0xfafafa, 100, .10, .018},
	{"Adwaita", 0x202124, 0x83baff, 0xf8f8fa, 100, .15, .035},
	{"Nord", 0x2e3440, 0x88c0d0, 0xeceff4, 99, .16, .025},
	{"Latte", 0xeff1f5, 0x6631b3, 0x353649, 99, .32, .04},
	{"Tokyo Night", 0x1a1b26, 0x91b3ff, 0xd7e0ff, 99, .18, .04},
	{"Orbit", 0x090b10, 0x66d4ff, 0xf8fbff, 100, .15, .022},
	{"Aurora", 0x122126, 0x78edc8, 0xf0fffb, 98, .36, .085},
	{"Dusk", 0x211c30, 0xffc28a, 0xfff8f2, 98, .24, .07},
	{"Obsidian", 0x101218, 0xc3d1e8, 0xf6f7fa, 100, .12, .035},
	{"Frost", 0xf0f6fc, 0x245d88, 0x152638, 94, .50, .09},
	{"Smoke", 0x242a34, 0xaac7e8, 0xf5f7fa, 93, .32, .14},
	{"Crystal", 0x14283f, 0x9bd5ff, 0xf5f9ff, 91, .62, .20},
	{"Ink", 0x151b38, 0xa6c8ff, 0xf5f7ff, 100, .18, .09},
	{"Pearl", 0xf7f0e5, 0x705238, 0x332a23, 96, .46, .065},
	{"Adaptive", 0x273c35, 0xc1ebd2, 0xf3fffa, 94, .33, .13},
	{"Mono", 0x151515, 0xeeeeee, 0xf5f5f5, 100, .10, .045},
}

func presetByName(name string) glassPreset {
	for _, p := range glassPresets {
		if p.name == name {
			return p
		}
	}
	return glassPresets[0]
}
func applyPreset(a panelAppearance, name string) panelAppearance {
	p := presetByName(name)
	a.Theme = p.name
	a.Background, a.Accent, a.Text, a.Opacity = p.background, p.accent, p.ink, p.opacity
	return a
}
func adaptivePreset(a panelAppearance, accent uint32) panelAppearance {
	a.Background = edgeTint(0x171b22, accent, .19)
	a.Accent = edgeTint(0xffffff, accent, .36)
	a.Text = 0xf5f8fc
	return a
}
func (a panelAppearance) material() glassPreset { return presetByName(a.Theme) }

// The exact same material is evaluated in the native notification window
// and the per-pixel-alpha player. No solid inset panel or top border.
func materialRow(col uint32, tint, p float64) uint32 {
	p = max(0, min(1, p))
	if tint <= 0 {
		return col
	}
	top := tint * (1 - p) * (1 - p)
	v := edgeTint(col, 0xffffff, top)
	return edgeTint(v, 0x000000, tint*.42*p*p)
}
func (a panelAppearance) materialColor(p float64) uint32 {
	return a.lightRow(materialRow(a.Background, a.material().tint, p), p)
}
func (a panelAppearance) paintSurface(b edgeBuffer, mid float64, c noticeContour, col uint32, alpha float64, gradient bool) {
	p := a.material()
	tint := p.tint
	if !gradient {
		tint = 0
	}
	b.paintDock(mid, c, col, alpha, p.rim, tint, a)
	a.optics(b, mid, c, alpha)
}

// Preserve custom legacy colors; upgrade the unmodified stock palette once.
func upgradePanelAppearance(a panelAppearance, legacy bool) panelAppearance {
	if legacy && a.Background == islandBackground && a.Accent == islandAccent && a.Text == islandInk {
		oldOpacity := a.Opacity
		a = applyPreset(a, "Smoke")
		if oldOpacity != 100 {
			a.Opacity = oldOpacity
		}
	}
	return a
}
func desktopLight(a panelAppearance) bool {
	return (float64(a.Background>>16&255)*.2126 + float64(a.Background>>8&255)*.7152 + float64(a.Background&255)*.0722) > 150
}

// Main window takes the selected palette on startup. Overlay themes preview live.
func setDesktopPalette(a panelAppearance) {
	if a.Theme == "MD3" {
		return
	}
	light := desktopLight(a)
	mdBase = edgeTint(a.Background, 0x080e1c, .43)
	if light {
		mdBase = edgeTint(a.Background, 0x6b7896, .14)
	}
	mdSurface = a.Background
	mdRaised = a.raised()
	mdField = edgeTint(a.Background, mdBase, .64)
	if light {
		mdField = edgeTint(a.Background, 0xffffff, .48)
	}
	mdPrimary = a.Accent
	mdText = a.Text
	mdMuted = a.muted()
	mdOnPrimary = a.Background
	mdSelected = edgeTint(a.Background, a.Accent, .24)
	mdOnSelected = a.Text
	mdOutline = edgeTint(a.Background, a.Text, .30)
	mdDisabled = edgeTint(a.Text, a.Background, .42)
	mdDisabledBg = edgeTint(a.Background, a.Text, .10)
	if light {
		mdSuccess = 0x166c43
		mdError = 0x9c3030
	} else {
		mdSuccess = 0x8ce3bb
		mdError = 0xffb4ab
	}
}

func (a panelAppearance) historyCardColor() uint32  { return edgeTint(a.Background, a.Text, .065) }
func (a panelAppearance) historyHoverColor() uint32 { return edgeTint(a.Background, a.Text, .145) }
