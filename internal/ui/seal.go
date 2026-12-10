package ui

import (
	"os"
	"path/filepath"
	"strings"

	"k2/internal/config"
	"k2/internal/kube"

	tea "github.com/charmbracelet/bubbletea"
)

type sealPreview struct {
	subject, ns, name string
	source, doc       string
}

type sealMsg struct {
	pane, ns, name string
	token          int
	res            kube.SealResult
	err            error
}

func (m model) sealPreview() bool {
	return m.stage == "view" && m.vs.sealed != nil && m.vs.sealed.subject == m.subject
}

func (m model) sealRef() (ns, name string, ok bool) {
	if m.secretMode() != "" {
		ns, name = kube.SplitRef(m.vs.secretRef, m.namespace)
		return ns, name, name != ""
	}
	if m.stage != "res" || !kube.IsSecretKind(m.kind) {
		return "", "", false
	}
	it, found := m.selectedItem()
	if !found {
		return "", "", false
	}
	ns, name = kube.SplitRef(it.id, it.desc)
	if ns == "" {
		ns = m.namespace
	}
	return ns, name, name != ""
}

func (m model) sealConfig() kube.SealConfig {
	s := m.cfg.SealedSecrets
	return kube.SealConfig{
		CertFile: s.Cert, CertLabel: config.HomePath(s.Cert),
		Namespace: s.ControllerNamespace, Name: s.ControllerName, Scope: s.Scope,
	}
}

func (m model) sealKey(key string) (tea.Model, tea.Cmd, bool) {
	km := m.cfg.Keys
	switch {
	case km.Seal.Has(key):
		ns, name, ok := m.sealRef()
		if !ok {
			return m, nil, false
		}
		if m.load.active() {
			return m, nil, true
		}
		next, cmd := m.startSeal(ns, name)
		return next, cmd, true
	case m.sealPreview() && km.SealSave.Has(key):
		return m.openSealSave(), nil, true
	case m.sealPreview() && km.CopyAll.Has(key):
		return m, m.copyCmdAs(m.vs.sealed.doc, "sealed secret "+m.vs.sealed.name), true
	case m.sealPreview() && km.Apply.Has(key):
		if next, cmd, blocked := m.readOnlyBlock("apply"); blocked {
			return next, cmd, true
		}
		return m.askSealApply(), nil, true
	}
	return m, nil, false
}

func (m model) startSeal(ns, name string) (tea.Model, tea.Cmd) {
	if m.kubeconfig == "" || m.context == "" {
		m.status = "select kubeconfig and context first"
		return m, nil
	}
	k, kc, ctx, pane, cfg := m.k, m.kubeconfig, m.context, m.logID, m.sealConfig()
	m.status = "sealing " + ns + "/" + name + "…"
	spin := m.startLoad("sealing secret", false)
	token := m.load.token
	return m, tea.Batch(spin, func() tea.Msg {
		res, err := k.SealSecretFor(kc, ctx, ns, name, cfg)
		return sealMsg{pane: pane, ns: ns, name: name, token: token, res: res, err: err}
	})
}

func (m *model) takeSeal(msg sealMsg) {
	if m.load.token == msg.token {
		m.load = load{}
	}
	if msg.err != nil {
		m.status = m.errLine(msg.err)
		return
	}
	m.subject = "sealed " + msg.ns + "/" + msg.name
	m.vs.sealed = &sealPreview{subject: m.subject, ns: msg.ns, name: msg.name, source: msg.res.Source, doc: msg.res.YAML}
	m.vs.secret, m.vs.secretRef, m.vs.vback = "", "", ""
	m.logText = msg.res.YAML
	m.logStick = false
	m.logAt = 0
	m.stage = "view"
	m.status = "sealed with " + msg.res.Source
	if scope := m.cfg.SealedSecrets.Scope; scope != "" && scope != kube.SealStrict {
		m.status += " · " + scope
	}
	if len(msg.res.Others) > 0 {
		m.status += " · also found " + strings.Join(msg.res.Others, ", ") + " (sealed_secrets.controller_namespace picks one)"
	}
}

func (m model) applySealMsg(msg sealMsg) (tea.Model, tea.Cmd) {
	apply := func() { m.takeSeal(msg) }
	if !m.withPane(msg.pane, apply) {
		apply()
	}
	if msg.err != nil {
		return m, m.notify(toneErr, "seal failed")
	}
	return m, m.notify(toneOK, "sealed "+msg.ns+"/"+msg.name)
}

func (m model) sealSource() string {
	if !m.sealPreview() {
		return ""
	}
	return m.vs.sealed.source
}

func (m model) openSealSave() model {
	d := m.newDialog("sealsave", "▣ save sealed secret", "sealedsecret", "", m.vs.sealed.name).
		withField(m.vs.sealed.name+"-sealed.yaml", "file", "file to write, relative to the current directory")
	d.where = ""
	m.dlg = d
	return m
}

func workDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	return dir
}

func (m model) submitSealSave() (tea.Model, tea.Cmd) {
	d := m.dlg
	typed := strings.TrimSpace(d.input.Value())
	if typed == "" {
		d.msg = "type a file name"
		return m, nil
	}
	path := expandPath(typed, workDir())
	if st, err := os.Stat(path); err == nil {
		if st.IsDir() {
			d.msg = config.HomePath(path) + " is a directory"
			return m, nil
		}
		doc := m.vs.sealed.doc
		next := m.ask(askSpec{
			title:    "▣ overwrite file",
			question: "overwrite " + config.HomePath(path) + "?",
			kind:     "sealedsecret", name: m.vs.sealed.name,
			danger: true,
			onYes: func(m model) (tea.Model, tea.Cmd) {
				return m.writeSealed(path, doc)
			},
			onBack: func(m model) (tea.Model, tea.Cmd) {
				m.dlg = d
				return m, nil
			},
		})
		next.dlg.where = ""
		return next, nil
	}
	m.dlg = nil
	return m.writeSealed(path, m.vs.sealed.doc)
}

func (m model) writeSealed(path, doc string) (tea.Model, tea.Cmd) {
	m.dlg = nil
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		m.status = "cannot save: " + err.Error()
		return m, m.notify(toneErr, "cannot save sealed secret")
	}
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		m.status = "cannot save: " + err.Error()
		return m, m.notify(toneErr, "cannot save sealed secret")
	}
	m.status = "saved " + config.HomePath(path)
	return m, m.notify(toneOK, m.status)
}

func (m model) askSealApply() model {
	s := m.vs.sealed
	k, kc, ctx, doc := m.k, m.kubeconfig, m.context, s.doc
	what := "applied sealed secret " + s.ns + "/" + s.name
	next := m.ask(askSpec{
		title:    "⇪ apply sealed secret",
		question: "apply SealedSecret " + s.ns + "/" + s.name + "?",
		kind:     "sealedsecret", ns: s.ns, name: s.name,
		details: []string{
			m.contextLine(),
			"the sealed-secrets controller must run in this cluster",
			"an existing Secret " + s.name + " is not replaced unless it has",
			"the annotation sealedsecrets.bitnami.com/managed=true",
		},
		danger: m.dangerous(),
		onYes: func(m model) (tea.Model, tea.Cmd) {
			running := "applying sealed secret…"
			m.status = running
			return m, m.runAction(running, func() tea.Msg {
				out, err := k.ApplyYAML(kc, ctx, doc)
				return editDoneMsg{what: what, err: err, status: or(out, what)}
			})
		},
	})
	return next
}
