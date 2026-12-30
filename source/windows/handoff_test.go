package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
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

func handoffServer(t *testing.T) *Server {
	s := &Server{uploadRoot: t.TempDir(), uploadAddresses: func() (string, string) { return "127.0.0.1", "" }}
	s.radio.heartbeat(Beacon{Session: "phone", DropVersion: 1, ClipboardVersion: 1, UploadVersion: 1})
	return s
}
func beginTestUpload(t *testing.T, s *Server, name string, data []byte, id string) DropOffer {
	t.Helper()
	digest := sha256.Sum256(data)
	s.mu.Lock()
	r := s.beginUploadLocked(uploadRequest{ID: id, Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(digest[:]), Session: "phone"})
	s.mu.Unlock()
	if r["Status"] != "ready" {
		t.Fatalf("begin: %v", r)
	}
	var o DropOffer
	if json.Unmarshal([]byte(r["Offer"]), &o) != nil {
		t.Fatal("offer")
	}
	return o
}
func TestBluetoothUpload(t *testing.T) {
	s := handoffServer(t)
	data := []byte("hello phone")
	id := strings.Repeat("a", 32)
	o := beginTestUpload(t, s, "CON.txt", data, id)
	if !o.Bluetooth || o.Name != "_CON.txt" {
		t.Fatalf("%+v", o)
	}
	if e := os.WriteFile(filepath.Join(s.uploadRoot, o.Name), []byte("old"), 0600); e != nil {
		t.Fatal(e)
	}
	chunk := uploadChunk{ID: id, Data: base64.StdEncoding.EncodeToString(data)}
	s.mu.Lock()
	bad := s.uploadChunkLocked(uploadChunk{ID: id, Offset: 1, Data: chunk.Data})
	r := s.uploadChunkLocked(chunk)
	dup := s.uploadChunkLocked(chunk)
	result := s.finishBluetoothUploadLocked(id)
	s.mu.Unlock()
	if bad["Status"] == "ok" || r["Offset"] != fmt.Sprint(len(data)) || dup["Offset"] != r["Offset"] || result["Status"] != "ok" {
		t.Fatalf("%v %v %v %v", bad, r, dup, result)
	}
	existing, _ := os.ReadFile(filepath.Join(s.uploadRoot, o.Name))
	actual, e := os.ReadFile(filepath.Join(s.uploadRoot, "_CON (1).txt"))
	if e != nil || !bytes.Equal(actual, data) || string(existing) != "old" {
		t.Fatalf("unsafe publication: %s %s %v", actual, existing, e)
	}
}
func TestUploadIntegrityAndCancellation(t *testing.T) {
	s := handoffServer(t)
	id := strings.Repeat("b", 32)
	beginTestUpload(t, s, "bad.txt", []byte("good"), id)
	s.mu.Lock()
	s.uploadChunkLocked(uploadChunk{ID: id, Data: base64.StdEncoding.EncodeToString([]byte("evil"))})
	r := s.finishBluetoothUploadLocked(id)
	s.mu.Unlock()
	if r["Status"] != "integrity" {
		t.Fatal(r)
	}
	id = strings.Repeat("c", 32)
	beginTestUpload(t, s, "cancel.txt", []byte("a"), id)
	s.mu.Lock()
	s.abortUploadLocked(s.upload, "cancelled")
	s.mu.Unlock()
	files, _ := os.ReadDir(s.uploadRoot)
	if len(files) != 0 {
		t.Fatal("partial or corrupt file was published")
	}
}
func TestTLSUpload(t *testing.T) {
	s := handoffServer(t)
	data := bytes.Repeat([]byte{7}, smallFileLimit+4096)
	id := strings.Repeat("d", 32)
	o := beginTestUpload(t, s, "large.bin", data, id)
	if o.Bluetooth {
		t.Fatal("large file selected Bluetooth")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(st tls.ConnectionState) error {
		p := sha256.Sum256(st.PeerCertificates[0].RawSubjectPublicKeyInfo)
		if hex.EncodeToString(p[:]) != o.Pin {
			return fmt.Errorf("pin")
		}
		return nil
	}}
	dial := func() net.Conn {
		c, e := tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", o.Port), cfg)
		if e != nil {
			t.Fatal(e)
		}
		c.SetDeadline(time.Now().Add(10 * time.Second))
		return c
	}
	// An unauthenticated peer which never completes TLS must not block a real transfer.
	stalled, e := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", o.Port))
	if e != nil {
		t.Fatal(e)
	}
	defer stalled.Close()
	started := time.Now()
	bad := dial()
	bad.Write([]byte(strings.Repeat("0", 64)))
	var ack [1]byte
	if _, e := io.ReadFull(bad, ack[:]); e == nil {
		t.Fatal("wrong token accepted")
	}
	bad.Close()
	c := dial()
	defer c.Close()
	c.Write([]byte(o.Token))
	if _, e := io.ReadFull(c, ack[:]); e != nil || ack[0] != 1 {
		t.Fatalf("token: %v %v", ack, e)
	}
	if time.Since(started) > 3*time.Second {
		t.Fatal("unauthenticated peer blocked transfer")
	}
	if _, e := c.Write(data); e != nil {
		t.Fatal(e)
	}
	if _, e := io.ReadFull(c, ack[:]); e != nil || ack[0] != 1 {
		t.Fatalf("completion: %v %v", ack, e)
	}
	got, e := os.ReadFile(filepath.Join(s.uploadRoot, "large.bin"))
	if e != nil || !bytes.Equal(got, data) {
		t.Fatal("corrupt upload", e)
	}
}
func TestClipboardHandoff(t *testing.T) {
	s := handoffServer(t)
	var got []string
	s.clipboard = func(v string) { got = append(got, v) }
	id := strings.Repeat("e", 32)
	if r := s.receiveClipboard(id, "Привет"); r["Status"] != "ok" {
		t.Fatal(r)
	}
	s.receiveClipboard(id, "Привет")
	if len(got) != 1 || got[0] != "Привет" {
		t.Fatal(got)
	}
	if s.receiveClipboard(strings.Repeat("f", 32), strings.Repeat("x", clipboardLimit+1))["Status"] == "ok" {
		t.Fatal("oversize accepted")
	}
	done := make(chan error, 1)
	go func() { done <- s.sendClipboard(context.Background(), "Текст") }()
	deadline := time.Now().Add(time.Second)
	for {
		s.mu.Lock()
		j := s.drop
		if j != nil {
			if j.offer.Kind != "clipboard" || j.offer.Text != "Текст" {
				t.Fatal(j.offer)
			}
			s.dropHeartbeat(Beacon{Session: "phone", DropVersion: 1, ClipboardVersion: 1, UploadVersion: 1, DropAck: j.offer.ID, DropResult: "ok"})
			s.mu.Unlock()
			break
		}
		s.mu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("no offer")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("no ack")
	}
}

