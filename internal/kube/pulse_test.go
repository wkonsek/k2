package kube

import (
	"strings"
	"testing"
)

const pulseJSON = `{"kind":"List","items":[
{"kind":"Pod","metadata":{"name":"web-1","namespace":"shop"},"spec":{"containers":[{"name":"a","resources":{"limits":{"cpu":"500m","memory":"256Mi"}}}]},
 "status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":2,"state":{"running":{}}}]}},
{"kind":"Pod","metadata":{"name":"web-2","namespace":"shop"},"spec":{"containers":[{"name":"a","resources":{"requests":{"cpu":"250m","memory":"128Mi"}}}]},
 "status":{"phase":"Running","containerStatuses":[{"ready":false,"restartCount":7,"state":{"waiting":{"reason":"CrashLoopBackOff"}}}]}},
{"kind":"Pod","metadata":{"name":"new","namespace":"shop"},"status":{"phase":"Pending"}},
{"kind":"Pod","metadata":{"name":"done","namespace":"shop"},"status":{"phase":"Succeeded"}},
{"kind":"Deployment","metadata":{"name":"web","namespace":"shop"},"spec":{"replicas":2},"status":{"readyReplicas":1}},
{"kind":"Deployment","metadata":{"name":"api","namespace":"shop"},"spec":{"replicas":1},"status":{"readyReplicas":1}},
{"kind":"StatefulSet","metadata":{"name":"db","namespace":"shop"},"spec":{"replicas":1},"status":{"readyReplicas":1}},
{"kind":"Job","metadata":{"name":"j1","namespace":"shop"},"status":{"conditions":[{"type":"Failed","status":"True"}]}},
{"kind":"Job","metadata":{"name":"j2","namespace":"shop"},"status":{"succeeded":1,"conditions":[{"type":"Complete","status":"True"}]}},
{"kind":"PersistentVolumeClaim","metadata":{"name":"data","namespace":"shop"},"status":{"phase":"Bound"}},
{"kind":"PersistentVolumeClaim","metadata":{"name":"wait","namespace":"shop"},"status":{"phase":"Pending"}}
]}`

const eventsJSON = `{"kind":"List","items":[
{"kind":"Event","metadata":{"name":"e1","namespace":"shop"},"type":"Warning","reason":"BackOff","message":"Back-off restarting","count":12,"lastTimestamp":"2026-10-23T10:00:00Z","involvedObject":{"kind":"Pod","name":"web-2"}},
{"kind":"Event","metadata":{"name":"e2","namespace":"shop"},"type":"Warning","reason":"FailedMount","message":"no volume","count":1,"lastTimestamp":"2026-10-23T11:00:00Z","involvedObject":{"kind":"Pod","name":"new"}}
]}`

func TestBuildPulse(t *testing.T) {
	objs, err := ParseObjects([]byte(pulseJSON))
	if err != nil {
		t.Fatal(err)
	}
	evs, _ := ParseObjects([]byte(eventsJSON))
	usage := map[string]Usage{"shop/web-1": {CPU: "250m", Mem: "128Mi"}, "shop/web-2": {CPU: "100m", Mem: "64Mi"}}
	p := BuildPulse(objs, evs, usage)
	if p.Pods != 4 || p.Running != 1 || p.Crashing != 1 || p.Failed != 1 || p.Pending != 1 || p.Succeeded != 1 || p.Restarts != 9 {
		t.Fatalf("pods %+v", p)
	}
	if p.Workloads[0] != (WorkloadPulse{Kind: "Deployments", Ready: 1, Total: 2, Desired: 3, Available: 2}) || p.Workloads[1] != (WorkloadPulse{Kind: "StatefulSets", Ready: 1, Total: 1, Desired: 1, Available: 1}) || p.Workloads[2].Total != 0 {
		t.Fatalf("workloads %+v", p.Workloads)
	}
	if p.JobsFailed != 1 || p.JobsDone != 1 || p.PVCBound != 1 || p.PVCPending != 1 {
		t.Fatalf("jobs/pvc %+v", p)
	}
	if len(p.Warnings) != 2 || p.Warnings[0].Reason != "FailedMount" || p.Warnings[1].Count != 12 || p.Warnings[1].Object != "pod/web-2" {
		t.Fatalf("warnings %+v", p.Warnings)
	}
	if !p.Metrics || p.CPUUsed != 350 || p.CPUOf != 750 || !p.CPUApprox || p.MemOf != 384*1024*1024 {
		t.Fatalf("metrics %+v", p)
	}
	joined := strings.Join(p.Problems, "|")
	for _, want := range []string{"pod web-2 CrashLoopBackOff", "deployment web Progressing", "job j1 failed"} {
		if !strings.Contains(joined, want) {
			t.Errorf("problems lack %q: %s", want, joined)
		}
	}
	if q := BuildPulse(objs, nil, nil); q.Metrics {
		t.Fatal("no usage, no metrics")
	}
}

