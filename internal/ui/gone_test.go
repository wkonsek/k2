package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestRemovedKubeconfigTurnsPaneRed(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	m := homeShotModel(t, 140, 40)
	kc := filepath.Join(t.TempDir(), "k2")
	body := "apiVersion: v1\nkind: Config\ncontexts:\n- name: kind-k2\n  context: {cluster: c, user: u}\n"
	if err := os.WriteFile(kc, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	m.kubeconfig, m.context, m.namespace = kc, "kind-k2", ""
	m.stage = "nav"
	m.refreshGone()
	if m.goneReason() != "" {
		t.Fatalf("present file reported gone: %q", m.goneReason())
	}
	if err := os.Remove(kc); err != nil {
		t.Fatal(err)
	}
	m.refreshGone()
	if m.goneReason() != "kubeconfig removed" {
		t.Fatalf("reason %q", m.goneReason())
	}
	if m.homeCardTone() != toneErr {
		t.Fatalf("home tone %v", m.homeCardTone())
	}
	view := m.View()
	plain := ansi.Strip(view)
	for _, want := range []string{"kubeconfig removed", "pick a kubeconfig", "gone"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q:\n%s", want, plain)
		}
	}
	if m.kubeconfig != kc || m.context != "kind-k2" {
		t.Fatal("pane switched away")
	}
	writeKindShot(t, "k2-kubeconfig-gone.ansi", m)

	if err := os.WriteFile(kc, []byte(strings.ReplaceAll(body, "kind-k2", "kind-other")), 0o600); err != nil {
		t.Fatal(err)
	}
	m.refreshGone()
	if m.goneReason() != "context removed" {
		t.Fatalf("context reason %q", m.goneReason())
	}
}

func TestUnseenKubeconfigIsNotGone(t *testing.T) {
	m := homeShotModel(t, 120, 30)
	m.kubeconfig, m.context = filepath.Join(t.TempDir(), "never"), "x"
	m.refreshGone()
	if m.goneReason() != "" {
		t.Fatalf("never-seen file reported %q", m.goneReason())
	}
}

func TestHomeHidesRawKlogStatus(t *testing.T) {
	m := homeShotModel(t, 140, 40)
	m.stage = "nav"
	raw := `E1204 23:04:58.863123 217922 memcache.go:361] "Couldn't get current server API group list" err="Get \"http://localhost:8080/api?timeout=32s\": dial tcp [::1]:8080: connect: connection refused"`
	m.status = raw
	plain := ansi.Strip(m.View())
	if strings.Contains(plain, "memcache.go") || !strings.Contains(plain, "api unreachable") {
		t.Fatalf("raw klog in home:\n%s", plain)
	}
	kc := filepath.Join(t.TempDir(), "k2")
	m.kubeconfig, m.context = kc, "kind-k2"
	m.goneSeen = map[string]bool{infoKey(kc, "kind-k2"): true}
	m.refreshGone()
	plain = ansi.Strip(m.View())
	if strings.Contains(plain, "memcache.go") || !strings.Contains(plain, "kubeconfig removed") {
		t.Fatalf("gone status:\n%s", plain)
	}
}
