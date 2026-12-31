package main

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Explicit transfer of only the selected plain-text clipboard item.
// A small payload fits the existing authenticated Bluetooth frame even after JSON escaping.
const clipboardLimit = 4096

func validClipboard(v string) bool {
	return len(v) > 0 && len(v) <= clipboardLimit && utf8.ValidString(v) && !strings.ContainsRune(v, 0)
}
func (s *Server) receiveClipboard(id, v string) map[string]string {
	if !validID(id) || !validClipboard(v) || s.clipboard == nil {
		return map[string]string{"ID": id, "Status": "error"}
	}
	for _, old := range s.clipIDs {
		if old == id {
			return map[string]string{"ID": id, "Status": "ok"}
		}
	}
	s.clipIDs = append(s.clipIDs, id)
	if len(s.clipIDs) > 64 {
		s.clipIDs = s.clipIDs[len(s.clipIDs)-64:]
	}
	s.clipboard(v)
	return map[string]string{"ID": id, "Status": "ok"}
}
func (s *Server) sendClipboard(parent context.Context, text string) error {
	id := s.lanRequestIdentity()
	if !validClipboard(text) {
		return fmt.Errorf("%s", localText("Нужен обычный текст до 4096 байт"))
	}
	if e := s.waitLANRadio(parent); e != nil {
		return e
	}
	b, active := s.radioInfo()
	if !active || b.ClipboardVersion != 1 {
		return fmt.Errorf("%s", localText("Обнови Nexora на телефоне и дождись подключения"))
	}
	j, e := s.prepareDropForLAN(DropOffer{Kind: "clipboard", Text: text}, nil, false, false, id)
	if e != nil {
		return e
	}
	defer s.finishDrop(j)
	ctx, cancel := context.WithTimeout(parent, 50*time.Second)
	defer cancel()
	return waitDrop(ctx, j)
}
