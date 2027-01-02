package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// No paths, executable names, HWNDs, shell verbs or automation selectors on the wire.
// IDs are looked up only in the current revision of the current connection.
type remoteRequest struct {
	Op, ID, Text, IP string
	Port, Rev, X, Y  int
}
type remoteRow struct {
	ID, Kind, Name, Sub, Icon, Actions string
	Active, Off                        bool
}
type remoteDelta struct {
	View, Title, Status string
	Filter              string
	Rev                 int
	Full                bool
	Rows                []remoteRow
	Remove, Order       []string
}
type remoteTarget struct {
	remoteRow
	path, ref, identity string
	handle              uint64
	box                 [4]int
	pid                 uint32
	stamp               int64
}
type remoteNative interface {
	unlocked() bool
	confirm(context.Context, string) bool
	watch(context.Context, func())
	home() ([]remoteTarget, error)
	windows(remoteTarget, string, string) error
	inspect(remoteTarget) ([]remoteTarget, error)
	control(remoteTarget, remoteTarget, string, string) error
	picture(remoteTarget, int, int, bool) ([]byte, error)
	icon(remoteTarget) []byte
	roots() []string
	folder(remoteTarget) string
	localPath(string) bool
	open(string) error
	media(string) error
	track() string
	source(string) string
	send(context.Context, string, func(string)) error
}
type remoteGrant struct {
	ctx        context.Context
	cancel     context.CancelFunc
	id         Identity
	native     remoteNative
	dirty      chan struct{}
	attention  chan struct{}
	last       atomic.Int64
	lock       sync.Mutex
	disconnect context.CancelFunc
	lastJoin   time.Time
	tabs       atomic.Pointer[remoteBrowser]
	sending    atomic.Bool
	report     atomic.Value
}

func (s *Server) stopRemote() {
	if g := s.remote.Swap(nil); g != nil {
		g.cancel()
	}
	s.signalRemoteStatus()
}
func (s *Server) startRemote(id Identity, sys remoteNative) bool {
	if id.Install == "" || !sys.unlocked() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.identity != id {
		return false
	}
	var ctx context.Context
	var cancel context.CancelFunc
	if id.trustedRemote() {
		ctx, cancel = context.WithCancel(context.Background())
	} else {
		ctx, cancel = context.WithTimeout(context.Background(), 15*time.Minute)
	}
	g := &remoteGrant{ctx: ctx, cancel: cancel, id: id, native: sys, dirty: make(chan struct{}, 1), attention: make(chan struct{}, 1)}
	g.touch()
	if !s.remote.CompareAndSwap(nil, g) {
		cancel()
		return false
	}
	s.signalRemoteStatus()
	if n, ok := sys.(interface{ revokeNative() }); ok {
		context.AfterFunc(ctx, n.revokeNative)
	}
	go func() {
		defer s.signalRemoteStatus()
		defer s.remote.CompareAndSwap(g, nil)
		defer cancel()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if !sys.unlocked() || time.Now().Unix()-g.last.Load() > 90 {
					return
				}
			}
		}
	}()
	return true
}
func (g *remoteGrant) touch() { g.last.Store(time.Now().Unix()) }
func (g *remoteGrant) signal() {
	select {
	case g.dirty <- struct{}{}:
	default:
	}
}
func (g *remoteGrant) valid() bool {
	if g == nil || g.ctx.Err() != nil {
		return false
	}
	if !g.native.unlocked() {
		g.cancel()
		return false
	}
	return true
}
func remoteError(msg string) map[string]string {
	return map[string]string{"ID": "remote", "Error": msg}
}
func mediaVerb(op string) bool {
	switch op {
	case "play", "prev", "next", "vol+", "vol-", "mute":
		return true
	}
	return false
}

// The control channel conveys a single-use random link key. The PC always dials
// outward to a private, directly attached phone IP, including in LAN-only mode.
func (g *remoteGrant) handshake(id Identity, install, peer string, q remoteRequest) map[string]string {
	if g == nil || id != g.id || install == "" || id.Install != install || !g.valid() {
		return remoteError("denied")
	}
	if q.Op == "attention" && id.LAN {
		select {
		case g.attention <- struct{}{}:
		default:
		}
		return map[string]string{"ID": "remote", "OK": "1"}
	}
	if mediaVerb(q.Op) {
		if g.native.media(q.Op) != nil {
			return remoteError("unavailable")
		}
		g.touch()
		g.signal()
		return map[string]string{"ID": "remote", "OK": "1"}
	}
	if q.Op != "join" {
		return remoteError("unsupported")
	}
	ip := net.ParseIP(q.IP)
	if ip.To4() == nil || !ip.IsPrivate() || q.Port < 1024 || q.Port > 65535 || id.LAN && peer != ip.String() {
		return remoteError("network")
	}
	source := net.ParseIP(g.native.source(ip.String()))
	if source.To4() == nil || !source.IsPrivate() || source.Equal(ip) {
		return remoteError("network")
	}
	g.lock.Lock()
	defer g.lock.Unlock()
	if time.Since(g.lastJoin) < time.Second {
		return remoteError("retry")
	}
	g.lastJoin = time.Now()
	if g.disconnect != nil {
		g.disconnect()
	}
	ctx, stop := context.WithCancel(g.ctx)
	g.disconnect = stop
	key := generate()
	inputKey := generate()
	split := q.X == 1
	go func() {
		defer stop()
		dial := net.Dialer{Timeout: 2800 * time.Millisecond, LocalAddr: &net.TCPAddr{IP: source}}
		c, e := dial.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(q.Port)))
		if e != nil {
			return
		}
		defer c.Close()
		context.AfterFunc(ctx, func() { c.Close() })
		c.SetDeadline(time.Now().Add(8 * time.Second))
		if !split {
			g.serve(ctx, c, key)
			return
		}
		input, err := dial.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(q.Port)))
		if err != nil {
			return
		}
		defer input.Close()
		context.AfterFunc(ctx, func() { input.Close() })
		recent := new(atomic.Pointer[time.Time])
		go func() { defer stop(); g.serveInput(ctx, input, inputKey, recent) }()
		g.serveDisplay(ctx, c, key, recent)
	}()
	out := map[string]string{"ID": "remote", "Key": key.Token, "Host": source.String()}
	if split {
		out["InputKey"] = inputKey.Token
	}
	if g.id.trustedRemote() {
		out["Trusted"] = "1"
	}
	return out
}

