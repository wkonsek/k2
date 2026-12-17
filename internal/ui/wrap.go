package ui

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/charmbracelet/x/ansi"
)

type vline struct {
	text string
	num  int
}

type visCache struct {
	text    string
	w       int
	wrap    bool
	stage   string
	theme   string
	mode    string
	extra   string
	marks   []int
	lines   []vline
	raw     []string
	wraps   []int
	count   int
	logical int
}

func (m model) wrapping() bool { return m.cfg.UI.Wrap != m.vs.wrapFlip }

func (m model) wrapNote() string {
	state := "off"
	if m.wrapping() {
		state = "on"
	}
	return m.cfg.Keys.Wrap.Short() + " wrap " + state
}

func logGutter(lines int) int { return max(3, len(strconv.Itoa(lines))) }

func logRoom(innerW, lines int) int { return max(8, innerW-logGutter(lines)-1) }

func (m model) viewerWidth() int {
	w, _ := m.paneBox(m.logID)
	return max(w-4, 4)
}

func (m model) visExtra() string {
	if m.stage == "mlogs" && m.vs.ml != nil {
		return m.vs.ml.filter
	}
	if m.stage == "logs" {
		return m.vs.logFilter
	}
	return ""
}

func (m model) visMarks() []int {
	switch m.stage {
	case "logs":
		return m.vs.logMarks
	case "mlogs":
		if m.vs.ml != nil {
			return m.vs.ml.marks
		}
	}
	return nil
}

func sameString(a, b string) bool {
	return len(a) == len(b) && (len(a) == 0 || unsafe.StringData(a) == unsafe.StringData(b))
}

func (m model) visHit(innerW int) *visCache {
	if m.vis == nil {
		return nil
	}
	c := m.vis[m.logID]
	if c == nil {
		return nil
	}
	if c.w == innerW && c.wrap == m.wrapping() && c.stage == m.stage &&
		c.theme == m.themeName && c.mode == m.ran.mode && c.extra == m.visExtra() &&
		sameString(c.text, m.logText) && slices.Equal(c.marks, m.visMarks()) {
		return c
	}
	return nil
}

func (m model) paintsViewport() bool {
	switch m.stage {
	case "yaml", "kout", "pulse", "hdiff", "htpl", "kindlog":
		return true
	case "view":
		return m.secretMode() != "cert"
	}
	return false
}

func (m model) canFollow() bool {
	return m.stage == "logs" || m.stage == "mlogs" || m.stage == "kindlog"
}

func (m model) visualLines(innerW int) []vline {
	if c := m.visHit(innerW); c != nil && c.lines != nil {
		return c.lines
	}
	if m.paintsViewport() {
		c := m.visLayout(innerW)
		if c.lines != nil {
			return c.lines
		}
		lines := m.visualWindow(innerW, 0, c.count)
		c.lines = lines
		return lines
	}
	logical := m.textLines()
	lines := m.buildVisualFrom(logical, innerW)
	if m.vis != nil {
		m.vis[m.logID] = &visCache{
			text: m.logText, w: innerW, wrap: m.wrapping(), stage: m.stage,
			theme: m.themeName, mode: m.ran.mode, extra: m.visExtra(),
			marks: cloneMarks(m.visMarks()), lines: lines, raw: logical,
			count: len(lines), logical: len(logical),
		}
	}
	return lines
}

func (m model) logicalLines(innerW int) int {
	if c := m.visHit(innerW); c != nil {
		return c.logical
	}
	if m.paintsViewport() {
		return m.visLayout(innerW).logical
	}
	return len(m.textLines())
}

func (m model) visualCount(innerW int) int {
	if m.paintsViewport() {
		return m.visLayout(innerW).count
	}
	if c := m.visHit(innerW); c != nil {
		if c.count > 0 {
			return c.count
		}
		return len(c.lines)
	}
	return len(m.visualLines(innerW))
}

