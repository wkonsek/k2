package kube

import (
	"strings"
	"testing"
)

func TestParseHelmSearch(t *testing.T) {
	out := `NAME                   	CHART VERSION	APP VERSION	DESCRIPTION
kafbat-ui/kafka-ui     	1.4.0        	v1.2.0     	A UI for Kafka
kafbat-ui/kafka-ui     	1.3.1        	v1.1.0     	A UI for Kafka
bitnami/nginx          	18.2.0       	1.27.0     	nginx
`
	cs := ParseHelmSearch(out)
	if len(cs) != 3 || cs[0].Name != "kafbat-ui/kafka-ui" || cs[0].Version != "1.4.0" || cs[2].Name != "bitnami/nginx" {
		t.Fatalf("%+v", cs)
	}
	names := ChartNames(cs)
	if strings.Join(names, " ") != "bitnami/nginx kafbat-ui/kafka-ui" {
		t.Fatalf("%v", names)
	}
	vers := ChartVersions(cs, "kafbat-ui/kafka-ui")
	if strings.Join(vers, " ") != "1.4.0 1.3.1" {
		t.Fatalf("%v", vers)
	}
}

func TestManifestKindCounts(t *testing.T) {
	man := `---
kind: Service
metadata:
  name: ui
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: ui
---
kind: Deployment
metadata:
  name: worker
`
	if got := ManifestKindCounts(man); got != "Service ×1 · Deployment ×2" {
		t.Fatalf("%q", got)
	}
	if ManifestKindCounts("") != "no resources" {
		t.Fatal("empty")
	}
}

func TestHelmApplyArgs(t *testing.T) {
	got := strings.Join(HelmApplyArgs(false, "ui", "kafbat-ui/kafka-ui", "1.4.0", "kafka", true, "values.yaml", "/kc", "dev"), " ")
	want := "install ui kafbat-ui/kafka-ui -n kafka --kubeconfig /kc --kube-context dev --version 1.4.0 -f values.yaml --create-namespace"
	if got != want {
		t.Fatalf("%q", got)
	}
	up := strings.Join(HelmApplyArgs(true, "ui", "kafbat-ui/kafka-ui", "", "kafka", true, "", "/kc", "dev"), " ")
	if !strings.HasPrefix(up, "upgrade ui ") || strings.Contains(up, "--create-namespace") || strings.Contains(up, "--version") || strings.Contains(up, "-f ") {
		t.Fatalf("upgrade %q", up)
	}
	tpl := strings.Join(HelmTemplateArgs("ui", "kafbat-ui/kafka-ui", "1.4.0", "kafka", "v.yaml", "/kc", "dev"), " ")
	if !strings.HasPrefix(tpl, "template ui ") || !strings.Contains(tpl, "--version 1.4.0") {
		t.Fatalf("template %q", tpl)
	}
}

func TestUpgradeDiffUsesManifest(t *testing.T) {
	cur := HelmRelease{Name: "ui", Namespace: "kafka", Revision: 1, Chart: "kafka-ui-1.3.1", Manifest: "---\nkind: Service\nmetadata:\n  name: ui\n"}
	d := UpgradeDiff(cur, "---\nkind: Service\nmetadata:\n  name: ui\n---\nkind: Deployment\nmetadata:\n  name: ui\n", "kafbat-ui/kafka-ui", "1.4.0", nil)
	if !strings.Contains(d, "Deployment/ui") || !strings.Contains(d, "added") {
		t.Fatalf("%s", d)
	}
}

func TestUpgradeDiffShowsValuesEdits(t *testing.T) {
	cur := HelmRelease{
		Name: "ui", Namespace: "kafka", Revision: 1, Chart: "kafka-ui-1.6.6",
		Config:   map[string]any{"yamlApplicationConfig": map[string]any{"auth": map[string]any{"type": "disabled"}}},
		Manifest: "---\nkind: ConfigMap\nmetadata:\n  name: ui-fromvalues\n  labels:\n    helm.sh/chart: kafka-ui-1.6.6\ndata:\n  config.yml: |\n    auth:\n      type: disabled\n",
	}
	same := UpgradeDiff(cur, cur.Manifest, "kafbat-ui/kafka-ui", "1.6.5", cur.Config)
	if !strings.Contains(same, "# values (user-supplied): unchanged") {
		t.Fatalf("same values:\n%s", same)
	}
	next := map[string]any{"yamlApplicationConfig": map[string]any{"auth": map[string]any{"type": "login"}}}
	changed := UpgradeDiff(cur, "---\nkind: ConfigMap\nmetadata:\n  name: ui-fromvalues\n  labels:\n    helm.sh/chart: kafka-ui-1.6.5\ndata:\n  config.yml: |\n    auth:\n      type: login\n", "kafbat-ui/kafka-ui", "1.6.5", next)
	if strings.Contains(changed, "# values (user-supplied): unchanged") || !strings.Contains(changed, "=== ~ values (user-supplied)") || !strings.Contains(changed, "+    type: login") {
		t.Fatalf("edited values:\n%s", changed)
	}
}

