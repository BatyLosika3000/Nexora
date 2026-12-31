package main

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
	"strconv"
	"strings"
	"time"
)

// Caller holds Server.mu. Event peers can leave a track unchanged for minutes.
func (s *Server) mediaLease() time.Duration {
	if s.radio.quiet {
		return quietLease
	}
	return 25 * time.Second
}

type mediaSnapshot struct {
	Track                                        string
	Duration, Position                           int64
	Speed                                        float64
	CanSeek                                      bool
	Session, App, Title, Artist, Cover, CoverID  string
	Volume                                       int
	CanVolume                                    bool
	Playing, CanPrev, CanNext, CanPlay, CanPause bool
}

func (m mediaSnapshot) allows(action string) bool {
	if m.Session == "" {
		return false
	}
	if strings.HasPrefix(action, "seek:") {
		_, ok := seekPosition(action, m)
		return ok
	}
	if strings.HasPrefix(action, "volume:") {
		v, err := strconv.Atoi(strings.TrimPrefix(action, "volume:"))
		return m.CanVolume && err == nil && v >= 0 && v <= 100
	}
	switch action {
	case "prev":
		return m.CanPrev
	case "next":
		return m.CanNext
	case "play":
		return !m.Playing && m.CanPlay
	case "pause":
		return m.Playing && m.CanPause
	}
	return false
}

type mediaCommand struct {
	id, session, action string
	until               time.Time
}

func (s *Server) updateMedia(m mediaSnapshot) {
	if len(m.Session) != 36 || len(m.App) > 600 || len(m.Title) > 1200 || len(m.Artist) > 1200 {
		m = mediaSnapshot{}
	}
	if len(m.Track) != 36 || m.Duration <= 0 || m.Duration > int64((7*24*time.Hour)/time.Millisecond) {
		m.Track = ""
		m.Duration = 0
		m.CanSeek = false
	}
	if m.Speed < 0 || m.Speed > 8 {
		m.Speed = 0
	}
	m.Position = m.positionAt(0)
	if m.Volume < 0 || m.Volume > 100 {
		m.Volume = 0
		m.CanVolume = false
	}
	if len(m.CoverID) != 36 {
		m.CoverID = ""
	}
	if m.Cover == "" && m.CoverID != "" && m.Session == s.media.Session && m.CoverID == s.media.CoverID {
		m.Cover = s.media.Cover
	}
	if m.Cover != s.media.Cover && m.Cover != "" {
		if !validCover(m.Cover) {
			m.Cover = ""
		}
	}
	if m.Cover == "" {
		m.CoverID = ""
	}
	if m.Session != s.media.Session {
		s.mediaPending = mediaCommand{}
	}
	changed := s.media != m
	s.media = m
	s.mediaAt = time.Now()
	if changed && s.mediaNotify != nil {
		s.mediaNotify(m)
	}
}
func (s *Server) mediaInfo() mediaSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.radio.fresh(time.Now()) || time.Since(s.mediaAt) > s.mediaLease() {
		return mediaSnapshot{}
	}
	return s.media
}
func (s *Server) enqueueMedia(session, action string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if session != s.media.Session || !s.media.allows(action) || !s.radio.fresh(now) || now.Sub(s.mediaAt) > s.mediaLease() || now.Before(s.mediaPending.until) {
		return false
	}
	s.mediaPending = mediaCommand{secret(18), session, action, now.Add(15 * time.Second)}
	s.ring()
	return true
}
func (s *Server) mediaReply(out map[string]string) map[string]string {
	if s.media.CoverID != "" {
		out["CoverAck"] = s.media.CoverID
	}
	cmd := s.mediaPending
	s.mediaPending = mediaCommand{}
	if cmd.id != "" && time.Now().Before(cmd.until) && cmd.session == s.media.Session && s.media.allows(cmd.action) {
		out["MediaCommandID"] = cmd.id
		out["MediaSession"] = cmd.session
		out["MediaAction"] = cmd.action
	}
	return out
}

func validCover(data string) bool {
	if len(data) > 10000 {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return false
	}
	c, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	return err == nil && c.Width > 0 && c.Height > 0 && c.Width <= 128 && c.Height <= 128
}
