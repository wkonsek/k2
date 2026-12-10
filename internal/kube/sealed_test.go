package kube

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k2/internal/shell"

	"gopkg.in/yaml.v3"
)

func controllerDecrypt(priv *rsa.PrivateKey, ciphertext, label []byte) ([]byte, error) {
	if len(ciphertext) < 2 {
		return nil, fmt.Errorf("short ciphertext")
	}
	rsaLen := int(binary.BigEndian.Uint16(ciphertext))
	if len(ciphertext) < rsaLen+2 {
		return nil, fmt.Errorf("short ciphertext")
	}
	rsaCiphertext := ciphertext[2 : rsaLen+2]
	aesCiphertext := ciphertext[rsaLen+2:]
	session, err := rsa.DecryptOAEP(sha256.New(), nil, priv, rsaCiphertext, label)
	if err != nil {
		return nil, err
	}
	aead, err := sealAEAD(session)
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, make([]byte, aead.NonceSize()), aesCiphertext, nil)
}

func sealTestKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "sealed-secret", Organization: []string{"sealed-secret"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageEncipherOnly,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return priv, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

const sealInput = `{"apiVersion":"v1","kind":"Secret","type":"kubernetes.io/basic-auth","immutable":true,
 "metadata":{"name":"db","namespace":"shop","uid":"u-1","resourceVersion":"9","creationTimestamp":"2026-10-22T10:00:00Z",
  "labels":{"app":"web"},
  "annotations":{"kubectl.kubernetes.io/last-applied-configuration":"{}","sealedsecrets.bitnami.com/managed":"true","team":"core"}},
 "data":{"username":"YWRtaW4=","password":"aHVudGVyMg==","blob":"AAEC/w=="}}`

type sealedDoc struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Metadata   struct {
		Name        string            `yaml:"name"`
		Namespace   string            `yaml:"namespace"`
		Annotations map[string]string `yaml:"annotations"`
	} `yaml:"metadata"`
	Spec struct {
		EncryptedData map[string]string `yaml:"encryptedData"`
		Template      struct {
			Metadata struct {
				Name        string            `yaml:"name"`
				Namespace   string            `yaml:"namespace"`
				Labels      map[string]string `yaml:"labels"`
				Annotations map[string]string `yaml:"annotations"`
			} `yaml:"metadata"`
			Type      string `yaml:"type"`
			Immutable bool   `yaml:"immutable"`
		} `yaml:"template"`
	} `yaml:"spec"`
}

func sealAndParse(t *testing.T, scope string) (*rsa.PrivateKey, sealedDoc, string) {
	t.Helper()
	priv, _ := sealTestKey(t)
	out, err := SealSecret([]byte(sealInput), "", &priv.PublicKey, scope, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var doc sealedDoc
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return priv, doc, out
}

func TestSealSecretControllerCanDecryptStrict(t *testing.T) {
	priv, doc, out := sealAndParse(t, "")
	if doc.APIVersion != "bitnami.com/v1alpha1" || doc.Kind != "SealedSecret" || doc.Metadata.Name != "db" || doc.Metadata.Namespace != "shop" {
		t.Fatalf("header %+v", doc)
	}
	if len(doc.Metadata.Annotations) != 0 {
		t.Fatalf("strict scope has annotations %v", doc.Metadata.Annotations)
	}
	want := map[string]string{"username": "admin", "password": "hunter2", "blob": "\x00\x01\x02\xff"}
	if len(doc.Spec.EncryptedData) != len(want) {
		t.Fatalf("keys %v", doc.Spec.EncryptedData)
	}
	for k, plain := range want {
		ct, err := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData[k])
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		got, err := controllerDecrypt(priv, ct, []byte("shop/db"))
		if err != nil || string(got) != plain {
			t.Fatalf("%s: got %q err %v", k, got, err)
		}
		if _, err := controllerDecrypt(priv, ct, []byte("shop/other")); err == nil {
			t.Fatalf("%s decrypts under another name", k)
		}
		if _, err := controllerDecrypt(priv, ct, []byte("shop")); err == nil {
			t.Fatalf("%s decrypts with the namespace-wide label", k)
		}
		if binary.BigEndian.Uint16(ct) != 256 || len(ct) != 2+256+len(plain)+16 {
			t.Fatalf("%s layout: len %d prefix %d", k, len(ct), binary.BigEndian.Uint16(ct))
		}
	}
	tm := doc.Spec.Template
	if tm.Type != "kubernetes.io/basic-auth" || !tm.Immutable || tm.Metadata.Name != "db" || tm.Metadata.Namespace != "shop" || tm.Metadata.Labels["app"] != "web" {
		t.Fatalf("template %+v", tm)
	}
	if len(tm.Metadata.Annotations) != 1 || tm.Metadata.Annotations["team"] != "core" {
		t.Fatalf("template annotations %v", tm.Metadata.Annotations)
	}
	for _, leak := range []string{"hunter2", "YWRtaW4", "resourceVersion", "uid", "last-applied"} {
		if strings.Contains(out, leak) {
			t.Fatalf("output leaks %q:\n%s", leak, out)
		}
	}
}

