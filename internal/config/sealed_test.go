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
	if def := Default().SealedSecrets; !reflect.DeepEqual(def, SealedSecrets{Scope: "cluster-wide"}) {
		t.Fatalf("default %+v", def)
	}
}

func TestSealedSecretsWarnings(t *testing.T) {
	for in, want := range map[string]string{
		"sealed_secrets: nope\n":                    "sealed_secrets: expected a mapping",
		"sealed_secrets:\n  scope: global\n":        `sealed_secrets.scope: "global" is not one of strict, namespace-wide, cluster-wide (using cluster-wide)`,
		"sealed_secrets:\n  cert: [a, b]\n":         "sealed_secrets.cert: expected a single value",
		"sealed_secrets:\n  namespace: x\n":         `sealed_secrets: unknown setting "namespace" (have cert, certs, controller_namespace, controller_name, controllers, scope)`,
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
	if c, _ := Parse([]byte("sealed_secrets:\n  scope: global\n")); c.SealedSecrets.Scope != "cluster-wide" {
		t.Errorf("scope %q", c.SealedSecrets.Scope)
	}
}

func TestSealedSecretsPerContextMaps(t *testing.T) {
	home, _ := os.UserHomeDir()
	c, w := Parse([]byte("sealed_secrets:\n  cert: ~/certs/default.crt\n  certs:\n    staging-eu-1: ~/certs/staging.crt\n    prod-eu-1: /etc/prod.crt\n  controllers:\n    prod-eu-1: sealed-secrets/sealed-secrets-controller\n    staging-eu-1: platform\n"))
	if len(w) != 0 {
		t.Fatalf("warnings %v", w)
	}
	ss := c.SealedSecrets
	if ss.CertFor("staging-eu-1") != filepath.Join(home, "certs", "staging.crt") || ss.CertFor("prod-eu-1") != "/etc/prod.crt" || ss.CertFor("kind-dev") != filepath.Join(home, "certs", "default.crt") {
		t.Fatalf("certs %+v", ss.Certs)
	}
	if got := ss.ControllerFor("prod-eu-1"); got != (SealControllerRef{Namespace: "sealed-secrets", Name: "sealed-secrets-controller"}) {
		t.Fatalf("prod controller %+v", got)
	}
	if got := ss.ControllerFor("staging-eu-1"); got != (SealControllerRef{Namespace: "platform"}) {
		t.Fatalf("staging controller %+v", got)
	}
	if got := ss.ControllerFor("kind-dev"); got != (SealControllerRef{}) {
		t.Fatalf("default controller %+v", got)
	}
	choices := ss.CertChoices()
	if len(choices) != 3 || choices[0].Context != "prod-eu-1" || choices[1].Context != "staging-eu-1" || choices[2].Context != "" {
		t.Fatalf("choices %+v", choices)
	}
}

func TestSealedSecretsMapWarnings(t *testing.T) {
	for in, want := range map[string]string{
		"sealed_secrets:\n  certs: nope\n":               "sealed_secrets.certs: expected a mapping of context to value",
		"sealed_secrets:\n  certs:\n    a: \"\"\n":       "sealed_secrets.certs.a: empty (ignored)",
		"sealed_secrets:\n  controllers:\n    a: /svc\n": "sealed_secrets.controllers.a: \"/svc\" is not a namespace or namespace/service (ignored)",
		"sealed_secrets:\n  controllers: [a]\n":          "sealed_secrets.controllers: expected a mapping of context to value",
	} {
		_, w := Parse([]byte(in))
		if got := strings.Join(w, "\n"); !strings.Contains(got, want) {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
