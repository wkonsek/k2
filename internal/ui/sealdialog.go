package ui

import (
	"os"
	"strings"
	"time"

	"k2/internal/config"
	"k2/internal/kube"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type sealTarget struct {
	pane     string
	ns, name string
	scope    string
	targetNS string
	target   string
	secret   string
}

type sealCertOpt struct {
	cluster bool
	file    bool
	src     kube.SealCertSource
	hasSrc  bool
	context string
	path    string
	label   string
}

type sealForm struct {
	row          int
	scopeAt      int
	certAt       int
	certs        []sealCertOpt
	ns           textinput.Model
	name         textinput.Model
	secret       textinput.Model
	secretEdited bool
	file         textinput.Model
	probe        sealProbe
	back         *dialog
	picked       string
	submitAfter  bool
	submitTarget sealTarget
}

const (
	probeChecking = "checking"
	probeFound    = "found"
	probePick     = "pick"
	probeNoKey    = "nokey"
)

type sealProbe struct {
	state string
	text  string
	src   kube.SealCertSource
}

type sealProbeMsg struct {
	seq    int
	state  string
	text   string
	src    kube.SealCertSource
	srcs   []kube.SealCertSource
	ns     string
	manual bool
	ctl    kube.SealController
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
	brief    string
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
	return m.sealCertOptionsFor(nil)
}

func (m model) sealCertOptionsFor(srcs []kube.SealCertSource) []sealCertOpt {
	var out []sealCertOpt
	if len(srcs) == 0 {
		out = append(out, sealCertOpt{cluster: true, label: "current cluster (newest sealing key)"})
	}
	for _, src := range srcs {
		out = append(out, sealCertOpt{cluster: true, src: src, hasSrc: true})
	}
	out = append(out, m.sealLocalOptions()...)
	return append(out, sealCertOpt{file: true, label: "local file"})
}

func (m model) sealLocalOptions() []sealCertOpt {
	var out []sealCertOpt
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
	f := &sealForm{certs: m.sealCertOptions(), ns: sealInput(ns), name: sealInput(name), secret: sealInput(name), file: sealInput("")}
	f.file.Placeholder = "~/certs/sealed-secrets.pem"
	f.probe = sealProbe{state: probeChecking}
	for i, s := range kube.SealScopes {
		if s == or(m.cfg.SealedSecrets.Scope, kube.SealClusterWide) {
			f.scopeAt = i
		}
	}
	f.syncFocus()
	d := m.newDialog("sealform", "▣ seal secret "+ns+"/"+name, "secret", ns, name)
	d.seal = f
	m.dlgSeq++
	d.seq = m.dlgSeq
	m.dlg = d
	m.status = "choose scope, certificate and target"
	return m, m.probeSealCluster(d.seq)
}

func (f *sealForm) rows() []string {
	rows := []string{"scope", "cert"}
	if f.cert().file {
		rows = append(rows, "file")
	}
	return append(rows, "ns", "name", "secret")
}

func (f *sealForm) at() string {
	rows := f.rows()
	if f.row >= len(rows) {
		f.row = len(rows) - 1
	}
	return rows[f.row]
}

func (f *sealForm) syncFocus() {
	f.ns.Blur()
	f.name.Blur()
	f.secret.Blur()
	f.file.Blur()
	switch f.at() {
	case "ns":
		f.ns.Focus()
	case "name":
		f.name.Focus()
	case "secret":
		f.secret.Focus()
	case "file":
		f.file.Focus()
	}
}

func sealSrcBrief(src kube.SealCertSource) string {
	brief := src.Name
	if src.Kind == kube.SealCertService {
		brief = src.Desc + " /v1/cert.pem"
	}
	if !src.Created.IsZero() {
		brief += ", " + src.Created.UTC().Format("2006-01-02") + ", " + kube.SealAge(src.Created, time.Now())
	}
	if src.Newest {
		brief += ", newest"
	}
	return brief
}

func sealSrcLine(src kube.SealCertSource) string {
	if src.Created.IsZero() {
		return src.Line()
	}
	age := kube.SealAge(src.Created, time.Now())
	if src.Kind == kube.SealCertService {
		return src.Line() + " (cert from " + src.Created.UTC().Format("2006-01-02") + ", " + age + " ago)"
	}
	if src.Kind != kube.SealCertKey {
		return src.Line()
	}
	line := "sealing key " + src.Name + " (created " + src.Created.UTC().Format("2006-01-02 15:04 UTC") + ", " + age + " ago"
	if src.Newest {
		line += ", newest"
	}
	return line + ")"
}

func (f *sealForm) clusterLabel() string {
	if o := f.cert(); o.cluster && o.hasSrc {
		return "current cluster (" + sealSrcBrief(o.src) + ")"
	}
	switch f.probe.state {
	case probeFound:
		return "current cluster (" + f.probe.src.Brief + ")"
	case probePick:
		return "current cluster (" + f.probe.text + " — enter to pick namespace)"
	case probeNoKey:
		return "current cluster (" + f.probe.text + " — enter to retry)"
	}
	return "current cluster (checking…)"
}

func (f *sealForm) certLabel() string {
	o := f.cert()
	if o.cluster {
		return f.clusterLabel()
	}
	return o.label
}

func (m model) probeSealCluster(seq int) tea.Cmd {
	k, kc, ctx := m.k, m.kubeconfig, m.context
	ref := m.cfg.SealedSecrets.ControllerFor(ctx)
	remembered := m.sealCtl[ctx]
	return func() tea.Msg {
		out := sealProbeMsg{seq: seq}
		step := sealControllerStep(k, kc, ctx, ref, remembered, false)
		if step.pick {
			out.state, out.text = probePick, step.brief
			return out
		}
		if step.ctlNS != "" {
			ctl, err := k.SealControllerIn(kc, ctx, step.ctlNS, step.ctlName)
			if err != nil {
				out.state, out.text = probePick, "no controller service in "+step.ctlNS
				return out
			}
			step.ctl = &ctl
		}
		srcs, why := k.ClusterSealCerts(kc, ctx, *step.ctl)
		if len(srcs) == 0 {
			out.state, out.text = probeNoKey, "no readable sealing key in "+step.ctl.Namespace
			return out
		}
		src := srcs[0]
		if len(why) > 0 {
			src.Reason = strings.Join(why, "; ")
		}
		out.state, out.src, out.srcs = probeFound, src, srcs
		return out
	}
}

func (m model) probeSealNamespace(seq int, ns string) tea.Cmd {
	k, kc, ctx := m.k, m.kubeconfig, m.context
	return func() tea.Msg {
		out := sealProbeMsg{seq: seq, ns: ns, manual: true}
		ctl, err := k.SealControllerIn(kc, ctx, ns, "")
		if err != nil {
			ctl = kube.SealController{Namespace: ns}
		}
		out.ctl = ctl
		srcs, why := k.ClusterSealCerts(kc, ctx, ctl)
		if len(srcs) == 0 {
			out.state, out.text = probeNoKey, "no readable sealing key in "+ns
			if err != nil && len(why) > 0 {
				out.text = kube.SealShort(err)
			}
			return out
		}
		src := srcs[0]
		if len(why) > 0 {
			src.Reason = strings.Join(why, "; ")
		}
		out.state, out.src, out.srcs = probeFound, src, srcs
		return out
	}
}

func (m model) applySealProbe(msg sealProbeMsg) (tea.Model, tea.Cmd) {
	d := m.dlg
	if d != nil && d.act == "fpath" && d.parent != nil {
		d = d.parent
	}
	if d == nil || d.act != "sealform" || d.seal == nil || d.seq != msg.seq {
		return m, nil
	}
	f := d.seal
	f.probe = sealProbe{state: msg.state, text: msg.text, src: msg.src}
	if f.submitAfter && !msg.manual {
		f.submitAfter = false
		if msg.state == probeFound {
			m.dlg = nil
			return m.askSealConfirm(f.submitTarget, msg.src)
		}
		if msg.state == probePick || msg.state == probeNoKey {
			return m.openSealNSFromForm(f.submitTarget, f.probe)
		}
	}
	if msg.manual {
		f.picked = msg.ns
		if msg.state == probeFound {
			m.rememberSealController(msg.ctl)
		}
	}
	f.setClusterKeys(m, msg.srcs)
	return m, nil
}

func (f *sealForm) setClusterKeys(m model, srcs []kube.SealCertSource) {
	prev := f.cert()
	opts := m.sealCertOptionsFor(srcs)
	f.certs = opts
	f.certAt = 0
	if !prev.cluster {
		for i, o := range opts {
			if !o.cluster && o.file == prev.file && o.path == prev.path && o.context == prev.context {
				f.certAt = i
			}
		}
	} else if prev.hasSrc {
		for i, o := range opts {
			if o.hasSrc && o.src.Name == prev.src.Name && o.src.Kind == prev.src.Kind {
				f.certAt = i
			}
		}
	}
	f.row = min(f.row, len(f.rows())-1)
	f.syncFocus()
}

func (f *sealForm) scope() string { return kube.SealScopes[f.scopeAt] }

func (f *sealForm) cert() sealCertOpt { return f.certs[f.certAt] }

func (m model) sealFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	d := m.dlg
	f := d.seal
	key := msg.String()
	at := f.at()
	switch {
	case at == "file" && m.cfg.Keys.Complete.Has(key):
		m.completeSealFile()
		return m, nil
	case at == "file" && key == "ctrl+p":
		return m.openSealCertPicker()
	case key == "tab" || key == "down":
		f.row = (f.row + 1) % len(f.rows())
		f.syncFocus()
		return m, nil
	case key == "shift+tab" || key == "up":
		f.row = (f.row + len(f.rows()) - 1) % len(f.rows())
		f.syncFocus()
		return m, nil
	case at == "scope" && (key == "right" || key == "left" || key == " "):
		step := 1
		if key == "left" {
			step = 2
		}
		f.scopeAt = (f.scopeAt + step) % len(kube.SealScopes)
		return m, nil
	case at == "cert" && (key == "right" || key == "left" || key == " "):
		step := 1
		if key == "left" {
			step = len(f.certs) - 1
		}
		f.certAt = (f.certAt + step) % len(f.certs)
		d.msg = ""
		return m, nil
	case at == "cert" && key == "ctrl+p" && f.cert().file:
		return m.openSealCertPicker()
	}
	d.cands, d.candBase, d.candAt = nil, "", -1
	var cmd tea.Cmd
	switch at {
	case "ns":
		f.ns, cmd = f.ns.Update(msg)
	case "name":
		f.name, cmd = f.name.Update(msg)
		if !f.secretEdited {
			f.secret.SetValue(f.name.Value())
			f.secret.CursorEnd()
		}
	case "secret":
		before := f.secret.Value()
		f.secret, cmd = f.secret.Update(msg)
		if f.secret.Value() != before {
			f.secretEdited = true
		}
	case "file":
		f.file, cmd = f.file.Update(msg)
	}
	d.msg = ""
	return m, cmd
}

