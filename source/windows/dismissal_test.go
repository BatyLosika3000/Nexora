package main

import (
	"strings"
	"testing"
)

func TestDismissRevisions(t *testing.T) {
	s := &Server{}
	s.set(Identity{})
	var history []Note
	var deliveries, closes int
	s.send = func(n Note) { deliveries++; history = mergeNotification(history, n) }
	s.dismissNotes = func(ids map[string]bool) { closes++; history = withoutDismissed(history, ids) }
	source := strings.Repeat("x", 36)
	send := func(ch string, reply bool) string {
		id := strings.Repeat(ch, 36)
		s.process(packet{Note: Note{ID: id, App: "Test", Title: "Chat", Body: ch, Source: source, Reply: reply}})
		return id
	}
	a, b := send("a", true), send("b", false)
	s.process(packet{IDs: []string{}, InvalidIDs: []string{a}})
	if len(history) != 2 {
		t.Fatal("reply revocation dropped a notification")
	}
	c := send("c", true)
	d := strings.Repeat("d", 36)
	p := packet{ClosedIDs: []string{a, b, d}, CloseBatch: strings.Repeat("t", 36)}
	for i := 0; i < 2; i++ {
		if s.process(p)["ClosedAck"] != p.CloseBatch {
			t.Fatal("missing ack")
		}
	}
	send("d", true)
	if len(history) != 1 || history[0].ID != c || deliveries != 3 || closes != 1 || s.slots[c] == nil {
		t.Fatal(history, deliveries, closes)
	}
	p.ClosedIDs = []string{c}
	s.process(p)
	if len(history) != 0 || len(s.slots) != 0 {
		t.Fatal("did not clear last card")
	}
	s.set(Identity{})
	send("a", false)
	if len(history) != 1 {
		t.Fatal("pair state leaked")
	}
}
func TestDismissValidation(t *testing.T) {
	s := &Server{}
	if s.acceptDismissals(packet{CloseBatch: strings.Repeat("b", 36), ClosedIDs: []string{"bad"}}) != "" {
		t.Fatal("invalid batch")
	}
	if len(withoutDismissed([]Note{{ID: "file"}}, map[string]bool{"file": true})) != 1 {
		t.Fatal("removed local content")
	}
}

func TestDismissHeartbeat(t *testing.T) {
	s := new(Server)
	s.set(Identity{})
	id := strings.Repeat("a", 36)
	p := packet{Radio: &Beacon{Session: "phone"}, ClosedIDs: []string{id}, CloseBatch: strings.Repeat("b", 36)}
	calls := 0
	s.dismissNotes = func(ids map[string]bool) {
		if !ids[id] {
			t.Fatal(ids)
		}
		calls++
	}
	for i := 0; i < 2; i++ {
		result := s.process(p)
		if result["ID"] != "radio" || result["ClosedAck"] != p.CloseBatch || calls != 1 {
			t.Fatal(result, calls)
		}
	}
}
