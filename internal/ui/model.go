package ui

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"k2/internal/config"
	"k2/internal/forward"
	"k2/internal/kube"
	"k2/internal/layout"
	"k2/internal/shell"
	"k2/internal/state"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type navItem struct {
	id, icon, title, key string
}

func (n navItem) Title() string { return n.title }

func (n navItem) Description() string { return "" }

func (n navItem) FilterValue() string { return n.title }

type item struct {
	title, desc, id, plain         string
	born                           time.Time
	cells, heads                   []string
	widths                         []int
	natural                        []int
	ageIdx, colorCol, flex, dimCol int
	extra                          map[string]string
	ord                            int
	tones                          map[int]tone
	meters                         map[int]meter
}

type viewState struct {
	podSel   string
	podTitle string

	sortBack     podSort
	podSelBack   string
	podTitleBack string
	sortCol      string
	sortDesc     bool
	parent       string
	parentSel    string
	pick         string
	logCont      string
	logPrev      bool
	logPager     bool
	logMarks     []int
	wrapFlip     bool
	logHold      bool
	logLine      int
	logSub       int
	logPend      string
	logErr       bool
	logNew       int
	logFilter    string
	logRe        *regexp.Regexp
	logHeld      []string
	logHeldMarks []bool

	kpos map[string]kmark

	vback     string
	secret    string
	secretRef string
	secretAlt string
	secretHas bool
	sealed    *sealPreview
	watchOn   bool
	watchBusy bool
	watchKind string
	watchNS   string
	watchName string
	xray      *xrayView
	helmAll   bool
	helm      []kube.HelmRelease
	hist      *helmHist
	hop       *helmOp
	kop       *kindOp
	kindNames []string
	kindSel   int
	kindAt    int
	kindLog   string
	kindNodes map[string]kube.KindNodes
	search    string
	searchAt  int
	nsPrev    string
	ml        *mlogView
	jumpFrom  string
	jumpSel   string
	xrayFrom  string
	xrayKind  string
	xraySel   string

	rbacKind string
	rbacNS   string
	rbacName string
	rbacHead string

	listFrom  string
	homeAt    int
	marks     map[string]bool
	pulseSel  int
	failIDs   []string
	failText  string
	failLabel string
	failSrc   []list.Item
	listed    bool

	termCwd     string
	termRestore bool
}

type kmark struct {
	name string
	idx  int
}

func (i item) Title() string { return i.title }

func (i item) Description() string { return i.desc }

func (i item) FilterValue() string {
	if len(i.cells) > 0 {
		return strings.Join(i.cells, " ")
	}
	if i.plain != "" {
		return i.plain
	}
	return i.title + " " + i.desc
}

type resumedMsg struct {
	forwards []forward.Forward
	note     string
}

type fwdMsg struct {
	f       forward.Forward
	err     error
	retried bool
}

type nsMsg struct {
	ctx, ns string
}

type logsMsg struct {
	id, pod, text string
	err           error
	partial       bool
	stream        bool
	dedupe        bool
	lost          int
}

type logRangeMsg struct {
	pane, path, label string
	err               error
}

type scaleOwnerMsg struct {
	pane, pod, kind, ns, name, replicas string
	err                                 error
}

type viewMsg struct {
	id, text string
	err      error
	what     string
	alt      string
	certs    bool
	secret   bool
}

type rowsMsg struct {
	id, stage, kind, ns, sel, header string
	items                            []list.Item
	err                              error
}

type vimReadyMsg struct {
	pane string
	path string
	err  error
}

type editReadyMsg struct {
	pane, path, orig, kind, name string
	err                          error
}

type lessDoneMsg struct{}

type vimDoneMsg struct{}

type resListMsg struct {
	ctx   string
	names []string
	apis  []kube.APIResource
	fail  kube.Failure
	text  string
}

type yamlMsg struct {
	id, text string
	err      error
}

type kOutMsg struct {
	id     string
	text   string
	code   int
	line   string
	target string
	ctx    string
}

type progressMsg struct {
	id          string
	token       int
	done, total int
	what        string
	line        string
	ch          <-chan tea.Msg
}

type editDoneMsg struct {
	what string
	err  error

	pane  string
	token int

	helmNS, helmName, helmNotes string
	helmChart, helmState        string
	helmFrom, helmTo            int
	status                      string
}

