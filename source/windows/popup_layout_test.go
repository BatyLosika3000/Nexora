package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestPopupDetailLayout(t *testing.T) {
	short := detailLayout(1, true, false, false)
	if short.height > 160 || short.replyY != 0 || short.statusY != 0 {
		t.Fatalf("short nonreply: %+v", short)
	}
	for _, lines := range []int{0, 1, 2, 7, 10000} {
		for mask := 0; mask < 8; mask++ {
			title, reply, status := mask&1 != 0, mask&2 != 0, mask&4 != 0
			l := detailLayout(lines, title, reply, status)
			if l.bodyH < 28 || l.bodyH > 144 || l.bodyY+l.bodyH >= l.height {
				t.Fatalf("body %+v", l)
			}
			if title && l.bodyY < l.titleY+26 {
				t.Fatal("title overlap", l)
			}
			if reply {
				if l.replyY < l.bodyY+l.bodyH || l.replyY+45 >= l.height {
					t.Fatal("reply overlap", l)
				}
			} else if l.replyY != 0 {
				t.Fatal("empty reply row", l)
			}
			if status {
				bottom := l.bodyY + l.bodyH
				if reply {
					bottom = l.replyY + 45
				}
				if l.statusY < bottom || l.statusY+35 >= l.height {
					t.Fatal("status overlap", l)
				}
			} else if l.statusY != 0 {
				t.Fatal("empty status row", l)
			}
		}
	}
}
func TestPopupHistoryScroll(t *testing.T) {
	now := time.Unix(100, 0)
	for count := 0; count <= 256; count++ {
		if h := historyHeight(count); h < 100 || h > 281 {
			t.Fatal(count, h)
		}
		var s historyScroll
		s.wheel(now, -120, count, false)
		expected := min(historyLimit(count), 116.)
		start, moving := s.sample(now)
		if start != 0 || moving != (expected > 0) {
			t.Fatal(count, start, moving)
		}
		prev := 0.
		for i := 0; i <= 200; i++ {
			v, _ := s.sample(now.Add(time.Duration(i) * time.Millisecond))
			if v < prev-1e-8 || v > expected+1e-8 {
				t.Fatal(count, v, prev)
			}
			a, b := historyVisibleRange(count, v)
			if a < 0 || b > count || b < a || b-a > 7 {
				t.Fatal(a, b)
			}
			prev = v
		}
		v, _ := s.sample(now.Add(time.Second))
		if math.Abs(v-expected) > .001 {
			t.Fatal(v, expected)
		}
		s.wheel(now.Add(time.Second), -32767, count, true)
		v, moving = s.sample(now.Add(time.Second))
		if v != historyLimit(count) || moving {
			t.Fatal(v, moving)
		}
		s.to(now.Add(2*time.Second), 0, count, true)
		v, _ = s.sample(now.Add(2 * time.Second))
		if v != 0 {
			t.Fatal(v)
		}
	}
	var s historyScroll
	s.wheel(now, -15, 20, false)
	if s.target != 14.5 {
		t.Fatal("lost touchpad delta", s.target)
	}
	mid, _ := s.sample(now.Add(70 * time.Millisecond))
	s.wheel(now.Add(70*time.Millisecond), -30, 20, false)
	v, _ := s.sample(now.Add(70 * time.Millisecond))
	if v != mid {
		t.Fatal("jump on retarget")
	}
	s.ensure(now.Add(time.Second), 12, 20, true)
	if s.target != 9*58 {
		t.Fatal("keyboard reveal", s.target)
	}
}
func TestPopupDetailPrivacyAndLongMessage(t *testing.T) {
	n := Note{App: "VK", Title: strings.Repeat("Секрет ", 20), Body: "Личное сообщение\nВторая строка"}
	title, body := notificationDetail(n, true)
	if title != "" || strings.Contains(body, "Секрет") || strings.Contains(body, "Личное") {
		t.Fatal("privacy leak", title, body)
	}
	title, body = notificationDetail(n, false)
	if !strings.HasSuffix(title, "…") || !strings.Contains(body, strings.TrimSpace(n.Title)) || !strings.Contains(body, "Личное сообщение\r\nВторая строка") {
		t.Fatal("lost content", title, body)
	}
}

func TestHistoryDismissal(t *testing.T) {
	if !historyEmptied(1, 0, false) || !historyEmptied(5, 0, false) || historyEmptied(0, 0, false) || historyEmptied(2, 1, false) || historyEmptied(1, 0, true) {
		t.Fatal("history close condition")
	}
	if historyHeight(1) != 107 || historyHeight(4) != 281 {
		t.Fatal("changed panel size")
	}
}
func TestOutsidePanelPress(t *testing.T) {
	for _, scale := range []float64{.8, 1, 1.25, 1.5, 2} {
		c := newNoticeContour(448, 107)
		var p panelPointer
		if p.outside(1, c, 12*scale, 48) || p.outside(1, c, -700, 440) || p.outside(0, c, -700, 440) {
			t.Fatal("input or selection closed panel")
		}
		if !p.outside(1, c, -700, 30) || p.outside(1, c, 700, 30) {
			t.Fatal("first outside press")
		}
		p.outside(0, c, 0, 0)
		if !p.outside(2, c, 223, 106) {
			t.Fatal("transparent corner")
		}
		p.outside(0, c, 0, 0)
		if p.outside(1, c, 225, 2) {
			t.Fatal("curved shoulder")
		}
		if !p.outside(3, c, 4, 108) {
			t.Fatal("second button below panel")
		}
	}
}
