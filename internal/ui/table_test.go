package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/x/ansi"

	"k2/internal/kube"
)

func TestRenderTableFitsWidth(t *testing.T) {
	headers := []string{"NAMESPACE", "NAME", "READY", "STATUS", "RESTARTS", "IP", "NODE", "AGE"}
	rows := [][]string{
		{"openshift-operator-lifecycle-manager", "catalog-operator-5d7f8c9b4-abcde", "1/1", "Running", "0", "10.128.0.12", "master-0.cluster.example.com", "12d"},
		{"shop", "web", "0/1", "CrashLoopBackOff", "7", "-", "-", "3m"},
	}
	for _, width := range []int{40, 60, 80, 120, 200} {
		header, colored, plain, widths, flex, _, ageIdx := renderTable(headers, rows, 3, width)
		if headers[flex] != "NAME" || headers[ageIdx] != "AGE" {
			t.Fatalf("flex/age columns %d %d", flex, ageIdx)
		}
		for i, line := range append([]string{header}, plain...) {
			if w := ansi.StringWidth(line); w > width {
				t.Errorf("width %d: line %d is %d wide: %q", width, i, w, line)
			}
		}
		for i := range colored {
			if ansi.Strip(colored[i]) != plain[i] {
				t.Errorf("colored and plain rows differ")
			}
		}
		if widths[ageIdx] < 3 {
			t.Errorf("AGE column squeezed to %d", widths[ageIdx])
		}
	}
}

func TestAgeColumnIsLive(t *testing.T) {
	born := time.Now().Add(-90 * time.Second)
	_, items, _ := packTable([]string{"NAME", "AGE"}, [][]string{{"web", "5s"}}, [][2]string{{"shop", "web"}}, []time.Time{born}, -1, 40, "shop")
	it := items[0].(item).aged()
	if !strings.Contains(it.plain, kube.Age(born)) || strings.Contains(it.plain, "5s") {
		t.Fatalf("age not refreshed: %q", it.plain)
	}
	if items[0].(item).id != "web" {
		t.Fatal("id in a single namespace is the bare name")
	}
	_, items, _ = packTable([]string{"NAMESPACE", "NAME", "AGE"}, [][]string{{"a", "web", "1s"}}, [][2]string{{"a", "web"}}, nil, -1, 40, "")
	if items[0].(item).id != "a/web" {
		t.Fatal("id across namespaces is namespace/name")
	}
}

func TestColorYAMLKeepsText(t *testing.T) {
	for _, line := range []string{"apiVersion: v1", "  - name: web", "    replicas: 3", "# comment", `    image: "nginx"`, "  enabled: true", "plain text"} {
		if got := ansi.Strip(colorYAML(line)); got != line {
			t.Errorf("colorYAML(%q) text = %q", line, got)
		}
	}
}

