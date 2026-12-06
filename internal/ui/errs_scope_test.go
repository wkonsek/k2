package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestErrorTileIgnoresOtherContext(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.context = "kind-k2"
	m.noteErrAt("kind-ec2", "memcache.go:381 Couldn't get current server API group list err=the server has asked for the client to provide credentials\n\nerror: You must be logged in to the server")
	m.noteErrAt("kind-ec2", "error: You must be logged in to the server")
	if n := errorTileMain(m); n != 0 {
		t.Fatalf("kind-k2 tile %d, want 0", n)
	}
	if m.homeErrorsHint() != "" {
		t.Fatalf("hint shown for another context: %q", m.homeErrorsHint())
	}
	if m.lastErr.text != "" {
		t.Fatalf("lastErr leaked: %q ctx %q", m.lastErr.text, m.lastErr.ctx)
	}
	next, _ := m.openLastErr()
	m = next.(model)
	if m.dlg != nil {
		t.Fatalf("popup opened for another context: %+v", m.dlg)
	}

	m.context = "kind-ec2"
	m.syncLastErr()
	if n := errorTileMain(m); n != 1 {
		t.Fatalf("kind-ec2 tile %d, want 1", n)
	}
	if !strings.Contains(m.lastErr.text, "You must be logged in") {
		t.Fatalf("lastErr %q", m.lastErr.text)
	}
	next, _ = m.openLastErr()
	m = next.(model)
	if m.dlg == nil || m.dlg.act != "error" {
		t.Fatal("popup not open")
	}
	view := ansi.Strip(m.dialogBox(80))
	if !strings.Contains(view, "kind-ec2") || strings.Contains(view, "kind-k2") {
		t.Fatalf("popup:\n%s", view)
	}
	if !strings.Contains(view, "1/1") {
		t.Fatalf("count:\n%s", view)
	}
}

func TestGlobalErrorsShowInEveryContext(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.context = "kind-k2"
	m.noteGlobalErr("clipboard empty")
	m.noteErrAt("kind-ec2", "api unauthorized")
	if n := errorTileMain(m); n != 1 {
		t.Fatalf("kind-k2 tile %d, want 1 global", n)
	}
	if m.lastErr.ctx != "" || m.lastErr.text != "clipboard empty" {
		t.Fatalf("lastErr %+v", m.lastErr)
	}
	next, _ := m.openLastErr()
	m = next.(model)
	view := ansi.Strip(m.dialogBox(80))
	if !strings.Contains(view, "global") || !strings.Contains(view, "clipboard empty") {
		t.Fatalf("kind-k2 popup:\n%s", view)
	}
	if strings.Contains(view, "api unauthorized") || strings.Contains(view, "kind-ec2") {
		t.Fatalf("other context leaked into popup:\n%s", view)
	}

	m.context = "kind-ec2"
	m.syncLastErr()
	if n := errorTileMain(m); n != 2 {
		t.Fatalf("kind-ec2 tile %d, want global+local", n)
	}
	if m.lastErr.ctx != "kind-ec2" {
		t.Fatalf("lastErr should be latest visible, got %+v", m.lastErr)
	}
	next, _ = m.openLastErr()
	m = next.(model)
	view = ansi.Strip(m.dialogBox(80))
	if !strings.Contains(view, "kind-ec2") || !strings.Contains(view, "2/2") {
		t.Fatalf("kind-ec2 popup:\n%s", view)
	}
	next, _ = m.errorKey("[")
	m = next.(model)
	view = ansi.Strip(m.dialogBox(80))
	if !strings.Contains(view, "global") || !strings.Contains(view, "clipboard empty") {
		t.Fatalf("[ should show global:\n%s", view)
	}

	next, _ = m.openErrLog(true)
	m = next.(model)
	if !strings.Contains(m.logText, "kind-ec2") || !strings.Contains(m.logText, "global") || !strings.Contains(m.logText, "api unauthorized") {
		t.Fatalf("a all:\n%s", m.logText)
	}
}

func TestClusterBirthDropsOldContextErrors(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.cfg.UI.ErrorTTL = 0
	born := now().Add(-3 * time.Minute)
	m.context = "kind-k2"
	m.noteErrAt("kind-k2", "old cluster error")
	m.errLog[len(m.errLog)-1].at = born.Add(-time.Minute)
	m.noteGlobalErr("old global")
	m.errLog[len(m.errLog)-1].at = born.Add(-time.Minute)
	m.noteErrAt("kind-k2", "new cluster error")
	m.noteClusterSince("/kc", "kind-k2", born)
	if n := errorTileMain(m); n != 2 {
		t.Fatalf("tile %d, want global+new, log=%+v", n, m.errLog)
	}
	for _, e := range m.errLog {
		if e.text == "old cluster error" {
			t.Fatalf("old cluster error kept: %+v", m.errLog)
		}
	}
	var sawGlobal bool
	for _, e := range m.visibleErrs() {
		if e.ctx == "" && e.text == "old global" {
			sawGlobal = true
		}
	}
	if !sawGlobal {
		t.Fatalf("global dropped by cluster birth: %+v", m.visibleErrs())
	}
}

