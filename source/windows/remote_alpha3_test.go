package main

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRemoteConsentBoundAndConsumed(t *testing.T) {
	id := generate()
	id.Install = "owner"
	now := time.Now()
	prompt := func() remoteConsent {
		return remoteConsent{id: id, mode: "always", nonce: "test", until: now.Add(time.Minute)}
	}
	p := prompt()
	if !p.take("always", "test", id, now) || p.take("always", "test", id, now) {
		t.Fatal("consent replay")
	}
	other := id
	other.Install = "replacement"
	for _, tc := range []struct {
		id          Identity
		mode, nonce string
		at          time.Time
	}{{id, "on", "test", now}, {id, "always", "", now}, {other, "always", "test", now}, {id, "always", "test", now.Add(time.Minute)}} {
		c := prompt()
		if c.take(tc.mode, tc.nonce, tc.id, tc.at) || c.take("always", "test", id, now) {
			t.Fatal("stale consent")
		}
	}
}

type remoteAppSurface struct {
	*remoteFixture
	lastVerb, lastText string
}

func (s *remoteAppSurface) inspect(_ remoteTarget) ([]remoteTarget, error) {
	mk := func(id, name, kind, action, box string) remoteTarget {
		return remoteTarget{remoteRow: remoteRow{ID: id, Name: name, Kind: kind, Actions: action}, box: controlBox(box)}
	}
	return []remoteTarget{
		mk("root", "ChatGPT", "list", "up down", "0,0,10000,10000"),
		mk("model", "Выбрать модель", "button", "press", "4000,300,5500,700"),
		mk("edit", "Поле ввода", "edit", "write insert", "2400,8100,9000,9400"),
		mk("history", "История запросов", "link", "press", "100,3500,1800,4100"),
		mk("send", "Send message", "button", "press", "9000,8100,9600,9400"),
		mk("del", "Delete", "button", "press", "9000,0,9500,200"),
		mk("history", "История запросов", "link", "press", "100,3500,1800,4100")}, nil
}
func (s *remoteAppSurface) control(w, t remoteTarget, verb, text string) error {
	s.lastVerb = verb
	s.lastText = text
	return nil
}
func TestRemoteDocumentControlsAndPicking(t *testing.T) {
	d, base, _ := newTestDesk(t)
	api := &remoteAppSurface{remoteFixture: base}
	d.g.native = api
	d.g.id.RemoteTrust = d.g.id.trustTag()
	d.view = "controls"
	d.window = remoteTarget{path: "ChatGPT.exe", remoteRow: remoteRow{Name: "ChatGPT", ID: "abc"}}
	req := func(op, id, text string) map[string]string {
		return d.handle(remoteRequest{Op: op, ID: id, Text: text, Rev: d.rev})
	}
	resp := decodeRemote(t, d, req("refresh", "", ""))
	if len(resp.Rows) != 6 || resp.Order[0] != "edit" {
		t.Fatal("grouping, ordering or duplicate", resp)
	}
	for mode, id := range map[string]string{"fields": "edit", "history": "history", "model": "model"} {
		req("controlsFilter", "", mode)
		if len(d.live) != 1 || d.live[id].ID != id {
			t.Fatal(mode, d.live)
		}
	}
	req("controlsSearch", "", "ЗаПрОсОв")
	if len(d.live) != 1 || d.live["history"].ID == "" {
		t.Fatal("case insensitive search")
	}
	if req("insert", "edit", "other")["Error"] == "" {
		t.Fatal("hidden field reachable")
	}
	req("controlsFilter", "", "all")
	for _, text := range []string{"\t", "a\n", "a\r", strings.Repeat("x", 1025), ""} {
		if req("insert", "edit", text)["Error"] == "" {
			t.Fatal("accepted invalid field content")
		}
	}
	if e := req("insert", "edit", "Тест 123")["Error"]; e != "" || api.lastVerb != "insert" || api.lastText != "Тест 123" {
		t.Fatal(e)
	}
	if req("press", "del", "")["Error"] != "manual" || req("press", "send", "")["Error"] == "" {
		t.Fatal("dangerous action")
	}
	if req("sendMessage", "send", "")["Error"] != "" || api.lastVerb != "press" {
		t.Fatal("explicit send")
	}
	if req("picture", "", "")["Error"] != "" || req("frame", "", "")["Type"] != "Frame" {
		t.Fatal("capture")
	}
	api.lastVerb = ""
	if d.handle(remoteRequest{Op: "pick", X: 10000, Y: 500, Rev: d.rev})["Error"] != "invalid" {
		t.Fatal("outside")
	}
	out := decodeRemote(t, d, d.handle(remoteRequest{Op: "pick", X: 4100, Y: 500, Rev: d.rev}))
	if d.view != "controls" || out.Order[0] != "model" || d.live["model"].Sub != "uia:target" || api.lastVerb != "" || d.approved {
		t.Fatal("selection dispatched an action", out)
	}
	if req("press", "model", "")["Error"] != "" || api.lastVerb != "press" {
		t.Fatal("explicit selection failed")
	}
	if dangerousRemote("Notebook") || !dangerousRemote("OK") {
		t.Fatal("false positive or missing confirmation")
	}
}
func TestRemotePickerBoxBoundary(t *testing.T) {
	for _, s := range []string{"", "1,0,3", "-1,0,100,100", "10,10,9,100", "1,0,2,10001", "x,1,3,4"} {
		if controlBox(s) != ([4]int{}) {
			t.Fatal(s)
		}
	}
	if controlBox("0,0,10000,10000") != ([4]int{0, 0, 10000, 10000}) {
		t.Fatal("full client")
	}
}
func TestRemoteFrameReasonRecovery(t *testing.T) {
	for _, code := range []string{"capture_sensitive", "capture_tree", "capture_limit", "capture_access"} {
		d, sys, _ := newTestDesk(t)
		api := &captureFixture{remoteFixture: sys, problem: errors.New(code)}
		d.g.native = api
		d.approved = true
		d.view = "picture"
		r := d.handle(remoteRequest{Op: "frame"})
		if r["Recover"] != "controls" || r["Error"] != code || api.stops != 1 || d.approved || d.view != "controls" {
			t.Fatal(code, r)
		}
	}
}
func TestRemoteSearchBeyondFirstPage(t *testing.T) {
	f := &visualFixture{count: 350}
	d := newVisualDesk(t, f)
	d.view = "controls"
	d.handle(remoteRequest{Op: "refresh"})
	out := decodeRemote(t, d, d.handle(remoteRequest{Op: "controlsSearch", Text: "C349", Rev: d.rev}))
	if len(out.Order) != 1 || out.Order[0] != "c349" || len(d.live) != 1 {
		t.Fatal(out.Order)
	}
}
func TestFileFreshRouteDoesNotWaitForBLE(t *testing.T) {
	old := physicalWiFiSource
	defer func() { physicalWiFiSource = old }()
	physicalWiFiSource = func(string) string { return "192.168.3.8" }
	s := new(Server)
	s.radio.heartbeat(Beacon{Session: "phone", PersistentRadio: true, WiFiIPv4Known: true, WiFiIPv4: "192.168.3.7", WakeLinked: true})
	s.wakeReady = true
	s.wakeCh = make(chan struct{}, 1)
	s.radio.last = time.Now().Add(-5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	s.refreshFileRadio(ctx, "192.168.3.8")
	if ctx.Err() != nil || len(s.wakeCh) != 0 {
		t.Fatal("redundant BLE status wait on shared Wi-Fi")
	}
}

type dialDeadlineProbe struct {
	net.Conn
	count int
	until time.Time
}

func (c *dialDeadlineProbe) SetReadDeadline(t time.Time) error { c.count++; c.until = t; return nil }
func TestLANFirstRadioDemandDeadline(t *testing.T) {
	s, _ := staleLAN(t)
	c, peer := net.Pipe()
	defer c.Close()
	defer peer.Close()
	probe := &dialDeadlineProbe{Conn: c}
	l := &lanChannel{Conn: probe}
	s.lanLink = l
	s.mu.Lock()
	s.kickLANLocked()
	s.kickLANLocked()
	s.mu.Unlock()
	if probe.count != 1 || time.Until(probe.until) > 2500*time.Millisecond || !probe.until.After(time.Now()) {
		t.Fatal("initial read not bounded")
	}
	l.markAuthenticated()
	if !l.auth.Load() {
		t.Fatal("failed to restore live lease")
	}
}
func TestRemoteAlpha3Upgrade(t *testing.T) {
	r := releaseFixture("1.4.0-alpha3", []byte("alpha3"))
	r.Prerelease = true
	for from, want := range map[string]string{"1.4.0-alpha2": "1.4.0-alpha3", "1.4.0-alpha1": "1.4.0-alpha3", "1.3.0": "", "1.4.0-alpha3": ""} {
		got, e := chooseRelease([]gitRelease{r}, from)
		if e != nil || got.Version != want {
			t.Fatal(from, e, got.Version)
		}
	}
}
