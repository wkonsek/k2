package ui

import (
	"strings"
	"testing"

	"k2/internal/shell"

	"github.com/charmbracelet/x/ansi"
)

const cartRoleJSON = `{
  "apiVersion":"rbac.authorization.k8s.io/v1",
  "kind":"Role",
  "metadata":{"name":"cart-reader","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},
  "spec":{"rules":[
    {"apiGroups":[""],"resources":["pods"],"verbs":["get","list"]},
    {"apiGroups":[""],"resources":["pods"],"verbs":["watch"]},
    {"apiGroups":[""],"resources":["pods/log"],"verbs":["get","list"]},
    {"apiGroups":["apps"],"resources":["deployments"],"verbs":["*"]},
    {"apiGroups":[""],"resources":["configmaps"],"resourceNames":["cart-config"],"verbs":["get"]},
    {"apiGroups":[""],"resources":["configmaps"],"resourceNames":["cart-config"],"verbs":["list"]},
    {"nonResourceURLs":["/healthz","/healthz/*"],"verbs":["get"]},
    {"apiGroups":["rbac.authorization.k8s.io"],"resources":["roles"],"verbs":["bind","escalate"]}
  ]}
}`

const cartBindingJSON = `{
  "apiVersion":"rbac.authorization.k8s.io/v1",
  "kind":"RoleBinding",
  "metadata":{"name":"cart-readers","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},
  "spec":{
    "roleRef":{"apiGroup":"rbac.authorization.k8s.io","kind":"Role","name":"cart-reader"},
    "subjects":[
      {"kind":"ServiceAccount","name":"cart","namespace":"shop"},
      {"kind":"Group","name":"shop-devs"}
    ]
  }
}`

const clusterEditJSON = `{
  "apiVersion":"rbac.authorization.k8s.io/v1",
  "kind":"ClusterRole",
  "metadata":{"name":"edit","creationTimestamp":"2026-10-22T10:00:00Z"},
  "spec":{"rules":[{"apiGroups":["*"],"resources":["*"],"verbs":["*"]}]}
}`

const clusterBindJSON = `{
  "apiVersion":"rbac.authorization.k8s.io/v1",
  "kind":"ClusterRoleBinding",
  "metadata":{"name":"edit","creationTimestamp":"2026-10-22T10:00:00Z"},
  "spec":{
    "roleRef":{"apiGroup":"rbac.authorization.k8s.io","kind":"ClusterRole","name":"edit"},
    "subjects":[{"kind":"Group","name":"system:authenticated"}]
  }
}`

func rbacCluster() *shell.Fake {
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		args := r.Args
		joined := strings.Join(args, " ")
		named := func(kind string) string {
			for i, a := range args {
				if (a == kind || strings.HasPrefix(a, kind+".")) && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
					return args[i+1]
				}
			}
			return ""
		}
		asYAML := strings.Contains(joined, "-o yaml")
		yamlOf := func(kind, name, raw string) shell.Result {
			if asYAML {
				return shell.OK("apiVersion: rbac.authorization.k8s.io/v1\nkind: " + kind + "\nmetadata:\n  name: " + name + "\n")
			}
			return shell.OK(raw)
		}
		switch {
		case strings.Contains(joined, "get roles"):
			if n := named("roles"); n == "cart-reader" {
				return yamlOf("Role", n, cartRoleJSON)
			}
			if named("roles") != "" {
				return shell.Fail(1, "not found")
			}
			return shell.OK(`{"items":[` + cartRoleJSON + `]}`)
		case strings.Contains(joined, "get rolebindings"):
			if n := named("rolebindings"); n == "cart-readers" {
				return yamlOf("RoleBinding", n, cartBindingJSON)
			}
			if named("rolebindings") != "" {
				return shell.Fail(1, "not found")
			}
			return shell.OK(`{"items":[` + cartBindingJSON + `]}`)
		case strings.Contains(joined, "get clusterroles"):
			if n := named("clusterroles"); n == "edit" {
				return yamlOf("ClusterRole", n, clusterEditJSON)
			}
			if named("clusterroles") != "" {
				return shell.Fail(1, "not found")
			}
			return shell.OK(`{"items":[` + clusterEditJSON + `]}`)
		case strings.Contains(joined, "get clusterrolebindings"):
			if n := named("clusterrolebindings"); n == "edit" {
				return yamlOf("ClusterRoleBinding", n, clusterBindJSON)
			}
			if named("clusterrolebindings") != "" {
				return shell.Fail(1, "not found")
			}
			return shell.OK(`{"items":[` + clusterBindJSON + `]}`)
		}
		return shell.Fail(1, "not in this test: "+joined)
	}}
}

