package ui

import (
	"strings"

	"k2/internal/config"
	"k2/internal/kube"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type sealTarget struct {
	pane     string
	ns, name string
	scope    string
	targetNS string
	target   string
}

type sealCertOpt struct {
	cluster bool
	context string
	path    string
	label   string
}

type sealForm struct {
	row     int
	scopeAt int
	certAt  int
	certs   []sealCertOpt
	ns      textinput.Model
	name    textinput.Model
}

type sealStepMsg struct {
	t        sealTarget
	cert     kube.SealCertSource
	ctl      *kube.SealController
	ctlNS    string
	ctlName  string
	found    []kube.SealController
	names    []string
	why      string
	pick     bool
	remember bool
	fallback bool
	local    []sealCertOpt
	err      error
}

func sealInput(value string) textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.CharLimit = 253
	ti.SetValue(value)
	ti.CursorEnd()
	return ti
}

func (m model) sealCertOptions() []sealCertOpt {
	out := []sealCertOpt{{cluster: true, label: "current cluster (newest sealing key)"}}
	for _, c := range m.cfg.SealedSecrets.CertChoices() {
		label := config.HomePath(c.Path)
		if c.Context != "" {
			label = c.Context + ": " + label
		} else {
			label = "default: " + label
		}
		out = append(out, sealCertOpt{context: c.Context, path: c.Path, label: label})
	}
	return out
}

func (m model) openSealForm(ns, name string) (tea.Model, tea.Cmd) {
	if m.kubeconfig == "" || m.context == "" {
		m.status = "select kubeconfig and context first"
		return m, nil
	}
	f := &sealForm{certs: m.sealCertOptions(), ns: sealInput(ns), name: sealInput(name)}
	for i, s := range kube.SealScopes {
		if s == or(m.cfg.SealedSecrets.Scope, kube.SealClusterWide) {
			f.scopeAt = i
		}
	}
	f.syncFocus()
	d := m.newDialog("sealform", "▣ seal secret "+ns+"/"+name, "secret", ns, name)
	d.seal = f
	m.dlg = d
	m.status = "choose scope, certificate and target"
	return m, nil
}

func (f *sealForm) syncFocus() {
	f.ns.Blur()
	f.name.Blur()
	switch f.row {
	case 2:
		f.ns.Focus()
	case 3:
		f.name.Focus()
	}
}

func (f *sealForm) scope() string { return kube.SealScopes[f.scopeAt] }

func (f *sealForm) cert() sealCertOpt { return f.certs[f.certAt] }

func (m model) sealFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	d := m.dlg
	f := d.seal
	key := msg.String()
	switch {
	case key == "tab" || key == "down":
		f.row = (f.row + 1) % 4
		f.syncFocus()
		return m, nil
	case key == "shift+tab" || key == "up":
		f.row = (f.row + 3) % 4
		f.syncFocus()
		return m, nil
	case f.row == 0 && (key == "right" || key == "left" || key == " "):
		step := 1
		if key == "left" {
			step = 2
		}
		f.scopeAt = (f.scopeAt + step) % len(kube.SealScopes)
		return m, nil
	case f.row == 1 && (key == "right" || key == "left" || key == " "):
		step := 1
		if key == "left" {
			step = len(f.certs) - 1
		}
		f.certAt = (f.certAt + step) % len(f.certs)
		return m, nil
	}
	var cmd tea.Cmd
	switch f.row {
	case 2:
		f.ns, cmd = f.ns.Update(msg)
	case 3:
		f.name, cmd = f.name.Update(msg)
	}
	d.msg = ""
	return m, cmd
}

func (m model) submitSealForm() (tea.Model, tea.Cmd) {
	d := m.dlg
	f := d.seal
	tns := strings.TrimSpace(f.ns.Value())
	tname := strings.TrimSpace(f.name.Value())
	if tns == "" || tname == "" {
		d.msg = "target namespace and name cannot be empty"
		return m, nil
	}
	t := sealTarget{pane: m.logID, ns: d.ns, name: d.name, scope: f.scope(), targetNS: tns, target: tname}
	cert := f.cert()
	m.dlg = nil
	if !cert.cluster {
		return m.useLocalSealCert(t, cert, "")
	}
	return m.resolveSealCluster(t)
}