func (m model) visLayout(innerW int) *visCache {
	if c := m.visHit(innerW); c != nil && (c.count > 0 || c.raw != nil || c.lines != nil) {
		if c.count == 0 {
			if len(c.lines) > 0 {
				c.count = len(c.lines)
			} else if c.wraps == nil {
				c.count = len(c.raw)
			}
		}
		return c
	}
	logical := m.textLines()
	width := innerW
	wraps := make([]int, len(logical))
	count := 0
	anyWrap := false
	for i, s := range logical {
		n := 1
		if m.wrapsLine(s) {
			anyWrap = true
			n = len(wrapLine(s, width))
			if n < 1 {
				n = 1
			}
		}
		wraps[i] = n
		count += n
	}
	if !anyWrap {
		wraps = nil
		count = len(logical)
	}
	c := &visCache{
		text: m.logText, w: innerW, wrap: m.wrapping(), stage: m.stage,
		theme: m.themeName, mode: m.ran.mode, extra: m.visExtra(),
		marks: cloneMarks(m.visMarks()), raw: logical, wraps: wraps,
		count: count, logical: len(logical),
	}
	if m.vis == nil {
		m.vis = map[string]*visCache{}
	}
	m.vis[m.logID] = c
	return c
}

func (c *visCache) logicalAtVis(vis int) (line, sub int) {
	if c == nil || len(c.raw) == 0 {
		return 0, 0
	}
	if vis < 0 {
		vis = 0
	}
	if c.wraps == nil {
		if vis >= len(c.raw) {
			return len(c.raw) - 1, 0
		}
		return vis, 0
	}
	for i, h := range c.wraps {
		if vis < h {
			return i, vis
		}
		vis -= h
	}
	return len(c.raw) - 1, 0
}

func (c *visCache) visAtLogical(line int) int {
	if c == nil || line <= 0 {
		return 0
	}
	if c.wraps == nil {
		return line
	}
	n := 0
	for i := 0; i < line && i < len(c.wraps); i++ {
		n += c.wraps[i]
	}
	return n
}

func (m model) visualWindow(innerW, top, n int) []vline {
	if n <= 0 {
		return nil
	}
	c := m.visLayout(innerW)
	if top < 0 {
		top = 0
	}
	if c.lines != nil {
		end := min(len(c.lines), top+n)
		if top >= end {
			return nil
		}
		return c.lines[top:end]
	}
	if top >= c.count {
		return nil
	}
	line, sub := c.logicalAtVis(top)
	var out []vline
	for line < len(c.raw) && len(out) < n {
		rows := m.paintLine(c.raw[line], line, innerW)
		if sub > 0 {
			if sub < len(rows) {
				rows = rows[sub:]
			} else {
				rows = nil
			}
			sub = 0
		}
		need := n - len(out)
		if len(rows) > need {
			rows = rows[:need]
		}
		out = append(out, rows...)
		line++
	}
	return out
}

func clipPlain(s string, width int) string {
	if width < 1 {
		return ""
	}
	if isASCII(s) {
		if len(s) <= width {
			return s
		}
		return s[:width]
	}
	if ansi.StringWidth(s) <= width {
		return s
	}
	return ansi.Truncate(s, width, "")
}

func (m model) paintLine(raw string, idx, width int) []vline {
	if !m.wrapsLine(raw) {
		shown := raw
		if width > 0 {
			shown = clipPlain(raw, width)
		}
		return []vline{{text: m.colorLine(shown), num: idx}}
	}
	parts := wrapLine(raw, width)
	out := make([]vline, len(parts))
	for j, row := range parts {
		n := idx
		if j > 0 {
			n = -1
		}
		out[j] = vline{text: m.colorLine(row), num: n}
	}
	return out
}

func (m model) colorLine(raw string) string {
	switch m.stage {
	case "yaml":
		return colorYAML(raw)
	case "view":
		if m.sealPreview() {
			return colorYAML(raw)
		}
	case "kout":
		return colorOut(raw, m.ran.mode)
	case "pulse":
		return colorPulse(raw)
	case "hdiff", "htpl":
		if m.stage == "htpl" && !strings.HasPrefix(raw, "+") && !strings.HasPrefix(raw, "-") && !strings.HasPrefix(raw, "=== ") && !strings.HasPrefix(raw, "@@") {
			if strings.HasPrefix(raw, "#") {
				return dimStyle.Render(raw)
			}
			return colorYAML(raw)
		}
		return colorHelmDiff(raw)
	}
	return raw
}

