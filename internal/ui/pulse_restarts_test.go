package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"k2/internal/kube"
)

func TestNamespaceRestartTileMatchesAllScope(t *testing.T) {
	now := time.Date(2026, 12, 5, 4, 0, 0, 0, time.UTC)
	recent := now.Add(-55 * time.Minute).Format(time.RFC3339)
	pods, err := kube.ParseObjects([]byte(fmt.Sprintf(`{"items":[
{"kind":"Pod","metadata":{"name":"connect","namespace":"cluster1"},"status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":1,"lastState":{"terminated":{"finishedAt":"%s"}}}]}},
{"kind":"Pod","metadata":{"name":"ok","namespace":"cluster1"},"status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":0}]}},
{"kind":"Pod","metadata":{"name":"noisy","namespace":"cluster1"},"status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":0}]}}
]}`, recent)))
	if err != nil {
		t.Fatal(err)
	}
	events, err := kube.ParseObjects([]byte(fmt.Sprintf(`{"items":[
{"kind":"Event","metadata":{"name":"e1","namespace":"cluster1"},"reason":"BackOff","count":12,"lastTimestamp":"%[1]s","involvedObject":{"kind":"Pod","namespace":"cluster1","name":"connect"}},
{"kind":"Event","metadata":{"name":"e2","namespace":"cluster1"},"reason":"Unhealthy","count":5,"lastTimestamp":"%[1]s","involvedObject":{"kind":"Pod","namespace":"cluster1","name":"noisy"}},
{"kind":"Event","metadata":{"name":"e3","namespace":"cluster1"},"reason":"Killing","count":2,"lastTimestamp":"%[1]s","involvedObject":{"kind":"Pod","namespace":"cluster1","name":"ok"}}
]}`, now.Add(-time.Minute).Format(time.RFC3339))))
	if err != nil {
		t.Fatal(err)
	}
	cluster := kube.BuildClusterPulse(kube.ClusterPulseIn{Pods: pods, Events: events, AllPods: false, Now: now})
	if cluster.RestartsHour != 1 || strings.Join(cluster.RestartNames, ",") != "cluster1/connect" {
		t.Fatalf("cluster pulse %d %v", cluster.RestartsHour, cluster.RestartNames)
	}

	cur := shopPulse()
	cur.Cluster = cluster
	m := pulseShotModel(t, cur, "cluster1", now)
	var rst kube.PulseTile
	for i := 0; i < 3; i++ {
		m.applyPulse(pulseMsg{pane: m.logID, refresh: true, ns: "cluster1", pulse: cur, at: now})
		for _, tle := range m.pulseTiles() {
			if tle.ID == "restarts" {
				rst = tle
			}
		}
		if rst.Main != 1 || rst.Main != len(rst.Names) || strings.Join(rst.Names, ",") != "cluster1/connect" {
			t.Fatalf("refresh %d tile %+v", i, rst)
		}
	}

	selectPulseTile(t, &m, "restarts")
	next, _ := m.openPulseTile()
	nm, ok := next.(model)
	if !ok {
		t.Fatalf("model %T", next)
	}
	if !slices.Equal(nm.vs.failIDs, rst.Names) || len(nm.vs.failIDs) != rst.Main {
		t.Fatalf("failIDs %v tile %+v", nm.vs.failIDs, rst)
	}
	all := namedItems([]string{"cluster1/connect", "cluster1/ok", "cluster1/noisy", "cluster1/extra"}, []int{1, 0, 0, 0})
	nm.showRows(openedMsg{stage: nm.stage, kind: nm.kind, items: all, header: "NAME"})
	got := itemIDs(nm.content.Items())
	if !sameIDs(got, []string{"cluster1/connect"}) {
		t.Fatalf("drill-down %v", got)
	}
}