func (m model) useLocalSealCert(t sealTarget, opt sealCertOpt, why string) (tea.Model, tea.Cmd) {
	src, err := kube.LocalSealCert(opt.path, config.HomePath(opt.path))
	if err != nil {
		m.status = m.errLine(err)
		return m, m.notify(toneErr, "seal failed")
	}
	if why != "" {
		src.Reason = why
	}
	return m.askSealConfirm(t, src)
}

func (m model) resolveSealCluster(t sealTarget) (tea.Model, tea.Cmd) {
	k, kc, ctx := m.k, m.kubeconfig, m.context
	ref := m.cfg.SealedSecrets.ControllerFor(ctx)
	remembered := m.sealCtl[ctx]
	local := m.sealCertOptions()[1:]
	m.status = "looking for the sealing certificate…"
	spin := m.startLoad("sealing secret", false)
	return m, tea.Batch(spin, func() tea.Msg {
		msg := sealStepMsg{t: t, local: local}
		switch {
		case ref.Namespace != "":
			msg.ctlNS, msg.ctlName = ref.Namespace, ref.Name
		case remembered != "":
			ns, name, _ := strings.Cut(remembered, "/")
			ctl, err := k.SealControllerIn(kc, ctx, ns, name)
			if err != nil {
				msg.pick, msg.why = true, "the remembered controller namespace "+ns+" has no controller service"
				msg.names, _ = k.Projects(kc, ctx)
				return msg
			}
			msg.ctl = &ctl
		default:
			d := k.DiscoverSealControllers(kc, ctx)
			switch {
			case d.Err != nil && d.Forbidden:
				msg.pick, msg.why = true, "listing services across namespaces is forbidden"
			case d.Err != nil:
				msg.pick, msg.why = true, "cannot list services across namespaces: "+kube.SealShort(d.Err)
			case len(d.Found) == 0:
				msg.pick, msg.why = true, "no sealed-secrets controller service found in "+ctx
			case len(d.Found) > 1:
				msg.pick, msg.why, msg.found = true, "several sealed-secrets controllers found: "+sealList(d.Found), d.Found
			default:
				ctl := d.Found[0]
				msg.ctl = &ctl
			}
			if msg.pick {
				msg.names, _ = k.Projects(kc, ctx)
			}
		}
		return msg
	})
}

func sealList(ctls []kube.SealController) string {
	names := make([]string, len(ctls))
	for i, c := range ctls {
		names[i] = c.String()
	}
	return strings.Join(names, ", ")
}

func (m model) askSealConfirm(t sealTarget, src kube.SealCertSource) (tea.Model, tea.Cmd) {
	details := []string{
		kindDetail("target", t.targetNS+"/"+t.target),
		kindDetail("scope", t.scope),
		kindDetail("certificate", src.Line()),
	}
	if t.targetNS != t.ns || t.target != t.name {
		details = append(details, kindDetail("source", t.ns+"/"+t.name+" in "+m.context))
	}
	if src.Reason != "" {
		details = append(details, kindDetail("fallback", src.Reason))
	}
	next := m.ask(askSpec{
		title:    "▣ seal secret",
		question: "create SealedSecret " + t.targetNS + "/" + t.target + "?",
		kind:     "sealedsecret", ns: t.targetNS, name: t.target,
		details: details,
		onYes: func(m model) (tea.Model, tea.Cmd) {
			return m.runSeal(t, src)
		},
	})
	return next, nil
}

