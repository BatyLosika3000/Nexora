package main

import (
	"encoding/base64"
	"net"
	"time"
)

// A one-shot hint contains only the phone's random bytes. Endpoints are
// taken from the authenticated TCP channel, never from advertised addresses.
type lanHintPacket struct {
	local, peer net.IP
	payload     []byte
}

func takeLANHint(b *Beacon) (lanHintPacket, bool) {
	if !b.LAN || b.Session == "" || len(b.LanTicket) != 24 {
		return lanHintPacket{}, false
	}
	src, dst := net.ParseIP(b.LANLocal).To4(), net.ParseIP(b.LANPeer).To4()
	data, err := base64.StdEncoding.DecodeString(b.LanTicket)
	if !src.IsPrivate() || !dst.IsPrivate() || src.Equal(dst) || err != nil || len(data) != 16 {
		return lanHintPacket{}, false
	}
	b.LanTicket = ""
	return lanHintPacket{src, dst, data}, true
}
func (p lanHintPacket) send(port int) {
	c, err := net.DialUDP("udp4", &net.UDPAddr{IP: p.local}, &net.UDPAddr{IP: p.peer, Port: port})
	if err != nil {
		return
	}
	defer c.Close()
	c.SetWriteDeadline(time.Now().Add(300 * time.Millisecond))
	_, _ = c.Write(p.payload)
}
func (s *Server) notifyLAN() {
	if packet, ok := takeLANHint(&s.radio.info); ok {
		last := s.radio.last
		go func() {
			packet.send(47521)
			// Replay the same one-shot wake token only if no newer status arrived.
			for _, delay := range []time.Duration{350 * time.Millisecond, 1100 * time.Millisecond} {
				time.Sleep(delay)
				s.mu.Lock()
				unchanged := s.radio.last.Equal(last) && s.radio.info.LAN
				s.mu.Unlock()
				if !unchanged {
					return
				}
				packet.send(47521)
			}
		}()
	}
}
