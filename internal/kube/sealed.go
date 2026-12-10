package kube

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"k2/internal/shell"

	"gopkg.in/yaml.v3"
)

const (
	SealStrict        = "strict"
	SealNamespaceWide = "namespace-wide"
	SealClusterWide   = "cluster-wide"

	sealSessionKeyBytes = 32
	sealedAPIVersion    = "bitnami.com/v1alpha1"
	sealNamespaceWide   = "sealedsecrets.bitnami.com/namespace-wide"
	sealClusterWide     = "sealedsecrets.bitnami.com/cluster-wide"
	sealManaged         = "sealedsecrets.bitnami.com/managed"
	lastApplied         = "kubectl.kubernetes.io/last-applied-configuration"
)

var SealScopes = []string{SealStrict, SealNamespaceWide, SealClusterWide}

func sealAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func sealLabel(scope, ns, name string) []byte {
	switch scope {
	case SealClusterWide:
		return nil
	case SealNamespaceWide:
		return []byte(ns)
	}
	return []byte(ns + "/" + name)
}

func HybridEncrypt(rnd io.Reader, pub *rsa.PublicKey, plaintext, label []byte) ([]byte, error) {
	session := make([]byte, sealSessionKeyBytes)
	if _, err := io.ReadFull(rnd, session); err != nil {
		return nil, err
	}
	wrapped, err := rsa.EncryptOAEP(sha256.New(), rnd, pub, session, label)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 2, 2+len(wrapped)+len(plaintext)+32)
	binary.BigEndian.PutUint16(out, uint16(len(wrapped)))
	out = append(out, wrapped...)
	aead, err := sealAEAD(session)
	if err != nil {
		return nil, err
	}
	return aead.Seal(out, make([]byte, aead.NonceSize()), plaintext, nil), nil
}

func ParseSealCert(data []byte) (*rsa.PublicKey, error) {
	rest := data
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		var pub any
		var err error
		switch block.Type {
		case "CERTIFICATE":
			var cert *x509.Certificate
			if cert, err = x509.ParseCertificate(block.Bytes); err == nil {
				pub = cert.PublicKey
			}
		case "PUBLIC KEY":
			pub, err = x509.ParsePKIXPublicKey(block.Bytes)
		case "RSA PUBLIC KEY":
			pub, err = x509.ParsePKCS1PublicKey(block.Bytes)
		default:
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("cannot read the certificate: %v", err)
		}
		if key, ok := pub.(*rsa.PublicKey); ok {
			return key, nil
		}
		return nil, fmt.Errorf("the certificate has no RSA key (sealed-secrets uses RSA)")
	}
	return nil, fmt.Errorf("no PEM certificate found")
}

func ValidSealScope(s string) bool {
	for _, v := range SealScopes {
		if s == v {
			return true
		}
	}
	return false
}

