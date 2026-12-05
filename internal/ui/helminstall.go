package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"k2/internal/config"
	"k2/internal/kube"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type helmOp struct {
	act                                                   string
	name, chart, version                                  string
	ns, values                                            string
	createNS                                              bool
	catalog                                               string
	masterKey                                             string
	autoName, autoNS, autoValues, autoVersion, autoCreate bool
	manualCreate, allowChart                              bool
	current                                               kube.HelmRelease
	fromVer, newest                                       string
	charts                                                []kube.HelmChart
	versions                                              []string
	preview, summary                                      string
}

type helmField struct {
	key, label string
	input      textinput.Model
	locked     bool
	toggle     bool
	action     bool
	on         bool
	note       string
	tag        string
}

type helmSearchMsg struct {
	seq    int
	charts []kube.HelmChart
	err    error
}

type helmVersMsg struct {
	seq      int
	chart    string
	versions []string
	err      error
}

type helmTplMsg struct {
	pane          string
	token         int
	text, summary string
	err           error
}

func (m model) needHelmCLI(act string) (string, tea.Model, tea.Cmd, bool) {
	bin := m.helmCLI()
	if bin != "" {
		return bin, m, nil, true
	}
	why := "helm.binary is empty"
	if m.cfg.Helm.Binary != "" {
		why = m.cfg.Helm.Binary + " is not in PATH"
	}
	m.status = act + " needs the helm CLI (" + why + ")"
	return "", m, m.notify(toneWarn, act+" needs the helm CLI"), false
}

func (m model) openHelmInstall(op helmOp) (tea.Model, tea.Cmd) {
	if op.act == "" {
		op.act = "install"
	}
	if next, cmd, blocked := m.readOnlyBlock(op.act); blocked {
		return next, cmd
	}
	if m.kubeconfig == "" || m.context == "" {
		m.status = "select kubeconfig and context first"
		return m, nil
	}
	_, next, cmd, ok := m.needHelmCLI(op.act)
	if !ok {
		return next, cmd
	}
	if op.ns == "" {
		op.ns = m.namespace
	}
	if op.act == "install" && op.ns == "" {
		op.ns = "default"
	}
	title := "✚ helm install"
	if op.act == "upgrade" {
		title = "↑ helm upgrade"
	}
	d := m.newDialog("helminstall", title, "helm", op.ns, op.name)
	m.dlgSeq++
	d.seq = m.dlgSeq
	m.fillHelmForm(d, &op)
	m.vs.hop = &op
	m.dlg = d
	m.maybeFillCatalog()
	m.syncHelmVersionStatus()
	k, bin, seq := m.k, m.cfg.Helm.Binary, d.seq
	search := func() tea.Msg {
		out, err := k.HelmOut(bin, kube.HelmSearchJSONArgs("", false)...)
		if err != nil {
			return helmSearchMsg{seq: seq, err: err}
		}
		return helmSearchMsg{seq: seq, charts: kube.ParseHelmSearchJSON(out)}
	}
	return m, tea.Batch(search, m.fetchHelmChartInfo(op.chart, op.fromVer, d.seq))
}

func (m model) openHelmUpgrade(r kube.HelmRelease) (tea.Model, tea.Cmd) {
	name, ver := releaseChartParts(r)
	op := helmOp{act: "upgrade", name: r.Name, ns: r.Namespace, current: r, chart: name, version: ver, fromVer: ver}
	if ref, ok := catalogChartRef(m.cfg.Charts(), name); ok {
		op.chart = ref
	}
	if dir, err := os.MkdirTemp("", "k2-helm-"); err == nil {
		path := filepath.Join(dir, r.Name+"-values.yaml")
		if os.WriteFile(path, []byte(m.releaseValuesYAML(r)), 0o600) == nil {
			op.values = path
		}
	}
	return m.openHelmInstall(op)
}

func splitReleaseChart(chart string) (name, version string) {
	return kube.SplitChartRev(chart)
}

func helmFieldInput(value, placeholder string) textinput.Model {
	ti := textinput.New()
	ti.Prompt = "› "
	ti.PromptStyle, ti.TextStyle = keyStyle, itemStyle
	ti.CharLimit = 512
	ti.SetValue(value)
	ti.CursorEnd()
	return ti
}

func (m *model) fillHelmForm(d *dialog, op *helmOp) {
	locked := op.act == "upgrade"
	chartLocked := locked && kube.IsChartRef(op.chart)
	chartHint := "repo/chart"
	if locked && !chartLocked {
		chartHint = "repo/chart or oci://..."
	}
	fields := []helmField{
		{key: "name", label: "release", input: helmFieldInput(op.name, "kafbat-ui"), locked: locked},
		{key: "chart", label: "chart", input: helmFieldInput(op.chart, chartHint), locked: chartLocked},
		{key: "version", label: "version", input: helmFieldInput(op.version, "latest")},
		{key: "ns", label: "namespace", input: helmFieldInput(op.ns, "default"), locked: locked},
	}
	if op.act == "install" {
		fields = append(fields, helmField{key: "create", label: "create ns", input: helmFieldInput("", ""), toggle: true})
	}
	fields = append(fields,
		helmField{key: "values", label: "values", input: helmFieldInput(op.values, "path to values.yaml")},
		helmField{key: "defaults", label: "chart defaults", input: helmFieldInput("", ""), action: true},
	)
	focus := 0
	if locked {
		focus = 2
	}
	d.hfields = fields
	d.hcreate = op.createNS
	d.idx = focus
	d.editing = false
	if op.masterKey == "" {
		op.masterKey = m.prefillSealedMasterKey(op.chart, op.catalog)
	}
}

func isFormDialog(act string) bool {
	return act == "helminstall" || act == "kindcreate" || act == "kindcharts"
}

func (m *model) enterFormEdit() {
	d := m.dlg
	if d == nil || d.idx < 0 || d.idx >= len(d.hfields) || !d.hfields[d.idx].typed() {
		return
	}
	d.editing = true
	helmFocus(&d.hfields[d.idx])
}

func (m *model) leaveFormEdit() {
	d := m.dlg
	if d == nil {
		return
	}
	d.editing = false
	if d.idx >= 0 && d.idx < len(d.hfields) {
		helmBlur(&d.hfields[d.idx])
	}
	d.cands, d.candBase, d.candAt = nil, "", -1
}

