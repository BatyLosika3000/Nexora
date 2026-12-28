package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestIssuer(t *testing.T) {
	var c *tls.Config
	l, r, _, e := makeListeners(&c)
	if e != nil {
		t.Fatal(e)
	}
	l.Close()
	r.Close()
	x, e := x509.ParseCertificate(c.Certificates[0].Certificate[0])
	if e != nil || x.Issuer.CommonName == "" || x.Subject.CommonName == "" {
		t.Fatal("missing certificate identity", e)
	}
}
func TestJavaWifi(t *testing.T) {
	for _, mb := range []int{2, 40} {
		t.Run(fmt.Sprintf("%dMiB", mb), func(t *testing.T) { probeJava(t, mb<<20) })
	}
}
func probeJava(t *testing.T, size int) {
	cp := os.Getenv("PB_PROBE")
	if cp == "" {
		t.Skip("compile tests/WifiProbe.java with Java 17+ and set PB_PROBE to the class directory")
	}
	s := &Server{}
	s.set(generate())
	b := Beacon{Session: "phone", DropVersion: 1, Chunked: true}
	s.dropHeartbeat(b)
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "probe.bin")
	if e := os.WriteFile(path, bytes.Repeat([]byte{1, 2, 3, 4}, size/4), 0600); e != nil {
		t.Fatal(e)
	}
	result := make(chan error, 1)
	go func() { result <- s.sendRoutedFile(ctx, path, "127.0.0.1", "", true, false, func(string) {}) }()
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
	if o.ID == "" || o.Bluetooth {
		t.Fatal("no offer")
	}
	cmd := exec.CommandContext(ctx, "java", "-cp", cp, "WifiProbe")
	cmd.Stdin = bytes.NewBufferString(fmt.Sprintf("%s\n%s\n%s\n%d\n%d\n", o.Pin, o.Token, o.SHA256, o.Port, size))
	data, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatal(e, string(data))
	}
	t.Log(string(data))
	s.mu.Lock()
	b.DropAck = o.ID
	b.DropResult = "ok"
	s.dropHeartbeat(b)
	s.mu.Unlock()
	if e = <-result; e != nil {
		t.Fatal(e)
	}
}
