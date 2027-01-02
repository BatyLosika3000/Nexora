package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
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

func TestLANDiscovery(t *testing.T) {
	id := generate()
	k, _ := base64.RawURLEncoding.DecodeString(id.Token)
	nonce := bytes.Repeat([]byte{9}, 16)
	ip := net.ParseIP("192.168.245.90")
	req := reverseDiscoveryRequest(k, nonce)
	if len(req) != 48 || !hmac.Equal(req[16:], lanMAC(k, "Nexora reverse discovery v1 request", nonce, nil)) {
		t.Fatal("request")
	}
	reply := append(bytes.Clone(nonce), lanMAC(k, "Nexora reverse discovery v1 response", nonce, ip.To4())...)
	if !reverseDiscoveryValid(k, nonce, reply, ip) || reverseDiscoveryValid(k, nonce, reply, net.ParseIP("192.168.245.91")) {
		t.Fatal("address auth")
	}
	reply[17] ^= 1
	if reverseDiscoveryValid(k, nonce, reply, ip) {
		t.Fatal("forged response")
	}
	if !physicalLAN("Ethernet", "Realtek", 6) || physicalLAN("vEthernet", "Hyper-V", 6) || physicalLAN("Wi-Fi Direct", "Microsoft", 71) {
		t.Fatal("adapter filter")
	}
	if got := broadcastIP(net.IPNet{IP: ip, Mask: net.CIDRMask(24, 32)}); !got.Equal(net.ParseIP("192.168.245.255")) {
		t.Fatal(got)
	}
}
func TestReverseLANMutualAuth(t *testing.T) {
	id := generate()
	key, _ := base64.RawURLEncoding.DecodeString(id.Token)
	for _, good := range []bool{true, false} {
		pc, phone := net.Pipe()
		go func() {
			defer phone.Close()
			phone.SetDeadline(time.Now().Add(2 * time.Second))
			nonce := bytes.Repeat([]byte{7}, 32)
			phone.Write(nonce)
			b := make([]byte, 64)
			if _, e := io.ReadFull(phone, b); e != nil {
				return
			}
			if !hmac.Equal(b[32:], lanMAC(key, "Nexora reverse PC v1", nonce, b[:32])) {
				return
			}
			proof := lanMAC(key, "Nexora reverse phone v1", nonce, b[:32])
			if !good {
				proof[0] ^= 1
			}
			phone.Write(proof)
		}()
		if reverseLANAuth(pc, key) != good {
			pc.Close()
			t.Fatal("mutual auth", good)
		}
		pc.Close()
	}
}
func TestLANControlAndFiles(t *testing.T) {
	id := generate()
	id.LAN = true
	s := new(Server)
	s.set(id)
	left, right := net.Pipe()
	defer right.Close()
	right.SetDeadline(time.Now().Add(4 * time.Second))
	go func() { defer left.Close(); s.session(&lanChannel{Conn: left}) }()
	g := aead(id)
	ch := make([]byte, 32)
	if _, e := io.ReadFull(right, ch); e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(packet{Radio: &Beacon{Session: "phone", DropVersion: 1, UploadVersion: 1, Chunked: true, DirectEnabled: true, DirectSafe: true, Proximity: true}})
	n := make([]byte, 12)
	n[0] = 1
	f := g.Seal(n, n, b, append([]byte{1}, ch...))
	binary.Write(right, binary.BigEndian, uint32(len(f)))
	right.Write(f)
	var size uint32
	if e := binary.Read(right, binary.BigEndian, &size); e != nil {
		t.Fatal(e)
	}
	out := make([]byte, size)
	if _, e := io.ReadFull(right, out); e != nil {
		t.Fatal(e)
	}
	if _, e := g.Open(nil, out[:12], out[12:], append(append([]byte{2}, ch...), n...)); e != nil {
		t.Fatal("authentication", e)
	}
	radio, online := s.radioInfo()
	if !online || !radio.LAN || radio.Chunked || radio.DirectEnabled || radio.Proximity {
		t.Fatal("network mode not enforced", radio)
	}
	// No Wi-Fi adapter on the PC required: force LAN for every file size.
	for _, size := range []int64{0, 1024, 5 << 30} {
		j, e := s.prepareDropMode(DropOffer{Kind: "file", Size: size, Addresses: "192.168.245.90"}, bytes.NewReader(nil), true, true)
		if e != nil || !j.offer.LANOnly || j.offer.Bluetooth || j.fastWarm {
			t.Fatal("not LAN", e)
		}
		s.finishDrop(j)
	}
	s.uploadRoot = t.TempDir()
	s.uploadAddresses = func() (string, string) { return "192.168.245.90", "" }
	s.mu.Lock()
	r := s.beginUploadLocked(uploadRequest{ID: strings.Repeat("a", 32), Name: "f", SHA256: strings.Repeat("b", 64), Size: 128, Session: "phone"})
	u := s.upload
	if r["Status"] != "ready" || u == nil || !u.drop.offer.LANOnly || u.drop.offer.Bluetooth || !u.drop.offer.ReverseOnly || u.listener != nil || u.drop.offer.Port != 0 {
		s.mu.Unlock()
		t.Fatal("not LAN upload", r)
	}
	s.abortUploadLocked(u, "cancelled")
	s.mu.Unlock()
}

