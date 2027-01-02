package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type remoteFixture struct {
	locked     atomic.Bool
	permit     bool
	pressed    bool
	folderPath string
	actions    int
}

func (f *remoteFixture) unlocked() bool                       { return !f.locked.Load() }
func (f *remoteFixture) confirm(context.Context, string) bool { return f.permit }
func (f *remoteFixture) watch(context.Context, func())        {}
func (f *remoteFixture) home() ([]remoteTarget, error) {
	return []remoteTarget{{remoteRow: remoteRow{ID: "A", Name: "Редактор", Kind: "window", Actions: "inspect close min"}, path: "internal-key"}}, nil
}
func (f *remoteFixture) windows(t remoteTarget, op, arg string) error { f.actions++; return nil }
func (f *remoteFixture) inspect(t remoteTarget) ([]remoteTarget, error) {
	label := "Пуск"
	if f.pressed {
		label = "Готово"
	}
	return []remoteTarget{{remoteRow: remoteRow{ID: "run", Name: label, Kind: "button", Actions: "press"}}, {remoteRow: remoteRow{ID: "input", Name: "Field", Kind: "edit", Actions: "write"}}, {remoteRow: remoteRow{ID: "inactive", Name: "N/A", Kind: "button", Actions: "press", Off: true}}}, nil
}
func (f *remoteFixture) control(w, t remoteTarget, op, arg string) error {
	if t.ID != "run" || op != "press" {
		return errDenied
	}
	f.pressed = true
	return nil
}
func (f *remoteFixture) picture(remoteTarget, int, int, bool) ([]byte, error) {
	return []byte("frame"), nil
}
func (f *remoteFixture) icon(remoteTarget) []byte   { return []byte("icon") }
func (f *remoteFixture) roots() []string            { return []string{f.folderPath} }
func (f *remoteFixture) folder(remoteTarget) string { return f.folderPath }
func (f *remoteFixture) localPath(p string) bool {
	v, e := filepath.EvalSymlinks(p)
	return e == nil && v == filepath.Clean(p)
}
func (f *remoteFixture) open(string) error                                { f.actions++; return nil }
func (f *remoteFixture) media(string) error                               { f.actions++; return nil }
func (f *remoteFixture) track() string                                    { return "song" }
func (f *remoteFixture) source(string) string                             { return "" }
func (f *remoteFixture) send(context.Context, string, func(string)) error { return nil }