func (m model) helmFormHint(act string) string {
	k := m.cfg.Keys
	if m.dlg != nil && m.dlg.editing {
		return "enter done · esc done · " + k.FormSubmit.Short() + " save and preview"
	}
	submit := k.FormSubmit.Short() + " save and preview · " + k.Cancel.Short() + "/q cancel"
	if m.dlg != nil && m.dlg.idx >= 0 && m.dlg.idx < len(m.dlg.hfields) && m.dlg.hfields[m.dlg.idx].key == "chart" {
		return "tab/shift+tab cycle charts · j/k move · " + submit
	}
	if m.dlg != nil && m.dlg.idx >= 0 && m.dlg.idx < len(m.dlg.hfields) && m.dlg.hfields[m.dlg.idx].key == "masterkey" {
		return "enter edit · ctrl+p browses · " + submit
	}
	if m.dlg != nil && m.dlg.idx >= 0 && m.dlg.idx < len(m.dlg.hfields) && m.dlg.hfields[m.dlg.idx].key == "values" {
		return "enter edits · " + submit
	}
	if m.dlg != nil && m.dlg.idx >= 0 && m.dlg.idx < len(m.dlg.hfields) && m.dlg.hfields[m.dlg.idx].key == "version" {
		return "enter lists versions · j/k move · " + submit
	}
	return "enter edit · j/k move · " + submit
}

func (m *model) stashHelmForm() {
	if m.dlg == nil || m.vs.hop == nil {
		return
	}
	op := *m.vs.hop
	for _, f := range m.dlg.hfields {
		switch f.key {
		case "name":
			op.name = strings.TrimSpace(f.input.Value())
		case "chart":
			op.chart = strings.TrimSpace(f.input.Value())
		case "version":
			op.version = strings.TrimSpace(f.input.Value())
		case "ns":
			op.ns = strings.TrimSpace(f.input.Value())
		case "values":
			op.values = strings.TrimSpace(f.input.Value())
		case "masterkey":
			op.masterKey = strings.TrimSpace(f.input.Value())
		}
	}
	op.createNS = m.dlg.hcreate
	m.vs.hop = &op
}

func (m model) applyHelmSearch(msg helmSearchMsg) (tea.Model, tea.Cmd) {
	if m.dlg == nil || m.dlg.act != "helminstall" || m.dlg.seq != msg.seq {
		return m, nil
	}
	if msg.err != nil {
		m.dlg.msg = msg.err.Error()
		return m, nil
	}
	if m.vs.hop != nil {
		op := *m.vs.hop
		op.charts = msg.charts
		if op.act == "upgrade" && !strings.Contains(op.chart, "/") {
			if hit := matchChart(msg.charts, op.chart); hit != "" {
				op.chart = hit
				setHelmField(m.dlg, "chart", hit)
			}
		}
		m.vs.hop = &op
		m.syncHelmChartSuggest()
		return m, m.fetchHelmVersions(op.chart, msg.seq)
	}
	return m, nil
}

func matchChart(charts []kube.HelmChart, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	var loose string
	for _, c := range kube.ChartNames(charts) {
		if c == name || strings.HasSuffix(c, "/"+name) {
			return c
		}
		if loose == "" && (strings.Contains(c, name) || strings.HasSuffix(name, c)) {
			loose = c
		}
	}
	return loose
}

func setHelmField(d *dialog, key, value string) {
	for i := range d.hfields {
		if d.hfields[i].key == key {
			d.hfields[i].input.SetValue(value)
			d.hfields[i].input.CursorEnd()
		}
	}
}

func helmFieldValue(d *dialog, key string) string {
	for _, f := range d.hfields {
		if f.key == key {
			return strings.TrimSpace(f.input.Value())
		}
	}
	return ""
}

func (m model) fetchHelmVersions(chart string, seq int) tea.Cmd {
	ver := ""
	if m.vs.hop != nil {
		ver = m.vs.hop.fromVer
		if ver == "" {
			ver = m.vs.hop.version
		}
	}
	return m.fetchHelmChartInfo(chart, ver, seq)
}

func (m model) applyHelmVers(msg helmVersMsg) (tea.Model, tea.Cmd) {
	if m.dlg == nil || m.dlg.act != "helminstall" || m.dlg.seq != msg.seq {
		return m, nil
	}
	if m.vs.hop == nil || helmFieldValue(m.dlg, "chart") != msg.chart {
		return m, nil
	}
	return m.applyHelmVersionList(msg.versions, msg.err != nil)
}

func (m model) applyHelmResolve(msg helmResolveMsg) (tea.Model, tea.Cmd) {
	if m.dlg == nil || m.dlg.act != "helminstall" || m.dlg.seq != msg.seq || m.vs.hop == nil {
		return m, nil
	}
	cur := helmFieldValue(m.dlg, "chart")
	if cur != "" && cur != msg.chart && cur != msg.ref && !kube.LooksLikeChartRev(cur) {
		return m, nil
	}
	op := *m.vs.hop
	if msg.ok && msg.ref != "" {
		if cur == "" || kube.LooksLikeChartRev(cur) || (op.act == "upgrade" && !kube.IsChartRef(cur)) {
			setHelmField(m.dlg, "chart", msg.ref)
			op.chart = msg.ref
		}
		if op.act == "upgrade" {
			for i := range m.dlg.hfields {
				if m.dlg.hfields[i].key == "chart" {
					m.dlg.hfields[i].locked = true
					m.dlg.hfields[i].input.Placeholder = ""
				}
			}
		}
	} else if op.act == "upgrade" && !kube.IsChartRef(helmFieldValue(m.dlg, "chart")) {
		for i := range m.dlg.hfields {
			if m.dlg.hfields[i].key == "chart" {
				m.dlg.hfields[i].locked = false
				m.dlg.hfields[i].input.Placeholder = "repo/chart or oci://..."
			}
		}
		if kube.LooksLikeChartRev(cur) {
			name, _ := kube.SplitChartRev(cur)
			setHelmField(m.dlg, "chart", name)
			op.chart = name
		}
	}
	m.vs.hop = &op
	return m.applyHelmVersionList(msg.versions, msg.unknown)
}

func (m model) applyHelmVersionList(vers []string, unknown bool) (tea.Model, tea.Cmd) {
	if m.vs.hop == nil || m.dlg == nil {
		return m, nil
	}
	op := *m.vs.hop
	op.versions = vers
	op.newest = kube.NewestChartVersion(vers)
	if unknown && op.newest == "" {
		op.newest = ""
	}
	m.vs.hop = &op
	m.syncHelmVersionStatus()
	return m, nil
}

func (m *model) syncHelmVersionStatus() {
	if m.dlg == nil || m.vs.hop == nil {
		return
	}
	op := m.vs.hop
	cur := helmFieldValue(m.dlg, "version")
	note, tag := "latest: unknown", "unknown"
	switch {
	case op.newest != "" && (cur == "" || kube.CompareChartVersion(cur, op.newest) == 0):
		if cur == "" && op.act != "upgrade" {
			note, tag = "newest "+op.newest, "ok"
		} else {
			note, tag = "up to date", "ok"
		}
	case op.newest != "" && kube.CompareChartVersion(op.newest, cur) > 0:
		note, tag = "newest "+op.newest+" available", "newer"
	case op.newest != "":
		note, tag = "latest "+op.newest, "ok"
	}
	for i := range m.dlg.hfields {
		if m.dlg.hfields[i].key == "version" {
			m.dlg.hfields[i].note, m.dlg.hfields[i].tag = note, tag
		}
	}
}