// Exercise the actual reverse direction: PC dials the phone's local listener,
// but PC remains the TLS server and Android remains the pinned TLS client.
func TestReverseTLSUpload(t *testing.T) {
	t.Run("BluetoothWiFi", func(t *testing.T) { testReverseTLSUpload(t, false) })
	t.Run("WiFiOnly", func(t *testing.T) { testReverseTLSUpload(t, true) })
}
func testReverseTLSUpload(t *testing.T, lan bool) {
	// The sandbox only exposes loopback. Inject a transport dialer to
	// emulate the phone's authenticated private endpoint without external traffic.
	ip := net.ParseIP("192.168.245.40")
	l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.ParseIP("127.0.0.1")})
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	l.SetDeadline(time.Now().Add(8 * time.Second))
	s := handoffServer(t)
	if lan {
		s.radio.info.LAN = true
		s.radio.info.LANPeer = ip.String()
	}
	s.uploadDial = func(ctx context.Context, addr, routes string) (net.Conn, error) {
		if addr != net.JoinHostPort(ip.String(), fmt.Sprint(l.Addr().(*net.TCPAddr).Port)) {
			return nil, fmt.Errorf("unexpected address %s", addr)
		}
		return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp4", l.Addr().String())
	}
	data := bytes.Repeat([]byte{9}, smallFileLimit+8192)
	id := strings.Repeat("8", 32)
	o := beginTestUpload(t, s, "reverse.bin", data, id)
	if !o.ReverseUpload || (lan && (!o.ReverseOnly || o.Port != 0)) {
		t.Fatal("reverse not offered")
	}
	s.mu.Lock()
	s.dropHeartbeat(Beacon{Session: "phone", DropVersion: 1, UploadVersion: 1, LAN: lan, LANPeer: ip.String(), ReverseID: id, ReverseIP: ip.String(), ReversePort: l.Addr().(*net.TCPAddr).Port})
	s.mu.Unlock()
	raw, e := l.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(8 * time.Second))
	c := tls.Client(raw, &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(st tls.ConnectionState) error {
		sum := sha256.Sum256(st.PeerCertificates[0].RawSubjectPublicKeyInfo)
		if hex.EncodeToString(sum[:]) != o.Pin {
			return fmt.Errorf("pin mismatch")
		}
		return nil
	}})
	defer c.Close()
	if e = c.Handshake(); e != nil {
		t.Fatal(e)
	}
	if _, e = c.Write([]byte(o.Token)); e != nil {
		t.Fatal(e)
	}
	var ack [1]byte
	if _, e = io.ReadFull(c, ack[:]); e != nil || ack[0] != 1 {
		t.Fatal("token", e, ack)
	}
	if _, e = c.Write(data); e != nil {
		t.Fatal(e)
	}
	if _, e = io.ReadFull(c, ack[:]); e != nil || ack[0] != 1 {
		t.Fatal("final", e, ack)
	}
	got, e := os.ReadFile(filepath.Join(s.uploadRoot, "reverse.bin"))
	if e != nil || !bytes.Equal(got, data) {
		t.Fatal("reverse upload contents", e)
	}
}
func TestReverseUploadRejectsPublicAddress(t *testing.T) {
	if c, e := dialUploadReverse(context.Background(), "203.0.113.1:12345", ""); e == nil {
		c.Close()
		t.Fatal("public destination accepted")
	}
}

