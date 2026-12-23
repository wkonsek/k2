<div align="center">

<h1><img src="docs/logo.svg" alt="k2" width="120"></h1>

**kubectl, elevated.** A terminal UI for working with several Kubernetes clusters side by side.

[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Go 1.24+](https://img.shields.io/badge/go-1.24%2B-00ADD8.svg)](go.mod)

</div>

k2 puts clusters in tmux-style panes and tabs. Each pane has its own
kubeconfig, context and namespace, so kind, staging and OpenShift can sit
on one screen.

- Pane and tab keys work like tmux, behind a `ctrl+a` prefix. k2 waits 1s
  for the next key (`keys.prefix_timeout`).
- vim, shells and cluster edits run *inside* a pane; the others keep going.
- k2 just runs `kubectl`, so anything the cluster serves works: built-in
  kinds, CRDs, OLM, OpenShift Routes and Projects.
- When you quit, your shell lands on the focused pane's cluster and namespace.

Inspired by [k9s](https://k9scli.io/)
([github.com/derailed/k9s](https://github.com/derailed/k9s)). A lot of the
same ideas will feel familiar: `:` commands, short names (`:sts`, `:svc`),
xray, `0` for all namespaces, `i` to set an image. k2 adds splits, sessions
that come back, and a few workflows of its own.

![k2 with two panes](docs/demo/hero.gif)

## Install

Linux, with `kubectl` on `PATH`.

**Install script (linux/amd64).** Downloads the newest `.deb` or `.rpm` from
the releases page and installs it. Run it again to update; it no-ops if you
already have the latest. `K2_VERSION=<tag>` pins a release.

```zsh
curl -fsSL https://raw.githubusercontent.com/wkonsek/k2/main/install.sh | bash
```

**Update from k2.** `k2 --update` (or `k2 -U`) runs that same script, so a
`sudo` prompt works. Needs `bash` and `curl` or `wget`. It never starts the
UI. `K2_VERSION=<tag> k2 --update` picks a release.

**From a package (linux/amd64).** Grab one from the
[releases page](https://github.com/wkonsek/k2/releases), or `make rpm` /
`make deb` (`make dist` for both; files land in `dist/`):

```zsh
sudo dnf install ./k2-<version>-1.x86_64.rpm      # Fedora
sudo apt install ./k2_<version>_amd64.deb         # Ubuntu / Debian
```

Packages put `k2` in `/usr/bin`, the example config in
`/usr/share/k2/config.example.yaml`, and the README, cheatsheet, LICENSE
and NOTICE in `/usr/share/doc/k2/`. kubectl is recommended, not required.

Building the packages needs `rpmbuild` (`dnf install rpm-build` or `apt
install rpm`) and `dpkg-deb` (`apt install dpkg-dev` or `dnf install dpkg`).

**From source** (Go 1.24 or newer):

```zsh
git clone https://github.com/wkonsek/k2.git && cd k2
make install    # $(go env GOPATH)/bin/k2  (or: go install ./cmd/k2)
make build      # bin/k2 only
```

**Shell function.** On exit k2 prints `export KUBECONFIG="..."` for the
focused pane. `k2 env` (or `k2 -e`) prints that same line for the last
focused pane, with no UI. Drop this in `~/.zshrc` (bash is the same):

```zsh
k2() {
  if (( $# )) && [[ $1 != env && $1 != "-e" ]]; then
    command k2 "$@"
    return
  fi
  local out
  out="$(command k2 "$@")" || return
  if [[ $out == 'export KUBECONFIG='* && $out != *$'\n'* ]]; then
    eval "$out"
  fi
}
```

It only evaluates a clean exit: one `export KUBECONFIG=...` line, exit 0.
That includes `k2 env` and `k2 -e`. With other arguments (`k2 --version`,
`k2 --help`, `k2 --init-config`, `k2 --update`, `k2 kind-cache clean …`)
k2 runs as-is. A crash restores the terminal, writes the
stack to `~/.k2/crash.log` and prints one line to stderr.

## Quick start

```zsh
k2
```

First start writes a commented config to `~/.k2/config.yaml`. Then:

| Key | |
|---|---|
| `c` / `C` / `n` | context / kubeconfig / namespace |
| `:` | command line: `:pods`, `:deploy`, `:helm`, `:xray deploy`, `:logs app=web`, `:pulse`, `:q` (quit), `:x` (close the pane) … (`tab` completes) |
| `enter`, `d`, `e` | open (logs of a one-container pod, containers of a pod, YAML of most objects), describe, edit |
| `ctrl+f`, `F`, `f` | port-forward the selected row (`F` on a pod too), list forwards |
| `ctrl+t` | theme for this context (saved to the config) |
| `K`, `U` | Kustomize browser, kubectl view |
| `.` | in the Kustomize browser: open the folder in VS Code (`code <dir>`) |
| `ctrl+a %`, `ctrl+a "` | split right, split down |
| `ctrl+a c`, `ctrl+a n` | new tab, next tab |
| `ctrl+arrows` | move between panes |
| `0` | all namespaces and back |
| `q` / `esc` | back (previous `:` view or drill, or home); with rows selected, clear the selection first |
| `ctrl+q` | always back to the previous view (`keys.view_back`), also where `q` goes up a Kustomize folder, and in a local or pod shell; not forwarded into vim |
| `H` | helm releases (`:helm`); uses the pane's namespace |
| `E` | kind clusters (`:kind`); `q` goes back to where you were |
| `~` | local terminal (`:term`) in k2's working dir, `KUBECONFIG` set to the pane's kubeconfig and context |
| `?` | help for the current view |
| `Q`, `:q` | quit; your shell switches to the focused pane's cluster |
| `space` | select rows (`■` after the name + a light tint; columns stay lined up); `ctrl+d` deletes them, `M` tails those pods; `q` / `esc` clears the selection (press again to go back) |
| `ctrl+p` | save this layout as a profile (`:profile save dev`, `k2 --profile dev`) |
| `:fresh` | close every tab and pane, leave one home pane (`k2 --fresh` does it at start) |

Every key is in the **[keyboard cheatsheet](CHEATSHEET.md)**.

## Highlights

**Sessions that survive a restart.** Quit and start again; it comes back:

- tabs (with names) and split layouts
- each pane's kubeconfig, context and namespace
- the list or logs each pane showed, including a stern view
- favorites, favorite commands and the last Kustomize directory

Port-forwards are detached `kubectl` processes. They keep running after k2
exits. Next start, k2 picks up the live ones and restarts the ones that
died (when auto-restart says so).

![port-forwards and the session survive a restart](docs/demo/persistence.gif)

**Home.** The start screen (and `q` back to it) uses the same card language
as pulse and kind: a tinted context card with a tone-colored left edge,
thin digits for pods, nodes, forwards and recent errors (a dim `! to view` hint uses the bound last-error key), and health
bars under those tiles. Running forwards are compact cards (port, target,
a colored state dot). A dead forward shows a short human error, not raw
API JSON. Deleting a port-forward drops its restart and dead errors from the
home tile and from the last-error popup. Shortcuts sit in a grouped grid (key in accent, command dim).
CPU and RAM history charts appear when metrics are available. A narrow
pane falls back to text; the body is padded so stale cells do not show
through. Keys and commands are unchanged.

**Splits, tabs and vim in a pane.** Same keys as tmux:

- `ctrl+a %` splits right, `ctrl+a "` splits down
- `ctrl+a c` opens a tab, `ctrl+a z` zooms
- `e` (edit the object), `v` (any text) and `s` (a shell in the pod) open
  inside the pane; every pane can run its own editor

![splits, tabs, zoom and vim in a pane](docs/demo/splits.gif)

**Self-healing port-forwards.** `ctrl+f` on a pod, service, deployment or
statefulset suggests ports from the spec.

- k2 watches kubectl's output and the forwarded pods, so a rolling restart
  that ate the pod is marked dead, with the reason
- `r` restarts it through its owner
  (`pod gone → forwarding via deploy/kafka-connect`)
- `portforward.auto_restart` does that on its own, including next start

Without that setting, and without `a` on the forward itself, a dead forward
stays dead across restarts.

![a dead port-forward restarted through its deployment](docs/demo/port-forward.gif)

**Kustomize browser.** `K` browses directories, marks kustomizations with a
green square, and diffs, applies or deletes them.

- A plain YAML file has no square; `A` applies it, `D` diffs it and
  `ctrl+d` deletes it, all with `kubectl -f`.
- Apply and delete show a progress bar over the objects the kustomization
  renders to.
- Output shows up as kubectl prints it, with an icon and a color
  (`+` created, `~` configured, `−` deleted, `✗` error). A bordered
  summary closes the run.
- Diffs get one bold header per resource. From the diff, `A` asks, then
  applies the same kustomization and shows the apply progress in place.
- If a diff or apply fails because a namespace is missing, k2 asks to
  create it (`y`) and re-runs. Read-only mode (`R`) just leaves the error.

![Kustomize diff, apply and delete with live output](docs/demo/kustomize.gif)

**Owner tree (`:xray`).** `X` on a row or `:xray deploy web` shows a
workload and everything it owns: Deployment → ReplicaSets → Pods →
containers, plus services, ingresses, config maps, secrets and PVCs.
Status colors, READY, RESTARTS. A namespace-wide tree starts folded, with
a one-line summary per root; roots in trouble start open.

![the xray owner tree](docs/demo/xray.gif)

**Multi-pod logs.** `M` on a workload, service or pod follows all its pods,
stern-style. Lines are prefixed with a colored `pod/container`.
`:logs app=web --since=10m -c app` takes a label selector or a pod-name
pattern (not `kind name`). New pods show up as they appear. `m` draws a
rule after the current line. The pane title names the source: `M` on
marked pods shows the first name and `+N`, `:logs` shows the typed command.
With a filter (`/`) the matched text is highlighted (`ui.log_highlight`),
and matching lines stay on screen when older lines are dropped from the
buffer. `q` or `esc` first clears the filter and stays in the logs; press it
again to leave (`ui.log_back_clears_filter: false` leaves at once).

**Logs of one pod.** `/` now filters the same way as multi-pod logs: other
lines are hidden, matches are highlighted, and the view keeps following, so
new matching lines show up at the bottom. Matches stay on screen when older
lines are dropped. `q` or `esc` clears the filter first. Before, `/` jumped
to the next match and paused the tail, which looked like the logs stopped.
Set `ui.logs_slash: search` to get that back.

![logs of all pods of a deployment](docs/demo/multi-logs.gif)

**Helm releases.** `:helm` lists releases, decoded from Helm's secrets (no
helm CLI needed to browse). Values, computed values, manifest, notes,
revision history. Mark two revisions and diff them per resource. Install,
upgrade or roll back uses the helm CLI, when it's installed.

![Helm history, diff and rollback](docs/demo/helm.gif)

**Local terminal.** `~` or `:term` opens `$SHELL` (or `/bin/sh`) in the
directory k2 started in, as an embedded pane titled `term · ~/path`.
`KUBECONFIG` points at the pane's kubeconfig; when the pane uses another
context or namespace, a temporary copy with them set is used and removed
on exit. `K2_CONTEXT` and `K2_NAMESPACE` are set too. Split, zoom, copy
mode, mouse focus and close pane work as in the pod shell. A restart or a
saved profile opens a fresh shell in the same dir, with the same
kubeconfig, context and namespace; a pod shell is not restored.

**Kind clusters.** The kind view (and its cluster logs) is about local clusters on
the laptop, so it looks local even when the pane's context is production: no red
border, no ☠, no prod context name, and the title and the sidebar say
`local · kind`. The pane keeps its kubeconfig and context, so `esc` goes straight
back to the previous context with its prod styling, and `enter` on a kind cluster
still switches to that cluster. The sidebar leaves out that context's namespace,
kubeconfig path, server version and token bar, and the view uses the default
theme instead of a `ui.context_themes` override.

`:kind` (or `E`) shows local kind clusters as full-width stacked
cards in the pulse style: an even tinted rectangle with a tone-colored left
edge, a blank row between cards, thin digits in equal-width tiles for
control-plane, worker and pod counts, and thin health bars under those
tiles. Unhealthy or stopped cards turn yellow or red; the selected card
highlights like pulse. Uptime, CPU and RAM (value plus a history chart covering `pulse.history`,
two hours by default), and installed catalog charts (wrapped across lines)
stay on the card. `A` (or `:kind create`) opens a form: name,
control-planes, workers, a config path (prefilled with the generated Kind
YAML, which stays in sync with the form; `enter` on the config row opens it in the editor
and those edits flow back into the form, or type your own path), plus a node
image picker (the five latest stable `kindest/node` tags, `tab` /
`shift+tab` cycle them) and checkboxes for starter charts. `v` on a chart
edits its values in the editor. On `sealed-secrets`, `m` picks a master-key YAML (default `helm.charts.sealed-secrets.master_key_path`) that k2 applies before installing the operator. A
red popup confirms (`esc`/`q` returns to the form, `n` cancels), then a `deploying` tile appears immediately and k2
streams `kind create cluster` into a live log (`enter` to watch, `esc`
back to the tiles). The kubeconfig is written to `~/.kube/k2` (or
`~/.kube/k2-<name>`). `space` on a ready card uses that cluster in the
pane; `enter` opens live control-plane logs. `e` manages catalog charts. `ctrl+d` deletes the cluster and only
that k2 kubeconfig file, never `~/.kube/config`. If that cluster was the
active one and exactly one other kind cluster still has a kubeconfig, the
pane switches to it. After MetalLB lands on a kind cluster, k2 picks an
address pool from the kind Docker network.

![kind cluster cards and create](docs/demo/kind.gif)

**Safe on production.** List production contexts under `prod:`:

- those panes get a red border and ☠
- every destructive action asks in a red, borderless card that names the
  target and context
- `enter` never confirms; only `y` does

An entry is an exact name, a glob (`"*prod*"`, `"prod-*"`, `?` for one
character; `*` also matches `/` and `:` in names like
`arn:aws:eks:…:cluster/prod-x`) or a regex, `"re:^prod-(eu|us)-"`. Quote
globs; YAML reads a bare `*` as an alias. A broken regex is reported and
skipped.

Separately, `ui.context_themes` gives a context its own theme. The UI
re-colors live as you move between panes. When a tab has two or more panes, each pane also gets a short fading streak of ■ (the same mark used in the forwards list) on the top border, just after the title, even if they share a context.
Panes on the same context share a color; the colors come from the active
theme's palette (not from each context's own theme) and stay put as you
move focus. The context name in the title uses the same color, and so does the context name beside the logo in the sidebar. A single pane has no streak. A production pane keeps its streak and title context red, and when a tab has two or more different production contexts, each gets its own shade of red (the first is the theme's danger red), shared by panes on the same context and used for the frame, the streak, the title, the sidebar context and the logo. `ui.context_strips` turns this off (`true` by default). A brighter cell sweeps along the focused pane's streak and loops without a pause (`ui.context_strip_shimmer`, on by default).

![context themes and the production confirmation](docs/demo/prod-safety.gif)

**Token lifetime.** For OpenShift `oc login` tokens and JWTs, the sidebar
shows how long the focused context's token is still valid. The bar shrinks
live and turns yellow, then red, before it expires.

![the token lifetime bar running out](docs/demo/token-bar.gif)

**And the small things.**

- `:pulse` is cluster health as a tile grid (one namespace or all).
- `b` pins favorite context + namespace (+ view) targets; `1`-`9` jumps.
- `0` toggles all namespaces on every list.
- Pod lists have live CPU and MEM bars against limits, plus %CPU/R, %CPU/L, %MEM/R and %MEM/L.
- `i` sets images, `S` scales, `r` restarts a rollout.
- OLM Subscriptions, CSVs and InstallPlans have their own views.
- `R` makes the session read-only; mutating keys are ignored.

![pulse, favorites, all namespaces and set image](docs/demo/pulse-favorites.gif)

**Favorite commands.** Type a command with `:`, then `ctrl+s` to keep it.
`B` opens the list as a popup, `:cmds` as a view. Clone with `c`, then
edit or rename. Built-in commands live in a shared profile; yours stay in
your config.

![favorite commands](docs/demo/cmd-favorites.gif)

**Containers, then back.** `enter` on a pod with one container opens its
logs; with several, the containers list: image, ports, probes, restarts,
CPU and memory. `l` still opens logs from that list (or a picker). Jumps
like `:secrets` and `:pods` open the full list, not a drilled-down view,
and remember where you were, so `q` walks back through them (`:helm` and
`E` too).

![containers](docs/demo/containers.gif)

![back through previous views](docs/demo/back-nav.gif)

**Logs that stay still when you say so.** Followed logs stream live. Leave
the viewport or start a search and the stream keeps running underneath.
The header shows `paused +N new`. `end` or `G` catches you up. `1` and
`2` dump the last 30 or 60 minutes into less.

## Reference

The full key list, with the config name of each key, is in
[CHEATSHEET.md](CHEATSHEET.md).

### Prefix, panes and tabs

Pane and tab keys come after `ctrl+a` (`keys.prefix`): press it, let go,
press one key. The status line shows `prefix ctrl+a …` and the legend
lists the keys while k2 waits (1.5 s, `esc` cancels).

The prefix works in tables, viewers and the in-pane vim / shell;
`ctrl+a ctrl+a` sends a literal `ctrl+a` there. In k2's own text inputs
(`:` line, `/` filter, kubectl line, path field, popups) `ctrl+a` stays
the editing key (line start): press `esc` first, or use `ctrl+arrows`.
`keys.prefix` takes any ctrl+, alt+ or function key, e.g. `ctrl+\`, which
also works in inputs.

After the prefix, `" % c & , n p o ; z x`, the arrows and `1`-`9` mean
what they mean in tmux. k2 also has `h` (split down), `v` (split right),
`t` (new tab) and `w` (close tab).

- Splits nest up to 8 panes per tab (`max_panes`).
- `ctrl+arrows` or the prefix plus arrows move to the nearest pane; more
  arrows within 1 s keep moving.
- `ctrl+a o` cycles panes, `ctrl+a ;` jumps back, `ctrl+a z` or `Z` zooms.
- A click on a tab in the tab bar switches to that tab, a double-click renames it, and a click on a pane focuses it (`mouse.focus_on_click`, on by default). Mouse reporting is on from start and after an external editor or shell, so clicks reach k2. That click does not also act on a row. Drag across text in a pane (tables, describe, YAML, logs, kustomize, pulse, the pod shell) highlights only the pane interior and copies on release (`ui.clipboard`); a click without a drag still focuses or, in a list, selects the row. In the pod shell (and `~` term) the drag copies to the clipboard by default, the same as in other panes: `mouse.shell_select` is `clipboard` (default), `both` (clipboard and primary selection), `primary` or `off`. `ctrl+v` there pastes the clipboard (`keys.shell_paste`; set it to `[]` to send ctrl+v to the shell again, and full-screen programs like vim always get it). Shift+drag and ctrl+shift+v still use the terminal itself. A double-click in the pod shell selects the word under the pointer (a run of non-space characters, so `-`, `_`, `.`, `/` and `:` stay in the word) and copies it like a drag. A triple-click selects and copies the whole line. Copying tries the tool for your session first (`wl-copy`, `xclip`, `xsel`), then the others, then OSC 52, and the status line names any tool that failed. Inside tmux, OSC 52 needs `set -g allow-passthrough on` (tmux 3.3+) or `set -g set-clipboard on`.

Leaving a pod shell with `ctrl+q` (`keys.view_back`) does not stop it: the shell keeps running and `s` on the same pod and container in the same pane picks it up again, scrollback and all (`ui.shell_keep`, on by default; `ui.shell_keep_max` caps how many, the oldest goes first). k2 checks the pod uid first, so a recreated pod gets a fresh shell. Kept shells end when the pod goes away, when the pane or tab closes, or when k2 quits. In a shell pane every plain key goes to the shell, `Z` too (the prefix then `Z` zooms; `ui.shell_bare_zoom: true` brings the bare `Z` back). The legend shows the leave key, and a shell that ends by itself reports its exit code. The existing yank / copy-mode keys are unchanged.
- Pane frames use `ui.borders`: `square` (the default) is `┌┐└┘`, `rounded` is the previous look. `ui.active_border` (`thick` by default, or `normal` or `double`) sets the focused pane's full frame weight for both styles: thick is `┏┓┗┛━┃`, double is `╔╗╚╝═║`. The left and right sidebar use the same corners, without the active weight. The top or bottom header is borderless: accent key chips, dim labels, and a health hexagon on the context, with a short margin on both sides.
- `]` / `[` switch tabs on their own (inside inputs and vim use
  `ctrl+a n` / `ctrl+a p`).
- `ctrl+a ,` renames a tab (empty restores the automatic name).
- `ctrl+a x` (or `:x`) and `ctrl+a &` ask before closing a pane or a tab, in red
  when vim or a shell runs there. `:x` on the last pane leaves it open (`last pane`);
  it does not quit.
- `ctrl+d` on the home screen closes a pane without asking; the last pane
  closes the tab, and the only tab quits, like `Q`. Off home, `ctrl+d`
  still deletes and still asks.
- The tab bar appears from two tabs on (`ui.tabbar`), marks a tab with
  a production pane in red with ☠, and switches tabs on click (double-click
  renames). In zoom mode (`ctrl+a Z`), a bordered pane shows `· zoom` in its
  border title; a borderless zoomed shell shows `[Z]` on its tab when the tab
  bar is visible, or `· zoom` in the status line when there is one tab.

### Sidebar and the command line

The sidebar never takes focus. It shows the focused pane's target,
cluster info, token lifetime and forwards. Entries open in the focused
In the top or bottom strip the forwards column lists at most 4 forwards under its title, and a dim `+N more` row when there are more, so the header height does not change with the number of forwards.
pane with `C` `c` `n` `K` `U` `f`, or `:kubeconfig` (`:kc`), `:context`
(`:ctx`), `:namespaces` (`:namespace`, `:ns`), `:kustomize` (`:k`), `:kubectl`,
`:forwards` (`:pf`, `:fwd`). The namespace picker (also `n`) lists an
all-namespaces row, marks the current one, and shows STATUS and AGE.
Enter switches; describe, edit, yaml and delete work on a namespace row
(delete not on all, not in read-only). On OpenShift it lists projects.
Picking a namespace from a pod or resource list returns to that list.

**`:` line.** Any resource name the cluster reports works
(`:deployments`, `:subscriptions`, `:routes` …), plus your `aliases:` and
built-in short names (`:deploy`, `:sts`, `:ds`, `:cj`, `:ev`, `:csr`, `:sub`,
`:csv`, `:rt` …) unless your config or the cluster gives a name another
meaning. `:csr` is cert-manager CertificateRequests; type
`:certificatesigningrequests` for the Kubernetes ones. `:certs` shows the
issuer next to READY and SECRET.

Custom resources work by plural, singular or short name, or with the
group spelled out: `:gateways.networking.istio.io` or
`:gateway.networking.k8s.io/v1/gatewayclasses`. When several API groups
serve the same name (`:gateways` from Gateway API and Istio), k2 asks the
upstream `*.k8s.io` group first, falls back to the one that has objects,
and names the others in the status line. Gateway API gateways, gateway
classes and HTTP routes, and Istio gateways and virtual services get
their own columns; other custom resources show NAME and AGE.

`tab` completes targets, resources, aliases, and for `:xray`,
`:logs` / `:stern` and `:fav` the kinds and names from the cluster.
Resources are also offered as `name.group` and `group/version/name`; the
first match shows dimmed after the cursor and `right` takes it. A kind
the cluster does not serve says `… is not installed on this cluster (no
OLM)` or `(not OpenShift)`.

### Tables, pods, workloads

Every table live-refreshes, with a counting AGE column, and uses the full pane width. `/` filters;
`>` / `<` sort by the next / previous column, `=` flips the direction.
`0` toggles all namespaces (the selected object stays selected;
remembered per pane). `pgdown` / `}` and `pgup` / `{` page. `w` / `W`
copy the name / `kind/name -n ns` (legend `copy name`). `L` / `A` label /
annotate, `d` describes (warning events colored), `e` edits, `ctrl+d`
deletes (in the popup `f` or `space` toggles `[x] force`, which adds
`--grace-period=0 --force`; off by default, `keys.delete_force`), `enter` shows the YAML (on a pod: its containers; on a role, clusterrole, rolebinding or clusterrolebinding: its rules, `y` for YAML).

STATUS is colored by meaning; names turn the warning color only for real
trouble (not ready, Pending, CrashLoopBackOff, Terminating …). RESTARTS
reads `3 (5m ago)` and is red when the last restart was under an hour
ago. Empty lists say where to look: `no pods in shop — press 0 for all
namespaces`.

**Pods.** `enter` opens the containers, as k9s does: init containers and
sidecars included, with state, restarts, probes, CPU and MEM (`kubectl
top pod --containers`), requests and limits, usage percentages, ports and
age. From there, `enter` or `l` follows that container's logs, `p` its
previous logs, `s` opens a shell in it, `F` forwards one of its ports,
`d` describes the pod, `esc` returns to the pods with the same pod
selected.

`l` on the pods list follows the pod (`kubectl logs -f`, `logs.tail`
lines to start with). A busy container loses no lines; the stream
reconnects when it ends and stops when you leave. `p` switches to the
previous container, `m` draws a separator, `1` and `2` open the last 30
and 60 minutes in `less` with no line cap (not in stern). `s` opens a
shell in the pane (bash, else sh). `u` deletes finished or evicted pods
in the current scope (asks first, blocked in read-only). `F` port-forwards (`ctrl+f` still
works). `S` scales the deployment or statefulset that owns the pod. `O` jumps to that owner (or a Job's CronJob, a DaemonSet, …) and opens its list with the owner selected; esc goes back. On
the pods list, `l` and `p` ask which container when a pod has several.

CPU and MEM come from `kubectl top pods` every `ui.metrics_every` seconds
(15) and show `45m ███░░ 62%`: usage against the summed limits, or the
requests (`~62%`) when not every container has a limit. Yellow from
`ui.metrics_warn` (70), red from `ui.metrics_crit` (90). Without
metrics-server they show `N/A` and the list keeps working.
%CPU/R, %CPU/L, %MEM/R and %MEM/L follow, as in k9s: usage against the
summed requests and limits, `n/a` when a pod has none. The /L columns use
the same colors; /R turns yellow above 100. Narrow panes drop them first.

`:nodes` shows NAME, STATUS, ROLES, AGE and VERSION like `kubectl get
nodes`, plus CPU and MEM from `kubectl top nodes` against the
allocatable. Without metrics-server those two columns are left out.

**Workloads.** `S` scales (on a pod, the deployment or statefulset that
owns it). `r` runs `kubectl rollout restart`. `i` sets images: a popup
lists every container and init container; only the changed ones are sent,
after a confirmation showing `old → new`. Jobs show status, completions
and duration (`enter` lists their pods). Cronjobs show the schedule and
last run; `t` runs one now. `:events` (`:ev`) lists events oldest first.

**OLM and OpenShift.** `:sub` Subscriptions (`enter` jumps to the
installed CSV). `:csv` ClusterServiceVersions with a colored PHASE
(`enter` shows what the CSV owns). `:ip` InstallPlans (`a` approves a
Manual plan). `:catsrc` CatalogSources, `:og` OperatorGroups. `:crd`
CRDs (`enter` lists their custom resources). `:rt` Routes (HOST as a
URL), `:proj` projects. Picking an OpenShift context takes that context's
namespace (the kubeconfig field, or the first part of an `oc` name
`namespace/cluster/user`).

### Owner tree, multi-pod logs, Helm

**Owner tree** (`X`, `:xray <kind> [name]`). Kinds: deploy, sts, ds, rs,
job, cronjob, pod, svc. `space` folds a node, `+` / `-` expand / collapse
all, `/` filters by name keeping the path. `enter` jumps to the node's
table (a container opens its log) and back returns. `esc` leaves the tree
for the list it was opened from (home, when it was opened from home).
`d` describes, `y` shows the YAML, `M` follows the logs of every pod
under the node.

**Multi-pod logs** (`M`, `:logs`). Covers the pods of the selected
workload or service (its selector) or a pod's siblings, or
`:logs app=web`, `:logs "tier in (a,b)"`, `:logs ^web- --since=10m -c app
--tail=50`. `:logs sts kafka` is not a StatefulSet: without `=` it is a
pod-name pattern. Streamed (`kubectl logs -f` per pod, lines batched
about ten times a second), so a busy pod loses no lines. New pods are
looked for every `logs.multi_every` seconds (2). Bounded by a ring of
`logs.multi_max_lines` (5000). `/` filters (text or regex); `m` marks the
current line. Across namespaces, lines are prefixed
`namespace/pod/container`.

**Helm** (`:helm`, `:helm all`). Columns: NAME, REVISION, STATUS, CHART,
APP VERSION, UPDATED. `enter` previews the values read-only, `V` computed
values, `M` manifest, `N` notes, `t` history as a table (`●` current
revision). `v` (or `e`; also from the `enter` preview) opens the release's
user-supplied values in the editor; if you save a change, k2 shows the upgrade preview
(values and manifest diff), then a red popup confirms. Values are written with 2-space indent; if a later edit still matches the cluster, k2 reopens the last file you saved (comments and key order included). Without the helm CLI
`v` just previews. In the history
`space` marks a revision and `D` diffs it with another (or the selected
one with the current one), per resource plus user values.

`A` installs a chart and `u` upgrades the selected release: a form for
the release name, chart (catalog names first, then `helm search repo`),
version, namespace (with create-if-missing) and values file (pick a path,
or `enter` on the values row to edit it in the editor). Chart defaults is a read-only `helm show values`
preview (`esc` returns to the form) and never overwrites the values file.
While the chart field is
focused, a compact list under it shows matching catalog charts (or the
full catalog when the field is empty) plus matching `helm search repo`
results as you type. `tab` and `shift+tab` cycle those suggestions and
fill release, namespace, create-ns and default values, unless you edited
those fields yourself; `j`/`k` and `↑` `↓` move between form fields in
navigation mode, and `enter` on a text row starts edit (`enter`/`esc`
leave; `q`/`j`/`k` type as text). k2 adds and updates that chart's Helm repo when needed. Istio
installs `istio/base` then `istio/istiod` in `istio-system`. The built-in
catalog (istio, sealed-secrets, metallb, argocd, cert-manager,
metrics-server, kube-prometheus-stack, kafbat) is overridable under
`helm.charts` in `~/.k2/config.yaml`. Built-in catalog charts are not
pinned: before install, k2 runs `helm repo add … --force-update` and
`helm repo update`, so an install without a version gets the newest
stable chart at that moment. Installed releases are not auto-upgraded.
Pin a chart with `version` under `helm.charts`. `:helm u` fills the chart
from the catalog or a repo search (never a name-version string); if it
cannot, the chart row is required and editable. Version stays at the
current release (never auto-changed). A status next to it says `up to date`
or `newest … available`; `enter` on the version row lists repo versions
(newest first, pick with `enter` and stay on the form). `ctrl+s`
(`keys.form_submit`) is save and preview from any row, including from
edit; `enter` does not submit. `esc`/`q` in navigation cancel the form; in
edit they only leave the field (`q` types).
Locked upgrade fields (release, resolved chart, namespace) show in the
theme warning color with a `locked` suffix. The confirm shows current → chosen version. OCI charts
use `helm show chart`; a failed lookup shows `latest: unknown`. For `sealed-secrets`, the form shows a master-key path (from `helm.charts.sealed-secrets.master_key_path`, or pick one with `ctrl+p`; the last picked path is remembered in `~/.k2/state.json` and prefilled next time, the config path still wins, and clearing the field forgets it); k2 runs `kubectl apply -f` on that Secret YAML before `helm install`. Preview with `helm template` (for an
upgrade, a per-resource diff against the current manifest, plus a colored
diff of the user-supplied values; for an install, those values are shown as added). A red popup
names the context, release, chart and namespace. On success k2 stays on
the helm list and shows a popup with the revision, status and notes
(`esc`, `q` or `enter` closes it). A failed install or upgrade shows the
helm error in a red popup. `N` still opens a release's notes full-screen.
`:helm install NAME CHART [-n NS] [--create-namespace] [-f FILE] [--version V]`
and `:helm upgrade …` prefill the same form. `r` rolls back (to the
previous revision from the list, to the selected one from the history)
and `ctrl+d` uninstalls. Install, upgrade, rollback and uninstall need
the helm CLI (`helm.binary`) and ask in a red popup. Read-only mode (`R`)
blocks those and `e`.

**Kind** (`:kind`, `E`, `:kind create [name]`). A stack of full-width
cluster cards from `kind get clusters` (`j`/`k`, arrows and tab move up
and down; the list scrolls if there are more cards than fit). Each card
uses the pulse look: an even tinted rectangle, no border, a tone-colored
left edge (`▎`), equal-width count tiles with thin digits, and thin health
bars under the tiles (nodes under control-plane and workers, pods under
pods, with ready/total in the label, e.g. `pods 12/14` or `pods 14`).
Unhealthy or stopped cards turn yellow or red; the selected card uses the
pulse accent on the name. Kubernetes version sits in a column under the
tiles; while a cluster is still creating, k2 shows the requested node
image tag if it is known, and omits the field otherwise. On a wide pane
k8s, CPU and RAM sit in columns; a narrow pane stacks them, and a very
narrow pane falls back to text counts. Node counts and the version come
from `docker ps` (control-plane / worker labels). Pod counts are fetched
in the background per running cluster (`kubectl get pods -A`, shown as
`14` when every pod is ready or `12/14` otherwise, and `—` while loading
or if the cluster is stopped). Uptime, CPU in cores with the share of all
host CPUs (`1.4c (7%)`; docker counts 100% per core, so the value color
follows the host share) and a history chart covering `pulse.history` (two hours by default), plus RAM usage,
percent and a matching chart, come from `docker stats` (cluster `MemPerc`
is the sum of the node containers; stopped clusters and narrow panes
show the text only), plus installed catalog charts (wrapped onto extra
lines). A `↔ registry proxy` or `↔ direct` row shows whether that cluster's
containerd drop-in points at the registry proxy (probed from a running node;
omitted if unknown). Then the kubeconfig path. Status uses square icons (`■` running, `□`
stopped). The active cluster shows `⬢ active` next to its name on the left
of the name line, and a filled hexagon (`⬢`) in the top-right corner, one
space from the right edge; other cards show just the name on the left and an
empty hexagon (`⬡`) on the right. `space` uses a ready cluster in the pane;
A deploying or deleting card keeps elapsed time, the current step
(creating cluster, wiring registry, installing charts), registry cache
state and the last log line, in the same style. `enter` opens live
control-plane logs (`docker logs --tail 200 -f
<name>-control-plane`; `esc` returns to the tiles), or the job log of a
deploying / failed / deleting cluster. Re-opening this view shows the last
snapshot at once; stats, pod counts, catalog charts and the registry-proxy
row refresh about every
15 seconds while the view is open, and `r` refreshes immediately. `A` opens the
create form (defaults: name `k2`, one control-plane, no workers). The config field is prefilled with a generated Kind YAML the cluster will
use and stays in sync with the form; `enter` on the config row opens it in the editor and
those edits (node counts and image) flow back into the form (a custom
file wins over the generated topology). The
generated YAML ends with a kubelet patch (`serializeImagePulls: false`,
`maxParallelImagePulls: 4`) so one big image does not block the other
pods on a node; delete or change it in the editor and k2 leaves it be.
New clusters only. The image field defaults to the newest
of the five latest stable `kindest/node` tags fetched from Docker Hub, and
a list of those tags sits under the input (`tab` / `shift+tab` cycle, or
type a custom image; offline, the field stays blank and kind uses its own
default). Checkboxes pick starter charts from the Helm catalog; a checked
row shows the latest chart version once the repo is queried (unchecked
rows stay `no`, except `sealed-secrets` still shows a master-key path). `V`
(`keys.kind_chart_version`) on a highlighted chart opens a version field
(`tab` completes from the repo); that version is passed as `--version` and
shown in the confirm. istio uses the istiod version for both `base` and
`istiod`. A checked
chart gets an indented `namespace` row under it, prefilled from the
catalog, so you can type another one (k2 installs there with
`--create-namespace` and shows it in the red popup). `v` on a chart row
opens its values in the editor (catalog defaults, or a `# custom values`
stub), marks the row `(values)`, checks the chart, and passes those
files to Helm (`-f` catalog defaults first, then custom values). On `sealed-secrets`, `m` opens the same path picker as Kustomize `p` for a master-key YAML (`helm.charts.sealed-secrets.master_key_path` is the default; the row shows `yes · ~/secrets/master.yml` when a path is set), and k2 applies that file with `kubectl` before `helm install`. Forms start in navigation: `j`/`k` and arrows move, typing does not enter
fields, `enter` on a text row starts edit (`enter`/`esc` leave; `q`/`j`/`k`
type as text), and `esc`/`q` cancel. `enter` on a chart row toggles it; on the config row it opens the editor. `ctrl+s`
(`keys.form_submit`) is save and preview from any row and asks in a red popup (`esc`/`q` returns to the form, `n` cancels), then a `deploying` tile appears at once and k2
streams `kind create cluster --kubeconfig ~/.kube/k2` (or
`~/.kube/k2-<name>`) into a job log. `enter` on a deploying or failed
tile opens that log (it follows the bottom unless you scroll up; `esc`
returns to the grid without cancelling the job). On success the pane
switches to `kind-<name>` and selected charts install one after another
(Helm repos added first; MetalLB gets an IPAddressPool from the kind
Docker network). `space` on a ready card uses that cluster if its
kubeconfig exists; `enter` on a running card switches to it and opens
`:pods` right away (`q` goes back to the cards); on a stopped card it
follows the control-plane container logs, and on a deploying, deleting or
failed one it opens the job log. `s` stops a running cluster
(`docker stop` on all its node containers, after a short `y`/`n`
confirm) or starts a stopped one, and the card updates as soon as it
finishes. The create form refuses a name that is already a kind cluster
(`cluster "k2" already exists`; `A` suggests `k2-2` when `k2` is taken),
and a failed create never covers a live cluster's card.
`e` opens a checklist of catalog charts
(already-installed ones are checked, their `namespace` row shows where they
live and is read-only). Installed catalog charts with a newer repo version
get an `↑` marker; `u` (`keys.kind_chart_upgrade`) marks them to upgrade to
that newest version (the red confirm lists current → newest). There is no
version typing on an existing cluster. `v` edits values the same way. On an installed chart
it opens the deployed values (`helm get values`) in the editor; if they really
change (compared as YAML), the row says `upgrade` instead of `yes`, and
reverting clears it. A values-only upgrade still runs `helm upgrade` without
`--version`, so the chart also moves to the newest in the repo unless
you pin `version` under `helm.charts`. `m` on `sealed-secrets` picks a master key the same way as create, and
a red popup confirms installs, value or version upgrades of already-installed
charts, and uninstalls, with the same live tile and log (istio
uninstalls istiod first, then istio-base). `ctrl+d` deletes the cluster
and the k2-managed kubeconfig only; it is blocked while that cluster is
still deploying or deleting. If the deleted cluster was the pane's
active one and exactly one remaining kind cluster has a usable
kubeconfig, the pane switches to that cluster. `r` refreshes the grid
and node states without dropping in-flight jobs, and clears finished or
failed job overlays. The 15s background refresh also re-reads container
state, so a cluster stopped outside k2 (`docker stop k2-control-plane`)
turns `stopped` on its own. Also listed on the home screen. Needs
the kind CLI (`kind.binary`, default `kind`) and docker; starter charts
also need helm. Read-only mode (`R`) blocks create, delete, start/stop
and chart edits.

**Registry proxy** (`p` in `:kind`). A shared image cache for every kind
cluster, built on `rpardini/docker-registry-proxy:0.8.0` (pinned, `:latest`
breaks docker.io token auth). `p` works even with no
clusters: it asks, makes sure the `kind` Docker network exists, then runs
`k2-registry-proxy` there (or starts it if it is stopped). Cached layers
and the proxy CA live in `~/.k2/kind-cache` (`cache/`, `ca/`), so they
survive restarts and new clusters. Its nginx timeouts are 1200s with
request buffering off, so multi-GB layers are not cut mid-pull (a proxy
started before needs `ctrl+d` and `p` to pick that up). The proxy gets its own card with a
`↔ registry proxy` badge (status, live uptime, cache size on disk,
registries); `enter` follows `docker logs --tail 200 -f`, `ctrl+d` removes
the container and keeps the cache dir, and deleting a cluster never
touches it. `s` on the proxy card stops it (asks) or starts it again.
The cache size comes from the host directory, or from
`docker exec k2-registry-proxy du -sk /docker_mirror_cache` when the
container's root-owned folders can't be read. To clear it from the shell:

```sh
k2 kind-cache clean cache   # cached layers in cache/ only; the CA stays, wired clusters keep trusting the proxy
k2 kind-cache clean ca      # the proxy CA in ca/ only (a new one is made on the next proxy start)
k2 kind-cache clean all     # both
```

It prints what it cleared and how much it freed (`cleared cache (1.2 GiB)`).
`ca` and `all` refuse while the proxy runs (stop it with `s` first). Files
the container wrote as root are removed through docker
(`docker exec` into the running proxy, or a throwaway `docker run` of the
proxy image) when the host user can't delete them. The create form has a `registry cache` toggle (`yes` when the
proxy is running). With `yes`, k2 starts the proxy container at the beginning of create
(in parallel with `kind create cluster`) if it is not already running,
then after the nodes exist connects it to the kind network if needed,
copies the CA into each node's trust store, and writes a containerd
drop-in with `HTTP_PROXY` / `HTTPS_PROXY` / `NO_PROXY` (localhost, cluster
ranges, the kind subnets and node names) and restarts containerd, before
charts install. Private registries still work with regular
`imagePullSecrets`. Change it under `kind.registry_proxy` (`image`,
`container`, `cache_dir`, `registries`).

### Favorites, pulse, Kustomize, kubectl, viewers

**Favorites** (`b`, `:fav`). `enter` or `1`-`9` jumps. `a` pins the
focused pane's context, namespace and view, `x` unpins. `K` / `J`
reorder. `favorites:` in the config adds fixed entries on top.

**Favorite commands** (`B`, `:cmds`). Type a command in the `:` line and
press `ctrl+s` to save it without running it, e.g.
`logs app=web -c main --since=15m`. `:cmds add <command>` does the same.
`B` opens the list, shared by every context. `enter` or `1`-`9` runs the
command as if you typed it after `:`, so read-only mode (`R`) blocks the
same commands it blocks when typed. `a` saves the last command you ran,
`e` edits the text, `n` sets a label, `c` clones the selected entry (a
config one too) as an editable copy at the end, `x` removes, `K` / `J`
reorder. The popup grows with the terminal; what still does not fit ends
in `…`. `:cmds <label, number or part of the command>` runs one directly,
and `tab` completes the names. `favorite_commands:` in the config adds
fixed entries on top:

```yaml
favorite_commands:
  - {name: web logs, command: "logs app=web -c main --since=15m"}
  - {command: "xray deploy web"}
```

**Pulse** (`:pulse`). A cluster health row and a 4x3 resource tile grid,
refreshed every `ui.refresh_every` seconds. The cluster row shows the kube-apiserver version and cluster age
(the age tile hides when it cannot be read), nodes ready/total (pressure and NotReady
flagged), CPU and memory requests vs actual usage (overcommit is marked),
warning events in the last hour (`warnings 1h`) with the top reason, container restarts in
the last hour (`restarts 1h`) with the worst pod named, PVC Pending/Lost (`pvc issues`), TLS secrets expiring
within 30 days (`tls expiry < 30d`, yellow even when due today), API `/readyz`, and on OpenShift, degraded or progressing
ClusterOperators. Tiles that the current RBAC cannot list degrade to a
dash or hide. Below that: pods, deployments, statefulsets, daemonsets,
jobs, cronjobs, persistent volumes, PVCs, HPAs, ingresses, network
policies and service accounts. Each resource tile has thin line digits on
a tinted block, a delta since the last refresh, a 30-minute sparkline and
a health bar (ready / desired or bound; kinds without a health notion stay
neutral). Unhealthy tiles turn yellow or red. CPU and memory sit under
the grid as block-character area charts (against limits when
metrics-server is there), covering `pulse.history` (two hours by default).
k2 samples the current context in the background so those charts are
already filled when you open pulse. `tab` / arrows move, enter opens that
list filtered to every matching item (all pods that restarted in the last
hour, all expiring certs, and so on), sorted by severity where it applies.
The filter survives refreshes until `esc` (or `/`). In all namespaces (`0`) the
resource tiles show cluster-wide totals; the cluster row is always
cluster-wide.


**Kustomize** (`K`). Every file and directory is listed (only `.git`,
`node_modules` and `vendor` are skipped). A green square marks
kustomizations. A plain YAML file has no square; `A`, `D` and `ctrl+d`
use `kubectl -f`. Other files are dimmed. `s` scans for kustomizations.
`p` jumps to a typed path with shell-like `tab` completion. `e` / `enter`
opens a file in the editor. `.` opens the folder in a new VS Code window (`code
.`): the directory you browse, or the selected kustomization in the `s`
list. k2 keeps running. `editor.open_folder` sets the command (default
`code`); if it is not in `PATH` k2 says so.

`A` apply, `D` diff, `ctrl+d` delete act on a green-square row or a plain
YAML file. Apply and delete ask first, naming the path, context and
object count. From a diff, `A` applies that same kustomization. After a
delete k2 shows `waiting for N to terminate…`. If a diff or apply fails
because a namespace does not exist, a popup offers to create it and
re-run (`y`; default no). Read-only mode skips that and leaves the
error. The summary ends with `── exit N · done|failed|differences ──`,
and the cursor stays on the same entry across runs and rescans.

**kubectl view** (`U`). Runs any kubectl line against the pane's target.
The prompt shows `◉ context · namespace` (red with ☠ on production) and
colors the line as you type. `tab` completes, `ctrl+o` cycles the output
(default, wide, yaml, json, name), `ctrl+j` adds a jq filter. `↑` and
`↓` walk commands you already ran, also from earlier sessions (last 100,
in `~/.k2/kubectl-history`; `↓` past the newest brings back what you were
typing). `~` in paths expands to your home directory
(`apply -f ~/secrets/master.yml`, `--kubeconfig=~/.kube/config`); quoted
values stay as typed. The result header shows exit code, outcome and
duration.

**Text viewers** (logs, describe, YAML, events, command output). `w`
toggles wrap (`ui.wrap`), `/` searches, `g` / `G` go to top / bottom
(`G` resumes tailing), `v` opens the text in the editor.

On a resource's YAML (`enter`) or describe (`d`), `r` refreshes it every
`ui.watch_every` seconds (2 by default) until `r` again. The pane's
top-right border shows `⟳ watch 2s` (or a shorter mark if the title is
tight). The decoded and certificate secret views refresh the same way.

On a secret, `x` cycles encoded (the YAML), decoded and, when a value is
an x509 certificate, a certificate view; the pane title names the mode.
The certificate view parses PEM values (chains show every certificate)
and DER ones: subject, issuer, serial, validity with the days left
(expired shows red, under 30 days yellow), alt names, key algorithm and
size, signature algorithm, CA flag, key and extended key usage and the
SHA-256 fingerprint. Other values stay decoded text; private keys are
never expanded. Without a certificate, `x` toggles encoded and decoded.

`T` in a secrets list (all namespaces too) copies the selected secret to
another namespace: pick it from a filterable list, keep or change the
name, confirm with `y`. An existing target asks to overwrite. Server
fields, last-applied and Helm ownership labels / annotations are
dropped; type, data and the rest stay. Blocked in read-only mode.

`I` on a secret (in the list, or in its decoded and certificate views) opens
the seal dialog: `tab` / `↑↓` move between rows, `←→` change a choice, `enter`
goes on. Rows: scope (`strict`, `namespace-wide`, `cluster-wide`; the default
is `sealed_secrets.scope`, `cluster-wide` unless set), certificate, target
namespace, target name and target secret name (all start as the secret's own).
The values are encrypted inside k2 with the same hybrid scheme as `kubeseal`
(RSA-OAEP over a per-value AES-GCM key). The encryption label uses the target
namespace and the SealedSecret's name (strict: `namespace/name`,
namespace-wide: `namespace`, cluster-wide: empty). Target name is the
SealedSecret's `metadata.name`; target secret name is
`spec.template.metadata.name`. It follows target name until you edit it
yourself, and an empty value means the target name. The sealed-secrets
controller names the unsealed Secret after the SealedSecret, so a different
secret name is only informative; a note under the rows says so. The SealedSecret
carries the target namespace, so a secret from a dev cluster can be sealed for
prod.

The certificate row offers `current cluster` (default), every local
certificate from the config, labelled with its context (`sealed_secrets.certs`,
context → path, and `sealed_secrets.cert`, any context), and always `local
file`, so `←→` works even with an empty config. `local file` adds a
`certificate file` row: type a path (`~` works, `tab` completes `.crt` / `.pem`
/ `.cer` files) or press `ctrl+p` for the file picker. The file is read and
parsed when you press `enter`; a missing or invalid file shows the error in
the dialog and keeps it open. The moment the dialog opens, k2 probes the
current cluster in the background and shows the result on the certificate row:
`current cluster (checking…)`, then one option per sealing key found in the
controller namespace, newest first, for example
`current cluster (kube-system/sealed-secrets-key9x2, 2026-08-12, 120d, newest)`
and `current cluster (kube-system/sealed-secrets-keyf4f7b, 2026-02-13, 300d)`.
Each shows the key, its creation date and its age, and the newest is tagged
`newest` and selected by default, so an older key can be picked with `←→`
when only that one is backed up for disaster recovery. The configured
certificates and `local file` follow. When the key Secrets can't be read, the
controller service certificate is the single cluster option, with its date and
age, or `current cluster (controller not found —
enter to pick namespace)` (also: several controllers, lookup forbidden, no
readable sealing key). Typing and switching to `local file` never wait for the
probe, and a local file is used right away. With the cluster selected,
`enter` reuses the probed certificate. A local certificate
picked here is used as is. For the cluster, k2 looks for the controller with
one cluster-wide list of services labelled `app.kubernetes.io/name=sealed-secrets`.
If that is forbidden, finds nothing, or finds several, a filterable namespace
picker opens (type to filter, or type a namespace that is not listed); the
namespace you pick is remembered per context in the k2 state file. When the
controller isn't known yet, `enter` on the seal form opens that picker, and
after you pick a namespace k2 loads its sealing keys and returns to the seal
form with everything you typed kept, so you can still change the scope,
certificate or target. If that namespace has no readable key, the form comes
back with the error on the certificate row, and you can pick another namespace
or switch to `local file`. `esc` in the picker also returns to the form.
`sealed_secrets.controllers` (context → namespace or `namespace/service`) and
`sealed_secrets.controller_namespace` / `controller_name` skip the search. In
the controller namespace k2 lists the sealing key Secrets (label
`sealedsecrets.bitnami.com/sealed-secrets-key`), sorts them newest first by
`creationTimestamp` and uses only their `tls.crt`. If those can't be read it
tries `/v1/cert.pem` through the API server's service proxy. If that fails
too, it falls back to the local certificate for this context, then the global
one. A confirm dialog then asks `generate SealedSecret YAML locally for
ns/name?` and shows the target namespace/name, the scope and the certificate
used (sealing key secret with namespace, creation date, age and `newest` for
the newest key, `controller ns/name /v1/cert.pem`, or the local file, with the
reason when it is a fallback), plus `local preview only — nothing is applied to
the cluster or saved to disk`. This step only encrypts locally, so it is not
styled as a production change even on a prod context. `y` creates the preview: `s` saves it (default
`<name>-sealed.yaml` in the current directory), `Y` copies it, `A` applies it
after a confirmation. Sealing does not change the cluster, so read-only mode
does not block it.

`y` enters copy mode: only the text at full screen, so the terminal's own
mouse selection copies cleanly (k2 never captures the mouse). There `v`
selects lines, `y` copies them, `Y` copies everything (`ui.clipboard`).
The legend still shows `y` copy mode when the pane is zoomed. Error and warning
lines in command output always wrap in full, and `!` opens the last error
for this context in full (plus global errors). In that popup, `c` clears this
context's errors and the global ones; `a` lists every error this session.

**Confirmations.** One centered popup with the full target: deletes and
stopping forwards; Kustomize apply / delete; closing panes and tabs with
the prefix; rollout restart, cronjob trigger, OLM approve, set image;
Helm install / upgrade / rollback / uninstall; on production also scale,
label and annotate. Only `y` runs it; `n`, `esc` or `q` cancel and
`enter` does nothing.

**Read-only** (`R` / `keys.readonly`) blocks mutating actions for the
session (cluster changes, Kustomize apply/delete/edit, opening the folder
editor, shell, custom kubectl submit). Browse, filter, describe, YAML,
logs, diff and context/namespace still work. A lock icon and READ-ONLY
appear beside the logo. Already-running editors, shells and port-forwards
are not revoked.

**In-pane editor and shells.** `editor.command` picks the file editor
(`vi` by default; `nvim -u NONE` is fine). If that binary is missing, k2
tries `vim`, then `nano`, and says so on the status line. All keys go to
the program except `ctrl+arrows` and the prefix (`Z` or `ctrl+a z` zooms,
`ctrl+a x` close, `ctrl+a Q` quit …). If the program in the pane
(editor, pod shell, or `~` term) has turned on mouse reporting, drag,
click and wheel go to it — vim with `mouse=a` selects text like it does
in a normal terminal. As in xterm, turning off any tracking mode turns
reporting off; if a crashed program left it on, run `reset`. Otherwise a drag still copies the pane interior
(no frames or neighbouring panes) into the clipboard (`mouse.shell_select`, default `clipboard`, or `both` / `primary` / `off`), `ctrl+v` or right-click pastes the clipboard, and middle-click pastes the primary selection. Paste sends the clipboard as it is, without an extra Enter at the end. In the logs (one pod or multi-pod) a drag copies the full original log lines: no line numbers, no cut-off `…`, no colors. Multi-pod lines keep the `pod/container` prefix. Copy mode (`y`) already copies the lines that way. While dragging, the highlight covers only the log text of the selected lines, not the line numbers. Dragging past the top or bottom
scrolls a few lines at a time while you hold the button there (moving the
mouse alone does not scroll), and so does the mouse wheel, so a longer log
can be copied. The editor
follows splits and resizes. When the pane is zoomed (`Z`) or is the only
pane, it uses the whole terminal with no k2 frames. Cluster edit opens a
pretty-printed YAML buffer in the editor and applies the object only
when it actually changed. A failed edit leaves its last screen for you
to read. Quitting k2 kills all editors. `ui.editor_inline: false` always
opens the editor as a fullscreen process instead.

### Port-forwards

`ctrl+f` or `F` on a pod, service, deployment or statefulset. k2 reads
ports from the spec and fills the popup; `tab` cycles suggestions. The
`:forwards` list (`f`) shows target, namespace, context, age and REASON.
`ctrl+d` stops one, `D` stops all; a stopped forward is removed and never
restarted. The sidebar shows them too.

Health: k2 reads kubectl's output for failure signals (`lost connection
to pod`, `pods "x" not found`, `connection refused` …) and every
`portforward.health_every` seconds (5, `0` = off) checks the forwarded
pods. A forward whose pod is gone, terminating, finished or not ready is
marked dead with the reason, an error toast and the full error under `!`.

`r` restarts the selected forward with the same ports, kubeconfig,
context and namespace. Service, deployment and statefulset targets are
started again. For a pod, k2 records its top controller (Deployment,
StatefulSet, DaemonSet, Job) when the forward is created and falls back
to it when the pod is gone; for a forward without a recorded owner it
asks the pod, or guesses a Deployment or StatefulSet from the pod name
only when exactly one matches (`guessed owner deploy/kafka-connect`).

`portforward.auto_restart: true` (off by default) does this by itself
after `restart_backoff` seconds (1), doubling up to 30 s, at most
`max_restarts` times in a row (10, `0` = no limit); 30 s alive resets the
count. `↻` marks such forwards, and the TARGET column shows where a
forward goes now (`deploy/kafka-connect → pod/kafka-connect-5d…`). `a`
toggles it per forward.

### What k2 remembers

Session goes to `~/.k2/state.json` (`state_dir`) and comes back on the
next start:

- tabs, names, split layouts, the focused tab and pane
- each pane's kubeconfig, context and namespace, and the namespace `0`
  returns to
- what each pane showed: the pod list, a resource table, a pod's logs, a
  stern view (`:logs` / `M`, same query, lines read again), the forwards
  list or a picker. Describe and YAML come back as their list. The owner
  tree, Helm, pulse and `:kind` come back too, and back from a restored
  stern view goes home. A local terminal (`~` / `:term`) comes back in
  the same split with a fresh shell in the saved working dir and the
  pane's kubeconfig, context and namespace; a pod shell is not restored
- port-forwards: live processes are kept. A dead one is restarted only
  when its own auto-restart is on, or when it has no override and
  `portforward.auto_restart` is true; otherwise it stays on the list as
  dead until `r`
- pinned favorites, favorite commands and the last Kustomize directory
- the last 100 `U` commands, in `~/.k2/kubectl-history` next to the state
  file, so `↑` / `↓` still find them tomorrow

A missing or broken state file never stops k2; it just starts fresh.
`k2 --fresh`, or `:fresh` inside a session, does that on purpose: every
tab and pane is closed and one home pane is left; the focused kubeconfig,
context and namespace stay, and so do port-forwards and favorites. The
next ordinary start then restores that home pane. A `--profile` given
with `--fresh` still opens the profile.

On exit k2 also writes the focused pane's context and namespace into that
pane's kubeconfig (current-context) and prints
`export KUBECONFIG="<that kubeconfig>"` for the shell function.
`k2 env` (or `k2 -e`) does the same from the last saved pane, with no UI.

### Configuration

Every key and UI constant lives in `~/.k2/config.yaml`.
[config.example.yaml](config.example.yaml) is the whole list: each
setting on one line, commented out, at its default. Uncomment a line to
change it. A bad value is skipped.

k2 writes that file on first start if no config exists (a notice says
`created ~/.k2/config.yaml`), and never touches an existing file. If only
`~/.k2/config` exists, k2 reads that instead. The example is built into
the binary and also shipped as `/usr/share/k2/config.example.yaml`.

```zsh
k2 --init-config            # write ~/.k2/config.yaml if it is missing
k2 --init-config --force    # write ~/.k2/config.yaml.new beside an existing file
k2 --check-config           # print every skipped line; exit 1 if there is one
k2 kind-cache clean cache   # clear the registry proxy cache (also: ca, all)
```

A typo or bad value shows a warning and keeps the default. A key that
clashes with another action on the same screen is rejected the same way.
Hints in k2 always name the keys you configured. What each key does is in
[CHEATSHEET.md](CHEATSHEET.md).

**Production vs. a context's color** are two separate settings:

| | `prod:` | `ui.context_themes` |
|---|---|---|
| matches | context names, globs (`*` also matches `/`) or `re:<regex>`, any entry may match | globs on the context name and/or kubeconfig path, first match wins |
| effect | red border, red context and ☠ in the pane title, red ☠ confirmations (also for scale, label, annotate), in every theme | the whole UI uses another theme while the focused pane is on that context |
| default | empty | empty (`theme:` everywhere) |

```yaml
prod: [prod-eu-1, "*prod*", "re:^live-[0-9]+$"]
ui:
  context_themes:
    - {context: kind-kindest, theme: matrix}
    - {context: "*-prod*", theme: dracula}       # * also matches "/"
    - {kubeconfig: ~/.kube/lab.yaml, theme: nord}
  context_strips: true
  context_strip_shimmer: true
```

The theme follows the focused pane and switches without a restart.
`ctrl+t` (`keys.theme`, also `:theme`) opens the list of themes, previews
each one as you move, and writes the choice into `ui.context_themes` for
the focused pane's context, so it sticks. A specific context is placed
ahead of globs. In the `local · kind` view (`kind` / `kindlog`) the popup
edits the default theme instead and writes the top-level `theme` in the
config. ahead of globs. `ctrl+shift+t` is not the binding: terminals use it for a
new tab, and k2 does not see ctrl+shift+letter. One window has one
palette, so all panes show the focused pane's theme. An unknown theme
name or an entry without a context or kubeconfig is ignored with a
warning.

### Themes and look

Dark: `matrix-reloaded` (default), `nord`, `dracula`, `catppuccin`,
`gruvbox`, `tokyo-night`, `kanagawa`, `rose-pine`, `everforest`,
`one-dark`, `solarized-dark`, `material`, `matrix`, `night-owl`, `ayu`,
`monokai`, `github-dark`, `flexoki`, `oxocarbon`, `poimandres`,
`horizon`, `zenburn`, `catppuccin-frappe`, `catppuccin-macchiato`,
`rose-pine-moon`, `tokyo-night-storm`, `moonlight`, `synthwave84`,
`palenight`, `sonokai`, `vesper`, `nord-dark-contrast`, `hacker`.

Light: `solarized-light`, `catppuccin-latte`, `rose-pine-dawn`,
`gruvbox-light`, `tokyo-night-day`, `everforest-light`.

`custom` uses your own `colors:` block.

![every theme in the theme popup](docs/demo/themes.gif)

The sidebar sits as a strip across the bottom by default; `ui.sidebar_position`
moves it to the `top`, or to a column on the `left` or `right`.
In the top or bottom strip the key legend sits on the left under the shortcuts, with one blank line between them when there is room, as two rows: the upper row starts with the view or resource name (`pods`, `secrets`, `contexts`, …) and lists its actions (describe, forward, edit, delete and similar), and the lower row starts with `navigate`; both are written like the pane title, `pods ·` in the pane-frame accent and `navigate ·` dim, with no chip background and padded to the same width. The home pane is labelled `home` (move, enter, back, filter, full, help, quit and similar). Both rows are cut with `…` when they are wider than the space left of the version and forwards columns. The header keeps the height it had with the legend below. On narrow terminals, and for the prefix and repeat legends, the legend stays on its own line below.

![the sidebar at the bottom, left, right and top](docs/demo/sidebar.gif)

```yaml
# ~/.k2/config.yaml (restart k2 to apply; ui.context_themes switch live)
theme: tokyo-night
# theme: custom
# colors:
#   bg: "#1a1b26"
#   muted: "#737aa2"
#   text: "#c0caf5"
#   accent: "#7aa2f7"
#   accent2: "#bb9af7"
#   accent3: "#ff9e64"
#   danger: "#f7768e"
#   ok: "#9ece6a"
#   warn: "#e0af68"
#   bright: "#ffffff"
ui:
  background: transparent   # transparent (default) | theme
  active_border: thick      # focused pane: thick (default) | normal | double
  dim_inactive: true        # mute the other panes' borders and titles (default false)
  context_strips: true      # a fading ■ streak after the pane title, and the context name in the same color (sidebar too), when the tab has 2+ panes
  context_strip_shimmer: true  # a highlight sweeps the focused pane's streak in a loop
  logo: wordmark             # wordmark (default) | mountain
  logo_title_color: context # logo color: green | accent | context (default)
  logo_twinkle: true        # wordmark twinkles, mountain sweeps from the base up to the peak; false keeps it still
  error_ttl: 24h            # drop session errors this old (0 or off disables)
  sidebar_position: bottom  # bottom (default) | top | left | right
  forward_scroll: true      # scroll long forwards instead of cutting them
```

- Colors are the themes' official ones, with a few tweaks for contrast
  (the selected row stays at least 4.5:1, dimmed text and the accent at
  least 3:1, production is always a red).
- `background: transparent` keeps the terminal background; `theme` paints
  the whole screen. Light themes paint by default; forcing `transparent`
  on them shows a one-time hint. In the `ctrl+t` popup, `b` switches the
  background live; `enter` saves it to `ui.background` with the theme,
  `esc` restores both.
- `active_border: thick` with `dim_inactive: true` makes the focused pane
  stand out best. A production pane stays red with ☠ either way.
- When a tab has two or more panes, each pane gets a short fading streak of ■
  after the title on the top of its frame, even if they share a context, and the
  context name in the title uses the same color (`ui.context_strips`, on by
  default), and the context name beside the logo in the sidebar follows the
  focused pane. A production or unreachable context keeps its warning color
  there: a production pane's streak and title context are red too, and
  when a tab has two or more different production contexts, each gets
  its own shade of red, used for its frame, streak, title, sidebar
  context and logo. A single pane has no streak. Panes on
  the same context share a color. The colors come from the active theme,
  so they stay consistent as you move, and they are not the colors of
  each context's own theme. `ui.context_strip_shimmer` (on by default)
  sends a brighter cell along the focused pane's streak and loops
  without a pause.
- The sidebar leads with the logo and `kubectl, elevated`, then the
  focused context with a health hexagon, the kubeconfig path and the
  namespace, then the actions as accent key chips with dim labels, one
  per line. `ui.logo: wordmark` (default) is the pixel `k2`; `mountain` is a
  tall pixel mountain with `k2` and the tagline under it.
  Where the mountain does not fit, the wordmark is shown. `ui.logo_title_color`
  is `green`, `accent`, or `context` (default). `context` paints the pixel `k2`
  with the focused pane's streak color, and falls back to accent when streaks are
  not shown (one pane, or `ui.context_strips: false`). With streaks shown, a
  focused production context paints it in that context's red shade, and
  an unreachable context paints it red. With
  `ui.logo_twinkle` (on by default), the wordmark twinkles and the mountain
  sweeps a highlight from the base up to the peak, then pauses and repeats
  (`ui.logo_twinkle: false` or `ui.animations: false` keeps it still).
  `ui.error_ttl` (default `24h`) drops session errors that old (`0` or `off`
  turns this off). The home errors tile, `!` hint and last-error popup are
  scoped to the current context, plus context-less `global` errors; `a` in the
  popup lists every context. Cluster errors older than the cluster itself are
  dropped so a recreated cluster starts clean. Under that,
  when it fits, are `k2`, `kubectl`, `k8s server` and (when readable)
  `ocp` versions of the focused context, fetched in the background
  (`ui.cluster_info: false` hides them). If the API answers but the
  version cannot be read, `k8s server` shows `unknown` rather than
  `unreachable`. The big logo and the cluster info are dropped first when
  the sidebar is short.
- Port-forwards sit at the bottom only when there is one: a green square
  while it is alive, a red square when it is dead. A name wider than the
  sidebar scrolls sideways (wait, then one column every 200ms, then
  loop). Names that fit stay put. `ui.forward_scroll: false` or
  `ui.animations: false` cuts them with `…`. The top and bottom strip
  scroll the pod name the same way.
- `ui.sidebar_position` puts the sidebar as a strip across the `bottom`
  (the default) or `top`, or as a column on the `left` or `right`. The
  strip is borderless, five rows high (less on short terminals), with a
  short margin on both sides and no rule against the panes. The key-hint
  footer stays under the bottom strip; the tab bar stays above the panes.
  Left, right, top and bottom all use accent key chips, dim labels, and a
  health hexagon on the context (green when the API is reachable). The
  left and right columns show one chip and label per line, with spacing
  between sections and no divider lines. Forwards use at most
  `ui.forward_dock_rows`, the rest as `+N`. Fullscreen (`Z`) hides it. On
  the right everything lines up with the right edge and the keys come
  after the names.
- Pane titles show the context next to the view (`1 kind-kindest ·
  all/pods`), plus the kubeconfig's short name when it is not
  `~/.kube/config`. The line under `k2` is always `kubectl, elevated`.
- Resource lists that k2 does not customize use the same columns as
  `kubectl get` (server-printed table, including Ready on cert-manager
  certificates). Custom k2 tables stay as defined. If that table print is
  unavailable, CRD `additionalPrinterColumns` are a fallback when
  readable.

### Kubeconfig picker

`C` lists the files in `~/.kube`. When the pane is wide enough, the
highlighted file gets a borderless tinted details card on the right (tone edge from the API status: green if reachable, red if not, yellow while unknown) that follows the
selection. Per context (the current one first):

- cluster, server (long URLs cut in the middle), default namespace, user
- auth type: bearer token, OpenShift `oc login` token (`sha256~…`), client
  cert, exec plugin (with the command name), auth-provider, basic, none
- whether the token / cert / key is there, and whether it is still good:
  JWT `exp`, client cert `NotAfter` (`valid until …`, `expired …`,
  `unknown`). Local only, no signature check. `oc login` tokens and exec
  plugins have no local expiry, so they say `unknown`
- two live signals, kept apart on purpose:
  - `api`: does the server answer at all (`GET /version`, no credentials).
    Any HTTP answer, 401 and 403 too, is `reachable`. DNS, TLS, refused or
    timeout is `unreachable` with a short reason
  - `access`: `GET /api` with the context's own credentials. `auth ok ·
    <user>` (green), `401 unauthorized / expired` (red), `403 forbidden`
    (yellow), `exec failed` (red), or `unknown`. An expired token on a live
    API is `reachable` + `401`

Checks run in the background with a 3 s timeout per request, start about a
quarter second after the cursor stops, run at most four at a time, and are
cached per file and context for `ui.kubeconfig_ttl` seconds (60). Scrolling
never waits for them. `r` rechecks the highlighted file (`keys.kubeconfig_refresh`).
`ctrl+d` (`keys.delete`) deletes the highlighted file after a red confirm
(path and contexts; default no), then the list refreshes. `~/.kube/config`
and a kubeconfig used by any open pane cannot be deleted (a status message
says so). Read-only mode (`R`) blocks it.
Exec plugins are run with no stdin and a 3 s timeout, the way kubectl would;
`ui.kubeconfig_live: false` turns every live check (and so the plugin runs)
off and keeps the local details. `ui.kubeconfig_pane: false` brings back the
plain list. Tokens and keys are never shown.

`ctrl+l` (`keys.login`) on a file is the same login as in the context
picker: same box, same code, but aimed at the highlighted file and its
current context. After it, the cache for that file is dropped and the live
checks run again.

### Token lifetime

Under the cluster info the sidebar shows how long the focused context's
token stays valid: `token    ████████▌░░░ 5h12m`. The bar shrinks live
(computed locally, no API calls) and turns yellow below `ui.token_warn`
(25%) or under an hour, red below `ui.token_crit` (10%) or under 15
minutes, then `expired` with `^l or :login` on the next line. A token
the API rejects, with no expiry of its own (a random string pasted into
`:login`), says `invalid` with the same hint.

When the login is the problem, k2 says so. A resource command such as
`:certs` or a list that fails with a 401 shows `not logged in: token
expired, press ^l or :login` in red. An unreachable cluster shows
`cannot reach cluster: connection refused` (or `timed out`, `no such
host`). `unknown resource: <name>` appears only when the cluster answered
and has no such resource.

If a pane's kubeconfig file is deleted (say, by `kind delete`) or its
context disappears from it, the header and home card turn red with
`kubeconfig removed` or `context removed`, pods and nodes read `gone`, and
`C pick a kubeconfig` hints the way out. The pane is not switched.

`ctrl+l` or `:login` opens a box: paste the new token and it replaces
that user's `token` in the kubeconfig (or rewrites `tokenFile`, when that
is where the token lives). The token is not printed afterwards. In the
kubeconfig picker it targets the highlighted file instead.

| credential of the context's user | sidebar |
|---|---|
| OpenShift `oc login` token (`sha256~…`), OCP 4.6+ | bar from the user's own `useroauthaccesstokens` object |
| JWT bearer token with `exp` | bar from `exp` |
| token the API rejects, with no expiry of its own | `invalid`, and the login hint |
| token without a known expiry, client certificate, exec / auth-provider plugin | nothing |

For OpenShift k2 asks the cluster once in the background (5 s timeout),
and again when the context changes or the kubeconfig gets a new token, so
after `oc login` in another terminal the bar starts over by itself. When
the cluster sets `inactivityTimeoutSeconds`, k2 adds `idle limit 8h00m`
under the bar. The token itself is never printed, logged or passed to
kubectl; k2 keeps only a hash of it in memory. `ui.token_bar: false`
turns it off.

### Requirements

- Linux, `kubectl` on `PATH`; Go 1.24 or newer to build.
- Optional: `vim` (viewing and editing), `jq` (the kubectl view's filter),
  `ss` or `lsof` (finding what holds a local port), `helm` (for Helm
  install, upgrade, rollback and uninstall), metrics-server (CPU / MEM
  columns and pulse).

### Development

```
make build       bin/k2
make install     $(go env GOPATH)/bin/k2
make test        no cluster needed
make bench       hot-path benchmarks (short; set benchtime=…)
make perf        frame-budget and leak tests
make rpm / deb   packages in dist/
make rpm-install build and install the rpm with dnf
make demo        the README GIFs (needs vhs)
```

```
example.go          embeds config.example.yaml (written on first start)
cmd/k2/             main: runs the UI, prints the export line, --version, --init-config, --update, kind-cache, env
internal/ui/        Bubble Tea model, views and key handling
internal/config/    ~/.k2/config.yaml, key bindings and key parsing
internal/theme/     color palettes
internal/layout/    the split tree of a tab
internal/state/     state.json
internal/kube/      kubectl-backed cluster access
internal/forward/   detached kubectl port-forward processes
internal/kustomize/ kustomize directory browsing and apply/diff/delete
internal/shell/     the command runner (real and fake, for tests)
docs/demo/          the GIF tapes and their setup
tools/demo/fakekube the fake kubectl, helm, kind and docker the GIFs are recorded against
packaging/          rpm spec and deb control
```

## License

k2 is written by Wojciech Konsek and licensed under the
[Apache License 2.0](LICENSE); see also [NOTICE](NOTICE).

k2 owes a lot to [k9s](https://github.com/derailed/k9s); if you have not
tried it, do.