func (m model) helmVersionPickerOpen() bool {
	return m.dlg != nil && len(m.dlg.pickVers) > 0
}

func (m model) openHelmVersionPicker() (tea.Model, tea.Cmd) {
	d := m.dlg
	if d == nil || m.vs.hop == nil {
		return m, nil
	}
	vers := append([]string{}, m.vs.hop.versions...)
	if len(vers) == 0 && m.vs.hop.newest != "" {
		vers = []string{m.vs.hop.newest}
	}
	if len(vers) == 0 {
		d.msg = "latest: unknown"
		return m, nil
	}
	d.pickVers, d.pickAt, d.msg = vers, 0, ""
	return m, nil
}

func (m model) applyHelmVersionPick() (tea.Model, tea.Cmd) {
	d := m.dlg
	if d == nil || len(d.pickVers) == 0 {
		return m, nil
	}
	if d.pickAt < 0 || d.pickAt >= len(d.pickVers) {
		d.pickAt = 0
	}
	setHelmField(d, "version", d.pickVers[d.pickAt])
	if m.vs.hop != nil {
		m.vs.hop.autoVersion = false
		m.vs.hop.version = d.pickVers[d.pickAt]
	}
	d.pickVers, d.pickAt = nil, 0
	m.syncHelmVersionStatus()
	return m, nil
}

func (m model) moveHelmVersionPick(delta int) (tea.Model, tea.Cmd) {
	d := m.dlg
	if d == nil || len(d.pickVers) == 0 {
		return m, nil
	}
	n := len(d.pickVers)
	d.pickAt = (d.pickAt + delta%n + n) % n
	return m, nil
}

func (m model) closeHelmVersionPicker() (tea.Model, tea.Cmd) {
	if m.dlg != nil {
		m.dlg.pickVers, m.dlg.pickAt = nil, 0
	}
	return m, nil
}

func (f helmField) typed() bool {
	return !f.toggle && !f.action && !f.locked
}

func helmBlur(f *helmField) {
	if f.typed() {
		f.input.Blur()
	}
}

func helmFocus(f *helmField) {
	if f.typed() {
		f.input.Focus()
	}
}

func (m model) helmFormEnter() (tea.Model, tea.Cmd) {
	d := m.dlg
	if d == nil || len(d.hfields) == 0 {
		return m, nil
	}
	if len(d.pickVers) > 0 {
		return m.applyHelmVersionPick()
	}
	if d.editing {
		m.leaveFormEdit()
		return m, nil
	}
	if d.idx < 0 || d.idx >= len(d.hfields) {
		return m, nil
	}
	f := d.hfields[d.idx]
	switch {
	case f.key == "version":
		return m.openHelmVersionPicker()
	case f.key == "defaults":
		return m.previewHelmChartDefaults()
	case f.key == "values":
		return m.editHelmValues()
	case f.toggle:
		d.hcreate = !d.hcreate
		if m.vs.hop != nil {
			m.vs.hop.manualCreate = true
		}
		return m, nil
	}
	if f.typed() {
		m.enterFormEdit()
	}
	return m, nil
}

func (m model) helmFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	d := m.dlg
	if d == nil || len(d.hfields) == 0 {
		return m, nil
	}
	if d.idx < 0 || d.idx >= len(d.hfields) {
		d.idx = 0
	}
	km := m.cfg.Keys
	if len(d.pickVers) > 0 {
		if key == "tab" || km.ScrollDown.Has(key) {
			return m.moveHelmVersionPick(1)
		}
		if key == "shift+tab" || km.ScrollUp.Has(key) {
			return m.moveHelmVersionPick(-1)
		}
		d.pickVers, d.pickAt = nil, 0
	}
	if d.editing {
		if key == "tab" {
			if d.hfields[d.idx].key == "chart" {
				return m.cycleHelmChart(1)
			}
			if next, cmd, done := m.completeHelmField(); done {
				return next, cmd
			}
		}
		if key == "shift+tab" && d.hfields[d.idx].key == "chart" {
			return m.cycleHelmChart(-1)
		}
	} else {
		switch {
		case key == "tab" && d.hfields[d.idx].key == "chart":
			return m.cycleHelmChart(1)
		case key == "shift+tab" && d.hfields[d.idx].key == "chart":
			return m.cycleHelmChart(-1)
		case key == "tab" || km.ScrollDown.Has(key):
			return m.moveHelmField(1), nil
		case key == "shift+tab" || km.ScrollUp.Has(key):
			return m.moveHelmField(-1), nil
		case (key == " " || key == "c") && d.hfields[d.idx].toggle:
			d.hcreate = !d.hcreate
			if m.vs.hop != nil {
				m.vs.hop.manualCreate = true
			}
			return m, nil
		case key == "ctrl+p" && d.hfields[d.idx].key == "masterkey":
			return m.openHelmMasterKeyPicker()
		}
		return m, nil
	}
	if d.hfields[d.idx].locked || d.hfields[d.idx].toggle || d.hfields[d.idx].action {
		return m, nil
	}
	var cmd tea.Cmd
	d.hfields[d.idx].input, cmd = d.hfields[d.idx].input.Update(msg)
	d.msg = ""
	if d.hfields[d.idx].key == "chart" {
		m.refreshHelmChartSuggest(true)
		m.syncHelmMasterKeyField()
		return m, tea.Batch(cmd, m.liveHelmVersions())
	}
	d.cands, d.candBase, d.candAt = nil, "", -1
	if m.vs.hop != nil {
		switch d.hfields[d.idx].key {
		case "name":
			m.vs.hop.autoName = false
		case "ns":
			m.vs.hop.autoNS = false
		case "version":
			m.vs.hop.autoVersion = false
			m.syncHelmVersionStatus()
		case "values":
			m.vs.hop.autoValues = false
		}
	}
	return m, cmd
}

func (m model) helmCompleteFollowup() tea.Cmd {
	if m.dlg != nil && m.dlg.act == "helminstall" {
		return m.liveHelmVersions()
	}
	return nil
}

func (m model) liveHelmVersions() tea.Cmd {
	if m.dlg == nil {
		return nil
	}
	chart := helmFieldValue(m.dlg, "chart")
	if m.vs.hop != nil && len(m.vs.hop.versions) > 0 && m.vs.hop.chart == chart {
		return nil
	}
	return m.fetchHelmVersions(chart, m.dlg.seq)
}

func (m model) moveHelmField(delta int) model {
	d := m.dlg
	if d == nil || len(d.hfields) == 0 {
		return m
	}
	n := len(d.hfields)
	if d.idx < 0 || d.idx >= n {
		d.idx = 0
	}
	helmBlur(&d.hfields[d.idx])
	d.editing = false
	if delta != 0 {
		for i := 0; i < n; i++ {
			d.idx = (d.idx + delta%n + n) % n
			if !d.hfields[d.idx].locked {
				break
			}
		}
	}
	d.cands, d.candBase, d.candAt = nil, "", -1
	d.msg = ""
	m.maybeFillCatalog()
	if d.hfields[d.idx].key == "chart" {
		m.syncHelmChartSuggest()
	}
	if d.hfields[d.idx].key == "image" {
		m.syncKindImageSuggest()
	}
	return m
}

