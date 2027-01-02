package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/jpeg"
	"strconv"
	"time"
)

type rawSource interface {
	rawScreen(int, []byte) ([]byte, bool)
}
type desktopPatch struct {
	last, spare []byte
	updates     int
}

func changedBox(a, b []byte, w, h int) image.Rectangle {
	full := image.Rect(0, 0, w, h)
	if len(a) != len(b) || !bytes.Equal(a[:8], b[:8]) {
		return full
	}
	var box image.Rectangle
	for y := 0; y < h; y++ {
		at := 8 + 4*y*w
		r, s := a[at:at+4*w], b[at:at+4*w]
		if bytes.Equal(r, s) {
			continue
		}
		left, right := 0, w
		for left+16 < w && bytes.Equal(r[4*left:4*left+64], s[4*left:4*left+64]) {
			left += 16
		}
		for right-16 > left && bytes.Equal(r[4*right-64:4*right], s[4*right-64:4*right]) {
			right -= 16
		}
		box = box.Union(image.Rect(left, y, (right+15)&^15, (y+16)&^15))
	}
	box.Min.Y &= ^15
	return box.Intersect(full)
}
func (p *desktopPatch) encode(raw []byte) (image.Rectangle, []byte, bool) {
	if len(raw) < 12 {
		return image.Rectangle{}, nil, false
	}
	w, h := int(binary.LittleEndian.Uint32(raw)), int(binary.LittleEndian.Uint32(raw[4:]))
	if w < 1 || w > 1440 || h < 1 || h > 1440 || len(raw) != 8+4*w*h {
		return image.Rectangle{}, nil, false
	}
	full := image.Rect(0, 0, w, h)
	box := changedBox(p.last, raw, w, h)
	if box.Empty() {
		p.spare = raw
		return box, nil, true
	}
	if p.updates >= 120 || box.Dx()*box.Dy()*5 >= w*h*4 {
		box = full
	}
	im := image.NewRGBA(image.Rect(0, 0, box.Dx(), box.Dy()))
	i := 0
	for y := box.Min.Y; y < box.Max.Y; y++ {
		j := 8 + 4*(w*y+box.Min.X)
		for x := 0; x < box.Dx(); x++ {
			im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = raw[j+2], raw[j+1], raw[j], 255
			i += 4
			j += 4
		}
	}
	var buf bytes.Buffer
	for _, quality := range []int{70, 42, 24} {
		buf.Reset()
		if jpeg.Encode(&buf, im, &jpeg.Options{Quality: quality}) == nil && buf.Len() <= 480<<10 {
			p.spare, p.last = p.last, raw
			p.updates++
			if box == full {
				p.updates = 0
			}
			return box, buf.Bytes(), true
		}
	}
	return box, nil, false
}
func (d *remoteDesk) patchFrame(s rawSource, q remoteRequest, out map[string]string) map[string]string {
	raw, good := s.rawScreen(q.X, d.patch.spare)
	// Failed transient captures never replace the last safe image or renew input access.
	if good && len(raw) == 2 && raw[0] == 'R' && raw[1] == 'T' && len(d.patch.last) > 0 && time.Since(d.lastRead) < 240*time.Millisecond && d.alive() {
		d.patch.spare = raw
		return map[string]string{"ID": "remote", "Same": "1", "Retry": "1"}
	}
	box, b, encoded := d.patch.encode(raw)
	if !good || !encoded || !d.alive() {
		d.patch = desktopPatch{}
		d.lastRead = time.Time{}
		return remoteError("screenPaused")
	}
	d.lastRead = time.Now()
	if box.Empty() {
		out["Same"] = "1"
		return out
	}
	out["Type"] = "Frame"
	if d.patch.updates != 0 {
		out["Type"] = "Patch"
		out["Left"] = strconv.Itoa(box.Min.X)
		out["Top"] = strconv.Itoa(box.Min.Y)
	}
	out["Data"] = base64.StdEncoding.EncodeToString(b)
	return out
}