func (m model) completeSealFile() {
	d := m.dlg
	f := d.seal
	d.msg = ""
	if len(d.cands) > 1 && d.candBase != "" {
		d.candAt = (d.candAt + 1) % len(d.cands)
		f.file.SetValue(d.candBase + d.cands[d.candAt])
		f.file.CursorEnd()
		return
	}
	value, cands := completeExtFile(f.file.Value(), "", certExts)
	switch {
	case value == "" && len(cands) == 0:
		d.msg = "no matching certificate file"
	case len(cands) > 1:
		d.cands, d.candAt = cands, -1
		d.candBase = splitBase(value)
		f.file.SetValue(value)
	default:
		d.cands = nil
		f.file.SetValue(value)
	}
	f.file.CursorEnd()
}

func (m model) openSealCertPicker() (tea.Model, tea.Cmd) {
	d := m.dlg
	f := d.seal
	back := func(m model) (tea.Model, tea.Cmd) {
		m.dlg = d
		d.msg = ""
		f.focusFile()
		return m, nil
	}
	return m.openCertPath(yamlPickerStart(strings.TrimSpace(f.file.Value())),
		func(m model, path string) (tea.Model, tea.Cmd) {
			if path != "" {
				f.file.SetValue(path)
				f.file.CursorEnd()
			}
			return back(m)
		}, back)
}