const pulseExtraJSON = `{"kind":"List","items":[
{"kind":"CronJob","metadata":{"name":"nightly","namespace":"shop"},"spec":{"schedule":"* * * * *"}},
{"kind":"CronJob","metadata":{"name":"paused","namespace":"shop"},"spec":{"schedule":"* * * * *","suspend":true}},
{"kind":"Service","metadata":{"name":"web","namespace":"shop"},"spec":{"ports":[{"port":80}]}},
{"kind":"Node","metadata":{"name":"n1"},"status":{"conditions":[{"type":"Ready","status":"True"}]}},
{"kind":"Node","metadata":{"name":"n2"},"status":{"conditions":[{"type":"Ready","status":"False"}]}},
{"kind":"Namespace","metadata":{"name":"shop"},"status":{"phase":"Active"}},
{"kind":"Namespace","metadata":{"name":"gone"},"status":{"phase":"Terminating"}},
{"kind":"PersistentVolume","metadata":{"name":"pv-1"}},
{"kind":"HorizontalPodAutoscaler","metadata":{"name":"web","namespace":"shop"}},
{"kind":"Ingress","metadata":{"name":"web","namespace":"shop"}},
{"kind":"NetworkPolicy","metadata":{"name":"deny","namespace":"shop"}},
{"kind":"ServiceAccount","metadata":{"name":"cart","namespace":"shop"}}
]}`

func TestBuildPulseExtra(t *testing.T) {
	objs, err := ParseObjects([]byte(pulseJSON))
	if err != nil {
		t.Fatal(err)
	}
	extra, err := ParseObjects([]byte(pulseExtraJSON))
	if err != nil {
		t.Fatal(err)
	}
	objs = append(objs, extra...)
	p := BuildPulse(objs, nil, nil)
	if p.CronJobs != 2 || p.CronJobFail != 1 || p.Services != 1 {
		t.Fatalf("cron/svc %+v", p)
	}
	if p.Nodes != 2 || p.NodeNotReady != 1 || p.Namespaces != 2 || p.NSTerminating != 1 {
		t.Fatalf("cluster %+v", p)
	}
	if p.PVs != 1 || p.HPAs != 1 || p.Ingresses != 1 || p.NetPols != 1 || p.SAs != 1 {
		t.Fatalf("extra counts pv=%d hpa=%d ing=%d net=%d sa=%d", p.PVs, p.HPAs, p.Ingresses, p.NetPols, p.SAs)
	}
	nsTiles := p.Tiles(false)
	allTiles := p.Tiles(true)
	if len(nsTiles) != 12 || len(allTiles) != 12 {
		t.Fatalf("tile count ns %d all %d", len(nsTiles), len(allTiles))
	}
	for _, tle := range nsTiles {
		if tle.ID == "nodes" || tle.ID == "namespaces" || tle.ID == "services" {
			t.Fatalf("legacy tile %s", tle.ID)
		}
	}
	got := map[string]PulseTile{}
	for _, tle := range allTiles {
		got[tle.ID] = tle
	}
	if got["cronjobs"].Main != 2 || got["cronjobs"].Fail != 1 || got["cronjobs"].Healthy != 1 || got["cronjobs"].Total != 2 {
		t.Fatalf("cronjobs %+v", got["cronjobs"])
	}
	if got["pods"].Main != 4 || got["pods"].Fail != 1 || got["pods"].Healthy != 1 || got["pods"].Total != 4 || got["jobs"].Fail != 1 || got["jobs"].Healthy != 1 || got["jobs"].Total != 2 || got["pvcs"].Fail != 1 || got["pvcs"].Healthy != 1 || got["pvcs"].Total != 2 {
		t.Fatalf("fails %+v", got)
	}
	if got["deployments"].Healthy != 2 || got["deployments"].Total != 3 {
		t.Fatalf("deploy health %+v", got["deployments"])
	}
	if got["pvs"].Main != 1 || got["hpas"].Main != 1 || got["ingresses"].Main != 1 || got["netpols"].Main != 1 || got["sas"].Main != 1 {
		t.Fatalf("new tiles %+v", got)
	}
	if got["deployments"].Label != "Deployments" || got["pvcs"].Label != "Persistentvolumeclaims" {
		t.Fatalf("labels %+v", got)
	}
}
