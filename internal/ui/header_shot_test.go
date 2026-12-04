package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestHeaderCShots(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	wide := headerModel(t, "square", "top", 140, 40, false)
	plain := ansi.Strip(wide.View())
	for _, want := range []string{"kind-dev", "shop", healthMark, "Kubeconfig", "8080"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("wide header lacks %q:\n%s", want, plain)
		}
	}
	if dir := os.Getenv("K2_SHOT"); dir != "" {
		writeKindShot(t, "k2-header-c-wide.ansi", wide)
	}

	split := headerModel(t, "square", "top", 140, 40, true)
	if !strings.Contains(ansi.Strip(split.View()), "kind-dev") {
		t.Fatalf("split header:\n%s", ansi.Strip(split.View()))
	}
	if dir := os.Getenv("K2_SHOT"); dir != "" {
		writeKindShot(t, "k2-header-c-split.ansi", split)
	}
}