type tickMsg time.Time

type model struct {
	nav                list.Model
	content            list.Model
	portInput          textinput.Model
	stage              string
	kubeconfig         string
	context            string
	namespace          string
	pod                string
	localPort          string
	remotePort         string
	suggestions        []kube.PortSuggestion
	sugIndex           int
	forwards           []forward.Forward
	pfAuto             map[string]*pfAuto
	pfWatch            *pfWatch
	resuming           bool
	logPod             string
	logText            string
	logBusy            bool
	streams            *logStreams
	keep               *shellKeep
	logSince           time.Time
	logAt              int
	logStick           bool
	logID              string
	vis                map[string]*visCache
	mlogStyles         map[color]lipgloss.Style
	mlogPaint          map[string]string
	width              int
	height             int
	boxH               int
	bootProfile        string
	quitting           bool
	status             string
	kind               string
	subject            string
	pulse              kube.Pulse
	pulseHist          []pulseSample
	pulseLog           map[string][]pulseSample
	histBusy           bool
	histAt             time.Time
	histSaveAt         time.Time
	kindHistAt         time.Time
	needFresh          bool
	dback              string
	vs                 viewState
	hist               []viewHist
	histSkip           bool
	histRest           *viewHist
	dlgSeq             int
	lastErr            lastErr
	errLog             []lastErr
	clusterSince       map[string]time.Time
	sel                dragSel
	pace               *dragPace
	skipView           bool
	dlg                *dialog
	pfOn               bool
	pfKind             string
	pfBusy             string
	pfMsg              string
	pfWait             bool
	ed                 *editor
	prefixOn           bool
	copy               *copyState
	shellYank          []string
	prefixTok          int
	repeatOn           bool
	repeatTok          int
	kroot              string
	sealedKey          string
	sealCtl            map[string]string
	kfile              string
	kback              string
	sh                 textinput.Model
	jq                 textinput.Model
	shFmt              int
	shHint             string
	shCycle            []string
	shCycleAt          int
	shHist             []string
	shHistAt           int
	shDraft            string
	jqOn               bool
	panes              []paneSnap
	focus              int
	tabs               []tab
	tab                int
	paintBg            bool
	cmdOn              bool
	cmd                textinput.Model
	cmdHint            string
	cmdBase            string
	names              map[string]*nameEntry
	namesBusy          map[string]bool
	cmdCycle           []string
	cmdCycleAt         int
	resources          []string
	apis               []kube.APIResource
	kindAlts           []string
	resContext         string
	resFail            kube.Failure
	resText            string
	restored           bool
	zoom               bool
	readOnly           bool
	beat               int
	rowBusy            map[string]bool
	cfg                config.Config
	load               load
	ran                runInfo
	loadSeq            int
	spin               spinner.Model
	version            string
	cinfo              map[string]clusterInfo
	gone               map[string]string
	goneSeen           map[string]bool
	cinfoKey           string
	tok                tokenState
	kcp                *kcPane
	themeName          string
	metrics            map[string]podMetrics
	metNoted           map[string]bool
	spinning           bool
	ticker             int
	tickerSeq          int
	tickerAt           time.Time
	twinkle            int
	twinkleSeq         int
	twinkleAt          time.Time
	shimmer            int
	shimmerSeq         int
	shimmerAt          time.Time
	toast              toast
	toastSeq           int
	cfgNote            bool
	notice             string
	favs               []state.Favorite
	cmdFavs            []state.CommandFavorite
	lastCmd            string
	run                shell.Runner
	k                  kube.Client
	launch             launcher
	kindJobs           map[string]*kindJob
	kindUsage          map[string]kube.KindUsage
	kindUsageLog       map[string][]pulseSample
	homeStats          map[string]homeStat
	homeLog            map[string][]pulseSample
	kindCatalog        map[string][]string
	kindPods           map[string]kube.KindPods
	kindNodeImages     []string
	kindUsageBusy      bool
	kindCatalogBusy    bool
	kindPodsBusy       bool
	kindNodeImagesBusy bool
	kindSnap           kindSnap
	kindExtrasAt       time.Time
	kindExtrasForce    bool
	homeStatsForce     bool
	kindLogCancel      context.CancelFunc
	kindProxy          kube.ProxyStatus
	kindProxyOp        string
	kindProxyOpAt      time.Time
	kindToggle         map[string]kindToggleState
	kindProxyUse       map[string]kube.KindProxyUse
	kindProxyUseBusy   bool
	helmRepo           *helmRepoIndex
	mouseIn            mouseLeak
	clicks             clickTrack
	tabClicks          tabClick
}

