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
	Succeeded, Other, Ready   int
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

	PVs, HPAs, Ingresses, NetPols, SAs                               int
	CPUUsed, CPUOf                                                   float64
	MemUsed, MemOf                                                   float64
	CPUApprox                                                        bool
	MemApprox                                                        bool
	Metrics                                                          bool
	Cluster                                                          ClusterPulse
	Problems                                                         []string
	FailPods, FailDeployments, FailStatefulSets, FailDaemonSets      []string
	FailJobs, FailCronJobs, FailPVCs, RestartPods, FailNodes, FailNS []string
}

type PulseTile struct {
	ID, Label, Kind, Stage string
	Main, Fail             int
	Healthy, Total         int
	Alert                  bool
	Unknown                bool
	Text, Caption          string
	Names                  []string
	Needle                 string
}

type WorkloadPulse struct {
	Kind               string
	Ready, Total       int
	Desired, Available int
}

type EventPulse struct {
	At      time.Time
	Object  string
	Reason  string
	Message string
	Count   int
}

const pulseCore = "pods,deployments,statefulsets,daemonsets,jobs,cronjobs,persistentvolumeclaims"
const pulseExtra = "persistentvolumes,horizontalpodautoscalers,ingresses,networkpolicies,serviceaccounts"

func (c Client) PulseObjects(kubeconfig, context, namespace string) ([]Object, error) {
	objs, err := c.listMany(kubeconfig, context, namespace, pulseCore, "")
	if err != nil {
		return nil, err
	}
	if extra, xerr := c.listMany(kubeconfig, context, namespace, pulseExtra, ""); xerr == nil {
		objs = append(objs, extra...)
	}
	return objs, nil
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
			ready, total, restarts, status := PodState(o)
			p.Restarts += restarts
			if o.Status.Phase == "Running" && (total == 0 || ready == total) {
				p.Ready++
			}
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
			avail := o.IntOr(0, "status", "availableReplicas")
			if avail == 0 {
				avail = o.IntOr(0, "status", "readyReplicas")
			}
			ready[k].Total++
			ready[k].Desired += want
			if avail > want {
				avail = want
			}
			ready[k].Available += avail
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
			want := o.IntOr(0, "status", "desiredNumberScheduled")
			avail := o.IntOr(0, "status", "numberReady")
			ready["DaemonSets"].Total++
			ready["DaemonSets"].Desired += want
			if avail > want {
				avail = want
			}
			ready["DaemonSets"].Available += avail
			if o.IntOr(0, "status", "numberReady") >= want {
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
		case "PersistentVolume":
			p.PVs++
		case "HorizontalPodAutoscaler":
			p.HPAs++
		case "Ingress":
			p.Ingresses++
		case "NetworkPolicy":
			p.NetPols++
		case "ServiceAccount":
			p.SAs++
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

func (p Pulse) Tiles(_ bool) []PulseTile {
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
	jobs := p.JobsActive + p.JobsDone + p.JobsFailed
	pvcs := p.PVCBound + p.PVCPending + p.PVCLost
	depH, depT := workloadHealth(dep)
	stsH, stsT := workloadHealth(sts)
	dsH, dsT := workloadHealth(ds)
	return []PulseTile{
		{ID: "pods", Label: "Pods", Kind: "pods", Stage: "workpods", Main: p.Pods, Fail: p.Failed, Names: p.FailPods, Healthy: p.Ready, Total: p.Pods},
		{ID: "deployments", Label: "Deployments", Kind: "deployments", Stage: "res", Main: dep.Total, Fail: tileFail(dep.Total, dep.Ready), Names: p.FailDeployments, Healthy: depH, Total: depT},
		{ID: "statefulsets", Label: "Statefulsets", Kind: "statefulsets", Stage: "res", Main: sts.Total, Fail: tileFail(sts.Total, sts.Ready), Names: p.FailStatefulSets, Healthy: stsH, Total: stsT},
		{ID: "daemonsets", Label: "Daemonsets", Kind: "daemonsets", Stage: "res", Main: ds.Total, Fail: tileFail(ds.Total, ds.Ready), Names: p.FailDaemonSets, Healthy: dsH, Total: dsT},
		{ID: "jobs", Label: "Jobs", Kind: "jobs", Stage: "res", Main: jobs, Fail: p.JobsFailed, Names: p.FailJobs, Healthy: p.JobsDone, Total: p.JobsDone + p.JobsFailed},
		{ID: "cronjobs", Label: "Cronjobs", Kind: "cronjobs", Stage: "res", Main: p.CronJobs, Fail: p.CronJobFail, Names: p.FailCronJobs, Healthy: p.CronJobs - p.CronJobFail, Total: p.CronJobs},
		{ID: "pvs", Label: "Persistentvolumes", Kind: "persistentvolumes", Stage: "res", Main: p.PVs},
		{ID: "pvcs", Label: "Persistentvolumeclaims", Kind: "persistentvolumeclaims", Stage: "res", Main: pvcs, Fail: p.PVCPending + p.PVCLost, Names: p.FailPVCs, Healthy: p.PVCBound, Total: pvcs},
		{ID: "hpas", Label: "Horizontalpodautoscalers", Kind: "horizontalpodautoscalers", Stage: "res", Main: p.HPAs},
		{ID: "ingresses", Label: "Ingresses", Kind: "ingresses", Stage: "res", Main: p.Ingresses},
		{ID: "netpols", Label: "Networkpolicies", Kind: "networkpolicies", Stage: "res", Main: p.NetPols},
		{ID: "sas", Label: "Serviceaccounts", Kind: "serviceaccounts", Stage: "res", Main: p.SAs},
	}
}

func workloadHealth(w WorkloadPulse) (healthy, total int) {
	if w.Desired > 0 {
		return w.Available, w.Desired
	}
	return w.Ready, w.Total
}
