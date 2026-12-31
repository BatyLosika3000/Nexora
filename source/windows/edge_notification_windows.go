package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

type edgeNotice struct {
	previewMode             int
	previewVisible          bool
	previewShape            islandMotion
	shadow                  shadowWindow
	closingApps             []Note
	closingCount            int
	gpu                     panelGPU
	stats                   renderStats
	pointer                 panelPointer
	noticeTitle, noticeBody win.HFONT
	playerVisibility
	historyFirst                                    bool
	mediaMouseX, mediaMouseY                        float64
	mediaAt, mediaDraw, mediaChangeAt, playChangeAt time.Time
	mediaPrevious                                   mediaSnapshot
	mediaPreviousCover                              image.Image
	previousPlaying                                 bool
	mediaOldHover                                   string
	mediaHoverAt                                    time.Time
	volumeFrom                                      float64
	positionCorrection                              float64
	volumeAt                                        time.Time
	mediaHover, mediaDrag, pressedTrack             string
	controlPress, controlHover                      float64

	monitorCheck time.Time
	demo         edgeEvent
	player       edgeEvent
	media        mediaSnapshot

	mediaCover                                image.Image
	mediaPressed, mediaPressedSession         string
	mediaPressVolume                          bool
	hwnd                                      win.HWND
	zone                                      *dropZone
	popup                                     *notificationPopup
	active, pending                           *edgeEvent
	idle                                      edgeEvent
	unread                                    []*edgeEvent
	compact                                   bool
	collapseAt                                time.Time
	privacy                                   bool
	started, exiting, until, pendingAt        time.Time
	work                                      win.RECT
	ink, secondary, highlight, bg             uint32
	dpi                                       int
	dirty                                     bool
	layer, mask, textMask                     edgeLayer
	normal, bold                              win.HFONT
	icon                                      image.Image
	contour, pressedContour                   noticeContour
	mid, frameScale, pressedMid, pressedScale float64
	frameAlpha                                float64
	press                                     noticePress
	hover                                     noticeHover
	pressed, activation                       *edgeEvent
	motion                                    islandMotion
	previous                                  *edgeEvent
	previousIcon                              image.Image
	changeAt, resultAt, lastFrame             time.Time
	fill                                      float64
	badgeCount, badgeOldCount                 int
	badgeAt                                   time.Time
	icons                                     map[string]image.Image
	cancelUpload                              func()
	activateAt, lostUpAt                      time.Time
}

// A single native layered HWND, without a child composite intercepting mouse
// messages. Only this window receives button presses; no global mouse hook.
var noticeClassName = windows.StringToUTF16("PhoneBridge.EdgeNotice.126")
var noticeClassReady bool
var noticeWindows = map[win.HWND]*edgeNotice{}
var noticeWindowProc = syscall.NewCallback(edgeNoticeProc)

func edgeNoticeProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	e := noticeWindows[hwnd]
	if e == nil {
		return win.DefWindowProc(hwnd, msg, wParam, lParam)
	}
	now := time.Now()
	// Use message coordinates, not the current cursor position: a fast
	// move immediately after a mouse-up must not change its click target.
	point := func(screen bool) (float64, float64) {
		p := win.POINT{X: int32(int16(lParam & 0xffff)), Y: int32(int16((lParam >> 16) & 0xffff))}
		if screen {
			win.ScreenToClient(hwnd, &p)
		}
		return float64(p.X), float64(p.Y)
	}
	switch msg {
	case win.WM_MOUSEACTIVATE:
		return 3 // MA_NOACTIVATE: do not steal focus on mouse-down.
	case win.WM_NCHITTEST:
		x, y := point(true)
		if e.hit(x, y, e.press.held) {
			return win.HTCLIENT
		}
		return ^uintptr(0) // HTTRANSPARENT
	case win.WM_LBUTTONDOWN:
		x, y := point(false)
		if e.active != nil && e.activation == nil && e.press.down(now, e.hit(x, y, false), e.zone.reduce) {
			e.pressed = e.active
			if e.active == &e.player && !e.compact {
				e.mediaPressed = e.mediaHit(x, y, false)
				e.mediaPressedSession = e.media.Session
				e.pressedTrack = e.media.Track
				e.mediaDrag = e.mediaPressed
				e.mediaPressVolume = strings.HasPrefix(e.mediaPressed, "volume:")
			}
			e.lostUpAt = time.Time{}
			e.pressedContour, e.pressedMid, e.pressedScale = e.contour, e.mid, e.frameScale
			win.SetCapture(hwnd)
			e.dirty = true
			e.zone.requestNotice()
			e.tick(now)
		}
		return 0
	case win.WM_MOUSEMOVE:
		x, y := point(false)
		if e.active == &e.player && !e.compact {
			a := e.mediaHit(x, y, e.press.held)
			if x != e.mediaMouseX || y != e.mediaMouseY {
				e.mediaMouseX, e.mediaMouseY = x, y
				if a != "" {
					e.activity(now)
				}
			}
			if a != e.mediaHover {
				e.mediaOldHover, e.mediaHover = e.mediaHover, a
				e.mediaHoverAt = now
				e.dirty = true
				e.zone.requestNotice()
			}
			if e.press.held {
				e.mediaDrag = a
			}
		}
		if e.active != nil && e.hit(x, y, e.press.held) {
			e.setHover(now, true)
			// Request leave notification only for this native HWND.
			var track = struct {
				Size, Flags uint32
				HWND        win.HWND
				HoverTime   uint32
			}{Flags: 2, HWND: hwnd}
			track.Size = uint32(unsafe.Sizeof(track))
			dropUser.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&track)))
		} else {
			e.setHover(now, false)
		}
		if e.press.held {
			x, y := point(false)
			e.press.move(now, e.hit(x, y, true), e.zone.reduce)
			e.zone.requestNotice()
			e.dirty = true
		}
		return 0
	case 0x02A3: // WM_MOUSELEAVE
		e.mediaOldHover, e.mediaHover = e.mediaHover, ""
		e.mediaHoverAt = now
		e.setHover(now, false)
		return 0
	case win.WM_LBUTTONUP:
		if e.press.held {
			x, y := point(false)
			accepted := e.press.up(now, e.hit(x, y, true), e.zone.reduce)
			a := e.pressed
			e.pressed = nil
			e.lostUpAt = time.Time{}
			win.ReleaseCapture()
			if accepted && a == &e.player && a == e.active && !e.compact {
				action := e.mediaHit(x, y, true)
				if e.mediaPressVolume && strings.HasPrefix(action, "volume:") || strings.HasPrefix(e.mediaPressed, "seek:") && strings.HasPrefix(action, "seek:") && e.pressedTrack == e.media.Track || action == e.mediaPressed {
					if action != "" && e.mediaPressedSession == e.media.Session {
						e.mediaAction(action)
					}
				}
				e.mediaDrag = ""
			} else if accepted && a != nil && a == e.active {
				e.activation = a
				e.activateAt = now.Add(130 * time.Millisecond)
				if e.zone.reduce {
					e.activateAt = now
				}
			}
			e.dirty = true
			e.zone.requestNotice()
			e.tick(now)
		}
		return 0
	case win.WM_CAPTURECHANGED, win.WM_CANCELMODE:
		// ReleaseCapture sends WM_CAPTURECHANGED after a successful mouse-up;
		// never cancel a click already queued for the release animation.
		if e.press.held {
			e.press.cancel(now, e.zone.reduce)
			e.pressed = nil
			e.dirty = true
			e.zone.requestNotice()
		}
		if msg == win.WM_CANCELMODE {
			win.ReleaseCapture()
		}
		return 0
	case win.WM_DPICHANGED:
		e.dirty = true
		return 0
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_PAINT:
		var ps win.PAINTSTRUCT
		win.BeginPaint(hwnd, &ps)
		win.EndPaint(hwnd, &ps)
		return 0
	case win.WM_CLOSE:
		e.clear()
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}
func newEdgeNotice(z *dropZone, p *notificationPopup) (*edgeNotice, error) {
	e := &edgeNotice{zone: z, popup: p, privacy: true, bg: appearance.Background, ink: appearance.Text, secondary: appearance.muted(), highlight: appearance.Accent, icons: map[string]image.Image{}}

	instance := win.GetModuleHandle(nil)
	if !noticeClassReady {
		wc := win.WNDCLASSEX{CbSize: uint32(unsafe.Sizeof(win.WNDCLASSEX{})), LpfnWndProc: noticeWindowProc, HInstance: instance,
			HCursor: win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_HAND)), LpszClassName: &noticeClassName[0]}
		if win.RegisterClassEx(&wc) == 0 {
			return nil, fmt.Errorf(localText("регистрация окна уведомлений: %d"), win.GetLastError())
		}
		noticeClassReady = true
	}
	e.hwnd = e.makePanelWindow(win.WS_EX_LAYERED)
	if e.hwnd == 0 {
		return nil, fmt.Errorf(localText("создание окна уведомлений: %d"), win.GetLastError())
	}
	if !fileExists(softwareFlag()) {
		e.switchRenderer(true)
	}
	p.syncHistory = func(rows []Note, actions map[string]func()) {
		e.unread = historyEdgeEvents(e.unread, rows, actions)
		if e.pending != nil && e.pending.persistent && selectedNoteIndex(rows, e.pending.ID) < 0 {
			e.pending = nil
		}
		e.dirty = true
	}
	p.beforeHide = func(explicitPlayer bool) {
		if e.pending != nil && e.pending.persistent {
			e.pending = nil
		}
		if !explicitPlayer {
			e.minimize()
			e.historyFirst = len(e.unread) > 0
		} else {
			e.historyFirst = false
		}
	}
	p.requestPlayer = func() {
		if p.media.Session != "" {
			e.showFull(time.Now())
			p.hideForPlayer()
		}
	}
	p.hasUnread = func() bool { return len(e.unread) > 0 }
	p.returnFrame = func() islandFrame { return e.returnFrame(panelLinkVisible()) }
	p.paintPlayer = func(l *edgeLayer, mid, w, h, opacity, ratio float64) {
		if !e.mediaShown || opacity < .005 {
			return
		}
		e.withPaintLayer(l, ratio, func() { e.paintMedia(mid/ratio, w/ratio, h/ratio, opacity) })
	}
	p.paintBadge = func(l *edgeLayer, mid, w, h, opacity, ratio float64) {
		if len(e.unread) == 0 || opacity < .005 {
			return
		}
		e.withPaintLayer(l, ratio, func() { e.paintBadge(mid/ratio, h/ratio, opacity, time.Now(), false) })
	}
	p.paintSource = func(l *edgeLayer, mid, w, h, opacity, ratio float64, a *edgeEvent) {
		if a == nil || opacity < .005 {
			return
		}
		e.withPaintLayer(l, ratio, func() { e.paintCard(a, mid/ratio, w/ratio, h/ratio, opacity, time.Now()) })
	}
	z.returnFrame = p.returnFrame
	z.drawReturn = func(l *edgeLayer, mid float64, f islandFrame, amount float64) {
		if amount <= 0 {
			return
		}
		if e.returnFrame(panelLinkVisible()).Card > .5 {
			p.paintPlayer(l, mid, f.W, f.H, amount, 1)
		} else {
			p.paintBadge(l, mid, f.W, f.H, amount, 1)
		}
	}
	p.onCollapsed = func(work win.RECT) { e.resumeCompact(work) }
	z.noticeReturn = func(work win.RECT) { e.resumeCompact(work) }
	z.noticeTick = e.tick
	z.noticeOwnsPointer = func() bool { return e.press.held || e.activation != nil || p.win.Visible() }
	z.noticeSeed = func(work win.RECT) (islandFrame, bool) {
		if e.active == nil || e.work != work || e.press.held {
			return islandFrame{}, false
		}
		f, _ := e.motion.sample(time.Now())
		source := e.active
		if e.frameScale > 0 {
			f.W, f.H = e.contour.w, e.contour.h
		}
		z.drawSource = func(l *edgeLayer, mid float64, current islandFrame, amount float64) {
			if amount <= 0 {
				return
			}
			if f.Badge > 0 {
				p.paintBadge(l, mid, current.W, current.H, amount*f.Badge, 1)
			}
			if f.Card > 0 {
				p.paintSource(l, mid, current.W, current.H, amount*f.Card, 1, source)
			}
		}
		if e.active.progress && e.pending == nil {
			e.pending = e.active
			e.pendingAt = time.Now()
		}
		e.dismiss()
		return f, true
	}
	return e, nil
}
func (e *edgeNotice) setHover(now time.Time, hot bool) {
	if e.hover.set(now, hot, e.zone.reduce) {
		e.dirty = true
		e.zone.requestNotice()
	}
}
func (e *edgeNotice) hit(x, y float64, pressed bool) bool {
	if e.previewVisible || e.active == nil || e.frameAlpha < .12 || ((e.compact && len(e.unread) == 0) && !pressed) {
		return false
	}
	c, mid, scale := e.contour, e.mid, e.frameScale
	padding := 0.
	if pressed {
		c, mid, scale = e.pressedContour, e.pressedMid, e.pressedScale
		padding = 5
	}
	if scale <= 0 {
		return false
	}
	if pressed && e.active == &e.player && (e.mediaPressVolume || strings.HasPrefix(e.mediaPressed, "seek:")) {
		return e.pressedTrack == e.media.Track
	}
	if !c.hit(x/scale-mid, y/scale, padding) {
		return false
	}
	if e.active == &e.player && !e.compact {
		return e.mediaHit(x, y, pressed) != ""
	}
	if y/scale < 8 && !pressed {
		return false
	}
	if e.active.progress {
		return e.cancelUpload != nil && x/scale-mid >= c.w/2-51 && y/scale >= 12 && y/scale <= c.h-10
	}
	return true
}
func (e *edgeNotice) activate(a *edgeEvent) {
	if a == nil || a != e.active {
		e.activation = nil
		return
	}
	e.activation = nil
	e.activateAt = time.Time{}
	if a.progress {
		if e.cancelUpload != nil {
			e.cancelUpload()
		}
		return
	}
	// The compact multi-app strip opens the history as a single attached panel.
	if (e.compact && len(e.unread) != 1) || (!e.compact && len(e.unread) > 1 && a.action == nil && a.Note.Kind != "call") {
		e.popup.work = e.work
		e.popup.sourceBadge = e.compact
		if !e.compact {
			e.popup.sourceEvent = e.active
		}
		e.popup.sourceScale = e.frameScale
		e.popup.sourceW, e.popup.sourceH = e.contour.w, e.contour.h
		e.dismiss()
		if len(e.unread) == 0 && e.popup.media.Session != "" {
			e.popup.openMedia()
		} else {
			e.popup.openHistory()
		}
		return
	}
	if e.compact && len(e.unread) == 1 {
		a = e.unread[0]
	}
	if e.pending == a || (e.pending != nil && a.ID != "" && e.pending.ID == a.ID) {
		e.pending = nil
	}
	if a.action != nil {
		a.action()
		e.retreat(time.Now())
		return
	}
	if a.persistent {
		e.popup.work = e.work
		e.popup.sourceBadge = e.compact
		if !e.compact {
			e.popup.sourceEvent = e.active
		}
		e.popup.sourceScale = e.frameScale
		e.popup.sourceW, e.popup.sourceH = e.contour.w, e.contour.h
		e.dismiss()
		e.popup.openNote(a.ID)
		return
	}
	e.retreat(time.Now())
}

func (e *edgeNotice) fonts(dpi int) {
	if e.dpi == dpi && e.normal != 0 && e.bold != 0 {
		return
	}
	e.freeFonts()
	e.dpi = dpi
	makeFont := func(points, weight int32) win.HFONT {
		f := win.LOGFONT{LfHeight: -int32(math.Round(float64(points) * float64(dpi) * 2 / 72)), LfWeight: weight, LfCharSet: 1, LfQuality: win.ANTIALIASED_QUALITY}
		copy(f.LfFaceName[:], windows.StringToUTF16("Segoe UI"))
		return win.CreateFontIndirect(&f)
	}
	e.normal = makeFont(9, 400)
	e.bold = makeFont(10, 600)
	e.noticeTitle = makeFont(13, 600)
	e.noticeBody = makeFont(12, 400)
}
func (e *edgeNotice) freeFonts() {
	for _, f := range []win.HFONT{e.noticeTitle, e.noticeBody} {
		if f != 0 {
			win.DeleteObject(win.HGDIOBJ(f))
		}
	}
	e.noticeTitle, e.noticeBody = 0, 0
	if e.normal != 0 {
		win.DeleteObject(win.HGDIOBJ(e.normal))
		e.normal = 0
	}
	if e.bold != 0 {
		win.DeleteObject(win.HGDIOBJ(e.bold))
		e.bold = 0
	}
}