func TestSealSecretScopes(t *testing.T) {
	priv, doc, _ := sealAndParse(t, SealNamespaceWide)
	ct, _ := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["password"])
	if got, err := controllerDecrypt(priv, ct, []byte("shop")); err != nil || string(got) != "hunter2" {
		t.Fatalf("namespace-wide: %q %v", got, err)
	}
	if doc.Metadata.Annotations["sealedsecrets.bitnami.com/namespace-wide"] != "true" || len(doc.Metadata.Annotations) != 1 {
		t.Fatalf("annotations %v", doc.Metadata.Annotations)
	}
	if got := doc.Spec.Template.Metadata.Annotations; got["sealedsecrets.bitnami.com/namespace-wide"] != "true" || got["team"] != "core" {
		t.Fatalf("template annotations %v", got)
	}
	priv, doc, _ = sealAndParse(t, SealClusterWide)
	ct, _ = base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["password"])
	if got, err := controllerDecrypt(priv, ct, nil); err != nil || string(got) != "hunter2" {
		t.Fatalf("cluster-wide: %q %v", got, err)
	}
	if doc.Metadata.Annotations["sealedsecrets.bitnami.com/cluster-wide"] != "true" || len(doc.Metadata.Annotations) != 1 {
		t.Fatalf("annotations %v", doc.Metadata.Annotations)
	}
}

func TestSealSecretUsesFreshSessionKeys(t *testing.T) {
	_, doc, _ := sealAndParse(t, "")
	seen := map[string]bool{}
	for _, v := range doc.Spec.EncryptedData {
		seen[v[:40]] = true
	}
	if len(seen) != len(doc.Spec.EncryptedData) {
		t.Fatal("two values share a prefix")
	}
}

func TestSealSecretStringDataAndFallbackNamespace(t *testing.T) {
	priv, _ := sealTestKey(t)
	in := `{"kind":"Secret","metadata":{"name":"cfg"},"stringData":{"token":"abc"}}`
	out, err := SealSecret([]byte(in), "ops", &priv.PublicKey, "", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var doc sealedDoc
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	ct, _ := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["token"])
	if got, err := controllerDecrypt(priv, ct, []byte("ops/cfg")); err != nil || string(got) != "abc" || doc.Metadata.Namespace != "ops" {
		t.Fatalf("got %q %v ns %q", got, err, doc.Metadata.Namespace)
	}
}

