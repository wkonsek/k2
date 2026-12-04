package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestPopupShadowSlantsRight(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	m := actionModel(t, deleteCluster())
	m = selectRow(t, m, "web-1")
	m = press(t, m, "ctrl+d")
	if m.dlg == nil {
		t.Fatal("expected delete dialog")
	}
	_, _, w := m.popupRect()
	assertSlantShadow(t, "delete", m.dialogBox(w))

	label := press(t, selectRow(t, actionModel(t, deleteCluster()), "web-1"), "L")
	if label.dlg == nil || label.dlg.act != "label" {
		t.Fatalf("expected label dialog, got %+v", label.dlg)
	}
	_, _, w = label.popupRect()
	assertSlantShadow(t, "label", label.dialogBox(w))

	err := actionModel(t, actionCluster())
	err.noteErr(`namespaces "cluster1" not found`)
	err = press(t, err, "!")
	if err.dlg == nil || err.dlg.act != "error" {
		t.Fatalf("expected last error dialog, got %+v", err.dlg)
	}
	_, _, w = err.popupRect()
	assertSlantShadow(t, "error", err.dialogBox(w))
}

func TestPopupShadowStaysOnScreen(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	m := actionModel(t, deleteCluster())
	m = selectRow(t, m, "web-1")
	m = press(t, m, "ctrl+d")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m = next.(model)
	plain := ansi.Strip(m.View())
	lines := strings.Split(plain, "\n")
	title := -1
	for i, l := range lines {
		if strings.Contains(l, "delete pod") && strings.Contains(l, "✗") {
			title = i
			break
		}
	}
	if title < 0 {
		t.Fatalf("delete title not on screen:\n%s", plain)
	}
	cardLeft := visualIndex(lines[title], kindEdge)
	if cardLeft < 0 {
		cardLeft = visualIndex(lines[title], "✗")
	}
	if cardLeft < 0 {
		t.Fatalf("card left not found:\n%s", lines[title])
	}
	if strings.ContainsAny(plain, "▝▖▗▘") {
		t.Fatalf("shadow should use full cells only:\n%s", plain)
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got > m.width {
			t.Fatalf("line %d width %d > screen %d: %q", i, got, m.width, l)
		}
	}
}

func TestOverlaySkipAndClamp(t *testing.T) {
	screen := "abcdefgh\n12345678\nABCDEFGH"
	box := "QQ\n" + overlaySkip + overlaySkip + "XY"
	got := overlay(screen, box, 3, 1)
	lines := strings.Split(got, "\n")
	if ansi.Strip(lines[0]) != "abcdefgh" || ansi.Strip(lines[1]) != "123QQ678" {
		t.Fatalf("row 0/1 %q", lines)
	}
	if ansi.Strip(lines[2]) != "ABCDEXYH" {
		t.Fatalf("skip should paint inset, got %q", lines[2])
	}
	clipped := overlay("12345678", "WWWW", 6, 0)
	if ansi.Strip(clipped) != "123456WW" {
		t.Fatalf("clamp right edge, got %q", clipped)
	}
	if ansi.StringWidth(clipped) != 8 {
		t.Fatalf("clamped width %d", ansi.StringWidth(clipped))
	}
}

func assertSlantShadow(t *testing.T, name, box string) {
	t.Helper()
	lines := strings.Split(box, "\n")
	if len(lines) < 4 {
		t.Fatalf("%s: too short:\n%s", name, ansi.Strip(box))
	}
	plain := make([]string, len(lines))
	for i, l := range lines {
		plain[i] = strings.ReplaceAll(ansi.Strip(l), overlaySkip, " ")
	}
	for i, l := range plain {
		if strings.ContainsAny(l, "▝▖▗▘") {
			t.Fatalf("%s: row %d has a quarter block:\n%s", name, i, strings.Join(plain, "\n"))
		}
	}
	cardW := ansi.StringWidth(plain[0])
	if w := ansi.StringWidth(plain[1]); w != cardW+1 {
		t.Fatalf("%s: side shadow should start on the second row, width %d want %d", name, w, cardW+1)
	}
	raw := lines[len(lines)-1]
	if !strings.HasPrefix(ansi.Strip(raw), strings.Repeat(overlaySkip, popupShadowInset)) {
		t.Fatalf("%s: bottom shadow should start at inset %d: %q", name, popupShadowInset, raw)
	}
	if w := ansi.StringWidth(plain[len(plain)-1]); w != cardW+1 {
		t.Fatalf("%s: bottom shadow ends at col %d, want %d", name, w, cardW+1)
	}
}

func visualIndex(s, sub string) int {
	i := strings.Index(s, sub)
	if i < 0 {
		return -1
	}
	return ansi.StringWidth(s[:i])
}