// Native grayscale text mask, blended into premultiplied BGRA. No aliased
// region clipping or resampling of the entire notification.
func (e *edgeNotice) text(s string, bold bool, color uint32, x, y, w, h, opacity float64, align uint32) {
	f := e.normal
	if bold {
		f = e.bold
	}
	e.drawTextFont(s, f, color, x, y, w, h, opacity, align)
}
func (e *edgeNotice) drawTextFont(s string, f win.HFONT, color uint32, x, y, w, h, opacity float64, align uint32) {
	if opacity <= .001 || s == "" {
		return
	}
	m := &e.textMask
	l := &e.layer
	if m.w != l.w*2 || m.h != l.h*2 || m.scale != l.scale*2 {
		if !m.prepare(l.w*2, l.h*2, l.scale*2) {
			return
		}
	}
	scale := l.scale
	px := func(v float64) int32 { return int32(math.Round(v * scale)) }
	r := win.RECT{Left: px(x), Top: px(y), Right: px(x + w), Bottom: px(y + h)}
	left, top, right, bottom := max(0, int(r.Left)), max(0, int(r.Top)), min(l.w, int(r.Right)), min(l.h, int(r.Bottom))
	if left >= right || top >= bottom {
		return
	}
	r.Left *= 2
	r.Right *= 2
	r.Top *= 2
	r.Bottom *= 2
	for yy := top * 2; yy < bottom*2; yy++ {
		clear(m.pix[yy*m.w+left*2 : yy*m.w+right*2])
	}

	if f == 0 {
		return
	}
	old := win.SelectObject(m.dc, win.HGDIOBJ(f))
	win.SetBkMode(m.dc, win.TRANSPARENT)
	win.SetTextColor(m.dc, 0xffffff)
	str := windows.StringToUTF16(s)
	win.DrawTextEx(m.dc, &str[0], -1, &r, win.DT_SINGLELINE|win.DT_VCENTER|win.DT_END_ELLIPSIS|win.DT_NOPREFIX|align, nil)
	win.GdiFlush()
	win.SelectObject(m.dc, old)
	for yy := top; yy < bottom; yy++ {
		for xx := left; xx < right; xx++ {
			i := yy*l.w + xx
			j := yy*2*m.w + xx*2
			a := float64((m.pix[j]&255)+(m.pix[j+1]&255)+(m.pix[j+m.w]&255)+(m.pix[j+m.w+1]&255)) / 1020
			if a > 0 {
				l.blend(i, color, a*opacity)
			}
		}
	}
}
func decodeNoticeIcon(data string) image.Image {
	if len(data) == 0 || len(data) > 16000 {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil || len(raw) > 12000 {
		return nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 64 || cfg.Height > 64 {
		return nil
	}
	im, _ := png.Decode(bytes.NewReader(raw))
	return im
}
func (e *edgeNotice) drawIcon(x, y, size, opacity float64) { e.drawIconRounded(x, y, size, 0, opacity) }
func (e *edgeNotice) drawIconRounded(x, y, size, radius, opacity float64) {
	if e.icon == nil {
		return
	}
	l := &e.layer
	s := l.scale
	b := e.icon.Bounds()
	for yy := max(0, int(y*s)); yy < min(l.h, int((y+size)*s)); yy++ {
		for xx := max(0, int(x*s)); xx < min(l.w, int((x+size)*s)); xx++ {
			var rr, gg, bb, aa uint32
			for _, dy := range []float64{.25, .75} {
				for _, dx := range []float64{.25, .75} {
					if radius > 0 {
						px := (float64(xx)+dx)/s - x
						py := (float64(yy)+dy)/s - y
						qx := max(0, max(radius-px, px-(size-radius)))
						qy := max(0, max(radius-py, py-(size-radius)))
						if qx*qx+qy*qy > radius*radius {
							continue
						}
					}
					ix := b.Min.X + min(b.Dx()-1, max(0, int((float64(xx)+dx-x*s)/(size*s)*float64(b.Dx()))))
					iy := b.Min.Y + min(b.Dy()-1, max(0, int((float64(yy)+dy-y*s)/(size*s)*float64(b.Dy()))))
					r, g, bl, a := e.icon.At(ix, iy).RGBA()
					rr += r
					gg += g
					bb += bl
					aa += a
				}
			}
			if aa > 0 {
				color := uint32(rr*255/aa)<<16 | uint32(gg*255/aa)<<8 | uint32(bb*255/aa)
				l.blend(yy*l.w+xx, color, opacity*float64(aa)/(65535*4))
			}
		}
	}
}

// Cache only a bounded set of Android app icons; no external image loading.
func (e *edgeNotice) appIcon(n Note) image.Image {
	if n.Icon == "" {
		return nil
	}
	if im, ok := e.icons[n.Icon]; ok {
		return im
	}
	if len(e.icons) >= 64 {
		clear(e.icons)
	}
	im := decodeNoticeIcon(n.Icon)
	e.icons[n.Icon] = im
	return im
}
func (e *edgeNotice) paintApp(n Note, x, y, size, alpha float64) {
	l := &e.layer
	if alpha <= 0 {
		return
	}
	im := e.appIcon(n)
	if im != nil {
		old := e.icon
		e.icon = im
		e.drawIcon(x, y, size, alpha)
		e.icon = old
		return
	}
	l.box(x+size/2, y+size/2, size, size, size*.37, appearance.button(), alpha)
	label := "•"
	if n.FileCount > 0 {
		label = "▤"
	} else if n.Kind == "call" {
		label = "☎"
	} else if rr := []rune(n.App); len(rr) > 0 {
		label = string(rr[:1])
	}
	e.text(label, true, e.highlight, x, y, size, size, alpha, win.DT_CENTER)
}
func (e *edgeNotice) paintCard(a *edgeEvent, mid, w, h, opacity float64, now time.Time) {
	if a == &e.player {
		e.paintMedia(mid, w, h, opacity)
		return
	}
	if a == nil || a == &e.idle || opacity < .005 || w < 90 || h < 24 {
		return
	}
	l := &e.layer
	// Text stays at native DPI. The silhouette clips it while the panel grows.
	target := islandCardFrame(a)
	left := mid - target.W/2
	reveal := max(0, min(1, min(w/target.W, h/target.H)))
	y := max(4., (h-target.H)*.32) - 10*(1-reveal)
	if appearance.Floating && a.Note.Kind != "call" && !a.progress && a.FileCount == 0 && a.action == nil {
		// Keep the text at full resolution while its baseline settles.
		y = 1 + 7*(1-islandEase((reveal-.35)/.65))
	}
	opacity *= smoothStep((reveal - .35) / .50)
	title, body := noticeText(a.Note, e.privacy && !a.status)
	x := left + 70
	if a.Note.Kind == "call" {
		title, body = localText("Входящий звонок"), localText("Открой телефон, чтобы ответить")
		if !e.privacy && a.Title != "" {
			title = a.Title
			body = localText("Входящий звонок")
		}
		pulse := islandPulse(now.Sub(e.started)*time.Duration(appearance.Speed)/100, e.zone.reduce)
		l.box(left+36, y+39, 48+6*pulse, 48+6*pulse, 27, islandGreen, opacity*(.18+.1*pulse))
		e.paintApp(a.Note, left+17, y+20, 38, opacity)
		e.drawTextFont(title, e.noticeTitle, e.ink, x, y+14, target.W-152, 28, opacity, win.DT_LEFT)
		e.drawTextFont(body, e.noticeBody, e.secondary, x, y+44, target.W-92, 24, opacity, win.DT_LEFT)
		e.text("☎", true, islandGreen, left+target.W-62, y+16, 42, 38, opacity, win.DT_CENTER)
		return
	}
	if a.progress {
		e.paintApp(Note{App: localText("Файлы"), FileCount: 1}, left+17, y+14, 42, opacity)
		e.text(a.Title, true, e.ink, x, y+8, target.W-168, 26, opacity, win.DT_LEFT)
		n := islandProgress(a.Body)
		if n >= 0 {
			e.text(fmt.Sprintf("%d%%", n), true, e.highlight, left+target.W-110, y+8, 54, 24, opacity, win.DT_RIGHT)
		}
		bw := target.W - 145
		cx := x + bw/2
		l.box(cx, y+45, bw, 9, 4.5, appearance.button(), opacity)
		if n >= 0 {
			fill := max(0, min(1, e.fill)) * bw
			l.box(x+fill/2, y+45, fill, 9, 4.5, e.highlight, opacity)
		} else {
			phase := .5
			if !e.zone.reduce {
				phase = .5 - .5*math.Cos(now.Sub(e.started).Seconds()*5)
			}
			seg := bw * .26
			l.box(x+seg/2+(bw-seg)*phase, y+45, seg, 9, 4.5, e.highlight, opacity)
		}

		if e.cancelUpload != nil {
			size := 30 + 2*e.controlHover - 4*e.controlPress
			color := edgeTint(appearance.button(), e.ink, .12*e.controlHover+.14*e.controlPress)
			l.box(left+target.W-32, y+35, size, size, 11, color, opacity)
			e.text("×", true, e.ink, left+target.W-47, y+20, 30, 30, opacity, win.DT_CENTER)
		}
		return
	}
	if a.FileCount > 0 || a.outcome || a.failed {
		tint := uint32(islandGreen)
		if a.failed {
			tint = islandRed
		}
		if a.cancelled {
			tint = appearance.muted()
		}
		l.box(left+37, y+37, 43, 43, 14, appearance.button(), opacity)
		q := 1.
		if !e.resultAt.IsZero() && !e.zone.reduce {
			q = islandEase(float64(now.Sub(e.resultAt)) / float64(panelDuration(islandResult)))
		}
		if !e.resultAt.IsZero() {
			transferGlyphAccent(l.edgeBuffer, mid-2.5, 49, 275, left+37, y+37, q, appearance.Accent, uint32(tint), opacity, a.failed, a.cancelled)
		} else {
			outcomeGlyph(l.edgeBuffer, left+37, y+37, q, uint32(tint), opacity, a.failed, a.cancelled)
		}
		if a.FileCount > 0 {
			title = a.Title
			if e.privacy {
				body = fmt.Sprintf(localText("Файлов получено: %d"), a.FileCount)
			}
			e.drawTextFont(title, e.noticeTitle, e.ink, x, y+10, target.W-220, 27, opacity, win.DT_LEFT)
			e.drawTextFont(body, e.noticeBody, e.secondary, x, y+39, target.W-220, 24, opacity, win.DT_LEFT)
			l.box(left+target.W-85, y+39, 135, 36, 18, appearance.button(), opacity)
			e.text(localText("Открыть папку"), true, e.highlight, left+target.W-153, y+21, 135, 36, opacity, win.DT_CENTER)
		} else {
			e.drawTextFont(title, e.noticeTitle, e.ink, x, y+10, target.W-92, 27, opacity, win.DT_LEFT)
			e.drawTextFont(body, e.noticeBody, e.secondary, x, y+38, target.W-92, 24, opacity, win.DT_LEFT)
		}
		return
	}
	e.paintApp(a.Note, left+16, y+18, 40, opacity)
	if !appearance.Floating {
		l.capsule(left+63, y+38, 1, 38, e.ink, opacity*.23)
	}
	// Local source actions are real, explicit click targets, not automatic launches.
	reserve := 24.

	if a.action != nil {
		reserve = 148
	}
	if hasReply(e.popup.active, a.ID) {
		reserve = 94
		if appearance.Floating {
			reserve = 67
		}
	}
	titleReserve := reserve
	if a.Time > 0 {
		titleReserve = max(82., reserve)
	}
	e.drawTextFont(title, e.noticeTitle, e.ink, x, y+12, target.W-70-titleReserve, 26, opacity, win.DT_LEFT)
	e.drawTextFont(body, e.noticeBody, e.secondary, x, y+40, target.W-70-reserve, 24, opacity, win.DT_LEFT)
	if a.action != nil {
		l.box(left+target.W-79, y+39, 126, 36, 18, appearance.button(), opacity)
		e.text(localText("Открыть"), true, e.highlight, left+target.W-142, y+21, 126, 36, opacity, win.DT_CENTER)
	} else if hasReply(e.popup.active, a.ID) {
		if appearance.Floating {
			cx, cy := left+target.W-39, y+35
			l.box(cx, cy, 38, 38, 19, appearance.button(), opacity)
			playerGlyph(l.edgeBuffer, "reply", cx, cy, e.highlight, opacity)
			return
		}
		l.box(left+target.W-51, y+39, 72, 34, 17, appearance.button(), opacity)
		e.text(localText("Ответить"), false, e.highlight, left+target.W-87, y+22, 72, 34, opacity, win.DT_CENTER)
	} else if a.Time > 0 {
		if appearance.Floating {
			l.box(left+target.W-48, y+24, 56, 24, 12, appearance.raised(), opacity)
			e.text(time.UnixMilli(a.Time).Local().Format("15:04"), false, e.ink, left+target.W-76, y+12, 56, 24, opacity, win.DT_CENTER)
		} else {
			e.text(time.UnixMilli(a.Time).Local().Format("15:04"), false, e.secondary, left+target.W-68, y+10, 50, 20, opacity, win.DT_RIGHT)
		}
	}
}
func (e *edgeNotice) withPaintLayer(l *edgeLayer, ratio float64, draw func()) {
	old, oldPress, oldHover := e.layer, e.controlPress, e.controlHover
	e.layer = *l
	e.layer.scale *= ratio
	e.controlPress, e.controlHover = 0, 0
	e.fonts(int(math.Round(e.layer.scale * 96)))
	draw()
	e.layer, e.controlPress, e.controlHover = old, oldPress, oldHover
}
func (e *edgeNotice) paintBadge(mid, h, badge float64, now time.Time, animate bool) {
	badge *= badgeOpacity(h)
	if badge <= 0 {
		if animate {
			e.closingApps = nil
			e.closingCount = 0
		}
		return
	}
	l := &e.layer
	apps := islandAppNotes(e.unread)
	count := edgeUnreadCount(e.unread)
	if phoneShown() && (count == 0 || !appearance.PhoneIdleOnly) {
		center := mid
		if count > 0 {
			side := -1.
			if appearance.PhoneRight {
				side = 1
			}
			center += side * (float64(len(apps))*34 + 52 + 16) / 2
			mid -= side * (appearance.widgetWidth() + 16) / 2
			l.box(center-side*(appearance.widgetWidth()/2+8), h/2, 1, 16, .5, appearance.muted(), .45*badge)
		}
		appearance.paintPhone(l.edgeBuffer, center, h, badge, dockPhone)
		if count == 0 {
			e.closingCount = 0
			e.closingApps = nil
			return
		}
	}
	if count > 0 && animate {
		// Retain the glyphs only, never the action, message text or local file paths.
		for i, n := range apps {
			apps[i] = Note{App: n.App, Kind: n.Kind, Icon: n.Icon, FileCount: n.FileCount}
		}
		e.closingApps = apps
		e.closingCount = count
	} else if count == 0 {
		apps, count = e.closingApps, e.closingCount
		animate = false
	}
	if count == 0 {
		return
	}
	contentW := float64(len(apps))*34 + 52
	x := mid - contentW/2
	for i, n := range apps {
		e.paintApp(n, x+float64(i)*34, h/2-13, 26, badge)
	}
	x += float64(len(apps)) * 34
	l.box(x+3, h/2, 1.3, 22, .65, appearance.muted(), badge*.5)
	label := fmt.Sprint(count)
	if count > 99 {
		label = "99+"
	}
	l.box(x+30, h/2, 36, 28, 14, appearance.button(), badge)
	q := 1.0
	if !e.zone.reduce && !e.badgeAt.IsZero() {
		q = islandEase(float64(now.Sub(e.badgeAt)) / float64(panelDuration(islandExpand)))
	}
	if animate && q < 1 && e.badgeOldCount > 0 {
		oldLabel := fmt.Sprint(e.badgeOldCount)
		if e.badgeOldCount > 99 {
			oldLabel = "99+"
		}
		e.text(oldLabel, true, e.ink, x+12, h/2-14-5*q, 36, 28, badge*(1-q), win.DT_CENTER)
	}
	if !animate {
		q = 1
	}
	e.text(label, true, e.ink, x+12, h/2-14+5*(1-q), 36, 28, badge*q, win.DT_CENTER)
}
func (e *edgeNotice) returnFrame(link bool) islandFrame {
	return dockFrame(compactReturnFrame(e.playerVisibility, e.historyFirst, edgeUnreadCount(e.unread), len(islandAppNotes(e.unread)), link))
}
func (e *edgeNotice) showFull(now time.Time) {
	e.historyFirst = false
	e.playerVisibility.showFull(now)
}
func (e *edgeNotice) dockMode() int {
	if e.previewVisible {
		return e.previewMode - 1
	}
	if e.compact || e.active == nil || e.active == &e.idle {
		return 0
	}
	if e.active == &e.player {
		if e.mediaMini {
			return 4
		}
		return 5
	}
	if e.active.progress || e.active.FileCount > 0 || e.active.action != nil {
		return 3
	}
	return 1
}
func (e *edgeNotice) render(w, h, offset, alpha, body, badge, press, hover float64, dpi int) {
	started := time.Now()
	defer func() { e.stats.record(time.Since(started)) }()
	scale := float64(dpi) / 96
	pw, ph := int(math.Ceil(noticeSurfaceWidth*scale)), int(math.Ceil(noticeSurfaceHeight*scale))
	if !e.layer.prepare(pw, ph, scale) || (e.gpu.handle == 0 && !e.mask.prepare(pw, ph, scale)) {
		return
	}
	e.fonts(dpi)
	l := &e.layer
	mid := float64(pw) / 2 / scale
	if e.active == &e.player || e.active != nil && e.active.progress {
		e.controlPress = press
		e.controlHover = hover
		press = 0
		hover = 0
	}
	hot := hover * (1 - press)
	w += (10*badge + 9*body) * hot
	h += (5*badge + 4*body) * hot
	w *= 1 - .035*press
	h = max(0, h+offset) * (1 - .075*press)
	c := appearance.flowContour(w, h, body)
	style := win.GetWindowLong(e.hwnd, win.GWL_EXSTYLE)
	idleOnly := e.previewVisible || (e.compact && len(e.unread) == 0) && !e.press.held
	if idleOnly && style&win.WS_EX_TRANSPARENT == 0 {
		win.SetWindowLong(e.hwnd, win.GWL_EXSTYLE, style|win.WS_EX_TRANSPARENT)
	} else if !idleOnly && style&win.WS_EX_TRANSPARENT != 0 {
		win.SetWindowLong(e.hwnd, win.GWL_EXSTYLE, style&^win.WS_EX_TRANSPARENT)
	}
	bgAlpha := surfaceOpacity(h)
	color := edgeTint(e.bg, e.highlight, .085*hot+.07*press)
	if e.gpu.handle == 0 {
		appearance.paintSurface(l.edgeBuffer, mid, c, color, bgAlpha, true)
	} else {
		appearance.optics(l.edgeBuffer, mid, c, bgAlpha)
	}
	now := time.Now()
	if e.previewVisible {
		e.paintSample(mid, w, h, now)
	} else {
		if body > 0 && e.active != nil {
			q := 1.
			if e.previous != nil && !e.zone.reduce {
				d := panelDuration(islandExpand)
				if !e.resultAt.IsZero() {
					d = panelDuration(islandResult)
				}
				oldOpacity, nextOpacity := contentBlend(float64(now.Sub(e.changeAt)) / float64(d))
				q = nextOpacity
				e.paintCard(e.previous, mid, w, h, body*oldOpacity, now)
			}
			e.paintCard(e.active, mid, w, h, smoothStep((body-.12)/.88)*q, now)
		}

		e.paintBadge(mid, h, badge, now, true)

		panelConnectionMark(l.edgeBuffer, mid, h, now, e.zone.reduce, 1)
	}

	dst := win.POINT{X: panelMidFor(e.work, max(96, int(win.GetDpiForWindow(e.hwnd))), e.dockMode()) - int32(pw)/2, Y: e.work.Top}
	if e.gpu.handle != 0 {
		frame := makeGPUFrame(pw, ph, scale, c, color, appearance, bgAlpha, alpha)
		if e.presentGPU(&frame, dst, c, scale) {
			e.shadow.show(e.hwnd, dst, pw, scale, c, alpha)
			e.contour, e.mid, e.frameScale, e.frameAlpha = c, mid, scale, alpha
			return
		}
		// Recompose the same frame immediately if the driver or device disappeared.
		if !e.switchRenderer(false) || !e.mask.prepare(pw, ph, scale) {
			return
		}
		mat := appearance.material()
		e.mask.paintDock(mid, c, color, bgAlpha, mat.rim, mat.tint, appearance)
		for i, pixel := range l.pix {
			e.mask.over(i, pixel)
		}
		copy(l.pix, e.mask.pix)
	}
	// The same analytic contour clips all content during the morph.
	clear(e.mask.pix)
	e.mask.attached(mid, c, 0xffffff, 1)
	for i, pixel := range l.pix {
		capA := e.mask.pix[i] >> 24
		oldA := pixel >> 24
		if oldA > capA && oldA > 0 {
			v := capA << 24
			for k := uint(0); k < 24; k += 8 {
				v |= ((pixel >> k & 255) * capA / oldA) << k
			}
			l.pix[i] = v
		}
	}
	// During compression the original, smaller target cannot disappear
	// from layered-window hit-testing. Retain only its original coverage
	// at alpha 1/255, never a full invisible rectangular overlay.
	if e.press.held && alpha >= .5 && e.pressedScale == scale {
		clear(e.mask.pix)
		e.mask.attached(e.pressedMid, e.pressedContour, 0xffffff, 1)
		for i, pixel := range e.mask.pix {
			if pixel>>24 != 0 && l.pix[i]>>24 == 0 {
				l.pix[i] = 0x01000000
			}
		}
	}

	size := [2]int32{int32(pw), int32(ph)}
	src := win.POINT{}
	blend := [4]byte{0, 0, byte(math.Round(float64(appearance.Opacity) * 2.55 * max(0, min(1, alpha)))), 1}
	ok, _, _ := edgeUpdate.Call(uintptr(e.hwnd), 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&size)), uintptr(l.dc), uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if ok != 0 {
		e.contour, e.mid, e.frameScale, e.frameAlpha = c, mid, scale, alpha
		if !win.IsWindowVisible(e.hwnd) {
			win.ShowWindow(e.hwnd, win.SW_SHOWNOACTIVATE)
		}
		e.shadow.show(e.hwnd, dst, pw, scale, c, alpha)
	}
}
func (e *edgeNotice) dismiss() {
	e.previewVisible = false
	e.shadow.hide()
	if e.hwnd != 0 {
		win.ShowWindow(e.hwnd, win.SW_HIDE)
	}
	if e.press.held {
		e.press.held = false
		win.ReleaseCapture()
	}
	e.press = noticePress{}
	e.hover = noticeHover{}
	e.pressed = nil
	e.activation = nil
	e.activateAt = time.Time{}
	e.lostUpAt = time.Time{}
	e.closingApps = nil
	e.closingCount = 0
	e.frameAlpha = 0
	e.contour = noticeContour{}
	e.active = nil
	e.previous = nil
	e.motion.seed(islandFrame{})
	e.resultAt = time.Time{}
	e.changeAt = time.Time{}
	e.icon = nil
	e.exiting = time.Time{}
	e.collapseAt = time.Time{}
	e.compact = false

	e.zone.noticeAnimating.Store(false)
	e.zone.noticePlaying.Store(false)
	e.zone.noticeWatch.Store(false)
}
func (e *edgeNotice) clear() {
	if e.pending != nil && e.pending.persistent {
		e.pending = nil
	}
	e.unread = nil
	if e.active != nil && !e.active.progress && e.active != &e.player {
		now := time.Now()
		e.retreat(now)
		e.tick(now)
	}
}
func (e *edgeNotice) compactTarget() islandFrame {
	return dockFrame(panelCompactFrame(edgeUnreadCount(e.unread), len(islandAppNotes(e.unread)), panelLinkVisible()))
}
func (e *edgeNotice) retreat(now time.Time) {
	if e.mediaShown && e.media.Session != "" && e.active != &e.player && e.pending == nil && !(e.historyFirst && len(e.unread) > 0) {
		e.start(&e.player, now)
		return
	}
	target := e.compactTarget()
	if target.W > 0 {
		e.compact = true
		e.exiting = time.Time{}
	} else {
		e.compact = false
		e.exiting = now
	}
	e.motion.retarget(now, target, panelDuration(islandClose), e.zone.reduce)
	e.dirty = true
}

// The expanded and transfer surfaces finish at the compact shape instead
// of hiding everything and reopening from zero.
func (e *edgeNotice) resumeCompact(work win.RECT) {
	if (!panelLinkVisible() && !e.mediaShown && len(e.unread) == 0) || e.zone.busy || e.zone.visible || e.popup.win.Visible() || e.active != nil {
		return
	}
	now := time.Now()
	pending, pendingAt := e.pending, e.pendingAt
	target := e.returnFrame(panelLinkVisible())
	player := target.Card > .5
	if player {
		e.start(&e.player, now)
	} else {
		e.start(&e.idle, now)
	}
	e.pending, e.pendingAt = pending, pendingAt
	if e.active == nil {
		return
	}
	e.work = work
	win.SetWindowPos(e.hwnd, win.HWND_TOPMOST, panelMidFor(work, max(96, int(win.GetDpiForWindow(e.hwnd))), e.dockMode()), work.Top, 0, 0, win.SWP_NOSIZE|win.SWP_NOACTIVATE)
	e.compact = !player
	e.previous = nil
	e.badgeCount = edgeUnreadCount(e.unread)
	e.badgeOldCount = e.badgeCount
	e.badgeAt = time.Time{}
	e.motion.seed(target)
	e.dirty = true
	e.tick(now)
}
func (e *edgeNotice) dispose() {
	e.gpu.close()
	e.pending = nil
	e.unread = nil
	e.dismiss()
	e.zone.drawSource = nil
	e.zone.drawReturn = nil
	e.shadow.close()
	e.zone.noticeTick = nil
	e.popup.hasUnread = nil
	e.popup.beforeHide = nil
	e.popup.syncHistory = nil
	e.popup.paintBadge = nil
	e.popup.paintSource = nil
	e.popup.requestPlayer = nil
	e.zone.noticeReturn = nil
	e.popup.onCollapsed = nil
	e.popup.returnFrame = nil
	e.popup.paintPlayer = nil
	e.zone.returnFrame = nil
	e.zone.noticeOwnsPointer = nil
	e.zone.noticeSeed = nil
	e.layer.free()
	e.mask.free()
	e.textMask.free()
	e.freeFonts()
	delete(noticeWindows, e.hwnd)
	win.DestroyWindow(e.hwnd)
}
func (e *edgeNotice) push(a *edgeEvent, hide bool) {
	e.privacy = hide
	e.unread = rememberEdgeEvent(e.unread, a)
	// Keep an active transfer (or incoming call) visible; ordinary notifications
	// are retained in the unread queue, to be exposed after that event.
	if e.active != nil && (e.active.progress || e.active.Note.Kind == "call") &&
		a.persistent && a.FileCount == 0 && a.Note.Kind != "call" {
		e.dirty = true
		return
	}
	e.pending = a
	e.pendingAt = time.Now()
	e.tick(e.pendingAt)
}
func (e *edgeNotice) preview(n Note, hide bool) { e.push(&edgeEvent{Note: n, persistent: true}, hide) }
func (e *edgeNotice) previewLink(link string, hide bool, open func()) {
	e.push(&edgeEvent{Note: Note{ID: fmt.Sprintf("link-%d", time.Now().UnixNano()), App: "Nexora", Title: localText("Получена ссылка"), Body: link}, persistent: true, action: open}, hide)
}
func (e *edgeNotice) statusLine(message string) {
	e.push(&edgeEvent{Note: Note{App: "Nexora", Title: localText("Ответ"), Body: message}, status: true}, e.privacy)
}
func (e *edgeNotice) setPrivacy(hide bool) { e.privacy = hide; e.dirty = true }
func (e *edgeNotice) uploadStatus(message string, active bool) {
	if active {
		for _, a := range []*edgeEvent{e.active, e.pending} {
			if a != nil && a.progress {
				a.Body = message
				e.until = time.Now().Add(6 * time.Second)
				e.dirty = true
				return
			}
		}
		e.push(&edgeEvent{Note: Note{App: "Nexora", Title: localText("Приём файла"), Body: message}, status: true, progress: true}, e.privacy)
	} else if message != localText("Получено") {
		e.push(&edgeEvent{Note: Note{App: "Nexora", Title: localText("Передача завершена"), Body: message}, status: true, failed: true, outcome: true, cancelled: message == localText("Передача отменена")}, e.privacy)
	}
}
func (e *edgeNotice) start(n *edgeEvent, now time.Time) {
	if n == nil {
		return
	}
	if e.active == nil {
		var cursor win.POINT
		win.GetCursorPos(&cursor)
		e.work = panelWork(cursor)
		if e.work.Right <= e.work.Left || e.work.Bottom <= e.work.Top {
			e.pending = nil
			return
		}
		win.SetWindowPos(e.hwnd, win.HWND_TOPMOST, (e.work.Left+e.work.Right)/2, e.work.Top, 0, 0, win.SWP_NOSIZE|win.SWP_NOACTIVATE)
	}
	old := e.active

	if n.progress && (old == nil || !old.progress) {
		e.fill = 0
	}
	e.previous = old
	if e.compact {
		e.previous = nil
	}
	e.changeAt = now
	e.resultAt = time.Time{}
	e.active = n
	e.pointer.buttons = pointerButtons()

	e.pending = nil
	e.started = now
	e.until = now.Add(10*time.Second + panelDuration(islandOpen))
	e.exiting = time.Time{}
	e.collapseAt = time.Time{}
	e.compact = false
	d := panelDuration(islandOpen)
	target := islandCardFrame(n)
	if n == &e.player {
		target = playerFrame(e.mediaMini)
	}
	if old != nil && old != &e.idle {
		d = panelDuration(islandExpand)
	}
	if old != nil && old.progress && (n.FileCount > 0 || n.outcome) {
		d = panelDuration(islandResult)
		e.resultAt = now
	}
	if n.Note.Kind == "call" {
		d = panelDuration(islandCall)
	}
	// Open each new notification even when history already contains unread items.
	if old == nil && !e.compact {
		e.previous = nil
	}
	opening := n.persistent && n.action == nil && n.Kind != "call" && !n.progress
	if opening {
		d = panelDuration(noticeArrival)
	}
	e.motion.retarget(now, target, d, e.zone.reduce)
	if opening {
		e.motion.balanced = true
	}
	e.icon = e.appIcon(n.Note)
	e.dirty = true
}

func (e *edgeNotice) tick(now time.Time) {
	if e.previewTick(now) {
		return
	}
	if e.expire(now) {
		e.media = mediaSnapshot{}
		e.mediaCover = nil
		e.dirty = true
	}
	if e.press.held {
		state, _, _ := edgeMouseState.Call(1)
		if state&0x8000 != 0 {
			e.lostUpAt = time.Time{}
		} else if e.lostUpAt.IsZero() {
			e.lostUpAt = now
		} else if now.Sub(e.lostUpAt) >= 150*time.Millisecond {
			e.press.cancel(now, e.zone.reduce)
			e.pressed = nil
			e.lostUpAt = time.Time{}
			e.dirty = true
			if h, _, _ := dropUser.NewProc("GetCapture").Call(); win.HWND(h) == e.hwnd {
				win.ReleaseCapture()
			}
		}
	}
	if e.activation != nil && !now.Before(e.activateAt) {
		e.activate(e.activation)
		return
	}
	// Never replace a notification under the pointer or cover an open detail window.
	interacting := e.press.held || e.activation != nil
	if e.popup.win.Visible() {
		e.zone.noticeWatch.Store(true)
		e.popup.checkOutside()
	} else if !interacting && e.active != nil && !e.compact && !e.active.progress && (e.active != &e.player || !e.mediaMini) && e.active != &e.idle && e.exiting.IsZero() && e.frameScale > 0 {
		buttons := pointerButtons()
		if buttons&^e.pointer.buttons != 0 {
			var pt win.POINT
			if win.GetCursorPos(&pt) && win.ScreenToClient(e.hwnd, &pt) && e.pointer.outside(buttons, e.contour, float64(pt.X)/e.frameScale-e.mid, float64(pt.Y)/e.frameScale) {
				if e.active == &e.player {
					e.minimize()
					e.dirty = true
				} else {
					e.retreat(now)
				}
			}
		} else {
			e.pointer.buttons = buttons
		}
	}
	if !interacting && (e.zone.visible || e.zone.busy || e.popup.win.Visible()) {
		if e.active != nil {
			if e.active.progress && e.pending == nil {
				e.pending = e.active
				e.pendingAt = now
			}
			e.dismiss()
		}
		return
	}
	if !interacting && e.pending != nil {
		if now.Sub(e.pendingAt) > 2*time.Minute && !e.pending.persistent && !e.pending.progress {
			e.pending = nil
		} else {
			e.start(e.pending, now)
		}
	}
	if e.active == nil {
		if len(e.unread) == 0 && !panelLinkVisible() && !e.mediaShown {
			return
		}
		if len(e.unread) > 0 {
			e.start(e.unread[len(e.unread)-1], now)
		} else {
			e.start(&e.idle, now)
		}
		if e.active == nil {
			return
		}
		e.compact = true
		e.motion.retarget(now, e.compactTarget(), panelDuration(islandExpand), e.zone.reduce)
	}
	if !interacting && e.compact && e.mediaShown && e.media.Session != "" && !(e.historyFirst && len(e.unread) > 0) {
		e.start(&e.player, now)
	}
	if e.active == &e.player && e.mediaShown && !e.compact && e.exiting.IsZero() {
		if e.foldIfIdle(now, interacting) {
			e.dirty = true
		}
		duration := panelDuration(islandExpand)
		if e.mediaMini {
			duration = panelDuration(islandClose)
		}
		e.motion.retarget(now, playerFrame(e.mediaMini), duration, e.zone.reduce)
	}
	if !interacting && e.active == &e.player && !e.mediaShown && !e.compact {
		e.retreat(now)
	}
	if !interacting && e.exiting.IsZero() && !e.compact && !e.active.progress && e.active != &e.player && !now.Before(e.until) {
		e.retreat(now)
	}
	if e.compact && !interacting && e.exiting.IsZero() {
		target := e.compactTarget()
		if target.W == 0 {
			e.retreat(now)
		} else {
			duration := panelDuration(islandExpand)
			if target.H < e.motion.to.H {
				duration = panelDuration(islandClose)
			}
			e.motion.retarget(now, target, duration, e.zone.reduce)
		}
	}
	if !interacting && !e.exiting.IsZero() && panelLinkVisible() {
		e.retreat(now)
	}
	if !interacting && appearance.Monitor != "" && now.Sub(e.monitorCheck) >= time.Second {
		e.monitorCheck = now
		var cursor win.POINT
		win.GetCursorPos(&cursor)
		work := panelWork(cursor)
		if work != e.work {
			e.work = work
			e.dirty = true
		}
	}
	f, morphing := e.motion.sample(now)
	if !morphing && !e.exiting.IsZero() {
		e.dismiss()
		return
	}
	dt := now.Sub(e.lastFrame).Seconds()
	e.lastFrame = now
	progressMoving := false
	if e.active.progress {
		value := islandProgress(e.active.Body)
		if value >= 0 {
			e.fill = zoneInterpolate(e.fill, float64(value)/100, dt)
			progressMoving = e.fill != float64(value)/100
		} else {
			progressMoving = !e.zone.reduce
		}
		if e.zone.reduce {
			e.fill = float64(max(0, value)) / 100
			progressMoving = false
		}
	}
	transitioning := e.previous != nil && now.Sub(e.changeAt) < panelDuration(islandResult)
	if !transitioning {
		e.previous = nil
	}
	count := edgeUnreadCount(e.unread)
	if count != e.badgeCount {
		e.badgeOldCount, e.badgeCount = e.badgeCount, count
		e.badgeAt = now
		e.dirty = true
	}
	badgeMoving := !e.zone.reduce && f.Badge > 0 && now.Sub(e.badgeAt) < panelDuration(islandExpand)
	pulsing := e.active.Note.Kind == "call" && now.Sub(e.started) < panelDuration(islandCall)
	w, h, body, badge := f.W, f.H, f.Card, f.Badge
	offset, alpha := 0., 1.
	done := !(panelConnection.moving(now, e.zone.reduce) || morphing || badgeMoving || progressMoving || transitioning && !e.zone.reduce || pulsing && !e.zone.reduce)

	// TrackMouseEvent covers normal leave; check the current silhouette
	// while hovered as well, since the shape may change under a still cursor.
	if e.hover.target && !e.press.held {
		var cursor win.POINT
		if win.GetCursorPos(&cursor) {
			win.ScreenToClient(e.hwnd, &cursor)
			if !e.hit(float64(cursor.X), float64(cursor.Y), false) {
				e.setHover(now, false)
			}
		}
	}
	hover, hoverMoving := e.hover.amount(now, e.zone.reduce)
	press, moving := e.press.amount(now, e.zone.reduce)
	// If a nonpersistent notice was held past its timeout, let the click
	// finish rather than animating the surface away under a held pointer.
	dpi := panelDPIFor(max(96, int(win.GetDpiForWindow(e.hwnd))), e.work, e.dockMode())
	mediaVisible := e.active == &e.player && !e.compact
	mediaMoving := mediaVisible && !e.zone.reduce && (now.Sub(e.playChangeAt) < 180*time.Millisecond || now.Sub(e.mediaHoverAt) < 160*time.Millisecond || (!e.mediaMini && (now.Sub(e.mediaChangeAt) < 280*time.Millisecond || now.Sub(e.volumeAt) < 180*time.Millisecond || (e.positionCorrection != 0 && now.Sub(e.mediaAt) < 350*time.Millisecond))))
	animated := !done || moving || hoverMoving || e.activation != nil || mediaMoving
	was := e.zone.noticeAnimating.Swap(animated)
	playing := mediaVisible && !e.mediaMini && e.media.Playing && e.media.Duration > 0
	e.zone.noticePlaying.Store(playing && !e.zone.reduce)
	e.zone.noticeWatch.Store(e.active != nil && !e.compact && e.active != &e.idle && (e.active != &e.player || !e.mediaMini))
	if animated && !was {
		e.zone.wakeLoop()
	}
	interval := 25 * time.Millisecond
	if e.zone.reduce {
		interval = 200 * time.Millisecond
	}
	if playing && now.Sub(e.mediaDraw) >= interval {
		e.mediaDraw = now
		e.dirty = true
	}
	if animated || was || e.dirty || dpi != e.dpi {
		e.render(w, h, offset, alpha, body, badge, press, hover, dpi)
		e.dirty = false
	}
}

func (e *edgeNotice) setMedia(m mediaSnapshot) {
	wasShown := e.mediaShown
	if !e.observe(m, time.Now()) || m == e.media {
		return
	}
	if !wasShown && e.mediaShown {
		e.historyFirst = false
	}
	old := e.media
	now := time.Now()
	e.positionCorrection = mediaPositionCorrection(old, m, e.visualPosition(now))
	if mediaTrackChanged(old, m) {
		e.mediaPrevious, e.mediaPreviousCover, e.mediaChangeAt = old, e.mediaCover, now
	}
	if old.Playing != m.Playing {
		e.previousPlaying, e.playChangeAt = old.Playing, now
	}
	if old.Volume != m.Volume {
		e.volumeFrom = e.visualVolume(now)
		e.volumeAt = now
	}
	if old.Cover != m.Cover {
		e.mediaCover = nil
		if m.Cover != "" && validCover(m.Cover) {
			raw, _ := base64.StdEncoding.DecodeString(m.Cover)
			e.mediaCover, _ = jpeg.Decode(bytes.NewReader(raw))
		}
	}
	e.media = m
	e.mediaAt = now
	e.player.Note.Kind = "media"
	e.dirty = true
	e.tick(time.Now())
}
func (e *edgeNotice) mediaHit(x, y float64, pressed bool) string {
	c, mid, scale := e.contour, e.mid, e.frameScale
	if pressed {
		c, mid, scale = e.pressedContour, e.pressedMid, e.pressedScale
	}
	if scale <= 0 {
		return ""
	}
	x = x/scale - mid
	y /= scale
	if e.mediaMini {
		if c.h < 50 || c.h > 75 || c.w < 150 || c.w > 200 {
			return ""
		}
		return e.media.miniHit(x, y)
	}
	if c.h < 142 || c.w < 380 {
		return ""
	}
	if pressed && (e.mediaPressVolume || strings.HasPrefix(e.mediaPressed, "seek:")) {
		return sliderAction(e.media, x, !e.mediaPressVolume)
	}
	if y <= 18 {
		return "fold"
	}
	if y >= 24 && y <= 62 && x >= 149 && x <= 189 {
		return "history"
	}
	if y >= 80 && y <= 108 && math.Abs(x) <= 151 {
		return sliderAction(e.media, x, true)
	}
	if y >= 111 && y <= 156 {
		for i, a := range e.media.transport() {
			if math.Abs(x-(-162+float64(i)*56)) <= 22 && e.media.allows(a) {
				return a
			}
		}
		if x >= 20 && x <= 148 {
			return sliderAction(e.media, x, false)
		}
	}
	return ""
}
func (e *edgeNotice) mediaAction(action string) {
	if action == "fold" || action == "expand" {
		if action == "fold" {
			e.minimize()
		} else {
			e.showFull(time.Now())
		}
		e.dirty = true
		e.tick(time.Now())
		return
	}
	if !e.mediaGoneAt.IsZero() {
		return
	}
	if action == "history" {
		e.minimize()
		e.popup.work = e.work
		e.popup.sourceBadge = e.compact
		if !e.compact {
			e.popup.sourceEvent = e.active
		}
		e.popup.sourceScale = e.frameScale
		e.popup.sourceW = e.contour.w
		e.popup.sourceH = e.contour.h
		e.popup.fromPlayer = true
		e.dismiss()
		e.popup.openHistory()
		return
	}
	e.activity(time.Now())
	if e.popup.mediaCommand != nil {
		if e.popup.mediaCommand(e.media.Session, action) {
			if pos, ok := seekPosition(action, e.media); ok {
				e.media.Position = pos
				e.positionCorrection = 0
				e.mediaAt = time.Now()
				e.dirty = true
			}
		}
	}
}
func (e *edgeNotice) visualPosition(now time.Time) int64 {
	pos := e.media.positionAt(now.Sub(e.mediaAt))
	if !e.zone.reduce {
		pos += int64(math.Round(e.positionCorrection * (1 - islandEase(float64(now.Sub(e.mediaAt))/float64(350*time.Millisecond)))))
	}
	return max(0, min(e.media.Duration, pos))
}
func (e *edgeNotice) visualVolume(now time.Time) float64 {
	if e.zone.reduce || e.volumeAt.IsZero() {
		return float64(e.media.Volume)
	}
	return morphMix(e.volumeFrom, float64(e.media.Volume), islandEase(float64(now.Sub(e.volumeAt))/float64(180*time.Millisecond)))
}
func (e *edgeNotice) paintMedia(mid, w, h, alpha float64) {
	if h < 28 || alpha < .005 {
		return
	}
	l := &e.layer
	m := e.media
	fg := e.highlight
	now := time.Now()
	layout := playerMorphAt(w, h)
	q := layout.Detail
	hoverQ := islandEase(float64(now.Sub(e.mediaHoverAt)) / float64(160*time.Millisecond))
	if e.zone.reduce {
		hoverQ = 1
	}
	button := func(a string, x, y, size float64, enabled bool) {
		op := alpha
		if !enabled {
			op *= .35
		}
		hot, down := 0., 0.
		if e.mediaHover == a {
			hot = hoverQ * e.controlHover
		} else if e.mediaOldHover == a {
			hot = (1 - hoverQ) * e.controlHover
		}
		if e.mediaPressed == a {
			down = e.controlPress
		}
		col := edgeTint(appearance.raised(), e.ink, .12*hot+.17*down)
		fill := .8 * max(hot, down)
		glyphColor := e.ink
		l.box(x, y, size-3*down, size-3*down, size*.45, col, op*fill)
		if a == "play" || a == "pause" {
			goal := 0.
			if a == "pause" {
				goal = 1
			}
			v := goal
			if !e.zone.reduce && now.Sub(e.playChangeAt) < 180*time.Millisecond {
				from := 0.
				if e.previousPlaying {
					from = 1
				}
				v = morphMix(from, goal, islandEase(float64(now.Sub(e.playChangeAt))/float64(180*time.Millisecond)))
			}
			toggleMorphGlyph(l.edgeBuffer, x, y, v, glyphColor, op)
		} else {
			playerGlyph(l.edgeBuffer, a, x, y, glyphColor, op)
		}
	}
	baseAlpha := alpha
	alpha *= layout.Controls
	for i, a := range m.transport() {
		dx := float64(i - 1)
		size := 34 + 4*q
		if i == 1 {
			size += 6
		}
		button(a, mid+48*dx+q*(-106+8*dx), 32+100*q, size, m.allows(a))
	}
	alpha = baseAlpha * layout.Info
	if alpha > .005 {
		// Album and labels travel from a compact cluster into the full layout.
		paintInfo := func(m mediaSnapshot, cover image.Image, op, dx float64) {
			if op < .005 {
				return
			}
			size := morphMix(42, 58, q)
			x := mid + morphMix(-112, -185, q) + dx
			y := morphMix(14, 20, q)
			if cover != nil {
				old := e.icon
				e.icon = cover
				e.drawIconRounded(x, y, size, 12, op)
				e.icon = old
			} else {
				l.box(x+size/2, y+size/2, size, size, 12, appearance.button(), op)
				e.text("♪", true, fg, x, y, size, size, op, win.DT_CENTER)
			}
			title, artist := m.Title, m.Artist
			if title == "" {
				title = m.App
			}
			if artist == "" {
				artist = m.App
			}
			l.capsule(x+size+7, y+size/2, 1, size*.75, e.ink, op*.23)
			tx := x + size + 17
			tw := max(0, mid+w/2-76-tx)
			e.drawTextFont(title, e.noticeTitle, e.ink, tx, y+3, tw, 27, op, win.DT_LEFT)
			e.drawTextFont(artist, e.noticeBody, e.secondary, tx, y+29, tw, 23, op, win.DT_LEFT)
		}
		blend := 1.
		if !e.zone.reduce && e.mediaPrevious.Session != "" {
			blend = islandEase(float64(now.Sub(e.mediaChangeAt)) / float64(280*time.Millisecond))
		}
		paintInfo(e.mediaPrevious, e.mediaPreviousCover, alpha*(1-blend), -6*blend)
		paintInfo(m, e.mediaCover, alpha*blend, 6*(1-blend))
		button("history", mid+morphMix(100, 168, q), 43, 36, true)
	}
	alpha = baseAlpha * layout.Sliders
	if alpha < .005 {
		return
	}
	pos := e.visualPosition(now)
	vol := int(math.Round(e.visualVolume(now)))
	if e.press.held {
		if v, ok := seekPosition(e.mediaDrag, m); ok {
			pos = v
		}
		if strings.HasPrefix(e.mediaDrag, "volume:") {
			vol, _ = strconv.Atoi(strings.TrimPrefix(e.mediaDrag, "volume:"))
		}
	}
	bar := func(x, y, w, q float64, enabled bool) {
		q = max(0, min(1, q))
		l.capsule(x+w/2, y, w, 4, e.ink, alpha*.20)
		if q > 0 {
			l.capsule(x+w*q/2, y, w*q, 4, e.ink, alpha*.90)
		}
		if enabled {
			l.capsule(x+w*q, y, 9, 9, e.ink, alpha)
		}
	}
	dy := -8 * (1 - q)
	end := trackTime(m.Duration)
	if m.Duration <= 0 {
		end = "–:–"
	}
	e.text(trackTime(pos), false, e.secondary, mid-196, 83+dy, 48, 22, alpha, win.DT_CENTER)
	e.text(end, false, e.secondary, mid+148, 83+dy, 48, 22, alpha, win.DT_CENTER)
	bar(mid-143, 94+dy, 286, float64(pos)/float64(max(int64(1), m.Duration)), m.CanSeek)
	if m.CanVolume {
		playerGlyph(l.edgeBuffer, "sound", mid+4, 132+dy, e.secondary, alpha)
		bar(mid+26, 132+dy, 116, float64(vol)/100, true)
		e.text(strconv.Itoa(vol)+"%", false, e.secondary, mid+148, 121+dy, 44, 22, alpha, win.DT_CENTER)
	}
}

func (e *edgeNotice) makePanelWindow(style uint32) win.HWND {
	instance := win.GetModuleHandle(nil)
	hwnd := win.CreateWindowEx(win.WS_EX_TOOLWINDOW|style|win.WS_EX_NOACTIVATE, &noticeClassName[0],
		windows.StringToUTF16Ptr(localText("Nexora · Новое уведомление")), win.WS_POPUP, 0, 0, noticeSurfaceWidth, noticeSurfaceHeight, 0, 0, instance, nil)
	if hwnd == 0 {
		return 0
	}
	noticeWindows[hwnd] = e
	// DWM must not add its own rounded corners to the attached silhouette.
	corner := uint32(1)
	windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(uintptr(hwnd), 33, uintptr(unsafe.Pointer(&corner)), 4)
	noBorder := uint32(0xfffffffe)
	windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(uintptr(hwnd), 34, uintptr(unsafe.Pointer(&noBorder)), 4)
	win.SetWindowPos(hwnd, win.HWND_TOPMOST, 0, 0, 0, 0, win.SWP_NOSIZE|win.SWP_NOMOVE|win.SWP_NOACTIVATE)
	return hwnd
}
