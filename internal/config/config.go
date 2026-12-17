package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/charmbracelet/lipgloss"

	"k2/internal/theme"
)

var OutputFormats = []string{"default", "wide", "yaml", "json", "name"}

type PortForward struct {
	AutoRestart bool

	RestartBackoff int

	MaxRestarts int

	HealthEvery int
}

const MaxBackoff = 30

type Logs struct {
	Tail     int
	MaxLines int

	MultiMaxLines int

	MultiEvery int

	MultiMaxPods int

	MultiAllContainers bool
}

type Helm struct {
	Binary string
	Charts map[string]Chart
}

type Kind struct {
	Binary        string
	RegistryProxy RegistryProxy
}

type RegistryProxy struct {
	Image      string
	Container  string
	CacheDir   string
	Registries []string
}

func DefaultRegistryProxy() RegistryProxy {
	return RegistryProxy{
		Image:      "rpardini/docker-registry-proxy:0.8.0",
		Container:  "k2-registry-proxy",
		CacheDir:   filepath.Join(DefaultDir(), "kind-cache"),
		Registries: []string{"docker.io", "registry.k8s.io", "gcr.io", "quay.io", "ghcr.io"},
	}
}

var SealScopes = []string{"strict", "namespace-wide", "cluster-wide"}

type Pulse struct {
	History time.Duration
}

type Editor struct {
	Command    string
	OpenFolder string
}

type SealControllerRef struct {
	Namespace string
	Name      string
}

type SealedSecrets struct {
	Cert                string
	Certs               map[string]string
	ControllerNamespace string
	ControllerName      string
	Controllers         map[string]SealControllerRef
	Scope               string
}

type Favorite struct {
	Name       string
	Kubeconfig string
	Context    string
	Namespace  string
	View       string
}

type CommandFavorite struct {
	Name    string
	Command string
}

type UI struct {
	Logo               string
	LogoTitleColor     string
	LogoTwinkle        bool
	SidebarWidth       int
	SidebarNarrowWidth int
	SidebarPosition    string
	RefreshEvery       int
	WatchEvery         int
	ForwardDockRows    int
	Animations         bool
	Toasts             bool
	ToastSeconds       int
	Tabbar             string

	EditorInline bool

	ActiveBorder string

	Borders string

	DimInactive bool

	ContextStrips bool

	ContextStripShimmer bool

	ClusterInfo bool

	PodMetrics   bool
	MetricsEvery int

	MetricsBars              bool
	MetricsWarn, MetricsCrit int

	TokenBar             bool
	TokenWarn, TokenCrit int

	KubeconfigPane bool
	KubeconfigLive bool
	KubeconfigTTL  int

	Clipboard string

	Wrap bool

	CopyModeHint bool

	ForwardScroll bool

	ShellKeep     bool
	ShellKeepMax  int
	ShellBareZoom bool

	LogHighlight bool

	LogBackClearsFilter bool

	LogsSlash string

	ErrorTTL time.Duration

	Background string

	BackgroundSet bool
}

var BorderStyles = []string{"normal", "thick", "double"}

var FrameStyles = []string{"rounded", "square"}

var ClipboardModes = []string{"auto", "wl-copy", "xclip", "xsel", "osc52"}

var LogoTitleColors = []string{"green", "accent", "context"}

var LogoStyles = []string{"wordmark", "mountain"}

var TabbarModes = []string{"auto", "always", "never"}

var SidebarPositions = []string{"left", "right", "top", "bottom"}

var BackgroundModes = []string{"transparent", "theme"}

func (u UI) PaintBackground(light bool) bool {
	if u.Background == "theme" {
		return true
	}
	return light && !u.BackgroundSet
}

var LogsSlashModes = []string{"filter", "search"}

var ShellSelectModes = []string{"primary", "clipboard", "both", "off"}

type Mouse struct {
	FocusOnClick bool
	ShellSelect  string
}

type Config struct {
	Theme         string
	MaxPanes      int
	StateDir      string
	KubectlOutput string
	Prod          []string
	Aliases       map[string]string

	ContextThemes []ContextTheme
	Logs          Logs
	Helm          Helm
	Kind          Kind
	Pulse         Pulse
	Editor        Editor
	SealedSecrets SealedSecrets
	Favorites     []Favorite
	CommandFavs   []CommandFavorite
	PortForward   PortForward
	UI            UI
	Mouse         Mouse
	Keys          Keys
	Custom        theme.Palette
}

func Default() Config {
	return Config{
		Theme:         "matrix-reloaded",
		MaxPanes:      8,
		StateDir:      DefaultDir(),
		KubectlOutput: "default",
		Aliases:       map[string]string{},
		Logs:          Logs{Tail: 80, MaxLines: 400, MultiMaxLines: 5000, MultiEvery: 2, MultiMaxPods: 20, MultiAllContainers: true},
		Helm:          Helm{Binary: "helm"},
		Kind:          Kind{Binary: "kind", RegistryProxy: DefaultRegistryProxy()},
		Pulse:         Pulse{History: 2 * time.Hour},
		Editor:        Editor{Command: "vi", OpenFolder: "code"},
		SealedSecrets: SealedSecrets{Scope: "cluster-wide"},
		PortForward:   PortForward{AutoRestart: false, RestartBackoff: 1, MaxRestarts: 10, HealthEvery: 5},
		UI:            UI{Logo: "wordmark", LogoTitleColor: "context", LogoTwinkle: true, SidebarWidth: 28, SidebarNarrowWidth: 22, SidebarPosition: "bottom", RefreshEvery: 3, WatchEvery: 2, ForwardDockRows: 12, Animations: true, Toasts: true, ToastSeconds: 3, Tabbar: "auto", EditorInline: true, ActiveBorder: "thick", Borders: "square", Background: "transparent", ClusterInfo: true, PodMetrics: true, MetricsEvery: 15, MetricsBars: true, MetricsWarn: 70, MetricsCrit: 90, TokenBar: true, TokenWarn: 25, TokenCrit: 10, KubeconfigPane: true, KubeconfigLive: true, KubeconfigTTL: 60, Clipboard: "auto", Wrap: false, CopyModeHint: true, ForwardScroll: true, ShellKeep: true, ShellKeepMax: 6, LogHighlight: true, LogBackClearsFilter: true, LogsSlash: "filter", ContextStrips: true, ContextStripShimmer: true, ErrorTTL: 24 * time.Hour},
		Mouse:         Mouse{FocusOnClick: true, ShellSelect: "clipboard"},
		Keys:          DefaultKeys(),
	}
}

