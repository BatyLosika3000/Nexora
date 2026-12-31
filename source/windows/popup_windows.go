package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"github.com/lxn/walk/declarative"
	"image"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"time"
	"unsafe"

	"github.com/lxn/walk"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

type popupModel struct {
	rows  []Note
	hide  bool
	icons map[string]*walk.Bitmap
}

func (m *popupModel) icon(data string) *walk.Bitmap {
	if data == "" {
		return nil
	}
	if bmp, ok := m.icons[data]; ok {
		return bmp
	}
	if len(m.icons) >= 64 || len(data) > 16000 {
		return nil
	}
	raw, e := base64.StdEncoding.DecodeString(data)
	if e != nil || len(raw) > 12000 {
		return nil
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(raw))
	if e != nil || cfg.Width < 1 || cfg.Width > 64 || cfg.Height < 1 || cfg.Height > 64 {
		return nil
	}
	im, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		return nil
	}
	bmp, e := walk.NewBitmapFromImage(im)
	if e != nil {
		return nil
	}
	m.icons[data] = bmp
	return bmp
}

// A small, custom-painted surface with native, borderless edit controls for
// selection, IME, clipboard and keyboard input. Opening a preview never opens
// the history view unless the user asks for it.
// Static vector controls are shared across rows at the same physical DPI.
// Press and hover transitions remain independently rendered.
type popupGlyphKey struct {
	kind      string
	w, h, dpi int
	ink       uint32
}
type notificationPopup struct {
	glyphs                                   map[popupGlyphKey]*walk.Bitmap
	shadow                                   shadowWindow
	lastActivity                             time.Time
	pointer                                  panelPointer
	large                                    win.HFONT
	fontDPI                                  int
	media                                    mediaSnapshot
	mediaView                                bool
	requestPlayer                            func()
	mediaCommand                             func(string, string) bool
	mediaStatus                              string
	mediaStatusAt                            time.Time
	win                                      *walk.MainWindow
	content                                  *walk.Composite
	surface                                  *walk.CustomWidget
	details                                  *walk.TextEdit
	viewport                                 *walk.Composite
	reading                                  detailScroll
	readingID                                string
	draggingThumb                            bool
	grabY                                    int
	lineHeight                               int
	input                                    *walk.LineEdit
	model                                    *popupModel
	owner                                    *walk.MainWindow
	active                                   []Note
	selected                                 string
	history                                  bool
	historyIndex, unseen                     int
	scroll                                   historyScroll
	drafts, results                          map[string]string
	pending                                  map[string]bool
	submit                                   func(string, string) (string, bool)
	font, bold, small                        win.HFONT
	bg, card, hoverBrush, accent, mutedBrush walk.Brush
	ink, secondary, highlight, accentInk     walk.Color
	title                                    string
	layout                                   popupLayout
	width, height                            int
	hover                                    string
	reduce, disposed                         bool
	anim                                     *time.Timer
	animationID                              uint64
	backdrop                                 win.HWND
	backLayer                                edgeLayer
	backColor                                uint32
	flow, sourceW, sourceH, sourceScale      float64
	closing                                  bool
	hasUnread                                func() bool
	beforeHide                               func(bool)
	syncHistory                              func([]Note, map[string]func())
	paintBadge                               func(*edgeLayer, float64, float64, float64, float64, float64)
	paintSource                              func(*edgeLayer, float64, float64, float64, float64, float64, *edgeEvent)
	sourceBadge, toBadge                     bool
	sourceEvent                              *edgeEvent
	currentAlpha, closeFromAlpha             float64
	frozenRows                               []Note
	frozenSelected                           string
	removedLast                              bool
	localActions                             map[string]func()
	onCollapsed                              func(win.RECT)
	returnFrame                              func() islandFrame
	paintPlayer                              func(*edgeLayer, float64, float64, float64, float64, float64)
	fromPlayer, toPlayer                     bool
	handoffAt                                time.Time
	playerMask                               edgeLayer
	gradient                                 *walk.Bitmap
	rowTextures                              map[historyTextureKey]*walk.Bitmap
	gradientKey                              struct {
		h, dpi, bodyY, bodyH int
		history              bool
		shapeH               float64
		bg                   uint32
		theme                string
		style                dockStyle
		accent               uint32
		contour              noticeContour
	}
	regionDPI, regionWidth, regionHeight  int
	regionContour                         noticeContour
	work                                  win.RECT
	shape                                 islandMotion
	frame                                 islandFrame
	contentAt, hoverAt, pressAt, removeAt time.Time
	pressed, removing, releaseAction      string
	removeLocal                           func(string)
	clearLocal                            func()
	tracks                                hoverTracks
	switchTarget                          string
	switchAt, revealAt                    time.Time
	bodyTexture                           *walk.Bitmap
	rowStarts                             map[string]rowSlide
	rowsAt                                time.Time
}

