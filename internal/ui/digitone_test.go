package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"k2/internal/kube"
)

func loneOneTinted(t *testing.T, name string, rows []string) {
	t.Helper()
	for _, r := range rows {
		plain := ansi.Strip(r)
		i := visualIndex(plain, "│")
		if i < 1 {
			continue
		}
		if !strings.Contains(plain, " │ ") {
			t.Fatalf("%s: 1 needs a space each side: %q", name, plain)
		}
		cell := ansi.Cut(r, i-1, i+2)
		if !strings.Contains(cell, "48;2;") {
			t.Fatalf("%s: 1 has no tinted block: %q", name, cell)
		}
		return
	}
	t.Fatalf("%s: no digit 1 found", name)
}

func TestLoneOneHasTintedBlock(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	one := kube.PulseTile{ID: "control-plane", Label: "control-plane", Main: 1, Healthy: 1, Total: 1}
	loneOneTinted(t, "kind", kindPulseDigits(one, 20))
	loneOneTinted(t, "home", kindPulseDigits(kube.PulseTile{ID: "nodes", Main: 1, Healthy: 1, Total: 1}, 16))
	loneOneTinted(t, "pulse", renderPulseTile(kube.PulseTile{ID: "nodes", Label: "nodes", Main: 1, Healthy: 1, Total: 1}, pulseTileExtra{}, 24, false, false, false, false, 0))
	loneOneTinted(t, "resource", renderPulseTile(kube.PulseTile{ID: "pvcissues", Label: "pvc issues", Main: 1, Alert: true, Total: 1}, pulseTileExtra{}, 24, true, false, false, false, 0))
}

func TestWarningsTileIsWarnTone(t *testing.T) {
	p := kube.ClusterPulse{Fetched: true, WarnKnown: true, WarnHour: 3}
	for _, tl := range p.Tiles() {
		if tl.ID == "events" {
			if got := pulseTileTone(tl); got != toneWarn {
				t.Fatalf("warnings tone %v, want warn", got)
			}
			return
		}
	}
	t.Fatal("no events tile")
}
