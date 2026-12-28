package main

import (
	"testing"
)

func TestNotificationRevision(t *testing.T) {
	s := &Server{send: func(Note) {}}
	s.set(generate())
	src := "11111111-2222-3333-4444-555555555555"
	a := Note{ID: "22222222-2222-3333-4444-555555555555", App: "VK", Title: "Чат", Body: "Привет", Source: src, Reply: true}
	b := a
	b.ID = "33333333-2222-3333-4444-555555555555"
	s.process(packet{Note: a})
	s.process(packet{Note: b})
	if s.slots[a.ID] != nil || s.slots[b.ID] == nil {
		t.Fatal("old action remains")
	}
	h := mergeNotification(nil, a)
	h = mergeNotification(h, b)
	if len(h) != 1 || h[0].ID != b.ID {
		t.Fatal(h)
	}
	c := b
	c.ID = "44444444-2222-3333-4444-555555555555"
	c.Source = "55555555-2222-3333-4444-555555555555"
	h = mergeNotification(h, c)
	if len(h) != 2 {
		t.Fatal("distinct notifications merged")
	}
}
