package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDropLink(t *testing.T) {
	for _, bad := range []string{"file:///secret", "javascript:alert(1)", "https://user:pass@host/", "http://", "https://x/\n"} {
		if validLink(bad) {
			t.Fatalf("accepted %q", bad)
		}
	}
	if !validLink("https://www.youtube.com/watch?v=abc&t=40s") {
		t.Fatal("valid URL")
	}
	s := &Server{}
	s.set(generate())
	if _, e := s.beginDrop(DropOffer{}); e == nil {
		t.Fatal("offline")
	}
	b := Beacon{Session: "phone", DropVersion: 1}
	s.dropHeartbeat(b)
	j, e := s.beginDrop(DropOffer{Kind: "link", URL: "https://example.com/"})
	if e != nil {
		t.Fatal(e)
	}
	if s.dropHeartbeat(Beacon{Session: "other", DropVersion: 1})["Drop"] != "" {
		t.Fatal("leak across session")
	}
	var offer DropOffer
	if e = json.Unmarshal([]byte(s.dropHeartbeat(b)["Drop"]), &offer); e != nil || offer.ID != j.offer.ID {
		t.Fatal("offer", e)
	}
	if _, e = s.beginDrop(DropOffer{}); e == nil {
		t.Fatal("allowed second job")
	}
	b.DropAck = offer.ID
	b.DropResult = "ok"
	if out := s.dropHeartbeat(b); out["DropAcked"] != offer.ID || out["Drop"] != "" {
		t.Fatal("ack", out)
	}
	if <-j.result != "ok" {
		t.Fatal("not confirmed")
	}
	if s.drop != nil {
		t.Fatal("didn't clear")
	}
}
func TestDropFileTLS(t *testing.T) {
	s := &Server{}
	s.set(generate())
	b := Beacon{Session: "phone", DropVersion: 1}
	s.dropHeartbeat(b)
	data := []byte("test document contents")
	path := filepath.Join(t.TempDir(), "example.txt")
	if e := os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	result := make(chan error, 1)
	go func() { result <- s.sendFile(context.Background(), path, "127.0.0.1", false, func(string) {}) }()
	var offer DropOffer
	for i := 0; i < 100; i++ {
		s.mu.Lock()
		out := s.dropHeartbeat(b)
		s.mu.Unlock()
		if out["Drop"] != "" {
			if e := json.Unmarshal([]byte(out["Drop"]), &offer); e != nil {
				t.Fatal(e)
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if offer.ID == "" {
		t.Fatal("no offer")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
		cert, e := x509.ParseCertificate(raw[0])
		if e != nil {
			return e
		}
		if fmt.Sprintf("%x", sha256.Sum256(cert.RawSubjectPublicKeyInfo)) != offer.Pin {
			return fmt.Errorf("pin mismatch")
		}
		return nil
	}}
	dial := func() *tls.Conn {
		c, e := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", fmt.Sprintf("127.0.0.1:%d", offer.Port), cfg)
		if e != nil {
			t.Fatal(e)
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		return c
	}
	bad := dial()
	bad.Write(make([]byte, 64))
	if x, _ := io.ReadAll(bad); len(x) != 0 {
		t.Fatal("untrusted client received data")
	}
	bad.Close()
	c := dial()
	c.Write([]byte(offer.Token))
	x, e := io.ReadAll(c)
	c.Close()
	if e != nil || string(x) != string(data) {
		t.Fatal("file", e, string(x))
	}
	if offer.SHA256 != fmt.Sprintf("%x", sha256.Sum256(x)) || offer.Size != int64(len(x)) {
		t.Fatal("integrity")
	}
	select {
	case <-result:
		t.Fatal("reported success before phone confirmation")
	default:
	}
	b.DropAck = offer.ID
	b.DropResult = "ok"
	s.mu.Lock()
	s.dropHeartbeat(b)
	s.mu.Unlock()
	select {
	case e := <-result:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("transfer didn't complete")
	}
}
func TestBluetoothFileFallback(t *testing.T) {
	for _, size := range []int{60001, 90001} {
		s := &Server{}
		s.set(generate())
		b := Beacon{Session: "phone", DropVersion: 1, Chunked: true}
		s.dropHeartbeat(b)
		data := bytes.Repeat([]byte{0xab}, size)
		path := filepath.Join(t.TempDir(), "example.bin")
		if e := os.WriteFile(path, data, 0600); e != nil {
			t.Fatal(e)
		}
		result := make(chan error, 1)
		go func() { result <- s.sendFile(context.Background(), path, "", true, func(string) {}) }()
		var o DropOffer
		for i := 0; i < 700; i++ {
			s.mu.Lock()
			out := s.dropHeartbeat(b)
			s.mu.Unlock()
			if json.Unmarshal([]byte(out["Drop"]), &o) == nil && o.Bluetooth {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !o.Bluetooth {
			t.Fatal("no fallback")
		}
		fetch := func(id, session string, pos int64) map[string]string {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.process(packet{Fetch: id, FetchSession: session, Offset: pos})
		}
		for _, q := range []map[string]string{fetch("wrong", b.Session, 0), fetch(o.ID, "other", 0), fetch(o.ID, b.Session, -1), fetch(o.ID, b.Session, o.Size)} {
			if q["Bytes"] != "" {
				t.Fatal("unbound read")
			}
		}
		var got []byte
		for len(got) < size {
			pos := int64(len(got))
			r := fetch(o.ID, b.Session, pos)
			encoded, _ := json.Marshal(r)
			if len(encoded)+28 > 32768 || r["ID"] != o.ID {
				t.Fatal("frame")
			}
			if fetch(o.ID, b.Session, pos)["Bytes"] != r["Bytes"] {
				t.Fatal("retry")
			}
			chunk, e := base64.StdEncoding.DecodeString(r["Bytes"])
			if e != nil || len(chunk) == 0 {
				t.Fatal("data")
			}
			got = append(got, chunk...)
		}
		if !bytes.Equal(got, data) {
			t.Fatal("corrupt")
		}
		b.DropAck = o.ID
		b.DropResult = "ok"
		s.mu.Lock()
		s.dropHeartbeat(b)
		s.mu.Unlock()
		if e := <-result; e != nil {
			t.Fatal(e)
		}
		if fetch(o.ID, b.Session, 0)["Bytes"] != "" {
			t.Fatal("stale")
		}
	}
}

func TestReverseLANAndCancel(t *testing.T) {
	ips, _ := net.InterfaceAddrs()
	var ip net.IP
	for _, a := range ips {
		v, _, _ := net.ParseCIDR(a.String())
		if v.To4() != nil && v.IsPrivate() {
			ip = v
			break
		}
	}
	if ip == nil {
		ip = net.IPv4(127, 0, 0, 1)
	}
	l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: ip})
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	s := &Server{}
	s.set(generate())
	b := Beacon{Session: "phone", DropVersion: 1, Chunked: true}
	s.dropHeartbeat(b)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path := filepath.Join(t.TempDir(), "small.txt")
	data := bytes.Repeat([]byte{0x61}, 1048577)
	os.WriteFile(path, data, 0600)
	result := make(chan error, 1)
	go func() { result <- s.sendFile(ctx, path, ip.String(), true, func(string) {}) }()
	var o DropOffer
	for i := 0; i < 200; i++ {
		s.mu.Lock()
		out := s.dropHeartbeat(b)
		s.mu.Unlock()
		if json.Unmarshal([]byte(out["Drop"]), &o) == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if o.ID == "" || o.Bluetooth || !o.Confirm {
		t.Fatal("missing WiFi offer")
	}
	b.ReverseID = o.ID
	b.ReverseIP = ip.String()
	b.ReversePort = l.Addr().(*net.TCPAddr).Port
	s.mu.Lock()
	if ip.IsLoopback() {
		b.ReverseIP = "192.168.10.5"
		// Exercise private address validation separately, then inject local test endpoint.
		check := &Server{}
		check.set(generate())
		check.dropHeartbeat(b)
		testJob, _ := check.beginDrop(DropOffer{Kind: "file"})
		b.ReverseID = testJob.offer.ID
		check.dropHeartbeat(b)
		select {
		case <-testJob.reverse:
		default:
			t.Fatal("endpoint rejected")
		}
		s.drop.reverse <- l.Addr().String()
	} else {
		s.dropHeartbeat(b)
	}
	s.mu.Unlock()
	l.SetDeadline(time.Now().Add(4 * time.Second))
	raw, e := l.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(4 * time.Second))
	c := tls.Client(raw, &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
		if fmt.Sprintf("%x", sha256.Sum256(cs.PeerCertificates[0].RawSubjectPublicKeyInfo)) != o.Pin {
			return fmt.Errorf("pin")
		}
		return nil
	}})
	if _, e = c.Write([]byte(o.Token)); e != nil {
		t.Fatal(e)
	}
	got, e := io.ReadAll(c)
	if e != nil || !bytes.Equal(got, data) {
		t.Fatal(e, string(got))
	}
	cancel()
	select {
	case e := <-result:
		if e != context.Canceled {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancel stuck")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.process(packet{Commit: o.ID})["ID"] != "cancelled" || s.dropHeartbeat(b)["Drop"] != "" {
		t.Fatal("late publication")
	}
}
func TestAbortBluetooth(t *testing.T) {
	s := &Server{}
	s.set(generate())
	b := Beacon{Session: "phone", DropVersion: 1, Chunked: true}
	s.dropHeartbeat(b)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path := filepath.Join(t.TempDir(), "file")
	os.WriteFile(path, make([]byte, 60000), 0600)
	result := make(chan error, 1)
	go func() { result <- s.sendFile(ctx, path, "", true, func(string) {}) }()
	var o DropOffer
	for i := 0; i < 200; i++ {
		s.mu.Lock()
		out := s.dropHeartbeat(b)
		s.mu.Unlock()
		if json.Unmarshal([]byte(out["Drop"]), &o) == nil && o.Bluetooth {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	q := packet{Fetch: o.ID, FetchSession: b.Session}
	s.mu.Lock()
	r := s.process(q)
	s.mu.Unlock()
	if r["Bytes"] == "" {
		t.Fatal("no data")
	}
	cancel()
	if <-result != context.Canceled {
		t.Fatal("cancel")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.process(q)["Bytes"] != "" {
		t.Fatal("late read")
	}
}
func TestOneMiBBoundary(t *testing.T) {
	for _, test := range []struct {
		size          int64
		enabled, want bool
	}{{1048575, true, true}, {1048576, true, true}, {1048577, true, false}, {1048576, false, false}} {
		s := &Server{}
		s.set(generate())
		b := Beacon{Session: "phone", DropVersion: 1, Chunked: true}
		s.dropHeartbeat(b)
		j, e := s.prepareDrop(DropOffer{Kind: "file", Size: test.size, Addresses: "192.168.1.42"}, bytes.NewReader(nil), test.enabled)
		if e != nil || j.offer.Bluetooth != test.want {
			t.Fatal(test, e)
		}
		t.Log(test.size, test.enabled, j.offer.Bluetooth)
	}
}

// A receiver that resets the TCP stream after a few bytes must be able to
// reconnect to the same authenticated file offer; no success before SHA/ACK.
func TestRetryAfterBrokenWiFi(t *testing.T) {
	s := &Server{}
	s.set(generate())
	b := Beacon{Session: "phone", DropVersion: 1}
	s.dropHeartbeat(b)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	data := bytes.Repeat([]byte{0x71}, 64<<20)
	path := filepath.Join(t.TempDir(), "retry.bin")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { result <- s.sendFile(ctx, path, "127.0.0.1", false, func(string) {}) }()
	var o DropOffer
	for i := 0; i < 200; i++ {
		s.mu.Lock()
		out := s.dropHeartbeat(b)
		s.mu.Unlock()
		if json.Unmarshal([]byte(out["Drop"]), &o) == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if o.ID == "" {
		t.Fatal("no offer")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
		if fmt.Sprintf("%x", sha256.Sum256(cs.PeerCertificates[0].RawSubjectPublicKeyInfo)) != o.Pin {
			return fmt.Errorf("pin")
		}
		return nil
	}}
	dial := func() *tls.Conn {
		raw, e := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", o.Port), 3*time.Second)
		if e != nil {
			t.Fatal(e)
		}
		c := tls.Client(raw, cfg)
		c.SetDeadline(time.Now().Add(5 * time.Second))
		if _, e = c.Write([]byte(o.Token)); e != nil {
			t.Fatal(e)
		}
		return c
	}
	c := dial()
	if _, e := io.ReadFull(c, make([]byte, 1024)); e != nil {
		t.Fatal(e)
	}
	raw := c.NetConn().(*net.TCPConn)
	raw.SetLinger(0)
	raw.Close()
	until := time.Now().Add(3 * time.Second)
	for !strings.Contains(s.diagnostics(), "Один повтор") && time.Now().Before(until) {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(s.diagnostics(), "Один повтор") {
		t.Fatal(s.diagnostics())
	}
	c = dial()
	got, e := io.ReadAll(c)
	c.Close()
	if e != nil || !bytes.Equal(got, data) {
		t.Fatal("retry failed", len(got), e)
	}
	select {
	case e := <-result:
		t.Fatal("completed without ACK", e)
	default:
	}
	b.DropAck = o.ID
	b.DropResult = "ok"
	s.mu.Lock()
	s.dropHeartbeat(b)
	s.mu.Unlock()
	select {
	case e := <-result:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no result")
	}
}

func TestLargeSource(t *testing.T) {
	if filePercent(1<<61, 1<<62) != 50 || filePercent(1<<62-1, 1<<62) != 99 {
		t.Fatal("overflow")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := hashSource(ctx, bytes.NewReader(nil), 1<<33, func(string) {}); err != context.Canceled {
		t.Fatal(err)
	}
}
