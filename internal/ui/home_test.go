package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"k2/internal/shell"

	"github.com/charmbracelet/x/ansi"
)

func TestCtrlDOnHomeClosesPaneTabOrQuits(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m = press(t, m, "ctrl+a", "v")
	if len(m.panes) != 2 || m.stage != "nav" {
		t.Fatalf("split: panes %d stage %q", len(m.panes), m.stage)
	}
	m = press(t, m, "ctrl+d")
	if len(m.panes) != 1 || len(m.tabs) != 1 || m.asking() != "" || m.quitting {
		t.Fatalf("pane: panes %d tabs %d confirm %q quit %v", len(m.panes), len(m.tabs), m.asking(), m.quitting)
	}

	m = press(t, m, "ctrl+a", "t")
	if len(m.tabs) != 2 || m.stage != "nav" {
		t.Fatalf("tabs %d stage %q", len(m.tabs), m.stage)
	}
	m = press(t, m, "ctrl+d")
	if len(m.tabs) != 1 || len(m.panes) != 1 || m.asking() != "" || m.quitting || m.stage != "nav" {
		t.Fatalf("tab: tabs %d panes %d confirm %q quit %v stage %q", len(m.tabs), len(m.panes), m.asking(), m.quitting, m.stage)
	}

	next, cmd := m.Update(key(t, "ctrl+d"))
	got := next.(model)
	if !got.quitting || !isQuit(cmd) || got.asking() != "" || len(got.tabs) != 1 {
		t.Fatalf("quit: quitting %v quitcmd %v confirm %q tabs %d", got.quitting, cmd != nil && isQuit(cmd), got.asking(), len(got.tabs))
	}
}

func TestCtrlDOnPodsStillDeletes(t *testing.T) {
	m := newTestModel(t, testEnv(t), nsCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openPods()
	m = settle(t, next.(model), cmd)

	m = press(t, m, "ctrl+a", "v", "ctrl+left")
	if m.stage != "workpods" || len(m.panes) != 2 {
		t.Fatalf("split pods: stage %q panes %d", m.stage, len(m.panes))
	}
	m = press(t, m, "ctrl+d")
	if m.asking() == "" || len(m.panes) != 2 || m.quitting {
		t.Fatalf("split delete: confirm %q panes %d quit %v", m.asking(), len(m.panes), m.quitting)
	}

	m = press(t, m, "n", "ctrl+a", "t")
	next, cmd = m.openPods()
	m = settle(t, next.(model), cmd)
	m = press(t, m, "ctrl+d")
	if m.asking() == "" || len(m.tabs) != 2 || len(m.panes) != 3 || m.quitting || m.stage != "workpods" {
		t.Fatalf("tab delete: confirm %q tabs %d panes %d quit %v stage %q", m.asking(), len(m.tabs), len(m.panes), m.quitting, m.stage)
	}
}

func nsCluster() *shell.Fake {
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		line := strings.Join(r.Args, " ")
		switch {
		case strings.Contains(line, "get projects"), strings.Contains(line, "get ns"):
			return shell.OK("shop\npay\n")
		case strings.Contains(line, "get pods"):
			return shell.OK(podsJSON)
		case strings.Contains(line, "get deployments"):
			return shell.OK(`{"items":[{"metadata":{"name":"web","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"}}]}`)
		default:
			return shell.OK("")
		}
	}}
}

