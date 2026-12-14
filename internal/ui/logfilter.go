package ui

import (
	"regexp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func logFilterMatch(filter string, re *regexp.Regexp, line string) bool {
	if re != nil {
		return re.MatchString(line)
	}
	return strings.Contains(line, filter)
}

func compileLogFilter(text string) *regexp.Regexp {
	if text == "" {
		return nil
	}
	re, err := regexp.Compile(text)
	if err != nil {
		return nil
	}
	return re
}

func splitLogLines(text string) []string {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func headLogLines(text string, n int) []string {
	lines := splitLogLines(text)
	if n > len(lines) {
		n = len(lines)
	}
	if n < 0 {
		n = 0
	}
	return lines[:n]
}

func (m model) logFilterOn() bool {
	return m.stage == "logs" && m.vs.logFilter != ""
}

func (m *model) holdLogMatches(vs *viewState, before string, dropped int) {
	if dropped <= 0 || vs.logFilter == "" {
		return
	}
	marked := map[int]bool{}
	for _, n := range vs.logMarks {
		marked[n] = true
	}
	for i, l := range headLogLines(before, dropped) {
		if logFilterMatch(vs.logFilter, vs.logRe, l) {
			vs.logHeld = append(vs.logHeld, l)
			vs.logHeldMarks = append(vs.logHeldMarks, marked[i])
		}
	}
	if limit := m.cfg.Logs.MaxLines; limit > 0 {
		if extra := len(vs.logHeld) - limit; extra > 0 {
			vs.logHeld = append([]string(nil), vs.logHeld[extra:]...)
			if len(vs.logHeldMarks) >= extra {
				vs.logHeldMarks = append([]bool(nil), vs.logHeldMarks[extra:]...)
			}
		}
	}
	if n := len(vs.logHeld) - len(vs.logHeldMarks); n > 0 {
		vs.logHeldMarks = append(vs.logHeldMarks, make([]bool, n)...)
	}
}

func (m model) heldLogLines() []string {
	if !m.logFilterOn() {
		return nil
	}
	var out []string
	for _, l := range m.vs.logHeld {
		if logFilterMatch(m.vs.logFilter, m.vs.logRe, l) {
			out = append(out, l)
		}
	}
	return out
}

func (m model) filteredLogLines() []string {
	held := m.heldLogLines()
	lines := splitLogLines(sanitizeText(m.logText))
	out := make([]string, 0, len(held)+len(lines))
	out = append(out, held...)
	for _, l := range lines {
		if logFilterMatch(m.vs.logFilter, m.vs.logRe, l) {
			out = append(out, l)
		}
	}
	return out
}

func (m model) logShownIndex(rendered int) int {
	held := len(m.heldLogLines())
	if rendered < held {
		return heldMark(rendered)
	}
	shown := held
	for i, l := range splitLogLines(sanitizeText(m.logText)) {
		if !logFilterMatch(m.vs.logFilter, m.vs.logRe, l) {
			continue
		}
		if shown == rendered {
			return i
		}
		shown++
	}
	return -1
}

func (m model) logRenderedMarks() []int {
	want := map[int]bool{}
	for _, n := range m.vs.logMarks {
		want[n] = true
	}
	var out []int
	shown := 0
	for i := range m.heldLogLines() {
		if i < len(m.vs.logHeldMarks) && m.vs.logHeldMarks[i] {
			out = append(out, shown)
		}
		shown++
	}
	for i, l := range splitLogLines(sanitizeText(m.logText)) {
		if !logFilterMatch(m.vs.logFilter, m.vs.logRe, l) {
			continue
		}
		if want[i] {
			out = append(out, shown)
		}
		shown++
	}
	return out
}

func (m model) logLastShown() int {
	last := -1
	if n := len(m.heldLogLines()); n > 0 {
		last = heldMark(n - 1)
	}
	for i, l := range splitLogLines(sanitizeText(m.logText)) {
		if logFilterMatch(m.vs.logFilter, m.vs.logRe, l) {
			last = i
		}
	}
	return last
}

func (m *model) toggleHeldMark(i int) {
	for len(m.vs.logHeldMarks) < len(m.vs.logHeld) {
		m.vs.logHeldMarks = append(m.vs.logHeldMarks, false)
	}
	if i < 0 || i >= len(m.vs.logHeldMarks) {
		m.status = "nothing to mark"
		return
	}
	m.vs.logHeldMarks[i] = !m.vs.logHeldMarks[i]
	if m.vs.logHeldMarks[i] {
		m.status = "mark"
	} else {
		m.status = "mark cleared"
	}
	m.dropVis(m.logID)
}

func dropHeldMarks(marks []int) []int {
	var out []int
	for _, n := range marks {
		if n > -2 {
			out = append(out, n)
		}
	}
	return out
}

func clearHeldFlags(flags []bool) []bool {
	for i := range flags {
		flags[i] = false
	}
	return flags
}

func (m model) heldLogMarked() bool {
	for _, b := range m.vs.logHeldMarks {
		if b {
			return true
		}
	}
	return false
}

func (m *model) clearHeldLog() {
	m.vs.logHeld, m.vs.logHeldMarks = nil, nil
}

func (m model) openSingleLogFilter() (tea.Model, tea.Cmd) {
	m.dlg = m.newDialog("logfilter1", "⌕ filter logs", "", m.namespace, "").
		withField(m.vs.logFilter, "text or regex", "lines containing it (a regex when it is one); empty shows all")
	return m, nil
}

func (m model) submitSingleLogFilter() (tea.Model, tea.Cmd) {
	text := strings.TrimSpace(m.dlg.input.Value())
	m.dlg = nil
	if text != m.vs.logFilter {
		m.clearHeldLog()
		m.vs.logMarks = dropHeldMarks(m.vs.logMarks)
	}
	m.vs.logFilter, m.vs.logRe = text, compileLogFilter(text)
	m.dropVis(m.logID)
	m.logStick, m.logAt = true, 0
	m.clearLogHold()
	m.flushPending()
	if text == "" {
		m.status = "filter cleared"
	} else {
		m.status = "filter " + text
	}
	return m, nil
}

func (m model) singleLogSlashIsFilter() bool {
	return m.stage == "logs" && m.cfg.UI.LogsSlash != "search"
}

func holdMarks(marks []int, dropped int, filter string) []int {
	if filter == "" {
		return shiftMarks(marks, dropped)
	}
	kept := make([]int, 0, len(marks))
	for _, n := range marks {
		if n <= -2 {
			continue
		}
		if n-dropped >= 0 {
			kept = append(kept, n-dropped)
		}
	}
	return kept
}
