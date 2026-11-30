package ui

import (
	"strings"
	"testing"
)

func TestColonQAndQuitQuitK2(t *testing.T) {
	for _, raw := range []string{"q", ":q", "Q", "quit", ":quit"} {
		m := newTestModel(t, testEnv(t), nil)
		next, cmd := m.runCommand(raw)
		got := next.(model)
		if !got.quitting || !isQuit(cmd) {
			t.Fatalf("%q: quitting %v quitcmd %v status %q", raw, got.quitting, cmd != nil && isQuit(cmd), got.status)
		}
		if got.asking() != "" || len(got.panes) != 1 {
			t.Fatalf("%q: confirm %q panes %d", raw, got.asking(), len(got.panes))
		}
	}

	m := newTestModel(t, testEnv(t), nil)
	m = press(t, m, ":", "q", "enter")
	if !m.quitting {
		t.Fatalf("typed :q: quitting %v status %q", m.quitting, m.status)
	}
}

func TestColonXClosesPaneLikePrefixX(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	next, cmd := m.runCommand("x")
	got := next.(model)
	if got.status != "last pane" || got.quitting || (cmd != nil && isQuit(cmd)) || got.asking() != "" || got.stage == "contexts" {
		t.Fatalf("last pane: status %q quitting %v confirm %q stage %q", got.status, got.quitting, got.asking(), got.stage)
	}

	m = press(t, m, "ctrl+a", "v")
	if len(m.tabIDs()) != 2 {
		t.Fatalf("split: panes %d", len(m.tabIDs()))
	}
	next, cmd = m.runCommand(":x")
	got = next.(model)
	if got.asking() != "✗ close pane" || got.quitting || (cmd != nil && isQuit(cmd)) || len(got.tabIDs()) != 2 {
		t.Fatalf("ask: confirm %q quitting %v panes %d", got.asking(), got.quitting, len(got.tabIDs()))
	}
	m = press(t, got, "n")
	if m.asking() != "" || len(m.tabIDs()) != 2 || m.quitting {
		t.Fatalf("cancel: confirm %q panes %d quit %v", m.asking(), len(m.tabIDs()), m.quitting)
	}

	next, _ = m.runCommand("x")
	m = press(t, next.(model), "y")
	if m.asking() != "" || len(m.tabIDs()) != 1 || m.quitting {
		t.Fatalf("yes: confirm %q panes %d quit %v", m.asking(), len(m.tabIDs()), m.quitting)
	}

	m = press(t, m, "ctrl+a", "v")
	m = press(t, m, ":", "x", "enter")
	if m.asking() != "✗ close pane" || m.quitting || len(m.tabIDs()) != 2 {
		t.Fatalf("typed :x: confirm %q panes %d quit %v", m.asking(), len(m.tabIDs()), m.quitting)
	}
	m = press(t, m, "y")
	if len(m.tabIDs()) != 1 || m.quitting {
		t.Fatalf("typed :x yes: panes %d quit %v", len(m.tabIDs()), m.quitting)
	}
}

func TestColonContextStillOpensThePicker(t *testing.T) {
	m := newTestModel(t, testEnv(t), contextCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	for _, raw := range []string{"context", "ctx", ":ctx"} {
		next, _ := m.runCommand(raw)
		got := next.(model)
		if got.stage != "contexts" || got.quitting || got.asking() != "" {
			t.Fatalf("%q: stage %q quitting %v confirm %q", raw, got.stage, got.quitting, got.asking())
		}
	}
}

func TestColonQAndXInCompletion(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	got := strings.Join(m.cmdCandidates("q"), " ")
	if !strings.Contains(got, "q") || !strings.Contains(got, "quit") {
		t.Fatalf("q candidates %q", got)
	}
	got = strings.Join(m.cmdCandidates("x"), " ")
	if !strings.Contains(got, "x") {
		t.Fatalf("x candidates %q", got)
	}
}