func rbacResource(t *testing.T, m model, name string) item {
	t.Helper()
	for _, raw := range m.content.Items() {
		it := raw.(item)
		if len(it.cells) > 0 && it.cells[0] == name {
			return it
		}
	}
	var ids []string
	for _, raw := range m.content.Items() {
		it := raw.(item)
		if len(it.cells) > 0 {
			ids = append(ids, it.cells[0])
		}
	}
	t.Fatalf("no resource %q in %v", name, ids)
	return item{}
}

func openRBAC(t *testing.T, kind string) model {
	t.Helper()
	m := newTestModel(t, testEnv(t), rbacCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "dev", "shop"
	next, cmd := m.openResource(kind)
	m = settle(t, next.(model), cmd)
	if m.stage != "res" || len(m.content.Items()) == 0 {
		t.Fatalf("%s: stage %q items %d status %q", kind, m.stage, len(m.content.Items()), m.status)
	}
	return m
}

func TestRBACRoleColumnsAndRules(t *testing.T) {
	m := openRBAC(t, "roles")
	it := m.content.Items()[0].(item)
	heads := strings.Join(it.heads, " ")
	if !strings.Contains(heads, "NAME") || !strings.Contains(heads, "RULES") || !strings.Contains(heads, "AGE") {
		t.Fatalf("heads %q", heads)
	}
	rules, _ := cellOf(t, m, it.id, "RULES")
	if rules != "8" {
		t.Fatalf("RULES %q", rules)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "rules") || !strings.Contains(m.legend(), "yaml") {
		t.Fatalf("legend/view missing rules/yaml:\n%s\n%s", m.legend(), view)
	}

	m = pressSettle(t, m, "enter")
	if m.stage != "rbac" {
		t.Fatalf("enter: stage %q status %q", m.stage, m.status)
	}
	if len(m.content.Items()) == 0 {
		t.Fatalf("empty rules table status %q", m.status)
	}
	if title := tableHeader(m.content, m.vs); !strings.Contains(title, "RESOURCE") || !strings.Contains(title, "GET") || !strings.Contains(title, "EXTRAS") {
		t.Fatalf("rules header %q title %q", title, m.content.Title)
	}
	heads = strings.Join(m.content.Items()[0].(item).heads, " ")
	for _, col := range []string{"RESOURCE", "GET", "LIST", "WATCH", "CREATE", "EXTRAS"} {
		if !strings.Contains(heads, col) {
			t.Fatalf("rules heads %q missing %s", heads, col)
		}
	}
	pods := rbacResource(t, m, "pods")
	if !strings.Contains(strings.Join(pods.cells, " "), "✓") {
		t.Fatalf("pods marks %v", pods.cells)
	}
	dep := rbacResource(t, m, "deployments.apps")
	if dep.cells[1] != "*" || !strings.Contains(dep.cells[len(dep.cells)-1], "*") {
		t.Fatalf("deployments marks %v", dep.cells)
	}
	_ = rbacResource(t, m, "/healthz")

	m = pressSettle(t, m, "y")
	if m.stage != "yaml" || !strings.Contains(m.logText, "kind: Role") {
		t.Fatalf("yaml: stage %q text %q status %q", m.stage, m.logText, m.status)
	}
	m = pressSettle(t, m, "esc")
	if m.stage != "rbac" {
		t.Fatalf("esc from yaml: stage %q", m.stage)
	}
	m = pressSettle(t, m, "esc")
	if m.stage != "res" || m.kind != "roles" {
		t.Fatalf("esc from rules: stage %q kind %q", m.stage, m.kind)
	}
}

func TestRBACBindingOpensRole(t *testing.T) {
	m := openRBAC(t, "rolebindings")
	it := m.content.Items()[0].(item)
	heads := strings.Join(it.heads, " ")
	for _, col := range []string{"NAME", "ROLE", "KIND", "SUBJECTS", "AGE"} {
		if !strings.Contains(heads, col) {
			t.Fatalf("heads %q missing %s", heads, col)
		}
	}
	role, _ := cellOf(t, m, it.id, "ROLE")
	kind, _ := cellOf(t, m, it.id, "KIND")
	subs, _ := cellOf(t, m, it.id, "SUBJECTS")
	if role != "Role/cart-reader" || kind != "SvcAcct,Group" || !strings.Contains(subs, "shop/cart") || !strings.Contains(subs, "shop-devs") {
		t.Fatalf("role %q kind %q subjects %q", role, kind, subs)
	}

	m = pressSettle(t, m, "enter")
	if m.stage != "rbac" {
		t.Fatalf("enter: stage %q status %q", m.stage, m.status)
	}
	if m.kind != "roles" || m.vs.rbacName != "cart-reader" {
		t.Fatalf("resolved kind %q name %q", m.kind, m.vs.rbacName)
	}
	if !strings.Contains(m.vs.rbacHead, "Role/cart-reader") || !strings.Contains(m.vs.rbacHead, "shop/cart") {
		t.Fatalf("head %q status %q", m.vs.rbacHead, m.status)
	}
	_ = rbacResource(t, m, "pods")
	_ = rbacResource(t, m, "deployments.apps")

	m = pressSettle(t, m, "y")
	if m.stage != "yaml" || !strings.Contains(m.logText, "kind: Role") {
		t.Fatalf("yaml of role: stage %q text %q", m.stage, m.logText)
	}
	m = pressSettle(t, m, "esc")
	if m.stage != "rbac" {
		t.Fatalf("esc yaml: %q", m.stage)
	}
	m = pressSettle(t, m, "esc")
	if m.stage != "res" || m.kind != "rolebindings" {
		t.Fatalf("back to bindings: stage %q kind %q", m.stage, m.kind)
	}
}

func TestRBACClusterBindingOpensClusterRole(t *testing.T) {
	m := openRBAC(t, "clusterrolebindings")
	role, _ := cellOf(t, m, "edit", "ROLE")
	if role != "ClusterRole/edit" {
		t.Fatalf("ROLE %q", role)
	}
	m = pressSettle(t, m, "enter")
	if m.stage != "rbac" || m.kind != "clusterroles" || m.vs.rbacName != "edit" {
		t.Fatalf("stage %q kind %q name %q status %q", m.stage, m.kind, m.vs.rbacName, m.status)
	}
	found := false
	for _, raw := range m.content.Items() {
		it := raw.(item)
		if strings.Contains(strings.Join(it.cells, " "), "*") {
			found = true
			break
		}
	}
	if !found {
		var rows []string
		for _, raw := range m.content.Items() {
			rows = append(rows, strings.Join(raw.(item).cells, " "))
		}
		t.Fatalf("expected * marks in %v", rows)
	}
}

const realAPIRoleJSON = `{
  "apiVersion":"rbac.authorization.k8s.io/v1",
  "kind":"Role",
  "metadata":{"name":"dynamic-serving","namespace":"cert-manager","creationTimestamp":"2026-01-15T10:00:00Z"},
  "rules":[
    {"apiGroups":[""],"resources":["secrets"],"verbs":["get","list","watch","update"]},
    {"apiGroups":["certificates.k8s.io"],"resources":["certificatesigningrequests"],"verbs":["create"]}
  ]
}`

const realAPIBindingJSON = `{
  "apiVersion":"rbac.authorization.k8s.io/v1",
  "kind":"RoleBinding",
  "metadata":{"name":"cert-manager-webhook:dynamic-serving","namespace":"cert-manager","creationTimestamp":"2026-01-15T10:00:00Z"},
  "roleRef":{"apiGroup":"rbac.authorization.k8s.io","kind":"Role","name":"dynamic-serving"},
  "subjects":[{"kind":"ServiceAccount","name":"cert-manager-webhook","namespace":"cert-manager"}]
}`

func realAPICluster() *shell.Fake {
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		args := r.Args
		joined := strings.Join(args, " ")
		named := func(kind string) string {
			for i, a := range args {
				if (a == kind || strings.HasPrefix(a, kind+".")) && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
					return args[i+1]
				}
			}
			return ""
		}
		switch {
		case strings.Contains(joined, "get roles"):
			if n := named("roles"); n == "dynamic-serving" {
				return shell.OK(realAPIRoleJSON)
			}
			if named("roles") != "" {
				return shell.Fail(1, "Error from server (NotFound): roles.rbac.authorization.k8s.io \""+named("roles")+"\" not found")
			}
			return shell.OK(`{"items":[` + realAPIRoleJSON + `]}`)
		case strings.Contains(joined, "get rolebindings"):
			if n := named("rolebindings"); n == "cert-manager-webhook:dynamic-serving" {
				return shell.OK(realAPIBindingJSON)
			}
			if n := named("rolebindings"); n == "broken" {
				return shell.OK(`{"apiVersion":"rbac.authorization.k8s.io/v1","kind":"RoleBinding","metadata":{"name":"broken","namespace":"cert-manager"}}`)
			}
			if named("rolebindings") != "" {
				return shell.Fail(1, "not found")
			}
			return shell.OK(`{"items":[` + realAPIBindingJSON + `,{"apiVersion":"rbac.authorization.k8s.io/v1","kind":"RoleBinding","metadata":{"name":"broken","namespace":"cert-manager"}}]}`)
		}
		return shell.Fail(1, "not in this test: "+joined)
	}}
}

