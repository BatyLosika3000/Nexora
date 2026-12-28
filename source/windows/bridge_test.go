package main

import (
	"testing"
	"time"
)

func TestAutopoint(t *testing.T) {
	s := new(Server)
	s.set(generate())
	b := Beacon{Session: "A"}
	if s.want("A", "start") {
		t.Fatal("no active phone")
	}
	ping := func() string { return s.process(packet{Radio: &b})["Action"] }
	if ping() != "" || !s.want("A", "start") || ping() != "start" {
		t.Fatal("request")
	}
	b.Session = "B"
	if ping() != "" {
		t.Fatal("different phone session")
	}
	s.want("B", "start")
	s.radio.until = time.Now().Add(-1)
	if ping() != "" {
		t.Fatal("expired")
	}
	s.want("B", "start")
	s.set(generate())
	if ping() != "" {
		t.Fatal("unpaired")
	}
}
func TestBindingAndProof(t *testing.T) {
	s := new(Server)
	s.set(generate())
	writes := 0
	s.save = func(id Identity) bool { writes++; return true }
	owner := packet{Install: "11111111-2222-3333-4444-555555555555", Model: "device"}
	other := packet{Install: "22222222-2222-3333-4444-555555555555", Model: "device"}
	if s.authorize(packet{}) || !s.authorize(owner) || s.authorize(other) || !s.authorize(owner) || writes != 1 {
		t.Fatal("owner")
	}
	s.set(generate())
	if !s.authorize(other) {
		t.Fatal("reset")
	}
}