func newTestDesk(t *testing.T) (*remoteDesk, *remoteFixture, *Server) {
	t.Helper()
	sys := &remoteFixture{folderPath: t.TempDir()}
	s := new(Server)
	id := generate()
	id.Install = "test-install"
	s.set(id)
	if !s.startRemote(id, sys) {
		t.Fatal("enable")
	}
	t.Cleanup(s.stopRemote)
	g := s.remote.Load()
	return &remoteDesk{ctx: g.ctx, g: g, view: "home", icons: map[string]remoteTarget{}}, sys, s
}
func decodeRemote(t *testing.T, d *remoteDesk, res map[string]string) remoteDelta {
	t.Helper()
	var raw string
	for {
		if res["Error"] != "" || len(res["Data"]) > 24000 {
			t.Fatal(res)
		}
		raw += res["Data"]
		if res["More"] == "" {
			break
		}
		res = d.handle(remoteRequest{Op: "part"})
	}
	b, e := base64.StdEncoding.DecodeString(raw)
	if e != nil {
		t.Fatal(e)
	}
	z, e := gzip.NewReader(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	var delta remoteDelta
	if json.NewDecoder(z).Decode(&delta) != nil {
		t.Fatal("delta")
	}
	return delta
}
func TestRemoteConsentAndRevocation(t *testing.T) {
	d, sys, s := newTestDesk(t)
	g := d.g
	id := s.identity
	for _, req := range []remoteRequest{{Op: "join", IP: "8.8.8.8", Port: 47000}, {Op: "join", IP: "127.0.0.1", Port: 45000}, {Op: "join", IP: "192.168.9.9", Port: 80}, {Op: "join", IP: "192.168.9.9", Port: 40501}, {Op: "shell"}} {
		if g.handshake(id, id.Install, "", req)["Error"] == "" {
			t.Fatal(req)
		}
	}
	for _, who := range []string{"", "wrong"} {
		if g.handshake(id, who, "", remoteRequest{Op: "play"})["Error"] != "denied" {
			t.Fatal(who)
		}
	}
	if g.handshake(id, id.Install, "", remoteRequest{Op: "vol+"})["OK"] != "1" || sys.actions != 1 {
		t.Fatal("BT media")
	}
	a := decodeRemote(t, d, d.handle(remoteRequest{Op: "home"}))
	if a.Rev != 1 || !a.Full || len(a.Rows) != 1 {
		t.Fatal(a)
	}
	if d.handle(remoteRequest{Op: "close", ID: "A", Rev: 1})["Error"] != "declined" || sys.actions != 1 {
		t.Fatal("close without PC approval")
	}
	if d.handle(remoteRequest{Op: "min", ID: "bad", Rev: 1})["Error"] != "stale" {
		t.Fatal("invented id")
	}
	if d.handle(remoteRequest{Op: "picture", Rev: 1})["Error"] == "" {
		t.Fatal("image without selection")
	}
	sys.locked.Store(true)
	if d.handle(remoteRequest{Op: "home"}) != nil || g.ctx.Err() == nil {
		t.Fatal("lock")
	}
	sys.locked.Store(false)
	if g.handshake(id, id.Install, "", remoteRequest{Op: "vol+"})["Error"] != "denied" {
		t.Fatal("revived")
	}
	s.stopRemote()
	if !s.startRemote(id, sys) {
		t.Fatal("re-enable")
	}
	old := s.remote.Load()
	s.set(generate())
	if old.ctx.Err() == nil || s.remote.Load() != nil {
		t.Fatal("changed pairing")
	}
}
func TestRemoteDeltaBoundaries(t *testing.T) {
	d, _, _ := newTestDesk(t)
	var rows []remoteTarget
	for i := 0; i < 190; i++ {
		var title string
		for j := 0; j < 6; j++ {
			title += remoteID(fmt.Sprint(i, j))
		}
		rows = append(rows, remoteTarget{remoteRow: remoteRow{ID: fmt.Sprint(i), Name: title, Kind: "label", Sub: title[0:100]}})
	}
	res := d.diff(rows, 0)
	if res["More"] == "" {
		t.Fatal("expected split")
	}
	a := decodeRemote(t, d, res)
	if len(a.Rows) != 190 {
		t.Fatal(len(a.Rows))
	}
	same := d.diff(rows, 1)
	if same["Same"] != "1" || same["Data"] != "" {
		t.Fatal("repeated snapshot")
	}
	rows[12].Name = "changed"
	b := decodeRemote(t, d, d.diff(rows, 1))
	if b.Full || len(b.Rows) != 1 || len(b.Order) > 0 {
		t.Fatal(b)
	}
	c := decodeRemote(t, d, d.diff(rows[1:], 2))
	if len(c.Remove) != 1 || len(c.Rows) > 0 || len(c.Order) != 189 {
		t.Fatal(c)
	}
	if !decodeRemote(t, d, d.diff(rows, 0)).Full {
		t.Fatal("lost revision must resync")
	}
}
func TestRemoteControls(t *testing.T) {
	d, sys, _ := newTestDesk(t)
	d.handle(remoteRequest{Op: "home"})
	d.handle(remoteRequest{Op: "inspect", Rev: 1, ID: "A"})
	for _, q := range []remoteRequest{{Op: "press", ID: "inactive", Rev: 2}, {Op: "press", ID: "run", Rev: 1}, {Op: "write", ID: "input", Rev: 2, Text: "text"}, {Op: "press", ID: "input", Rev: 2}, {Op: "picture", Rev: 2}} {
		if d.handle(q)["Error"] == "" {
			t.Fatal(q)
		}
	}
	if sys.pressed {
		t.Fatal("side effect")
	}
	sys.permit = true
	d.handle(remoteRequest{Op: "picture", Rev: 2})
	if d.handle(remoteRequest{Op: "frame", Rev: 3})["Type"] != "Frame" {
		t.Fatal("picture")
	}
	if d.handle(remoteRequest{Op: "frame", Rev: 3})["Same"] != "1" {
		t.Fatal("duplicate frame sent")
	}
	d.handle(remoteRequest{Op: "home", Rev: 3})
	if d.handle(remoteRequest{Op: "tap", Rev: 4})["Error"] == "" {
		t.Fatal("late tap")
	}
}
func TestRemoteExplorer(t *testing.T) {
	d, sys, _ := newTestDesk(t)
	root := sys.folderPath
	for name, value := range map[string]string{"small.txt": "A", "big.pdf": "test document", "Password.txt": "ignored", ".env": "ignored", "data.p12": "ignored", "danger.exe": "ignored"} {
		if e := os.WriteFile(filepath.Join(root, name), []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	os.Mkdir(filepath.Join(root, "folder"), 0700)
	os.Symlink(filepath.Dir(root), filepath.Join(root, "escape"))
	call := func(op, id, txt string) map[string]string {
		return d.handle(remoteRequest{Rev: d.rev, Op: op, ID: id, Text: txt})
	}
	find := func(name string) string {
		for _, v := range d.live {
			if v.Name == name {
				return v.ID
			}
		}
		t.Fatal("missing", name)
		return ""
	}
	a := decodeRemote(t, d, call("files", "", ""))
	if len(a.Rows) != 1 {
		t.Fatal(a)
	}
	if call("enter", a.Rows[0].ID, "")["Error"] != "declined" {
		t.Fatal("access without approval")
	}
	sys.permit = true
	call("enter", a.Rows[0].ID, "")
	if len(d.live) != 3 {
		t.Fatal("unexpected listing", d.live)
	}
	call("sort", "", "size")
	if d.old.Order[1] != find("big.pdf") {
		t.Fatal("size sort")
	}
	call("filter", "", "SMALL")
	if len(d.live) != 1 {
		t.Fatal("search")
	}
	call("filter", "", "")
	if call("mkdir", "", "../bad")["Error"] != "invalid" {
		t.Fatal("traversal")
	}
	call("copy", find("big.pdf"), "")
	call("enter", find("folder"), "")
	call("paste", "", "")
	wait := func() {
		limit := time.Now().Add(2 * time.Second)
		for d.g.sending.Load() && time.Now().Before(limit) {
			time.Sleep(time.Millisecond)
		}
		if d.g.sending.Load() {
			t.Fatal("file operation hung")
		}
	}
	wait()
	dest := filepath.Join(root, "folder", "big.pdf")
	data, e := os.ReadFile(dest)
	if e != nil || string(data) != "test document" {
		t.Fatal("copy", e)
	}
	call("parent", "", "")
	call("move", find("small.txt"), "")
	call("enter", find("folder"), "")
	call("paste", "", "")
	wait()
	if _, e = os.Stat(filepath.Join(root, "small.txt")); !os.IsNotExist(e) {
		t.Fatal("move source")
	}
	if data, e = os.ReadFile(filepath.Join(root, "folder", "small.txt")); e != nil || string(data) != "A" {
		t.Fatal("moved content")
	}
	if copyRemoteFile(d.ctx, filepath.Join(root, "big.pdf"), dest, true, sys.localPath) == nil {
		t.Fatal("overwrite")
	}
	ctx, cancel := context.WithCancel(d.ctx)
	cancel()
	if copyRemoteFile(ctx, dest, filepath.Join(root, "other"), true, sys.localPath) == nil {
		t.Fatal("cancel")
	}
	if data, e = os.ReadFile(dest); e != nil || string(data) != "test document" {
		t.Fatal("lost content")
	}
}
func TestRemoteBrowserPolicy(t *testing.T) {
	for _, s := range []string{"file:///C:/Windows", "https://name:pass@example.com", "javascript:alert(1)", "data:text/html,test", "chrome://extensions", "http://host\\@bad", ""} {
		if _, e := remoteAddress(s); e == nil {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"пример поиска", "example.com", "https://example.com/a"} {
		if result, e := remoteAddress(s); e != nil || !strings.HasPrefix(result, "https://") {
			t.Fatal(s)
		}
	}
}
func TestRemoteJavaRoundTrip(t *testing.T) {
	cp := os.Getenv("NEXORA_JAVA_CP")
	if cp == "" {
		t.Skip("Java peer required")
	}
	d, _, _ := newTestDesk(t)
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithTimeout(d.ctx, 12*time.Second)
		a, b := net.Pipe()
		key := generate()
		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, "java", "-cp", cp, "local.phonebridge.RemoteProbe", key.Token)
		cmd.Stderr = &stderr
		stdin, _ := cmd.StdinPipe()
		stdout, _ := cmd.StdoutPipe()
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		go func() { io.Copy(stdin, b); stdin.Close() }()
		go func() { io.Copy(b, stdout); b.Close() }()
		done := make(chan struct{})
		go func() { defer close(done); d.g.serve(ctx, a, key); a.Close() }()
		err := cmd.Wait()
		cancel()
		a.Close()
		<-done
		if err != nil {
			t.Fatal(err, stderr.String())
		}
		d.g.native.(*remoteFixture).pressed = false
	}
}

func TestRemoteReleaseChannel(t *testing.T) {
	pre := releaseFixture("1.4.0-alpha1", []byte("alpha1"))
	pre.Prerelease = true
	next := releaseFixture("1.4.0-alpha2", []byte("alpha2"))
	next.Prerelease = true
	stable := releaseFixture("1.4.0", []byte("release"))
	for _, c := range []struct {
		from, want string
		release    gitRelease
	}{
		{"1.3.0", "", pre}, {"1.4.0-alpha1", "", pre}, {"1.4.0-alpha1", "1.4.0-alpha2", next}, {"1.4.0-alpha1", "1.4.0", stable},
	} {
		got, e := chooseRelease([]gitRelease{c.release}, c.from)
		if e != nil || got.Version != c.want {
			t.Fatal(c.from, got, e)
		}
	}
}
func TestRemoteBrowserSession(t *testing.T) {
	d, _, s := newTestDesk(t)
	a, b := net.Pipe()
	defer b.Close()
	b.SetDeadline(time.Now().Add(4 * time.Second))
	exited := make(chan struct{})
	go func() { defer close(exited); defer a.Close(); d.g.extension(a) }()
	msg, e := readBrowser(b)
	if e != nil || !msg.OK || msg.Kind != "ready" {
		t.Fatal(e, msg)
	}
	raw, _ := json.Marshal([]remoteTab{{Tab: 18, Title: "A", Host: "example.org", Active: true}, {Tab: 66, Title: "Bad", Host: "example.org/secret"}})
	payload := json.RawMessage(raw)
	if e = writeBrowser(b, browserMessage{Kind: "tabs", Payload: &payload}); e != nil {
		t.Fatal(e)
	}
	select {
	case <-d.g.dirty:
	case <-time.After(2 * time.Second):
		t.Fatal("tabs update timeout")
	}
	delta := decodeRemote(t, d, d.handle(remoteRequest{Op: "browser"}))
	if len(delta.Rows) != 1 || !delta.Rows[0].Active || delta.Rows[0].Sub != "example.org" {
		t.Fatal(delta)
	}
	q := remoteRequest{Op: "tabclose", Rev: delta.Rev, ID: delta.Rows[0].ID}
	if d.handle(q)["Error"] != "declined" {
		t.Fatal("unconfirmed close")
	}
	q.Op = "reload"
	response := make(chan map[string]string, 1)
	go func() { response <- d.handle(q) }()
	msg, e = readBrowser(b)
	if e != nil || msg.Kind != "remote" || msg.Ticket == "" || msg.Payload == nil || !bytes.Contains(*msg.Payload, []byte("\"tab\":18")) || !bytes.Contains(*msg.Payload, []byte("\"op\":\"reload\"")) {
		t.Fatal(e, msg)
	}
	if e = writeBrowser(b, browserMessage{Kind: "reply", Ticket: msg.Ticket, OK: true}); e != nil {
		t.Fatal(e)
	}
	if r := <-response; r["Same"] != "1" {
		t.Fatal(r)
	}
	s.stopRemote()
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Fatal("extension not closed on revoke")
	}
	if d.g.tabs.Load() != nil || d.handle(q) != nil {
		t.Fatal("stale browser")
	}
}
func TestRemotePictureGate(t *testing.T) {
	d, sys, _ := newTestDesk(t)
	decodeRemote(t, d, d.handle(remoteRequest{Op: "home"}))
	decodeRemote(t, d, d.handle(remoteRequest{Op: "inspect", Rev: 1, ID: "A"}))
	if d.handle(remoteRequest{Op: "picture", Rev: d.rev})["Error"] != "declined" {
		t.Fatal("window without consent")
	}
	sys.permit = true
	delta := decodeRemote(t, d, d.handle(remoteRequest{Op: "picture", Rev: d.rev}))
	if delta.View != "picture" {
		t.Fatal("no picture")
	}
	if d.handle(remoteRequest{Op: "tap", Rev: d.rev, X: 10000})["Error"] != "invalid" {
		t.Fatal("bad coordinate")
	}
	if d.handle(remoteRequest{Op: "frame", Rev: d.rev})["Type"] != "Frame" {
		t.Fatal("no frame")
	}
	if d.handle(remoteRequest{Op: "frame", Rev: d.rev})["Same"] != "1" {
		t.Fatal("duplicate frame")
	}
	decodeRemote(t, d, d.handle(remoteRequest{Op: "home", Rev: d.rev}))
	if d.handle(remoteRequest{Op: "tap", Rev: d.rev})["Error"] != "declined" {
		t.Fatal("tap after exit")
	}
}

// Exercise the real primary server (including authorization) with both
// channel types. Remote grants must never replace a notification session.
func TestRemoteSharesPairedLink(t *testing.T) {
	for _, lan := range []bool{false, true} {
		t.Run(map[bool]string{true: "LAN", false: "Bluetooth"}[lan], func(t *testing.T) {
			id := generate()
			id.Install = "00000000-0000-4000-8000-000000000001"
			id.LAN = lan
			var notices atomic.Int32
			s := &Server{save: func(Identity) bool { return false }, send: func(n Note) {
				if n.App == "Example" {
					notices.Add(1)
				}
			}}
			s.set(id)
			defer s.stopRemote()
			sys := &remoteFixture{}
			pc, phone := net.Pipe()
			defer phone.Close()
			phone.SetDeadline(time.Now().Add(4 * time.Second))
			go func() {
				defer pc.Close()
				if lan {
					s.session(&lanChannel{Conn: pc})
				} else {
					s.session(pc)
				}
			}()
			call := testControlPeer(t, id, phone)
			media := packet{Install: id.Install, Remote: &remoteRequest{Op: "play"}}
			if call(media, 1)["Error"] != "denied" || !s.startRemote(id, sys) {
				t.Fatal("missing initial gate")
			}
			if call(media, 2)["OK"] != "1" {
				t.Fatal("media")
			}
			msg := map[string]any{"Install": id.Install, "ID": "11111111-2222-3333-4444-555555555555", "App": "Example", "Body": "hello"}
			call(msg, 3)
			s.stopRemote()
			if call(media, 4)["Error"] != "denied" {
				t.Fatal("command after revocation")
			}
			msg["ID"] = "11111111-2222-3333-4444-555555555556"
			call(msg, 5)
			if notices.Load() != 2 || sys.actions != 1 {
				t.Fatal("expected 2 notifications and 1 media action", notices.Load(), sys.actions)
			}
		})
	}
}