func (c Config) PaletteNamed(name string) theme.Palette {
	if name == "custom" && c.Custom.Name == "custom" {
		return c.Custom
	}
	if p, ok := theme.Lookup(name); ok {
		return p
	}
	return theme.Nord()
}

func (c Config) OutputIndex() int {
	for i, f := range OutputFormats {
		if f == c.KubectlOutput {
			return i
		}
	}
	return 0
}

func (c Config) IsProd(ctx string) bool {
	for _, p := range c.Prod {
		if ProdMatch(p, ctx) {
			return true
		}
	}
	return false
}

func ProdMatch(pattern, ctx string) bool {
	if pattern == "" || ctx == "" {
		return false
	}
	if expr, ok := strings.CutPrefix(pattern, "re:"); ok {
		hit, err := regexp.MatchString(expr, ctx)
		return err == nil && expr != "" && hit
	}
	if !strings.ContainsAny(pattern, "*?") {
		return pattern == ctx
	}
	return Glob(pattern, ctx)
}

func Load() (Config, []string) {
	b, err := os.ReadFile(Path())
	if err != nil {
		b, err = os.ReadFile(legacyPath())
	}
	if err != nil {
		return Default(), nil
	}
	return Parse(b)
}

func LoadFile(path string) (Config, []string) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Default(), nil
		}
		return Default(), []string{"config: " + err.Error()}
	}
	return Parse(b)
}

func Parse(data []byte) (Config, []string) {
	cfg := Default()
	p := parser{}
	var colorsSeen bool
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		p.warn("%s", strings.TrimPrefix(err.Error(), "yaml: "))
		return cfg, p.warnings
	}
	if len(root.Content) == 0 {
		return cfg, nil
	}
	doc := root.Content[0]
	if doc.Kind != yaml.MappingNode {
		p.warn("top level must be a mapping of settings")
		return cfg, p.warnings
	}
	for i := 0; i+1 < len(doc.Content); i += 2 {
		key, val := doc.Content[i].Value, doc.Content[i+1]
		switch key {
		case "theme":
			if s, ok := p.str(key, val); ok {
				name := strings.ToLower(s)
				if name == "custom" {
					cfg.Theme = name
				} else if _, found := theme.Lookup(name); found {
					cfg.Theme = name
				} else {
					p.warn("theme: unknown theme %q (using %s; have %s)", s, cfg.Theme, themeList())
				}
			}
		case "colors":
			colorsSeen = p.colors(val, &cfg.Custom)
		case "max_panes":
			p.intIn(key, val, 1, 8, &cfg.MaxPanes)
		case "state_dir":
			if s, ok := p.str(key, val); ok {
				if s == "" {
					p.warn("state_dir: empty (using %s)", cfg.StateDir)
				} else {
					cfg.StateDir = ExpandHome(s)
				}
			}
		case "kubectl_output":
			if s, ok := p.str(key, val); ok {
				if contains(OutputFormats, s) {
					cfg.KubectlOutput = s
				} else {
					p.warn("kubectl_output: %q is not one of %s (using %s)", s, strings.Join(OutputFormats, ", "), cfg.KubectlOutput)
				}
			}
		case "prod":
			cfg.Prod = p.prodList(val)
		case "aliases":
			p.aliases(val, cfg.Aliases)
		case "logs":
			p.logs(val, &cfg.Logs)
		case "helm":
			p.helm(val, &cfg.Helm)
		case "kind":
			p.kind(val, &cfg.Kind)
		case "pulse":
			p.pulse(val, &cfg.Pulse)
		case "editor":
			p.editor(val, &cfg.Editor)
		case "sealed_secrets":
			p.sealedSecrets(val, &cfg.SealedSecrets)
		case "favorites":
			cfg.Favorites = p.favorites(val)
		case "favorite_commands":
			cfg.CommandFavs = p.commandFavorites(val)
		case "portforward":
			p.portForward(val, &cfg.PortForward)
		case "ui":
			p.uiSection(val, &cfg.UI, &cfg.ContextThemes)
		case "mouse":
			p.mouse(val, &cfg.Mouse)
		case "keys":
			p.keys(val, &cfg.Keys)
		case "profiles":
			p.warn("profiles: files in the profiles directory, not in the config (ignored)")
		default:
			p.warn("unknown setting %q (ignored)", key)
		}
	}
	p.finishCustom(&cfg, colorsSeen)
	return cfg, p.warnings
}

type parser struct{ warnings []string }

func (p *parser) warn(format string, args ...any) {
	p.warnings = append(p.warnings, "config: "+fmt.Sprintf(format, args...))
}