func TestErrorTTLDropsGlobalToo(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.cfg.UI.ErrorTTL = time.Hour
	m.context = "kind-k2"
	m.noteGlobalErr("stale global")
	m.errLog[len(m.errLog)-1].at = now().Add(-2 * time.Hour)
	m.noteErrAt("kind-k2", "stale cluster")
	m.errLog[len(m.errLog)-1].at = now().Add(-2 * time.Hour)
	m.noteErrAt("kind-k2", "fresh")
	m.pruneErrs()
	if len(m.errLog) != 1 || m.errLog[0].text != "fresh" {
		t.Fatalf("after ttl: %+v", m.errLog)
	}
	if m.lastErr.text != "fresh" {
		t.Fatalf("lastErr %q", m.lastErr.text)
	}
}

func TestClearKeyDropsVisibleKeepsOtherContext(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.context = "kind-k2"
	m.noteGlobalErr("clipboard empty")
	m.noteErrAt("kind-k2", "list pods failed")
	m.noteErrAt("kind-ec2", "api unauthorized")
	next, _ := m.openLastErr()
	m = next.(model)
	next, cmd := m.errorKey("c")
	m = next.(model)
	if cmd == nil {
		t.Fatal("expected a toast cmd")
	}
	if m.dlg != nil {
		t.Fatal("popup should close")
	}
	if len(m.visibleErrs()) != 0 || m.lastErr.text != "" {
		t.Fatalf("visible remain: %+v last=%q", m.visibleErrs(), m.lastErr.text)
	}
	if len(m.errLog) != 1 || m.errLog[0].ctx != "kind-ec2" {
		t.Fatalf("other context lost: %+v", m.errLog)
	}
	m.context = "kind-ec2"
	m.syncLastErr()
	if n := errorTileMain(m); n != 1 || !strings.Contains(m.lastErr.text, "api unauthorized") {
		t.Fatalf("kind-ec2 after clear: tile %d last %q", n, m.lastErr.text)
	}
}

func TestNoteErrAtTagsOtherPaneContext(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.context = "kind-k2"
	m.errLineAt("kind-ec2", errors.New("watch failed: unauthorized"))
	if n := errorTileMain(m); n != 0 {
		t.Fatalf("focused tile %d", n)
	}
	if m.lastErr.text != "" {
		t.Fatalf("lastErr set from other pane: %+v", m.lastErr)
	}
	if len(m.errLog) != 1 || m.errLog[0].ctx != "kind-ec2" {
		t.Fatalf("tagged %+v", m.errLog)
	}
}

func TestErrorCapIsPerContext(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.context = "kind-k2"
	for i := 0; i < errCap+5; i++ {
		m.noteErrAt("kind-k2", "k2 err")
		m.noteErrAt("kind-ec2", "ec2 err")
	}
	m.noteGlobalErr("global")
	var nK2, nEC2, nG int
	for _, e := range m.errLog {
		switch e.ctx {
		case "kind-k2":
			nK2++
		case "kind-ec2":
			nEC2++
		case "":
			nG++
		}
	}
	if nK2 != errCap || nEC2 != errCap || nG != 1 {
		t.Fatalf("caps k2=%d ec2=%d global=%d, cap %d, total %d", nK2, nEC2, nG, errCap, len(m.errLog))
	}
}

func TestErrorsScopeShot(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	end := time.Date(2026, 12, 6, 0, 30, 0, 0, time.Local)
	old := now
	now = func() time.Time { return end }
	t.Cleanup(func() { now = old })

	m := homeShotModel(t, 140, 52)
	m.context = "kind-k2"
	m.cfg.UI.ErrorTTL = 0
	m.errLog = []lastErr{
		{text: "memcache.go:381 Couldn't get current server API group list\nerror: You must be logged in to the server", ctx: "kind-ec2", at: end.Add(-3 * time.Minute)},
		{text: "list pods failed: forbidden", ctx: "kind-k2", at: end.Add(-20 * time.Second)},
		{text: "copy failed: wl-copy not found", ctx: "", at: end.Add(-5 * time.Second)},
	}
	m.syncLastErr()
	next, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 52})
	m = next.(model)
	plain := ansi.Strip(m.View())
	if !strings.Contains(plain, "errors") {
		t.Fatalf("home:\n%s", plain)
	}
	if n := errorTileMain(m); n != 2 {
		t.Fatalf("scoped tile %d, want 2 (kind-k2 + global)", n)
	}
	writeKindShot(t, "k2-errors-home.ansi", m)

	next, _ = m.openLastErr()
	m = next.(model)
	next, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 52})
	m = next.(model)
	plain = ansi.Strip(m.View())
	if !strings.Contains(plain, "✗ last error") || !strings.Contains(plain, "global") || strings.Contains(plain, "kind-ec2") {
		t.Fatalf("popup:\n%s", plain)
	}
	if !strings.Contains(plain, "copy failed") {
		t.Fatalf("missing global text:\n%s", plain)
	}
	if !strings.Contains(plain, "c clear") {
		t.Fatalf("hint missing c clear:\n%s", plain)
	}
	writeKindShot(t, "k2-errors-popup.ansi", m)
}

func errorTileMain(m model) int {
	for _, tle := range m.homeCountTiles() {
		if tle.ID == "errors" {
			return tle.Main
		}
	}
	return -1
}