func (g *remoteGrant) serve(ctx context.Context, c net.Conn, key Identity) {
	g.serveDisplay(ctx, c, key, nil)
}
func (g *remoteGrant) serveInput(ctx context.Context, c net.Conn, key Identity, recent *atomic.Pointer[time.Time]) {
	provider, ok := g.native.(desktopProvider)
	if !ok {
		return
	}
	drag := &screenDrag{provider: provider}
	defer drag.release()
	serveFrames(c, key, func(p packet) map[string]string {
		if p.Install != g.id.Install || p.Remote == nil || ctx.Err() != nil || !g.valid() {
			return nil
		}
		return drag.handle(*p.Remote, recent.Load())
	})
}
func (g *remoteGrant) serveDisplay(ctx context.Context, c net.Conn, key Identity, recent *atomic.Pointer[time.Time]) {
	if cleaner, ok := g.native.(interface{ clearDesktop() }); ok {
		defer cleaner.clearDesktop()
	}
	var desk *remoteDesk
	defer func() {
		if desk != nil {
			desk.releasePicture()
		}
	}()
	serveBoundedFrames(c, key, func(p packet) map[string]string {
		if p.Install != g.id.Install || p.Remote == nil || ctx.Err() != nil || !g.valid() {
			return nil
		}
		g.touch()
		c.SetDeadline(time.Now().Add(45 * time.Second))
		if desk == nil {
			desk = &remoteDesk{ctx: ctx, g: g, view: "home", icons: map[string]remoteTarget{}}

		}
		provider, ok := g.native.(desktopProvider)
		if !ok {
			return remoteError("unsupported")
		}
		if recent != nil && p.Remote.Op != "desktop" && p.Remote.Op != "frame" {
			return remoteError("unsupported")
		}
		out := desk.screenHandle(provider, *p.Remote)
		if recent != nil {
			t := desk.lastRead
			if t.IsZero() {
				recent.Store(nil)
			} else {
				recent.Store(&t)
			}
		}
		if ctx.Err() != nil || !g.valid() {
			return nil
		}
		return out
	}, 660000)
}

type remoteDesk struct {
	patch                                       desktopPatch
	ctx                                         context.Context
	g                                           *remoteGrant
	view, title, status                         string
	window                                      remoteTarget
	controlPage                                 int
	controlMode, controlSearch, selectedControl string
	point                                       *[2]int
	old                                         remoteDelta
	live                                        map[string]remoteTarget
	icons                                       map[string]remoteTarget
	rev                                         int
	next                                        time.Time
	parts                                       string
	file                                        remoteFiles
	lastImage                                   [32]byte
	captureToken                                string
	firstFrame                                  time.Time
	approved                                    bool
	stopWatch                                   context.CancelFunc
	watched                                     string
	lastRead                                    time.Time
	browser                                     *remoteBrowser
}