func (m model) completeHelmField() (tea.Model, tea.Cmd, bool) {
	d := m.dlg
	f := d.hfields[d.idx]
	switch {
	case f.key == "chart":
		next, cmd := m.cycleHelmChart(1)
		return next, cmd, true
	case f.key == "version":
		vers := []string{}
		if m.vs.hop != nil {
			vers = m.vs.hop.versions
		}
		return m.completeHelmList(vers, false)
	case strings.HasPrefix(f.key, "v:") && m.vs.kop != nil:
		return m.completeHelmList(m.kindChartVersionList(strings.TrimPrefix(f.key, "v:")), false)
	case f.key == "values" || f.key == "masterkey":
		return m.completeHelmPath()
	}
	return m, nil, false
}

func (m model) completeHelmList(cands []string, _ bool) (tea.Model, tea.Cmd, bool) {
	d := m.dlg
	typed := strings.TrimSpace(d.hfields[d.idx].input.Value())
	if len(d.cands) > 1 && d.candBase == typed || (d.candBase != "" && strings.HasPrefix(typed, d.candBase) && len(d.cands) > 1) {
		d.candAt = (d.candAt + 1) % len(d.cands)
		d.hfields[d.idx].input.SetValue(d.cands[d.candAt])
		d.hfields[d.idx].input.CursorEnd()
		cmd := tea.Cmd(nil)
		if d.act == "helminstall" {
			cmd = m.liveHelmVersions()
		}
		return m, cmd, true
	}
	var hit []string
	for _, c := range cands {
		if typed == "" || strings.HasPrefix(c, typed) || strings.Contains(c, typed) {
			hit = append(hit, c)
		}
	}
	if len(hit) == 0 {
		d.msg = "no match"
		return m, nil, true
	}
	if typed != "" {
		for _, c := range hit {
			if c == typed {
				d.cands = nil
				d.hfields[d.idx].input.SetValue(c)
				d.hfields[d.idx].input.CursorEnd()
				return m, m.helmCompleteFollowup(), true
			}
		}
	}
	if len(hit) == 1 {
		d.cands = nil
		d.hfields[d.idx].input.SetValue(hit[0])
		d.hfields[d.idx].input.CursorEnd()
		return m, m.helmCompleteFollowup(), true
	}
	d.cands, d.candAt, d.candBase = hit, -1, typed
	return m, nil, true
}

func (m model) completeHelmPath() (tea.Model, tea.Cmd, bool) {
	d := m.dlg
	value, cands := completeFile(d.hfields[d.idx].input.Value())
	switch {
	case value == "" && len(cands) == 0:
		d.msg = "no matching path"
	case len(cands) > 1:
		d.cands, d.candAt, d.candBase = cands, -1, splitBase(value)
		d.hfields[d.idx].input.SetValue(value)
	default:
		d.cands = nil
		d.hfields[d.idx].input.SetValue(value)
	}
	d.hfields[d.idx].input.CursorEnd()
	return m, nil, true
}

func completeFile(typed string) (value string, cands []string) {
	home, _ := os.UserHomeDir()
	dirPart := splitBase(typed)
	prefix := typed[len(dirPart):]
	dir := expandPath(dirPart, home)
	if dirPart == "" {
		if cwd, err := os.Getwd(); err == nil {
			dir = cwd
		} else {
			dir = home
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", nil
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || (strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".")) {
			continue
		}
		if e.IsDir() {
			cands = append(cands, name+"/")
		} else {
			cands = append(cands, name)
		}
	}
	switch len(cands) {
	case 0:
		return "", nil
	case 1:
		return dirPart + cands[0], nil
	}
	plain := make([]string, len(cands))
	for i, c := range cands {
		plain[i] = strings.TrimSuffix(c, "/")
	}
	return dirPart + commonPrefix(plain), cands
}

func (m model) previewHelmChartDefaults() (tea.Model, tea.Cmd) {
	m.stashHelmForm()
	op := m.vs.hop
	if op == nil {
		return m, nil
	}
	bin, next, cmd, ok := m.needHelmCLI("chart values")
	if !ok {
		return next, cmd
	}
	if op.chart == "" {
		m.dlg.msg = "set the chart first"
		return m, nil
	}
	text, err := m.k.HelmOut(bin, kube.HelmShowValuesArgs(op.chart, op.version)...)
	if err != nil {
		m.dlg.msg = err.Error()
		return m, m.notify(toneErr, "helm show values failed")
	}
	m.dlg = nil
	ref := kube.ChartAt(op.chart, op.version)
	m.subject = "chart defaults " + ref
	m.vs.vback = "helminstall"
	m.logText = fmt.Sprintf("# chart defaults of %s (helm show values)\n%s", ref, text)
	m.logStick, m.logAt = false, 0
	m.armWatch("", "", "")
	m.dropVis(m.logID)
	m.load = load{}
	m.stage = "yaml"
	m.status = m.subject + " · " + m.cfg.Keys.Back.Label() + " back"
	return m, nil
}

func (m model) editHelmValues() (tea.Model, tea.Cmd) {
	if next, cmd, blocked := m.readOnlyBlock("edit"); blocked {
		return next, cmd
	}
	m.stashHelmForm()
	op := m.vs.hop
	if op == nil {
		return m, nil
	}
	path := strings.TrimSpace(op.values)
	if path == "" {
		dir, err := os.MkdirTemp("", "k2-helm-")
		if err != nil {
			m.dlg.msg = err.Error()
			return m, nil
		}
		name := op.name
		if name == "" {
			name = "chart"
		}
		path = filepath.Join(dir, name+"-values.yaml")
		if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
			m.dlg.msg = err.Error()
			return m, nil
		}
		op.values = path
		setHelmField(m.dlg, "values", path)
	}
	path = expandPath(path, "")
	op.values = path
	m.vs.hop = op
	setHelmField(m.dlg, "values", path)
	m.status = "opening vim…"
	return m.runEditor("helmvalues", "vim "+filepath.Base(path), filepath.Base(path), "",
		func() *exec.Cmd { return vimCommand(path) },
		func(error) tea.Msg { return helmValuesDoneMsg{} })
}

type helmValuesDoneMsg struct{}

type helmReleaseValuesDoneMsg struct {
	text      string
	release   kube.HelmRelease
	chart     string
	version   string
	unchanged bool
	err       error
}

