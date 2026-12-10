package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSealedSecretsSection(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	c, w := Parse([]byte("sealed_secrets:\n  cert: ~/certs/ss.pem\n  controller_namespace: platform\n  controller_name: ss\n  scope: cluster-wide\n"))
	if len(w) != 0 {
		t.Fatalf("warnings %v", w)
	}
	want := SealedSecrets{Cert: filepath.Join(home, "certs", "ss.pem"), ControllerNamespace: "platform", ControllerName: "ss", Scope: "cluster-wide"}
	if !reflect.DeepEqual(c.SealedSecrets, want) {
		t.Fatalf("got %+v", c.SealedSecrets)
	}
	if def := Default().SealedSecrets; def != (SealedSecrets{Scope: "strict"}) {
		t.Fatalf("default %+v", def)
	}
}

func TestSealedSecretsWarnings(t *testing.T) {
	for in, want := range map[string]string{
		"sealed_secrets: nope\n":                    "sealed_secrets: expected a mapping",
		"sealed_secrets:\n  scope: global\n":        `sealed_secrets.scope: "global" is not one of strict, namespace-wide, cluster-wide (using strict)`,
		"sealed_secrets:\n  cert: [a, b]\n":         "sealed_secrets.cert: expected a single value",
		"sealed_secrets:\n  namespace: x\n":         `sealed_secrets: unknown setting "namespace" (have cert, controller_namespace, controller_name, scope)`,
		"keys:\n  seal: s\n":                        "keys.seal: s is already used by shell (using I)",
		"keys:\n  seal_save: w\n":                   "keys.seal_save: w is already used by wrap (using s)",
		"keys:\n  seal: [ctrl+k]\n  seal_save: z\n": "",
	} {
		c, w := Parse([]byte(in))
		got := strings.Join(w, "\n")
		if want == "" {
			if got != "" || !reflect.DeepEqual(c.Keys.Seal, Binding{"ctrl+k"}) {
				t.Errorf("%q: warnings %q seal %v", in, got, c.Keys.Seal)
			}
			continue
		}
		if !strings.Contains(got, want) {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	if c, _ := Parse([]byte("sealed_secrets:\n  scope: global\n")); c.SealedSecrets.Scope != "strict" {
		t.Errorf("scope %q", c.SealedSecrets.Scope)
	}
}