func (f *sealForm) focusFile() {
	for i, r := range f.rows() {
		if r == "file" {
			f.row = i
		}
	}
	f.syncFocus()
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
	secret := strings.TrimSpace(f.secret.Value())
	if secret == "" {
		secret = tname
	}
	t := sealTarget{pane: m.logID, ns: d.ns, name: d.name, scope: f.scope(), targetNS: tns, target: tname, secret: secret}
	cert := f.cert()
	switch {
	case cert.file:
		typed := strings.TrimSpace(f.file.Value())
		if typed == "" {
			d.msg = "type a certificate file path, or press ctrl+p to browse"
			return m, nil
		}
		cert.path = expandPath(typed, "")
		src, err := kube.LocalSealCert(cert.path, config.HomePath(cert.path))
		if err != nil {
			d.msg = sealFileErr(err, cert.path)
			return m, nil
		}
		m.dlg = nil
		return m.askSealConfirm(t, src)
	case !cert.cluster:
		src, err := kube.LocalSealCert(cert.path, config.HomePath(cert.path))
		if err != nil {
			d.msg = sealFileErr(err, cert.path)
			return m, nil
		}
		m.dlg = nil
		return m.askSealConfirm(t, src)
	}
	probe := f.probe
	if probe.state == probeFound && !cert.hasSrc && cert.cluster {
		for _, o := range f.certs {
			if o.cluster && o.hasSrc {
				cert = o
				break
			}
		}
	}
	if cert.hasSrc && probe.state == probeFound {
		m.dlg = nil
		return m.askSealConfirm(t, cert.src)
	}
	if probe.state == probePick || probe.state == probeNoKey {
		return m.openSealNSFromForm(t, probe)
	}
	f.submitAfter, f.submitTarget = true, t
	m.status = "looking for the sealing certificate…"
	return m, m.probeSealCluster(d.seq)
}