func TestColumnWidthsFollowContent(t *testing.T) {
	headers := []string{"NAMESPACE", "NAME", "READY", "STATUS", "RESTARTS", "IP", "NODE", "AGE"}
	rows := [][]string{
		{"cert-manager", "cert-manager-58b7ddd96b-6klxw", "1/1", "Running", "28", "10.244.0.16", "kindest-control-plane", "13d"},
		{"kube-system", "etcd-kindest-control-plane", "1/1", "Running", "28", "172.28.0.2", "kindest-control-plane", "13d"},
	}
	header, _, plain, widths, _, _, _ := renderTable(headers, rows, 3, 220)
	natural := []int{12, 29, 5, 7, 8, 11, 21, 7}
	if used := sum(widths) + 2*(len(widths)-1); used != 220 {
		t.Fatalf("wide table uses %d, want 220; widths %v", used, widths)
	}
	if ansi.StringWidth(header) != 220 || ansi.StringWidth(plain[0]) != 220 {
		t.Fatalf("header/row %d/%d, want 220", ansi.StringWidth(header), ansi.StringWidth(plain[0]))
	}
	var gained []int
	for i := range widths {
		if widths[i] <= 0 {
			continue
		}
		if widths[i] <= natural[i] {
			t.Fatalf("column %d did not take leftover: %v natural %v", i, widths, natural)
		}
		gained = append(gained, widths[i]-natural[i])
	}
	for i := 1; i < len(gained); i++ {
		if d := gained[i] - gained[0]; d > 1 || d < -1 {
			t.Fatalf("leftover not spread evenly: %v natural %v", widths, natural)
		}
	}
	if age := strings.Index(header, "AGE"); age < 0 || age+3 >= 220 {
		t.Fatalf("AGE glued to the right edge: %q", header)
	}
	if !strings.Contains(header, "NAMESPACE") || !strings.Contains(header, "READY") || !strings.Contains(header, "STATUS") {
		t.Fatalf("header %q", header)
	}
	if !strings.Contains(plain[0], "cert-manager-58b7ddd96b-6klxw") || !strings.Contains(plain[0], "1/1") {
		t.Fatalf("row %q", plain[0])
	}

	_, _, _, narrow, _, _, _ := renderTable(headers, rows, 3, 100)
	if want := []int{12, 24, 5, 7, 8, 11, 12, 7}; fmt.Sprint(narrow) != fmt.Sprint(want) {
		t.Fatalf("narrow widths %v, want %v", narrow, want)
	}

	_, _, _, tiny, _, _, _ := renderTable(headers, rows, 3, 40)
	shown := 0
	for _, w := range tiny {
		if w > 0 {
			shown++
		}
	}
	if s := sum(tiny) + 2*(shown-1); s > 40 || tiny[7] < 3 || tiny[1] < 4 || tiny[5] != 0 || tiny[6] != 0 {
		t.Fatalf("tiny widths %v (%d)", tiny, s)
	}

	_, items, _ := packTable(headers, rows, [][2]string{{"cert-manager", "a"}, {"kube-system", "b"}}, nil, 3, 220, "")
	lst := list.New(items, rowDelegate{width: 80}, 80, 10)
	reflowList(&lst, 80)
	if it := lst.Items()[0].(item); true {
		_, plain := paintRow(it.cells, it.widths, it.heads, it.colorCol, it.flex, it.dimCol, it.ageIdx, it.tones, it.meters)
		if strings.Contains(plain, "6klxw") {
			t.Fatalf("not narrowed: %q", plain)
		}
	}
	reflowList(&lst, 220)
	if it := lst.Items()[0].(item); true {
		_, plain := paintRow(it.cells, it.widths, it.heads, it.colorCol, it.flex, it.dimCol, it.ageIdx, it.tones, it.meters)
		if !strings.Contains(plain, "cert-manager-58b7ddd96b-6klxw") || !strings.Contains(plain, "1/1") {
			t.Fatalf("not restored: %q", plain)
		}
		if w := ansi.StringWidth(plain); w != 220 {
			t.Fatalf("restored width %d, want 220", w)
		}
	}

	lst.SetFilterText("58b7ddd96b")
	reflowList(&lst, 100)
	if v := lst.VisibleItems(); len(v) != 1 || !strings.Contains(strings.Join(v[0].(item).cells, " "), "cert-manager") {
		t.Fatalf("filter lost on reflow: %d rows", len(v))
	}

	setRows(&lst, "", items, viewState{}, "")
	if v := lst.VisibleItems(); len(v) != 1 || !strings.Contains(strings.Join(v[0].(item).cells, " "), "cert-manager") {
		t.Fatalf("filter lost on refresh: %d rows", len(v))
	}
}

