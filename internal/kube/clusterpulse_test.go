package kube

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"k2/internal/shell"
)

func mustItems(t *testing.T, items string) []Object {
	t.Helper()
	objs, err := ParseObjects([]byte(`{"items":[` + items + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	return objs
}

func TestBuildClusterPulse(t *testing.T) {
	now := time.Date(2026, 12, 3, 22, 40, 0, 0, time.UTC)
	born := now.Add(-13 * 24 * time.Hour)
	nodes := mustItems(t, fmt.Sprintf(`
{"kind":"Node","metadata":{"name":"n1","creationTimestamp":"%s"},"status":{"allocatable":{"cpu":"4","memory":"8Gi"},"conditions":[{"type":"Ready","status":"True"}]}},
{"kind":"Node","metadata":{"name":"n2","creationTimestamp":"%s"},"status":{"allocatable":{"cpu":"4","memory":"8Gi"},"conditions":[{"type":"Ready","status":"True"},{"type":"MemoryPressure","status":"True"}]}},
{"kind":"Node","metadata":{"name":"n3","creationTimestamp":"%s"},"status":{"allocatable":{"cpu":"2","memory":"4Gi"},"conditions":[{"type":"Ready","status":"False"}]}}
`, born.Format(time.RFC3339), now.Add(-2*time.Hour).Format(time.RFC3339), now.Add(-time.Hour).Format(time.RFC3339)))
	ns := mustItems(t, fmt.Sprintf(`
{"kind":"Namespace","metadata":{"name":"kube-system","creationTimestamp":"%s"},"status":{"phase":"Active"}},
{"kind":"Namespace","metadata":{"name":"shop","creationTimestamp":"%s"},"status":{"phase":"Active"}}
`, born.Add(-time.Hour).Format(time.RFC3339), now.Add(-24*time.Hour).Format(time.RFC3339)))
	pods := mustItems(t, fmt.Sprintf(`
{"kind":"Pod","metadata":{"name":"web-2","namespace":"shop"},"spec":{"containers":[{"name":"a","resources":{"requests":{"cpu":"2","memory":"2Gi"}}}]},"status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":4,"lastState":{"terminated":{"finishedAt":"%s"}}}]}},
{"kind":"Pod","metadata":{"name":"db","namespace":"shop"},"spec":{"containers":[{"name":"a","resources":{"requests":{"cpu":"500m","memory":"1Gi"}}}]},"status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":0}]}}
`, now.Add(-20*time.Minute).Format(time.RFC3339)))
	events := mustItems(t, fmt.Sprintf(`
{"kind":"Event","metadata":{"name":"e1","namespace":"shop"},"reason":"BackOff","count":3,"lastTimestamp":"%s","involvedObject":{"kind":"Pod","namespace":"shop","name":"web-2"}},
{"kind":"Event","metadata":{"name":"e2","namespace":"shop"},"reason":"FailedScheduling","count":2,"lastTimestamp":"%s","involvedObject":{"kind":"Pod","namespace":"shop","name":"new"}},
{"kind":"Event","metadata":{"name":"old","namespace":"shop"},"reason":"BackOff","count":9,"lastTimestamp":"%s","involvedObject":{"kind":"Pod","namespace":"shop","name":"old"}}
`, now.Add(-10*time.Minute).Format(time.RFC3339), now.Add(-5*time.Minute).Format(time.RFC3339), now.Add(-3*time.Hour).Format(time.RFC3339)))
	pvcs := mustItems(t, `
{"kind":"PersistentVolumeClaim","metadata":{"name":"data","namespace":"shop"},"status":{"phase":"Pending"}},
{"kind":"PersistentVolumeClaim","metadata":{"name":"ok","namespace":"shop"},"status":{"phase":"Bound"}}
`)
	_, soonPEM := makeCert(t, certOpts{cn: "api", notBefore: now.Add(-time.Hour), notAfter: now.Add(10 * 24 * time.Hour)})
	_, laterPEM := makeCert(t, certOpts{cn: "long", notBefore: now.Add(-time.Hour), notAfter: now.Add(90 * 24 * time.Hour)})
	tls := mustItems(t, fmt.Sprintf(`
{"kind":"Secret","metadata":{"name":"api-tls","namespace":"shop"},"type":"kubernetes.io/tls","data":{"tls.crt":%s}},
{"kind":"Secret","metadata":{"name":"long","namespace":"shop"},"type":"kubernetes.io/tls","data":{"tls.crt":%s}}
`, jsonString(t, soonPEM), jsonString(t, laterPEM)))
	ops := mustItems(t, `
{"kind":"ClusterOperator","metadata":{"name":"authentication"},"status":{"conditions":[{"type":"Degraded","status":"True"},{"type":"Available","status":"True"}]}},
{"kind":"ClusterOperator","metadata":{"name":"dns"},"status":{"conditions":[{"type":"Degraded","status":"False"},{"type":"Progressing","status":"False"},{"type":"Available","status":"True"}]}}
`)
	p := BuildClusterPulse(ClusterPulseIn{
		Version:    "v1.29.3",
		Readyz:     Readyz{OK: true, Known: true},
		Nodes:      nodes,
		Namespaces: ns,
		Pods:       pods,
		PVCs:       pvcs,
		TLS:        tls,
		Operators:  ops,
		Events:     events,
		NodeUsage:  map[string]Usage{"n1": {CPU: "1", Mem: "2Gi"}, "n2": {CPU: "800m", Mem: "3Gi"}},
		AllPods:    true,
		Now:        now,
	})
	if !p.Fetched || p.Version != "v1.29.3" || p.Nodes != 3 || p.NodeReady != 2 || p.NodeNotReady != 1 || p.NodePressure != 1 {
		t.Fatalf("nodes %+v", p)
	}
	if p.Since.IsZero() || !p.Since.Equal(born.Add(-time.Hour).UTC()) && !p.Since.Equal(born.Add(-time.Hour)) {
		if p.Since.UTC() != born.Add(-time.Hour).UTC() {
			t.Fatalf("uptime %s want kube-system %s", p.Since, born.Add(-time.Hour))
		}
	}
	if !p.Readyz || !p.ReadyzKnown {
		t.Fatalf("readyz %+v", p)
	}
	if !p.ReqKnown || p.CPUReq != 2500 || p.MemReq != 3*(1024*1024*1024) {
		t.Fatalf("requests cpu=%v mem=%v", p.CPUReq, p.MemReq)
	}
	if !p.UsageKnown || p.CPUUsed != 1800 || p.MemUsed != 5*(1024*1024*1024) {
		t.Fatalf("usage cpu=%v mem=%v", p.CPUUsed, p.MemUsed)
	}
	if !p.AllocKnown || p.CPUAlloc != 10000 || p.CPUOver || p.MemOver {
		t.Fatalf("alloc cpu=%v over cpu=%v mem=%v", p.CPUAlloc, p.CPUOver, p.MemOver)
	}
	if p.WarnHour != 5 || p.WarnTop != "BackOff" || strings.Join(p.WarnNames, ",") != "shop/e1,shop/e2" {
		t.Fatalf("events hour=%d top=%s names=%v", p.WarnHour, p.WarnTop, p.WarnNames)
	}
	if p.RestartsHour != 1 || p.RestartWorst != "shop/web-2" || strings.Join(p.RestartNames, ",") != "shop/web-2" {
		t.Fatalf("restarts %d %s %v", p.RestartsHour, p.RestartWorst, p.RestartNames)
	}
	if !p.PVCKnown || p.PVCPending != 1 || p.PVCLost != 0 {
		t.Fatalf("pvc %+v", p)
	}
	if !p.TLSKnown || p.TLSExpiring != 1 || len(p.TLSNames) != 1 || p.TLSNames[0] != "shop/api-tls" || p.TLSCaption != "10d shop/api-tls" {
		t.Fatalf("tls %+v", p)
	}
	if !p.Operators || !p.OpKnown || p.OpDegraded != 1 || p.OpProgressing != 0 || len(p.OpNames) != 1 || p.OpNames[0] != "authentication" {
		t.Fatalf("operators %+v", p)
	}

	got := map[string]PulseTile{}
	for _, tle := range p.Tiles() {
		got[tle.ID] = tle
	}
	if got["version"].Text != "v1.29.3" || got["version"].Unknown {
		t.Fatalf("version tile %+v", got["version"])
	}
	if got["age"].Text != AgeAt(p.Since, now) || got["age"].Unknown {
		t.Fatalf("age tile %+v", got["age"])
	}
	if got["nodes"].Main != 2 || got["nodes"].Fail != 2 || !got["nodes"].Alert || !strings.Contains(got["nodes"].Caption, "pressure") {
		t.Fatalf("nodes tile %+v", got["nodes"])
	}
	if got["cpu"].Unknown || got["ram"].Unknown || got["cpu"].Main <= 0 {
		t.Fatalf("usage tiles cpu=%+v ram=%+v", got["cpu"], got["ram"])
	}
	if got["events"].Main != 5 || got["events"].Caption != "BackOff" || !got["events"].Alert || strings.Join(got["events"].Names, ",") != "shop/e1,shop/e2" {
		t.Fatalf("events tile %+v", got["events"])
	}
	if got["restarts"].Main != 1 || got["restarts"].Caption != "shop/web-2" || strings.Join(got["restarts"].Names, ",") != "shop/web-2" || got["restarts"].Needle != "" {
		t.Fatalf("restarts tile %+v", got["restarts"])
	}
	if got["events"].Label != "warnings 1h" || got["restarts"].Label != "restarts 1h" || got["pvcissues"].Label != "pvc issues" {
		t.Fatalf("labels events=%q restarts=%q pvc=%q", got["events"].Label, got["restarts"].Label, got["pvcissues"].Label)
	}
	tlsTile := got["tls"]
	if tlsTile.Label != "tls expiry < 30d" || tlsTile.Main != 1 || tlsTile.Fail != 0 || !tlsTile.Alert || tlsTile.Caption != "10d shop/api-tls" {
		t.Fatalf("tls tile %+v", tlsTile)
	}
	if got["pvcissues"].Main != 1 || got["api"].Text != "healthy" {
		t.Fatalf("issue tiles %+v", got)
	}
	if got["operators"].Main != 1 || got["operators"].Caption != "authentication" {
		t.Fatalf("operators tile %+v", got["operators"])
	}
}

func TestClusterTilesDegrade(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	p := BuildClusterPulse(ClusterPulseIn{
		Readyz: Readyz{},
		TLSErr: fmt.Errorf("Error from server (Forbidden): secrets is forbidden"),
		OpErr:  fmt.Errorf(`the server doesn't have a resource type "clusteroperators"`),
		Now:    now,
	})
	if p.TLSKnown || p.Operators || p.NodesKnown || p.ReadyzKnown {
		t.Fatalf("known flags %+v", p)
	}
	ids := map[string]PulseTile{}
	for _, tle := range p.Tiles() {
		ids[tle.ID] = tle
	}
	for _, id := range []string{"version", "nodes", "cpu", "ram", "events", "restarts", "pvcissues", "tls", "api"} {
		tle, ok := ids[id]
		if !ok {
			t.Fatalf("missing %s", id)
		}
		want := "-"
		if id == "api" {
			want = "unknown"
		}
		if !tle.Unknown || tle.Text != want {
			t.Fatalf("%s should be unknown: %+v", id, tle)
		}
	}
	if _, ok := ids["age"]; ok {
		t.Fatalf("age tile should hide when the cluster age is unknown")
	}
	if _, ok := ids["operators"]; ok {
		t.Fatalf("operators should hide when the API is missing")
	}

	p = BuildClusterPulse(ClusterPulseIn{
		OpErr:  fmt.Errorf("Error from server (Forbidden): clusteroperators is forbidden"),
		TLS:    []Object{},
		Events: []Object{},
		PVCs:   []Object{},
		Now:    now,
	})
	if !p.Operators || p.OpKnown || !p.TLSKnown || p.TLSExpiring != 0 || !p.WarnKnown || p.WarnHour != 0 {
		t.Fatalf("forbidden operators / empty lists %+v", p)
	}
	ids = map[string]PulseTile{}
	for _, tle := range p.Tiles() {
		ids[tle.ID] = tle
	}
	if !ids["operators"].Unknown || ids["operators"].Text != "-" {
		t.Fatalf("forbidden operators %+v", ids["operators"])
	}
	if ids["tls"].Unknown || ids["tls"].Main != 0 || ids["events"].Unknown || ids["events"].Main != 0 {
		t.Fatalf("empty known tiles tls=%+v ev=%+v", ids["tls"], ids["events"])
	}
}

func TestClusterTilesVersionWithoutAge(t *testing.T) {
	p := BuildClusterPulse(ClusterPulseIn{
		Version: "v1.29.3",
		Readyz:  Readyz{OK: true, Known: true},
		Now:     time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC),
	})
	ids := map[string]PulseTile{}
	for _, tle := range p.Tiles() {
		ids[tle.ID] = tle
	}
	if ids["version"].Text != "v1.29.3" || ids["version"].Unknown {
		t.Fatalf("version %+v", ids["version"])
	}
	if _, ok := ids["age"]; ok {
		t.Fatalf("age should hide when kube-system age is unknown: %+v", ids["age"])
	}
	if ids["api"].Text != "healthy" {
		t.Fatalf("api %+v", ids["api"])
	}
}

func TestClusterPulseReadyzAndRestartsFromEvents(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	events := mustItems(t, fmt.Sprintf(`
{"kind":"Event","metadata":{"name":"e1","namespace":"shop"},"reason":"BackOff","count":2,"lastTimestamp":"%s","involvedObject":{"kind":"Pod","namespace":"shop","name":"web"}},
{"kind":"Event","metadata":{"name":"e2","namespace":"shop"},"reason":"Killing","count":1,"lastTimestamp":"%s","involvedObject":{"kind":"Pod","namespace":"shop","name":"db"}}
`, now.Add(-time.Minute).Format(time.RFC3339), now.Add(-2*time.Minute).Format(time.RFC3339)))
	p := BuildClusterPulse(ClusterPulseIn{
		Readyz:  Readyz{OK: false, Known: true, Detail: "[+]ping ok\n[-]etcd failed"},
		Events:  events,
		AllPods: false,
		Now:     now,
	})
	if p.RestartsHour != 3 || p.RestartWorst != "shop/web" {
		t.Fatalf("event restarts %d %s", p.RestartsHour, p.RestartWorst)
	}
	api := PulseTile{}
	for _, tle := range p.Tiles() {
		if tle.ID == "api" {
			api = tle
		}
	}
	if api.Text != "unhealthy" || !api.Alert {
		t.Fatalf("api down %+v", api)
	}
}

func TestPulseHealth(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		line := strings.Join(r.Args, " ")
		switch {
		case strings.Contains(line, "get --raw /version"):
			return shell.OK(`{"gitVersion":"v1.29.3"}`)
		case strings.Contains(line, "get --raw /readyz"):
			return shell.OK("ok")
		case strings.HasPrefix(line, "get secrets") && strings.Contains(line, "type=kubernetes.io/tls"):
			return shell.OK(`{"items":[]}`)
		case strings.HasPrefix(line, "get clusteroperators"):
			return shell.Fail(1, `the server doesn't have a resource type "clusteroperators"`)
		case strings.HasPrefix(line, "top nodes"):
			return shell.OK("n1 100m 2% 1Gi 10%\n")
		default:
			return shell.Fail(1, "unexpected "+line)
		}
	}}
	p := New(f).PulseHealth("/kc", "dev", "", nil, []Object{}, nil, nil, now)
	if p.Version != "v1.29.3" || !p.Readyz || !p.ReadyzKnown || !p.TLSKnown || p.Operators || !p.UsageKnown || p.CPUUsed != 100 {
		t.Fatalf("health %+v", p)
	}
}

