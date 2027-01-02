package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"time"
)

const lanPort = "47521"

var lanOnLink func(string) string
var lanNetworks func() []net.IPNet
var lanEnableBroadcast func(*net.UDPConn) error

// Allow two nominal 60s idle intervals, but reconnect before the 135s
// advertised status lease expires. Only an authenticated Radio frame
// extends this deadline, never a partial read or unauthenticated bytes.
const lanIdleTimeout = 120 * time.Second

// Android signals its worker upon accepting an authenticated LAN socket.
// A socket with no first Radio cannot hold up the only reconnect worker.
const lanInitialTimeout = 6 * time.Second

type lanChannel struct {
	net.Conn
	auth      atomic.Bool
	expedited bool          // protected by Server.mu
	idle      time.Duration // zero uses the production timeout
}

func (c *lanChannel) markAuthenticated() {
	idle := c.idle
	if idle <= 0 {
		idle = lanIdleTimeout
	}
	c.auth.Store(true)
	c.SetDeadline(time.Now().Add(idle))
}
func lanMAC(key []byte, label string, nonce, ip []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(label))
	h.Write(nonce)
	h.Write(ip)
	return h.Sum(nil)
}

// LAN mode is an outbound client on Windows. The Android peer listens only
// on its local Wi-Fi address. No Windows inbound firewall rule is needed.
func (s *Server) lanActive() bool { s.lanMu.Lock(); defer s.lanMu.Unlock(); return s.lanCancel != nil }
func (s *Server) stopLAN() {
	s.lanMu.Lock()
	defer s.lanMu.Unlock()
	if s.lanCancel != nil {
		s.lanCancel()
		s.lanCancel = nil
	}
}
func (s *Server) setLANHint(host string) bool {
	ip := net.ParseIP(host)
	if host != "" && (ip.To4() == nil || !ip.IsPrivate()) {
		return false
	}
	s.lanMu.Lock()
	s.lanHint = host
	select {
	case s.lanChanged <- struct{}{}:
	default:
	}
	s.lanMu.Unlock()
	return true
}
func broadcastIP(n net.IPNet) net.IP {
	ip := n.IP.To4()
	bits, total := n.Mask.Size()
	if ip == nil || total != 32 || bits < 1 || bits > 30 {
		return nil
	}
	out := make(net.IP, 4)
	for i := range out {
		out[i] = ip[i] | ^n.Mask[i]
	}
	return out
}
func reverseDiscoveryRequest(key, nonce []byte) []byte {
	return append(bytes.Clone(nonce), lanMAC(key, "Nexora reverse discovery v1 request", nonce, nil)...)
}
func reverseDiscoveryValid(key, nonce, response []byte, ip net.IP) bool {
	return len(response) == 48 && ip.To4() != nil && ip.IsPrivate() && hmac.Equal(response[:16], nonce) && hmac.Equal(response[16:], lanMAC(key, "Nexora reverse discovery v1 response", nonce, ip.To4()))
}
func findLANPhone(ctx context.Context, key []byte) string {
	if lanNetworks == nil || lanEnableBroadcast == nil || lanOnLink == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 650*time.Millisecond)
	defer cancel()
	// One deadline for all adapters, even when some networks never reply.
	results := make(chan string, 8)
	pending := 0
	for _, n := range lanNetworks() {
		if pending == cap(results) || ctx.Err() != nil {
			break
		}
		dest := broadcastIP(n)
		if dest == nil {
			continue
		}
		pending++
		go func(n net.IPNet, dest net.IP) { results <- probeLAN(ctx, n, dest, key) }(n, dest)
	}
	for ; pending > 0; pending-- {
		select {
		case <-ctx.Done():
			return ""
		case host := <-results:
			if host != "" {
				return host
			}
		}
	}
	return ""
}
func probeLAN(ctx context.Context, n net.IPNet, dest net.IP, key []byte) string {
	u, e := net.ListenUDP("udp4", &net.UDPAddr{IP: n.IP})
	if e != nil {
		return ""
	}
	defer u.Close()
	stop := context.AfterFunc(ctx, func() { u.Close() })
	defer stop()
	if lanEnableBroadcast(u) != nil || ctx.Err() != nil {
		return ""
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return ""
	}
	u.SetDeadline(time.Now().Add(650 * time.Millisecond))
	if _, e = u.WriteToUDP(reverseDiscoveryRequest(key, nonce), &net.UDPAddr{IP: dest, Port: 47521}); e != nil {
		return ""
	}
	b := make([]byte, 49)
	for {
		count, r, e := u.ReadFromUDP(b)
		if e != nil || ctx.Err() != nil {
			return ""
		}
		if n.Contains(r.IP) && reverseDiscoveryValid(key, nonce, b[:count], r.IP) && lanOnLink(r.IP.String()) == n.IP.String() {
			return r.IP.String()
		}
	}
}
func lanRetry(failures int) time.Duration {
	if failures <= 0 {
		return 180 * time.Millisecond
	}
	return time.Duration(1<<min(3, failures-1)) * time.Second
}
func reverseLANAuth(c net.Conn, key []byte) bool {
	if len(key) != 32 {
		return false
	}
	c.SetDeadline(time.Now().Add(2 * time.Second))
	var phone, pc, reply [32]byte
	if _, e := io.ReadFull(c, phone[:]); e != nil {
		return false
	}
	rand.Read(pc[:])
	request := append(bytes.Clone(pc[:]), lanMAC(key, "Nexora reverse PC v1", phone[:], pc[:])...)
	if n, e := c.Write(request); e != nil || n != len(request) {
		return false
	}
	if _, e := io.ReadFull(c, reply[:]); e != nil {
		return false
	}
	return hmac.Equal(reply[:], lanMAC(key, "Nexora reverse phone v1", phone[:], pc[:]))
}
func (s *Server) startLAN() error {
	s.lanMu.Lock()
	defer s.lanMu.Unlock()
	if s.lanCancel != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.lanCancel = cancel
	s.lanChanged = make(chan struct{}, 1)
	s.lanDemand = make(chan struct{}, 1)
	go s.runLAN(ctx)
	return nil
}
func (s *Server) runLAN(ctx context.Context) {
	var last string
	failures := 0
	for ctx.Err() == nil {
		s.mu.Lock()
		id := s.identity
		s.mu.Unlock()
		if !id.LAN {
			return
		}
		key, e := base64.RawURLEncoding.DecodeString(id.Token)
		if e != nil || len(key) != 32 {
			return
		}
		s.lanMu.Lock()
		hint := s.lanHint
		changed := s.lanChanged
		demand := s.lanDemand
		fast := s.lanWaiters > 0
		s.lanMu.Unlock()
		// Overlap authenticated discovery with a possibly stale cached IP.
		search, stopSearch := context.WithCancel(ctx)
		var found chan string
		if fast {
			found = make(chan string, 1)
			go func() { found <- findLANPhone(search, key) }()
		}
		used := map[string]bool{}
		dial := func(host string) bool {
			if host == "" || used[host] || lanOnLink == nil || ctx.Err() != nil {
				return false
			}
			used[host] = true
			ip := net.ParseIP(host)
			source := net.ParseIP(lanOnLink(host))
			if ip.To4() == nil || !ip.IsPrivate() || source.To4() == nil {
				return false
			}
			timeout := 1200 * time.Millisecond
			if fast {
				timeout = 600 * time.Millisecond
			}
			d := net.Dialer{Timeout: timeout, LocalAddr: &net.TCPAddr{IP: source}}
			c, e := d.DialContext(ctx, "tcp4", net.JoinHostPort(host, lanPort))
			if e != nil {
				return false
			}
			stop := context.AfterFunc(ctx, func() { c.Close() })
			defer stop()
			defer c.Close()
			if !reverseLANAuth(c, key) {
				return false
			}
			last = host
			c.SetDeadline(time.Now().Add(lanInitialTimeout))
			link := &lanChannel{Conn: c}
			s.lanMu.Lock()
			if ctx.Err() != nil || s.lanChanged != changed {
				s.lanMu.Unlock()
				return false
			}
			if s.lanWaiters > 0 {
				link.expedited = true
				c.SetReadDeadline(time.Now().Add(2400 * time.Millisecond))
			}
			stopSearch()
			s.lanLink = link
			s.lanMu.Unlock()
			s.session(link)
			link.auth.Store(false)
			s.lanMu.Lock()
			if s.lanLink == link {
				s.lanLink = nil
			}
			s.lanMu.Unlock()
			return true
		}
		connected := dial(last)
		if !connected && fast {
			select {
			case host := <-found:
				connected = dial(host)
			case <-ctx.Done():
			}
		}
		if !connected {
			connected = dial(hint)
		}
		if !connected && !fast && ctx.Err() == nil {
			connected = dial(findLANPhone(search, key))
		}
		stopSearch()
		if connected {
			failures = 0
		} else if failures < 5 {
			failures++
		}
		select {
		case <-ctx.Done():
			return
		case <-demand:
			failures = 0
		case <-changed:
			failures = 0
			last = ""
		case <-time.After(lanRetry(failures)):
		}
	}
}
func (s *Server) selectLAN(on bool) error {
	s.mu.Lock()
	if s.identity.Install != "" {
		s.mu.Unlock()
		return errors.New("already paired")
	}
	next := s.identity
	next.LAN = on
	if s.save != nil && !s.save(next) {
		s.mu.Unlock()
		return errors.New("storage")
	}
	s.identity = next
	s.mu.Unlock()
	if on {
		return s.startLAN()
	}
	s.stopLAN()
	return nil
}
