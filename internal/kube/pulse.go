package kube

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"k2/internal/shell"
)

type Pulse struct {
	Pods                      int
	Running, Pending, Failed  int
	Succeeded, Other          int
	Restarts                  int
	Crashing                  int
	Workloads                 []WorkloadPulse
	JobsActive, JobsFailed    int
	JobsDone                  int
	PVCBound, PVCPending      int
	PVCLost                   int
	CronJobs, CronJobFail     int
	Services                  int
	Nodes, NodeNotReady       int
	Namespaces, NSTerminating int
	Warnings                  []EventPulse

	CPUUsed, CPUOf                                                   float64
	MemUsed, MemOf                                                   float64
	CPUApprox                                                        bool
	MemApprox                                                        bool
	Metrics                                                          bool
	Problems                                                         []string
	FailPods, FailDeployments, FailStatefulSets, FailDaemonSets      []string
	FailJobs, FailCronJobs, FailPVCs, RestartPods, FailNodes, FailNS []string
}

type PulseTile struct {
	ID, Label, Kind, Stage string
	Main, Fail             int
	Alert                  bool
	Names                  []string
	Needle                 string
}

type WorkloadPulse struct {
	Kind         string
	Ready, Total int
}

type EventPulse struct {
	At      time.Time
	Object  string
	Reason  string
	Message string
	Count   int
}

const pulseList = "pods,deployments,statefulsets,daemonsets,jobs,cronjobs,persistentvolumeclaims,services"

func (c Client) PulseObjects(kubeconfig, context, namespace string) ([]Object, error) {
	return c.listMany(kubeconfig, context, namespace, pulseList, "")
}

func (c Client) WarningEvents(kubeconfig, context, namespace string) ([]Object, error) {
	return c.listMany(kubeconfig, context, namespace, "events", "type=Warning")
}

func (c Client) PulseCluster(kubeconfig, context string) ([]Object, error) {
	args := []string{"get", "nodes,namespaces", "-o", "json", "--kubeconfig", kubeconfig, "--context", context}
	out, err := shell.Combined(c.Run, "kubectl", args...)
	if err != nil {
		return nil, cmdError(out, err)
	}
	return ParseObjects(out)
}

func (c Client) listMany(kubeconfig, context, namespace, kinds, fieldSel string) ([]Object, error) {
	args := []string{"get", kinds, "-o", "json", "--kubeconfig", kubeconfig, "--context", context}
	if fieldSel != "" {
		args = append(args, "--field-selector", fieldSel)
	}
	if namespace == "" {
		args = append(args, "-A")
	} else {
		args = append(args, "-n", namespace)
	}
	out, err := shell.Combined(c.Run, "kubectl", args...)
	if err != nil {
		return nil, cmdError(out, err)
	}
	return ParseObjects(out)
}