func TestRBACRealAPIColumnsAndRules(t *testing.T) {
	m := newTestModel(t, testEnv(t), realAPICluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", ""
	next, cmd := m.openResource("rolebindings")
	m = settle(t, next.(model), cmd)
	if m.stage != "res" || len(m.content.Items()) < 1 {
		t.Fatalf("list: stage %q items %d status %q", m.stage, len(m.content.Items()), m.status)
	}
	id := ""
	for _, raw := range m.content.Items() {
		it := raw.(item)
		if strings.Contains(it.id, "dynamic-serving") {
			id = it.id
			break
		}
	}
	if id == "" {
		t.Fatalf("no dynamic-serving row in %v", rowIDs(m))
	}
	role, _ := cellOf(t, m, id, "ROLE")
	kind, _ := cellOf(t, m, id, "KIND")
	subs, _ := cellOf(t, m, id, "SUBJECTS")
	if role != "Role/dynamic-serving" || kind != "SvcAcct" || subs != "cert-manager/cert-manager-webhook" {
		t.Fatalf("all-ns columns role %q kind %q subjects %q", role, kind, subs)
	}

	m = pressSettle(t, selectRow(t, m, id), "enter")
	if m.stage != "rbac" || len(m.content.Items()) == 0 {
		t.Fatalf("rules: stage %q items %d status %q err %q", m.stage, len(m.content.Items()), m.status, m.lastErr.text)
	}
	_ = rbacResource(t, m, "secrets")
	_ = rbacResource(t, m, "certificatesigningrequests.certificates.k8s.io")
}

func TestRBACLoadErrorGoesToLog(t *testing.T) {
	m := newTestModel(t, testEnv(t), realAPICluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "cert-manager"
	next, cmd := m.openResource("rolebindings")
	m = settle(t, next.(model), cmd)
	m = pressSettle(t, selectRow(t, m, "broken"), "enter")
	if m.stage == "rbac" {
		t.Fatalf("stayed on rules: status %q", m.status)
	}
	if !strings.Contains(m.lastErr.text, "no roleRef") || !strings.Contains(m.toast.text, "cannot load rules") {
		t.Fatalf("error not logged: status %q lastErr %q toast %q", m.status, m.lastErr.text, m.toast.text)
	}
	if len(m.errLog) == 0 || !strings.Contains(m.errLog[len(m.errLog)-1].text, "no roleRef") {
		t.Fatalf("errLog %+v", m.errLog)
	}
}