func (m model) editHelmReleaseValues(r kube.HelmRelease) (tea.Model, tea.Cmd) {
	if next, cmd, blocked := m.readOnlyBlock("edit"); blocked {
		return next, cmd
	}
	if _, next, cmd, ok := m.needHelmCLI("upgrade"); !ok {
		return next, cmd
	}
	text := m.releaseValuesYAML(r)
	dir, err := os.MkdirTemp("", "k2-helm-")
	if err != nil {
		m.status = m.errLine(err)
		return m, m.notify(toneErr, "edit values failed")
	}
	path := filepath.Join(dir, r.Name+"-values.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		m.status = m.errLine(err)
		return m, m.notify(toneErr, "edit values failed")
	}
	chart, version := splitReleaseChart(r.Chart)
	m.status = "opening vim…"
	next, cmd := m.runEditor("helmvalueedit", "vim "+filepath.Base(path), filepath.Base(path), path,
		func() *exec.Cmd { return vimCommand(path) },
		func(err error) tea.Msg {
			return helmValuesEditResult(path, text, r, chart, version, err)
		})
	if mm, ok := next.(model); ok && mm.ed != nil {
		mm.ed.save = func(p string, _ int, err error) tea.Msg {
			return helmValuesEditResult(p, text, r, chart, version, err)
		}
		next = mm
	}
	return next, cmd
}

func helmValuesEditResult(path, orig string, r kube.HelmRelease, chart, version string, err error) helmReleaseValuesDoneMsg {
	if err != nil {
		return helmReleaseValuesDoneMsg{err: err, release: r}
	}
	after, err := os.ReadFile(path)
	if err != nil {
		return helmReleaseValuesDoneMsg{err: err, release: r}
	}
	if strings.TrimRight(string(after), "\n") == strings.TrimRight(orig, "\n") {
		return helmReleaseValuesDoneMsg{unchanged: true, release: r}
	}
	return helmReleaseValuesDoneMsg{text: string(after), release: r, chart: chart, version: version}
}

func (m model) applyHelmReleaseValuesEdit(msg helmReleaseValuesDoneMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.status = m.errLine(msg.err)
		return m, m.notify(toneErr, "edit values failed")
	}
	if msg.unchanged {
		m.status = "no changes"
		return m, nil
	}
	dir, err := os.MkdirTemp("", "k2-helm-")
	if err != nil {
		m.status = m.errLine(err)
		return m, m.notify(toneErr, "edit values failed")
	}
	path := filepath.Join(dir, msg.release.Name+"-values.yaml")
	if err := os.WriteFile(path, []byte(msg.text), 0o600); err != nil {
		m.status = m.errLine(err)
		return m, m.notify(toneErr, "edit values failed")
	}
	chart := msg.chart
	if ref, ok := catalogChartRef(m.cfg.Charts(), chart); ok {
		chart = ref
	}
	m.vs.hop = &helmOp{
		act: "upgrade", name: msg.release.Name, ns: msg.release.Namespace,
		current: msg.release, chart: chart, version: msg.version, fromVer: msg.version, values: path,
		allowChart: true,
	}
	return m.submitHelmForm()
}

func (m model) helmFormErr(msg string) (tea.Model, tea.Cmd) {
	if m.dlg != nil {
		m.dlg.msg = msg
		return m, nil
	}
	m.status = msg
	return m, m.notify(toneWarn, msg)
}

func (m model) submitHelmForm() (tea.Model, tea.Cmd) {
	if next, cmd, blocked := m.readOnlyBlock(m.helmAct()); blocked {
		return next, cmd
	}
	m.maybeFillCatalog()
	m.stashHelmForm()
	op := m.vs.hop
	if op == nil {
		return m, nil
	}
	switch {
	case op.name == "":
		return m.helmFormErr("release name is empty")
	case op.chart == "" || kube.LooksLikeChartRev(op.chart) || (!op.allowChart && !m.helmChartOK(op.chart)):
		return m.helmFormErr("set the chart as repo/chart or oci://...")
	case op.ns == "":
		return m.helmFormErr("namespace is empty")
	}
	if op.values != "" {
		p := expandPath(op.values, "")
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return m.helmFormErr("values file not found: " + config.HomePath(p))
		}
		op.values = p
		m.vs.hop = op
	}
	if helmShowsMasterKey(op, op.chart) || (func() bool {
		c, ok := config.LookupChart(m.cfg.Charts(), or(op.catalog, op.chart))
		return ok && c.IsSealedSecrets()
	}()) {
		configured := m.defaultSealedMasterKey(op.chart, op.catalog)
		if op.masterKey == "" {
			op.masterKey = configured
		}
		m.rememberSealedKey(op.masterKey, configured)
		p, msg := m.validateMasterKeyFile(op.masterKey)
		if msg != "" {
			return m.helmFormErr(msg)
		}
		if p != "" {
			op.masterKey = p
			m.vs.hop = op
		}
	}
	steps := m.helmSteps(op)
	if err := m.ensureHelmRepos(steps); err != nil {
		if m.dlg != nil {
			m.dlg.msg = err.Error()
		} else {
			m.status = err.Error()
		}
		return m, m.notify(toneErr, "helm repo add failed")
	}
	bin := m.cfg.Helm.Binary
	m.dlg = nil
	spin := m.startLoad("rendering "+op.act, false)
	k, kc, ctx, pane, token := m.k, m.kubeconfig, m.context, m.logID, m.load.token
	formValues := op.values
	cur := op.current
	act := op.act
	return m, tea.Batch(spin, func() tea.Msg {
		var parts, summaries []string
		var last, usedValues string
		for _, step := range steps {
			values := formValues
			if values == "" && len(step.Values) > 0 {
				path, err := config.WriteValuesFile(step.Values)
				if err != nil {
					return helmTplMsg{pane: pane, token: token, err: err}
				}
				values = path
			}
			args := kube.HelmTemplateArgs(step.HelmRelease(), step.HelmChart(), step.Version, step.Namespace, values, kc, ctx)
			out, err := k.HelmOut(bin, args...)
			usedValues = values
			if err != nil {
				if act != "upgrade" || len(steps) != 1 || cur.Name == "" {
					return helmTplMsg{pane: pane, token: token, err: err}
				}
				last = cur.Manifest
				parts = append(parts, "# could not re-render "+step.HelmChart()+": "+err.Error())
				continue
			}
			last = out
			parts = append(parts, "# "+step.HelmRelease()+" "+step.HelmChart()+"\n"+out)
			summaries = append(summaries, step.HelmRelease()+": "+kube.ManifestKindCounts(out))
		}
		text := strings.Join(parts, "\n")
		summary := kube.ManifestKindCounts(last)
		if len(summaries) > 1 {
			summary = strings.Join(summaries, " · ")
		}
		var nextValues map[string]any
		var haveValues bool
		if usedValues != "" {
			if b, err := os.ReadFile(usedValues); err == nil {
				if parsed, err := kube.ValuesFromYAML(string(b)); err == nil {
					nextValues, haveValues = parsed, true
				}
			}
		}
		if act == "upgrade" && len(steps) == 1 {
			text = kube.UpgradeDiff(cur, last, steps[0].HelmChart(), steps[0].Version, nextValues)
			if note := strings.Join(parts, "\n"); strings.Contains(note, "could not re-render") {
				text = strings.TrimRight(note, "\n") + "\n" + text
			}
		} else if haveValues {
			text = kube.ValuesSection(nil, nextValues, true) + text
		}
		return helmTplMsg{pane: pane, token: token, text: text, summary: summary}
	})
}

