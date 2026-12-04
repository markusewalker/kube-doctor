<p align="center">
  <img src="web/src/assets/logo.svg" alt="KubeDoctor" width="420">
</p>

**Kubernetes Diagnostic Intelligence Platform**

KubeDoctor is a Kubernetes diagnostic platform designed to investigate cluster health, correlate events and resource states, identify probable root causes and provide actionable remediation recommendations.

The goal is to simplify Kubernetes troubleshooting by bringing cluster diagnostics, resource analysis, root cause investigation, and remediation guidance into a unified experience.

---

## Table of Contents

- [See It in Action](#demo)
- [Core Capabilities](#core-capabilities)
- [Architecture](#architecture)
- [Installation](#installation)
- [Getting Started](#getting-started)
- [Security Considerations](#security-considerations)
- [License](#license)

---

## Demo

<p align="center">
  <img src="docs/demo/demo.gif" alt="A tour of KubeDoctor: the dashboard, findings with root causes, the topology graph with a failing pod selected, a before-and-after report comparison, and the clusters page" width="900">
</p>

## Core Capabilities

### Cluster Discovery & Health

- Connect to Kubernetes clusters using kubeconfig.
- Discover cluster information and Kubernetes versions.
- Inventory nodes, namespaces, pods, and deployments.
- Assess cluster and workload health.
- Support multiple Kubernetes environments.

### Intelligent Diagnostics

- Analyze Kubernetes resource states.
- Collect and correlate Kubernetes events.
- Identify unhealthy workloads.
- Detect scheduling and resource allocation issues.
- Identify probable root causes.
- Generate structured diagnostic findings.

### Root Cause Analysis

- Correlate related Kubernetes resources.
- Identify relationships between workloads and infrastructure.
- Analyze event sequences and resource conditions.
- Rank probable root causes based on supporting evidence.
- Provide confidence assessments for diagnostic findings.

### Remediation Recommendations

- Provide actionable remediation guidance.
- Explain why a particular issue occurred.
- Suggest Kubernetes commands and configuration changes.
- Support controlled, approval-based remediation in future releases.

The above capabilities are supported via the KubeDoctor CLI and UI.

---

## Architecture

KubeDoctor follows a modular architecture designed to separate Kubernetes connectivity, resource collection, diagnostic processing, and user interaction.

<p align="center">
  <img src="docs/architecture.svg" alt="KubeDoctor architecture: Web UI calls an HTTP API and the CLI calls the service layer, which drives collectors, diagnostic rules, root cause analysis, remediation and topology against connected clusters, with saved reports in an embedded store." width="900">
</p>

---

## Installation

Each release is published at https://github.com/markusewalker/kube-doctor/releases and the changes for each release are listed in the [CHANGELOG](CHANGELOG/README.md).

### Release binary

Download the archive for your respective OS and architecture from the releases page. To validate, please check it against `checksums.txt` and put `kubedoctor` on your `PATH`:

```bash
VERSION=1.0.0
curl -LO https://github.com/markusewalker/kube-doctor/releases/download/v${VERSION}/kubedoctor_${VERSION}_linux_amd64.tar.gz
curl -LO https://github.com/markusewalker/kube-doctor/releases/download/v${VERSION}/checksums.txt
sha256sum --check --ignore-missing checksums.txt   # on macOS: shasum -a 256 --check --ignore-missing checksums.txt
tar -xzf kubedoctor_${VERSION}_linux_amd64.tar.gz
./kubedoctor --version
./kubedoctor serve
```

The web UI is built into the binary and it uses your kubeconfig.

### Docker

```bash
docker run --rm -p 127.0.0.1:8080:8080 -v "$HOME/.kube/config:/home/nonroot/.kube/config:ro" -v kubedoctor-data:/data mewalker25/kubedoctor:0.1.0
```

Then browse to http://127.0.0.1:8080. The `kubedoctor-data` volume keeps your saved reports. The image runs as a non-root user and listens on all interfaces inside the container, so publish the port on `127.0.0.1` as above. KubeDoctor has no login of its own.

If your kubeconfig points at a cluster on `localhost` (such as kind), the container cannot reach it. Use the binary instead, or a kubeconfig whose server address is reachable from the container.

### Helm

The chart runs KubeDoctor inside the cluster with a read-only ClusterRole:

```bash
helm install kubedoctor oci://registry-1.docker.io/mewalker25/kubedoctor-chart --version 0.1.0 --namespace kubedoctor --create-namespace
kubectl port-forward -n kubedoctor svc/kubedoctor 8080:8080
```

Then browse to http://127.0.0.1:8080. The service is not exposed outside the cluster because KubeDoctor has no authentication; use `port-forward`, or put your own authentication in front of an Ingress.

Useful values (see [values.yaml](charts/kubedoctor/values.yaml) for all of them):

| Value | Default | Purpose |
|-------|---------|---------|
| `persistence.enabled` | `false` | Keep saved reports across pod restarts |
| `image.digest` | `""` | Pin the image by digest |
| `networkPolicy.ingressFrom` | pods in the namespace | Who may connect (needs a CNI that enforces NetworkPolicy) |
| `rbac.create` | `true` | Create the read-only ClusterRole and binding |

---

## Getting Started

### Prerequisites

- Go 1.27+
- Docker
- kubectl
- kind
- Git

### 1. Clone the repository

```bash
git clone https://github.com/markusewalker/kubedoctor.git
cd kubedoctor
```

### 2. Initialize dependencies

```bash
go mod tidy
```

### 3. Create a local Kubernetes cluster

If you don't already have a Kubernetes cluster available:

```bash
kind create cluster --name kubedoctor-dev
```

Verify connectivity:

```bash
kubectl cluster-info
kubectl get nodes
```

### 4. Build KubeDoctor

```bash
go build -o bin/kubedoctor ./cmd/kubedoctor
```

### 5. Run KubeDoctor CLI

Display CLI help:

```bash
./bin/kubedoctor -h
```

Display cluster information:

```bash
./bin/kubedoctor cluster info
```

Run a cluster health assessment:

```bash
./bin/kubedoctor health
```

Generate JSON output:

```bash
./bin/kubedoctor health --format json
```

Diagnose cluster issues:

```bash
./bin/kubedoctor diagnose
```

### 6. Use a specific kubeconfig

```bash
./bin/kubedoctor --kubeconfig /path/to/config cluster info
```

### 7. Run KubeDoctor Web UI

The UI is built with Node.js and embedded into the Go binary, so build it first and then rebuild the binary:

```bash
cd web && npm install && npm run build && cd ..
go build -o bin/kubedoctor ./cmd/kubedoctor
./bin/kubedoctor serve
```

The UI opens in your default browser at http://127.0.0.1:8080. The server listens on localhost only and uses your kubeconfig. It never changes your cluster; the only thing it saves is the reports you choose to keep, in a private file under your user config directory (change it with `--data-dir`). See below what information each tab shows:

- **Dashboard** - cluster health and details
- **Findings** - diagnostic rules, what is wrong, root causes and investigative steps
- **Topology** - how deployments, replica sets, pods and nodes relate, as a graph or a list, with what is unhealthy marked
- **Reports** - save a snapshot of the findings with your notes, reopen it later, and compare two reports of the same cluster to see what is new, resolved or still present
- **Clusters** - list every context in your kubeconfig, warns about potential problems and checks if each cluster is reachable and what it is running

---

## Security Considerations

KubeDoctor is designed with a security-first approach.

Initial design principles:

- Read-only Kubernetes access by default.
- Least-privilege Kubernetes RBAC.
- No unrestricted cluster-admin permissions.
- Avoid unnecessary access to Kubernetes Secrets.
- Secure kubeconfig handling.
- Auditability for diagnostic operations.
- Explicit authorization and approval for future remediation actions.

KubeDoctor should never modify cluster resources as part of its default diagnostic workflow.

---

## License

KubeDoctor is licensed under the [Apache License 2.0](LICENSE). Copyright 2026 Markus Walker.