func newNotificationPopup(owner *walk.MainWindow, submit func(string, string) (string, bool)) (_ *notificationPopup, err error) {
	p := &notificationPopup{owner: owner, model: &popupModel{icons: map[string]*walk.Bitmap{}}, submit: submit,
		drafts: map[string]string{}, results: map[string]string{}, pending: map[string]bool{}, width: popupWidth, height: 170}
	ok := false
	defer func() {
		if !ok {
			p.dispose()
		}
	}()

	var motion int32 = 1
	dropUser.NewProc("SystemParametersInfoW").Call(0x1042, 0, uintptr(unsafe.Pointer(&motion)), 0)
	p.reduce = motion == 0
	bg, card, hover, accent, muted := mdColor(appearance.Background), mdColor(appearance.historyCardColor()), mdColor(appearance.historyHoverColor()), mdColor(appearance.Accent), mdColor(appearance.button())
	p.ink, p.secondary, p.highlight, p.accentInk = mdColor(appearance.Text), mdColor(appearance.muted()), accent, mdColor(appearance.Background)

	p.backColor = uint32(bg.R())<<16 | uint32(bg.G())<<8 | uint32(bg.B())
	for _, v := range []struct {
		dst *walk.Brush
		c   walk.Color
	}{{&p.bg, bg}, {&p.card, card}, {&p.hoverBrush, hover}, {&p.accent, accent}, {&p.mutedBrush, muted}} {
		if *v.dst, err = walk.NewSolidColorBrush(v.c); err != nil {
			return nil, err
		}
	}
	if err = (declarative.MainWindow{AssignTo: &p.win, Visible: false, Title: localText("Nexora · Уведомления"),
		Size: declarative.Size{Width: popupWidth, Height: 170}, MinSize: declarative.Size{Width: 1, Height: 1},
		Layout: declarative.VBox{MarginsZero: true, SpacingZero: true}, Children: []declarative.Widget{
			declarative.Composite{AssignTo: &p.content, MinSize: declarative.Size{Width: 1, Height: 1}},
		}}).Create(); err != nil {
		return nil, err
	}
	p.content.SetBackground(p.bg)
	if p.surface, err = walk.NewCustomWidget(p.content, win.WS_TABSTOP, p.paint); err != nil {
		return nil, err
	}
	p.surface.SetPaintMode(walk.PaintBuffered)
	p.surface.SetInvalidatesOnResize(true)
	if p.viewport, err = walk.NewComposite(p.content); err != nil {
		return nil, err
	}
	p.viewport.SetVisible(false)
	if p.details, err = walk.NewTextEditWithStyle(p.viewport, win.ES_AUTOVSCROLL); err != nil {
		return nil, err
	}
	if p.input, err = walk.NewLineEdit(p.content); err != nil {
		return nil, err
	}
	p.viewport.SetBackground(p.bg)
	p.gradientKey.h = -1
	p.details.SetBackground(walk.NullBrush())
	p.details.SetTextColor(p.ink)
	p.details.SetReadOnly(true)
	p.details.GraphicsEffects().Clear()
	p.input.SetBackground(p.card)
	p.input.SetTextColor(p.ink)
	p.input.GraphicsEffects().Clear()
	win.SendMessage(p.input.Handle(), win.EM_SETCUEBANNER, 1, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(localText("Ответить…")))))
	p.input.SetMaxLength(1000)
	p.details.SetVisible(false)
	p.input.SetVisible(false)
	for _, h := range []win.HWND{p.details.Handle(), p.input.Handle()} {
		win.SetWindowLongPtr(h, win.GWL_EXSTYLE, win.GetWindowLongPtr(h, win.GWL_EXSTYLE)&^win.WS_EX_CLIENTEDGE)
		win.SetWindowLongPtr(h, win.GWL_STYLE, win.GetWindowLongPtr(h, win.GWL_STYLE)&^win.WS_BORDER)
		win.SetWindowPos(h, win.HWND_TOP, 0, 0, 0, 0, win.SWP_NOSIZE|win.SWP_NOMOVE|win.SWP_FRAMECHANGED|win.SWP_NOACTIVATE)
	}
	h := p.win.Handle()
	ex := win.GetWindowLongPtr(h, win.GWL_EXSTYLE)
	win.SetWindowLongPtr(h, win.GWL_EXSTYLE, (ex|win.WS_EX_TOOLWINDOW|win.WS_EX_LAYERED)&^win.WS_EX_APPWINDOW)
	style := win.GetWindowLongPtr(h, win.GWL_STYLE) &^ (win.WS_CAPTION | win.WS_THICKFRAME | win.WS_MAXIMIZEBOX | win.WS_MINIMIZEBOX | win.WS_SYSMENU | win.WS_BORDER)
	win.SetWindowLongPtr(h, win.GWL_STYLE, style|win.WS_POPUP)
	win.SetWindowPos(h, win.HWND_TOPMOST, 0, 0, 0, 0, win.SWP_NOSIZE|win.SWP_NOMOVE|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
	// Only the AA backing owns the outermost edge pixels. The real window
	// retains native controls, keyboard focus, clipboard and IME behavior.
	p.backdrop = win.CreateWindowEx(win.WS_EX_TOOLWINDOW|win.WS_EX_NOACTIVATE|win.WS_EX_LAYERED|win.WS_EX_TRANSPARENT,
		windows.StringToUTF16Ptr("STATIC"), windows.StringToUTF16Ptr(""), win.WS_POPUP, 0, 0, 1, 1, 0, 0, win.GetModuleHandle(nil), nil)
	if p.backdrop == 0 {
		return nil, fmt.Errorf(localText("создание контура меню: %d"), win.GetLastError())
	}
	corner := uint32(1)
	for _, window := range []win.HWND{h, p.backdrop} {
		// Disable non-client rendering on both layers to avoid a second outline.
		policy := uint32(1)
		mdTitleDwm.Call(uintptr(window), 2, uintptr(unsafe.Pointer(&policy)), 4)
		windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(uintptr(window), 33, uintptr(unsafe.Pointer(&corner)), 4)
		noBorder := uint32(0xfffffffe)
		windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(uintptr(window), 34, uintptr(unsafe.Pointer(&noBorder)), 4)
	}
	p.win.Closing().Attach(func(prevent *bool, reason walk.CloseReason) { *prevent = true; p.hide() })
	p.win.Deactivating().Attach(func() {
		if !p.disposed && !p.closing && p.win.Visible() {
			p.hide()
		}
	})
	p.win.SizeChanged().Attach(p.positionControls)
	p.surface.MouseDown().Attach(func(x, y int, b walk.MouseButton) {
		if b != walk.LeftButton || p.closing {
			return
		}
		p.pressed = p.hit(x, y)
		if p.pressed == "thumb" {
			top, h := p.reading.thumb(time.Now(), p.layout.bodyH)
			pos := int(math.Round(float64(y)*96/float64(p.layoutDPI()))) - p.layout.bodyY
			p.grabY = pos - top
			if p.grabY < 0 || p.grabY >= h {
				p.grabY = h / 2
			}
			p.draggingThumb = true
			p.pressed, p.releaseAction = "", ""
			p.dragDetail(y)
			return
		}
		p.pressAt = time.Now()
		p.kick()
	})
	p.surface.MouseUp().Attach(func(x, y int, b walk.MouseButton) {
		if b != walk.LeftButton {
			return
		}
		if p.draggingThumb {
			p.draggingThumb = false
			return
		}
		action := p.hit(x, y)
		if p.pressed != "" && p.pressed == action {
			p.releaseAction = action
			p.pressAt = time.Now()
		} else {
			p.pressed = ""
			p.releaseAction = ""
		}
		p.kick()
	})
	p.surface.MouseMove().Attach(func(x, y int, b walk.MouseButton) {
		if p.draggingThumb {
			if b&walk.LeftButton != 0 {
				p.dragDetail(y)
				return
			}
			p.draggingThumb = false
		}
		hit := p.hit(x, y)
		if p.hover != hit {
			p.trackHover(hit)
			if hit != "" {
				p.surface.SetCursor(walk.CursorHand())
			} else {
				p.surface.SetCursor(walk.CursorArrow())
			}
			p.kick()
		}
	})

	wheel := func(x, y int, b walk.MouseButton) {
		if !p.history && !p.closing {
			p.scrollDetail(-float64(int16(uint32(b)>>16)) / 120 * float64(3*p.lineHeight))
		}
	}
	p.details.MouseWheel().Attach(wheel)
	p.input.MouseWheel().Attach(wheel)
	p.surface.MouseWheel().Attach(func(x, y int, b walk.MouseButton) {
		wheel(x, y, b)
		if p.history && !p.mediaView && !p.closing {
			p.lastActivity = time.Now()
			p.scroll.wheel(time.Now(), int16(uint32(b)>>16), len(p.model.rows), p.reduce)
			p.trackHover("")
			p.pressed, p.releaseAction = "", ""
			p.kick()
		}
	})
	p.surface.KeyDown().Attach(p.key)
	p.details.KeyDown().Attach(p.key)
	p.input.KeyDown().Attach(p.key)
	p.input.TextChanged().Attach(func() { p.lastActivity = time.Now(); p.surface.Invalidate() })
	p.win.KeyDown().Attach(p.key)
	p.render()
	ok = true
	return p, nil
}
func (p *notificationPopup) dispose() {
	p.disposed = true
	p.stopAnimation()
	p.shadow.close()
	p.releaseFrameBuffers()
	if p.gradient != nil {
		p.gradient.Dispose()
		p.gradient = nil
	}
	if p.backdrop != 0 {
		win.DestroyWindow(p.backdrop)
		p.backdrop = 0
	}
	if p.win != nil {
		p.win.Dispose()
	}
	if p.bodyTexture != nil {
		p.bodyTexture.Dispose()
		p.bodyTexture = nil
	}
	for _, f := range []win.HFONT{p.font, p.bold, p.small, p.large} {
		if f != 0 {
			win.DeleteObject(win.HGDIOBJ(f))
		}
	}
	for _, b := range []walk.Brush{p.bg, p.card, p.hoverBrush, p.accent, p.mutedBrush} {
		if b != nil {
			b.Dispose()
		}
	}
}
func (p *notificationPopup) visibleRows() []Note {
	if p.closing && p.frozenRows != nil {
		return p.frozenRows
	}
	return p.model.rows
}
func (p *notificationPopup) current() (Note, bool) {
	rows := p.visibleRows()
	id := p.selected
	if p.closing && p.frozenSelected != "" {
		id = p.frozenSelected
	}
	i := selectedNoteIndex(rows, id)
	if i < 0 {
		return Note{}, false
	}
	return rows[i], true
}
func (p *notificationPopup) canReply() bool {
	return !p.history && !p.pending[p.selected] && hasReply(p.active, p.selected)
}
func (p *notificationPopup) saveDraft() {
	if p.selected != "" && hasReply(p.active, p.selected) && !p.pending[p.selected] {
		p.drafts[p.selected] = p.input.Text()
	}
}
func (p *notificationPopup) selectNote(id string) {
	if id == p.selected {
		return
	}
	p.saveDraft()
	p.selected = id
	p.input.SetText(p.drafts[id])
}
func (p *notificationPopup) update(history, active []Note, hide bool, newID string) {
	p.saveDraft()
	p.active = active
	emptied := historyEmptied(len(p.model.rows), len(history), p.mediaView)
	if emptied && p.win.Visible() && !p.closing {
		if p.removedLast {
			p.frozenRows = []Note{}
		} else {
			p.frozenRows = append([]Note{}, p.model.rows...)
		}
		p.frozenSelected = p.selected
		p.removedLast = false
	}
	if newID != "" && p.history && p.win.Visible() && p.scroll.target > 0 && len(p.model.rows) > 0 {
		now := time.Now()
		offset, _ := p.scroll.sample(now)
		anchor := min(len(p.model.rows)-1, max(0, int(offset/float64(popupHistoryRow))))
		if i := selectedNoteIndex(history, p.model.rows[anchor].ID); i >= 0 && i != anchor {
			shift := float64((i - anchor) * popupHistoryRow)
			nextOffset := max(0, min(historyLimit(len(history)), offset+shift))
			actual := nextOffset - offset
			p.scroll.from += actual
			p.scroll.target = max(0, min(historyLimit(len(history)), p.scroll.target+actual))
			for id, r := range p.rowStarts {
				r.from += actual
				r.to += actual
				p.rowStarts[id] = r
			}
		}
	}
	p.model.rows = append([]Note(nil), history...)
	for id := range p.localActions {
		if selectedNoteIndex(history, id) < 0 {
			delete(p.localActions, id)
		}
	}
	p.model.hide = hide
	if p.syncHistory != nil {
		p.syncHistory(history, p.localActions)
	}
	if p.closing {
		return
	}
	if emptied && p.win.Visible() {
		p.removing = ""
		p.hide()
		return
	}
	if newID != "" && p.win.Visible() && !p.history && newID != p.selected {
		p.unseen = min(99, p.unseen+1)
	}
	if selectedNoteIndex(history, p.selected) < 0 || (!p.win.Visible() && newID != "") {
		id := newID
		if selectedNoteIndex(history, id) < 0 {
			if len(history) > 0 {
				id = history[0].ID
			} else {
				id = ""
			}
		}
		p.selected = id
		p.input.SetText(p.drafts[id])
	}
	for id := range p.drafts {
		if !hasReply(active, id) {
			delete(p.drafts, id)
		}
	}
	for id := range p.results {
		if selectedNoteIndex(history, id) < 0 {
			delete(p.results, id)
			delete(p.pending, id)
		}
	}

	if len(history) == 0 {
		p.selected = ""
		p.history = true
		p.input.SetText("")
	}
	p.scroll.to(time.Now(), p.scroll.target, len(history), p.reduce)
	p.historyIndex = max(0, min(p.historyIndex, len(history)-1))
	if p.history {
		p.unseen = 0
	}
	p.render()
}
func (p *notificationPopup) setReplyStatus(id, msg string) {
	delete(p.pending, id)
	if selectedNoteIndex(p.model.rows, id) >= 0 {
		p.results[id] = msg
	}
	p.render()
}
func (p *notificationPopup) reply() {
	if !p.canReply() || strings.TrimSpace(p.input.Text()) == "" {
		return
	}
	id, text := p.selected, p.input.Text()
	msg, ok := p.submit(id, text)
	p.results[id] = msg
	if ok {
		p.pending[id] = true
		delete(p.drafts, id)
		p.input.SetText("")
	}
	p.render()
}
func (p *notificationPopup) mediaToggle() string {
	if p.media.Playing {
		return "pause"
	}
	return "play"
}
func (p *notificationPopup) openMedia() {
	if p.requestPlayer != nil && p.media.Session != "" {
		p.requestPlayer()
		return
	}
	p.saveDraft()
	p.mediaView = true
	p.history = true
	p.contentAt = time.Now()
	p.hover = ""
	clear(p.tracks)
	p.render()
	p.show()
	win.SetForegroundWindow(p.win.Handle())
	p.surface.SetFocus()
}
func (p *notificationPopup) setMedia(m mediaSnapshot) {
	if m == p.media {
		return
	}
	p.media = m
	p.mediaStatus = ""
	p.mediaStatusAt = time.Time{}
	if p.win.Visible() {
		p.surface.Invalidate()
	}
}
func (p *notificationPopup) key(key walk.Key) {
	if p.mediaView && key != walk.KeyEscape && key != walk.KeyF2 {
		return
	}

	if !p.history {
		switch key {
		case walk.KeyPrior:
			p.scrollDetail(-float64(p.reading.view))
			return
		case walk.KeyNext:
			p.scrollDetail(float64(p.reading.view))
			return
		case walk.KeyUp:
			if !p.input.Focused() {
				p.scrollDetail(-float64(p.lineHeight))
				return
			}
		case walk.KeyDown:
			if !p.input.Focused() {
				p.scrollDetail(float64(p.lineHeight))
				return
			}
		}
	}
	switch key {
	case walk.KeyEscape:
		p.hide()
	case walk.KeyF2:
		p.openHistory()
	case walk.KeyReturn:
		if p.history && p.historyIndex >= 0 && p.historyIndex < len(p.model.rows) {
			p.openNote(p.model.rows[p.historyIndex].ID)
		} else if !p.history && p.input.Focused() {
			p.reply()
		}
	case walk.KeyUp:
		if p.history {
			p.moveHistory(-1)
		}
	case walk.KeyDown:
		if p.history {
			p.moveHistory(1)
		}
	case walk.KeyLeft, walk.KeyPrior:
		if p.history {
			p.scrollBy(-float64(historyViewport(len(p.model.rows))))
		}
	case walk.KeyRight, walk.KeyNext:
		if p.history {
			p.scrollBy(float64(historyViewport(len(p.model.rows))))
		}
	}
}
func (p *notificationPopup) trackHover(hit string) {
	p.hover = hit
	p.hoverAt = time.Now()
	if p.tracks == nil {
		p.tracks = make(hoverTracks)
	}
	p.tracks.move(p.hoverAt, hit, p.reduce)
}
func (p *notificationPopup) openHistory() {
	p.closing = false
	p.frozenRows = nil
	p.frozenSelected = ""
	p.mediaView = false
	p.saveDraft()
	p.history = true
	p.contentAt = time.Now()
	p.scroll = historyScroll{}
	p.historyIndex = 0
	p.unseen = 0
	p.hover = ""
	clear(p.tracks)
	p.render()
	p.show()
	win.SetForegroundWindow(p.win.Handle())
	p.surface.SetFocus()
}
func (p *notificationPopup) setAction(id string, action func()) {
	if p.localActions == nil {
		p.localActions = make(map[string]func())
	}
	p.localActions[id] = action
	if p.syncHistory != nil {
		p.syncHistory(p.model.rows, p.localActions)
	}
}
func (p *notificationPopup) openNote(id string) {
	p.closing = false
	p.frozenRows = nil
	p.frozenSelected = ""
	p.mediaView = false
	if action := p.localActions[id]; action != nil {
		action()
		return
	}
	if selectedNoteIndex(p.model.rows, id) < 0 {
		p.openHistory()
		return
	}
	p.selectNote(id)
	p.history = false
	p.contentAt = time.Now()
	p.hover = ""
	clear(p.tracks)
	p.render()
	p.show()
	win.SetForegroundWindow(p.win.Handle())
	if p.canReply() {
		p.input.SetFocus()
	} else {
		p.surface.SetFocus()
	}
}
func (p *notificationPopup) scrollBy(delta float64) {
	p.lastActivity = time.Now()
	p.scroll.to(time.Now(), p.scroll.target+delta, len(p.model.rows), p.reduce)
	p.kick()
}
func (p *notificationPopup) moveHistory(delta int) {
	if len(p.model.rows) == 0 {
		return
	}
	p.historyIndex = max(0, min(len(p.model.rows)-1, p.historyIndex+delta))
	p.scroll.ensure(time.Now(), p.historyIndex, len(p.model.rows), p.reduce)
	p.trackHover("")
	p.kick()
}
func (p *notificationPopup) dockMode() int {
	if p.mediaView {
		return 5
	}
	if p.history {
		return 2
	}
	return 1
}
func (p *notificationPopup) layoutDPI() int {
	if p.fontDPI > 0 {
		return p.fontDPI
	}
	return panelDPIFor(max(96, p.win.DPI()), p.work, p.dockMode())
}
func (p *notificationPopup) pixelRect(x, y, w, h int) walk.Rectangle {
	dpi := p.layoutDPI()
	// Round edges independently so adjacent regions never open a one-pixel seam.
	left, top, width, height := panelPixelBounds(x, y, w, h, dpi)
	return walk.Rectangle{X: left, Y: top, Width: width, Height: height}
}
func (p *notificationPopup) ensureFonts() {
	dpi := panelDPIFor(max(96, p.win.DPI()), p.work, p.dockMode())
	if dpi != p.fontDPI || p.font == 0 {
		create := func(points, weight int32) win.HFONT {
			lf := win.LOGFONT{LfHeight: -win.MulDiv(points, int32(dpi), 72), LfWeight: weight, LfCharSet: win.DEFAULT_CHARSET, LfQuality: 5 /* CLEARTYPE_QUALITY */}
			copy(lf.LfFaceName[:], windows.StringToUTF16("Segoe UI"))
			return win.CreateFontIndirect(&lf)
		}
		next := []win.HFONT{create(11, 400), create(13, 600), create(10, 400), create(13, 400)}
		for _, f := range next {
			if f == 0 {
				for _, n := range next {
					if n != 0 {
						win.DeleteObject(win.HGDIOBJ(n))
					}
				}
				return
			}
		}
		old := []win.HFONT{p.font, p.bold, p.small, p.large}
		p.font, p.bold, p.small, p.large = next[0], next[1], next[2], next[3]
		p.fontDPI = dpi
		// Native editable controls stay sharp and keep IME and keyboard behavior.
		win.SendMessage(p.details.Handle(), win.WM_SETFONT, uintptr(p.large), 1)
		win.SendMessage(p.input.Handle(), win.WM_SETFONT, uintptr(p.font), 1)
		for _, f := range old {
			if f != 0 {
				win.DeleteObject(win.HGDIOBJ(f))
			}
		}
	}
	// Walk may reapply its system-DPI font when the monitor changes.
	for _, pair := range []struct {
		h win.HWND
		f win.HFONT
	}{{p.details.Handle(), p.large}, {p.input.Handle(), p.font}} {
		if win.SendMessage(pair.h, win.WM_GETFONT, 0, 0) != uintptr(pair.f) {
			win.SendMessage(pair.h, win.WM_SETFONT, uintptr(pair.f), 1)
		}
	}
}
func (p *notificationPopup) drawText(c *walk.Canvas, s string, f win.HFONT, col walk.Color, x, y, w, h int, format walk.DrawTextFormat) {
	if s == "" || f == 0 || w <= 0 || h <= 0 {
		return
	}
	r := p.pixelRect(x, y, w, h)
	rect := win.RECT{Left: int32(r.X), Top: int32(r.Y), Right: int32(r.X + r.Width), Bottom: int32(r.Y + r.Height)}
	dc := c.HDC()
	old := win.SelectObject(dc, win.HGDIOBJ(f))
	if old == 0 {
		return
	}
	oldColor := win.SetTextColor(dc, win.COLORREF(col))
	oldMode := win.SetBkMode(dc, win.TRANSPARENT)
	text := windows.StringToUTF16Ptr(strings.ReplaceAll(s, "\x00", ""))
	win.DrawTextEx(dc, text, -1, &rect, uint32(format)|win.DT_EDITCONTROL, nil)
	win.SetBkMode(dc, oldMode)
	win.SetTextColor(dc, oldColor)
	win.SelectObject(dc, old)
}
func (p *notificationPopup) render() {
	if p.closing {
		return
	}
	if p.win == nil || p.input == nil {
		return
	}
	p.ensureFonts()
	n, found := p.current()
	if !found {
		p.history = true
	}
	if p.mediaView {
		p.history = true
		p.height = 134
	} else if p.history {
		p.planRows(time.Now())
		p.height = historyHeight(len(p.model.rows))
	} else {
		title, body := notificationDetail(n, p.model.hide)
		p.title = title
		if p.readingID != n.ID || p.details.Text() != body {
			p.readingID = n.ID
			p.reading = detailScroll{}
			p.details.SetText(body)
			p.details.SetTextSelection(0, 0)
		}
		p.measureBody()
		p.height = p.layout.height
	}
	p.positionControls()
	if p.win.Visible() && !p.closing {
		p.shape.retarget(time.Now(), p.targetFrame(), panelDuration(noticeReveal), p.reduce)
		p.shape.balanced = true
		p.kick()
	}
	p.surface.Invalidate()
}
func (p *notificationPopup) measureBody() {
	dpi := p.layoutDPI()
	width := p.pixelRect(20, 0, p.width-40, 1).Width
	p.lineHeight = panelPixels(23, dpi)
	dc := win.GetDC(p.details.Handle())
	if dc != 0 {
		old := win.SelectObject(dc, win.HGDIOBJ(p.large))
		var m win.TEXTMETRIC
		if win.GetTextMetrics(dc, &m) && m.TmHeight > 0 {
			p.lineHeight = int(m.TmHeight)
		}
		win.SelectObject(dc, old)
		win.ReleaseDC(p.details.Handle(), dc)
	}
	// Let EDIT perform shaping and wrapping, then move it behind a clipped viewport.
	// Its entire text fits in the child, so selection and Ctrl+C stay native.
	if p.details.BoundsPixels().Width != width {
		p.details.SetBoundsPixels(walk.Rectangle{Width: width, Height: panelPixels(144, dpi)})
	}
	lines := max(1, int(p.details.SendMessage(win.EM_GETLINECOUNT, 0, 0)))
	extent := lines*p.lineHeight + panelPixels(4, dpi)
	logical := int(math.Ceil(float64(extent) * 96 / float64(dpi)))
	p.layout = detailLayoutHeight(logical, p.title != "", p.canReply(), p.results[p.selected] != "")
	p.reading.resize(extent, p.pixelRect(20, p.layout.bodyY, p.width-40, p.layout.bodyH).Height)
}
func (p *notificationPopup) dragDetail(y int) {
	if p.history || p.closing {
		return
	}
	p.lastActivity = time.Now()
	_, h := p.reading.thumb(p.lastActivity, p.layout.bodyH)
	t := (float64(y)*96/float64(p.layoutDPI()) - float64(p.layout.bodyY+p.grabY)) / float64(max(1, p.layout.bodyH-h))
	target := p.reading.limit() * max(0, min(1, t))
	p.reading.historyScroll = historyScroll{from: target, target: target}
	p.positionBody(p.lastActivity)
}
func (p *notificationPopup) scrollDetail(delta float64) {
	p.lastActivity = time.Now()
	if p.reading.limit() == 0 {
		return
	}
	p.reading.move(p.lastActivity, delta, p.reduce)
	p.kick()
}
func (p *notificationPopup) positionBody(now time.Time) bool {
	pos, active := p.reading.sample(now)
	box := p.pixelRect(20, p.layout.bodyY, p.width-40, p.layout.bodyH)
	next := walk.Rectangle{Width: box.Width, Height: max(box.Height, p.reading.extent), Y: -int(math.Round(pos))}
	if p.details.BoundsPixels() != next {
		p.details.SetBoundsPixels(next)
		p.surface.Invalidate()
	}
	return active
}
func (p *notificationPopup) positionControls() {
	if p.surface == nil || p.details == nil || p.input == nil {
		return
	}
	// The inner composite intentionally has no layout manager, so Walk
	// excludes it from the outer VBox. Size it explicitly before placing
	// the native edit controls; otherwise it would remain at zero size.
	p.ensureFonts()
	p.content.SetBoundsPixels(p.pixelRect(0, 0, p.width, p.height))
	// The native controls are siblings above the custom-painted surface.
	p.surface.SetBoundsPixels(p.pixelRect(0, 0, p.width, p.height))
	win.SetWindowPos(p.surface.Handle(), win.HWND_BOTTOM, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE)
	p.viewport.SetVisible(!p.history)
	p.details.SetVisible(!p.history)
	p.input.SetVisible(p.canReply())
	if !p.history {
		p.viewport.SetBoundsPixels(p.pixelRect(20, p.layout.bodyY, p.width-40, p.layout.bodyH))
		p.positionBody(time.Now())
		if p.canReply() {
			p.input.SetBoundsPixels(p.pixelRect(31, p.layout.replyY+11, p.width-110, 24))
		}
	}
}
func (p *notificationPopup) stopAnimation() {
	p.animationID++
	if p.anim != nil {
		p.anim.Stop()
		p.anim = nil
	}
}
func (p *notificationPopup) finishHide() {
	p.stopAnimation()
	p.draggingThumb = false
	p.shadow.hide()
	p.win.Hide()
	work := p.work
	p.work = win.RECT{}
	p.sourceW, p.sourceH, p.flow, p.sourceScale = 0, 0, 0, 0
	p.fromPlayer, p.toPlayer = false, false
	p.sourceBadge, p.toBadge = false, false
	p.sourceEvent = nil
	p.frozenRows = nil
	p.frozenSelected = ""
	p.closing = false
	p.pressed, p.releaseAction = "", ""
	p.shape.seed(islandFrame{})
	if p.onCollapsed != nil {
		p.onCollapsed(work)
	}
	if !p.win.Visible() {
		win.ShowWindow(p.backdrop, win.SW_HIDE)
		p.releaseFrameBuffers()
		if selectedNoteIndex(p.model.rows, p.selected) < 0 {
			p.selected = ""
			p.input.SetText("")
		}
	}
}
func (p *notificationPopup) targetFrame() islandFrame {
	h := p.height
	if p.history && !p.mediaView && p.removing != "" {
		h = historyHeight(max(0, len(p.model.rows)-1))
	}
	return islandFrame{W: float64(p.width), H: float64(h), Card: 1}
}
func (p *notificationPopup) hide()          { p.hideWith(false) }
func (p *notificationPopup) hideForPlayer() { p.hideWith(true) }
func (p *notificationPopup) hideWith(explicitPlayer bool) {
	if !p.win.Visible() || p.closing {
		return
	}
	p.saveDraft()
	if p.beforeHide != nil {
		p.beforeHide(explicitPlayer)
	}
	if p.frozenRows == nil {
		p.frozenRows = append([]Note{}, p.model.rows...)
		p.frozenSelected = p.selected
	}
	p.closing = true
	p.switchTarget = ""
	p.revealAt = time.Time{}
	p.pressed, p.releaseAction = "", ""
	target := dockFrame(panelCompactFrame(0, 0, panelLinkVisible()))
	if p.returnFrame != nil {
		target = p.returnFrame()
	}
	p.toPlayer = target.Card > .5 && target.Badge == 0
	p.toBadge = target.Badge > .5 && target.W > 36
	p.fromPlayer, p.sourceBadge = false, false
	p.sourceEvent = nil
	p.handoffAt = time.Now()
	p.closeFromAlpha = p.currentAlpha
	target = popupExitFrame(target, 1)
	p.shape.retarget(p.handoffAt, target, panelDuration(islandClose), p.reduce)
	p.shape.balanced = true
	p.kick()
}
func pointerButtons() uint8 {
	var buttons uint8
	for i, key := range [...]uintptr{1, 2, 4} {
		if v, _, _ := edgeMouseState.Call(key); v&0x8000 != 0 {
			buttons |= 1 << i
		}
	}
	return buttons
}