func (m model) helmAct() string {
	if m.vs.hop != nil {
		return m.vs.hop.act
	}
	return "install"
}

func (m *model) applyHelmTpl(msg helmTplMsg) tea.Cmd {
	var cmd tea.Cmd
	m.withPane(msg.pane, func() {
		if msg.token != 0 && m.load.token != msg.token {
			return
		}
		m.load = load{}
		if msg.err != nil {
			m.status = m.errLine(msg.err)
			cmd = tea.Batch(m.notify(toneErr, m.helmAct()+" preview failed"), m.openErrCmd())
			m.reopenHelmForm()
			return
		}
		if m.vs.hop != nil {
			m.vs.hop.preview = msg.text
			m.vs.hop.summary = msg.summary
		}
		m.subject = m.helmPreviewTitle()
		m.vs.vback = "helminstall"
		m.logText = m.helmPreviewText(msg.summary, msg.text)
		m.logStick, m.logAt = false, 0
		m.stage = "htpl"
		m.status = m.subject + " · " + m.cfg.Keys.Select.Label() + " confirm · " + m.cfg.Keys.Back.Label() + " back"
	})
	return cmd
}

func (m model) openErrCmd() tea.Cmd {
	return func() tea.Msg { return helmErrPopupMsg{} }
}

type helmErrPopupMsg struct{}

func (m model) helmPreviewTitle() string {
	op := m.vs.hop
	if op == nil {
		return "helm preview"
	}
	return op.act + " " + op.name + " · " + kube.ChartAt(op.chart, op.version)
}

func (m model) helmPreviewText(summary, body string) string {
	op := m.vs.hop
	head := "# " + summary + "\n"
	if op != nil {
		head = fmt.Sprintf("# %s %s  %s\n# namespace %s  context %s\n# %s\n\n",
			op.act, op.name, kube.ChartAt(op.chart, op.version), or(op.ns, "-"), m.context, summary)
		if op.values != "" {
			head = fmt.Sprintf("# %s %s  %s\n# namespace %s  values %s  context %s\n# %s\n\n",
				op.act, op.name, kube.ChartAt(op.chart, op.version), or(op.ns, "-"), config.HomePath(op.values), m.context, summary)
		}
		if strings.TrimSpace(op.masterKey) != "" {
			head = strings.TrimSuffix(head, "\n\n") + "\n# master key " + config.HomePath(op.masterKey) + "\n\n"
		}
	}
	return head + body
}

func (m *model) reopenHelmForm() {
	if m.vs.hop == nil {
		return
	}
	op := *m.vs.hop
	title := "✚ helm install"
	if op.act == "upgrade" {
		title = "↑ helm upgrade"
	}
	d := m.newDialog("helminstall", title, "helm", op.ns, op.name)
	m.dlgSeq++
	d.seq = m.dlgSeq
	m.fillHelmForm(d, &op)
	m.dlg = d
	m.syncHelmMasterKeyField()
	m.syncHelmVersionStatus()
	m.stage = "helm"
}

func (m model) askHelmApply() (tea.Model, tea.Cmd) {
	if next, cmd, blocked := m.readOnlyBlock(m.helmAct()); blocked {
		return next, cmd
	}
	op := m.vs.hop
	if op == nil {
		return m, nil
	}
	bin, next, cmd, ok := m.needHelmCLI(op.act)
	if !ok {
		return next, cmd
	}
	steps := m.helmSteps(op)
	what := op.act + "ed " + op.name
	if op.act == "install" {
		what = "installed " + op.name
	} else {
		what = "upgraded " + op.name
	}
	details := []string{
		"release " + op.ns + "/" + op.name,
		"chart " + kube.ChartAt(op.chart, op.version),
		m.contextLine(),
	}
	if op.act == "upgrade" {
		after := op.version
		if after == "" {
			after = or(op.newest, "latest")
		}
		from := or(op.fromVer, or(op.current.ChartVersion, "current"))
		details = append(details, "version "+from+" → "+after)
	}
	if len(steps) > 1 {
		var names []string
		for _, s := range steps {
			names = append(names, s.HelmRelease())
		}
		details[0] = "releases " + strings.Join(names, ", ")
		details[1] = "charts " + strings.Join(names, " then ")
	}
	if op.values != "" {
		details = append(details, "values "+config.HomePath(op.values))
	}
	if strings.TrimSpace(op.masterKey) != "" {
		details = append(details, "master key "+config.HomePath(op.masterKey))
	}
	if op.summary != "" {
		details = append(details, op.summary)
	}
	details = append(details, bin+" "+map[bool]string{true: "upgrade", false: "install"}[op.act == "upgrade"]+" "+op.name)
	title := "✚ helm install"
	question := "install " + op.name + " into " + op.ns + "?"
	running := "installing…"
	if op.act == "upgrade" {
		title = "↑ helm upgrade"
		question = "upgrade " + op.name + " in " + op.ns + "?"
		running = "upgrading…"
	}
	return m.ask(askSpec{
		title: title, question: question, details: details, danger: true,
		kind: "helm", ns: op.ns, name: op.name, running: running,
		cmd: m.helmApplySteps(what, *op, bin, steps),
	}), nil
}

