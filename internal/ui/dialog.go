package ui

import (
	"errors"
	"fmt"
	"strings"

	"k2/internal/shell"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type dialog struct {
	act      string
	title    string
	where    string
	options  []string
	notes    []string
	idx      int
	input    textinput.Model
	hasIn    bool
	hint     string
	ask      string
	pending  tea.Cmd
	pendMsg  string
	msg      string
	ns       string
	name     string
	kind     string
	details  []string
	danger   bool
	onYes    func(m model) (tea.Model, tea.Cmd)
	onForce  func(m model) (tea.Model, tea.Cmd)
	forceOK  bool
	force    bool
	forceCmd tea.Cmd
	onBack   func(m model) (tea.Model, tea.Cmd)
	onPick   func(m model, path string) (tea.Model, tea.Cmd)
	seq      int
	errAt    int
	images   []imageField
	bg       string

	cands      []string
	candBase   string
	candAt     int
	hfields    []helmField
	formFocus  int
	hcreate    bool
	pickVers   []string
	pickAt     int
	editing    bool
	pool       []string
	dest       string
	loginKC    string
	scope      string
	seal       *sealForm
	sealTarget *sealTarget
	local      bool
	exts       []string
	what       string
	parent     *dialog
}

func (d *dialog) kindDialog() bool {
	return d != nil && (d.local || d.kind == "kind" || d.act == "kindcreate" || d.act == "kindcharts")
}

func (m model) newDialog(act, title, kind, ns, name string) *dialog {
	where := m.context
	if ns != "" {
		where += " · " + ns
	}
	return &dialog{act: act, title: title, where: where, kind: kind, ns: ns, name: name}
}

func (d *dialog) withField(value, placeholder, hint string) *dialog {
	ti := textinput.New()
	ti.Prompt = "› "
	ti.PromptStyle = keyStyle
	ti.TextStyle = itemStyle
	ti.Placeholder = placeholder
	ti.CharLimit = 512
	ti.SetValue(value)
	ti.CursorEnd()
	ti.Focus()
	d.input, d.hasIn, d.hint = ti, true, hint
	return d
}

func (d *dialog) picked() string {
	if d.idx < 0 || d.idx >= len(d.options) {
		return ""
	}
	return d.options[d.idx]
}

func (m model) confirmDialog(title, question, kind, ns, name, running string, cmd tea.Cmd) model {
	d := m.newDialog("confirm", title, kind, ns, name)
	d.ask, d.pending, d.pendMsg = question, cmd, running
	m.dlg = d
	return m
}

func (m model) updateDialog(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	km, key := m.cfg.Keys, msg.String()
	d := *m.dlg
	m.dlg = &d
	if !printable(msg) && km.Quit.Has(key) {
		m.killEditors()
		m.quitting = true
		return m, tea.Quit
	}
	if d.act == "error" {
		return m.errorKey(key)
	}
	if d.act == "helmresult" {
		return m.helmResultKey(key)
	}
	if d.act == "help" {
		return m.helpKey(key)
	}
	if d.act == "favorites" {
		return m.favoritesKey(msg)
	}
	if d.act == "cmdfavs" {
		return m.cmdFavoritesKey(msg)
	}
	if d.ask != "" {
		switch {
		case d.forceOK && km.DeleteForce.Has(key) && !km.Yes.Has(key) && !km.No.Has(key):
			d.force = !d.force
			return m, nil
		case km.Yes.Has(key):
			if next, cmd, blocked := m.readOnlyBlock("change"); blocked && d.kind != "sealedsecret" {
				return next, cmd
			}
			cmd := d.pending
			onYes := d.onYes
			if d.force {
				cmd, onYes = d.forceCmd, d.onForce
				if strings.HasPrefix(d.pendMsg, "deleting ") {
					d.pendMsg = "deleting " + strings.TrimSuffix(strings.TrimPrefix(d.pendMsg, "deleting "), "…") + " (force)…"
				}
			}
			m.dlg = nil
			if onYes != nil {
				return onYes(m)
			}
			m.status = d.pendMsg
			spin := m.runAction(d.pendMsg, cmd)
			if strings.HasPrefix(d.pendMsg, "deleting ") {
				m.load.bg = true
			}
			return m, spin
		case km.No.Has(key):
			if d.onBack != nil && confirmBackKey(key) {
				return d.onBack(m)
			}
			if d.act == "confirm" {
				m.dlg = nil
				m.status = "cancelled"
				return m, nil
			}
			d.ask, d.pending, d.details = "", nil, nil
		}
		return m, nil
	}
	switch {
	case isFormDialog(d.act) && d.ask == "" && d.editing && km.Cancel.Has(key):
		m.leaveFormEdit()
		return m, nil
	case isFormDialog(d.act) && d.ask == "" && !d.editing && len(d.pickVers) > 0 && km.Cancel.Has(key):
		return m.closeHelmVersionPicker()
	case isFormDialog(d.act) && d.ask == "" && !d.editing && (km.Cancel.Has(key) || km.Back.Has(key) || km.ViewBack.Has(key)):
		m.dlg = nil
		m.status = "cancelled"
		return m, nil
	case km.Cancel.Has(key):
		if d.act == "fpath" && d.onBack != nil {
			return d.onBack(m)
		}
		if d.act == "sealns" && d.parent != nil && d.parent.seal != nil {
			m.dlg = d.parent
			m.status = "choose scope, certificate and target"
			return m, nil
		}
		if d.act == "secretcopy" && d.dest != "" {
			m.dlg = m.secretPickDialog(d.ns, d.name, d.pool, d.dest)
			return m, nil
		}
		m.dlg = nil
		m.status = "cancelled"
		return m, nil
	case km.FormSubmit.Has(key):
		if d.act == "helminstall" && d.ask == "" {
			if len(d.pickVers) > 0 {
				d.pickVers, d.pickAt = nil, 0
			}
			m.leaveFormEdit()
			return m.submitHelmForm()
		}
		if d.act == "kindcreate" && d.ask == "" {
			m.leaveFormEdit()
			return m.submitKindForm()
		}
		if d.act == "kindcharts" && d.ask == "" {
			m.leaveFormEdit()
			return m.submitKindCharts()
		}
		return m, nil
	case km.Submit.Has(key):
		if d.act == "helminstall" && d.ask == "" {
			return m.helmFormEnter()
		}
		if (d.act == "kindcreate" || d.act == "kindcharts") && d.ask == "" {
			return m.kindFormEnter()
		}
		if d.act != "theme" && d.act != "help" && d.act != "error" && d.act != "favorites" && d.act != "cmdfavs" && d.act != "sealform" && d.act != "sealns" && d.act != "sealsave" {
			if next, cmd, blocked := m.readOnlyBlock("change"); blocked {
				return next, cmd
			}
		}
		return m.submitDialog()
	case d.act == "theme" && key == "b":
		m.toggleBackground()
		return m, nil
	case d.act == "setimage":
		return m.setImageKey(msg)
	case d.act == "secretcopy":
		return m.secretCopyKey(msg)
	case d.act == "sealform":
		return m.sealFormKey(msg)
	case d.act == "sealns":
		return m.sealNSKey(msg)
	case d.act == "helminstall":
		return m.helmFormKey(msg)
	case d.act == "kindcreate", d.act == "kindcharts":
		return m.kindFormKey(msg)
	case d.act == "kpath":
		if next, done := m.kpathKey(msg); done {
			return next, nil
		}
	case d.act == "fpath":
		if next, done := m.fpathKey(msg); done {
			return next, nil
		}
	case len(d.options) > 0 && (km.ScrollDown.Has(key) || km.Complete.Has(key)):
		d.idx = (d.idx + 1) % len(d.options)
		m.previewTheme()
		return m, nil
	case len(d.options) > 0 && (km.ScrollUp.Has(key) || key == "shift+tab"):
		d.idx = (d.idx - 1 + len(d.options)) % len(d.options)
		m.previewTheme()
		return m, nil
	}
	if !d.hasIn {
		return m, nil
	}
	var cmd tea.Cmd
	d.input, cmd = d.input.Update(msg)
	d.msg = ""
	return m, cmd
}

func (m model) submitDialog() (tea.Model, tea.Cmd) {
	d := m.dlg
	switch d.act {
	case "kpath":
		return m.submitKPath()
	case "fpath":
		return m.submitFPath()
	case "rename_tab":
		return m.submitRenameTab()
	case "logfilter":
		return m.submitLogFilter()
	case "logfilter1":
		return m.submitSingleLogFilter()
	case "xrayfilter":
		return m.submitXrayFilter()
	case "search":
		return m.submitSearch()
	case "setimage":
		return m.submitSetImage()
	case "secretcopy":
		return m.submitSecretCopy()
	case "sealsave":
		return m.submitSealSave()
	case "sealform":
		return m.submitSealForm()
	case "sealns":
		return m.submitSealNS()
	case "helminstall":
		return m.submitHelmForm()
	case "kindcreate":
		return m.submitKindForm()
	case "kindcharts":
		return m.submitKindCharts()
	case "logs", "prevlogs":
		m.dlg = nil
		return m.openLogs(d.ns+"/"+d.name, d.picked(), d.act == "prevlogs")
	case "theme":
		return m.applyThemePick(d.picked(), d.bg)
	case "login":
		return m.submitLogin()
	case "profile":
		name := strings.TrimSpace(d.input.Value())
		m.dlg = nil
		return m.saveProfile(name)
	case "shell":
		m.dlg = nil
		return m.openShell(d.ns, d.name, d.picked())
	case "scale":
		n, err := parseReplicas(d.input.Value())
		if err != nil {
			d.msg = err.Error()
			return m, nil
		}
		what := fmt.Sprintf("scaled %s/%s to %d", d.kind, d.name, n)
		cmd := m.kubectlAction(what, "scale", d.kind+"/"+d.name, "-n", d.ns, fmt.Sprintf("--replicas=%d", n))
		return m.runOrAsk(fmt.Sprintf("scale %s/%s to %d on %s?", d.kind, d.name, n, m.context), "scaling…", cmd)
	case "label", "annotate":
		pairs, err := parsePairs(d.input.Value())
		if err != nil {
			d.msg = err.Error()
			return m, nil
		}
		verb := map[string]string{"label": "labeled", "annotate": "annotated"}[d.act]
		args := append([]string{d.act, d.kind + "/" + d.name, "-n", d.ns, "--overwrite"}, pairs...)
		cmd := m.kubectlAction(verb+" "+d.kind+"/"+d.name, args...)
		return m.runOrAsk(fmt.Sprintf("%s %s/%s with %s on %s?", d.act, d.kind, d.name, strings.Join(pairs, " "), m.context),
			d.act+"…", cmd)
	}
	return m, nil
}

func (m model) runOrAsk(question, running string, cmd tea.Cmd) (tea.Model, tea.Cmd) {
	if m.dangerous() {
		m.dlg.ask, m.dlg.pending, m.dlg.pendMsg = question, cmd, running
		return m, nil
	}
	m.dlg = nil
	m.status = running
	return m, m.runAction(running, cmd)
}

func (m *model) runAction(running string, cmd tea.Cmd) tea.Cmd {
	spin := m.startLoad(running, false)
	pane, token := m.logID, m.load.token
	stamped := func() tea.Msg {
		if cmd == nil {
			return editDoneMsg{what: running, pane: pane, token: token}
		}
		msg := cmd()
		if done, ok := msg.(editDoneMsg); ok {
			done.pane, done.token = pane, token
			return done
		}
		return msg
	}
	return tea.Batch(spin, stamped)
}

func parseReplicas(v string) (int, error) {
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err != nil || n < 0 || fmt.Sprint(n) != strings.TrimSpace(v) {
		return 0, fmt.Errorf("type a number of replicas (0 or more)")
	}
	return n, nil
}

func parsePairs(v string) ([]string, error) {
	fields := strings.Fields(v)
	if len(fields) == 0 {
		return nil, fmt.Errorf("type key=value, or key- to remove")
	}
	for _, f := range fields {
		key, _, set := strings.Cut(f, "=")
		if set && key != "" {
			continue
		}
		if !set && len(f) > 1 && strings.HasSuffix(f, "-") {
			continue
		}
		return nil, fmt.Errorf("%q: use key=value, or key- to remove", f)
	}
	return fields, nil
}

func (m model) kubectlAction(what string, args ...string) tea.Cmd {
	run, kc, ctx := m.k.Run, m.kubeconfig, m.context
	full := append(append([]string(nil), args...), "--kubeconfig", kc, "--context", ctx)
	return func() tea.Msg {
		out, err := shell.Combined(run, "kubectl", full...)
		if err != nil {
			text := strings.TrimSpace(string(out))
			if text == "" {
				text = err.Error()
			}
			return editDoneMsg{what: what, err: errors.New(text)}
		}
		return editDoneMsg{what: what}
	}
}

func (d *dialog) formAct() bool {
	return d.act == "helminstall" || d.act == "kindcreate" || d.act == "kindcharts"
}

func (m model) formRoom(d *dialog) int {
	foot := 2
	if d.msg != "" {
		foot = 1
	}
	return max(4, m.height-2-2-1-foot-4)
}

func scrollRows(rows []string, focus, room int) []string {
	if len(rows) <= room {
		return rows
	}
	take := max(1, room-2)
	top := min(max(0, focus-take/2), len(rows)-take)
	out := []string{dimStyle.Render("  ↑ " + plural(top, "row", "rows"))}
	if top == 0 {
		out[0] = ""
	}
	out = append(out, rows[top:top+take]...)
	if rest := len(rows) - top - take; rest > 0 {
		out = append(out, dimStyle.Render("  ↓ "+plural(rest, "row", "rows")))
	} else {
		out = append(out, "")
	}
	return out
}

func (m model) dialogBox(width int) string {
	d := m.dlg
	inner := width - 4
	hot := m.dangerous()
	if d.act == "confirm" && d.local {
		hot = false
	}
	if d.act == "helmresult" {
		hot = d.danger
	}
	if d.kindDialog() {
		hot = false
	}
	title := d.title
	if hot {
		title = skull + " " + title
	}
	if d.kindDialog() {
		hot = d.danger
	}
	lines := []string{}
	if d.act == "error" {
		for _, l := range wrapLine(d.where, inner) {
			lines = append(lines, dimStyle.Render(l))
		}
		lines = append(lines, "")
	} else if strings.TrimSpace(d.where) != "" {
		lines = append(lines, dimStyle.Render(fitWidth(d.where, inner)), "")
	}

	var det []string
	for _, l := range d.details {
		det = append(det, wrapKindDetail(l, inner)...)
	}
	room := max(3, m.height-10)
	if d.act == "error" {
		room = max(8, m.height-8)
	}
	if d.act == "helmresult" {
		room = max(8, min(m.height-8, m.height*2/3))
	}
	if (d.act == "error" || d.act == "helmresult") && len(det) > room {
		top := d.idx
		if top < 0 {
			top = 0
		}
		if top > len(det)-room {
			top = len(det) - room
		}
		var win []string
		if top > 0 {
			win = append(win, "↑ "+plural(top, "row", "rows"))
		}
		take := room
		if top > 0 {
			take = room - 1
		}
		end := top + take
		more := 0
		if end < len(det) {
			more = len(det) - end
			end = top + take - 1
			if end < top {
				end = top
			}
		}
		win = append(win, det[top:end]...)
		if more > 0 {
			win = append(win, moreRows(more))
		}
		det = win
	}
	for _, l := range det {
		st := itemStyle
		if d.act == "error" || (d.act == "helmresult" && d.danger) {
			st = errStyle
		}
		lines = append(lines, st.Render(l))
	}
	if len(d.details) > 0 {
		lines = append(lines, "")
	}
	start, end := m.optionWindow()
	if start > 0 {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("  ↑ %d more", start)))
	}
	for i := start; i < end; i++ {
		o := d.options[i]
		text := o
		if i < len(d.notes) && d.notes[i] != "" {
			text += "  " + d.notes[i]
		}
		text = fitWidth(text, inner-2)
		if i == d.idx {
			lines = append(lines, selectedItemStyle.Render("▸ "+text))
		} else {
			lines = append(lines, itemStyle.Render("  "+text))
		}
	}
	if end < len(d.options) {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("  ↓ %d more", len(d.options)-end)))
	}
	if len(d.images) > 0 && d.ask == "" {
		lines = append(lines, d.imageRows(inner)...)
	}
	if d.act == "sealform" && d.seal != nil {
		lines = append(lines, m.sealFormRows(inner)...)
	}
	if d.formAct() && d.ask == "" {
		rows := d.helmFormRows(inner)
		lines = append(lines, scrollRows(rows, d.formFocus, m.formRoom(d))...)
	}
	if d.hasIn {
		if d.hint != "" {
			for _, l := range strings.Split(ansi.Wordwrap(d.hint, inner, ""), "\n") {
				lines = append(lines, dimStyle.Render(l))
			}
		}
		lines = append(lines, d.input.View())
		lines = append(lines, d.candLines()...)
	}
	if len(d.options) > 0 || d.hasIn || (len(d.images) > 0 && d.ask == "") || ((d.act == "helminstall" || d.act == "kindcreate" || d.act == "kindcharts") && d.ask == "") {
		lines = append(lines, "")
	}
	k := m.cfg.Keys
	switch {
	case d.ask != "":
		st := warnStyle
		if hot || d.danger {
			st = errStyle
		}
		lines = append(lines, st.Render(d.ask+"  "+m.yn()))
		if d.forceOK {
			box := "[ ] force"
			if d.force {
				box = errStyle.Render("[x] force") + dimStyle.Render("  --grace-period=0 --force")
			}
			lines = append(lines, box+dimStyle.Render("  "+keyList(k.DeleteForce, 2)+" toggles"))
		}
		foot := "default no · enter does nothing"
		if d.act == "confirm" && d.local {
			foot = "y generates the local preview · n/esc cancels"
		}
		if d.onBack != nil {
			foot += " · esc/q back"
		}
		lines = append(lines, dimStyle.Render(foot))
	case d.act == "error":
		lines = append(lines, keyStyle.Render("j/k")+dimStyle.Render(" scroll  ")+
			keyStyle.Render(k.Submit.Short())+dimStyle.Render(" log  ")+
			keyStyle.Render("a")+dimStyle.Render(" all  ")+
			keyStyle.Render("[ ]")+dimStyle.Render(" older  ")+
			keyStyle.Render("c")+dimStyle.Render(" clear  ")+
			keyStyle.Render(k.CopyYank.Short())+dimStyle.Render(" copy  ")+
			keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" close"))
	case d.act == "helmresult":
		foot := keyStyle.Render(k.Cancel.Short()+"/"+k.Back.Short()+"/"+k.Submit.Short()) + dimStyle.Render(" close")
		if len(d.details) > 12 {
			foot = keyStyle.Render(k.ScrollDown.Short()+"/"+k.ScrollUp.Short()) + dimStyle.Render(" scroll  ") + foot
		}
		lines = append(lines, foot)
	case d.msg != "" && d.act == "setimage" && len(d.images) == 0:
		lines = append(lines, dimStyle.Render(d.msg))
	case d.msg != "":
		lines = append(lines, errStyle.Render(d.msg))
	case (d.act == "kindcreate" || d.act == "kindcharts") && len(d.hfields) > 0:
		foot := m.kindFormFooter(d)
		lines = append(lines, strings.Split(ansi.Wordwrap(foot, inner, ""), "\n")...)
	case d.act == "helminstall" && len(d.hfields) > 0:
		if d.editing {
			foot := keyStyle.Render("enter") + dimStyle.Render(" done  ") + keyStyle.Render("esc") + dimStyle.Render(" done  ") +
				keyStyle.Render(k.FormSubmit.Short()) + dimStyle.Render(" save and preview")
			lines = append(lines, strings.Split(ansi.Wordwrap(foot, inner, ""), "\n")...)
			break
		}
		foot := keyStyle.Render("j/k") + dimStyle.Render(" move  ") + keyStyle.Render("↑↓") + dimStyle.Render(" move  ") +
			keyStyle.Render(k.FormSubmit.Short()) + dimStyle.Render(" save and preview  ") + keyStyle.Render(k.Cancel.Short()+"/q") + dimStyle.Render(" cancel")
		if d.idx >= 0 && d.idx < len(d.hfields) && d.hfields[d.idx].key == "chart" {
			foot = keyStyle.Render("tab/shift+tab") + dimStyle.Render(" cycle charts  ") + keyStyle.Render("↑↓") + dimStyle.Render(" move  ") +
				keyStyle.Render(k.FormSubmit.Short()) + dimStyle.Render(" save and preview  ") + keyStyle.Render(k.Cancel.Short()) + dimStyle.Render(" cancel")
		}
		if d.idx >= 0 && d.idx < len(d.hfields) && d.hfields[d.idx].key == "masterkey" {
			foot = keyStyle.Render("ctrl+p") + dimStyle.Render(" browse  ") + keyStyle.Render("tab") + dimStyle.Render(" complete  ") + keyStyle.Render("↑↓") + dimStyle.Render(" move  ") +
				keyStyle.Render(k.FormSubmit.Short()) + dimStyle.Render(" save and preview  ") + keyStyle.Render(k.Cancel.Short()) + dimStyle.Render(" cancel")
		}
		if d.idx >= 0 && d.idx < len(d.hfields) && d.hfields[d.idx].key == "values" {
			foot = keyStyle.Render("enter") + dimStyle.Render(" edit  ") + keyStyle.Render("tab") + dimStyle.Render(" complete  ") + keyStyle.Render("↑↓") + dimStyle.Render(" move  ") +
				keyStyle.Render(k.FormSubmit.Short()) + dimStyle.Render(" save and preview  ") + keyStyle.Render(k.Cancel.Short()) + dimStyle.Render(" cancel")
		}
		if d.idx >= 0 && d.idx < len(d.hfields) && d.hfields[d.idx].key == "version" {
			foot = keyStyle.Render(k.Submit.Short()) + dimStyle.Render(" versions  ") + keyStyle.Render("tab") + dimStyle.Render(" cycle  ") + keyStyle.Render("↑↓") + dimStyle.Render(" move  ") +
				keyStyle.Render(k.FormSubmit.Short()) + dimStyle.Render(" save and preview  ") + keyStyle.Render(k.Cancel.Short()) + dimStyle.Render(" cancel")
			if len(d.pickVers) > 0 {
				foot = keyStyle.Render("↑↓") + dimStyle.Render(" move  ") + keyStyle.Render(k.Submit.Short()) + dimStyle.Render(" pick  ") + keyStyle.Render(k.FormSubmit.Short()) + dimStyle.Render(" save and preview  ") + keyStyle.Render(k.Cancel.Short()) + dimStyle.Render(" close list")
			}
		}
		if d.idx >= 0 && d.idx < len(d.hfields) && d.hfields[d.idx].key == "defaults" {
			foot = keyStyle.Render(k.Submit.Short()) + dimStyle.Render(" chart values  ") + keyStyle.Render("↑↓") + dimStyle.Render(" move  ") +
				keyStyle.Render(k.FormSubmit.Short()) + dimStyle.Render(" save and preview  ") + keyStyle.Render(k.Cancel.Short()) + dimStyle.Render(" cancel")
		}
		lines = append(lines, strings.Split(ansi.Wordwrap(foot, inner, ""), "\n")...)
	case len(d.images) > 0:
		lines = append(lines, keyStyle.Render("tab/↑↓")+dimStyle.Render(" move  ")+keyStyle.Render(k.Submit.Short())+dimStyle.Render(" apply  ")+
			keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" cancel"))
	case d.act == "theme":
		lines = append(lines, dimStyle.Render("background: ")+itemStyle.Render(m.bgMode()),
			keyStyle.Render(k.ScrollDown.Short()+"/"+k.ScrollUp.Short())+dimStyle.Render(" move  ")+
				keyStyle.Render("b")+dimStyle.Render(" background  ")+
				keyStyle.Render(k.Submit.Short())+dimStyle.Render(" pick  ")+keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" cancel"))
	case d.act == "cmdfavs" && d.hasIn:
		lines = append(lines, keyStyle.Render(k.Submit.Short())+dimStyle.Render(" save  ")+keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" back"))
	case d.act == "cmdfavs":
		lines = append(lines, keyStyle.Render(k.ScrollDown.Short()+"/"+k.ScrollUp.Short())+dimStyle.Render(" move  ")+
			keyStyle.Render(k.Submit.Short())+dimStyle.Render(" run  ")+keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" close"))
	case d.act == "sealform" && d.seal != nil && d.seal.at() == "file":
		lines = append(lines, keyStyle.Render(k.Complete.Short())+dimStyle.Render(" complete  ")+keyStyle.Render("ctrl+p")+dimStyle.Render(" browse  ")+
			keyStyle.Render("↑↓")+dimStyle.Render(" row  ")+keyStyle.Render(k.Submit.Short())+dimStyle.Render(" continue  ")+keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" cancel"))
	case d.act == "sealform":
		lines = append(lines, keyStyle.Render("tab/↑↓")+dimStyle.Render(" row  ")+keyStyle.Render("←→")+dimStyle.Render(" change  ")+
			keyStyle.Render(k.Submit.Short())+dimStyle.Render(" continue  ")+keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" cancel"))
	case d.act == "sealns":
		lines = append(lines, dimStyle.Render("type to filter  ")+keyStyle.Render("↑↓")+dimStyle.Render(" move  ")+
			keyStyle.Render(k.Submit.Short())+dimStyle.Render(" pick  ")+keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" cancel"))
	case d.act == "secretcopy" && d.dest == "":
		lines = append(lines, dimStyle.Render("type to filter  ")+keyStyle.Render("↑↓")+dimStyle.Render(" move  ")+
			keyStyle.Render(k.Submit.Short())+dimStyle.Render(" pick  ")+keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" cancel"))
	case d.act == "secretcopy":
		lines = append(lines, keyStyle.Render(k.Submit.Short())+dimStyle.Render(" ok  ")+keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" back"))
	case len(d.options) > 0:
		lines = append(lines, keyStyle.Render(k.ScrollDown.Short()+"/"+k.ScrollUp.Short())+dimStyle.Render(" move  ")+
			keyStyle.Render(k.Submit.Short())+dimStyle.Render(" pick  ")+keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" cancel"))
	case d.act == "fpath":
		lines = append(lines, keyStyle.Render(k.Complete.Short())+dimStyle.Render(" complete  ")+
			keyStyle.Render(k.Submit.Short())+dimStyle.Render(" pick  ")+
			keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" back"))
	default:
		lines = append(lines, keyStyle.Render(k.Submit.Short())+dimStyle.Render(" ok  ")+
			keyStyle.Render(k.Cancel.Short())+dimStyle.Render(" cancel"))
	}
	body := make([]string, 0, len(lines))
	for _, l := range lines {
		body = append(body, strings.Split(ansi.Hardwrap(l, inner, true), "\n")...)
	}
	return popupPaint(title, body, width, hot || d.danger)
}

