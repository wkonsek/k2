package ui

import (
	"fmt"
	"strings"
	"testing"

	"k2/internal/forward"

	"github.com/charmbracelet/x/ansi"
)

func TestStripForwardsCapped(t *testing.T) {
	for _, n := range []int{0, 1, 4, 5, 6, 9} {
		m := placedModel(t, "bottom", 240, 40)
		m.context = "orchard-lab"
		m.forwards = nil
		for i := 0; i < n; i++ {
			m.forwards = append(m.forwards, forward.Forward{Local: fmt.Sprint(8080 + i), Remote: fmt.Sprint(80 + i), Pod: fmt.Sprintf("api-%d", i), Namespace: "shop"})
		}
		m.refit()
		lines := m.stripFwds(stripFwds, m.stripRows())
		want := min(n, 4)
		extra := 0
		if n > 4 {
			extra = 1
		}
		if n == 0 {
			if len(lines) != 0 {
				t.Fatalf("n=0: %d lines", len(lines))
			}
			continue
		}
		if len(lines) != 1+want+extra {
			t.Fatalf("n=%d: %d forward lines, want %d", n, len(lines), 1+want+extra)
		}
		if extra == 1 {
			if got := ansi.Strip(lines[len(lines)-1]); got != fmt.Sprintf("+%d more", n-4) {
				t.Fatalf("n=%d: last line %q", n, got)
			}
		}
		_, _, panelH := m.layout()
		if panelH != 34 {
			t.Fatalf("n=%d: panel height %d, want 34", n, panelH)
		}
		if !strings.Contains(ansi.Strip(m.View()), "orchard-lab") {
			t.Fatal("context missing")
		}
	}
}
