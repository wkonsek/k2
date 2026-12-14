package ui

import (
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"k2/internal/paneterm"
)

type keptShell struct {
	key   string
	pane  string
	uid   string
	label string
	name  string
	t     *paneterm.Term
}

type shellKeep struct {
	mu   sync.Mutex
	list []*keptShell
}

func (s *shellKeep) find(key string) *keptShell {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.list {
		if k.key == key {
			return k
		}
	}
	return nil
}

func (s *shellKeep) count() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.list)
}

func (s *shellKeep) put(k *keptShell, max int) {
	s.mu.Lock()
	var kill []*paneterm.Term
	kept := s.list[:0]
	for _, o := range s.list {
		if o.key == k.key {
			if o.t != k.t {
				kill = append(kill, o.t)
			}
			continue
		}
		kept = append(kept, o)
	}
	s.list = append(kept, k)
	for len(s.list) > max {
		kill = append(kill, s.list[0].t)
		s.list = s.list[1:]
	}
	s.mu.Unlock()
	for _, t := range kill {
		t.Kill()
	}
}

func (s *shellKeep) remove(key string, kill bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	var gone []*paneterm.Term
	kept := s.list[:0]
	for _, o := range s.list {
		if o.key == key {
			gone = append(gone, o.t)
			continue
		}
		kept = append(kept, o)
	}
	s.list = kept
	s.mu.Unlock()
	if kill {
		for _, t := range gone {
			t.Kill()
		}
	}
}

func (s *shellKeep) forget(t *paneterm.Term) {
	if s == nil {
		return
	}
	s.mu.Lock()
	kept := s.list[:0]
	for _, o := range s.list {
		if o.t != t {
			kept = append(kept, o)
		}
	}
	s.list = kept
	s.mu.Unlock()
}

func (s *shellKeep) killPane(pane string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	var gone []*paneterm.Term
	kept := s.list[:0]
	for _, o := range s.list {
		if o.pane == pane {
			gone = append(gone, o.t)
			continue
		}
		kept = append(kept, o)
	}
	s.list = kept
	s.mu.Unlock()
	for _, t := range gone {
		t.Kill()
	}
}

func (s *shellKeep) killAll() {
	if s == nil {
		return
	}
	s.mu.Lock()
	gone := s.list
	s.list = nil
	s.mu.Unlock()
	for _, k := range gone {
		k.t.Kill()
	}
}

func shellKeepKey(pane, kubeconfig, context, ns, pod, container string) string {
	return strings.Join([]string{pane, kubeconfig, context, ns, pod, container}, "\x00")
}

type shellUIDMsg struct {
	t   *paneterm.Term
	uid string
}

type shellProbeMsg struct {
	key       string
	pane      string
	ns, pod   string
	container string
	uid       string
	err       error
}

type shellKeptEndedMsg struct{ t *paneterm.Term }

func (m model) keepShells() bool {
	return m.cfg.UI.ShellKeep && m.keep != nil
}

func (m model) fetchShellUID(t *paneterm.Term, ns, pod string) tea.Cmd {
	k, kc, ctx := m.k, m.kubeconfig, m.context
	return func() tea.Msg {
		uid, err := k.PodUID(kc, ctx, ns, pod)
		if err != nil {
			uid = ""
		}
		return shellUIDMsg{t: t, uid: uid}
	}
}

func (m model) probeShell(key, ns, pod, container string) tea.Cmd {
	k, kc, ctx, pane := m.k, m.kubeconfig, m.context, m.logID
	return func() tea.Msg {
		uid, err := k.PodUID(kc, ctx, ns, pod)
		return shellProbeMsg{key: key, pane: pane, ns: ns, pod: pod, container: container, uid: uid, err: err}
	}
}

func (m model) applyShellUID(msg shellUIDMsg) model {
	if m.ed != nil && m.ed.t == msg.t {
		m.ed.uid = msg.uid
		return m
	}
	for _, p := range m.panes {
		if p.ed != nil && p.ed.t == msg.t {
			p.ed.uid = msg.uid
			return m
		}
	}
	if k := m.keep.findTerm(msg.t); k != nil && k.uid == "" {
		k.uid = msg.uid
	}
	return m
}

func (s *shellKeep) findTerm(t *paneterm.Term) *keptShell {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.list {
		if k.t == t {
			return k
		}
	}
	return nil
}

func (m model) shellKept(ns, pod, container string) (key string, k *keptShell) {
	if !m.keepShells() {
		return "", nil
	}
	key = shellKeepKey(m.logID, m.kubeconfig, m.context, ns, pod, container)
	k = m.keep.find(key)
	if k != nil && k.t.Exited() {
		m.keep.remove(key, false)
		return key, nil
	}
	return key, k
}

func (m model) canDetachShell() bool {
	e := m.ed
	return m.keepShells() && e.live() && e.kind == "shell" && !e.local && e.keepKey != "" && e.uid != "" && e.t != nil && !e.t.Exited()
}

func (m model) detachShell() (model, tea.Cmd) {
	e := m.ed
	m.keep.put(&keptShell{key: e.keepKey, pane: m.logID, uid: e.uid, label: e.label, name: e.name, t: e.t}, max(m.cfg.UI.ShellKeepMax, 1))
	t := e.t
	m.ed = nil
	m.prefixOn = false
	m.status = "shell left running · " + m.cfg.Keys.Shell.Label() + " on the same pod resumes it"
	return m, func() tea.Msg {
		<-t.Done()
		return shellKeptEndedMsg{t: t}
	}
}

func (m model) attachShell(k *keptShell) (model, tea.Cmd) {
	t := k.t
	w, h := m.editorSize(m.logID)
	t.Resize(w, h)
	m.ed = &editor{t: t, kind: "shell", label: k.label, name: k.name, keepKey: k.key, uid: k.uid}
	m.keep.remove(k.key, false)
	m.prefixOn = false
	m.status = "shell resumed · " + m.shellHint()
	return m, tea.Batch(t.Next(), m.mouseForShells())
}

func (m model) shellHint() string {
	leave := " closes"
	if m.keepShells() && m.ed != nil && !m.ed.local {
		leave = " leaves"
	}
	return m.cfg.Keys.ViewBack.Short() + leave + " · pgup scrolls · " + m.cfg.Keys.Prefix.Label() + " y copies"
}

func (m model) applyShellProbe(msg shellProbeMsg) (model, tea.Cmd) {
	k := m.keep.find(msg.key)
	if k == nil || k.t.Exited() || msg.pane != m.logID || m.ed.live() {
		if k != nil && k.t.Exited() {
			m.keep.remove(msg.key, false)
		}
		if k == nil && msg.pane == m.logID && !m.ed.live() {
			next, cmd := m.startShell(msg.ns, msg.pod, msg.container)
			return next.(model), cmd
		}
		return m, nil
	}
	if msg.err == nil && msg.uid != "" && msg.uid == k.uid {
		return m.attachShell(k)
	}
	m.keep.remove(msg.key, true)
	next, cmd := m.startShell(msg.ns, msg.pod, msg.container)
	return next.(model), cmd
}