func (m model) optionWindow() (start, end int) {
	d := m.dlg
	if d == nil {
		return 0, 0
	}
	n := len(d.options)
	if n == 0 {
		return 0, 0
	}
	_, y, _ := m.popupRect()
	chrome := 6
	if len(d.details) > 0 {
		chrome += len(d.details) + 1
	}
	if d.act == "theme" {
		chrome++
	}
	limit := m.height - chrome
	if y > 0 && m.height-y-chrome >= min(n, 6) {
		limit = m.height - y - chrome
	}
	if limit > n {
		limit = n
	}
	if limit < n {
		limit -= 2
	}
	if limit < 1 {
		limit = 1
	}
	if limit > n {
		limit = n
	}
	if d.idx >= limit {
		start = d.idx - limit + 1
	}
	if start+limit > n {
		start = n - limit
	}
	if start < 0 {
		start = 0
	}
	return start, start + limit
}

func (m model) dialogActive() bool {
	if m.dlg == nil {
		return false
	}
	if m.ed.live() {
		switch m.dlg.act {
		case "kindcreate", "kindcharts", "helminstall":
			return false
		}
	}
	return true
}

func (m model) withDialog(screen string) string {
	if !m.dialogActive() {
		return screen
	}
	if m.dlg.act == "help" {
		return m.withHelp(screen)
	}
	x, y, w := m.popupRect()
	box := m.dialogBox(w)
	h := strings.Count(box, "\n") + 1
	if y+h > m.height {
		y = max(0, m.height-h)
	} else if h < 12 {
		y += (12 - h) / 2
	}
	return overlay(screen, lipgloss.NewStyle().Render(box), x, y)
}

func confirmBackKey(key string) bool {
	return key == "esc" || key == "q"
}
