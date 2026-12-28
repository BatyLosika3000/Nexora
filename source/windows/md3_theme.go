package main

// Material 3 inspired dark tonal palette for the desktop application.
// Kept separate from native controls so contrast can be tested cross-platform.
var (
	mdBase       uint32 = 0x14141b
	mdSurface    uint32 = 0x1d1d27
	mdRaised     uint32 = 0x282837
	mdField      uint32 = 0x242431
	mdPrimary    uint32 = 0xcbbaff
	mdOnPrimary  uint32 = 0x33205f
	mdSelected   uint32 = 0x49386f
	mdOnSelected uint32 = 0xeee4ff
	mdText       uint32 = 0xf0edf8
	mdMuted      uint32 = 0xc4bfd1
	mdOutline    uint32 = 0x6d687e
	mdDisabled   uint32 = 0x8e899d
	mdDisabledBg uint32 = 0x30303d
	mdSuccess    uint32 = 0x8ce3bb
	mdError      uint32 = 0xffb4ab
)

func mdButtonColors(role string, parent uint32, enabled, hover, pressed bool) (bg, fg, outline uint32) {
	bg, fg = mdRaised, mdText
	switch role {
	case "primary":
		bg, fg = mdPrimary, mdOnPrimary
	case "outlined":
		bg, fg, outline = parent, mdPrimary, mdOutline
	case "danger":
		bg, fg = edgeTint(mdSurface, mdError, .12), mdError
	}
	if !enabled {
		return mdDisabledBg, mdDisabled, 0
	}
	if pressed {
		bg = edgeTint(bg, fg, .16)
	} else if hover {
		bg = edgeTint(bg, fg, .08)
	}
	return
}