func (m model) helmApplySteps(what string, op helmOp, bin string, steps []config.Chart) tea.Cmd {
	k, run, kc, ctx := m.k, m.run, m.kubeconfig, m.context
	formValues := op.values
	docker := m.dockerCLI()
	upgrade := op.act == "upgrade" && len(steps) == 1
	return func() tea.Msg {
		from := 0
		if upgrade && op.current.Revision > 0 {
			from = op.current.Revision
		}
		if err := ensureRepos(k, bin, steps, func(string) {}); err != nil {
			return editDoneMsg{what: what, err: err, helmNS: op.ns, helmName: op.name, helmChart: kube.ChartAt(op.chart, op.version), helmFrom: from}
		}
		var notes, extra, state string
		var last config.Chart
		var to int
		for _, step := range steps {
			last = step
			if step.IsSealedSecrets() || config.IsSealedSecretsName(op.catalog) || config.IsSealedSecretsName(op.chart) {
				path := op.masterKey
				if path == "" {
					path = step.MasterKeyPath
				}
				if path != "" {
					var log strings.Builder
					if err := emitApplyMasterKey(run, path, step.Namespace, kc, ctx, step.CreatesNamespace(), func(line string) {
						if strings.TrimSpace(line) != "" {
							log.WriteString(line)
							log.WriteByte('\n')
						}
					}); err != nil {
						text := strings.TrimSpace(log.String())
						if text == "" {
							text = err.Error()
						} else {
							text = text + "\n" + err.Error()
						}
						return editDoneMsg{what: what, err: fmt.Errorf("%s", text), helmNS: step.Namespace, helmName: step.HelmRelease(), helmChart: kube.ChartAt(op.chart, op.version), helmFrom: from}
					}
					extra = strings.TrimSpace(extra + "\n" + log.String())
				}
			}
			values := formValues
			if values == "" && len(step.Values) > 0 {
				path, err := config.WriteValuesFile(step.Values)
				if err != nil {
					return editDoneMsg{what: what, err: err, helmNS: step.Namespace, helmName: step.HelmRelease(), helmChart: kube.ChartAt(op.chart, op.version), helmFrom: from}
				}
				values = path
			}
			args := kube.HelmApplyArgs(upgrade, step.HelmRelease(), step.HelmChart(), step.Version, step.Namespace, step.CreatesNamespace(), values, kc, ctx)
			out, err := k.HelmOut(bin, args...)
			if err != nil {
				text := strings.TrimSpace(out)
				if text == "" {
					text = err.Error()
				}
				return editDoneMsg{what: what, err: fmt.Errorf("%s", text), helmNS: step.Namespace, helmName: step.HelmRelease(), helmChart: kube.ChartAt(op.chart, op.version), helmFrom: from}
			}
			notes, state, to = parseHelmApplyOut(out)
			if (strings.EqualFold(step.Name, "metallb") || strings.EqualFold(step.HelmRelease(), "metallb") || strings.EqualFold(step.Chart, "metallb")) && strings.HasPrefix(ctx, "kind-") {
				n, w := setupMetalLB(run, docker, kc, ctx, step.Namespace, func(string) {})
				if n != "" {
					extra = strings.TrimSpace(extra + "\n" + n)
				}
				if w != "" {
					extra = strings.TrimSpace(extra + "\n" + w)
				}
			}
		}
		if extra != "" {
			notes = strings.TrimSpace(notes + "\n\n" + extra)
		}
		ns, name := op.ns, op.name
		if last.HelmRelease() != "" {
			ns, name = last.Namespace, last.HelmRelease()
		}
		return editDoneMsg{what: what, helmNS: ns, helmName: name, helmNotes: notes, helmChart: kube.ChartAt(op.chart, op.version), helmState: state, helmFrom: from, helmTo: to}
	}
}

func helmNotesFrom(out string) string {
	if i := strings.Index(out, "NOTES:"); i >= 0 {
		return strings.TrimSpace(out[i+6:])
	}
	return strings.TrimSpace(out)
}

func parseHelmApplyOut(out string) (notes, status string, revision int) {
	head := out
	if i := strings.Index(out, "NOTES:"); i >= 0 {
		notes = strings.TrimSpace(out[i+6:])
		head = out[:i]
	}
	for _, line := range strings.Split(head, "\n") {
		line = strings.TrimSpace(line)
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch strings.ToUpper(strings.TrimSpace(key)) {
		case "STATUS":
			status = val
		case "REVISION":
			revision, _ = strconv.Atoi(val)
		}
	}
	return notes, status, revision
}