// Non-activating surfaces such as the taskbar may leave the popup focused.
func (p *notificationPopup) checkOutside() {
	if p.closing || p.disposed {
		return
	}
	if p.hover != "" && !p.draggingThumb {
		var mouse win.POINT
		if win.GetCursorPos(&mouse) && win.ScreenToClient(p.surface.Handle(), &mouse) && p.hit(int(mouse.X), int(mouse.Y)) != p.hover {
			p.trackHover("")
			p.kick()
		}
	}
	buttons := pointerButtons()
	if buttons != 0 {
		p.lastActivity = time.Now()
	} else if time.Since(p.lastActivity) >= 10*time.Second && (p.history || !p.canReply() || strings.TrimSpace(p.input.Text()) == "") {
		p.hide()
		return
	}
	if buttons&^p.pointer.buttons == 0 {
		p.pointer.buttons = buttons
		return
	}
	var rect win.RECT
	var pt win.POINT
	if !win.GetWindowRect(p.win.Handle(), &rect) || !win.GetCursorPos(&pt) {
		return
	}
	scale := float64(p.layoutDPI()) / 96
	if p.pointer.outside(buttons, p.regionContour, (float64(pt.X-rect.Left)-float64(rect.Right-rect.Left)/2)/scale, float64(pt.Y-rect.Top)/scale) {
		p.hide()
	}
}
func (p *notificationPopup) show() {
	p.lastActivity = time.Now()
	p.pointer.buttons = pointerButtons()
	if p.win.Visible() {
		p.closing = false
		p.frozenRows = nil
		p.frozenSelected = ""
		p.shape.retarget(time.Now(), p.targetFrame(), panelDuration(noticeReveal), p.reduce)
		p.shape.balanced = true
		p.kick()
		return
	}
	p.stopAnimation()
	p.closing = false
	p.toPlayer = false
	p.handoffAt = time.Now()
	if p.work.Right <= p.work.Left || p.work.Bottom <= p.work.Top {
		var cursor win.POINT
		win.GetCursorPos(&cursor)
		p.work = panelWork(cursor)
	}
	p.render()
	seed := islandFrame{W: p.sourceW, H: p.sourceH, Card: smoothStep((p.sourceH - 7) / 70)}
	if p.sourceScale > 0 {
		ratio := p.sourceScale * 96 / float64(max(1, p.layoutDPI()))
		seed.W *= ratio
		seed.H *= ratio
	}
	if p.sourceBadge {
		seed.Card = 0
		seed.Badge = 1
	}
	p.shape.seed(seed)
	p.shape.retarget(time.Now(), p.targetFrame(), panelDuration(noticeReveal), p.reduce)
	p.shape.balanced = true
	win.SetWindowPos(p.win.Handle(), win.HWND_TOPMOST, (p.work.Left+p.work.Right)/2, p.work.Top, 0, 0, win.SWP_NOSIZE|win.SWP_NOACTIVATE)
	f, _ := p.shape.sample(time.Now())
	p.placeFrame(f, true)
	p.kick()
}