func TestSealSecretRejects(t *testing.T) {
	priv, _ := sealTestKey(t)
	for name, in := range map[string]string{
		"junk":      "nope",
		"configmap": `{"kind":"ConfigMap","metadata":{"name":"a","namespace":"b"}}`,
		"no data":   `{"kind":"Secret","metadata":{"name":"a","namespace":"b"}}`,
		"no name":   `{"kind":"Secret","metadata":{"namespace":"b"},"data":{"a":"Yg=="}}`,
		"bad b64":   `{"kind":"Secret","metadata":{"name":"a","namespace":"b"},"data":{"a":"!!"}}`,
	} {
		if _, err := SealSecret([]byte(in), "", &priv.PublicKey, "", rand.Reader); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := SealSecret([]byte(sealInput), "", &priv.PublicKey, "everywhere", rand.Reader); err == nil {
		t.Error("unknown scope accepted")
	}
}

func TestParseSealCert(t *testing.T) {
	priv, certPEM := sealTestKey(t)
	pub, err := ParseSealCert([]byte("junk before\n" + certPEM))
	if err != nil || !pub.Equal(&priv.PublicKey) {
		t.Fatalf("certificate: %v", err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	pub, err = ParseSealCert(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	if err != nil || !pub.Equal(&priv.PublicKey) {
		t.Fatalf("public key: %v", err)
	}
	for _, bad := range []string{"", "not pem", "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"} {
		if _, err := ParseSealCert([]byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func sealSvc(ns, name string, labels map[string]string, ports ...string) string {
	var ps []string
	for _, p := range ports {
		n, port, _ := strings.Cut(p, ":")
		ps = append(ps, fmt.Sprintf(`{"name":%q,"port":%s}`, n, port))
	}
	lb := "{}"
	if labels != nil {
		parts := []string{}
		for k, v := range labels {
			parts = append(parts, fmt.Sprintf("%q:%q", k, v))
		}
		lb = "{" + strings.Join(parts, ",") + "}"
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"labels":%s},"spec":{"ports":[%s]}}`, name, ns, lb, strings.Join(ps, ","))
}

func sealCluster(t *testing.T, certPEM string, svcs map[string][]string) (*shell.Fake, Client) {
	t.Helper()
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		j := strings.Join(r.Args, " ")
		switch {
		case strings.HasPrefix(j, "get secret db "):
			return shell.OK(sealInput)
		case strings.HasPrefix(j, "get --raw "):
			path := r.Args[2]
			if strings.Contains(path, "/services/http:sealed-secrets-controller:http/proxy/v1/cert.pem") ||
				strings.Contains(path, "/namespaces/sealed/services/http:ss:8080/proxy/v1/cert.pem") {
				return shell.OK(certPEM)
			}
			return shell.Fail(1, "Error from server (NotFound): "+path)
		case strings.HasPrefix(j, "get services "):
			key := "all"
			for _, sel := range []string{"app.kubernetes.io/name=sealed-secrets", "name=sealed-secrets-controller"} {
				if strings.Contains(j, "-l "+sel) {
					key = sel
				}
			}
			if strings.Contains(j, "-n ") {
				key += "@" + r.Args[3]
			}
			return shell.OK(`{"items":[` + strings.Join(svcs[key], ",") + `]}`)
		case strings.HasPrefix(j, "get service "):
			ns, name := r.Args[4], r.Args[2]
			for _, group := range svcs {
				for _, s := range group {
					if strings.Contains(s, fmt.Sprintf(`"name":%q,"namespace":%q`, name, ns)) {
						return shell.OK(s)
					}
				}
			}
			return shell.Fail(1, `Error from server (NotFound): services "`+name+`" not found`)
		case strings.HasPrefix(j, "get deployments "):
			return shell.OK(svcs["deployments"][0])
		}
		return shell.Fail(1, "not in this test: "+j)
	}}
	return f, New(f)
}

func TestSealSecretForFindsControllerByLabel(t *testing.T) {
	priv, certPEM := sealTestKey(t)
	lbl := map[string]string{"app.kubernetes.io/name": "sealed-secrets"}
	_, c := sealCluster(t, certPEM, map[string][]string{
		"app.kubernetes.io/name=sealed-secrets": {
			sealSvc("kube-system", "sealed-secrets-controller-metrics", lbl, "metrics:8081"),
			sealSvc("kube-system", "sealed-secrets-controller", lbl, "http:8080"),
			sealSvc("extra", "sealed-secrets", lbl, "http:8080"),
		},
	})
	res, err := c.SealSecretFor("/kc", "kind-dev", "shop", "db", SealConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "controller kube-system/sealed-secrets-controller in kind-dev" || len(res.Others) != 1 || res.Others[0] != "extra/sealed-secrets" {
		t.Fatalf("source %q others %v", res.Source, res.Others)
	}
	var doc sealedDoc
	if err := yaml.Unmarshal([]byte(res.YAML), &doc); err != nil {
		t.Fatal(err)
	}
	ct, _ := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["password"])
	if got, err := controllerDecrypt(priv, ct, []byte("shop/db")); err != nil || string(got) != "hunter2" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestFindSealControllerFallsBackToNames(t *testing.T) {
	_, certPEM := sealTestKey(t)
	f, c := sealCluster(t, certPEM, map[string][]string{
		"all": {sealSvc("web", "web", nil, "http:80"), sealSvc("sealed", "ss", nil, "x:8080"), sealSvc("flux", "sealed-secrets", nil, "http:8080")},
	})
	ctl, _, err := c.FindSealController("/kc", "kind-dev", "", "")
	if err != nil || ctl.String() != "flux/sealed-secrets" || ctl.Port != "http" {
		t.Fatalf("%v %v", ctl, err)
	}
	if n := len(f.Calls()); n != 3 {
		t.Fatalf("%d lookups, want label, label, all", n)
	}
	ctl, _, err = c.FindSealController("/kc", "kind-dev", "sealed", "ss")
	if err != nil || ctl.CertPath() != "/api/v1/namespaces/sealed/services/http:ss:8080/proxy/v1/cert.pem" {
		t.Fatalf("%v %v", ctl, err)
	}
}

func TestFindSealControllerNamespaceOverrideOnly(t *testing.T) {
	_, certPEM := sealTestKey(t)
	_, c := sealCluster(t, certPEM, map[string][]string{
		"all@platform": {sealSvc("platform", "sealed-secrets", nil, "http:8080")},
	})
	ctl, _, err := c.FindSealController("/kc", "kind-dev", "platform", "")
	if err != nil || ctl.String() != "platform/sealed-secrets" {
		t.Fatalf("%v %v", ctl, err)
	}
}

func TestSealSecretForNoControllerSuggestsConfig(t *testing.T) {
	_, certPEM := sealTestKey(t)
	_, c := sealCluster(t, certPEM, map[string][]string{"all": {sealSvc("web", "web", nil, "http:80")}, "deployments": {""}})
	_, err := c.SealSecretFor("/kc", "kind-dev", "shop", "db", SealConfig{})
	if err == nil || !strings.Contains(err.Error(), "no sealed-secrets controller service found in kind-dev") || !strings.Contains(err.Error(), "sealed_secrets.cert") || !strings.Contains(err.Error(), "controller_namespace") {
		t.Fatalf("got %v", err)
	}
	_, c = sealCluster(t, certPEM, map[string][]string{"all": {}, "deployments": {"flux/sealed-secrets "}})
	_, err = c.SealSecretFor("/kc", "kind-dev", "shop", "db", SealConfig{})
	if err == nil || !strings.Contains(err.Error(), "found deployment flux/sealed-secrets") {
		t.Fatalf("got %v", err)
	}
}

func TestSealSecretForCertFetchFailureSuggestsConfig(t *testing.T) {
	_, certPEM := sealTestKey(t)
	_, c := sealCluster(t, certPEM, map[string][]string{"all": {sealSvc("odd", "sealed-secrets", nil, "http:8080")}})
	_, err := c.SealSecretFor("/kc", "kind-dev", "shop", "db", SealConfig{})
	if err == nil || !strings.Contains(err.Error(), "cannot fetch the certificate from odd/sealed-secrets") || !strings.Contains(err.Error(), "kubeseal --fetch-cert") {
		t.Fatalf("got %v", err)
	}
}

func TestSealSecretForOverrideMissingService(t *testing.T) {
	_, certPEM := sealTestKey(t)
	_, c := sealCluster(t, certPEM, nil)
	_, err := c.SealSecretFor("/kc", "kind-dev", "shop", "db", SealConfig{Namespace: "x", Name: "y"})
	if err == nil || !strings.Contains(err.Error(), "service x/y") {
		t.Fatalf("got %v", err)
	}
}

func TestSealSecretForLocalCertSkipsCluster(t *testing.T) {
	priv, certPEM := sealTestKey(t)
	path := filepath.Join(t.TempDir(), "cert.pem")
	if err := os.WriteFile(path, []byte(certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	f, c := sealCluster(t, "unused", nil)
	res, err := c.SealSecretFor("/kc", "kind-dev", "shop", "db", SealConfig{CertFile: path, CertLabel: "~/cert.pem", Scope: SealNamespaceWide})
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "certificate ~/cert.pem" {
		t.Fatalf("source %q", res.Source)
	}
	for _, call := range f.Calls() {
		if j := strings.Join(call.Args, " "); !strings.HasPrefix(j, "get secret db ") {
			t.Fatalf("touched the cluster: %s", j)
		}
	}
	var doc sealedDoc
	if err := yaml.Unmarshal([]byte(res.YAML), &doc); err != nil {
		t.Fatal(err)
	}
	ct, _ := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["username"])
	if got, err := controllerDecrypt(priv, ct, []byte("shop")); err != nil || string(got) != "admin" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestSealSecretForLocalCertErrors(t *testing.T) {
	f, c := sealCluster(t, "unused", nil)
	_ = f
	_, err := c.SealSecretFor("/kc", "kind-dev", "shop", "db", SealConfig{CertFile: filepath.Join(t.TempDir(), "missing.pem")})
	if err == nil || !strings.Contains(err.Error(), "sealed_secrets.cert") {
		t.Fatalf("got %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.pem")
	if err := os.WriteFile(bad, []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = c.SealSecretFor("/kc", "kind-dev", "shop", "db", SealConfig{CertFile: bad})
	if err == nil || !strings.Contains(err.Error(), "no PEM certificate") {
		t.Fatalf("got %v", err)
	}
}

func TestApplyYAML(t *testing.T) {
	var got shell.Request
	c := New(&shell.Fake{Handler: func(r shell.Request) shell.Result {
		got = r
		return shell.OK("sealedsecret.bitnami.com/db created\n")
	}})
	out, err := c.ApplyYAML("/kc", "kind-dev", "kind: SealedSecret\n")
	if err != nil || out != "sealedsecret.bitnami.com/db created" {
		t.Fatalf("%q %v", out, err)
	}
	if got.Stdin != "kind: SealedSecret\n" || strings.Join(got.Args, " ") != "apply -f - --kubeconfig /kc --context kind-dev" {
		t.Fatalf("request %+v", got)
	}
}
