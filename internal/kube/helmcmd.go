package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"k2/internal/shell"
)

type HelmChart struct {
	Name, Version, AppVersion, Description string
}

func ParseHelmSearch(out string) []HelmChart {
	var rows []HelmChart
	for i, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if i == 0 && strings.EqualFold(f[0], "NAME") {
			continue
		}
		low := strings.ToLower(f[0])
		if strings.HasPrefix(low, "warning:") || strings.HasPrefix(low, "error:") {
			continue
		}
		c := HelmChart{Name: f[0], Version: f[1]}
		if len(f) > 2 {
			c.AppVersion = f[2]
		}
		if len(f) > 3 {
			c.Description = strings.Join(f[3:], " ")
		}
		rows = append(rows, c)
	}
	return rows
}

func ChartNames(charts []HelmChart) []string {
	seen := map[string]bool{}
	var names []string
	for _, c := range charts {
		if c.Name == "" || seen[c.Name] {
			continue
		}
		seen[c.Name] = true
		names = append(names, c.Name)
	}
	sort.Strings(names)
	return names
}

func ChartVersions(charts []HelmChart, name string) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range charts {
		if name != "" && c.Name != name {
			continue
		}
		if c.Version == "" || seen[c.Version] {
			continue
		}
		seen[c.Version] = true
		out = append(out, c.Version)
	}
	return out
}

func ManifestKindCounts(manifest string) string {
	counts := map[string]int{}
	var order []string
	for _, doc := range strings.Split(manifest, "\n---") {
		kind := manifestKind(doc)
		if kind == "" {
			continue
		}
		if counts[kind] == 0 {
			order = append(order, kind)
		}
		counts[kind]++
	}
	if len(order) == 0 {
		return "no resources"
	}
	parts := make([]string, 0, len(order))
	for _, k := range order {
		parts = append(parts, k+" ×"+strconv.Itoa(counts[k]))
	}
	return strings.Join(parts, " · ")
}

func manifestKind(doc string) string {
	for _, l := range strings.Split(doc, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "kind:") {
			return strings.Trim(strings.TrimSpace(strings.TrimPrefix(l, "kind:")), `"'`)
		}
	}
	return ""
}

func HelmTemplateArgs(name, chart, version, namespace, values, kubeconfig, context string) []string {
	args := []string{"template", name, chart}
	args = append(args, HelmArgs(kubeconfig, context, namespace)...)
	if version != "" {
		args = append(args, "--version", version)
	}
	if values != "" {
		args = append(args, "-f", values)
	}
	return args
}

func HelmApplyArgs(upgrade bool, name, chart, version, namespace string, createNS bool, values, kubeconfig, context string) []string {
	verb := "install"
	if upgrade {
		verb = "upgrade"
	}
	args := []string{verb, name, chart}
	args = append(args, HelmArgs(kubeconfig, context, namespace)...)
	if version != "" {
		args = append(args, "--version", version)
	}
	if values != "" {
		args = append(args, "-f", values)
	}
	if createNS && !upgrade {
		args = append(args, "--create-namespace")
	}
	return args
}

func HelmUninstallArgs(name, namespace, kubeconfig, context string) []string {
	args := []string{"uninstall", name}
	args = append(args, HelmArgs(kubeconfig, context, namespace)...)
	return args
}

func HelmSearchArgs(query string, versions bool) []string {
	args := []string{"search", "repo"}
	if query != "" {
		args = append(args, query)
	}
	if versions {
		args = append(args, "--versions")
	}
	return args
}

func HelmSearchJSONArgs(query string, versions bool) []string {
	return append(HelmSearchArgs(query, versions), "-o", "json")
}

func HelmShowChartArgs(chart, version string) []string {
	args := []string{"show", "chart", chart}
	if version != "" {
		args = append(args, "--version", version)
	}
	return args
}

