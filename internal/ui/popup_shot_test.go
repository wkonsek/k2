package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestPopupCardShots(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	del := openAllPods(t)
	del = selectRow(t, del, firstPodID(t, del))
	del = press(t, del, "ctrl+d")
	next, _ := del.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	del = next.(model)
	plain := ansi.Strip(del.View())
	if !strings.Contains(plain, "delete pod") || !strings.Contains(plain, "y / n") {
		t.Fatalf("delete pod shot:\n%s", plain)
	}
	writeKindShot(t, "k2-popup-delete-pod.ansi", del)

	kind := kindShotClusters(t)
	kind = press(t, kind, "ctrl+d")
	next, _ = kind.Update(tea.WindowSizeMsg{Width: 140, Height: 52})
	kind = next.(model)
	plain = ansi.Strip(kind.View())
	if !strings.Contains(plain, "kind delete") || !strings.Contains(plain, "y / n") {
		t.Fatalf("kind delete shot:\n%s", plain)
	}
	writeKindShot(t, "k2-popup-kind-delete.ansi", kind)

	theme := openAllPods(t)
	theme = pressSettle(t, theme, "ctrl+t")
	next, _ = theme.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	theme = next.(model)
	plain = ansi.Strip(theme.View())
	if theme.dlg == nil || theme.dlg.act != "theme" || !strings.Contains(plain, "theme") {
		t.Fatalf("theme picker shot:\n%s", plain)
	}
	writeKindShot(t, "k2-popup-theme.ansi", theme)
}

func firstPodID(t *testing.T, m model) string {
	t.Helper()
	if it, ok := m.content.SelectedItem().(item); ok && it.id != "" {
		return it.id
	}
	for _, raw := range m.content.Items() {
		if it, ok := raw.(item); ok && it.id != "" {
			return it.id
		}
	}
	t.Fatal("no pod row")
	return ""
}
