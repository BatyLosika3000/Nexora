package main

import (
	"testing"
	"time"
)

func TestHoverOnRowAndCloseButton(t *testing.T) {
	start := time.Now()
	h := make(hoverTracks)
	h.move(start, "note:id", false)
	half := start.Add(noticeHoverTime / 2)
	initial := h.value(half, "note:id", false)
	if initial <= 0 || initial >= 1 {
		t.Fatal(initial)
	}
	h.move(half, "remove:id", false)
	if v := h.value(half, "note:id", false); v != initial {
		t.Fatal("jump", v)
	}
	full := start.Add(noticeHoverTime)
	if v := h.value(full, "note:id", false); v != 1 {
		t.Fatal("row flicker", v)
	}
	before := h.value(full, "remove:id", false)
	h.move(full, "", false)
	if v := h.value(full, "remove:id", false); v != before || v == 0 {
		t.Fatal("interrupted hover", v)
	}
	if v := h.value(full.Add(noticeHoverTime), "remove:id", false); v != 0 {
		t.Fatal(v)
	}
	h.move(full, "remove:test", true)
	if h.value(full, "remove:test", true) != 1 || h.value(full, "note:test", true) != 1 {
		t.Fatal("reduced motion ignored")
	}
}
func TestNoticeRevealProgress(t *testing.T) {
	prev := 0.
	for i := -10; i <= 110; i++ {
		v := revealAmount(noticeReveal*time.Duration(i)/100, noticeReveal)
		if v < prev || v > 1 || i <= 8 && v != 0 || i >= 97 && v != 1 {
			t.Fatal(i, v)
		}
		prev = v
	}
	if revealAmount(0, 0) != 1 {
		t.Fatal("zero duration")
	}
}
