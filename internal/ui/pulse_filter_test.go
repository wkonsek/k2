package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"

	"k2/internal/kube"
)

func itemIDs(items []list.Item) []string {
	var out []string
	for _, raw := range items {
		if it, ok := raw.(item); ok {
			out = append(out, it.id)
		}
	}
	return out
}

func namedItems(ids []string, restarts []int) []list.Item {
	out := make([]list.Item, len(ids))
	for i, id := range ids {
		name := nameOf(id)
		ns := ""
		if j := strings.LastIndex(id, "/"); j >= 0 {
			ns = id[:j]
		}
		n := 0
		if i < len(restarts) {
			n = restarts[i]
		}
		out[i] = item{
			id: id, title: name, desc: ns, plain: name,
			heads: []string{"NAME", "RESTARTS", "LAST SEEN", "STATUS"},
			cells: []string{name, fmt.Sprint(n), fmt.Sprintf("%dm", i+1), "Running"},
			ord:   i,
		}
	}
	return out
}

func TestPulseDrillFiltersPersistAcrossRefresh(t *testing.T) {
	end := time.Date(2026, 12, 3, 22, 40, 0, 0, time.Local)
	type tc struct {
		id, stage, kind string
		setup           func(*kube.Pulse)
		want            []string
		extra           []string
		restarts        []int
		sortCol         string
	}
	cases := []tc{
		{
			id: "restarts", stage: "workpods", kind: "pods",
			setup: func(p *kube.Pulse) {
				p.Cluster.RestartsHour, p.Cluster.RestartsKnown = 7, true
				p.Cluster.RestartNames = []string{"shop/web-2", "shop/coredns", "shop/web-1"}
				p.Cluster.RestartWorst = "shop/web-2"
			},
			want: []string{"shop/web-2", "shop/coredns", "shop/web-1"}, extra: []string{"shop/ok", "kube-system/ok"},
			restarts: []int{7, 3, 1, 0, 0}, sortCol: "RESTARTS",
		},
		{
			id: "events", stage: "res", kind: "events",
			setup: func(p *kube.Pulse) {
				p.Cluster.WarnHour, p.Cluster.WarnKnown, p.Cluster.WarnTop = 8, true, "BackOff"
				p.Cluster.WarnNames = []string{"shop/e1", "shop/e2", "shop/e3"}
			},
			want: []string{"shop/e1", "shop/e2", "shop/e3"}, extra: []string{"shop/old"},
		},
		{
			id: "pvcissues", stage: "res", kind: "persistentvolumeclaims",
			setup: func(p *kube.Pulse) {
				p.Cluster.PVCPending, p.Cluster.PVCKnown = 2, true
				p.Cluster.PVCNames = []string{"shop/data", "shop/logs"}
			},
			want: []string{"shop/data", "shop/logs"}, extra: []string{"shop/ok"},
		},
		{
			id: "tls", stage: "res", kind: "secrets",
			setup: func(p *kube.Pulse) {
				p.Cluster.TLSExpiring, p.Cluster.TLSKnown = 2, true
				p.Cluster.TLSNames = []string{"shop/api-tls", "other/soon"}
				p.Cluster.TLSCaption = "today shop/api-tls"
			},
			want: []string{"shop/api-tls", "other/soon"}, extra: []string{"shop/long"},
		},
		{
			id: "nodes", stage: "res", kind: "nodes",
			setup: func(p *kube.Pulse) {
				p.Cluster.Nodes, p.Cluster.NodeReady, p.Cluster.NodeNotReady, p.Cluster.NodePressure = 4, 2, 1, 1
				p.Cluster.NodesKnown = true
				p.Cluster.NotReadyNames = []string{"n3"}
				p.Cluster.PressureNames = []string{"n2"}
			},
			want: []string{"n3", "n2"}, extra: []string{"n1", "n4"},
		},
		{
			id: "operators", stage: "res", kind: "clusteroperators",
			setup: func(p *kube.Pulse) {
				p.Cluster.Operators, p.Cluster.OpKnown, p.Cluster.OpDegraded = true, true, 2
				p.Cluster.OpNames = []string{"authentication", "dns"}
			},
			want: []string{"authentication", "dns"}, extra: []string{"console"},
		},
		{
			id: "pods", stage: "workpods", kind: "pods",
			setup: func(p *kube.Pulse) {
				p.Failed, p.FailPods = 2, []string{"shop/crash", "shop/err"}
			},
			want: []string{"shop/crash", "shop/err"}, extra: []string{"shop/ok"},
		},
		{
			id: "deployments", stage: "res", kind: "deployments",
			setup: func(p *kube.Pulse) {
				p.Workloads = []kube.WorkloadPulse{{Kind: "Deployments", Ready: 1, Total: 3}}
				p.FailDeployments = []string{"shop/web", "shop/api"}
			},
			want: []string{"shop/web", "shop/api"}, extra: []string{"shop/ok"},
		},
		{
			id: "jobs", stage: "res", kind: "jobs",
			setup: func(p *kube.Pulse) {
				p.JobsFailed, p.FailJobs = 2, []string{"shop/job-a", "shop/job-b"}
			},
			want: []string{"shop/job-a", "shop/job-b"}, extra: []string{"shop/job-ok"},
		},
	}

	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			cur := shopPulse()
			cur.Cluster = clusterPulse(end)
			c.setup(&cur)
			m := pulseShotModel(t, cur, "", end)
			m.namespace = ""
			selectPulseTile(t, &m, c.id)
			next, _ := m.openPulseTile()
			nm, ok := next.(model)
			if !ok {
				t.Fatalf("model %T", next)
			}
			if nm.stage != c.stage || nm.kind != c.kind {
				t.Fatalf("opened %s/%s, want %s/%s", nm.stage, nm.kind, c.stage, c.kind)
			}
			if !slices.Equal(nm.vs.failIDs, c.want) {
				t.Fatalf("failIDs %v want %v", nm.vs.failIDs, c.want)
			}
			if c.sortCol != "" && (nm.vs.sortCol != c.sortCol || !nm.vs.sortDesc) {
				t.Fatalf("sort %s desc=%v", nm.vs.sortCol, nm.vs.sortDesc)
			}
			all := namedItems(append(slices.Clone(c.want), c.extra...), c.restarts)
			nm.showRows(openedMsg{stage: nm.stage, kind: nm.kind, items: all, header: "NAME"})
			got := itemIDs(nm.content.Items())
			if !sameIDs(got, c.want) {
				t.Fatalf("after open %v want %v", got, c.want)
			}
			if !strings.Contains(nm.status, nm.vs.failLabel) || !strings.Contains(nm.status, "esc clears") {
				t.Fatalf("status %q", nm.status)
			}
			if label := nm.paneLabel(nm.focus); !strings.Contains(label, nm.vs.failLabel) {
				t.Fatalf("title %q", label)
			}
			nm.applyRows(rowsMsg{id: nm.logID, stage: nm.stage, kind: nm.kind, ns: nm.namespace, sel: nm.vs.podSel, header: "NAME", items: all})
			got = itemIDs(nm.content.Items())
			if !sameIDs(got, c.want) {
				t.Fatalf("after refresh %v want %v", got, c.want)
			}
			if c.id == "restarts" {
				if sel, ok := nm.content.SelectedItem().(item); !ok || sel.id != "shop/web-2" {
					t.Fatalf("cursor %v", itemIDs([]list.Item{nm.content.SelectedItem()}))
				}
			}
		})
	}
}