type rowSlide struct {
	from, to, alpha float64
	at              time.Time
}

func (r rowSlide) sample(now time.Time, reduce bool) (float64, float64) {
	q := 1.
	if !reduce {
		q = islandEase(float64(now.Sub(r.at)) / float64(panelDuration(islandExpand)))
	}
	return r.from + (r.to-r.from)*q, r.alpha + (1-r.alpha)*q
}
func (p *notificationPopup) planRows(now time.Time) {
	next := map[string]rowSlide{}
	for i := range p.model.rows {
		id := p.model.rows[i].ID
		target := float64(popupHistoryTop + i*popupHistoryRow)
		if old, ok := p.rowStarts[id]; ok {
			if old.to == target {
				next[id] = old
				continue
			}
			y, alpha := old.sample(now, p.reduce)
			next[id] = rowSlide{y, target, alpha, now}
		} else {
			next[id] = rowSlide{target - 9, target, 0, now}
		}
	}
	p.rowStarts = next
	p.rowsAt = now
}
func (p *notificationPopup) rowMetrics(i int, now time.Time) (int, float64, float64) {
	offset, _ := p.scroll.sample(now)
	y := float64(popupHistoryTop + i*popupHistoryRow)
	alpha, height := 1., 1.
	rows := p.visibleRows()
	if i >= len(rows) {
		return 0, 0, 0
	}
	if r, ok := p.rowStarts[rows[i].ID]; ok {
		y, alpha = r.sample(now, p.reduce)
	}
	if p.removing != "" {
		removed := selectedNoteIndex(rows, p.removing)
		q := 1.
		if !p.reduce {
			q = islandEase(float64(now.Sub(p.removeAt)) / float64(panelDuration(islandRemove)))
		}
		if i == removed {
			alpha *= removalOpacity(q)
			height *= 1 - q
		} else if removed >= 0 && i > removed {
			y -= float64(popupHistoryRow) * q
		}
	}
	return int(math.Round(y - offset)), alpha, height
}
func (p *notificationPopup) remove(id string) {
	if p.removing != "" || p.removeLocal == nil || selectedNoteIndex(p.model.rows, id) < 0 {
		return
	}
	if len(p.model.rows) == 1 {
		p.removeLocal(id)
		return
	}
	now := time.Now()
	offset, _ := p.scroll.sample(now)
	target := min(p.scroll.target, historyLimit(len(p.model.rows)-1))
	if target != p.scroll.target && !p.reduce {
		p.scroll = historyScroll{from: offset, target: target, at: now, duration: panelDuration(islandRemove), balanced: true}
	} else {
		p.scroll.to(now, target, len(p.model.rows)-1, p.reduce)
	}
	p.removing = id
	p.removeAt = now
	p.shape.retarget(p.removeAt, p.targetFrame(), panelDuration(islandRemove), p.reduce)
	p.shape.balanced = true
	p.kick()
}