func (m model) openSealNSFromForm(t sealTarget, probe sealProbe) (tea.Model, tea.Cmd) {
	form := m.dlg
	why := probe.text
	if why == "" {
		why = "controller namespace unknown"
	}
	k, kc, ctx := m.k, m.kubeconfig, m.context
	m.status = why
	return m, func() tea.Msg {
		names, _ := k.Projects(kc, ctx)
		return sealFormNSMsg{form: form, t: t, why: why, names: names}
	}
}

type sealFormNSMsg struct {
	form  *dialog
	t     sealTarget
	why   string
	names []string
}

func (m model) applySealFormNS(msg sealFormNSMsg) (tea.Model, tea.Cmd) {
	if m.dlg != msg.form {
		return m, nil
	}
	d := m.sealNSDialog(sealStepMsg{t: msg.t, why: msg.why, names: msg.names})
	d.parent = msg.form
	msg.form.seal.back = msg.form
	m.dlg = d
	return m, nil
}

func sealFileErr(err error, path string) string {
	if os.IsNotExist(err) {
		return "no such file: " + config.HomePath(path)
	}
	return kube.SealShort(err)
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

func sealControllerStep(k kube.Client, kc, ctx string, ref config.SealControllerRef, remembered string, withNames bool) sealStepMsg {
	msg := sealStepMsg{}
	names := func() {
		if withNames {
			msg.names, _ = k.Projects(kc, ctx)
		}
	}
	switch {
	case ref.Namespace != "":
		msg.ctlNS, msg.ctlName = ref.Namespace, ref.Name
	case remembered != "":
		ns, name, _ := strings.Cut(remembered, "/")
		ctl, err := k.SealControllerIn(kc, ctx, ns, name)
		if err != nil {
			msg.pick, msg.why = true, "the remembered controller namespace "+ns+" has no controller service"
			msg.brief = "no controller service in " + ns
			names()
			return msg
		}
		msg.ctl = &ctl
	default:
		d := k.DiscoverSealControllers(kc, ctx)
		switch {
		case d.Err != nil && d.Forbidden:
			msg.pick, msg.why, msg.brief = true, "listing services across namespaces is forbidden", "controller lookup forbidden"
		case d.Err != nil:
			msg.pick, msg.why, msg.brief = true, "cannot list services across namespaces: "+kube.SealShort(d.Err), "controller lookup failed"
		case len(d.Found) == 0:
			msg.pick, msg.why, msg.brief = true, "no sealed-secrets controller service found in "+ctx, "controller not found"
		case len(d.Found) > 1:
			msg.pick, msg.why, msg.found, msg.brief = true, "several sealed-secrets controllers found: "+sealList(d.Found), d.Found, "several controllers found"
		default:
			ctl := d.Found[0]
			msg.ctl = &ctl
		}
		if msg.pick {
			names()
		}
	}
	return msg
}

func (m model) resolveSealCluster(t sealTarget) (tea.Model, tea.Cmd) {
	k, kc, ctx := m.k, m.kubeconfig, m.context
	ref := m.cfg.SealedSecrets.ControllerFor(ctx)
	remembered := m.sealCtl[ctx]
	local := m.sealLocalOptions()
	m.status = "looking for the sealing certificate…"
	spin := m.startLoad("sealing secret", false)
	return m, tea.Batch(spin, func() tea.Msg {
		msg := sealControllerStep(k, kc, ctx, ref, remembered, true)
		msg.t, msg.local = t, local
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
		kindDetail("secret name", t.secret),
		kindDetail("scope", t.scope),
		kindDetail("certificate", sealSrcLine(src)),
		"local preview only — nothing is applied to the cluster or saved to disk",
	}
	if t.targetNS != t.ns || t.target != t.name {
		details = append(details, kindDetail("source", t.ns+"/"+t.name+" in "+m.context))
	}
	if src.Reason != "" {
		details = append(details, kindDetail("fallback", src.Reason))
	}
	next := m.ask(askSpec{
		title:    "▣ seal secret",
		question: "generate SealedSecret YAML locally for " + t.targetNS + "/" + t.target + "?",
		kind:     "sealedsecret", ns: t.targetNS, name: t.target,
		details: details,
		onYes: func(m model) (tea.Model, tea.Cmd) {
			return m.runSeal(t, src)
		},
	})
	if next.dlg != nil {
		next.dlg.local = true
	}
	return next, nil
}

func (m model) runSeal(t sealTarget, src kube.SealCertSource) (tea.Model, tea.Cmd) {
	k, kc, ctx := m.k, m.kubeconfig, m.context
	cfg := kube.SealConfig{Cert: src, Scope: t.scope, TargetNS: t.targetNS, TargetName: t.target, TargetSecretName: t.secret}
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
	local := m.sealLocalOptions()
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
	if d.parent != nil && d.parent.seal != nil {
		form := d.parent
		m.dlg = form
		f := form.seal
		f.probe = sealProbe{state: probeChecking}
		f.setClusterKeys(m, nil)
		for i, r := range f.rows() {
			if r == "cert" {
				f.row = i
			}
		}
		f.syncFocus()
		m.dlgSeq++
		form.seq = m.dlgSeq
		m.status = "looking for sealing keys in " + pick + "…"
		return m, m.probeSealNamespace(form.seq, pick)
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
	local := m.sealLocalOptions()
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
	d := m.dlg
	f := d.seal
	rows := f.rows()
	titles := map[string]string{"scope": "scope", "cert": "certificate", "file": "certificate file", "ns": "target namespace", "name": "target name", "secret": "target secret name"}
	notes := map[string]string{
		kube.SealStrict:        "only this namespace and name can unseal it",
		kube.SealNamespaceWide: "any name in this namespace can unseal it",
		kube.SealClusterWide:   "any namespace and name can unseal it",
	}
	nameW := 0
	for _, r := range rows {
		nameW = max(nameW, len(titles[r]))
	}
	var out []string
	for i, r := range rows {
		mark, st := "  ", dimStyle
		if i == f.row {
			mark, st = "▸ ", keyStyle
		}
		label := st.Render(mark + titles[r] + strings.Repeat(" ", nameW-len(titles[r])+1))
		var val string
		switch r {
		case "scope":
			val = itemStyle.Render(f.scope()) + dimStyle.Render("  "+notes[f.scope()])
			if i == f.row {
				val += dimStyle.Render("  ←→ changes")
			}
		case "cert":
			val = itemStyle.Render("‹ " + f.certLabel() + " ›")
			if i == f.row {
				val += dimStyle.Render("  ←→ changes")
			}
		case "file":
			val = f.file.View()
			if i == f.row && strings.TrimSpace(f.file.Value()) == "" {
				val += dimStyle.Render("  ctrl+p browses")
			}
		case "ns":
			val = f.ns.View()
		case "name":
			val = f.name.View()
		case "secret":
			val = f.secret.View()
		}
		if r == "cert" {
			out = append(out, wrapRow(label, val, inner)...)
		} else {
			out = append(out, clipLine(label+val, inner))
		}
		if r == "file" && i == f.row {
			out = append(out, d.candLines()...)
		}
	}
	if sec := strings.TrimSpace(f.secret.Value()); sec != "" && sec != strings.TrimSpace(f.name.Value()) {
		out = append(out, dimStyle.Render("controller names the Secret after target name"))
	}
	if d.msg != "" {
		out = append(out, warnStyle.Render(d.msg))
	}
	return out
}

func wrapRow(label, val string, inner int) []string {
	lead := lipgloss.Width(label)
	room := max(inner-lead, 10)
	parts := strings.Split(ansi.Wordwrap(val, room, ""), "\n")
	out := []string{label + parts[0]}
	for _, p := range parts[1:] {
		out = append(out, strings.Repeat(" ", lead)+p)
	}
	return out
}