func SealSecret(raw []byte, ns string, pub *rsa.PublicKey, scope string, rnd io.Reader) (string, error) {
	var sec struct {
		Kind       string `json:"kind"`
		Type       string `json:"type"`
		Immutable  bool   `json:"immutable"`
		Data       map[string]string
		StringData map[string]string `json:"stringData"`
		Metadata   struct {
			Name        string            `json:"name"`
			Namespace   string            `json:"namespace"`
			Labels      map[string]string `json:"labels"`
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(raw, &sec); err != nil {
		return "", fmt.Errorf("cannot read secret")
	}
	if sec.Kind != "" && sec.Kind != "Secret" {
		return "", fmt.Errorf("not a secret: %s", sec.Kind)
	}
	name := sec.Metadata.Name
	if sec.Metadata.Namespace != "" {
		ns = sec.Metadata.Namespace
	}
	if name == "" || ns == "" {
		return "", fmt.Errorf("the secret has no name or namespace")
	}
	if scope == "" {
		scope = SealStrict
	}
	if !ValidSealScope(scope) {
		return "", fmt.Errorf("unknown scope %q (have %s)", scope, strings.Join(SealScopes, ", "))
	}
	plain := map[string][]byte{}
	for k, v := range sec.Data {
		b, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			return "", fmt.Errorf("data %q is not base64", k)
		}
		plain[k] = b
	}
	for k, v := range sec.StringData {
		plain[k] = []byte(v)
	}
	if len(plain) == 0 {
		return "", fmt.Errorf("the secret has no data to seal")
	}
	label := sealLabel(scope, ns, name)
	enc := map[string]any{}
	for k, v := range plain {
		ct, err := HybridEncrypt(rnd, pub, v, label)
		if err != nil {
			return "", fmt.Errorf("cannot encrypt %q: %v", k, err)
		}
		enc[k] = base64.StdEncoding.EncodeToString(ct)
	}
	ann := map[string]any{}
	for k, v := range sec.Metadata.Annotations {
		if k != lastApplied && k != sealManaged {
			ann[k] = v
		}
	}
	scopeKey := ""
	switch scope {
	case SealNamespaceWide:
		scopeKey = sealNamespaceWide
	case SealClusterWide:
		scopeKey = sealClusterWide
	}
	if scopeKey != "" {
		ann[scopeKey] = "true"
	}
	tmplMeta := map[string]any{"name": name, "namespace": ns}
	if len(sec.Metadata.Labels) > 0 {
		tmplMeta["labels"] = sec.Metadata.Labels
	}
	if len(ann) > 0 {
		tmplMeta["annotations"] = ann
	}
	tmpl := map[string]any{"metadata": tmplMeta}
	if sec.Type != "" {
		tmpl["type"] = sec.Type
	}
	if sec.Immutable {
		tmpl["immutable"] = true
	}
	meta := map[string]any{"name": name, "namespace": ns}
	if scopeKey != "" {
		meta["annotations"] = map[string]any{scopeKey: "true"}
	}
	doc := map[string]any{
		"apiVersion": sealedAPIVersion,
		"kind":       "SealedSecret",
		"metadata":   meta,
		"spec":       map[string]any{"encryptedData": enc, "template": tmpl},
	}
	var buf bytes.Buffer
	e := yaml.NewEncoder(&buf)
	e.SetIndent(2)
	if err := e.Encode(doc); err != nil {
		return "", err
	}
	if err := e.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

type SealController struct {
	Namespace, Name, Port string
}

func (s SealController) String() string { return s.Namespace + "/" + s.Name }

func (s SealController) CertPath() string {
	return "/api/v1/namespaces/" + s.Namespace + "/services/http:" + s.Name + ":" + s.Port + "/proxy/v1/cert.pem"
}

type sealService struct {
	Metadata struct {
		Name      string            `json:"name"`
		Namespace string            `json:"namespace"`
		Labels    map[string]string `json:"labels"`
	} `json:"metadata"`
	Spec struct {
		Ports []struct {
			Name string `json:"name"`
			Port int    `json:"port"`
		} `json:"ports"`
	} `json:"spec"`
}

func parseSealServices(raw []byte) ([]sealService, error) {
	var list struct {
		Items []sealService `json:"items"`
		sealService
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("cannot read services")
	}
	if list.Items != nil {
		return list.Items, nil
	}
	if list.Metadata.Name != "" {
		return []sealService{list.sealService}, nil
	}
	return nil, nil
}

func (s sealService) port() string {
	for _, p := range s.Spec.Ports {
		if p.Name == "http" {
			return "http"
		}
	}
	for _, p := range s.Spec.Ports {
		if p.Port == 8080 {
			return "8080"
		}
	}
	if len(s.Spec.Ports) > 0 {
		return fmt.Sprint(s.Spec.Ports[0].Port)
	}
	return ""
}

func (s sealService) rank() int {
	name := s.Metadata.Name
	if strings.Contains(name, "metrics") || s.port() == "" {
		return -1
	}
	switch {
	case name == "sealed-secrets-controller":
		return 3
	case name == "sealed-secrets":
		return 2
	case s.Metadata.Labels["app.kubernetes.io/name"] == "sealed-secrets" || s.Metadata.Labels["name"] == "sealed-secrets-controller":
		return 1
	}
	return -1
}

func pickSealService(items []sealService, ns, name string) (SealController, int) {
	var best *sealService
	found := 0
	for i := range items {
		it := &items[i]
		if (ns != "" && it.Metadata.Namespace != ns) || (name != "" && it.Metadata.Name != name) {
			continue
		}
		r := it.rank()
		if name != "" && r < 0 && !strings.Contains(it.Metadata.Name, "metrics") && it.port() != "" {
			r = 1
		}
		if r < 0 {
			continue
		}
		found++
		if best == nil || r > best.rank() || (r == best.rank() && it.Metadata.Namespace+"/"+it.Metadata.Name < best.Metadata.Namespace+"/"+best.Metadata.Name) {
			best = it
		}
	}
	if best == nil {
		return SealController{}, 0
	}
	return SealController{Namespace: best.Metadata.Namespace, Name: best.Metadata.Name, Port: best.port()}, found
}

type SealConfig struct {
	CertFile        string
	Namespace, Name string
	Scope           string
	CertLabel       string
}

type SealResult struct {
	YAML   string
	Source string
	Others []string
}

func (c Client) kubectlOut(args ...string) ([]byte, error) {
	res := c.Run.Run(shell.Request{Name: "kubectl", Args: args})
	if res.Err != nil {
		return nil, fmt.Errorf("%s", shell.FailText(append(append([]byte(nil), res.Stderr...), res.Stdout...), res.Err))
	}
	return res.Stdout, nil
}

func (c Client) FindSealController(kubeconfig, context, ns, name string) (SealController, []string, error) {
	kc := []string{"--kubeconfig", kubeconfig, "--context", context}
	if ns != "" && name != "" {
		out, err := c.kubectlOut(append([]string{"get", "service", name, "-n", ns, "-o", "json"}, kc...)...)
		if err != nil {
			return SealController{}, nil, fmt.Errorf("service %s/%s: %v", ns, name, err)
		}
		items, err := parseSealServices(out)
		if err != nil {
			return SealController{}, nil, err
		}
		ctl, _ := pickSealService(items, ns, name)
		if ctl.Name == "" {
			return SealController{}, nil, fmt.Errorf("service %s/%s has no port to reach the controller on", ns, name)
		}
		return ctl, nil, nil
	}
	scope := []string{"--all-namespaces"}
	if ns != "" {
		scope = []string{"-n", ns}
	}
	for _, sel := range []string{"app.kubernetes.io/name=sealed-secrets", "name=sealed-secrets-controller", ""} {
		args := append([]string{"get", "services"}, scope...)
		if sel != "" {
			args = append(args, "-l", sel)
		}
		out, err := c.kubectlOut(append(append(args, "-o", "json"), kc...)...)
		if err != nil {
			return SealController{}, nil, err
		}
		items, err := parseSealServices(out)
		if err != nil {
			return SealController{}, nil, err
		}
		if ctl, n := pickSealService(items, ns, name); n > 0 {
			var others []string
			for _, it := range items {
				if o, _ := pickSealService([]sealService{it}, ns, name); o.Name != "" && o != ctl {
					others = append(others, o.String())
				}
			}
			sort.Strings(others)
			return ctl, others, nil
		}
	}
	return SealController{}, nil, c.noSealController(kubeconfig, context, ns)
}

const sealHint = "set sealed_secrets.controller_namespace and controller_name, or sealed_secrets.cert to a local certificate file (kubeseal --fetch-cert > cert.pem)"

func (c Client) noSealController(kubeconfig, context, ns string) error {
	scope := []string{"--all-namespaces"}
	if ns != "" {
		scope = []string{"-n", ns}
	}
	args := append([]string{"get", "deployments"}, scope...)
	args = append(args, "-l", "app.kubernetes.io/name=sealed-secrets", "-o", "jsonpath={range .items[*]}{.metadata.namespace}/{.metadata.name} {end}",
		"--kubeconfig", kubeconfig, "--context", context)
	if out, err := c.kubectlOut(args...); err == nil {
		if found := strings.Fields(string(out)); len(found) > 0 {
			return fmt.Errorf("found deployment %s in %s but no service to reach it: %s", found[0], context, sealHint)
		}
	}
	return fmt.Errorf("no sealed-secrets controller service found in %s: %s", context, sealHint)
}

func (c Client) FetchSealCert(kubeconfig, context string, ctl SealController) ([]byte, error) {
	out, err := c.kubectlOut("get", "--raw", ctl.CertPath(), "--kubeconfig", kubeconfig, "--context", context)
	if err != nil {
		return nil, fmt.Errorf("cannot fetch the certificate from %s: %v (%s)", ctl, err, sealHint)
	}
	return out, nil
}

func (c Client) SealSecretFor(kubeconfig, context, ns, name string, cfg SealConfig) (SealResult, error) {
	raw, err := c.kubectlOut("get", "secret", name, "-n", ns, "-o", "json", "--kubeconfig", kubeconfig, "--context", context)
	if err != nil {
		return SealResult{}, err
	}
	var certPEM []byte
	var res SealResult
	if cfg.CertFile != "" {
		certPEM, err = os.ReadFile(cfg.CertFile)
		if err != nil {
			return SealResult{}, fmt.Errorf("sealed_secrets.cert: %v", err)
		}
		res.Source = "certificate " + or(cfg.CertLabel, cfg.CertFile)
	} else {
		ctl, others, err := c.FindSealController(kubeconfig, context, cfg.Namespace, cfg.Name)
		if err != nil {
			return SealResult{}, err
		}
		if certPEM, err = c.FetchSealCert(kubeconfig, context, ctl); err != nil {
			return SealResult{}, err
		}
		res.Source = "controller " + ctl.String() + " in " + context
		res.Others = others
	}
	pub, err := ParseSealCert(certPEM)
	if err != nil {
		return SealResult{}, fmt.Errorf("%s: %v", res.Source, err)
	}
	res.YAML, err = SealSecret(raw, ns, pub, cfg.Scope, rand.Reader)
	return res, err
}

func (c Client) ApplyYAML(kubeconfig, context, doc string) (string, error) {
	res := c.Run.Run(shell.Request{Name: "kubectl", Args: []string{"apply", "-f", "-", "--kubeconfig", kubeconfig, "--context", context},
		Stdin: doc, Combined: true})
	if res.Err != nil {
		return "", fmt.Errorf("%s", shell.FailText(res.Stdout, res.Err))
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}
