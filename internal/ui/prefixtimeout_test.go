package ui

import (
	"testing"
	"time"
)

func TestPrefixWaitsOneSecondByDefault(t *testing.T) {
	m := actionModel(t, actionCluster())
	if d := m.prefixWait(); d != time.Second {
		t.Fatalf("default wait %s", d)
	}
	m.cfg.Keys.PrefixTimeout = 0
	if d := m.prefixWait(); d != time.Second {
		t.Fatalf("zero wait %s", d)
	}
}

func TestPrefixTimeoutFromConfig(t *testing.T) {
	m := actionModel(t, actionCluster())
	m.cfg.Keys.PrefixTimeout = 250 * time.Millisecond
	next, cmd := m.startPrefix()
	m = next.(model)
	start := time.Now()
	msg, ok := cmd().(prefixTimeoutMsg)
	took := time.Since(start)
	if !ok || msg.tok != m.prefixTok {
		t.Fatalf("msg %#v", msg)
	}
	if took < 200*time.Millisecond || took > 900*time.Millisecond {
		t.Fatalf("waited %s, want about 250ms", took)
	}
	if m = m.endPrefix(msg); m.prefixOn {
		t.Fatal("prefix still on after the timeout")
	}
}