func TestNamespacePickerReturnsToTheList(t *testing.T) {
	m := newTestModel(t, testEnv(t), nsCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"

	m = pressSettle(t, m, "n")
	if m.stage != "projects" || m.vs.listFrom != "" {
		t.Fatalf("from home: stage %q from %q", m.stage, m.vs.listFrom)
	}
	m = pressSettle(t, m, "down", "down", "enter")
	if m.stage != "nav" || m.namespace != "pay" {
		t.Fatalf("home return: stage %q ns %q", m.stage, m.namespace)
	}

	next, cmd := m.openPods()
	m = settle(t, next.(model), cmd)
	if m.stage != "workpods" {
		t.Fatalf("pods %q", m.stage)
	}
	m = pressSettle(t, m, "n")
	if m.stage != "projects" || m.vs.listFrom != "workpods" {
		t.Fatalf("picker %q from %q", m.stage, m.vs.listFrom)
	}
	m = pressSettle(t, m, "down", "enter")
	if m.stage != "workpods" || m.namespace != "shop" || m.kind != "pods" {
		t.Fatalf("back to pods: stage %q ns %q kind %q", m.stage, m.namespace, m.kind)
	}

	m = pressSettle(t, m, "n", "esc")
	if m.stage != "workpods" || m.namespace != "shop" {
		t.Fatalf("esc: stage %q ns %q", m.stage, m.namespace)
	}

	m.stage, m.kind = "res", "deployments"
	m = pressSettle(t, m, "n", "down", "enter")
	if m.stage != "res" || m.kind != "deployments" || m.namespace != "shop" {
		t.Fatalf("back to deployments: stage %q kind %q ns %q", m.stage, m.kind, m.namespace)
	}

	m = pressSettle(t, m, ":", "p", "u", "l", "s", "e", "enter")
	if m.stage != "pulse" {
		t.Fatalf("pulse %q", m.stage)
	}
	m = pressSettle(t, m, "n", "down", "enter")
	if m.stage != "pulse" || m.namespace != "shop" {
		t.Fatalf("back to pulse: stage %q ns %q", m.stage, m.namespace)
	}
}

func TestNamespacePickerMarksCurrent(t *testing.T) {
	m := newTestModel(t, testEnv(t), nsCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m = pressSettle(t, m, "n")
	assertNamespaceTitles(t, m)

	m.namespace = ""
	m = settle(t, m, m.showProjects([]string{"shop", "pay"}, nil))
	assertNamespaceTitles(t, m)
}

func TestNamespacePickerUsesRowMarkStyle(t *testing.T) {
	trueColor(t)
	m := newTestModel(t, testEnv(t), nsJSONCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m = pressSettle(t, m, "n")
	if m.canMarkRows() {
		t.Fatal("namespace list should not enable row mark keybindings")
	}
	view := m.View()
	plain := ansi.Strip(view)
	if strings.Contains(plain, markSquare+" shop") || strings.Contains(plain, markSquare+" all namespaces") {
		t.Fatalf("left marker in the name:\n%s", plain)
	}
	tint := kindBgSeq(rowMarkTint())
	row := func(view, name string) string {
		for _, line := range strings.Split(view, "\n") {
			p := ansi.Strip(line)
			if name == "all namespaces" && strings.Contains(p, "all namespaces") {
				return line
			}
			if name != "all namespaces" && strings.Contains(p, name) && strings.Contains(p, "Active") {
				return line
			}
		}
		return ""
	}
	cursor, shop, pay := row(view, "all namespaces"), row(view, "shop"), row(view, "pay")
	if shop == "" || pay == "" || cursor == "" {
		t.Fatalf("missing rows:\n%s", plain)
	}
	if !strings.Contains(shop, tint) || !strings.Contains(ansi.Strip(shop), markSquare) {
		t.Fatalf("active namespace is not the marked-row style:\n%s", shop)
	}
	if strings.Contains(pay, tint) || strings.Contains(ansi.Strip(pay), markSquare) {
		t.Fatalf("other namespace was marked:\n%s", pay)
	}
	if strings.Contains(cursor, tint) {
		t.Fatalf("cursor row used the mark tint:\n%s", cursor)
	}

	m = press(t, m, "down", "down")
	it, ok := m.selectedItem()
	if !ok || it.id != "shop" {
		t.Fatalf("cursor %v %+v", ok, it)
	}
	view = m.View()
	shop, pay = row(view, "shop"), row(view, "pay")
	if strings.Contains(shop, tint) {
		t.Fatalf("cursor on the active row should win:\n%s", shop)
	}
	if !strings.Contains(ansi.Strip(shop), markSquare) {
		t.Fatal("cursor on the active row lost its mark")
	}
	if strings.Contains(pay, tint) {
		t.Fatalf("unrelated row picked up the tint:\n%s", pay)
	}

	m.namespace = ""
	m = settle(t, m, m.showProjects([]string{"shop", "pay"}, nil))
	all := row(m.View(), "all namespaces")
	if !strings.Contains(ansi.Strip(all), markSquare) {
		t.Fatalf("all-namespaces row not marked:\n%s", ansi.Strip(m.View()))
	}
	m = press(t, m, "down")
	all = row(m.View(), "all namespaces")
	if !strings.Contains(all, tint) || !strings.Contains(ansi.Strip(all), markSquare) {
		t.Fatalf("all-namespaces row lost the marked-row style:\n%s", all)
	}
}

func assertNamespaceTitles(t *testing.T, m model) {
	t.Helper()
	if m.stage != "projects" {
		t.Fatalf("stage %q", m.stage)
	}
	if hdr := tableHeader(m.content, m.vs); !strings.Contains(hdr, "NAME") || !strings.Contains(hdr, "STATUS") || !strings.Contains(hdr, "AGE") {
		t.Fatalf("header %q", hdr)
	}
	for _, raw := range m.content.Items() {
		it := raw.(item)
		want := it.id
		if it.id == "*" {
			want = "all namespaces"
		}
		got := it.title
		if len(it.cells) > 0 {
			got = it.cells[0]
		}
		if got != want {
			t.Fatalf("id %q name %q, want %q", it.id, got, want)
		}
	}
}

func TestNamespacesCommandOpensPicker(t *testing.T) {
	m := newTestModel(t, testEnv(t), nsJSONCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m = open(t, m, "namespaces")
	if m.stage != "projects" {
		t.Fatalf("stage %q", m.stage)
	}
	assertNamespaceTitles(t, m)
	ids := rowIDs(m)
	if len(ids) < 3 || ids[0] != "*" {
		t.Fatalf("all row should be first: %v", ids)
	}
	got := strings.Join(ids, " ")
	if !strings.Contains(got, "shop") || !strings.Contains(got, "pay") {
		t.Fatalf("rows %v", ids)
	}
	if it, ok := m.selectedItem(); !ok || it.id != "*" {
		t.Fatal("all row not on top")
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"NAME", "STATUS", "AGE", "Active", "all namespaces", "describe", "yaml"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view lacks %q:\n%s", want, view)
		}
	}
	m = pressSettle(t, m, "d")
	if m.stage != "projects" {
		t.Fatalf("describe all: %s", m.stage)
	}
	m = pressSettle(t, m, "ctrl+d")
	if m.dlg != nil {
		t.Fatalf("delete all opened a dialog: %+v", m.dlg)
	}
	if !strings.Contains(m.status, "cannot delete") && !strings.Contains(m.toast.text, "cannot delete") {
		t.Fatalf("delete all: status %q toast %q", m.status, m.toast.text)
	}
	m = pressSettle(t, selectRow(t, m, "shop"), "d")
	if m.stage != "describe" {
		t.Fatalf("describe shop: %s %s", m.stage, m.status)
	}
}

func nsJSONCluster() *shell.Fake {
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		line := strings.Join(r.Args, " ")
		switch {
		case strings.Contains(line, "get projects -o json"), strings.Contains(line, "get ns -o json"):
			return shell.OK(`{"items":[
{"kind":"Namespace","metadata":{"name":"shop","creationTimestamp":"2026-10-01T10:00:00Z"},"status":{"phase":"Active"}},
{"kind":"Namespace","metadata":{"name":"pay","creationTimestamp":"2026-10-02T10:00:00Z"},"status":{"phase":"Active"}}
]}`)
		case strings.Contains(line, "describe"):
			return shell.OK("Name: shop\nStatus: Active\n")
		case strings.Contains(line, "get") && strings.Contains(line, "-o yaml"):
			return shell.OK("kind: Namespace\nmetadata:\n  name: shop\n")
		case strings.Contains(line, "get projects"), strings.Contains(line, "get ns"):
			return shell.OK("shop\npay\n")
		default:
			return shell.OK("")
		}
	}}
}

func TestEmptyNamespaceStaysOnTheList(t *testing.T) {
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		line := strings.Join(r.Args, " ")
		switch {
		case strings.Contains(line, "get projects"), strings.Contains(line, "get ns"):
			return shell.OK("shop\nempty\n")
		case strings.Contains(line, "get pods") && strings.Contains(line, "-n empty"):
			return shell.OK(`{"items":[]}`)
		case strings.Contains(line, "get pods"):
			return shell.OK(podsJSON)
		default:
			return shell.OK("")
		}
	}}
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openPods()
	m = settle(t, next.(model), cmd)
	m = pressSettle(t, m, "n", "down", "down", "enter")
	if m.stage != "workpods" || m.namespace != "empty" || m.kind != "pods" {
		t.Fatalf("empty ns: stage %q ns %q kind %q status %q", m.stage, m.namespace, m.kind, m.status)
	}
	if !strings.Contains(m.status, "no pods in empty") {
		t.Fatalf("status %q", m.status)
	}
	m = pressSettle(t, m, "n")
	if m.stage != "projects" || m.vs.listFrom != "workpods" {
		t.Fatalf("second picker: stage %q from %q", m.stage, m.vs.listFrom)
	}
	m = pressSettle(t, m, "down", "enter")
	if m.stage != "workpods" || m.namespace != "shop" {
		t.Fatalf("back from empty: stage %q ns %q", m.stage, m.namespace)
	}
}