// One elapsed-time-driven timer for layout, press-release, row entrance and
// deletion. No frames are scheduled while the panel is fully at rest.
func (p *notificationPopup) kick() {
	if p.disposed || p.win == nil || !p.win.Visible() || p.anim != nil {
		return
	}
	p.animationID++
	seq := p.animationID
	var step func()
	step = func() {
		if p.disposed || seq != p.animationID || !p.win.Visible() {
			return
		}
		p.anim = nil
		now := time.Now()
		if p.switchTarget != "" && now.Sub(p.switchAt) >= panelDuration(navigationOut) {
			action := p.switchTarget
			p.switchTarget = ""
			p.revealAt = now
			if action == "history" {
				p.openHistory()
			} else {
				id := strings.TrimPrefix(action, "note:")
				if selectedNoteIndex(p.model.rows, id) >= 0 {
					p.openNote(id)
				} else {
					p.openHistory()
				}
			}
			if seq != p.animationID {
				return
			}
		}
		if p.releaseAction != "" && (p.reduce || now.Sub(p.pressAt) >= 90*time.Millisecond) {
			action := p.releaseAction
			p.releaseAction = ""
			p.pressed = ""
			p.click(action)
			// A nested click may already have scheduled the next frame.
			if seq != p.animationID {
				return
			}
		}
		if p.removing != "" && (p.reduce || now.Sub(p.removeAt) >= panelDuration(islandRemove)) {
			id := p.removing
			for i, n := range p.model.rows {
				if n.ID == id {
					continue
				}
				y, a, _ := p.rowMetrics(i, now)
				offset, _ := p.scroll.sample(now)
				p.rowStarts[n.ID] = rowSlide{float64(y) + offset, float64(y) + offset, a, now}
			}
			p.removedLast = len(p.model.rows) == 1
			p.hover = ""
			clear(p.tracks)
			p.removing = ""
			if p.removeLocal != nil {
				p.removeLocal(id)
			}
			if seq != p.animationID {
				return
			}
		}
		f, moving := p.shape.sample(now)
		if p.closing && !moving {
			if f.W > 0 {
				p.placeFrame(f, false)
			}
			p.finishHide()
			return
		}
		// Do not recompose the full layered backdrop for every wheel delta.
		if p.history || moving || p.frame != f || p.closing || p.currentAlpha < 1 || panelConnection.moving(now, p.reduce) || p.reading.at.IsZero() || now.Sub(p.reading.at) > p.reading.duration {
			p.placeFrame(f, false)
		}
		if !p.closing && (p.removing != "" || !p.rowsAt.IsZero() && now.Sub(p.rowsAt) < panelDuration(islandExpand)+50*time.Millisecond || p.releaseAction != "" || p.pressed != "" || now.Sub(p.hoverAt) < noticeHoverTime || now.Sub(p.pressAt) < 200*time.Millisecond || now.Sub(p.scroll.at) < p.scroll.duration+50*time.Millisecond || !moving) {
			p.surface.Invalidate()
		}
		content := !p.reduce && !p.contentAt.IsZero() && now.Sub(p.contentAt) < panelDuration(noticeReveal)
		rows := p.history && !p.reduce && !p.rowsAt.IsZero() && now.Sub(p.rowsAt) < panelDuration(islandExpand)
		hover := !p.reduce && !p.hoverAt.IsZero() && now.Sub(p.hoverAt) < noticeHoverTime
		pressedMoving := p.pressed != "" && !p.reduce && now.Sub(p.pressAt) < 90*time.Millisecond
		_, scrolling := p.scroll.sample(now)
		reading := !p.history && p.positionBody(now)
		if p.switchTarget != "" || reading || scrolling || moving || panelConnection.moving(now, p.reduce) || content || rows || hover || pressedMoving || p.removing != "" || p.releaseAction != "" {
			p.anim = time.AfterFunc(max(time.Millisecond, 15*time.Millisecond-time.Since(now)), func() { p.owner.Synchronize(step) })
		}
	}
	step()
}

// Install an integer-pixel interior region; its entire outline remains
// under the independently antialiased background. ExtCreateRegion takes
// sorted non-overlapping rectangles and transfers ownership to the HWND.
func (p *notificationPopup) setInterior(c noticeContour, w, h int32, dpi int) {
	if p.regionDPI == dpi && p.regionWidth == int(w) && p.regionHeight == int(h) && p.regionContour == c {
		return
	}
	bands := popupInterior(c, w, h, float64(dpi)/96)
	if !setPanelBands(p.win.Handle(), bands, w, h) {
		return
	}
	p.regionDPI, p.regionWidth, p.regionHeight, p.regionContour = dpi, int(w), int(h), c
}

