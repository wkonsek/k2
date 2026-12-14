package ui

import (
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
)

const multiClickGap = 500 * time.Millisecond

func wordRune(r rune) bool {
	return !unicode.IsSpace(r) && r != 0
}

type clickTrack struct {
	at    time.Time
	x, y  int
	count int
}

func (m model) shellClickCount(msg tea.MouseMsg) int {
	now := time.Now()
	c := m.clicks
	if now.Sub(c.at) <= multiClickGap && c.x == msg.X && c.y == msg.Y {
		return c.count%3 + 1
	}
	return 1
}

func (m model) shellRow(row int) []rune {
	return []rune(m.ed.t.Row(row))
}

func wordSpan(row []rune, x int) (int, int, bool) {
	if x < 0 || x >= len(row) || !wordRune(row[x]) {
		return 0, 0, false
	}
	a, b := x, x
	for a > 0 && wordRune(row[a-1]) {
		a--
	}
	for b+1 < len(row) && wordRune(row[b+1]) {
		b++
	}
	return a, b, true
}

func (m model) shellWidth() int {
	_, _, w, _ := m.shellOrigin()
	return max(w, 1)
}