func (d *remoteDesk) alive() bool { return d.ctx.Err() == nil && d.g.valid() }
func (d *remoteDesk) approve(scope remoteScope, label string) bool {
	if !d.alive() {
		return false
	}
	if d.g.id.trustedRemote() {
		return scope.standing()
	}
	return d.g.native.confirm(d.ctx, label) && d.alive()
}
func (d *remoteDesk) handle(q remoteRequest) map[string]string {
	if !d.alive() {
		return nil
	}
	if q.Op == "part" {
		if d.parts == "" {
			return remoteError("stale")
		}
		return d.part()
	}
	d.parts = ""
	if q.Op == "leave" {
		d.g.cancel()
		return nil
	}
	if len(q.Text) > 4096 || len(q.ID) > 100 || strings.ContainsRune(q.Text, 0) {
		return remoteError("invalid")
	}
	if q.Op == "icon" {
		t, ok := d.icons[q.ID]
		if !ok {
			return remoteError("stale")
		}
		if richer, ok := d.g.native.(interface {
			iconAt(remoteTarget, int) []byte
		}); ok {
			return d.binary(richer.iconAt(t, remoteIconEdge(q.X)), "Icon")
		}
		return d.binary(d.g.native.icon(t), "Icon")
	}
	if q.Op == "wait" && q.Rev == d.rev && time.Now().Before(d.next) {
		// A LAN client can wake this read over the existing authenticated control
		// link when the user taps. Bluetooth never needs extra background polls.
		delay := 380 * time.Millisecond
		if d.g.id.LAN {
			delay = min(2500*time.Millisecond, time.Until(d.next))
		}
		if delay < 0 {
			delay = 0
		}
		select {
		case <-d.ctx.Done():
			return nil
		case <-d.g.attention:
			return map[string]string{"ID": "remote", "Same": "1"}
		case <-d.g.dirty:
			settle := max(70*time.Millisecond, 350*time.Millisecond-time.Since(d.lastRead))
			select {
			case <-d.g.attention:
				d.g.signal()
				return map[string]string{"ID": "remote", "Same": "1"}
			case <-d.ctx.Done():
				return nil
			case <-time.After(settle):
			}
		case <-time.After(delay):
			if time.Now().Before(d.next) {
				return map[string]string{"ID": "remote", "Same": "1"}
			}
		}
	}
	if !d.alive() {
		return nil
	}
	if q.Op == "frame" || q.Op == "tap" {
		return d.frame(q)
	}
	if q.Op != "wait" && q.Op != "refresh" {
		if q.Op != "home" && q.Rev != d.rev {
			return remoteError("stale")
		}
		if err := d.action(q); err != nil {
			d.next = time.Time{}
			return remoteError(err.Error())
		}
	}
	d.watchView()
	rows, err := d.snapshot()
	d.lastRead = time.Now()
	if err != nil {
		d.live = nil
		d.old = remoteDelta{}
		d.approved = false
		d.view = "home"
		d.next = time.Time{}
		d.rev++
		return remoteError(err.Error())
	}
	if len(rows) > 200 {
		rows = rows[:200]
	}
	return d.diff(rows, q.Rev)
}

func (d *remoteDesk) diff(items []remoteTarget, rev int) map[string]string {
	full := d.rev == 0 || rev != d.rev || d.old.View != d.view || d.live == nil
	next := make(map[string]remoteTarget, len(items))
	var order []string
	change := remoteDelta{View: d.view, Title: d.title, Status: d.status, Full: full}
	if d.view == "controls" {
		change.Filter = d.controlMode
		if d.controlSearch != "" {
			change.Filter = "search"
		}
	}
	for _, t := range items {
		if t.ID == "" {
			continue
		}
		if _, dup := next[t.ID]; dup {
			continue
		}
		t.Name = cutRemote(t.Name, 140)
		t.Sub = cutRemote(t.Sub, 180)
		if t.Icon != "" && len(d.icons) < 300 {
			d.icons[t.Icon] = t
		}
		next[t.ID] = t
		order = append(order, t.ID)
		if full || d.live[t.ID].remoteRow != t.remoteRow {
			change.Rows = append(change.Rows, t.remoteRow)
		}
	}
	if !full {
		for k := range d.live {
			if _, ok := next[k]; !ok {
				change.Remove = append(change.Remove, k)
			}
		}
	}
	if full || !slices.Equal(order, d.old.Order) {
		change.Order = order
	}
	d.live = next
	if !full && len(change.Rows)+len(change.Remove) == 0 && change.Order == nil && d.old.Title == d.title && d.old.Status == d.status && d.old.Filter == change.Filter {
		return map[string]string{"ID": "remote", "Same": "1"}
	}
	d.rev++
	change.Rev = d.rev
	d.old = remoteDelta{View: d.view, Order: order, Title: d.title, Status: d.status, Filter: change.Filter}
	raw, e := json.Marshal(change)
	if e != nil || len(raw) > 512<<10 {
		return remoteError("large")
	}
	var b bytes.Buffer
	zip, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	zip.Write(raw)
	zip.Close()
	return d.binary(b.Bytes(), "Patch")
}
func (d *remoteDesk) binary(data []byte, kind string) map[string]string {
	if len(data) == 0 || len(data) > 480<<10 {
		return remoteError("unavailable")
	}
	d.parts = base64.StdEncoding.EncodeToString(data)
	out := d.part()
	out["Type"] = kind
	return out
}
func (d *remoteDesk) part() map[string]string {
	n := min(len(d.parts), 24000)
	out := map[string]string{"ID": "remote", "Data": d.parts[:n]}
	d.parts = d.parts[n:]
	if len(d.parts) > 0 {
		out["More"] = "1"
	}
	return out
}
func cutRemote(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return ' '
		}
		return r
	}, s)
	v := []rune(strings.TrimSpace(s))
	if len(v) > n {
		return string(v[:n]) + "…"
	}
	return string(v)
}

var errStale = errors.New("stale")
var errDenied = errors.New("declined")
var errMissing = errors.New("unavailable")