func sameIDs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]int{}
	for _, id := range got {
		seen[id]++
	}
	for _, id := range want {
		if seen[id] == 0 {
			return false
		}
		seen[id]--
	}
	return true
}

func TestPulseFailFilterClearsOnEsc(t *testing.T) {
	end := time.Date(2026, 12, 3, 22, 40, 0, 0, time.Local)
	cur := shopPulse()
	cur.Cluster = clusterPulse(end)
	cur.Cluster.RestartNames = []string{"shop/web-2", "shop/web-1"}
	cur.Cluster.RestartWorst = "shop/web-2"
	cur.Cluster.RestartsHour, cur.Cluster.RestartsKnown = 5, true
	m := pulseShotModel(t, cur, "", end)
	selectPulseTile(t, &m, "restarts")
	next, _ := m.openPulseTile()
	nm := next.(model)
	all := namedItems([]string{"shop/web-2", "shop/web-1", "shop/ok"}, []int{5, 2, 0})
	nm.load = load{}
	nm.showRows(openedMsg{stage: nm.stage, kind: nm.kind, items: all, header: "NAME"})
	if !sameIDs(itemIDs(nm.content.Items()), []string{"shop/web-2", "shop/web-1"}) {
		t.Fatalf("before esc %v", itemIDs(nm.content.Items()))
	}
	next, _ = nm.Update(key(t, "esc"))
	nm = next.(model)
	if nm.hasFailFilter() {
		t.Fatal("filter still on")
	}
	if !sameIDs(itemIDs(nm.content.Items()), []string{"shop/web-2", "shop/web-1", "shop/ok"}) {
		t.Fatalf("after esc %v", itemIDs(nm.content.Items()))
	}
}