func (m model) runSeal(t sealTarget, src kube.SealCertSource) (tea.Model, tea.Cmd) {
	k, kc, ctx := m.k, m.kubeconfig, m.context
	cfg := kube.SealConfig{Cert: src, Scope: t.scope, TargetNS: t.targetNS, TargetName: t.target}
	m.status = "sealing " + t.ns + "/" + t.name + "…"
	spin := m.startLoad("sealing secret", false)
	token := m.load.token
	return m, tea.Batch(spin, func() tea.Msg {
		res, err := k.SealSecretFor(kc, ctx, t.ns, t.name, cfg)
		return sealMsg{pane: t.pane, ns: t.targetNS, name: t.target, token: token, res: res, err: err, scope: t.scope}
	})
}

func (m model) applySealStep(msg sealStepMsg) (tea.Model, tea.Cmd) {
	m.load = load{}
	if msg.err != nil {
		m.status = m.errLine(msg.err)
		return m, m.notify(toneErr, "seal failed")
	}
	if msg.pick {
		m.dlg = m.sealNSDialog(msg)
		m.status = msg.why
		return m, nil
	}
	if msg.ctlNS != "" {
		return m.lookupSealController(msg.t, msg.ctlNS, msg.ctlName, false)
	}
	if msg.remember && msg.ctl != nil {
		m.rememberSealController(*msg.ctl)
	}
	return m.fetchClusterSealCert(msg.t, *msg.ctl)
}

func (m model) fallbackSealCert(t sealTarget, local []sealCertOpt, why string) (tea.Model, tea.Cmd) {
	pick := local[0]
	for _, o := range local {
		if o.context == m.context {
			pick = o
			break
		}
	}
	for _, o := range local {
		if o.context == "" && pick.context != m.context {
			pick = o
			break
		}
	}
	return m.useLocalSealCert(t, pick, why)
}

func (m model) fetchClusterSealCert(t sealTarget, ctl kube.SealController) (tea.Model, tea.Cmd) {
	k, kc, ctx := m.k, m.kubeconfig, m.context
	local := m.sealCertOptions()[1:]
	m.status = "reading the sealing key…"
	spin := m.startLoad("sealing secret", false)
	return m, tea.Batch(spin, func() tea.Msg {
		src, why := k.ClusterSealCert(kc, ctx, ctl)
		if src.Kind == "" {
			return sealCertMsg{t: t, why: strings.Join(why, "; "), local: local}
		}
		if len(why) > 0 {
			src.Reason = strings.Join(why, "; ")
		}
		return sealCertMsg{t: t, cert: src}
	})
}

type sealCertMsg struct {
	t     sealTarget
	cert  kube.SealCertSource
	why   string
	local []sealCertOpt
}

func (m model) applySealCert(msg sealCertMsg) (tea.Model, tea.Cmd) {
	m.load = load{}
	if msg.cert.Kind == "" {
		if len(msg.local) > 0 {
			return m.fallbackSealCert(msg.t, msg.local, "cluster certificate unavailable: "+msg.why)
		}
		m.status = "cluster certificate unavailable: " + msg.why + ". Set " + kube.SealCertHint
		return m, m.notify(toneErr, "seal failed")
	}
	return m.askSealConfirm(msg.t, msg.cert)
}

func (m model) sealNSDialog(msg sealStepMsg) *dialog {
	d := m.newDialog("sealns", "▣ sealed-secrets controller namespace", "secret", msg.t.ns, msg.t.name).
		withField("", "filter namespaces", msg.why+". Pick the namespace where the sealed-secrets controller runs (remembered for "+m.context+"). No list access? Type the namespace and press enter.")
	d.pool = msg.names
	d.scope = msg.t.scope
	d.sealTarget = &msg.t
	d.filterNS()
	seen := map[string]bool{}
	var front []string
	for _, c := range msg.found {
		if !seen[c.Namespace] {
			seen[c.Namespace] = true
			front = append(front, c.Namespace)
		}
	}
	if len(front) > 0 {
		var rest []string
		for _, n := range d.options {
			if !seen[n] {
				rest = append(rest, n)
			}
		}
		d.options = append(front, rest...)
	}
	d.idx = 0
	if len(d.pool) == 0 {
		d.hint = msg.why + ". Type the namespace of the sealed-secrets controller and press enter (remembered for " + m.context + ")."
	}
	return d
}