func TestPulseHealthForbidden(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		line := strings.Join(r.Args, " ")
		switch {
		case strings.Contains(line, "get --raw /version"):
			return shell.Fail(1, "Error from server (Forbidden): access denied")
		case strings.Contains(line, "get --raw /readyz"):
			res := shell.Fail(1, "")
			res.Stderr = []byte("Error from server (Forbidden): /readyz is forbidden")
			return res
		case strings.HasPrefix(line, "get secrets"):
			return shell.Fail(1, "Error from server (Forbidden): secrets is forbidden")
		case strings.HasPrefix(line, "get clusteroperators"):
			return shell.Fail(1, "Error from server (Forbidden): clusteroperators is forbidden")
		case strings.HasPrefix(line, "top nodes"):
			return shell.Fail(1, "metrics not available")
		default:
			return shell.Fail(1, "unexpected "+line)
		}
	}}
	p := New(f).PulseHealth("/kc", "dev", "", nil, nil, nil, nil, now)
	if p.Version != "" || p.ReadyzKnown || p.TLSKnown || !p.Operators || p.OpKnown || p.UsageKnown {
		t.Fatalf("forbidden health %+v", p)
	}
	for _, tle := range p.Tiles() {
		if tle.ID == "api" || tle.ID == "tls" || tle.ID == "operators" {
			want := "-"
			if tle.ID == "api" {
				want = "unknown"
			}
			if !tle.Unknown || tle.Text != want {
				t.Fatalf("%s %+v", tle.ID, tle)
			}
		}
		if tle.ID == "age" {
			t.Fatalf("age tile should hide when forbidden: %+v", tle)
		}
	}
}

