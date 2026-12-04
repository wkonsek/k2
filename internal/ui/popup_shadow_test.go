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
	foot := -1
	for i := title + 1; i < len(lines); i++ {
		if strings.Contains(lines[i], "▖") {
			foot = i
			break
		}
	}
	if foot < 0 {
		t.Fatalf("bottom shadow not found:\n%s", plain)
	}
	start := visualIndex(lines[foot], "▖")
	if start != cardLeft+popupShadowInset {
		t.Fatalf("bottom shadow starts at col %d, want card left %d + inset %d\n title %q\n foot  %q", start, cardLeft, popupShadowInset, lines[title], lines[foot])
	}
	end := visualIndex(lines[foot], "▗")
	if end < start {
		t.Fatalf("missing outer corner on foot: %q", lines[foot])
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
	if strings.ContainsAny(plain[0], "▝▖▗▘") {
		t.Fatalf("%s: title row should have no shadow glyph:\n%s", name, plain[0])
	}
	if !strings.Contains(plain[1], "▝") {
		t.Fatalf("%s: side shadow should start on the second row with ▝:\n%s", name, strings.Join(plain, "\n"))
	}
	foot := plain[len(plain)-1]
	if !strings.Contains(foot, "▖") || !strings.Contains(foot, "▗") {
		t.Fatalf("%s: bottom shadow should use ▖…▗, got %q", name, foot)
	}
	lead := visualIndex(foot, "▖")
	if lead != popupShadowInset {
		t.Fatalf("%s: bottom shadow starts at col %d, want inset %d: %q", name, lead, popupShadowInset, foot)
	}
	cardW := ansi.StringWidth(plain[0])
	end := visualIndex(foot, "▗")
	if end+1 != cardW+popupShadowExtend {
		t.Fatalf("%s: bottom shadow ends at col %d, want card %d + extend %d: %q", name, end+1, cardW, popupShadowExtend, foot)
	}
}

func visualIndex(s, sub string) int {
	i := strings.Index(s, sub)
	if i < 0 {
		return -1
	}
	return ansi.StringWidth(s[:i])
}