func BuildPulse(objs, events []Object, usage map[string]Usage) Pulse {
	var p Pulse
	ready := map[string]*WorkloadPulse{}
	order := []string{"Deployments", "StatefulSets", "DaemonSets"}
	for _, k := range order {
		ready[k] = &WorkloadPulse{Kind: k}
	}
	var cpuAll, memAll = true, true
	for _, o := range objs {
		switch o.Str("kind") {
		case "Pod":
			p.Pods++
			_, _, restarts, status := PodState(o)
			p.Restarts += restarts
			if restarts > 0 {
				p.fail(&p.RestartPods, o)
			}
			switch {
			case strings.Contains(status, "CrashLoop") || status == "Error" || strings.Contains(status, "ImagePull") || strings.Contains(status, "ErrImage"):
				p.Crashing++
				p.Failed++
				p.fail(&p.FailPods, o)
				p.problem("pod " + o.Metadata.Name + " " + status)
			case o.Status.Phase == "Running":
				p.Running++
			case o.Status.Phase == "Pending":
				p.Pending++
				if status != "Pending" {
					p.problem("pod " + o.Metadata.Name + " " + status)
				}
			case o.Status.Phase == "Failed":
				p.Failed++
				p.fail(&p.FailPods, o)
				p.problem("pod " + o.Metadata.Name + " " + status)
			case o.Status.Phase == "Succeeded":
				p.Succeeded++
			default:
				p.Other++
			}
			if usage != nil && o.Status.Phase == "Running" {
				u, ok := usage[o.Metadata.Namespace+"/"+o.Metadata.Name]
				if ok {
					p.Metrics = true
					cu, _ := ParseCPU(u.CPU)
					mu, _ := ParseMem(u.Mem)
					p.CPUUsed += cu
					p.MemUsed += mu
					cpuL, memL := podLimits(o)
					cpuR, memR := podRequests(o)

					if v, err := strconv.ParseFloat(cpuL, 64); err == nil {
						p.CPUOf += v
					} else if v, err := strconv.ParseFloat(cpuR, 64); err == nil {
						p.CPUOf += v
						cpuAll = false
					}
					if v, err := strconv.ParseFloat(memL, 64); err == nil {
						p.MemOf += v
					} else if v, err := strconv.ParseFloat(memR, 64); err == nil {
						p.MemOf += v
						memAll = false
					}
				}
			}
		case "Deployment", "StatefulSet":
			k := o.Str("kind") + "s"
			want := o.IntOr(1, "spec", "replicas")
			ready[k].Total++
			if o.IntOr(0, "status", "readyReplicas") >= want {
				ready[k].Ready++
			} else {
				if k == "Deployments" {
					p.fail(&p.FailDeployments, o)
				} else {
					p.fail(&p.FailStatefulSets, o)
				}
				p.problem(strings.ToLower(o.Str("kind")) + " " + o.Metadata.Name + " " + readyWord(o.IntOr(0, "status", "readyReplicas"), want))
			}
		case "DaemonSet":
			ready["DaemonSets"].Total++
			if o.IntOr(0, "status", "numberReady") >= o.IntOr(0, "status", "desiredNumberScheduled") {
				ready["DaemonSets"].Ready++
			} else {
				p.fail(&p.FailDaemonSets, o)
				p.problem("daemonset " + o.Metadata.Name + " not ready")
			}
		case "Job":
			switch JobStatus(o) {
			case "Complete":
				p.JobsDone++
			case "Failed":
				p.JobsFailed++
				p.fail(&p.FailJobs, o)
				p.problem("job " + o.Metadata.Name + " failed")
			default:
				p.JobsActive++
			}
		case "PersistentVolumeClaim":
			switch o.Str("status", "phase") {
			case "Bound":
				p.PVCBound++
			case "Lost":
				p.PVCLost++
				p.fail(&p.FailPVCs, o)
				p.problem("pvc " + o.Metadata.Name + " lost")
			default:
				p.PVCPending++
				p.fail(&p.FailPVCs, o)
			}
		case "CronJob":
			p.CronJobs++
			if v, ok := o.Get("spec", "suspend").(bool); ok && v {
				p.CronJobFail++
				p.fail(&p.FailCronJobs, o)
				p.problem("cronjob " + o.Metadata.Name + " suspended")
			}
		case "Service":
			p.Services++
		case "Node":
			p.Nodes++
			if o.condition("Ready") != "True" {
				p.NodeNotReady++
				p.fail(&p.FailNodes, o)
				p.problem("node " + o.Metadata.Name + " NotReady")
			}
		case "Namespace":
			p.Namespaces++
			if strings.EqualFold(o.Str("status", "phase"), "Terminating") {
				p.NSTerminating++
				p.fail(&p.FailNS, o)
			}
		}
	}
	p.CPUApprox, p.MemApprox = !cpuAll, !memAll
	for _, k := range order {
		p.Workloads = append(p.Workloads, *ready[k])
	}
	for _, e := range events {
		p.Warnings = append(p.Warnings, EventPulse{
			At:      eventTime(e),
			Object:  strings.ToLower(e.Str("involvedObject", "kind")) + "/" + e.Str("involvedObject", "name"),
			Reason:  e.Str("reason"),
			Message: strings.TrimSpace(e.Str("message")),
			Count:   e.IntOr(1, "count"),
		})
	}
	sort.SliceStable(p.Warnings, func(i, j int) bool { return p.Warnings[i].At.After(p.Warnings[j].At) })
	return p
}

