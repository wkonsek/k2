package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"k2/internal/kube"
)

type rbacMsg struct {
	id, kind, ns, name, head, header string
	items                            []list.Item
	err                              error
}

func rbacSubject(ns, name string) string {
	if ns == "" {
		return name
	}
	return ns + "/" + name
}

func roleKindName(kind, name string) (string, string) {
	switch strings.ToLower(kind) {
	case "clusterrole", "clusterroles":
		return "clusterroles", name
	default:
		return "roles", name
	}
}

func (m model) openRBACFromRow(it item) (tea.Model, tea.Cmd, bool) {
	if !kube.IsRBACKind(m.kind) {
		return m, nil, false
	}
	ns, name := kube.SplitRef(it.id, it.desc)
	if ns == "" {
		ns = m.namespace
	}
	m.rememberView()
	next, cmd := m.loadRBACRules(m.kind, ns, name)
	return next, cmd, true
}

func (m model) loadRBACRules(kind, ns, name string) (tea.Model, tea.Cmd) {
	m.stage = "rbac"
	m.subject = rbacSubject(ns, name)
	m.status = "rules " + m.subject
	m.vs.rbacKind, m.vs.rbacNS, m.vs.rbacName, m.vs.rbacHead = kind, ns, name, ""
	k, kc, ctx, pane, width := m.k, m.kubeconfig, m.context, m.logID, m.tableWidth()
	fetch := func() tea.Msg {
		o, err := k.Object(kc, ctx, kube.RBACAPIKind(kind), ns, name)
		if err != nil {
			return rbacMsg{id: pane, err: err}
		}
		head := name
		if kube.IsRBACBindingKind(kind) {
			rk, rn, _ := kube.RoleRef(o)
			if rn == "" {
				return rbacMsg{id: pane, err: fmt.Errorf("no roleRef on %s", name)}
			}
			roleKind, roleName := roleKindName(rk, rn)
			roleNS := ns
			if kube.BaseKind(roleKind) == "clusterroles" {
				roleNS = ""
			}
			role, rerr := k.Object(kc, ctx, kube.RBACAPIKind(roleKind), roleNS, roleName)
			if rerr != nil {
				return rbacMsg{id: pane, err: rerr}
			}
			head = kube.RoleRefLabel(o)
			if sub := kube.RBACSubjectNames(o); sub != "" {
				head += " · " + sub
			}
			o = role
			kind, ns, name = roleKind, roleNS, roleName
		}
		header, items, _ := packKube(kube.RBACRulesTable(o), width, ns)
		return rbacMsg{id: pane, kind: kind, ns: ns, name: name, head: head, header: header, items: items}
	}
	return m, tea.Batch(m.startLoad("loading rules", false), fetch)
}

func (m model) applyRBAC(msg rbacMsg) (tea.Model, tea.Cmd) {
	if m.logID != msg.id {
		return m, nil
	}
	m.load = load{}
	if m.stage != "rbac" {
		return m, nil
	}
	if msg.err != nil {
		if next, cmd, ok := m.popHist(); ok {
			nm := next.(model)
			nm.status = nm.errLine(msg.err)
			return nm, tea.Batch(cmd, nm.notify(toneErr, "cannot load rules"))
		}
		m.stage = "res"
		m.status = m.errLine(msg.err)
		return m, m.notify(toneErr, "cannot load rules")
	}
	m.kind, m.vs.rbacKind, m.vs.rbacNS, m.vs.rbacName, m.vs.rbacHead = msg.kind, msg.kind, msg.ns, msg.name, msg.head
	m.subject = rbacSubject(msg.ns, msg.name)
	if msg.head != "" {
		m.status = "rules " + msg.head
	}
	m.content.Title = msg.header
	m.vs.listed = true
	m.content.SetItems(msg.items)
	m.content.Select(0)
	m.content.ResetFilter()
	reflowList(&m.content, m.tableWidth())
	return m, nil
}

func (m model) openRBACYAML() (tea.Model, tea.Cmd) {
	ns, name := m.vs.rbacNS, m.vs.rbacName
	if name == "" {
		return m, nil
	}
	m.vs.vback = "rbac"
	m.stage = "yaml"
	m.logText = ""
	m.logStick = false
	m.logAt = 0
	m.subject = rbacSubject(ns, name)
	m.armWatch(m.kind, ns, name)
	m.status = m.subject
	id := name
	if ns != "" {
		id = ns + "/" + name
	}
	return m, tea.Batch(m.startLoad("loading yaml", false), m.fetchYAML(id, ns))
}

func (m model) openSelectedRBACYAML() (tea.Model, tea.Cmd) {
	it, ok := m.selectedItem()
	if !ok {
		return m, nil
	}
	ns, name := kube.SplitRef(it.id, it.desc)
	if ns == "" {
		ns = m.namespace
	}
	m.subject = rbacSubject(ns, name)
	m.logText = ""
	m.logStick = false
	m.logAt = 0
	m.stage = "yaml"
	m.vs.vback = ""
	m.armWatch(m.kind, ns, name)
	m.status = m.subject
	return m, tea.Batch(m.startLoad("loading yaml", false), m.fetchYAML(it.id, it.desc))
}