func (p *parser) str(key string, n *yaml.Node) (string, bool) {
	if n.Kind != yaml.ScalarNode {
		p.warn("%s: expected a single value (line %d, using default)", key, n.Line)
		return "", false
	}
	return strings.TrimSpace(n.Value), true
}

func (p *parser) intIn(key string, n *yaml.Node, lo, hi int, dst *int) {
	var v int
	if n.Kind != yaml.ScalarNode || n.Decode(&v) != nil {
		p.warn("%s: %q is not a whole number (using %d)", key, n.Value, *dst)
		return
	}
	if v < lo || v > hi {
		p.warn("%s: %d is out of range %d..%d (using %d)", key, v, lo, hi, *dst)
		return
	}
	*dst = v
}

func (p *parser) strList(key string, n *yaml.Node) []string {
	switch n.Kind {
	case yaml.ScalarNode:
		if s := strings.TrimSpace(n.Value); s != "" {
			return []string{s}
		}
		return nil
	case yaml.SequenceNode:
		var out []string
		for _, it := range n.Content {
			if it.Kind != yaml.ScalarNode || strings.TrimSpace(it.Value) == "" {
				p.warn("%s: skipped an entry that is not a plain name (line %d)", key, it.Line)
				continue
			}
			out = append(out, strings.TrimSpace(it.Value))
		}
		return out
	default:
		p.warn("%s: expected a list of names (line %d, ignored)", key, n.Line)
		return nil
	}
}

