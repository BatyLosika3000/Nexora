package main

import (
	"encoding/binary"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
)

type photoFlag struct{}

func decodePhoto(path string) []byte {
	f, e := os.Open(path)
	if e != nil {
		return nil
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || st.Size() > 64<<20 {
		return nil
	}
	c, kind, e := image.DecodeConfig(f)
	if e != nil || c.Width < 1 || c.Height < 1 || c.Width > 16000000/c.Height || (kind != "png" && kind != "jpeg" && kind != "webp") {
		return nil
	}
	if _, e = f.Seek(0, 0); e != nil {
		return nil
	}
	im, _, e := image.Decode(f)
	if e != nil || im.Bounds() != image.Rect(0, 0, c.Width, c.Height) {
		return nil
	}
	b := make([]byte, 8+4*c.Width*c.Height)
	binary.LittleEndian.PutUint32(b, uint32(c.Width))
	binary.LittleEndian.PutUint32(b[4:], uint32(c.Height))
	i := 8
	for y := 0; y < c.Height; y++ {
		for x := 0; x < c.Width; x++ {
			r, g, v, a := im.At(x, y).RGBA()
			white := uint32(65535) - a
			b[i], b[i+1], b[i+2], b[i+3] = byte((v+white)>>8), byte((g+white)>>8), byte((r+white)>>8), 255
			i += 4
		}
	}
	return b
}
