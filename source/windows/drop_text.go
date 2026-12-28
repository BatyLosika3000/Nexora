package main

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

type dropKind uint8

const (
	dropNone dropKind = iota
	dropFiles
	dropLink
	dropText
)

type dropPayload struct {
	kind  dropKind
	items []string
	text  string
	err   string
}

// A text selection is not a file path or a browser handoff, even if it looks
// like one. Preserve line breaks, leading/trailing spaces and Unicode.
func decodeDropText(raw []uint16, kind dropKind) dropPayload {
	result := dropPayload{kind: kind}
	end := -1
	for i, v := range raw {
		if v == 0 {
			end = i
			break
		}
	}
	if end <= 0 {
		result.err = localText("Нет корректного текста")
		return result
	}
	if end > clipboardLimit {
		result.err = fmt.Sprintf(localText("Текст превышает %d байт"), clipboardLimit)
		return result
	}
	// Reject malformed surrogate pairs instead of silently corrupting the selection.
	for i := 0; i < end; i++ {
		v := raw[i]
		if v >= 0xd800 && v <= 0xdbff {
			if i+1 >= end || raw[i+1] < 0xdc00 || raw[i+1] > 0xdfff {
				result.err = localText("Некорректный Unicode")
				return result
			}
			i++
		} else if v >= 0xdc00 && v <= 0xdfff {
			result.err = localText("Некорректный Unicode")
			return result
		}
	}
	v := string(utf16.Decode(raw[:end]))
	if kind == dropLink {
		v = strings.TrimSpace(v)
		if !validLink(v) {
			result.err = localText("Некорректная ссылка")
			return result
		}
		result.items = []string{v}
		return result
	}
	if !validClipboard(v) {
		result.err = fmt.Sprintf(localText("Текст превышает %d байт"), clipboardLimit)
		return result
	}
	result.text = v
	return result
}
func payloadEffect(kind dropKind, mask uint32) uint32 {
	if kind == dropNone {
		return 0
	}
	if mask&1 != 0 {
		return 1
	} // DROPEFFECT_COPY; never delete the source selection.
	if kind == dropLink && mask&4 != 0 {
		return 4
	}
	return 0
}