func TestLANReverseDownload(t *testing.T) {
	t.Run("healthy", func(t *testing.T) { testLANReverseDownload(t, false) })
	t.Run("recover_stale", func(t *testing.T) { testLANReverseDownload(t, true) })
}
func testLANReverseDownload(t *testing.T, recoverStale bool) {
	l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	l.SetDeadline(time.Now().Add(5 * time.Second))
	phoneIP := "192.168.245.91"
	s := new(Server)
	s.set(generate())
	b := Beacon{Session: "phone", DropVersion: 1, LAN: true, LANPeer: phoneIP}
	s.dropHeartbeat(b)
	if recoverStale {
		s, _ = staleLAN(t)
	}
	s.lanFileDial = func(ctx context.Context, addr string) (net.Conn, error) {
		if addr != net.JoinHostPort(phoneIP, fmt.Sprint(l.Addr().(*net.TCPAddr).Port)) {
			return nil, fmt.Errorf("wrong peer")
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp4", l.Addr().String())
	}
	// Match the size of the 0.49 MiB diagnostics file.
	data := bytes.Repeat([]byte("NexoraTest"), 51200)
	started := time.Now()
	path := filepath.Join(t.TempDir(), "file.txt")
	if e = os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- s.sendFile(ctx, path, "192.168.245.90", true, func(string) {}) }()
	if recoverStale {
		select {
		case <-s.lanDemand:
		case e := <-result:
			t.Fatal("transfer rejected while offline", e)
		case <-time.After(time.Second):
			t.Fatal("no demand")
		}
	}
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
	t.Logf("file bytes=%d, time to offer %s", len(data), time.Since(started))
	if o.ID == "" || !o.ReverseOnly || o.Port != 0 || o.Bluetooth {
		t.Fatal("not reverse-only", o)
	}
	s.mu.Lock()
	forged := b
	forged.ReverseID = o.ID
	forged.ReverseIP = "192.168.245.92"
	forged.ReversePort = l.Addr().(*net.TCPAddr).Port
	s.dropHeartbeat(forged)
	select {
	case <-s.drop.reverse:
		s.mu.Unlock()
		t.Fatal("wrong reverse peer accepted")
	default:
	}
	b.ReverseID = o.ID
	b.ReverseIP = phoneIP
	b.ReversePort = l.Addr().(*net.TCPAddr).Port
	s.dropHeartbeat(b)
	s.mu.Unlock()
	raw, e := l.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(5 * time.Second))
	c := tls.Client(raw, &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(st tls.ConnectionState) error {
		if fmt.Sprintf("%x", sha256.Sum256(st.PeerCertificates[0].RawSubjectPublicKeyInfo)) != o.Pin {
			return fmt.Errorf("pin")
		}
		return nil
	}})
	defer c.Close()
	if _, e = c.Write([]byte(o.Token)); e != nil {
		t.Fatal(e)
	}
	got, e := io.ReadAll(c)
	if e != nil || !bytes.Equal(got, data) {
		t.Fatal("download", e)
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
	case <-time.After(4 * time.Second):
		t.Fatal("no completion")
	}
	trace := s.diagnostics()
	for _, stage := range []string{"SHA-256", "TLS"} {
		if !strings.Contains(trace, stage) {
			t.Fatal("missing diagnostic stage", stage)
		}
	}
	t.Logf("transfer through local TLS test peer %s", time.Since(started))
}