func TestOpenShiftContextSetsNamespace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	body := `apiVersion: v1
kind: Config
current-context: kind-dev
contexts:
- name: kind-dev
  context: {cluster: kind, namespace: default, user: kind}
- name: shop/api-cluster:6443/kube:admin
  context: {cluster: api, namespace: payments, user: admin}
- name: proj/api-cluster:6443/dev
  context: {cluster: api, user: dev}
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		if strings.Contains(strings.Join(r.Args, " "), "get-contexts") {
			return shell.OK("kind-dev\nshop/api-cluster:6443/kube:admin\nproj/api-cluster:6443/dev\n")
		}
		return shell.Fail(1, "config view should not run")
	}}
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context, m.namespace = path, "kind-dev", "default"
	m = press(t, m, "c", "down", "enter")
	if m.context != "shop/api-cluster:6443/kube:admin" || m.namespace != "payments" {
		t.Fatalf("field: ctx %q ns %q", m.context, m.namespace)
	}
	m = press(t, m, "c", "down", "down", "enter")
	if m.context != "proj/api-cluster:6443/dev" || m.namespace != "proj" {
		t.Fatalf("oc name: ctx %q ns %q", m.context, m.namespace)
	}
	for _, c := range f.Calls() {
		if strings.Contains(c.Line(), "config view") {
			t.Fatalf("fell back to kubectl: %s", c.Line())
		}
	}
}
