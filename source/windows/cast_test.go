package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTLSOffer(t *testing.T) {
	v, f, offer, e := newVideoListener()
	if e != nil {
		t.Fatal(e)
	}
	defer v.Close()
	defer f.Close()
	p := strings.Split(offer, "|")
	if len(p) != 4 {
		t.Fatal("offer")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := make(chan net.Conn, 1)
	go acceptVideo(ctx, v, offer, ch)
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(s tls.ConnectionState) error {
		pin := sha256.Sum256(s.PeerCertificates[0].RawSubjectPublicKeyInfo)
		if hex.EncodeToString(pin[:]) != p[1] {
			return fmt.Errorf("pin")
		}
		return nil
	}}
	dial := func(token string) net.Conn {
		c, e := tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%s", p[3]), cfg)
		if e != nil {
			t.Fatal(e)
		}
		c.SetDeadline(time.Now().Add(4 * time.Second))
		c.Write([]byte(token))
		return c
	}
	bad := dial(strings.Repeat("x", 64))
	var one [1]byte
	if _, e := bad.Read(one[:]); e == nil {
		t.Fatal("bad token accepted")
	}
	bad.Close()
	good := dial(p[2])
	defer good.Close()
	if _, e := io.ReadFull(good, one[:]); e != nil || one[0] != 1 {
		t.Fatal("auth", e)
	}
	select {
	case c := <-ch:
		c.Close()
	case <-time.After(4 * time.Second):
		t.Fatal("timeout")
	}
}
func TestInputProtocol(t *testing.T) {
	b := inputBytes(inputEvent{Kind: "touch", Action: 0, X: 10, Y: 20, W: 720, H: 1600})
	if len(b) != 32 || b[0] != 2 || binary.BigEndian.Uint32(b[10:]) != 10 || binary.BigEndian.Uint16(b[18:]) != 720 {
		t.Fatalf("touch %x", b)
	}
	if len(inputBytes(inputEvent{Kind: "key", Code: 4})) != 28 || inputBytes(inputEvent{Kind: "key", Code: 26}) != nil {
		t.Fatal("key")
	}
	if len(inputBytes(inputEvent{Kind: "scroll", X: 10, Y: 10, W: 100, H: 100, Scroll: 1})) != 21 {
		t.Fatal("scroll")
	}
	if v := inputBytes(inputEvent{Kind: "text", Text: "Привет"}); len(v) != 14+len("Привет") || v[0] != 9 {
		t.Fatal("text")
	}
	if inputBytes(inputEvent{Kind: "touch", W: 20, H: 20, X: 99}) != nil {
		t.Fatal("bounds")
	}
}
func TestTransfer(t *testing.T) {
	b, e := newFileBox("token")
	if e != nil {
		t.Fatal(e)
	}
	defer b.close()
	req := func(method, path, data, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		b.phone(w, r)
		return w
	}
	w := httptest.NewRecorder()
	b.browser(w, httptest.NewRequest("POST", "/upload?name=..%2Fnote.txt", strings.NewReader("hello")), "upload")
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	if req("GET", "/receive", "", "bad").Code != 403 {
		t.Fatal("unauth")
	}
	got := req("GET", "/receive", "", "token")
	if got.Body.String() != "hello" || got.Code != 200 {
		t.Fatal(got.Code)
	}
	id := got.Header().Get("X-File-ID")
	if req("POST", "/ack?id="+id, "", "token").Code != 204 || req("GET", "/receive", "", "token").Code != 204 {
		t.Fatal("ack")
	}
	if req("POST", "/send?name=hello.txt", "back", "token").Code != 200 {
		t.Fatal("reverse")
	}
	w = httptest.NewRecorder()
	b.browser(w, httptest.NewRequest("GET", "/download?id="+b.incoming[0].ID, nil), "download")
	if w.Body.String() != "back" || w.Code != 200 {
		t.Fatal("reverse download")
	}
}
func TestViewerHTTP(t *testing.T) {
	local, remote := net.Pipe()
	defer local.Close()
	defer remote.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	urls := make(chan string, 1)
	go func() { remote.Write([]byte("h264")); io.Copy(io.Discard, remote) }()
	done := make(chan error, 1)
	go func() {
		done <- display(ctx, local, nil, func(string) {}, func(url string) bool { urls <- url; return true })
	}()
	var url string
	select {
	case url = <-urls:
	case <-time.After(time.Second * 4):
		t.Fatal("viewer launch")
	}
	r, e := http.Get(url)
	if e != nil {
		t.Fatal(e)
	}
	data, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != 200 || !strings.Contains(string(data), "VideoDecoder") {
		t.Fatal("viewer")
	}
	r, e = http.Get(strings.Split(url, "/")[0] + "//" + strings.Split(url, "/")[2] + "/wrong")
	if e != nil || r.StatusCode != 404 {
		t.Fatal("wrong token", e)
	}
	r.Body.Close()
	r, e = http.Post(url+"stop", "application/json", strings.NewReader("{}"))
	if e != nil {
		t.Fatal(e)
	}
	r.Body.Close()
	select {
	case <-done:
	case <-time.After(time.Second * 4):
		t.Fatal("stop")
	}
}
func TestArchiveCleanName(t *testing.T) {
	if n := fileName("..\\..\\sample.txt"); n != "sample.txt" {
		t.Fatal(n)
	}
	_ = os.Getenv("HOME")
}