func ParseHelmSearchJSON(out string) []HelmChart {
	out = strings.TrimSpace(out)
	if out == "" {
		return nil
	}
	if !strings.HasPrefix(out, "[") {
		return ParseHelmSearch(out)
	}
	var rows []struct {
		Name        string `json:"name"`
		Version     string `json:"version"`
		AppVersion  string `json:"app_version"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		return nil
	}
	var charts []HelmChart
	for _, r := range rows {
		if r.Name == "" {
			continue
		}
		charts = append(charts, HelmChart{Name: r.Name, Version: r.Version, AppVersion: r.AppVersion, Description: r.Description})
	}
	return charts
}

func ParseHelmChartVersion(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		key, val, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "version" {
			continue
		}
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		if val != "" {
			return val
		}
	}
	return ""
}

func ChartBase(chart string) string {
	return chartName(chart)
}

func SplitChartRev(chart string) (name, version string) {
	chart = strings.TrimSpace(chart)
	if chart == "" {
		return "", ""
	}
	i := strings.LastIndex(chart, "-")
	if i <= 0 {
		return chart, ""
	}
	suf := chart[i+1:]
	if !isChartVersionSuffix(suf) {
		return chart, ""
	}
	return chart[:i], suf
}

func isChartVersionSuffix(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if s[0] == 'v' || s[0] == 'V' {
		if len(s) < 2 {
			return false
		}
		s = s[1:]
	}
	return s[0] >= '0' && s[0] <= '9'
}

func IsDevelVersion(v string) bool {
	v = strings.TrimSpace(v)
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		return i > 0 && v[i] == '-'
	}
	return false
}

func StableChartVersions(charts []HelmChart, name string) []string {
	var out []string
	for _, v := range ChartVersions(charts, name) {
		if IsDevelVersion(v) {
			continue
		}
		out = append(out, v)
	}
	return out
}

func CompareChartVersion(a, b string) int {
	pa, sa := chartVersionParts(a)
	pb, sb := chartVersionParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	if sa == sb {
		return 0
	}
	if sa == "" {
		return 1
	}
	if sb == "" {
		return -1
	}
	if sa < sb {
		return -1
	}
	if sa > sb {
		return 1
	}
	return 0
}

func chartVersionParts(v string) ([]int, string) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	pre := ""
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		pre = v[i+1:]
		v = v[:i]
	}
	if v == "" {
		return nil, pre
	}
	var parts []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			n = 0
		}
		parts = append(parts, n)
	}
	return parts, pre
}

func NewestChartVersion(vers []string) string {
	var best string
	for _, v := range vers {
		if v == "" || IsDevelVersion(v) {
			continue
		}
		if best == "" || CompareChartVersion(v, best) > 0 {
			best = v
		}
	}
	return best
}

func ChartNameEquals(ref, name string) bool {
	ref, name = strings.TrimSpace(ref), strings.TrimSpace(name)
	if ref == "" || name == "" {
		return false
	}
	return ref == name || ChartBase(ref) == name
}

func PickChartRef(hits []HelmChart, name, version string) (string, bool) {
	var refs []string
	hasVer := map[string]bool{}
	seen := map[string]bool{}
	for _, h := range hits {
		if !ChartNameEquals(h.Name, name) {
			continue
		}
		if !seen[h.Name] {
			seen[h.Name] = true
			refs = append(refs, h.Name)
		}
		if version != "" && h.Version == version {
			hasVer[h.Name] = true
		}
	}
	if len(refs) == 0 {
		return "", false
	}
	if version != "" {
		for _, r := range refs {
			if hasVer[r] {
				return r, true
			}
		}
	}
	return refs[0], true
}

func IsChartRef(chart string) bool {
	chart = strings.TrimSpace(chart)
	if chart == "" {
		return false
	}
	if strings.HasPrefix(chart, "oci://") {
		return true
	}
	if strings.Contains(chart, "/") || strings.HasPrefix(chart, ".") {
		return true
	}
	return strings.HasSuffix(chart, ".tgz") || strings.HasSuffix(chart, ".tar.gz")
}

func LooksLikeChartRev(chart string) bool {
	chart = strings.TrimSpace(chart)
	if chart == "" || strings.Contains(chart, "/") || strings.HasPrefix(chart, "oci://") || strings.HasPrefix(chart, ".") {
		return false
	}
	_, ver := SplitChartRev(chart)
	return ver != ""
}

func HelmShowValuesArgs(chart, version string) []string {
	args := []string{"show", "values", chart}
	if version != "" {
		args = append(args, "--version", version)
	}
	return args
}

func ChartAt(chart, version string) string {
	if version == "" {
		return chart
	}
	return chart + "@" + version
}

func ValuesSection(old, new map[string]any, added bool) string {
	if added {
		u := Unified("", ValuesYAML(new), 3)
		if u == "" {
			return "# values (user-supplied): none\n"
		}
		return "=== + values (user-supplied) (added)\n" + u
	}
	if u := Unified(ValuesYAML(old), ValuesYAML(new), 3); u != "" {
		return "=== ~ values (user-supplied)\n" + u
	}
	return "# values (user-supplied): unchanged\n"
}

func UpgradeDiff(current HelmRelease, manifest, chart, version string, values map[string]any) string {
	next := current
	next.Revision = current.Revision + 1
	next.Manifest = manifest
	if values != nil {
		next.Config = values
	}
	if chart != "" {
		if version != "" {
			next.Chart = chartName(chart) + "-" + version
		} else {
			next.Chart = chart
		}
	}
	return RevisionDiff(current, next)
}

func chartName(chart string) string {
	if i := strings.LastIndex(chart, "/"); i >= 0 {
		return chart[i+1:]
	}
	return chart
}

func (c Client) HelmOut(bin string, args ...string) (string, error) {
	out, err := shell.Combined(c.Run, bin, args...)
	if err != nil {
		text := strings.TrimSpace(string(out))
		if text == "" {
			text = err.Error()
		}
		return "", fmt.Errorf("%s", text)
	}
	return string(out), nil
}

func (c Client) HelmOutCtx(ctx context.Context, bin string, args ...string) (string, error) {
	res := c.Run.Run(shell.Request{Name: bin, Args: args, Combined: true, Ctx: ctx})
	if res.Err != nil {
		text := strings.TrimSpace(string(res.Stdout) + "\n" + string(res.Stderr))
		if text == "" {
			text = res.Err.Error()
		}
		return "", fmt.Errorf("%s", text)
	}
	return string(res.Stdout), nil
}