// An interrupted upload must leave no partial file and the next offer must
// have its own receiver, token and integrity check.
func TestUploadInterruptedThenNewOffer(t *testing.T) {
	s := handoffServer(t)
	data := bytes.Repeat([]byte{27}, smallFileLimit+53)
	var first string
	for pass, id := range []string{strings.Repeat("8", 32), strings.Repeat("9", 32)} {
		o := beginTestUpload(t, s, "retry.bin", data, id)
		if o.Bluetooth || o.Token == "" || o.Token == first {
			t.Fatal("unexpected offer")
		}
		first = o.Token
		cfg := &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(st tls.ConnectionState) error {
			pin := sha256.Sum256(st.PeerCertificates[0].RawSubjectPublicKeyInfo)
			if hex.EncodeToString(pin[:]) != o.Pin {
				return fmt.Errorf("pin")
			}
			return nil
		}}
		c, e := tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", o.Port), cfg)
		if e != nil {
			t.Fatal(e)
		}
		c.SetDeadline(time.Now().Add(5 * time.Second))
		_, e = c.Write([]byte(o.Token))
		if e != nil {
			t.Fatal(e)
		}
		var ack [1]byte
		if _, e = io.ReadFull(c, ack[:]); e != nil || ack[0] != 1 {
			t.Fatal("token", e)
		}
		if pass == 0 {
			if _, e = c.Write(data[:201337]); e != nil {
				t.Fatal(e)
			}
			c.Close()
			deadline := time.Now().Add(3 * time.Second)
			for {
				s.mu.Lock()
				state := s.uploadStatusLocked(id)["Status"]
				s.mu.Unlock()
				if state == "network" {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal(state)
				}
				time.Sleep(time.Millisecond)
			}
			if entries, e := os.ReadDir(s.uploadRoot); e != nil || len(entries) > 0 {
				t.Fatal("unexpected partial file", entries, e)
			}
		} else {
			if _, e = c.Write(data); e != nil {
				t.Fatal(e)
			}
			if _, e = io.ReadFull(c, ack[:]); e != nil || ack[0] != 1 {
				t.Fatal("save", e)
			}
			c.Close()
			got, e := os.ReadFile(filepath.Join(s.uploadRoot, "retry.bin"))
			if e != nil || !bytes.Equal(got, data) {
				t.Fatal("retry", e)
			}
			if entries, e := os.ReadDir(s.uploadRoot); e != nil || len(entries) != 1 {
				t.Fatal("duplicate", entries, e)
			}
		}
	}
}
