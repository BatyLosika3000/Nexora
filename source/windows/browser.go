package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"time"
)

type browserMessage struct {
	Payload *json.RawMessage `json:"payload,omitempty"`
	Kind    string           `json:"kind"`
	URL     string           `json:"url,omitempty"`
	Time    int64            `json:"time,omitempty"`
	Ticket  string           `json:"ticket,omitempty"`
	Key     string           `json:"key,omitempty"`
	OK      bool             `json:"ok,omitempty"`
	Reason  string           `json:"reason,omitempty"`
}

func readBrowser(r io.Reader) (browserMessage, error) {
	var m browserMessage
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return m, err
	}
	if n == 0 || n > 32768 {
		return m, errors.New("invalid message size")
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return m, err
	}
	err := json.Unmarshal(data, &m)
	return m, err
}
func writeBrowser(w io.Writer, m browserMessage) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err = binary.Write(w, binary.LittleEndian, uint32(len(data))); err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

type tabGesture struct {
	start, release time.Time
	ticket         string
	claimed        time.Time
}

func (g *tabGesture) claim(event, now time.Time) string {
	if g.release.IsZero() || now.Sub(g.release) > 1500*time.Millisecond || event.Before(g.start.Add(-120*time.Millisecond)) || event.After(g.release.Add(700*time.Millisecond)) {
		return ""
	}
	g.release = time.Time{}
	g.claimed = now
	g.ticket = generate().Token
	return g.ticket
}
func (g *tabGesture) use(ticket string, now time.Time) bool {
	if ticket == "" || g.ticket != ticket || now.Sub(g.claimed) > 4*time.Second {
		return false
	}
	g.ticket = ""
	return true
}

const tabOrigin = "chrome-extension://lgknnbpackknimkchgmheepafboekadl/"
const tabHost = "local.phonebridge.tabs"
