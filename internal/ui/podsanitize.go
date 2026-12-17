package ui

import (
	"fmt"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"k2/internal/kube"
)

func itemStatus(it item) string {
	for i, h := range it.heads {
		if h == "STATUS" && i < len(it.cells) {
			return it.cells[i]
		}
	}
	return ""
}

func (m model) sanitizablePods() []objRef {
	raws := m.content.VisibleItems()
	if m.content.FilterState() == list.Unfiltered {
		raws = m.content.Items()
	}
	var refs []objRef
	for _, raw := range raws {
		it, ok := raw.(item)
		if !ok {
			continue
		}
		if !kube.SanitizeStatus(itemStatus(it)) {
			continue
		}
		ns, name := kube.SplitRef(it.id, it.desc)
		if ns == "" {
			ns = m.namespace
		}
		if name == "" {
			continue
		}
		refs = append(refs, objRef{kind: "pod", ns: ns, name: name})
	}
	return refs
}

func (m model) askSanitize() (tea.Model, tea.Cmd) {
	if m.stage != "workpods" || m.inContainers() {
		return m, nil
	}
	if next, cmd, blocked := m.readOnlyBlock("sanitize"); blocked {
		return next, cmd
	}
	refs := m.sanitizablePods()
	if len(refs) == 0 {
		m.status = "no finished pods"
		return m, nil
	}
	details := []string{m.contextLine()}
	scope := m.namespace
	if scope == "" {
		scope = "all namespaces"
	}
	details = append(details, "in "+scope)
	if m.content.FilterState() != list.Unfiltered {
		details = append(details, "matching filter")
	}
	for i, r := range refs {
		if i == 12 {
			details = append(details, fmt.Sprintf("… and %d more", len(refs)-i))
			break
		}
		details = append(details, target("pod", r.ns, r.name))
	}
	n := len(refs)
	return m.ask(askSpec{
		title:    "✗ sanitize pods",
		question: fmt.Sprintf("delete %d finished %s?", n, plural(n, "pod", "pods")),
		details:  details,
		danger:   true,
		running:  fmt.Sprintf("deleting %d finished pods…", n),
		onYes: func(m model) (tea.Model, tea.Cmd) {
			return m, m.deleteRefs(refs, false)
		},
	}), nil
}