func (p *parser) prodList(n *yaml.Node) []string {
	var out []string
	for _, s := range p.strList("prod", n) {
		if expr, ok := strings.CutPrefix(s, "re:"); ok {
			if strings.TrimSpace(expr) == "" {
				p.warn("prod: %q has no expression after re: (ignored)", s)
				continue
			}
			if _, err := regexp.Compile(expr); err != nil {
				p.warn("prod: %q is not a valid regex: %v (ignored)", s, err)
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

func (p *parser) logs(n *yaml.Node, l *Logs) {
	if n.Kind != yaml.MappingNode {
		p.warn("logs: expected a mapping (line %d, using defaults)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		switch k {
		case "tail":
			p.intIn("logs."+k, v, 1, 100000, &l.Tail)
		case "max_lines":
			p.intIn("logs."+k, v, 1, 100000, &l.MaxLines)
		case "multi_max_lines":
			p.intIn("logs."+k, v, 100, 200000, &l.MultiMaxLines)
		case "multi_every":
			p.intIn("logs."+k, v, 1, 60, &l.MultiEvery)
		case "multi_max_pods":
			p.intIn("logs."+k, v, 1, 200, &l.MultiMaxPods)
		case "multi_all_containers":
			p.boolean("logs."+k, v, &l.MultiAllContainers)
		default:
			p.warn("logs: unknown setting %q (have max_lines, multi_all_containers, multi_every, multi_max_lines, multi_max_pods, tail)", k)
		}
	}
}

func (p *parser) helm(n *yaml.Node, h *Helm) {
	if n.Kind != yaml.MappingNode {
		p.warn("helm: expected a mapping (line %d, using defaults)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		switch k {
		case "binary":
			if v.Tag == "!!null" {
				h.Binary = ""
			} else if s, ok := p.str("helm."+k, v); ok {
				h.Binary = s
			}
		case "charts":
			h.Charts = p.helmCharts(v)
		default:
			p.warn("helm: unknown setting %q (have binary, charts)", k)
		}
	}
}

func (p *parser) kind(n *yaml.Node, k *Kind) {
	if n.Kind != yaml.MappingNode {
		p.warn("kind: expected a mapping (line %d, using defaults)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, v := n.Content[i].Value, n.Content[i+1]
		switch key {
		case "binary":
			if v.Tag == "!!null" {
				k.Binary = ""
			} else if s, ok := p.str("kind."+key, v); ok {
				k.Binary = s
			}
		case "registry_proxy":
			p.registryProxy(v, &k.RegistryProxy)
		default:
			p.warn("kind: unknown setting %q (have binary, registry_proxy)", key)
		}
	}
}

func (p *parser) registryProxy(n *yaml.Node, r *RegistryProxy) {
	if n.Kind != yaml.MappingNode {
		p.warn("kind.registry_proxy: expected a mapping (line %d, using defaults)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, v := n.Content[i].Value, n.Content[i+1]
		name := "kind.registry_proxy." + key
		switch key {
		case "image", "container", "cache_dir":
			s, ok := p.str(name, v)
			if !ok {
				continue
			}
			if s == "" {
				p.warn("%s: empty (using default)", name)
				continue
			}
			switch key {
			case "image":
				r.Image = s
			case "container":
				if strings.ContainsAny(s, " /:") {
					p.warn("%s: %q is not a valid container name (using %s)", name, s, r.Container)
					continue
				}
				r.Container = s
			case "cache_dir":
				r.CacheDir = ExpandHome(s)
			}
		case "registries":
			if v.Tag == "!!null" {
				r.Registries = nil
				continue
			}
			var out []string
			for _, s := range p.strList(name, v) {
				if strings.ContainsAny(s, " /") {
					p.warn("%s: %q is not a registry host (ignored)", name, s)
					continue
				}
				out = append(out, s)
			}
			r.Registries = out
		default:
			p.warn("kind.registry_proxy: unknown setting %q (have cache_dir, container, image, registries)", key)
		}
	}
}

func (p *parser) helmCharts(n *yaml.Node) map[string]Chart {
	if n.Tag == "!!null" || (n.Kind == yaml.ScalarNode && strings.TrimSpace(n.Value) == "") {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		p.warn("helm.charts: expected a mapping of chart names (line %d, ignored)", n.Line)
		return nil
	}
	out := map[string]Chart{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		name := strings.TrimSpace(n.Content[i].Value)
		if name == "" {
			p.warn("helm.charts: skipped an entry with an empty name (line %d)", n.Content[i].Line)
			continue
		}
		ch, ok := p.helmChart("helm.charts."+name, n.Content[i+1])
		if !ok {
			continue
		}
		ch.Name = name
		out[name] = ch
	}
	return out
}

func (p *parser) helmChart(path string, n *yaml.Node) (Chart, bool) {
	if n.Kind != yaml.MappingNode {
		p.warn("%s: expected a mapping (line %d, ignored)", path, n.Line)
		return Chart{}, false
	}
	var ch Chart
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		switch k {
		case "chart":
			if s, ok := p.str(path+"."+k, v); ok {
				ch.Chart = s
			}
		case "repo":
			if s, ok := p.str(path+"."+k, v); ok {
				ch.Repo = s
			}
		case "repo_name":
			if s, ok := p.str(path+"."+k, v); ok {
				ch.RepoName = s
			}
		case "release":
			if s, ok := p.str(path+"."+k, v); ok {
				ch.Release = s
			}
		case "namespace":
			if s, ok := p.str(path+"."+k, v); ok {
				ch.Namespace = s
			}
		case "version":
			if s, ok := p.str(path+"."+k, v); ok {
				ch.Version = s
			}
		case "master_key_path":
			if s, ok := p.str(path+"."+k, v); ok {
				ch.MasterKeyPath = s
			}
		case "create_namespace":
			var on bool
			before := len(p.warnings)
			p.boolean(path+"."+k, v, &on)
			if len(p.warnings) == before {
				ch.CreateNamespace = boolPtr(on)
			}
		case "values":
			var vals map[string]any
			if v.Kind != yaml.MappingNode {
				p.warn("%s.values: expected a mapping (line %d, ignored)", path, v.Line)
				continue
			}
			if err := v.Decode(&vals); err != nil {
				p.warn("%s.values: %s", path, err)
				continue
			}
			ch.Values = vals
		case "steps":
			ch.Steps = p.helmChartSteps(path+".steps", v)
		default:
			p.warn("%s: unknown setting %q (have chart, repo, repo_name, release, namespace, version, master_key_path, create_namespace, values, steps)", path, k)
		}
	}
	return ch, true
}

func (p *parser) helmChartSteps(path string, n *yaml.Node) []Chart {
	if n.Kind != yaml.SequenceNode {
		p.warn("%s: expected a list (line %d, ignored)", path, n.Line)
		return nil
	}
	var out []Chart
	for i, it := range n.Content {
		ch, ok := p.helmChart(fmt.Sprintf("%s[%d]", path, i), it)
		if !ok {
			continue
		}
		out = append(out, ch)
	}
	return out
}

func (p *parser) pulse(n *yaml.Node, pu *Pulse) {
	if n.Kind != yaml.MappingNode {
		p.warn("pulse: expected a mapping (line %d, using defaults)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		switch k {
		case "history":
			p.duration("pulse.history", v, &pu.History)
		default:
			p.warn("pulse: unknown setting %q (have history)", k)
		}
	}
}

func (p *parser) duration(key string, n *yaml.Node, dst *time.Duration) {
	s, ok := p.str(key, n)
	if !ok {
		return
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		p.warn("%s: %q is not a duration such as 2h or 90m (using %s)", key, s, dst)
		return
	}
	if d < time.Minute || d > 24*time.Hour {
		p.warn("%s: %s is out of range 1m..24h (using %s)", key, d, dst)
		return
	}
	*dst = d
}

func (p *parser) errorTTL(n *yaml.Node, dst *time.Duration) {
	s, ok := p.str("ui.error_ttl", n)
	if !ok {
		return
	}
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "0" || s == "off" || s == "false" || s == "no" {
		*dst = 0
		return
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		p.warn("ui.error_ttl: %q is not a duration such as 24h or 0 (using %s)", n.Value, *dst)
		return
	}
	if d < 0 || d > 168*time.Hour {
		p.warn("ui.error_ttl: %s is out of range 0..168h (using %s)", d, *dst)
		return
	}
	*dst = d
}

func (p *parser) editor(n *yaml.Node, e *Editor) {
	if n.Kind != yaml.MappingNode {
		p.warn("editor: expected a mapping (line %d, using defaults)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		switch k {
		case "command":
			if s, ok := p.str("editor."+k, v); ok {
				if s == "" {
					p.warn("editor.command: empty (using %s)", e.Command)
				} else {
					e.Command = s
				}
			}
		case "open_folder":
			if s, ok := p.str("editor."+k, v); ok {
				if s == "" {
					p.warn("editor.open_folder: empty (using %s)", e.OpenFolder)
				} else {
					e.OpenFolder = s
				}
			}
		default:
			p.warn("editor: unknown setting %q (have command, open_folder)", k)
		}
	}
}

func (p *parser) sealedSecrets(n *yaml.Node, s *SealedSecrets) {
	if n.Tag == "!!null" {
		return
	}
	if n.Kind != yaml.MappingNode {
		p.warn("sealed_secrets: expected a mapping (line %d, using defaults)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		switch k {
		case "certs":
			s.Certs = p.contextMap("sealed_secrets.certs", v, true)
			continue
		case "controllers":
			s.Controllers = p.sealControllers(v)
			continue
		}
		str, ok := p.str("sealed_secrets."+k, v)
		if !ok {
			continue
		}
		switch k {
		case "cert":
			s.Cert = ExpandHome(str)
		case "controller_namespace":
			s.ControllerNamespace = str
		case "controller_name":
			s.ControllerName = str
		case "scope":
			if !slices.Contains(SealScopes, str) {
				p.warn("sealed_secrets.scope: %q is not one of %s (using %s)", str, strings.Join(SealScopes, ", "), s.Scope)
				continue
			}
			s.Scope = str
		default:
			p.warn("sealed_secrets: unknown setting %q (have cert, certs, controller_namespace, controller_name, controllers, scope)", k)
		}
	}
}

func (p *parser) contextMap(where string, n *yaml.Node, home bool) map[string]string {
	if n.Tag == "!!null" {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		p.warn("%s: expected a mapping of context to value (line %d, ignored)", where, n.Line)
		return nil
	}
	out := map[string]string{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		str, ok := p.str(where+"."+k, v)
		if !ok {
			continue
		}
		if str == "" {
			p.warn("%s.%s: empty (ignored)", where, k)
			continue
		}
		if home {
			str = ExpandHome(str)
		}
		out[k] = str
	}
	return out
}

func (p *parser) sealControllers(n *yaml.Node) map[string]SealControllerRef {
	out := map[string]SealControllerRef{}
	for ctx, ref := range p.contextMap("sealed_secrets.controllers", n, false) {
		ns, name, _ := strings.Cut(ref, "/")
		ns, name = strings.TrimSpace(ns), strings.TrimSpace(name)
		if ns == "" {
			p.warn("sealed_secrets.controllers.%s: %q is not a namespace or namespace/service (ignored)", ctx, ref)
			continue
		}
		out[ctx] = SealControllerRef{Namespace: ns, Name: name}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s SealedSecrets) CertFor(context string) string {
	if c, ok := s.Certs[context]; ok {
		return c
	}
	return s.Cert
}

func (s SealedSecrets) ControllerFor(context string) SealControllerRef {
	if c, ok := s.Controllers[context]; ok {
		return c
	}
	return SealControllerRef{Namespace: s.ControllerNamespace, Name: s.ControllerName}
}

func (p *parser) favorites(n *yaml.Node) []Favorite {
	if n.Tag == "!!null" || (n.Kind == yaml.ScalarNode && strings.TrimSpace(n.Value) == "") {
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		p.warn("favorites: expected a list like `- {context: kind-dev, namespace: shop}` (line %d, ignored)", n.Line)
		return nil
	}
	var out []Favorite
	for _, it := range n.Content {
		if it.Kind != yaml.MappingNode {
			p.warn("favorites: skipped an entry that is not a mapping (line %d)", it.Line)
			continue
		}
		var f Favorite
		ok := true
		for i := 0; i+1 < len(it.Content); i += 2 {
			k, v := it.Content[i].Value, it.Content[i+1]
			s, good := p.str("favorites."+k, v)
			if !good {
				ok = false
				break
			}
			switch k {
			case "name":
				f.Name = s
			case "kubeconfig":
				f.Kubeconfig = ExpandHome(s)
			case "context":
				f.Context = s
			case "namespace":
				f.Namespace = s
			case "view":
				f.View = strings.TrimPrefix(s, ":")
			default:
				p.warn("favorites: unknown field %q (line %d; have context, kubeconfig, name, namespace, view)", k, v.Line)
			}
		}
		if !ok {
			continue
		}
		if f.Context == "" {
			p.warn("favorites: an entry without context was skipped (line %d)", it.Line)
			continue
		}
		out = append(out, f)
	}
	return out
}

func (p *parser) commandFavorites(n *yaml.Node) []CommandFavorite {
	if n.Tag == "!!null" || (n.Kind == yaml.ScalarNode && strings.TrimSpace(n.Value) == "") {
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		p.warn("favorite_commands: expected a list like `- {name: app logs, command: \"logs app=web -c main\"}` (line %d, ignored)", n.Line)
		return nil
	}
	var out []CommandFavorite
	for _, it := range n.Content {
		if it.Kind == yaml.ScalarNode {
			if s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(it.Value), ":")); s != "" {
				out = append(out, CommandFavorite{Command: s})
			}
			continue
		}
		if it.Kind != yaml.MappingNode {
			p.warn("favorite_commands: skipped an entry that is neither a command nor a mapping (line %d)", it.Line)
			continue
		}
		var f CommandFavorite
		ok := true
		for i := 0; i+1 < len(it.Content); i += 2 {
			k, v := it.Content[i].Value, it.Content[i+1]
			s, good := p.str("favorite_commands."+k, v)
			if !good {
				ok = false
				break
			}
			switch k {
			case "name":
				f.Name = strings.TrimSpace(s)
			case "command":
				f.Command = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), ":"))
			default:
				p.warn("favorite_commands: unknown field %q (line %d; have name, command)", k, v.Line)
			}
		}
		if !ok {
			continue
		}
		if f.Command == "" {
			p.warn("favorite_commands: an entry without command was skipped (line %d)", it.Line)
			continue
		}
		out = append(out, f)
	}
	return out
}

func (p *parser) portForward(n *yaml.Node, pf *PortForward) {
	if n.Kind != yaml.MappingNode {
		p.warn("portforward: expected a mapping (line %d, using defaults)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		switch k {
		case "auto_restart":
			p.boolean("portforward."+k, v, &pf.AutoRestart)
		case "restart_backoff":
			p.intIn("portforward."+k, v, 1, MaxBackoff, &pf.RestartBackoff)
		case "max_restarts":
			p.intIn("portforward."+k, v, 0, 1000, &pf.MaxRestarts)
		case "health_every":
			p.intIn("portforward."+k, v, 0, 300, &pf.HealthEvery)
		default:
			p.warn("portforward: unknown setting %q (have auto_restart, health_every, max_restarts, restart_backoff)", k)
		}
	}
}

func (p *parser) uiSection(n *yaml.Node, ui *UI, themes *[]ContextTheme) {
	ints := map[string]*int{
		"sidebar_width":        &ui.SidebarWidth,
		"sidebar_narrow_width": &ui.SidebarNarrowWidth,
		"refresh_every":        &ui.RefreshEvery,
		"watch_every":          &ui.WatchEvery,
		"forward_dock_rows":    &ui.ForwardDockRows,
	}
	bools := map[string]*bool{"animations": &ui.Animations, "toasts": &ui.Toasts, "editor_inline": &ui.EditorInline, "dim_inactive": &ui.DimInactive, "context_strips": &ui.ContextStrips, "context_strip_shimmer": &ui.ContextStripShimmer, "cluster_info": &ui.ClusterInfo, "pod_metrics": &ui.PodMetrics, "wrap": &ui.Wrap, "metrics_bars": &ui.MetricsBars, "copy_mode_hint": &ui.CopyModeHint, "token_bar": &ui.TokenBar, "kubeconfig_pane": &ui.KubeconfigPane, "kubeconfig_live": &ui.KubeconfigLive, "forward_scroll": &ui.ForwardScroll, "logo_twinkle": &ui.LogoTwinkle, "shell_keep": &ui.ShellKeep, "shell_bare_zoom": &ui.ShellBareZoom, "log_highlight": &ui.LogHighlight, "log_back_clears_filter": &ui.LogBackClearsFilter}
	def := ui.MetricsWarn
	defCrit := ui.MetricsCrit
	defer func() {
		if ui.MetricsWarn >= ui.MetricsCrit {
			p.warn("ui.metrics_warn (%d) must be below ui.metrics_crit (%d) (using %d and %d)", ui.MetricsWarn, ui.MetricsCrit, def, defCrit)
			ui.MetricsWarn, ui.MetricsCrit = def, defCrit
		}
	}()

	tokWarn, tokCrit := ui.TokenWarn, ui.TokenCrit
	defer func() {
		if ui.TokenCrit >= ui.TokenWarn {
			p.warn("ui.token_crit (%d) must be below ui.token_warn (%d) (using %d and %d)", ui.TokenCrit, ui.TokenWarn, tokCrit, tokWarn)
			ui.TokenWarn, ui.TokenCrit = tokWarn, tokCrit
		}
	}()
	if n.Kind != yaml.MappingNode {
		p.warn("ui: expected a mapping (line %d, using defaults)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		switch {
		case k == "logo":
			if s, ok := p.str("ui."+k, v); ok {
				if s = strings.ToLower(s); contains(LogoStyles, s) {
					ui.Logo = s
				} else {
					p.warn("ui.logo: %q is not one of %s (using %s)", v.Value, strings.Join(LogoStyles, ", "), ui.Logo)
				}
			}
		case k == "logo_title_color":
			if s, ok := p.str("ui."+k, v); ok {
				if s = strings.ToLower(s); contains(LogoTitleColors, s) {
					ui.LogoTitleColor = s
				} else {
					p.warn("ui.logo_title_color: %q is not one of %s (using %s)", v.Value, strings.Join(LogoTitleColors, ", "), ui.LogoTitleColor)
				}
			}
		case k == "tabbar":
			if s, ok := p.str("ui."+k, v); ok {
				if s = strings.ToLower(s); contains(TabbarModes, s) {
					ui.Tabbar = s
				} else {
					p.warn("ui.tabbar: %q is not one of %s (using %s)", v.Value, strings.Join(TabbarModes, ", "), ui.Tabbar)
				}
			}
		case k == "sidebar_position":
			if s, ok := p.str("ui."+k, v); ok {
				if s = strings.ToLower(s); contains(SidebarPositions, s) {
					ui.SidebarPosition = s
				} else {
					p.warn("ui.sidebar_position: %q is not one of %s (using %s)", v.Value, strings.Join(SidebarPositions, ", "), ui.SidebarPosition)
				}
			}
		case k == "active_border":
			if s, ok := p.str("ui."+k, v); ok {
				if s = strings.ToLower(s); contains(BorderStyles, s) {
					ui.ActiveBorder = s
				} else {
					p.warn("ui.active_border: %q is not one of %s (using %s)", v.Value, strings.Join(BorderStyles, ", "), ui.ActiveBorder)
				}
			}
		case k == "borders":
			if s, ok := p.str("ui."+k, v); ok {
				if s = strings.ToLower(s); contains(FrameStyles, s) {
					ui.Borders = s
				} else {
					p.warn("ui.borders: %q is not one of %s (using %s)", v.Value, strings.Join(FrameStyles, ", "), ui.Borders)
				}
			}
		case k == "logs_slash":
			if s, ok := p.str("ui."+k, v); ok {
				if s = strings.ToLower(s); contains(LogsSlashModes, s) {
					ui.LogsSlash = s
				} else {
					p.warn("ui.logs_slash: %q is not one of %s (using %s)", v.Value, strings.Join(LogsSlashModes, ", "), ui.LogsSlash)
				}
			}
		case k == "clipboard":
			if s, ok := p.str("ui."+k, v); ok {
				if s = strings.ToLower(s); contains(ClipboardModes, s) {
					ui.Clipboard = s
				} else {
					p.warn("ui.clipboard: %q is not one of %s (using %s)", v.Value, strings.Join(ClipboardModes, ", "), ui.Clipboard)
				}
			}
		case k == "background":
			if s, ok := p.str("ui."+k, v); ok {
				if s = strings.ToLower(s); contains(BackgroundModes, s) {
					ui.Background, ui.BackgroundSet = s, true
				} else {
					p.warn("ui.background: %q is not one of %s (using %s)", v.Value, strings.Join(BackgroundModes, ", "), ui.Background)
				}
			}
		case k == "shell_keep_max":
			p.intIn("ui."+k, v, 1, 32, &ui.ShellKeepMax)
		case k == "toast_seconds":
			p.intIn("ui."+k, v, 1, 30, &ui.ToastSeconds)
		case k == "metrics_every":
			p.intIn("ui."+k, v, 5, 600, &ui.MetricsEvery)
		case k == "metrics_warn":
			p.intIn("ui."+k, v, 1, 99, &ui.MetricsWarn)
		case k == "metrics_crit":
			p.intIn("ui."+k, v, 1, 99, &ui.MetricsCrit)
		case k == "context_themes":
			p.contextThemes(v, themes)
		case k == "kubeconfig_ttl":
			p.intIn("ui."+k, v, 5, 3600, &ui.KubeconfigTTL)
		case k == "error_ttl":
			p.errorTTL(v, &ui.ErrorTTL)
		case k == "token_warn":
			p.intIn("ui."+k, v, 1, 99, &ui.TokenWarn)
		case k == "token_crit":
			p.intIn("ui."+k, v, 1, 99, &ui.TokenCrit)
		case ints[k] != nil:
			p.intIn("ui."+k, v, 1, 200, ints[k])
		case bools[k] != nil:
			p.boolean("ui."+k, v, bools[k])
		default:
			names := append(sortedKeys(ints), "active_border", "animations", "background", "borders", "clipboard", "cluster_info", "context_strip_shimmer", "context_strips", "context_themes", "copy_mode_hint", "dim_inactive", "editor_inline", "error_ttl", "kubeconfig_live", "kubeconfig_pane", "kubeconfig_ttl", "logo", "logo_title_color", "logo_twinkle", "metrics_bars", "metrics_crit", "metrics_every", "metrics_warn", "pod_metrics", "sidebar_position", "tabbar", "toast_seconds", "toasts", "token_bar", "token_crit", "token_warn", "wrap", "forward_scroll", "shell_keep", "shell_keep_max", "shell_bare_zoom", "log_highlight", "log_back_clears_filter", "logs_slash")
			sort.Strings(names)
			p.warn("ui: unknown setting %q (have %s)", k, strings.Join(names, ", "))
		}
	}
}

func themeList() string {
	return strings.Join(append(theme.Names(), "custom"), ", ")
}

func (p *parser) colors(n *yaml.Node, dst *theme.Palette) bool {
	if n.Kind != yaml.MappingNode {
		p.warn("colors: expected a mapping (line %d)", n.Line)
		return false
	}
	fields := map[string]*lipgloss.Color{
		"bg": &dst.Bg, "muted": &dst.Muted, "text": &dst.Text,
		"accent": &dst.Accent, "accent2": &dst.Accent2, "accent3": &dst.Accent3,
		"danger": &dst.Danger, "ok": &dst.OK, "warn": &dst.Warn, "bright": &dst.Bright,
		"sel_bg": &dst.SelBg, "sel_fg": &dst.SelFg,
	}
	saw := false
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		if k == "light" {
			p.boolean("colors.light", v, &dst.Light)
			saw = true
			continue
		}
		f, ok := fields[k]
		if !ok {
			p.warn("colors: unknown field %q (have bg, muted, text, accent, accent2, accent3, danger, ok, warn, bright, sel_bg, sel_fg, light)", k)
			continue
		}
		s, ok := p.str("colors."+k, v)
		if !ok {
			continue
		}
		if len(s) != 7 || s[0] != '#' || !hexColor(s[1:]) {
			p.warn("colors.%s: %q is not a #rrggbb color", k, s)
			continue
		}
		*f = lipgloss.Color(strings.ToLower(s))
		saw = true
	}
	return saw
}