func (p *notificationPopup) placeFrame(f islandFrame, show bool) {
	p.frame = f
	h := p.win.Handle()
	work := p.work
	if work.Right <= work.Left || work.Bottom <= work.Top {
		return
	}
	dpi := panelDPIFor(max(96, p.win.DPI()), work, p.dockMode())
	changedDPI := p.fontDPI != dpi
	if changedDPI {
		p.ensureFonts()
		if !p.history {
			p.measureBody()
			p.height = p.layout.height
		}
	}
	scale := float64(dpi) / 96
	w, height := int32(math.Round(float64(p.width)*scale)), int32(math.Round(float64(p.height)*scale))
	margin := int32(math.Ceil(34 * scale))
	w = min(w, work.Right-work.Left-2*margin)
	height = min(height, work.Bottom-work.Top)
	if w <= 0 || height <= 0 {
		return
	}
	x, y := panelMidFor(work, p.win.DPI(), p.dockMode())-w/2, work.Top
	targetW := float64(w) / scale
	c := appearance.flowContour(f.W, min(f.H, float64(work.Bottom-work.Top)/scale), f.Card)
	alpha := max(0, min(1, f.Card))
	playerOpacity, badgeOpacity, sourceOpacity := 0., 0., 0.
	if p.closing {
		old, next := contentBlend(float64(time.Since(p.handoffAt)) / float64(panelDuration(islandClose)))
		if p.toBadge {
			d := panelDuration(islandClose)
			next, old = noticeLayers(d-time.Since(p.handoffAt), d)
		}
		if p.reduce {
			old, next = 0, 1
		}
		alpha = p.closeFromAlpha * old
		if p.toPlayer {
			playerOpacity = next
		}
		if p.toBadge {
			badgeOpacity = next
		}
	} else if (p.fromPlayer || p.sourceBadge || p.sourceEvent != nil) && !p.reduce {
		elapsed, d := time.Since(p.handoffAt), panelDuration(noticeReveal)
		old, next := noticeLayers(elapsed, d)
		if p.fromPlayer {
			next = revealAmount(elapsed, d)
			old = 1 - next
		}
		alpha = next
		if p.fromPlayer {
			playerOpacity = old
		} else if p.sourceBadge {
			badgeOpacity = old
		} else {
			sourceOpacity = old
		}
	}
	if !p.reduce && !p.contentAt.IsZero() && !p.closing && !p.fromPlayer && !p.sourceBadge && p.sourceEvent == nil {
		alpha *= .72 + .28*smoothStep(float64(time.Since(p.contentAt))/float64(panelDuration(noticeReveal)))
	}
	if !p.reduce && !p.closing {
		if p.switchTarget != "" {
			alpha *= 1 - islandEase(float64(time.Since(p.switchAt))/float64(panelDuration(navigationOut)))
		} else if !p.revealAt.IsZero() {
			alpha *= revealAmount(time.Since(p.revealAt), panelDuration(noticeReveal)*3/4)
		}
	}
	p.currentAlpha = alpha

	// A noninteractive backing supplies a true premultiplied-alpha curve,
	// while the foreground native window stays at its final layout size.
	margin = max(margin, int32(math.Ceil((max(p.shape.from.W, p.shape.to.W)-targetW)*scale/2+34*scale)))
	bw, bh := int(w+2*margin), int(min(work.Bottom-work.Top, int32(math.Ceil(440*scale))))
	if p.backLayer.prepare(bw, bh, scale) {
		l := &p.backLayer
		mid := float64(bw) / 2 / scale
		bgAlpha := 1.
		if !p.toBadge && len(p.model.rows) == 0 && !p.toPlayer {
			bgAlpha = smoothStep((c.h - 7) / 18)
		}
		appearance.paintSurface(l.edgeBuffer, mid, c, p.backColor, bgAlpha, true)
		fraction := popupBackingFraction(float64(appearance.Opacity)/100, alpha)
		if fraction < .999 {
			for _, band := range popupInterior(c, w, height, scale) {
				for yy := int(band.top); yy < min(bh, int(band.bottom)); yy++ {
					left, right := max(0, int(band.left+margin)), min(bw, int(band.right+margin))
					for i := yy*bw + left; i < yy*bw+right; i++ {
						pixel := l.pix[i]
						v := uint32(0)
						k := uint32(fraction*256 + .5)
						v = (((pixel&0x00ff00ff)*k+0x00800080)>>8)&0x00ff00ff | ((((pixel>>8)&0x00ff00ff)*k + 0x00800080) & 0xff00ff00)
						l.pix[i] = v
					}
				}
			}
		}
		ratio := 1.0
		if !p.closing && p.sourceScale > 0 {
			ratio = morphMix(p.sourceScale/scale, 1, alpha)
		}
		if p.paintBadge != nil && badgeOpacity > .005 {
			p.paintBadge(l, mid, c.w, c.h, badgeOpacity, ratio)
		}
		if p.paintSource != nil && sourceOpacity > .005 {
			p.paintSource(l, mid, c.w, c.h, sourceOpacity, ratio, p.sourceEvent)
		}

		if p.paintPlayer != nil && playerOpacity > .005 {
			// Keep the transport in its own layout while the history silhouette moves.
			layout := p.shape.from
			if p.closing {
				layout = p.shape.to
			}
			p.paintPlayer(l, mid, layout.W, layout.H, playerOpacity, ratio)
		}
		if playerOpacity > .005 || badgeOpacity > .005 || sourceOpacity > .005 {
			// Clip the moving content to the same antialiased edge.
			if p.playerMask.prepare(bw, bh, scale) {
				clear(p.playerMask.pix)
				p.playerMask.attached(mid, c, 0xffffff, 1)
				for i, pixel := range l.pix {
					capA, oldA := p.playerMask.pix[i]>>24, pixel>>24
					if oldA > capA && oldA > 0 {
						v := capA << 24
						for k := uint(0); k < 24; k += 8 {
							v |= ((pixel >> k & 255) * capA / oldA) << k
						}
						l.pix[i] = v
					}
				}
			}
		}
		panelConnectionMark(l.edgeBuffer, mid, c.h, time.Now(), p.reduce, 1)
		dst := win.POINT{X: x - margin, Y: y}
		size := [2]int32{int32(bw), int32(bh)}
		src := win.POINT{}
		blend := [4]byte{0, 0, byte(math.Round(float64(appearance.Opacity) * 2.55)), 1}
		if ok, _, _ := edgeUpdate.Call(uintptr(p.backdrop), 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&size)), uintptr(l.dc), uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2); ok != 0 {
			win.SetWindowPos(p.backdrop, h, 0, 0, 0, 0, win.SWP_NOACTIVATE|win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_SHOWWINDOW)
			p.shadow.show(p.backdrop, dst, bw, scale, c, bgAlpha)
		}
	}
	p.setInterior(c, w, height, dpi)
	dropUser.NewProc("SetLayeredWindowAttributes").Call(uintptr(h), 0, uintptr(math.Round(alpha*float64(appearance.Opacity)*2.55)), 2)
	flags := uint32(win.SWP_NOACTIVATE)
	var current win.RECT
	if win.GetWindowRect(h, &current) && current.Right-current.Left == w && current.Bottom-current.Top == height {
		flags |= win.SWP_NOSIZE
	}
	if show {
		flags |= win.SWP_SHOWWINDOW
	}
	win.SetWindowPos(h, win.HWND_TOPMOST, x, y, w, height, flags)
	if changedDPI {
		p.positionControls()
		p.surface.Invalidate()
	}
}

func (p *notificationPopup) hit(px, py int) string {
	dpi := p.layoutDPI()
	inside := func(left, top, w, h int) bool { return panelHit(px, py, left, top, w, h, dpi) }
	if !p.history && p.reading.limit() > 0 && inside(p.width-19, p.layout.bodyY, 18, p.layout.bodyH) {
		return "thumb"
	}
	if p.mediaView {
		if inside(p.width-45, 13, 32, 34) {
			return "history"
		}
		for i, a := range []string{"prev", p.mediaToggle(), "next"} {
			if p.media.allows(a) && inside(p.width/2-104+i*72, 75, 64, 35) {
				return "media:" + a
			}
		}
		return ""
	}
	if p.history && p.media.Session != "" && inside(p.width-83, 8, 32, 28) {
		return "media"
	}
	if p.history && inside(p.width-46, 8, 32, 28) {
		return "clear"
	}
	if !p.history {
		if action := detailActionAt(px, py, p.width, dpi, p.selected); action != "" {
			return action
		}
		if p.canReply() && inside(p.width-62, p.layout.replyY+4, 42, 37) && strings.TrimSpace(p.input.Text()) != "" {
			return "send"
		}
	} else {
		if !inside(0, popupHistoryTop, p.width, historyViewport(len(p.model.rows))) {
			return ""
		}
		for i := range p.model.rows {
			id := p.model.rows[i].ID
			yy, _, hh := p.rowMetrics(i, time.Now())
			if hh < .95 {
				continue
			}
			if inside(p.width-58, yy+9, 36, 34) {
				return "remove:" + id
			}
			if inside(17, yy, p.width-82, 52) {
				return "note:" + id
			}
		}
	}
	return ""
}
func (p *notificationPopup) click(action string) {
	p.lastActivity = time.Now()
	if p.closing || p.removing != "" {
		return
	}
	if strings.HasPrefix(action, "dismiss:") {
		id := detailDismissID(action, p.selected, p.history, p.mediaView)
		if id == "" || p.removeLocal == nil || selectedNoteIndex(p.model.rows, id) < 0 {
			return
		}
		// refresh() runs synchronously. Keep the closing card intact while
		// syncing the badge and prevent automatic selection of another row.
		p.frozenRows = append([]Note{}, p.model.rows...)
		p.frozenSelected = id
		p.closing = true
		p.removeLocal(id)
		p.closing = false
		p.hide()
		delete(p.drafts, id)
		delete(p.results, id)
		delete(p.pending, id)
		return
	}
	if !p.reduce && (action == "history" || strings.HasPrefix(action, "note:") && p.localActions[strings.TrimPrefix(action, "note:")] == nil) {
		if p.switchTarget == "" {
			p.switchTarget = action
			p.switchAt = time.Now()
			p.kick()
		}
		return
	}
	if strings.HasPrefix(action, "remove:") {
		p.remove(strings.TrimPrefix(action, "remove:"))
		return
	}
	if strings.HasPrefix(action, "note:") {
		p.openNote(strings.TrimPrefix(action, "note:"))
		return
	}
	if strings.HasPrefix(action, "media:") {
		a := strings.TrimPrefix(action, "media:")
		if p.mediaCommand != nil && p.mediaCommand(p.media.Session, a) {
			p.mediaStatus = localText("Команда отправлена…")
		} else {
			p.mediaStatus = localText("Нет связи или команда недоступна")
		}
		p.mediaStatusAt = time.Now()
		p.surface.Invalidate()
		return
	}
	switch action {
	case "media":
		p.openMedia()

	case "clear":
		// Commit now so arrivals during the closing animation survive.
		if p.clearLocal != nil {
			p.clearLocal()
		}
		p.hide()
	case "history":
		p.openHistory()
	case "send":
		p.reply()

	}
}

type historyTextureKey struct {
	w, h, dpi int
	col       uint32
}

