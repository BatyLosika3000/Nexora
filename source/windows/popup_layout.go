package main

import (
	"math"
	"strings"
	"time"
)

const (
	popupWidth              = 448
	popupHistoryVisibleRows = 4
	popupHistoryRow         = 58
	popupHistoryTop         = 39
)

// These dimensions are logical 96-DPI units. The same layout is used for
// painting, positioning the native edit controls, and hit-testing.
type popupLayout struct {
	titleY, bodyY, bodyH, replyY, statusY, height int
}

func detailLayout(lines int, title, reply, status bool) popupLayout {
	return detailLayoutHeight(lines*20+5, title, reply, status)
}
func detailLayoutHeight(height int, title, reply, status bool) popupLayout {
	l := popupLayout{titleY: 64, bodyY: 64}
	if title {
		l.bodyY += 31
	}
	l.bodyH = min(144, max(28, height))
	l.height = l.bodyY + l.bodyH + 17
	if reply {
		l.replyY = l.height - 4
		l.height = l.replyY + 45 + 15
	}
	if status {
		l.statusY = l.height - 6
		l.height = l.statusY + 35 + 12
	}
	return l
}

// Scroll in logical pixels; fine wheel/touchpad deltas are not rounded to rows.
type historyScroll struct {
	from, target float64
	at           time.Time
	duration     time.Duration
	balanced     bool
}

func historyLimit(count int) float64 {
	return float64(max(0, count-popupHistoryVisibleRows) * popupHistoryRow)
}
func historyViewport(count int) int {
	return max(1, min(count, popupHistoryVisibleRows)) * popupHistoryRow
}
func historyHeight(count int) int { return popupHistoryTop + historyViewport(count) + 10 }
func (s historyScroll) sample(now time.Time) (float64, bool) {
	if s.duration <= 0 || now.Sub(s.at) >= s.duration {
		return s.target, false
	}
	// Fast initial response for successive touchpad events, then a soft tail.
	t := max(0, min(1, float64(now.Sub(s.at))/float64(s.duration)))
	u := 1 - t
	q := 1 - u*u*u
	if s.balanced {
		q = islandEase(t)
	}
	return morphMix(s.from, s.target, q), true
}
func (s *historyScroll) to(now time.Time, v float64, count int, reduce bool) {
	v = max(0, min(historyLimit(count), v))
	if v == s.target && !reduce {
		return
	}
	from, _ := s.sample(now)
	d := 180 * time.Millisecond
	if reduce {
		d = 0
	}
	*s = historyScroll{from: from, target: v, at: now, duration: d}
}
func (s *historyScroll) wheel(now time.Time, delta int16, count int, reduce bool) {
	s.to(now, s.target-float64(delta)/120*float64(2*popupHistoryRow), count, reduce)
}
func (s *historyScroll) ensure(now time.Time, index, count int, reduce bool) {
	top := float64(index * popupHistoryRow)
	if top < s.target {
		s.to(now, top, count, reduce)
	} else if top+popupHistoryRow > s.target+float64(historyViewport(count)) {
		s.to(now, top+popupHistoryRow-float64(historyViewport(count)), count, reduce)
	}
}
func historyVisibleRange(count int, offset float64) (int, int) {
	start := max(0, int(math.Floor(offset/float64(popupHistoryRow)))-1)
	end := min(count, int(math.Ceil((offset+float64(historyViewport(count)))/float64(popupHistoryRow)))+1)
	return min(count, start), max(min(count, start), end)
}
func notificationDetail(n Note, hide bool) (title, body string) {
	if hide {
		return "", localText("Новое уведомление. Текст скрыт настройкой конфиденциальности.")
	}
	title = strings.TrimSpace(strings.ReplaceAll(n.Title, "\x00", ""))
	body = strings.TrimSpace(strings.ReplaceAll(n.Body, "\x00", ""))
	if title == n.App {
		title = ""
	}
	if body == "" {
		body = localText("Новое уведомление")
	}
	// The header fits on one line. Preserve lengthy titles verbatim in the
	// selectable message so no part of the original notification is lost.
	if len([]rune(title)) > 36 {
		body = title + "\n\n" + body
		title = string([]rune(title)[:35]) + "…"
	}
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
	return title, strings.ReplaceAll(body, "\n", "\r\n")
}

func selectedNoteIndex(notes []Note, id string) int {
	for i := range notes {
		if notes[i].ID == id {
			return i
		}
	}
	return -1
}

// A press started inside the panel may finish outside while selecting text.
// Only a fresh button press outside the visible contour dismisses the panel.
type panelPointer struct{ buttons uint8 }

func (p *panelPointer) outside(buttons uint8, c noticeContour, dx, y float64) bool {
	fresh := buttons &^ p.buttons
	p.buttons = buttons
	return fresh != 0 && c.w > 0 && c.h > 0 && !c.hit(dx, y, 0)
}
func historyEmptied(before, after int, media bool) bool {
	return before > 0 && after == 0 && !media
}

// Fade before the following row can reach the old text baseline.
func removalOpacity(progress float64) float64 { return 1 - islandEase(progress/.68) }
