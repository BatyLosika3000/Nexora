package main

import (
	"time"
)

type Beacon struct {
	Listener                                                      int
	ScreenOn                                                      *bool
	Eco, Charging, Locked                                         bool
	Battery                                                       int
	bleData                                                       bool
	LANLocal                                                      string `json:"-"`
	LanTicket                                                     string
	LanProbe                                                      bool
	LANPeer                                                       string `json:"-"`
	LAN                                                           bool
	WakeLinked, EventRadio, PersistentRadio                       bool
	WiFiIPv4Known                                                 bool
	WiFiIPv4                                                      string
	WakeTicket                                                    string
	MobileOnly                                                    bool
	LocalIPv4Known                                                bool
	LocalIPv4                                                     string
	Proximity                                                     bool
	ProximityStatus                                               string
	NativeCapable                                                 bool
	PeerStatus                                                    string
	ReuseDirect                                                   bool
	UploadBatch                                                   string
	PhoneVPN, DirectEnabled, DirectSafe                           bool
	ActiveLease, DirectID, DirectState, DirectReason              string
	ExtraWiFi                                                     bool
	ReverseID, ReverseIP                                          string
	ReversePort                                                   int
	Chunked                                                       bool
	Session, SSID, Password, Problem, Address, Screen, CastStatus string
	DropVersion, ClipboardVersion, UploadVersion                  int
	DropAck, DropResult, DropErrorID, DropError                   string
}
type radio struct {
	info            Beacon
	last            time.Time
	eventLease      bool
	quiet           bool
	persistentLease bool
	request         string
	until           time.Time
	selected        string
	offer           string
}

// An idle event-capable peer is allowed one missed short heartbeat.
const radioShortLease = 12 * time.Second
const radioEventLease = 45 * time.Second

func (r *radio) fresh(now time.Time) bool {
	lease := radioShortLease
	if r.eventLease {
		lease = radioEventLease
	}
	if r.persistentLease {
		lease = 22 * time.Second
	}
	if r.quiet {
		lease = quietLease
	}
	return !r.last.IsZero() && now.Sub(r.last) < lease
}

func (r *radio) heartbeat(b Beacon) map[string]string {
	if r.selected != "" && r.selected != b.Session {
		r.request = ""
	}
	r.eventLease = false
	r.quiet = false
	r.persistentLease = b.PersistentRadio
	r.info = b
	r.last = time.Now()
	if time.Now().After(r.until) {
		r.request = ""
	}
	out := map[string]string{"ID": "radio", "Action": r.request}
	if r.request != "" && r.selected == b.Session {
		out["Cast"] = r.offer
	}
	return out
}
func (s *Server) radioInfo() (Beacon, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.radio.info, s.radio.fresh(time.Now())
}
func (s *Server) want(session, action string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if session == "" || s.radio.info.Session != session || !s.radio.fresh(time.Now()) {
		return false
	}
	s.radio.request = action
	s.radio.selected = session
	s.radio.until = time.Now().Add(40 * time.Second)
	s.ring()
	return true
}
func (s *Server) authorize(p packet) bool {
	if s.save == nil {
		return true
	}
	if len(p.Install) != 36 || len(p.Model) > 256 {
		return false
	}
	if s.identity.Install == "" {
		next := s.identity
		next.Install = p.Install
		next.Model = p.Model
		if !s.save(next) {
			return false
		}
		s.identity = next
	}
	return s.identity.Install == p.Install
}
func (s *Server) owner() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.identity.Model
}
