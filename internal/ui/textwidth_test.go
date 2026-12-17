package ui

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTextWidthMatchesAnsi(t *testing.T) {
	for _, s := range []string{
		"",
		"plain ascii text",
		"\x1b[31mred\x1b[0m and \x1b[1;38;2;215;178;92mbold\x1b[0m",
		"tab\there",
		"ąęłńóśźż ĄĘŁŃ",
		"wide 漢字 text",
		"emoji 👍🏽 ok",
		"\x1b]8;;http://x\x07link\x1b]8;;\x07",
		"broken \x1b[",
		"esc \x1b(B charset",
		"│ frame ┃ glyphs ━",
		"⬢ kind-dev · shop ⠋ … ■",
		"e\u0301 combining",
		"↔\ufe0f emoji style",
		"soft\u00adhyphen",
		"\x1b[2m│\x1b[0m wrapped ┃",
	} {
		if got, want := textWidth(s), ansi.StringWidth(s); got != want {
			t.Fatalf("textWidth(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestNarrowRunesAreOneCell(t *testing.T) {
	for r := rune(0x80); r < 0x3000; r++ {
		if narrowRune(r) && ansi.StringWidth(string(r)) != 1 {
			t.Fatalf("%U is listed as narrow but ansi says %d", r, ansi.StringWidth(string(r)))
		}
	}
}

func BenchmarkTextWidthASCII(b *testing.B) {
	s := "\x1b[2m 123\x1b[0m [2026-01-01 10:00:00] INFO request handled by worker path=/api/v1/items status=200"
	for i := 0; i < b.N; i++ {
		textWidth(s)
	}
}

func BenchmarkAnsiStringWidthASCII(b *testing.B) {
	s := "\x1b[2m 123\x1b[0m [2026-01-01 10:00:00] INFO request handled by worker path=/api/v1/items status=200"
	for i := 0; i < b.N; i++ {
		ansi.StringWidth(s)
	}
}