func (m model) sealNSKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	d := m.dlg
	key := msg.String()
	switch {
	case len(d.options) > 0 && (key == "down" || key == "tab"):
		d.idx = (d.idx + 1) % len(d.options)
		return m, nil
	case len(d.options) > 0 && (key == "up" || key == "shift+tab"):
		d.idx = (d.idx - 1 + len(d.options)) % len(d.options)
		return m, nil
	}
	var cmd tea.Cmd
	d.input, cmd = d.input.Update(msg)
	d.msg = ""
	d.filterNS()
	return m, cmd
}

func (m model) submitSealNS() (tea.Model, tea.Cmd) {
	d := m.dlg
	typed := strings.TrimSpace(d.input.Value())
	pick := d.picked()
	for _, n := range d.pool {
		if n == typed {
			pick = typed
		}
	}
	if pick == "" {
		pick = typed
	}
	if pick == "" {
		d.msg = "pick or type a namespace"
		return m, nil
	}
	t := sealTarget{}
	if d.sealTarget != nil {
		t = *d.sealTarget
	}
	m.dlg = nil
	return m.lookupSealController(t, pick, "", true)
}

func (m model) lookupSealController(t sealTarget, ns, name string, remember bool) (tea.Model, tea.Cmd) {
	k, kc, ctx := m.k, m.kubeconfig, m.context
	local := m.sealCertOptions()[1:]
	m.status = "looking for the controller in " + ns + "…"
	spin := m.startLoad("sealing secret", false)
	return m, tea.Batch(spin, func() tea.Msg {
		ctl, err := k.SealControllerIn(kc, ctx, ns, name)
		if err != nil {
			names, _ := k.Projects(kc, ctx)
			return sealStepMsg{t: t, pick: true, why: err.Error(), names: names, local: local}
		}
		return sealStepMsg{t: t, ctl: &ctl, remember: remember}
	})
}

func (m *model) rememberSealController(ctl kube.SealController) {
	if m.sealCtl == nil {
		m.sealCtl = map[string]string{}
	}
	if m.sealCtl[m.context] != ctl.String() {
		m.sealCtl[m.context] = ctl.Namespace
		if ctl.Name != "" {
			m.sealCtl[m.context] = ctl.String()
		}
		m.save()
	}
}

func (m model) sealFormRows(inner int) []string {
	f := m.dlg.seal
	labels := []string{"scope", "certificate", "target namespace", "target name"}
	values := []string{f.scope(), f.cert().label, "", ""}
	notes := map[string]string{
		kube.SealStrict:        "only this namespace and name can unseal it",
		kube.SealNamespaceWide: "any name in this namespace can unseal it",
		kube.SealClusterWide:   "any namespace and name can unseal it",
	}
	nameW := 0
	for _, l := range labels {
		nameW = max(nameW, len(l))
	}
	var out []string
	for i, l := range labels {
		mark, st := "  ", dimStyle
		if i == f.row {
			mark, st = "▸ ", keyStyle
		}
		label := st.Render(mark + l + strings.Repeat(" ", nameW-len(l)+1))
		var val string
		switch i {
		case 0:
			val = itemStyle.Render(values[i]) + dimStyle.Render("  "+notes[values[i]])
			if i == f.row {
				val += dimStyle.Render("  ←→ changes")
			}
		case 1:
			val = itemStyle.Render("‹ " + values[i] + " ›")
			if i == f.row && len(f.certs) > 1 {
				val += dimStyle.Render("  ←→ changes")
			}
		case 2:
			val = f.ns.View()
		case 3:
			val = f.name.View()
		}
		out = append(out, clipLine(label+val, inner))
	}
	if m.dlg.msg != "" {
		out = append(out, warnStyle.Render(m.dlg.msg))
	}
	return out
}