func (p *notificationPopup) paintHistoryRow(c *walk.Canvas, x, y, w, h int, col uint32, alpha float64) {
	if w <= 0 || h <= 0 || alpha <= 0 {
		return
	}
	dpi := p.layoutDPI()
	scale := float64(dpi) / 96
	px := func(v int) int { return int(math.Round(float64(v) * scale)) }
	pw, ph := px(w), px(h)
	if pw <= 0 || ph <= 0 {
		return
	}
	key := historyTextureKey{w, h, dpi, col}
	bmp := p.rowTextures[key]
	if bmp == nil {
		if len(p.rowTextures) >= 24 {
			for _, b := range p.rowTextures {
				b.Dispose()
			}
			p.rowTextures = nil
		}
		if p.rowTextures == nil {
			p.rowTextures = map[historyTextureKey]*walk.Bitmap{}
		}
		buf := edgeBuffer{make([]uint32, pw*ph), pw, ph, scale}
		buf.box(float64(pw)/2/scale, float64(ph)/2/scale, float64(pw)/scale, float64(ph)/scale, min(float64(w)/2, float64(h)/2, func() float64 {
			if h == 45 || w == h {
				return 24
			}
			return 15
		}()), col, 1)
		im := image.NewRGBA(image.Rect(0, 0, pw, ph))
		for i, v := range buf.pix {
			im.Pix[i*4] = byte(v >> 16)
			im.Pix[i*4+1] = byte(v >> 8)
			im.Pix[i*4+2] = byte(v)
			im.Pix[i*4+3] = byte(v >> 24)
		}
		var err error
		bmp, err = walk.NewBitmapFromImageForDPI(im, dpi)
		if err != nil {
			return
		}
		p.rowTextures[key] = bmp
	}
	c.DrawBitmapWithOpacityPixels(bmp, walk.Rectangle{X: px(x), Y: px(y), Width: pw, Height: ph}, byte(math.Round(255*max(0, min(1, alpha)))))
}
func (p *notificationPopup) paintMaterial(c *walk.Canvas) {
	dpi := p.layoutDPI()
	scale := float64(dpi) / 96
	ph := max(1, int(math.Round(float64(p.height)*scale)))
	// The backdrop follows the animated contour. The clipped native
	// foreground always uses the final layout, including its material.
	frameH := float64(p.height)
	contour := appearance.flowContour(float64(p.width), frameH, 1)
	key := struct {
		h, dpi, bodyY, bodyH int
		history              bool
		shapeH               float64
		bg                   uint32
		theme                string
		style                dockStyle
		accent               uint32
		contour              noticeContour
	}{ph, dpi, p.layout.bodyY, p.layout.bodyH, p.history, frameH, appearance.Background, appearance.Theme, appearance.dockStyle, appearance.Accent, contour}
	if p.gradient == nil || p.gradientKey != key {
		pw := 1
		if appearance.lit() {
			pw = max(1, panelPixels(p.width, dpi))
		}
		im := image.NewRGBA(image.Rect(0, 0, pw, ph))
		pix := make([]uint32, pw*ph)
		for y := 0; y < ph; y++ {
			v := appearance.materialColor(min(1, (float64(y)+.5)/max(1, frameH*scale)))
			for x := 0; x < pw; x++ {
				pix[y*pw+x] = 0xff000000 | v
			}
		}
		if pw > 1 {
			appearance.optics(edgeBuffer{pix, pw, ph, scale}, float64(pw)/2/scale, contour, 1)
		}
		for i, v := range pix {
			im.Pix[4*i] = byte(v >> 16)
			im.Pix[4*i+1] = byte(v >> 8)
			im.Pix[4*i+2] = byte(v)
			im.Pix[4*i+3] = 255
		}
		if b, err := walk.NewBitmapFromImageForDPI(im, dpi); err == nil {
			if p.gradient != nil {
				p.gradient.Dispose()
			}
			p.gradient, p.gradientKey = b, key
			// The read-only native EDIT inherits a brush anchored to its viewport.
			// Preserve the original material behind the text during selection and scroll.
			if !p.history && p.layout.bodyH > 0 {
				r := p.pixelRect(20, p.layout.bodyY, p.width-40, p.layout.bodyH)
				if pw == 1 {
					r.X = 0
					r.Width = 1
				}
				bg := image.NewRGBA(image.Rect(0, 0, max(1, r.Width), max(1, r.Height)))
				draw.Draw(bg, bg.Bounds(), im, image.Pt(r.X, r.Y), draw.Src)
				if tile, err := walk.NewBitmapFromImageForDPI(bg, dpi); err == nil {
					if brush, err := walk.NewBitmapBrush(tile); err == nil {
						p.viewport.SetBackground(brush)
						if p.bodyTexture != nil {
							p.bodyTexture.Dispose()
						}
						p.bodyTexture = tile
						p.details.Invalidate()
					} else {
						tile.Dispose()
					}
				}
			}
		}
	}
	if p.gradient != nil {
		if err := c.DrawImageStretchedPixels(p.gradient, walk.Rectangle{Width: int(math.Round(float64(p.width) * scale)), Height: ph}); err == nil {
			return
		}
	}
	c.FillRectanglePixels(p.bg, p.pixelRect(0, 0, p.width, p.height))
}
func (p *notificationPopup) paint(c *walk.Canvas, _ walk.Rectangle) error {
	w := p.width
	p.paintMaterial(c)

	format := walk.TextSingleLine | walk.TextEndEllipsis | walk.TextNoPrefix | walk.TextVCenter
	txt := func(s string, f win.HFONT, col walk.Color, x, y, width, height int, extra walk.DrawTextFormat) {
		p.drawText(c, s, f, col, x, y, width, height, format|extra)
	}
	round := func(b walk.Brush, x, y, width, height, r int) {
		c.FillRoundedRectanglePixels(b, p.pixelRect(x, y, width, height), walk.Size{Width: panelPixels(r, p.layoutDPI()), Height: panelPixels(r, p.layoutDPI())})
	}
	hoverNow := time.Now()
	hoverAmount := func(action string) float64 { return p.tracks.value(hoverNow, action, p.reduce) }
	hoverRound := func(amount float64, x, y, w, h, r int) {
		if amount <= 0 {
			round(p.card, x, y, w, h, r)
			return
		}
		if amount >= 1 {
			round(p.hoverBrush, x, y, w, h, r)
			return
		}
		col := edgeTint(appearance.historyCardColor(), appearance.historyHoverColor(), amount)
		brush, err := walk.NewSolidColorBrush(walk.RGB(byte(col>>16), byte(col>>8), byte(col)))
		if err != nil {
			round(p.card, x, y, w, h, r)
			return
		}
		round(brush, x, y, w, h, r)
		brush.Dispose()
	}
	rowOpacity := 1.
	pill := func(label, action string, x, y, width, height int) {
		compress := 0.
		if p.pressed == action {
			q := smoothStep(float64(time.Since(p.pressAt)) / float64(90*time.Millisecond))
			if p.releaseAction != "" {
				q = 1 - q
			}
			compress = 2 * q
		}
		i := int(math.Round(compress))
		kind := action
		if strings.HasPrefix(kind, "remove:") || strings.HasPrefix(kind, "dismiss:") {
			kind = "close"
		}
		if kind == "send" || kind == "clear" || kind == "history" || kind == "close" || kind == "media" {
			scale := float64(p.layoutDPI()) / 96
			px := func(v int) int { return int(math.Round(float64(v) * scale)) }
			pw, ph := px(width), px(height)
			if pw > 0 && ph > 0 {
				dst := walk.Rectangle{X: px(x), Y: px(y), Width: pw, Height: ph}
				static := kind != "send" && compress == 0 && hoverAmount(action) == 0
				key := popupGlyphKey{kind, pw, ph, p.layoutDPI(), appearance.Text}
				if static {
					if bitmap := p.glyphs[key]; bitmap != nil {
						c.DrawBitmapWithOpacityPixels(bitmap, dst, byte(math.Round(255*rowOpacity)))
						return
					}
				}
				buf := edgeBuffer{make([]uint32, pw*ph), pw, ph, scale}
				cx, cy := float64(pw)/2/scale, float64(ph)/2/scale
				if kind == "send" {
					bg, fg := appearance.button(), appearance.muted()
					if strings.TrimSpace(p.input.Text()) != "" {
						bg, fg = appearance.Accent, appearance.Background
					}
					size := float64(width - 2*i)
					buf.box(cx, cy, size, size, size/2, edgeTint(bg, appearance.Text, .09*hoverAmount(action)), 1)
					playerGlyph(buf, kind, cx, cy, fg, 1)
				} else {
					buf.box(cx, cy, float64(width-2*i), float64(height-2*i), 10, appearance.historyHoverColor(), max(hoverAmount(action), compress/2))
					playerGlyph(buf, kind, cx, cy, appearance.Text, 1)
				}
				img := image.NewRGBA(image.Rect(0, 0, pw, ph))
				for k, v := range buf.pix {
					img.Pix[k*4] = byte(v >> 16)
					img.Pix[k*4+1] = byte(v >> 8)
					img.Pix[k*4+2] = byte(v)
					img.Pix[k*4+3] = byte(v >> 24)
				}
				if bmp, err := walk.NewBitmapFromImageForDPI(img, p.layoutDPI()); err == nil {
					c.DrawBitmapWithOpacityPixels(bmp, dst, byte(math.Round(255*rowOpacity)))
					if static && len(p.glyphs) < 12 {
						if p.glyphs == nil {
							p.glyphs = map[popupGlyphKey]*walk.Bitmap{}
						}
						p.glyphs[key] = bmp
					} else {
						bmp.Dispose()
					}
					return
				}
			}
		}
		hoverRound(hoverAmount(action), x+i, y+i, width-2*i, height-2*i, 18)
		txt(label, p.small, p.highlight, x, y, width, height, walk.TextCenter)
	}
	icon := func(n Note, x, y, size int) {
		if bmp := p.model.icon(n.Icon); bmp != nil {
			c.DrawBitmapWithOpacityPixels(bmp, p.pixelRect(x, y, size, size), byte(math.Round(255*rowOpacity)))
		} else {
			if rowOpacity >= .999 {
				round(p.card, x, y, size, size, 12)
			} else if brush, err := walk.NewSolidColorBrush(mdColor(edgeTint(appearance.Background, appearance.historyCardColor(), rowOpacity))); err == nil {
				round(brush, x, y, size, size, 12)
				brush.Dispose()
			}
			label := "•"
			if n.FileCount > 0 {
				label = "▤"
			} else if n.Kind == "call" {
				label = "☎"
			} else if rr := []rune(n.App); len(rr) > 0 {
				label = string(rr[:1])
			}
			txt(label, p.bold, mdColor(edgeTint(appearance.Background, appearance.Accent, rowOpacity)), x, y, size, size, walk.TextCenter)
		}
	}

	if p.mediaView {
		txt("♪", p.bold, p.ink, 18, 16, 32, 30, 0)
		pill("≡", "history", w-45, 13, 32, 34)
		round(p.card, 17, 48, w-34, 76, 18)
		title := p.media.Title
		if title == "" {
			title = p.media.App
		}
		if title == "" {
			title = localText("Нет активной музыки")
		}
		txt(title, p.bold, p.ink, 30, 20, w-160, 25, walk.TextCenter)
		artist := p.media.Artist
		if artist == "" {
			artist = p.media.App
		}
		txt(artist, p.small, p.secondary, 30, 51, w-60, 20, walk.TextCenter)
		for i, a := range []string{"prev", p.mediaToggle(), "next"} {
			label := map[string]string{"prev": "◀◀", "play": "▶", "pause": "Ⅱ", "next": "▶▶"}[a]
			x := w/2 - 104 + i*72
			if p.media.allows(a) {
				pill(label, "media:"+a, x, 75, 64, 35)
			} else {
				txt(label, p.bold, p.secondary, x, 75, 64, 35, walk.TextCenter)
			}
		}
		if time.Since(p.mediaStatusAt) < 6*time.Second {
			txt(p.mediaStatus, p.small, p.secondary, 18, 114, w-36, 18, walk.TextCenter)
		}
		return nil
	}
	if p.history {
		rows := p.visibleRows()
		txt(fmt.Sprintf("≡  %d", len(rows)), p.font, p.secondary, 20, 8, 100, 28, 0)
		if p.media.Session != "" {
			pill("♪", "media", w-83, 8, 32, 28)
		}
		pill("⌫", "clear", w-46, 8, 32, 28)

		if len(rows) == 0 && !p.closing {
			txt(localText("Нет уведомлений"), p.font, p.secondary, 18, 43, w-36, 44, walk.TextCenter)
		}
		now := time.Now()
		// The header never scrolls. A device-pixel clip exposes partial rows
		// on either edge, instead of abruptly replacing a page.
		scale := float64(p.layoutDPI()) / 96
		px := func(v int) int32 { return int32(math.Round(float64(v) * scale)) }
		viewportBottom := popupHistoryTop + historyViewport(len(rows)) - 6
		saved := win.SaveDC(c.HDC())
		if saved != 0 {
			win.IntersectClipRect(c.HDC(), px(0), px(popupHistoryTop), px(w), px(viewportBottom))
		}
		for i := range rows {
			n := rows[i]
			y, alpha, hh := p.rowMetrics(i, now)
			if hh < .03 || alpha < .02 || y+52 <= popupHistoryTop || y >= viewportBottom {
				continue
			}
			hhpx := 52
			hot := max(hoverAmount("note:"+n.ID), hoverAmount("remove:"+n.ID))
			col := edgeTint(appearance.historyCardColor(), edgeTint(appearance.historyHoverColor(), appearance.Accent, .09), hot)
			p.paintHistoryRow(c, 17, y, w-34, int(math.Round(52*hh)), col, alpha*.90)

			rowOpacity = alpha
			if rowOpacity < .015 {
				rowOpacity = 1
				continue
			}
			rowDC := win.SaveDC(c.HDC())
			if rowDC != 0 {
				win.IntersectClipRect(c.HDC(), px(0), px(y), px(w), px(y+int(math.Round(52*hh))))
			}
			iconSize := 32
			icon(n, 27+(32-iconSize)/2, y+max(0, (hhpx-iconSize)/2), iconSize)
			col = edgeTint(appearance.historyCardColor(), appearance.Text, .24*rowOpacity)
			if brush, err := walk.NewSolidColorBrush(mdColor(col)); err == nil {
				round(brush, 64, y+max(5, (hhpx-30)/2), 1, min(30, max(1, hhpx-10)), 1)
				brush.Dispose()
			}
			title, body := noticeText(n, p.model.hide)
			if n.Kind == "call" {
				body = localText("Входящий звонок")
			}
			if p.localActions[n.ID] != nil {
				if n.FileCount > 0 {
					title = n.Title
					body = localText("Открыть папку полученных файлов")
				} else {
					body = localText("Открыть полученную ссылку")
				}
			}
			fg := edgeTint(appearance.Background, appearance.Text, rowOpacity)
			muted := edgeTint(appearance.Background, appearance.muted(), rowOpacity)
			txt(title, p.bold, walk.RGB(byte(fg>>16), byte(fg>>8), byte(fg)), 73, y+2, w-189, 23, 0)
			txt(time.UnixMilli(n.Time).Local().Format("15:04"), p.small, walk.RGB(byte(muted>>16), byte(muted>>8), byte(muted)), w-111, y+6, 43, 18, walk.TextRight)
			txt(body, p.font, walk.RGB(byte(muted>>16), byte(muted>>8), byte(muted)), 73, y+25, w-138, 23, 0)
			pill("×", "remove:"+n.ID, w-58, y+9, 36, 34)
			if rowDC != 0 {
				win.RestoreDC(c.HDC(), rowDC)
			}
			rowOpacity = 1
		}
		if saved != 0 {
			win.RestoreDC(c.HDC(), saved)
		}
		if maxOffset := historyLimit(len(rows)); maxOffset > 0 {
			offset, _ := p.scroll.sample(now)
			vh := float64(viewportBottom - popupHistoryTop)
			thumb := max(24., vh*float64(popupHistoryVisibleRows)/float64(len(rows)))
			yy := float64(popupHistoryTop) + (vh-thumb)*max(0, min(1, offset/maxOffset))
			col := edgeTint(appearance.Background, appearance.Text, .36)
			p.paintHistoryRow(c, w-11, int(math.Round(yy)), 3, int(math.Round(thumb)), col, 1)
		}
		return nil
	}
	n, ok := p.current()
	if !ok {
		return nil
	}
	title, _ := noticeText(n, true)
	if y, thumb := p.reading.thumb(time.Now(), p.layout.bodyH); thumb > 0 {
		hot := hoverAmount("thumb")
		sw := 3 + int(math.Round(2*hot))
		p.paintHistoryRow(c, w-9-sw, p.layout.bodyY+y, sw, thumb, appearance.Accent, .54+.46*hot)
	}
	icon(n, 20, 17, 36)
	txt(title, p.bold, p.ink, 68, 13, w-155, 24, 0)
	txt(time.UnixMilli(n.Time).Local().Format("15:04"), p.small, p.secondary, 68, 38, w-155, 19, 0)
	pill("≡", "history", w-81, 13, 32, 34)
	if n.ID != "" {
		pill("×", "dismiss:"+n.ID, w-45, 13, 32, 34)
	}
	if p.title != "" {
		txt(p.title, p.bold, p.ink, 20, p.layout.titleY, w-40, 26, 0)
	}
	if p.canReply() {
		p.paintHistoryRow(c, 18, p.layout.replyY, w-36, 45, appearance.historyCardColor(), 1)
		pill("↑", "send", w-59, p.layout.replyY+4, 37, 37)
	}
	if status := p.results[p.selected]; status != "" {
		p.drawText(c, status, p.small, p.secondary, 19, p.layout.statusY, w-38, 35, walk.TextNoPrefix|walk.TextWordbreak|walk.TextEndEllipsis)
	}
	return nil
}