func parseHelmCmd(rest string) (helmOp, bool, string) {
	fields := splitHelmArgs(rest)
	if len(fields) == 0 {
		return helmOp{}, false, ""
	}
	act := strings.ToLower(fields[0])
	if act != "install" && act != "upgrade" {
		return helmOp{}, false, ""
	}
	op := helmOp{act: act}
	var pos []string
	for i := 1; i < len(fields); i++ {
		a := fields[i]
		take := func() string {
			if i+1 < len(fields) {
				i++
				return fields[i]
			}
			return ""
		}
		switch {
		case a == "-n" || a == "--namespace":
			op.ns = take()
		case strings.HasPrefix(a, "--namespace="):
			op.ns = strings.TrimPrefix(a, "--namespace=")
		case a == "-f" || a == "--values":
			op.values = take()
		case strings.HasPrefix(a, "--values="):
			op.values = strings.TrimPrefix(a, "--values=")
		case a == "--version":
			op.version = take()
		case strings.HasPrefix(a, "--version="):
			op.version = strings.TrimPrefix(a, "--version=")
		case a == "--create-namespace":
			op.createNS = true
		case strings.HasPrefix(a, "-"):
			return helmOp{}, false, "unknown flag: " + a
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) > 0 {
		op.name = pos[0]
	}
	if len(pos) > 1 {
		op.chart = pos[1]
	}
	if act == "install" && (op.name == "" || op.chart == "") {
		return op, false, "helm install NAME CHART [-n NS] [--create-namespace] [-f FILE] [--version V]"
	}
	if act == "upgrade" && op.name == "" {
		return op, false, "helm upgrade NAME [CHART] [-n NS] [-f FILE] [--version V]"
	}
	return op, true, ""
}

func splitHelmArgs(s string) []string {
	var out []string
	var cur strings.Builder
	quote := rune(0)
	for _, r := range s {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0 && (r == '\'' || r == '"'):
			quote = r
		case quote == 0 && r == ' ' || r == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func (d *dialog) helmFormRows(inner int) []string {
	nameW := 0
	for _, f := range d.hfields {
		nameW = max(nameW, len(f.label))
	}
	cap := max(8, inner/3)
	if d.act == "kindcreate" || d.act == "kindcharts" {
		cap = max(cap, inner-20)
	}
	nameW = min(nameW, cap)
	var out []string
	for i, f := range d.hfields {
		mark, st := "  ", dimStyle
		if f.locked {
			st = warnStyle
		}
		if i == d.idx {
			mark, st = "▸ ", keyStyle
			d.formFocus = len(out)
		}
		label := st.Render(mark + fitWidth(f.label, nameW) + strings.Repeat(" ", max(0, nameW-len(f.label))) + " ")
		if f.toggle {
			val := "no"
			on := f.on
			if f.key == "create" {
				on = d.hcreate
			}
			valStyle := itemStyle
			if on {
				val = "yes"
				if f.tag != "" {
					val, valStyle = f.tag, warnStyle
					if strings.HasPrefix(f.tag, "↑") && !strings.Contains(f.tag, "upgrade") {
						valStyle = okStyle
					}
				}
			}
			if f.note != "" {
				val += " · " + f.note
			}
			if i == d.idx && f.note == "" && f.tag == "" {
				out = append(out, clipLine(label+valStyle.Render(val)+dimStyle.Render("  space toggles"), inner))
			} else {
				out = append(out, clipLine(label+valStyle.Render(val), inner))
			}
			continue
		}
		if f.action {
			hint := "enter"
			if f.key == "defaults" {
				hint = "enter · helm show values"
			} else {
				hint = "enter · vim"
			}
			if i == d.idx {
				out = append(out, label+itemStyle.Render(hint))
			} else {
				out = append(out, label+dimStyle.Render(hint))
			}
			continue
		}
		suffix, suffixStyle := "", dimStyle
		if f.note != "" {
			suffix = "  " + f.note
			if f.tag == "newer" {
				suffixStyle = okStyle
			}
		}
		lock := ""
		if f.locked {
			lock = "  locked"
		}
		avail := max(8, inner-ansi.StringWidth(ansi.Strip(label))-ansi.StringWidth(suffix)-ansi.StringWidth(lock))
		valW := max(1, avail-ansi.StringWidth(f.input.Prompt)-1)
		d.hfields[i].input.Width = valW
		in := d.hfields[i].input
		shown := in.Value()
		if (f.key == "values" || f.key == "masterkey" || f.key == "config") && ansi.StringWidth(shown) > valW {
			shown = fitMiddle(shown, valW)
		} else if ansi.StringWidth(shown) > avail {
			shown = fitMiddle(shown, avail)
		}
		extra := ""
		if suffix != "" {
			extra = suffixStyle.Render(suffix)
		}
		if f.locked {
			out = append(out, clipLine(label+warnStyle.Render(shown)+extra+dimStyle.Render(lock), inner))
			continue
		}
		if i == d.idx && d.editing {
			out = append(out, clipLine(label+in.View()+extra, inner))
		} else {
			out = append(out, clipLine(label+itemStyle.Render(in.Prompt+shown)+extra, inner))
		}
		if (f.key == "chart" || f.key == "image") && i == d.idx {
			out = append(out, d.helmChartSuggestRows(inner, ansi.StringWidth(ansi.Strip(label)))...)
		}
		if f.key == "version" && i == d.idx && len(d.pickVers) > 0 {
			cur := strings.TrimSpace(in.Value())
			for j, v := range d.pickVers {
				mark, st := "    ", itemStyle
				if j == d.pickAt {
					mark, st = "    ▸ ", keyStyle
				}
				lab := v
				if j == 0 {
					lab += "  newest"
				}
				if v == cur {
					lab += "  current"
				}
				out = append(out, st.Render(mark+lab))
			}
		}
	}
	if len(d.cands) > 0 && !(d.idx >= 0 && d.idx < len(d.hfields) && (d.hfields[d.idx].key == "chart" || d.hfields[d.idx].key == "image")) {
		var parts []string
		for i, c := range d.cands {
			if i == maxCands {
				parts = append(parts, dimStyle.Render("…"))
				break
			}
			if i == d.candAt {
				parts = append(parts, selectedItemStyle.Render(c))
			} else {
				parts = append(parts, itemStyle.Render(c))
			}
		}
		out = append(out, strings.Join(parts, "  "))
	}
	return out
}

func (m *model) applyHelmDone(msg editDoneMsg) {
	m.stage = "helm"
	if msg.err == nil {
		m.saveHelmValuesFromHop()
	}
	m.helmRefreshNow()
	pick := msg.helmName
	if m.helmNS() == "" && msg.helmNS != "" {
		pick = msg.helmNS + "/" + msg.helmName
	}
	m.showHelm(pick)
	m.vs.hop = nil
	r, _ := m.selectedRelease()
	status := msg.what
	if msg.err != nil {
		status = msg.what + " failed"
	} else if st := helmResultStatus(msg, r); st != "" {
		status = msg.what + " · " + st
	}
	m.status = status
	m.openHelmResult(msg, r)
}

func helmResultStatus(msg editDoneMsg, r kube.HelmRelease) string {
	if msg.helmState != "" {
		return msg.helmState
	}
	return r.Status
}

func helmResultRevision(msg editDoneMsg, r kube.HelmRelease) (from, to int) {
	from, to = msg.helmFrom, msg.helmTo
	if to == 0 && r.Revision > 0 {
		to = r.Revision
	}
	return from, to
}

func (m *model) openHelmResult(msg editDoneMsg, r kube.HelmRelease) {
	ns, name, chart := msg.helmNS, msg.helmName, msg.helmChart
	if r.Name != "" {
		if ns == "" {
			ns = r.Namespace
		}
		if name == "" {
			name = r.Name
		}
		if chart == "" {
			chart = r.Chart
		}
	}
	upgrade := strings.HasPrefix(msg.what, "upgraded")
	title := "✚ helm install"
	if upgrade {
		title = "↑ helm upgrade"
	}
	if msg.err != nil {
		title = "✗ helm install"
		if upgrade {
			title = "✗ helm upgrade"
		}
	}
	var details []string
	switch {
	case ns != "" && name != "":
		details = append(details, "release  "+ns+"/"+name)
	case name != "":
		details = append(details, "release  "+name)
	}
	if chart != "" {
		details = append(details, "chart    "+chart)
	}
	from, to := helmResultRevision(msg, r)
	switch {
	case from > 0 && to > 0 && from != to:
		details = append(details, fmt.Sprintf("revision %d → %d", from, to))
	case to > 0:
		details = append(details, fmt.Sprintf("revision %d", to))
	case from > 0:
		details = append(details, fmt.Sprintf("revision %d", from))
	}
	if msg.err == nil {
		if st := helmResultStatus(msg, r); st != "" {
			details = append(details, "status   "+st)
		}
	}
	if msg.err != nil {
		details = append(details, "")
		details = append(details, strings.Split(strings.TrimSpace(msg.err.Error()), "\n")...)
	} else {
		notes := strings.TrimSpace(msg.helmNotes)
		if notes == "" {
			notes = strings.TrimSpace(r.Notes)
		}
		if notes != "" {
			details = append(details, "", "NOTES")
			details = append(details, strings.Split(notes, "\n")...)
		}
	}
	d := m.newDialog("helmresult", title, "helm", ns, name)
	if m.dangerous() {
		d.where = skull + " " + or(m.context, "no context")
		if ns != "" {
			d.where += " · " + ns
		}
	}
	d.details, d.danger, d.idx = details, msg.err != nil, 0
	m.dlgSeq++
	d.seq = m.dlgSeq
	m.dlg = d
}

func (m model) helmResultKey(key string) (tea.Model, tea.Cmd) {
	km := m.cfg.Keys
	d := m.dlg
	switch {
	case km.ScrollDown.Has(key) || km.PageDown.Has(key):
		d.idx++
		return m, nil
	case km.ScrollUp.Has(key) || km.PageUp.Has(key):
		if d.idx > 0 {
			d.idx--
		}
		return m, nil
	case km.Top.Has(key):
		d.idx = 0
		return m, nil
	case km.Bottom.Has(key):
		d.idx = 1 << 20
		return m, nil
	case km.Cancel.Has(key) || km.Back.Has(key) || km.ViewBack.Has(key) || km.Submit.Has(key):
		m.dlg = nil
		return m, nil
	}
	return m, nil
}
