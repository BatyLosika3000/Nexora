package main

import (
	"encoding/base64"
	"testing"
	"time"
)

func TestExpiredAndUnavailable(t *testing.T) {
	s := &Server{send: func(Note) {}}
	s.set(generate())
	id := "11111111-2222-3333-4444-555555555555"
	s.process(packet{Note: Note{App: "Chat", ID: id}})
	cmd := base64.StdEncoding.EncodeToString([]byte(`{"ID":"` + id + `","Text":"Hello"}`))
	s.enqueue(cmd)
	if len(s.slots) != 0 {
		t.Fatal("no reply action")
	}
	s.slots[id] = &slot{until: time.Now().Add(-1)}
	s.enqueue(cmd)
	if len(s.slots) != 0 {
		t.Fatal("expired")
	}
}

func TestReplyStateAndRevocation(t *testing.T) {
	var last update
	s := &Server{send: func(Note) {}, notify: func(u update) { last = u }}
	s.set(generate())
	id := "11111111-2222-3333-4444-555555555555"
	s.process(packet{Note: Note{App: "VK", ID: id, Reply: true}})
	cmd := base64.StdEncoding.EncodeToString([]byte(`{"ID":"` + id + `","Text":"Hello"}`))
	if msg, ok := s.enqueue(cmd); !ok || msg == "" {
		t.Fatal(msg)
	}
	s.process(packet{InvalidIDs: []string{id}, IDs: []string{}})
	if s.slots[id] != nil || last.ID != id {
		t.Fatal("stale reply not removed")
	}
	if _, ok := s.enqueue(cmd); ok {
		t.Fatal("stale reply accepted")
	}
	id2 := "22222222-2222-3333-4444-555555555555"
	s.process(packet{InvalidIDs: []string{id2}, IDs: []string{}})
	s.process(packet{Note: Note{App: "VK", ID: id2, Reply: true}})
	if s.slots[id2] != nil {
		t.Fatal("late stale notification enabled")
	}
	id3 := "33333333-2222-3333-4444-555555555555"
	s.process(packet{Note: Note{App: "VK", ID: id3, Reply: true}})
	cmd = base64.StdEncoding.EncodeToString([]byte(`{"ID":"` + id3 + `","Text":"Hello"}`))
	if _, ok := s.enqueue(cmd); !ok {
		t.Fatal("new reply rejected")
	}
	if s.process(packet{IDs: []string{id3}})["ID"] != id3 {
		t.Fatal("not sent")
	}
	s.process(packet{InvalidIDs: []string{id3}})
	if s.slots[id3] == nil {
		t.Fatal("claimed reply removed before ack")
	}
	s.process(packet{Ack: id3, Result: "locked"})
	if last.Status != replyResult("locked") || s.slots[id3] != nil {
		t.Fatal("bad ack")
	}
}
