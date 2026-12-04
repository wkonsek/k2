package kube

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigGone(t *testing.T) {
	dir := t.TempDir()
	kc := filepath.Join(dir, "dev")
	body := "apiVersion: v1\nkind: Config\ncontexts:\n- name: kind-dev\n  context: {cluster: c, user: u}\n"
	if err := os.WriteFile(kc, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ConfigGone(kc, "kind-dev"); got != "" {
		t.Fatalf("present: %q", got)
	}
	if got := ConfigGone(kc, "kind-prod"); got != ContextGone {
		t.Fatalf("missing context: %q", got)
	}
	if got := ConfigGone(filepath.Join(dir, "nope"), "kind-dev"); got != KubeconfigGone {
		t.Fatalf("missing file: %q", got)
	}
	if got := ConfigGone(filepath.Join(dir, "nope")+string(os.PathListSeparator)+kc, "kind-dev"); got != "" {
		t.Fatalf("list with one present: %q", got)
	}
	if got := ConfigGone("", "x"); got != "" {
		t.Fatalf("empty: %q", got)
	}
	if err := os.WriteFile(kc, []byte(":\n\t- broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ConfigGone(kc, "kind-dev"); got != "" {
		t.Fatalf("unparsable should not claim gone: %q", got)
	}
}