const maxProblems = 8

func (p *Pulse) problem(s string) {
	if len(p.Problems) < maxProblems {
		p.Problems = append(p.Problems, s)
	}
}

func objRef(o Object) string {
	if o.Metadata.Namespace != "" {
		return o.Metadata.Namespace + "/" + o.Metadata.Name
	}
	return o.Metadata.Name
}

func (p *Pulse) fail(dst *[]string, o Object) {
	*dst = append(*dst, objRef(o))
}

func tileFail(total, ready int) int {
	if total > ready {
		return total - ready
	}
	return 0
}

func (p Pulse) Tiles(all bool) []PulseTile {
	dep, sts, ds := WorkloadPulse{Kind: "Deployments"}, WorkloadPulse{Kind: "StatefulSets"}, WorkloadPulse{Kind: "DaemonSets"}
	if len(p.Workloads) > 0 {
		dep = p.Workloads[0]
	}
	if len(p.Workloads) > 1 {
		sts = p.Workloads[1]
	}
	if len(p.Workloads) > 2 {
		ds = p.Workloads[2]
	}
	okJobs := p.JobsActive + p.JobsDone
	tiles := []PulseTile{
		{ID: "pods", Label: "pods", Kind: "pods", Stage: "workpods", Main: p.Running, Fail: p.Failed, Names: p.FailPods},
		{ID: "deployments", Label: "deployments", Kind: "deployments", Stage: "res", Main: dep.Ready, Fail: tileFail(dep.Total, dep.Ready), Names: p.FailDeployments},
		{ID: "statefulsets", Label: "statefulsets", Kind: "statefulsets", Stage: "res", Main: sts.Ready, Fail: tileFail(sts.Total, sts.Ready), Names: p.FailStatefulSets},
		{ID: "daemonsets", Label: "daemonsets", Kind: "daemonsets", Stage: "res", Main: ds.Ready, Fail: tileFail(ds.Total, ds.Ready), Names: p.FailDaemonSets},
		{ID: "jobs", Label: "jobs", Kind: "jobs", Stage: "res", Main: okJobs, Fail: p.JobsFailed, Names: p.FailJobs},
		{ID: "cronjobs", Label: "cronjobs", Kind: "cronjobs", Stage: "res", Main: p.CronJobs - p.CronJobFail, Fail: p.CronJobFail, Names: p.FailCronJobs},
		{ID: "pvcs", Label: "pvcs", Kind: "persistentvolumeclaims", Stage: "res", Main: p.PVCBound, Fail: p.PVCPending + p.PVCLost, Names: p.FailPVCs},
		{ID: "services", Label: "services", Kind: "services", Stage: "res", Main: p.Services},
		{ID: "restarts", Label: "restarts", Kind: "pods", Stage: "workpods", Main: p.Restarts, Alert: p.Restarts > 0, Names: p.RestartPods},
		{ID: "events", Label: "events", Kind: "events", Stage: "res", Main: len(p.Warnings), Alert: len(p.Warnings) > 0, Needle: "Warning"},
	}
	if all {
		tiles = append(tiles,
			PulseTile{ID: "nodes", Label: "nodes", Kind: "nodes", Stage: "res", Main: p.Nodes - p.NodeNotReady, Fail: p.NodeNotReady, Names: p.FailNodes},
			PulseTile{ID: "namespaces", Label: "namespaces", Kind: "namespaces", Stage: "projects", Main: p.Namespaces, Fail: p.NSTerminating, Names: p.FailNS},
		)
	}
	return tiles
}
