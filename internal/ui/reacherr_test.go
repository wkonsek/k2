package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k2/internal/config"
	"k2/internal/kube"
	"k2/internal/shell"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

const kubectlRefused = `E1206 04:48:05.123456   12345 memcache.go:381] "Couldn't get current server API group list" err="Get \"https://127.0.0.1:35275/api?timeout=32s\": dial tcp 127.0.0.1:35275: connect: connection refused"
The connection to the server 127.0.0.1:35275 was refused - did you specify the right host or port?`

func refusedVersionFake() *shell.Fake {
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		args := strings.Join(r.Args, " ")
		if strings.HasPrefix(args, "version -o json") || strings.Contains(args, "get --raw /version") {
			res := shell.Fail(1, "")
			res.Stdout = []byte(`{"clientVersion": {"gitVersion": "v1.31.2"}}`)
			res.Stderr = []byte("The connection to the server 127.0.0.1:35275 was refused - did you specify the right host or port?")
			return res
		}
		return shell.Fail(1, "The connection to the server 127.0.0.1:35275 was refused")
	}}
}

func TestUnreachableRecordsErrorImmediately(t *testing.T) {
	m := newTestModel(t, testEnv(t), refusedVersionFake())
	m.kubeconfig, m.context, m.namespace = "/home/box/.kube/kind-ec2", "kind-ec2", ""
	m = resize(t, m, 140, 40)
	m = tickOnce(t, m)
	if m.homeCardTone() != toneErr {
		t.Fatalf("home tone %v, want red", m.homeCardTone())
	}
	ci := m.cinfo[infoKey(m.kubeconfig, m.context)]
	if !ci.done || ci.v.Reachable || ci.v.Reason != "connection refused" {
		t.Fatalf("cluster info %+v", ci.v)
	}
	vis := m.visibleErrs()
	if len(vis) != 1 || vis[0].ctx != "kind-ec2" || vis[0].text != "connection refused" {
		t.Fatalf("errors %+v", vis)
	}
	if n := errorTileMain(m); n != 1 {
		t.Fatalf("errors tile %d", n)
	}
	plain := ansi.Strip(m.View())
	if !strings.Contains(plain, "connection refused") {
		t.Fatalf("home missing reason:\n%s", plain)
	}
	if !strings.Contains(m.homeErrorsHint(), "connection refused") {
		t.Fatalf("hint %q", m.homeErrorsHint())
	}

	m.noteErrAt("kind-ec2", kubectlRefused)
	if vis = m.visibleErrs(); len(vis) != 1 || vis[0].text != "connection refused" {
		t.Fatalf("kubectl duplicate: %+v", vis)
	}

	m.applyClusterInfo(clusterInfoMsg{key: infoKey(m.kubeconfig, m.context), v: kube.Versions{Client: "v1.31.2", Reachable: false, Reason: "connection refused"}})
	if vis = m.visibleErrs(); len(vis) != 1 {
		t.Fatalf("poll duplicate: %+v", vis)
	}

	m.noteClusterSince(m.kubeconfig, m.context, now().Add(time.Hour))
	if vis = m.visibleErrs(); len(vis) != 1 || vis[0].text != "connection refused" {
		t.Fatalf("cluster-birth wiped the live unreachable error: %+v", vis)
	}

	m = tickOnce(t, m)
	if vis = m.visibleErrs(); len(vis) != 1 {
		t.Fatalf("after retry: %+v", vis)
	}
}

func TestUnauthorizedRecordsErrorImmediately(t *testing.T) {
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		if len(r.Args) > 0 && r.Args[0] == "version" {
			res := shell.Fail(1, "")
			res.Stdout = []byte(`{"clientVersion": {"gitVersion": "v1.31.2"}}`)
			res.Stderr = []byte("error: You must be logged in to the server (Unauthorized)")
			return res
		}
		return shell.Fail(1, "Error from server (Forbidden): forbidden")
	}}
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context = "/kc", "dev"
	m = tickOnce(t, m)
	vis := m.visibleErrs()
	if len(vis) != 1 || vis[0].text != "must be logged in" {
		t.Fatalf("errors %+v", vis)
	}
	m.noteErrAt("dev", "error: You must be logged in to the server (Unauthorized)")
	if vis = m.visibleErrs(); len(vis) != 1 {
		t.Fatalf("auth duplicate: %+v", vis)
	}
}

func TestUnreachableHomeShot(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	cfg := testEnv(t)
	cfg.UI.ErrorTTL = 0
	kc := filepath.Join(os.Getenv("HOME"), ".kube", "kind-ec2")
	if err := os.MkdirAll(filepath.Dir(kc), 0o755); err != nil {
		t.Fatal(err)
	}
	m := newTestModel(t, cfg, refusedVersionFake())
	m.kubeconfig, m.context, m.namespace = kc, "kind-ec2", ""
	m.version = "dev"
	m = resize(t, m, 140, 52)
	m = tickOnce(t, m)
	if config.HomePath(kc) != "~/.kube/kind-ec2" {
		t.Fatalf("home path %q", config.HomePath(kc))
	}
	plain := ansi.Strip(m.View())
	if m.homeCardTone() != toneErr || !strings.Contains(plain, "connection refused") || errorTileMain(m) != 1 {
		t.Fatalf("shot:\n%s", plain)
	}
	if !strings.Contains(plain, "kind-ec2") || !strings.Contains(plain, "all namespaces") {
		t.Fatalf("scope missing:\n%s", plain)
	}
	writeKindShot(t, "k2-unreachable-home.ansi", m)
}

func TestErrorsLogFillsWideTerminal(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	m := newTestModel(t, testEnv(t), refusedVersionFake())
	m.kubeconfig, m.context = "/home/box/.kube/kind-ec2", "kind-ec2"
	m.noteErrAt("kind-ec2", kubectlRefused)
	if len(m.errLog) == 1 {
		m.errLog[0].at = now().Add(-2*time.Minute - 58*time.Second)
		m.lastErr = m.errLog[0]
	}
	next, _ := m.openErrLog(false)
	m = next.(model)
	m = resize(t, m, 200, 40)
	if m.stage != "view" {
		t.Fatalf("stage %s", m.stage)
	}
	plain := ansi.Strip(m.View())
	if !strings.Contains(plain, "── 1/1 · kind-ec2") || !strings.Contains(plain, "memcache.go:381") {
		t.Fatalf("log missing body:\n%s", plain)
	}
	rowsWidth(t, m.View(), 200)
	w, bh := m.paneBox(m.logID)
	inner := max(w-4, 1)
	m.boxH = max(bh-2, 1)
	body := ansi.Strip(m.rightBody(inner))
	for i, ln := range strings.Split(body, "\n") {
		if got := ansi.StringWidth(ln); got != inner {
			t.Fatalf("body line %d width %d, want %d: %q", i, got, inner, ln)
		}
	}
	writeKindShot(t, "k2-errors-log.ansi", m)
}