func hexColor(s string) bool {
	if len(s) != 6 {
		return false
	}
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

func (p *parser) finishCustom(cfg *Config, colorsSeen bool) {
	if cfg.Theme != "custom" {
		if colorsSeen {
			p.warn("colors: ignored unless theme is custom")
		}
		cfg.Custom = theme.Palette{}
		return
	}
	missing := missingColors(cfg.Custom)
	if len(missing) > 0 {
		p.warn("colors: custom theme needs %s (using nord)", strings.Join(missing, ", "))
		cfg.Theme = "nord"
		cfg.Custom = theme.Palette{}
		return
	}
	cfg.Custom.Name = "custom"
}

func missingColors(p theme.Palette) []string {
	need := []struct {
		name string
		c    lipgloss.Color
	}{
		{"bg", p.Bg}, {"muted", p.Muted}, {"text", p.Text},
		{"accent", p.Accent}, {"accent2", p.Accent2}, {"accent3", p.Accent3},
		{"danger", p.Danger}, {"ok", p.OK}, {"warn", p.Warn}, {"bright", p.Bright},
	}
	var missing []string
	for _, n := range need {
		if n.c == "" {
			missing = append(missing, n.name)
		}
	}
	return missing
}

func (p *parser) mouse(n *yaml.Node, m *Mouse) {
	if n.Kind != yaml.MappingNode {
		p.warn("mouse: expected a mapping (line %d, using defaults)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		switch k {
		case "focus_on_click":
			p.boolean("mouse."+k, v, &m.FocusOnClick)
		case "shell_select":
			if s, ok := p.str("mouse."+k, v); ok {
				if s = strings.ToLower(s); contains(ShellSelectModes, s) {
					m.ShellSelect = s
				} else {
					p.warn("mouse.shell_select: %q is not one of %s (using %s)", v.Value, strings.Join(ShellSelectModes, ", "), m.ShellSelect)
				}
			}
		default:
			p.warn("mouse: unknown setting %q (have focus_on_click, shell_select)", k)
		}
	}
}

func (p *parser) boolean(key string, n *yaml.Node, dst *bool) {
	if n.Kind == yaml.ScalarNode {
		switch strings.ToLower(strings.TrimSpace(n.Value)) {
		case "true", "yes", "on":
			*dst = true
			return
		case "false", "no", "off":
			*dst = false
			return
		}
	}
	p.warn("%s: %q is not true or false (using %t)", key, n.Value, *dst)
}

func (p *parser) aliases(n *yaml.Node, dst map[string]string) {
	if n.Kind != yaml.MappingNode {
		p.warn("aliases: expected a mapping like `deploy: deployments` (line %d, ignored)", n.Line)
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := strings.ToLower(strings.TrimSpace(n.Content[i].Value))
		v := n.Content[i+1]
		if k == "" || v.Kind != yaml.ScalarNode || strings.TrimSpace(v.Value) == "" {
			p.warn("aliases: %q needs a resource name (line %d, ignored)", k, v.Line)
			continue
		}
		dst[k] = strings.ToLower(strings.TrimSpace(v.Value))
	}
}

func (p *parser) prefixTimeout(n *yaml.Node, dst *time.Duration) {
	*dst = DefaultPrefixTimeout
	s, ok := p.str("keys.prefix_timeout", n)
	if !ok {
		return
	}
	s = strings.TrimSpace(s)
	d, err := time.ParseDuration(s)
	if ms, e := strconv.Atoi(s); e == nil {
		d, err = time.Duration(ms)*time.Millisecond, nil
	}
	if err != nil {
		p.warn("keys.prefix_timeout: %q is not a duration such as 1s or 800ms (using %s)", s, DefaultPrefixTimeout)
		return
	}
	if d < 200*time.Millisecond || d > 10*time.Second {
		p.warn("keys.prefix_timeout: %s is out of range 200ms..10s (using %s)", d, DefaultPrefixTimeout)
		return
	}
	*dst = d
}

func (p *parser) keys(n *yaml.Node, k *Keys) {
	if n.Kind != yaml.MappingNode {
		p.warn("keys: expected a mapping like `delete: ctrl+d` (line %d, using defaults)", n.Line)
		return
	}
	fields := map[string]keyField{}
	for _, f := range keyFields {
		fields[f.name] = f
	}
	var changed []string
	defer func() { resolveConflicts(k, changed, p.warn) }()
	for i := 0; i+1 < len(n.Content); i += 2 {
		name, v := n.Content[i].Value, n.Content[i+1]
		if name == "prefix_timeout" {
			p.prefixTimeout(v, &k.PrefixTimeout)
			continue
		}
		if alias, ok := keyAliases[name]; ok {
			name = alias
		}
		f, ok := fields[name]
		if !ok {
			p.warn("keys: unknown action %q (ignored)", name)
			continue
		}
		dst := f.ptr(k)
		var raw []*yaml.Node
		switch v.Kind {
		case yaml.ScalarNode:
			raw = []*yaml.Node{v}
		case yaml.SequenceNode:
			raw = v.Content
		}

		if v.Kind == yaml.SequenceNode && len(raw) == 0 && optionalKeys[name] {
			*dst = nil
			continue
		}
		var b Binding
		bad := len(raw) == 0
		for _, r := range raw {
			if r.Kind != yaml.ScalarNode {
				bad = true
				break
			}
			val := r.Value
			direct := false
			if rest, ok := cutDirect(val); ok {
				if !PrefixedKeys[name] {
					p.warn("keys.%s: %q: only pane and tab keys take \"direct\" (using %s)", name, val, strings.Join(*dst, ", "))
					bad = false
					b = nil
					break
				}
				val, direct = rest, true
			}
			key, err := ParseKey(val)
			if err == nil && name == "prefix" {
				if why := ValidPrefix(key); why != "" {
					err = fmt.Errorf("%s cannot be the prefix: %s", key, why)
				}
			}
			if err != nil {
				p.warn("keys.%s: %v (using %s)", name, err, strings.Join(*dst, ", "))
				bad = false
				b = nil
				break
			}
			if direct || legacyDirect(name, key) {
				key = DirectMark + key
			}
			b = append(b, key)
		}
		if bad {
			p.warn("keys.%s: expected a key or a list of keys (line %d, using %s)", name, v.Line, strings.Join(*dst, ", "))
			continue
		}
		if b != nil {
			*dst = b
			changed = append(changed, name)
		}
	}
}

func cutDirect(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if len(t) > len(DirectMark) && strings.EqualFold(t[:len(DirectMark)], DirectMark) {
		return strings.TrimSpace(t[len(DirectMark):]), true
	}
	return s, false
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]*int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type SealCertChoice struct {
	Context string
	Path    string
}

func (s SealedSecrets) CertChoices() []SealCertChoice {
	var out []SealCertChoice
	ctxs := make([]string, 0, len(s.Certs))
	for c := range s.Certs {
		ctxs = append(ctxs, c)
	}
	sort.Strings(ctxs)
	for _, c := range ctxs {
		out = append(out, SealCertChoice{Context: c, Path: s.Certs[c]})
	}
	if s.Cert != "" {
		out = append(out, SealCertChoice{Path: s.Cert})
	}
	return out
}
