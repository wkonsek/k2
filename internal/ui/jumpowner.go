package ui

import (
	tea "github.com/charmbracelet/bubbletea"

	"k2/internal/kube"
)

type jumpOwnerMsg struct {
	id    string
	owner kube.Owner
	err   error
}

func (m model) jumpOwner() (tea.Model, tea.Cmd) {
	if (m.stage != "workpods" && m.stage != "res") || m.inContainers() {
		return m, nil
	}
	kind, ns, name, ok := m.selectedRef()
	if !ok {
		return m, nil
	}
	k, kc, ctx, pane := m.k, m.kubeconfig, m.context, m.logID
	fetch := func() tea.Msg {
		owner, err := kube.ResolveOwner(func(kind, ns, name string) (kube.Object, error) {
			return k.Object(kc, ctx, kind, ns, name)
		}, kind, ns, name)
		return jumpOwnerMsg{id: pane, owner: owner, err: err}
	}
	m.status = "owner " + name
	return m, tea.Batch(m.startLoad("loading owner", false), fetch)
}

func (m model) applyJumpOwner(msg jumpOwnerMsg) (tea.Model, tea.Cmd) {
	if m.logID != msg.id {
		return m, nil
	}
	m.load = load{}
	if msg.err != nil {
		m.status = m.errLine(msg.err)
		return m, m.notify(toneErr, "cannot load owner")
	}
	if msg.owner.Name == "" {
		m.status = "no owner"
		return m, m.notify(toneWarn, "no owner")
	}
	if msg.owner.Namespace != "" && m.namespace != "" && msg.owner.Namespace != m.namespace {
		m.namespace = msg.owner.Namespace
	}
	stage := "res"
	if kube.BaseKind(msg.owner.Kind) == "pods" {
		stage = "workpods"
	}
	next, cmd := m.openList(stage, msg.owner.Kind)
	nm := next.(model)
	nm.vs.pick = msg.owner.Ref(nm.namespace == "")
	nm.status = msg.owner.Kind + "/" + msg.owner.Name
	return nm, cmd
}
