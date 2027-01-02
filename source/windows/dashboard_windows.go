package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed frontend
var dashboardAssets embed.FS

// The WebView owns its window. Communication with the native worker is over
// the two inherited anonymous pipes. No listener or browser-facing HTTP API.
type Dashboard struct {
	transport dashboardTransport
	ctx       context.Context
	closer    dashboardCloser
}

func (d *Dashboard) Request(action, value, id string) (string, error) {
	return d.transport.request(os.Stdout, action, value, id, 30*time.Second)
}
func (d *Dashboard) ChooseFile(title string) (string, error) {
	if d.ctx == nil {
		return "", errors.New("Nexora: dialog is not ready")
	}
	return wr.OpenFileDialog(d.ctx, wr.OpenDialogOptions{Title: title})
}
func (d *Dashboard) Minimise() {
	if d.ctx != nil {
		wr.WindowMinimise(d.ctx)
	}
}
func (d *Dashboard) ToggleMaximise() {
	if d.ctx != nil {
		wr.WindowToggleMaximise(d.ctx)
	}
}
func (d *Dashboard) Maximised() bool { return d.ctx != nil && wr.WindowIsMaximised(d.ctx) }
func (d *Dashboard) Hide() {
	if d.ctx != nil {
		d.closeWindow(d.ctx)
	}
}

func (d *Dashboard) closeWindow(ctx context.Context) {
	d.closer.request(func() {
		wr.WindowHide(ctx)
		_, _ = d.Request("dashboard_hidden", "", "")
	}, func() { wr.Quit(ctx) })
}
func runDashboard() {
	d := &Dashboard{transport: dashboardTransport{replies: make(chan json.RawMessage, 8)}}
	var once sync.Once
	err := wails.Run(&options.App{
		Frameless: true, Title: "Nexora", Width: 1050, Height: 720, MinWidth: 780, MinHeight: 540,
		BackgroundColour: options.NewRGB(11, 13, 26),
		AssetServer:      &assetserver.Options{Assets: dashboardAssets}, Bind: []interface{}{d},
		OnStartup: func(ctx context.Context) { d.ctx = ctx },
		OnBeforeClose: func(ctx context.Context) bool {
			if d.closer.quitting.Load() {
				return false
			}
			d.closeWindow(ctx)
			return true
		},
		OnDomReady: func(ctx context.Context) {
			once.Do(func() {
				go func() {
					reader := bufio.NewReader(os.Stdin)
					for {
						line, err := reader.ReadBytes('\n')
						if err != nil {
							d.closer.quit(func() { wr.Quit(ctx) })
							return
						}
						var msg dashboardMessage
						if json.Unmarshal(line, &msg) != nil {
							continue
						}
						if msg.Shutdown {
							d.closer.quit(func() { wr.Quit(ctx) })
							return
						}
						if msg.Show {
							wr.WindowUnminimise(ctx)
							wr.WindowShow(ctx)
						}
						if len(msg.Reply) != 0 {
							select {
							case d.transport.replies <- msg.Reply:
							default:
							}
						}
					}
				}()
			})
		},
	})
	if err != nil {
		os.Exit(1)
	}
}

type dashboardHost struct {
	cmd        *exec.Cmd
	out        chan dashboardMessage
	done       chan struct{}
	route      string
	navigation uint64
	closing    bool
	reopen     bool
}

func (h *dashboardHost) push(s dashboardMessage) {
	// At most one reply is in flight. Coalesce excess show requests.
	if s.Show && len(h.out) >= cap(h.out)-1 {
		return
	}
	select {
	case h.out <- s:
	default:
	}
}
func (h *dashboardHost) navigate(route string) {
	if route != "" {
		h.route = route
		h.navigation++
	}
}
func (h *dashboardHost) open(route string, post func(func()), dispatch func(dashboardRequest) dashboardResponse, onClose func(), failure func()) {
	h.navigate(route)
	if h.cmd != nil {
		if h.closing {
			// Launch a new child after the old one exits and its pipes close.
			h.reopen = true
		} else {
			h.push(dashboardMessage{Show: true})
		}
		return
	}
	exe, e := os.Executable()
	if e != nil {
		failure()
		return
	}
	c := exec.Command(exe, "--dashboard")
	c.Dir = filepath.Dir(exe)
	in, e := c.StdinPipe()
	if e != nil {
		failure()
		return
	}
	out, e := c.StdoutPipe()
	if e != nil {
		in.Close()
		failure()
		return
	}
	if c.Start() != nil {
		in.Close()
		out.Close()
		failure()
		return
	}
	q := make(chan dashboardMessage, 16)
	h.out = q
	h.done = make(chan struct{})
	done := h.done
	h.cmd = c
	go func() {
		defer in.Close()
		enc := json.NewEncoder(in)
		for {
			select {
			case <-done:
				return
			case msg, ok := <-q:
				if !ok || enc.Encode(msg) != nil {
					return
				}
			}
		}
	}()
	go func() {
		ready := false
		watchdog := time.AfterFunc(25*time.Second, func() { c.Process.Kill() })
		scanner := bufio.NewScanner(out)
		scanner.Buffer(make([]byte, 4096), 64*1024)
		for scanner.Scan() {
			var req dashboardRequest
			if json.Unmarshal(scanner.Bytes(), &req) != nil || req.Seq == 0 {
				continue
			}
			ready = true
			watchdog.Stop()
			post(func() {
				if h.cmd != c {
					return
				}
				if req.Action == "dashboard_hidden" {
					h.closing = true
				}
				response := dispatch(req)
				b, err := json.Marshal(response)
				if err != nil {
					b, _ = json.Marshal(dashboardResponse{Seq: req.Seq, Error: "Nexora: invalid response"})
				}
				h.push(dashboardMessage{Reply: b})
			})
		}
		watchdog.Stop()
		err := c.Wait()
		close(done)
		post(func() {
			close(q)
			h.out = nil
			h.done = nil
			h.cmd = nil
			reopen := h.reopen
			h.closing, h.reopen = false, false
			onClose()
			if reopen {
				h.open("", post, dispatch, onClose, failure)
				return
			}
			// Do not display the old Walk window after a WebView failure.
			// The tray remains active and a click can retry the new window.
			if !ready || err != nil {
				failure()
			}
		})
	}()
}

func (h *dashboardHost) stop() {
	h.reopen = false
	if h.cmd == nil {
		return
	}
	h.push(dashboardMessage{Shutdown: true})
	select {
	case <-h.done:
	case <-time.After(1500 * time.Millisecond):
		h.cmd.Process.Kill()
	}
}
