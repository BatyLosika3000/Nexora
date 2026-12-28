package main

import (
	"testing"
	"time"
)

func TestMediaIsSeparateFromNotifications(t *testing.T) {
	var s Server
	s.set(generate())
	notes := 0
	s.send = func(Note) { notes++ }
	m := mediaSnapshot{Session: "12345678-1234-1234-1234-123456789abc", App: "Music", Title: "Track A", Playing: true, CanNext: true, CanPause: true, CanPlay: true}
	b := Beacon{Session: "radio", PersistentRadio: true}
	for i := 0; i < 15; i++ {
		s.process(packet{Radio: &b, Media: &m})
	}
	if notes != 0 || s.mediaInfo() != m {
		t.Fatal("media became notification")
	}
	if s.enqueueMedia("wrong", "next") || s.enqueueMedia(m.Session, "play") || s.enqueueMedia(m.Session, "prev") {
		t.Fatal("invalid command")
	}
	if !s.enqueueMedia(m.Session, "next") || s.enqueueMedia(m.Session, "next") {
		t.Fatal("queue policy")
	}
	r := s.process(packet{Radio: &b, Media: &m})
	if r["MediaAction"] != "next" || r["MediaSession"] != m.Session || r["MediaCommandID"] == "" {
		t.Fatal(r)
	}
	if s.process(packet{Radio: &b, Media: &m})["MediaCommandID"] != "" {
		t.Fatal("double skip")
	}
	m.Title = "Track B"
	s.process(packet{Radio: &b, Media: &m})
	if notes != 0 || s.mediaInfo().Title != "Track B" {
		t.Fatal("revision")
	}
	if !s.enqueueMedia(m.Session, "pause") {
		t.Fatal("pause")
	}
	m.Session = "87654321-1234-1234-1234-123456789abc"
	if s.process(packet{Radio: &b, Media: &m})["MediaCommandID"] != "" {
		t.Fatal("stale session command")
	}
	s.mediaAt = time.Now().Add(-time.Minute)
	if s.mediaInfo().Session != "" || s.enqueueMedia(m.Session, "pause") {
		t.Fatal("stale media")
	}
	s.process(packet{Radio: &b})
	if s.mediaInfo().Session != "" {
		t.Fatal("legacy heartbeat retained player")
	}
}
