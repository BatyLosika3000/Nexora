package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"testing"
	"time"
)

func TestLiquidAttachmentAndConnectionCapsule(t *testing.T) {
	a := defaultPanelAppearance()
	for _, s := range []float64{.8, 1, 1.25, 1.5, 2} {
		for i := 1; i < 100; i++ {
			q := float64(i) / 100
			c := a.flowContour(36+362*q, 7+71*q, q)
			if !c.hit(0, 0, 0) || c.halfWidth(c.h*.6) <= 0 {
				t.Fatal("detached", q, c)
			}
			if q > .4 && q < .65 && c.halfWidth(c.h*.16) >= c.halfWidth(c.h*.60) {
				t.Fatal("missing neck", q, c)
			}
		}
		b := edgeBuffer{make([]uint32, 80*20), 80, 20, s}
		b.capsule(20, 4, 26, 3.5, islandGreen, 1)
		partial := 0
		for _, p := range b.pix {
			if p>>24 > 0 && p>>24 < 255 {
				partial++
			}
		}
		if partial < 4 {
			t.Fatal("capsule aliases", s, partial)
		}
	}
}
func TestMediaArtworkAndVolumeBoundaries(t *testing.T) {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 96, 96)), nil)
	good := base64.StdEncoding.EncodeToString(b.Bytes())
	if !validCover(good) || validCover("not base64") || validCover(base64.StdEncoding.EncodeToString(make([]byte, 8000))) {
		t.Fatal("bad cover validation")
	}
	m := mediaSnapshot{Session: "12345678-1234-1234-1234-123456789abc", Cover: good, Volume: 57, CanVolume: true}
	for _, a := range []string{"volume:0", "volume:57", "volume:100"} {
		if !m.allows(a) {
			t.Fatal(a)
		}
	}
	for _, a := range []string{"volume:-1", "volume:101", "volume:abc", "volume:", "volume:20000000000000000000"} {
		if m.allows(a) {
			t.Fatal(a)
		}
	}
	var s Server
	s.set(generate())
	r := Beacon{Session: "radio", PersistentRadio: true}
	s.process(packet{Radio: &r, Media: &m})
	if !s.enqueueMedia(m.Session, "volume:65") {
		t.Fatal("enqueue")
	}
	response := s.process(packet{Radio: &r, Media: &m})
	if response["MediaAction"] != "volume:65" {
		t.Fatal(response)
	}
	if s.process(packet{Radio: &r, Media: &m})["MediaCommandID"] != "" {
		t.Fatal("duplicate")
	}
	m.CanVolume = false
	s.process(packet{Radio: &r, Media: &m})
	if s.enqueueMedia(m.Session, "volume:90") {
		t.Fatal("unsupported volume")
	}
	m.CanVolume = true
	m.Volume = 101
	m.Cover = "invalid"
	s.process(packet{Radio: &r, Media: &m})
	if s.media.CanVolume || s.media.Cover != "" {
		t.Fatal("unvalidated metadata")
	}
	s.mediaAt = time.Now().Add(-time.Minute)
	if s.enqueueMedia(m.Session, "volume:90") {
		t.Fatal("stale")
	}
}

func TestMediaCoverAck(t *testing.T) {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 96, 96)), nil)
	good := base64.StdEncoding.EncodeToString(b.Bytes())
	m := mediaSnapshot{Session: "12345678-1234-1234-1234-123456789abc", Cover: good, CoverID: "aaaaaaaa-1111-2222-3333-444444444444"}
	s := &Server{}
	s.updateMedia(m)
	if s.mediaReply(map[string]string{})["CoverAck"] != m.CoverID {
		t.Fatal("no ACK")
	}
	m.Cover = ""
	s.updateMedia(m)
	if s.media.Cover != good {
		t.Fatal("lost art on heartbeat")
	}
	m.Session = "abcdef12-1234-1234-1234-123456789abc"
	s.updateMedia(m)
	if s.media.Cover != "" || s.mediaReply(map[string]string{})["CoverAck"] != "" {
		t.Fatal("stale session")
	}
	m.Cover = "invalid"
	s.updateMedia(m)
	if s.mediaReply(map[string]string{})["CoverAck"] != "" {
		t.Fatal("invalid image cached")
	}
}
