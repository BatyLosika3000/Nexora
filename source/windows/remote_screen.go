package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"strconv"
	"strings"
	"time"
)

type desktopProvider interface {
	desktop(string, string, int, int) ([]byte, bool)
}

func (d *remoteDesk) screenHandle(p desktopProvider, q remoteRequest) map[string]string {
	if !d.alive() {
		return nil
	}
	ok := map[string]string{"ID": "remote", "OK": "1"}
	if q.Op == "desktop" {
		d.approved = true
		d.patch = desktopPatch{}
		d.lastRead = time.Time{}
		d.lastImage = [32]byte{}
		d.parts = ""
		return ok
	}
	if !d.approved {
		return remoteError("denied")
	}
	d.parts = ""
	if q.Op == "leave" {
		d.g.cancel()
		return nil
	}
	if q.Rev != 1 {
		return remoteError("stale")
	}
	switch q.Op {
	case "frame":
		if q.Y == 1 {
			if point, valid := p.desktop("cursor", "", 0, 0); valid && len(point) == 8 {
				ok["CX"] = strconv.Itoa(int(binary.LittleEndian.Uint32(point)))
				ok["CY"] = strconv.Itoa(int(binary.LittleEndian.Uint32(point[4:])))
			}
		}
		if src, supported := p.(rawSource); supported && q.ID == "delta1" {
			return d.patchFrame(src, q, ok)
		}
		b, good := p.desktop("screen", "", q.X, q.Y)
		if !good || len(b) == 0 || len(b) > 480<<10 || !d.alive() {
			d.lastRead = time.Time{}
			d.lastImage = [32]byte{}
			return remoteError("screenPaused")
		}
		d.lastRead = time.Now()
		hash := sha256.Sum256(b)
		if hash == d.lastImage {
			ok["Same"] = "1"
			return ok
		}
		d.lastImage = hash
		ok["Type"] = "Frame"
		ok["Data"] = base64.StdEncoding.EncodeToString(b)
		return ok
	}
	return screenCommand(p, q, d.lastRead)
}
func screenCommand(p desktopProvider, q remoteRequest, when time.Time) map[string]string {
	switch q.Op {
	case "move", "click", "right", "wheelUp", "wheelDown", "type", "enter", "erase":
		if time.Since(when) > 2*time.Second || q.X < 0 || q.X >= 10000 || q.Y < 0 || q.Y >= 10000 || len(q.Text) > 4096 || strings.ContainsRune(q.Text, 0) {
			return remoteError("stale")
		}
		if _, good := p.desktop(q.Op, q.Text, q.X, q.Y); !good {
			return remoteError("blocked")
		}
		return map[string]string{"ID": "remote", "OK": "1"}
	}
	return remoteError("unsupported")
}