func TestValuesSection(t *testing.T) {
	added := ValuesSection(nil, map[string]any{"replicas": 2}, true)
	if !strings.Contains(added, "=== + values (user-supplied) (added)") || !strings.Contains(added, "+replicas: 2") {
		t.Fatalf("added:\n%s", added)
	}
	old := map[string]any{"replicas": 3}
	same := ValuesSection(old, old, false)
	if !strings.Contains(same, "# values (user-supplied): unchanged") {
		t.Fatalf("same:\n%s", same)
	}
	changed := ValuesSection(old, map[string]any{"replicas": 9}, false)
	if !strings.Contains(changed, "=== ~ values (user-supplied)") || !strings.Contains(changed, "-replicas: 3") || !strings.Contains(changed, "+replicas: 9") {
		t.Fatalf("changed:\n%s", changed)
	}
}

func TestParseHelmSearchJSON(t *testing.T) {
	out := `[{"name":"jetstack/cert-manager","version":"v1.22.0","app_version":"v1.22.0","description":"cm"},
{"name":"jetstack/cert-manager","version":"v1.21.3","app_version":"v1.21.3","description":"cm"},
{"name":"jetstack/cert-manager","version":"v1.22.0-devel","app_version":"v1.22.0","description":"dev"},
{"name":"other/cert-manager","version":"v1.20.0","app_version":"v1.20.0","description":"other"}]`
	cs := ParseHelmSearchJSON(out)
	if len(cs) != 4 || cs[0].Name != "jetstack/cert-manager" || cs[0].Version != "v1.22.0" {
		t.Fatalf("%+v", cs)
	}
	vers := StableChartVersions(cs, "jetstack/cert-manager")
	if strings.Join(vers, " ") != "v1.22.0 v1.21.3" {
		t.Fatalf("%v", vers)
	}
	ref, ok := PickChartRef(cs, "cert-manager", "v1.21.3")
	if !ok || ref != "jetstack/cert-manager" {
		t.Fatalf("prefer installed %q %v", ref, ok)
	}
	ref, ok = PickChartRef(cs, "cert-manager", "v9.9.9")
	if !ok || ref != "jetstack/cert-manager" {
		t.Fatalf("fallback %q %v", ref, ok)
	}
	if _, ok := PickChartRef(cs, "nginx", ""); ok {
		t.Fatal("no nginx")
	}
	if table := ParseHelmSearchJSON("NAME\tCHART VERSION\nbitnami/nginx\t18.2.0\n"); len(table) != 1 || table[0].Name != "bitnami/nginx" {
		t.Fatalf("table fallback %+v", table)
	}
}

func TestSplitChartRevAndCompare(t *testing.T) {
	name, ver := SplitChartRev("cert-manager-v1.21.3")
	if name != "cert-manager" || ver != "v1.21.3" {
		t.Fatalf("%s %s", name, ver)
	}
	name, ver = SplitChartRev("nginx-1.4.0")
	if name != "nginx" || ver != "1.4.0" {
		t.Fatalf("%s %s", name, ver)
	}
	name, ver = SplitChartRev("cert-manager")
	if name != "cert-manager" || ver != "" {
		t.Fatalf("%s %s", name, ver)
	}
	if !LooksLikeChartRev("cert-manager-v1.21.3") || LooksLikeChartRev("jetstack/cert-manager") || LooksLikeChartRev("cert-manager") {
		t.Fatal("LooksLikeChartRev")
	}
	if !IsChartRef("jetstack/cert-manager") || !IsChartRef("oci://ghcr.io/foo/bar") || IsChartRef("cert-manager-v1.21.3") || IsChartRef("cert-manager") {
		t.Fatal("IsChartRef")
	}
	if CompareChartVersion("v1.22.0", "v1.21.3") <= 0 || CompareChartVersion("1.4.0", "1.4.0") != 0 || CompareChartVersion("1.2.0", "v1.10.0") >= 0 {
		t.Fatal("compare")
	}
	if NewestChartVersion([]string{"v1.21.3", "v1.22.0-devel", "v1.22.0", "v1.20.0"}) != "v1.22.0" {
		t.Fatal("newest")
	}
	if ParseHelmChartVersion("apiVersion: v2\nname: cm\nversion: v1.22.0\n") != "v1.22.0" {
		t.Fatal("show chart")
	}
}