type Options struct {
	Runner shell.Runner

	Config   *config.Config
	Warnings []string

	Version string

	Notice string

	Profile string

	Fresh bool
}

func New(opts Options) tea.Model { return initialModel(opts) }

type Session struct {
	Kubeconfig, Context, Namespace string
}

func Shutdown(final tea.Model) {
	if g, ok := final.(guarded); ok {
		final = g.inner
	}
	switch v := final.(type) {
	case model:
		v.streams.stopAll()
	case *model:
		v.streams.stopAll()
	}
}

func Finish(final tea.Model) Session {
	var m model
	if g, ok := final.(guarded); ok {

		if g.crash.Crashed() {
			return Session{}
		}
		final = g.inner
	}
	switch v := final.(type) {
	case model:
		m = v
	case *model:
		m = *v
	default:
		return Session{}
	}
	m.save()
	return Session{Kubeconfig: m.kubeconfig, Context: m.context, Namespace: m.namespace}
}

func initialModel(opts Options) model {
	if opts.Runner == nil {
		opts.Runner = shell.Exec{}
	}
	k := kube.New(opts.Runner)
	cfg, warnings := config.Config{}, opts.Warnings
	if opts.Config != nil {
		cfg = *opts.Config
	} else {
		var loaded []string
		cfg, loaded = config.Load()
		warnings = append(warnings, loaded...)
	}

	st := state.Load(cfg.StateDir)
	startKC, startCtx := st.Kubeconfig, st.Context
	if file, envCtx, ok := k.KubeconfigFromEnv(); ok && startKC == "" {
		startKC = file
		if envCtx != "" {
			startCtx = envCtx
		}
	}
	pal := cfg.PaletteNamed(cfg.ThemeFor(startKC, startCtx))
	useTheme(pal)
	if pal.Light && !cfg.UI.PaintBackground(true) {

		warnings = append(warnings, pal.Name+": light theme on a transparent background (ui.background: theme paints it)")
	}
	navItems := []list.Item{
		navItem{id: "kube", icon: "⧉", title: "Kubeconfig", key: cfg.Keys.Kubeconfig.Short()},
		navItem{id: "ctx", icon: "◉", title: "Context", key: cfg.Keys.Context.Short()},
		navItem{id: "proj", icon: "+", title: "Namespace", key: cfg.Keys.Namespace.Short()},
		navItem{id: "kust", icon: "k", title: "Kustomize", key: cfg.Keys.Kustomize.Short()},
		navItem{id: "helm", icon: "⎈", title: "Helm", key: cfg.Keys.Helm.Short()},
		navItem{id: "sh", icon: ">", title: "Kubectl", key: cfg.Keys.Kubectl.Short()},
		navItem{id: "fwds", icon: "=", title: "Forwards", key: cfg.Keys.Forwards.Short()},
		navItem{id: "kind", icon: "◆", title: "Kind", key: cfg.Keys.Kind.Short()},
		navItem{id: "term", icon: "$", title: "Term", key: cfg.Keys.Term.Short()},
	}
	nav := list.New(navItems, list.NewDefaultDelegate(), 20, 8)
	nav.Title = "k2"
	nav.SetShowStatusBar(false)
	nav.SetFilteringEnabled(false)
	nav.SetShowHelp(false)
	nav.SetShowPagination(false)
	nav.KeyMap = listKeyMap(cfg.Keys)

	delegate := contentDelegate(40)
	content := list.New(nil, delegate, 40, 12)
	content.SetShowStatusBar(false)
	content.SetFilteringEnabled(true)
	content.SetShowHelp(false)
	content.SetShowPagination(false)
	content.SetShowTitle(false)
	content.Styles.Title = titleStyle
	content.KeyMap = listKeyMap(cfg.Keys)

	ti := textinput.New()
	ti.Placeholder = "8080:80"
	ti.CharLimit = 32
	ti.Width = 24
	ti.PromptStyle = keyStyle
	ti.TextStyle = itemStyle

	cmd := textinput.New()
	cmd.Placeholder = "pods, secrets, svc…"
	cmd.CharLimit = 200
	cmd.Width = 28
	cmd.Prompt = ": "
	cmd.PromptStyle = keyStyle
	cmd.TextStyle = itemStyle
	cmd.ShowSuggestions = true
	cmd.KeyMap.AcceptSuggestion.SetKeys("right")
	cmd.KeyMap.NextSuggestion.SetEnabled(false)
	cmd.KeyMap.PrevSuggestion.SetEnabled(false)

	sh := textinput.New()
	sh.Placeholder = "get pods"
	sh.CharLimit = 240
	sh.Width = 48
	sh.Prompt = "kubectl "
	sh.PromptStyle = keyStyle
	sh.TextStyle = itemStyle
	jq := textinput.New()
	jq.Placeholder = ".items[].metadata.name"
	jq.CharLimit = 200
	jq.Width = 48
	jq.Prompt = "jq "
	jq.PromptStyle = keyStyle
	jq.TextStyle = itemStyle

	kubeconfig, context := st.Kubeconfig, st.Context
	if file, envCtx, ok := k.KubeconfigFromEnv(); ok && kubeconfig == "" {
		kubeconfig = file
		if envCtx != "" {
			context = envCtx
		}
	}
	status := "pick an action"
	if context != "" {
		status = context
	}
	if len(warnings) > 0 {

		status = warnings[0]
		if len(warnings) > 1 {
			status += fmt.Sprintf("  (+%d more)", len(warnings)-1)
		}
	}
	goneSeen := map[string]bool{}
	if st.Kubeconfig != "" && st.Context != "" {
		goneSeen[infoKey(st.Kubeconfig, st.Context)] = true
	}
	m := model{
		goneSeen:    goneSeen,
		streams:     newLogStreams(),
		keep:        &shellKeep{},
		nav:         nav,
		content:     content,
		portInput:   ti,
		cmd:         cmd,
		sh:          sh,
		jq:          jq,
		stage:       "nav",
		status:      status,
		width:       100,
		height:      28,
		kubeconfig:  kubeconfig,
		context:     context,
		namespace:   st.Namespace,
		kroot:       st.KustomRoot,
		sealedKey:   st.SealedMasterKey,
		sealCtl:     st.SealControllers,
		forwards:    st.Forwards,
		favs:        st.Favorites,
		cmdFavs:     st.CommandFavorites,
		shHist:      state.LoadKubectlHistory(cfg.StateDir),
		resuming:    resumeAny(cfg, st.Forwards),
		logID:       newPaneID(),
		vis:         map[string]*visCache{},
		mlogStyles:  map[color]lipgloss.Style{},
		mlogPaint:   map[string]string{},
		cfg:         cfg,
		cfgNote:     len(warnings) > 0,
		notice:      opts.Notice,
		bootProfile: opts.Profile,
		paintBg:     cfg.UI.PaintBackground(pal.Light),
		themeName:   pal.Name,
		shFmt:       cfg.OutputIndex(),
		run:         opts.Runner,
		k:           k,
	}
	m.spin = newSpinner()
	m.version = opts.Version
	m.panes = []paneSnap{m.snap()}
	m.tabs = []tab{{root: layout.New(m.logID), focus: m.logID}}
	if !opts.Fresh {
		m.restorePanes(st)
	}
	m.helmRepo = newHelmRepoIndex()
	m.loadMetricHist()
	m.hydratePulseHist()
	return m
}

func (m model) Init() tea.Cmd {
	cmds := []tea.Cmd{tick(), readNamespaceCmd(m.k, m.kubeconfig, m.context), m.restoreMouse()}
	if m.notice != "" {
		text := m.notice
		cmds = append(cmds, func() tea.Msg { return noticeMsg{text: text} })
	}
	if m.resuming {
		cmds = append(cmds, resumeForwards(m.k, m.logDir(), m.forwards, func(f forward.Forward) bool {
			return wantsAutoRestart(m.cfg, f)
		}))
	}
	cmds = append(cmds, m.resumeStern()...)
	cmds = append(cmds, m.resumeViews()...)
	return tea.Batch(cmds...)
}

func newPaneID() string {
	paneIDs++
	return strconv.Itoa(paneIDs)
}

var paneIDs int

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

type kScanMsg struct {
	root string
	dirs []string
}