func (m model) dropVis(id string) {
	if m.vis != nil {
		delete(m.vis, id)
	}
}

func cloneMarks(s []int) []int {
	if len(s) == 0 {
		return nil
	}
	out := make([]int, len(s))
	copy(out, s)
	return out
}

func (m *model) patchLogVis(id, prev, next string, drop int, added string) {
	if m.vis == nil || id == "" {
		return
	}
	if c := m.vis[id]; c != nil && (prev == "" || !sameString(c.text, prev)) {
		delete(m.vis, id)
		return
	}
	if m.paneLogFiltered(id) {
		delete(m.vis, id)
		return
	}
	c := m.vis[id]
	if c == nil || c.stage != "logs" || len(c.marks) > 0 {
		return
	}
	addN := splitLineCount(added)
	oldN := c.logical
	if drop < 0 || drop > oldN {
		delete(m.vis, id)
		return
	}
	newN := oldN - drop + addN
	if newN < 0 || logRoom(c.w, oldN) != logRoom(c.w, newN) {
		delete(m.vis, id)
		return
	}
	lines := c.lines
	if drop > 0 {
		i := 0
		for i < len(lines) && lines[i].num < drop {
			i++
		}
		lines = lines[i:]
		for j := range lines {
			if lines[j].num >= 0 {
				lines[j].num -= drop
			}
		}
	}
	if addN > 0 {
		width := logRoom(c.w, newN)
		start := oldN - drop
		text := strings.TrimRight(sanitizeText(added), "\n")
		for _, raw := range strings.Split(text, "\n") {
			if !c.wrap {
				lines = append(lines, vline{text: raw, num: start})
			} else {
				parts := wrapLine(raw, width)
				for j, row := range parts {
					n := start
					if j > 0 {
						n = -1
					}
					lines = append(lines, vline{text: row, num: n})
				}
			}
			start++
		}
	}
	c.text = next
	c.lines = lines
	c.logical = newN
}

func (m model) buildVisualFrom(logical []string, innerW int) []vline {
	width := innerW
	if m.stage == "logs" || m.stage == "mlogs" {
		width = logRoom(innerW, len(logical))
	}
	colored := logical
	switch m.stage {
	case "describe":
		colored = colorDescribe(logical)
	case "yaml":
		colored = make([]string, len(logical))
		for i, l := range logical {
			colored[i] = colorYAML(l)
		}
	case "view":
		if m.secretMode() == "cert" {
			colored = colorCert(logical)
		}
		if m.sealPreview() {
			colored = make([]string, len(logical))
			for i, l := range logical {
				colored[i] = colorYAML(l)
			}
		}
	case "kout":
		colored = make([]string, len(logical))
		for i, l := range logical {
			colored[i] = colorOut(l, m.ran.mode)
		}
	case "pulse":
		colored = make([]string, len(logical))
		for i, l := range logical {
			colored[i] = colorPulse(l)
		}
	case "hdiff", "htpl":
		colored = make([]string, len(logical))
		for i, l := range logical {
			if m.stage == "htpl" && !strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "-") && !strings.HasPrefix(l, "=== ") && !strings.HasPrefix(l, "@@") {
				if strings.HasPrefix(l, "#") {
					colored[i] = dimStyle.Render(l)
				} else {
					colored[i] = colorYAML(l)
				}
			} else {
				colored[i] = colorHelmDiff(l)
			}
		}
	}
	out := make([]vline, 0, len(logical))
	for i, raw := range logical {
		line := raw
		if m.stage != "mlogs" {
			line = colored[i]
		}
		if !m.wrapsLine(raw) {
			if m.stage == "mlogs" {
				line = m.colorMlog(raw)
			}
			if h := m.highlightLogMatches(raw); h != raw {
				line = h
			}
			out = append(out, vline{text: line, num: i})
			continue
		}
		if h := m.highlightLogMatches(raw); h != raw {
			line = h
		}
		parts := wrapLine(line, width)
		if m.stage == "mlogs" && line == raw {
			m.paintMlogRow(raw, parts)
		}
		for j, row := range parts {
			n := i
			if j > 0 {
				n = -1
			}
			out = append(out, vline{text: row, num: n})
		}
	}
	if m.stage == "logs" && (len(m.vs.logMarks) > 0 || (m.logFilterOn() && m.heldLogMarked())) {
		marks := m.vs.logMarks
		if m.logFilterOn() {
			marks = m.logRenderedMarks()
		}
		out = insertLogMarks(out, marks)
	}
	if m.stage == "mlogs" && m.vs.ml != nil {
		if marks := m.vs.ml.renderedMarks(); len(marks) > 0 {
			out = insertLogMarks(out, marks)
		}
	}
	return out
}