func sum(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

func TestTableFillsPaneWidth(t *testing.T) {
	headers := []string{"NAMESPACE", "NAME", "READY", "STATUS", "RESTARTS", "IP", "NODE", "AGE"}
	rows := [][]string{
		{"cert-manager", "cert-manager-58b7ddd96b-6klxw", "1/1", "Running", "28", "10.244.0.16", "kindest-control-plane", "13d"},
		{"kube-system", "etcd-kindest-control-plane", "1/1", "Running", "28", "172.28.0.2", "kindest-control-plane", "13d"},
	}
	for _, width := range []int{160, 200, 240} {
		header, _, plain, widths, _, _, _ := renderTable(headers, rows, 3, width)
		used := sum(widths) + 2*(len(widths)-1)
		if used != width {
			t.Errorf("width %d: used %d widths %v", width, used, widths)
		}
		if ansi.StringWidth(header) != width || ansi.StringWidth(plain[0]) != width {
			t.Errorf("width %d: header %d row %d", width, ansi.StringWidth(header), ansi.StringWidth(plain[0]))
		}
		if !strings.HasPrefix(plain[0], "cert-manager") || !strings.HasSuffix(strings.TrimRight(plain[0], " "), "13d") {
			t.Errorf("width %d: row not aligned: %q", width, plain[0])
		}
	}

	generic := []string{"NAMESPACE", "NAME", "CREATED AT"}
	grown, _, growPlain, gw, _, _, _ := renderTable(generic, [][]string{
		{"metallb-system", "controller", "2026-12-01T20:28:56Z"},
		{"local-path-storage", "local-path-provisioner", "2026-12-01T20:28:56Z"},
	}, -1, 120)
	if sum(gw)+2*(len(gw)-1) != 120 || gw[2] <= ansi.StringWidth("2026-12-01T20:28:56Z") {
		t.Fatalf("generic leftover %v", gw)
	}
	if i := strings.Index(grown, "CREATED AT"); i < 0 || i+len("CREATED AT") >= 120 {
		t.Fatalf("CREATED AT glued to the right edge: %q", grown)
	}
	if ansi.StringWidth(grown) != 120 || !strings.Contains(growPlain[0], "controller") {
		t.Fatalf("generic row %q", growPlain[0])
	}
}

func TestTableSpreadsSecretsColumns(t *testing.T) {
	headers := []string{"NAMESPACE", "NAME", "TYPE", "DATA", "AGE"}
	rows := [][]string{
		{"shop", "cart-tls", "kubernetes.io/tls", "2", "41d"},
		{"shop", "db-pass", "Opaque", "1", "12d"},
	}
	header, _, plain, widths, _, _, _ := renderTable(headers, rows, -1, 200)
	if used := sum(widths) + 2*(len(widths)-1); used != 200 {
		t.Fatalf("used %d widths %v", used, widths)
	}
	natural := []int{9, 8, 17, 4, 7}
	var gained []int
	for i := range widths {
		if widths[i] <= natural[i] {
			t.Fatalf("column %d did not grow: %v", i, widths)
		}
		gained = append(gained, widths[i]-natural[i])
	}
	for i := 1; i < len(gained); i++ {
		if d := gained[i] - gained[0]; d > 1 || d < -1 {
			t.Fatalf("leftover not even: %v gained %v", widths, gained)
		}
	}
	age := strings.Index(header, "AGE")
	if age < 0 || age*100/200 < 70 || age+3 >= 200 {
		t.Fatalf("AGE start %d of 200 header %q widths %v", age, header, widths)
	}
	if ansi.StringWidth(header) != 200 || ansi.StringWidth(plain[0]) != 200 {
		t.Fatalf("header/row %d/%d", ansi.StringWidth(header), ansi.StringWidth(plain[0]))
	}

	_, _, _, narrow, _, _, _ := renderTable(headers, rows, -1, 50)
	if sum(narrow)+2*(visible(narrow)-1) > 50 || narrow[4] < 3 {
		t.Fatalf("narrow secrets %v", narrow)
	}
}

func visible(xs []int) int {
	n := 0
	for _, x := range xs {
		if x > 0 {
			n++
		}
	}
	return n
}
