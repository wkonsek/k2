package ui

import "testing"

func TestEnvClassesBoundaries(t *testing.T) {
	cases := []struct {
		in   string
		want []envClass
	}{
		{"overlays/dev", []envClass{envDev}},
		{"overlays/development", []envClass{envDev}},
		{"developer", nil},
		{"overlays/preprod", []envClass{envPreprod}},
		{"overlays/pre-prod", []envClass{envPreprod}},
		{"overlays/prod", []envClass{envProd}},
		{"overlays/production", []envClass{envProd}},
		{"overlays/staging", []envClass{envStage}},
		{"overlays/stage", []envClass{envStage}},
		{"overlays/test", []envClass{envTest}},
		{"overlays/qa", []envClass{envQA}},
		{"kind-dev", []envClass{envDev}},
	}
	for _, c := range cases {
		got := envClasses(c.in)
		if len(got) != len(c.want) {
			t.Fatalf("%q: got %v want %v", c.in, got, c.want)
		}
		for _, w := range c.want {
			if !got[w] {
				t.Fatalf("%q: got %v want %v", c.in, got, c.want)
			}
		}
	}
}

func TestKustEnvMismatchBothDirections(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.context = "kind-dev"
	if got := m.kustEnvWarning("/repo/overlays/preprod"); got == "" {
		t.Fatal("dev context and preprod path should warn")
	}
	if got := m.kustEnvWarning("/repo/overlays/prod"); got == "" {
		t.Fatal("dev context and prod path should warn")
	}
	if got := m.kustEnvWarning("/repo/overlays/staging"); got == "" {
		t.Fatal("dev context and staging path should warn")
	}
	if got := m.kustEnvWarning("/repo/overlays/dev"); got != "" {
		t.Fatalf("same env warned: %q", got)
	}

	m.context = "prod-eu-1"
	if got := m.kustEnvWarning("/repo/overlays/dev"); got == "" {
		t.Fatal("prod context and dev path should warn")
	}
	m.context = "preprod-eu"
	if got := m.kustEnvWarning("/repo/overlays/development"); got == "" {
		t.Fatal("preprod context and dev path should warn")
	}
	m.context = "kind-lab"
	if got := m.kustEnvWarning("/repo/overlays/prod"); got != "" {
		t.Fatalf("no env in context should not warn: %q", got)
	}
}

func TestKustEnvUsesProdList(t *testing.T) {
	cfg := testEnv(t)
	cfg.Prod = []string{"live-eu"}
	m := newTestModel(t, cfg, nil)
	m.context = "live-eu"
	if got := m.kustEnvWarning("/repo/overlays/dev"); got == "" {
		t.Fatal("configured production context and dev path should warn")
	}
}