func wrapLine(line string, width int) []string {
	line = sanitizeLine(line)
	width = max(width, 2)
	if strings.IndexByte(line, 0x1b) >= 0 {
		return wrapANSI(line, width)
	}
	if isASCII(line) {
		return wrapASCII(line, width)
	}
	return wrapUnicode(line, width)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func wrapASCII(line string, width int) []string {
	if len(line) <= width {
		return []string{line}
	}
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > width/2 {
		indent = width / 2
	}
	pad := line[:indent]
	rows := make([]string, 0, len(line)/max(width-indent, 1)+1)
	rest := line
	first := true
	for {
		lim := width
		if !first {
			lim = width - indent
		}
		if len(rest) <= lim {
			if !first && indent > 0 {
				rest = pad + rest
			}
			rows = append(rows, rest)
			return rows
		}
		cut := breakASCII(rest, lim)
		row := rest[:cut]
		rest = rest[cut:]
		i := 0
		for i < len(rest) && rest[i] == ' ' {
			i++
		}
		rest = rest[i:]
		if !first && indent > 0 {
			row = pad + row
		}
		rows = append(rows, trimRightSpace(row))
		if len(rest) == 0 {
			return rows
		}
		first = false
	}
}

func breakASCII(plain string, lim int) int {
	n := lim
	if n > len(plain) {
		n = len(plain)
	}
	if n < 1 {
		return 1
	}
	lastSpace := -1
	for i := 0; i < n; i++ {
		if plain[i] == ' ' {
			lastSpace = i + 1
		}
	}
	if lastSpace > lim/2 {
		return lastSpace
	}
	return n
}

func trimRightSpace(s string) string {
	i := len(s)
	for i > 0 && s[i-1] == ' ' {
		i--
	}
	return s[:i]
}

func wrapUnicode(line string, width int) []string {
	if ansi.StringWidth(line) <= width {
		return []string{line}
	}
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > width/2 {
		indent = width / 2
	}
	pad := line[:indent]
	var rows []string
	rest := line
	first := true
	for {
		lim := width
		if !first {
			lim = width - indent
		}
		if ansi.StringWidth(rest) <= lim {
			if !first && indent > 0 {
				rest = pad + rest
			}
			rows = append(rows, rest)
			return rows
		}
		cut := breakUnicode(rest, lim)
		if cut <= 0 || cut > len(rest) {
			cut = len(rest)
		}
		row := rest[:cut]
		rest = rest[cut:]
		i := 0
		for i < len(rest) && rest[i] == ' ' {
			i++
		}
		rest = rest[i:]
		if !first && indent > 0 {
			row = pad + row
		}
		rows = append(rows, trimRightSpace(row))
		if len(rest) == 0 {
			return rows
		}
		first = false
	}
}

func breakUnicode(plain string, lim int) int {
	cells, lastSpace, i := 0, -1, 0
	lastBytes := 0
	for i < len(plain) {
		n, w := seqWidth(plain[i:])
		if n < 1 {
			n = 1
		}
		if cells+w > lim {
			break
		}
		cells += w
		i += n
		if n == 1 && plain[i-1] == ' ' {
			lastSpace = cells
			lastBytes = i
		}
	}
	if lastSpace > lim/2 {
		return lastBytes
	}
	if i == 0 {
		n, _ := seqWidth(plain)
		if n < 1 {
			n = 1
		}
		return n
	}
	return i
}

func seqWidth(s string) (n, w int) {
	if s == "" {
		return 0, 0
	}
	if s[0] < 0x80 {
		return 1, 1
	}
	_, size := utf8.DecodeRuneInString(s)
	if size < 1 {
		return 1, 1
	}
	cluster, gw := ansi.FirstGraphemeCluster(s[:size], ansi.GraphemeWidth)
	if len(cluster) == 0 {
		return size, 1
	}
	return size, gw
}

func wrapANSI(line string, width int) []string {
	if ansi.StringWidth(line) <= width {
		return []string{line}
	}
	plain := ansi.Strip(line)
	indent := len(plain) - len(strings.TrimLeft(plain, " "))
	indent = min(indent, width/2)
	pad := strings.Repeat(" ", indent)
	var rows []string
	rest := line
	for first := true; ; first = false {
		lim := width
		if !first {
			lim = width - indent
		}
		if ansi.StringWidth(rest) <= lim {
			if !first {
				rest = pad + rest
			}
			rows = append(rows, rest)
			return rows
		}
		cut := breakAt(ansi.Strip(rest), lim)
		row := ansi.Truncate(rest, cut, "")
		rest = ansi.TruncateLeft(rest, cut, "")

		if trimmed := strings.TrimLeft(ansi.Strip(rest), " "); trimmed != ansi.Strip(rest) {
			rest = ansi.TruncateLeft(rest, ansi.StringWidth(ansi.Strip(rest))-ansi.StringWidth(trimmed), "")
		}
		if !first {
			row = pad + row
		}
		rows = append(rows, strings.TrimRight(row, " "))
		if ansi.StringWidth(ansi.Strip(rest)) == 0 {
			return rows
		}
	}
}

func breakAt(plain string, lim int) int {
	cells, lastSpace := 0, -1
	for _, r := range plain {
		w := 1
		if r >= 0x80 {
			w = ansi.StringWidth(string(r))
		}
		if cells+w > lim {
			break
		}
		cells += w
		if r == ' ' {
			lastSpace = cells
		}
	}
	if lastSpace > lim/2 {
		return lastSpace
	}
	return max(cells, 1)
}

func (m *model) toggleWrap() {
	w := m.viewerWidth()
	topLine := 0
	follow := m.logStick && m.canFollow()
	if !follow {
		if m.paintsViewport() {
			c := m.visLayout(w)
			topLine, _ = c.logicalAtVis(m.viewTop(c.count, m.textRows()))
		} else {
			before := m.visualLines(w)
			if len(before) > 0 {
				at := m.viewTop(len(before), m.textRows())
				for at > 0 && before[at].num < 0 {
					at--
				}
				topLine = max(before[at].num, 0)
			}
		}
	}
	m.vs.wrapFlip = !m.vs.wrapFlip
	m.dropVis(m.logID)
	state := "off"
	if m.wrapping() {
		state = "on"
	}
	m.status = "wrap " + state
	if follow {
		return
	}
	if m.paintsViewport() {
		m.logAt = m.visLayout(w).visAtLogical(topLine)
		return
	}
	for i, l := range m.visualLines(w) {
		if l.num == topLine {
			m.logAt = i
			return
		}
	}
	m.logAt = 0
}

func (m model) paneLogFiltered(id string) bool {
	if id == m.logID {
		return m.logFilterOn()
	}
	for i := range m.panes {
		if p := m.panes[i]; p.logID == id {
			return p.stage == "logs" && p.vs.logFilter != ""
		}
	}
	return false
}
