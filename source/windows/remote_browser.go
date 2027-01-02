package main

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type remoteTab struct {
	Tab         int
	Title, Host string
	Active      bool
}
type remoteBrowser struct {
	ctx     context.Context
	c       net.Conn
	lock    sync.Mutex
	current []remoteTarget
	result  chan browserMessage
}

func (b *remoteBrowser) rows() []remoteTarget {
	b.lock.Lock()
	defer b.lock.Unlock()
	return append([]remoteTarget(nil), b.current...)
}
func (g *remoteGrant) extension(c net.Conn) {
	if !g.valid() {
		return
	}
	ctx, stop := context.WithCancel(g.ctx)
	defer stop()
	b := &remoteBrowser{ctx: ctx, c: c, result: make(chan browserMessage, 1)}
	if !g.tabs.CompareAndSwap(nil, b) {
		return
	}
	defer func() { g.tabs.CompareAndSwap(b, nil); g.signal() }()
	context.AfterFunc(ctx, func() { c.Close() })
	c.SetDeadline(time.Time{})
	if writeBrowser(c, browserMessage{Kind: "ready", OK: true}) != nil {
		return
	}
	for {
		m, e := readBrowser(c)
		if e != nil || !g.valid() {
			return
		}
		switch m.Kind {
		case "tabs":
			var tabs []remoteTab
			if m.Payload == nil || json.Unmarshal(*m.Payload, &tabs) != nil || len(tabs) > 75 {
				return
			}
			var out []remoteTarget
			for _, t := range tabs {
				if t.Tab <= 0 || t.Host == "" || len(t.Host) > 160 || strings.ContainsAny(t.Host, "@/?#\\ ") {
					continue
				}
				key := strconv.Itoa(t.Tab)
				out = append(out, remoteTarget{ref: key, remoteRow: remoteRow{ID: remoteID("tab", key, t.Host), Kind: "tab", Name: cutRemote(t.Title, 100), Sub: cutRemote(t.Host, 90), Active: t.Active, Actions: "activate back forward reload navigate video rewind skip tabclose"}})
			}
			b.lock.Lock()
			b.current = out
			b.lock.Unlock()
			g.signal()
		case "reply":
			select {
			case b.result <- m:
			default:
				return
			}
		default:
			return
		}
	}
}
func remoteAddress(query string) (string, error) {
	v := strings.TrimSpace(query)
	if v == "" || strings.ContainsAny(v, "\r\n\x00") || len(v) > 2048 {
		return "", errDenied
	}
	if !strings.Contains(v, "://") {
		if strings.ContainsAny(v, ":\\") {
			return "", errDenied
		}
		if !strings.Contains(v, ".") || strings.Contains(v, " ") {
			return "https://www.google.com/search?q=" + url.QueryEscape(v), nil
		}
		v = "https://" + v
	}
	u, e := url.Parse(v)
	if e != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || strings.Contains(v, "\\") {
		return "", errDenied
	}
	return u.String(), nil
}
func (d *remoteDesk) tabCommand(q remoteRequest, t remoteTarget) error {
	b := d.browser
	if b == nil || d.g.tabs.Load() != b || b.ctx.Err() != nil {
		return errStale
	}
	var target string
	switch q.Op {
	case "newtab", "navigate":
		v, e := remoteAddress(q.Text)
		if e != nil {
			return e
		}
		target = v
	case "tabclose":
		if !d.approve(scopeTabClose, "Закрыть вкладку?\n"+t.Name+" · "+t.Sub) {
			return errDenied
		}
	case "activate", "back", "forward", "reload", "video", "rewind", "skip":
	default:
		return errStale
	}
	if !d.alive() {
		return errDenied
	}
	tab, _ := strconv.Atoi(t.ref)
	ticket := generate().Token
	data, _ := json.Marshal(map[string]any{"op": q.Op, "tab": tab, "host": t.Sub, "url": target})
	b.lock.Lock()
	b.c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	e := writeBrowser(b.c, browserMessage{Kind: "remote", Ticket: ticket, Payload: (*json.RawMessage)(&data)})
	b.lock.Unlock()
	if e != nil {
		return errMissing
	}
	select {
	case <-d.ctx.Done():
		return errDenied
	case <-b.ctx.Done():
		return errMissing
	case <-time.After(4 * time.Second):
		b.c.Close()
		return errMissing
	case reply := <-b.result:
		if reply.Ticket != ticket || !reply.OK {
			return errMissing
		}
	}
	return nil
}