func jsonString(t *testing.T, pemText string) string {
	t.Helper()
	b, err := json.Marshal(base64.StdEncoding.EncodeToString([]byte(pemText)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCertSoonLabel(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	if got := certSoonLabel(now.Add(2*time.Hour), now); got != "today" {
		t.Fatalf("soon %q", got)
	}
	if got := certSoonLabel(now.Add(-time.Hour), now); got != "today" {
		t.Fatalf("expired %q", got)
	}
	if got := certSoonLabel(now.Add(3*24*time.Hour+time.Hour), now); got != "3d" {
		t.Fatalf("3d %q", got)
	}
}

func TestRestartNamesOrderByCount(t *testing.T) {
	now := time.Date(2026, 12, 3, 22, 40, 0, 0, time.UTC)
	pods := mustItems(t, fmt.Sprintf(`
{"kind":"Pod","metadata":{"name":"a","namespace":"shop"},"status":{"phase":"Running","containerStatuses":[{"lastState":{"terminated":{"finishedAt":"%[1]s"}}},{"lastState":{"terminated":{"finishedAt":"%[1]s"}}}]}},
{"kind":"Pod","metadata":{"name":"b","namespace":"shop"},"status":{"phase":"Running","containerStatuses":[{"lastState":{"terminated":{"finishedAt":"%[1]s"}}}]}},
{"kind":"Pod","metadata":{"name":"ok","namespace":"shop"},"status":{"phase":"Running","containerStatuses":[{"restartCount":0}]}}
`, now.Add(-10*time.Minute).Format(time.RFC3339)))
	p := BuildClusterPulse(ClusterPulseIn{Pods: pods, AllPods: true, Now: now})
	if strings.Join(p.RestartNames, ",") != "shop/a,shop/b" || p.RestartWorst != "shop/a" || p.RestartsHour != 3 {
		t.Fatalf("restarts %+v", p)
	}
	got := p.Tiles()
	var rst PulseTile
	for _, tle := range got {
		if tle.ID == "restarts" {
			rst = tle
		}
	}
	if strings.Join(rst.Names, ",") != "shop/a,shop/b" || rst.Needle != "" {
		t.Fatalf("tile %+v", rst)
	}
}
