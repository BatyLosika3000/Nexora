package main

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func terminated(s string) []uint16 { return append(utf16.Encode([]rune(s)), 0) }
func TestSelectedTextIsLiteral(t *testing.T) {
	for _, s := range []string{"  Привет, мир! 🌙\r\nВторая строка  ", "https://example.com/a?b=1", `C:\Users\me\secret.txt`, "   "} {
		p := decodeDropText(terminated(s), dropText)
		if p.err != "" || p.kind != dropText || p.text != s || len(p.items) != 0 {
			t.Fatalf("text altered or routed: %+v", p)
		}
	}
}
func TestExplicitLinkFormat(t *testing.T) {
	p := decodeDropText(terminated(" https://example.com/ "), dropLink)
	if p.err != "" || p.kind != dropLink || len(p.items) != 1 || p.items[0] != "https://example.com/" || p.text != "" {
		t.Fatalf("wrong link: %+v", p)
	}
	if p = decodeDropText(terminated("file:///C:/test"), dropLink); p.err == "" {
		t.Fatal("non-web URL accepted")
	}
}
func TestDropTextLimitAndUnicode(t *testing.T) {
	if p := decodeDropText(terminated(strings.Repeat("a", 4096)), dropText); p.err != "" {
		t.Fatal(p.err)
	}
	for _, raw := range [][]uint16{terminated(strings.Repeat("я", 2049)), terminated(strings.Repeat("a", 4097)), {0}, {'x'}, {0xd800, 0}, {0xdc00, 0}} {
		if p := decodeDropText(raw, dropText); p.err == "" {
			t.Fatalf("accepted invalid text")
		}
	}
}
func TestDropCopyNeverMovesSource(t *testing.T) {
	for _, k := range []dropKind{dropText, dropFiles, dropLink} {
		if payloadEffect(k, 2) != 0 || payloadEffect(k, 3) != 1 {
			t.Fatal("source could be moved")
		}
	}
	if payloadEffect(dropText, 4) != 0 || payloadEffect(dropFiles, 4) != 0 || payloadEffect(dropLink, 4) != 4 || payloadEffect(dropNone, 1) != 0 {
		t.Fatal("wrong effect")
	}
}