// Replace owned brushes only after allocating the whole palette. Native
// edit controls receive the same colors as custom-painted cards.
func (p *notificationPopup) applyAppearance() {
	cols := []uint32{appearance.Background, appearance.historyCardColor(), appearance.historyHoverColor(), appearance.Accent, appearance.button()}
	newBrushes := make([]walk.Brush, len(cols))
	for i, col := range cols {
		b, err := walk.NewSolidColorBrush(mdColor(col))
		if err != nil {
			for _, b := range newBrushes {
				if b != nil {
					b.Dispose()
				}
			}
			return
		}
		newBrushes[i] = b
	}
	old := []walk.Brush{p.bg, p.card, p.hoverBrush, p.accent, p.mutedBrush}
	p.bg, p.card, p.hoverBrush, p.accent, p.mutedBrush = newBrushes[0], newBrushes[1], newBrushes[2], newBrushes[3], newBrushes[4]
	p.ink, p.secondary, p.highlight, p.accentInk = mdColor(appearance.Text), mdColor(appearance.muted()), mdColor(appearance.Accent), mdColor(appearance.Background)
	p.backColor = appearance.Background
	p.width = popupWidth
	p.content.SetBackground(p.bg)
	p.viewport.SetBackground(p.bg)
	p.gradientKey.h = -1
	p.details.SetBackground(walk.NullBrush())
	p.details.SetTextColor(p.ink)
	p.input.SetBackground(p.card)
	p.input.SetTextColor(p.ink)
	for _, b := range old {
		if b != nil {
			b.Dispose()
		}
	}
	if p.win.Visible() {
		var cursor win.POINT
		win.GetCursorPos(&cursor)
		p.work = panelWork(cursor)
		if p.closing {
			f, _ := p.shape.sample(time.Now())
			p.placeFrame(f, false)
			p.surface.Invalidate()
			return
		}
	}
	p.render()
	if p.win.Visible() {
		f, _ := p.shape.sample(time.Now())
		p.placeFrame(f, false)
		p.positionControls()
		p.surface.Invalidate()
	}
}

func setPanelBands(hwnd win.HWND, bands []popupBand, w, h int32) bool {
	var region uintptr
	if len(bands) > 0 {
		data := make([]int32, 8+4*len(bands))
		data[0], data[1], data[2], data[3] = 32, 1, int32(len(bands)), int32(16*len(bands))
		data[4], data[5], data[6], data[7] = w, h, 0, 0
		for i, r := range bands {
			j := 8 + i*4
			data[j], data[j+1], data[j+2], data[j+3] = r.left, r.top, r.right, r.bottom
			data[4], data[5] = min(data[4], r.left), min(data[5], r.top)
			data[6], data[7] = max(data[6], r.right), max(data[7], r.bottom)
		}
		region, _, _ = windows.NewLazySystemDLL("gdi32.dll").NewProc("ExtCreateRegion").Call(0, uintptr(len(data)*4), uintptr(unsafe.Pointer(&data[0])))
	}
	if region == 0 && len(bands) == 0 {
		region, _, _ = windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateRectRgn").Call(0, 0, 0, 0)
	}
	if region == 0 {
		return false
	}
	if ok, _, _ := dropUser.NewProc("SetWindowRgn").Call(uintptr(hwnd), region, 1); ok == 0 {
		win.DeleteObject(win.HGDIOBJ(region))
		return false
	}
	return true
}

func (p *notificationPopup) releaseFrameBuffers() {
	for _, v := range p.glyphs {
		v.Dispose()
	}
	p.glyphs = nil
	if p.model != nil {
		for _, v := range p.model.icons {
			v.Dispose()
		}
		clear(p.model.icons)
	}
	p.backLayer.free()
	p.playerMask.free()
	for _, b := range p.rowTextures {
		b.Dispose()
	}
	p.rowTextures = nil
}
