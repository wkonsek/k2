package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeClipTool(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wl-copy")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDaemonizingCopyToolNeverBlocksLaterCopies(t *testing.T) {
	out := filepath.Join(t.TempDir(), "clip")
	tool := fakeClipTool(t, "cat > '"+out+"'\n( sleep 5 ) &\nexit 0\n")
	for i, text := range []string{"one", "two", "three", "four", "five"} {
		start := time.Now()
		if err := runClipTool(tool, nil, text); err != nil {
			t.Fatalf("copy %d: %v", i+1, err)
		}
		if took := time.Since(start); took > time.Second {
			t.Fatalf("copy %d waited %s for the background server", i+1, took)
		}
		if got, _ := os.ReadFile(out); string(got) != text {
			t.Fatalf("copy %d stored %q", i+1, got)
		}
	}
}

func TestHungCopyToolTimesOutAndNextCopyWorks(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the clipboard timeout")
	}
	hung := fakeClipTool(t, "sleep 30\n")
	start := time.Now()
	err := runClipTool(hung, nil, "x")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err %v", err)
	}
	if took := time.Since(start); took > clipTimeout+2*time.Second {
		t.Fatalf("timeout took %s", took)
	}
	out := filepath.Join(t.TempDir(), "clip")
	ok := fakeClipTool(t, "cat > '"+out+"'\n")
	if err := runClipTool(ok, nil, "after"); err != nil {
		t.Fatalf("copy after a hang: %v", err)
	}
	if got, _ := os.ReadFile(out); string(got) != "after" {
		t.Fatalf("stored %q", got)
	}
}
