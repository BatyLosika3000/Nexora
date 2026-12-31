package main

import (
	"github.com/lxn/win"
	"time"
)

// Preview is a paint-only state. It cannot acknowledge a notification, start
// a transfer or send transport commands to a real media session.
func (e *edgeNotice) previewTick(now time.Time) bool {
	if e.previewMode == 0 || e.zone.visible || e.zone.busy || e.popup.win.Visible() || e.press.held || e.activation != nil || e.pending != nil ||
		(e.active != nil && !e.compact && e.active != &e.player && e.active != &e.idle && (e.active.progress || e.active.Kind == "call" || now.Sub(e.started) < 5*time.Second)) {
		if e.previewVisible {
			e.previewVisible = false
			e.dirty = true
			if e.active == nil {
				e.dismiss()
			}
		}
		return false
	}
	if !e.previewVisible {
		e.previewVisible = true
		e.dirty = true
		var cursor win.POINT
		win.GetCursorPos(&cursor)
		e.work = panelWork(cursor)
		win.SetWindowPos(e.hwnd, win.HWND_TOPMOST, 0, 0, 0, 0, win.SWP_NOSIZE|win.SWP_NOMOVE|win.SWP_NOACTIVATE)
	}
	target := appearance.exampleFrame(e.previewMode - 1)
	e.previewShape.retarget(now, target, panelDuration(islandExpand), e.zone.reduce)
	f, moving := e.previewShape.sample(now)
	was := e.zone.noticeAnimating.Swap(moving)
	dpi := panelDPIFor(max(96, int(win.GetDpiForWindow(e.hwnd))), e.work, e.dockMode())
	if moving || was || e.dirty || dpi != e.dpi {
		e.render(f.W, f.H, 0, 1, 1, 0, 0, 0, dpi)
		e.dirty = false
	}
	return true
}

func (e *edgeNotice) paintSample(mid, w, h float64, now time.Time) {
	mode := e.previewMode - 1
	a := appearance
	b := e.layer.edgeBuffer
	a.mark(b, mid, h, 1)
	if mode == 0 {
		a.paintPhone(b, mid, h, badgeOpacity(h), samplePhone)
		return
	}
	f := sampleFrame(mode)
	op := smoothStep((min(w/f.W, h/f.H) - .45) / .55)
	if op <= 0 {
		return
	}
	tr := func(ru, en string) string {
		if uiEnglish {
			return en
		}
		return ru
	}
	// Use a separate painting context sharing only the drawing buffers and fonts.
	p := edgeNotice{layer: e.layer, textMask: e.textMask, zone: e.zone, popup: &notificationPopup{}, normal: e.normal, bold: e.bold, noticeTitle: e.noticeTitle, noticeBody: e.noticeBody, ink: a.Text, secondary: a.muted(), highlight: a.Accent, bg: a.Background, started: now}
	defer func() { e.textMask = p.textMask }()
	switch mode {
	case 2:
		left := mid - f.W/2
		p.text(tr("Уведомления", "Notifications"), true, a.Text, left+22, 9, 260, 25, op, win.DT_LEFT)
		for i, s := range []string{tr("Фотографии получены", "Photos received"), tr("Встреча в 15:00", "Meeting at 15:00")} {
			y := float64(61 + 49*i)
			b.box(mid, y, f.W-32, 44, 14, a.historyCardColor(), op)
			p.paintApp(Note{App: []string{"Nexora", "Calendar"}[i]}, left+25, y-15, 30, op)
			p.drawTextFont(s, p.noticeBody, a.Text, left+67, y-13, f.W-118, 26, op, win.DT_LEFT)
			playerGlyph(b, "close", mid+f.W/2-39, y, a.muted(), op)
		}
	case 3:
		p.fill = .64
		p.cancelUpload = func() {}
		p.paintCard(&edgeEvent{Note: Note{Title: "Nexora · Photos.zip", Body: "64%"}, progress: true}, mid, f.W, f.H, op, now)
	case 4, 5:
		p.media = mediaSnapshot{Session: "sample", App: "Nexora", Title: "Midnight Drive", Artist: "Nexora Music", Duration: 218000, Position: 86000, CanSeek: true, Playing: true, CanPrev: true, CanNext: true, CanPause: true, CanVolume: true, Volume: 65}
		p.mediaAt = now
		p.paintMedia(mid, f.W, f.H, op)
	default:
		p.paintCard(&edgeEvent{Note: Note{App: "Nexora", Title: tr("Сообщение", "Message"), Body: tr("Макет готов. Посмотришь?", "The design is ready. Thoughts?"), Time: now.UnixMilli()}}, mid, f.W, f.H, op, now)
	}
}
