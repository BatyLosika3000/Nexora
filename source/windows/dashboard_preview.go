package main

import (
	"bytes"
	"encoding/base64"
	"image/png"
)

func dashboardPanelImage(a panelAppearance, mode int) string {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&buf, panelPreview(a, 640, 174, mode)) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
