# OOPS
> Kubernetes Is All You Need

<img src="web/public/icon.png" width="120" alt="OOPS logo">

OOPS is a Kubernetes PaaS where **humans and AI Agents are equal first-class operators**. Deploy applications, manage multiple clusters, run sandboxed commands, and configure domains — all from a clean web UI, or driven programmatically through the built-in MCP server (`/mcp`), OpenAPI, or the bundled [OOPS CLI Skill](skills/oops/SKILL.md).

[中文](docs/README.zh.md)

[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/oops)](https://artifacthub.io/packages/search?repo=oops)
[![React Doctor](https://www.react.doctor/share/badge?p=oops&s=84&w=232&f=60)](https://www.react.doctor/share?p=oops&s=84&w=232&f=60)

![Applications](snapshots/applications.png)

## Why OOPS?

KubeSphere, Rainbond, and ArgoCD each solve a real slice of the Kubernetes problem — and each one assumes a **human** is the only operator. OOPS keeps the human experience intact and lets Agents drive the same platform through the same surface:

| Project | Built for | How OOPS differs |
|---|---|---|
| **KubeSphere** | Platform teams building enterprise IDPs through plug-in ecosystems | Small, focused surface — same actions usable from UI or API, no plug-in framework to navigate |
| **Rainbond** | Developers who don't want to learn Kubernetes | Same simplicity for developers, plus a programmatic surface so Agents can drive the platform too |
| **ArgoCD** | GitOps pipelines reconciling Git → cluster | Humans or Agents can deploy from Git, a ZIP code archive, or a prebuilt container image — Git is supported but not required |

## Features

| Area | Capabilities |
|---|---|
| **Build & Deploy** | Deploy from Git, ZIP archive, or prebuilt container image (no build); repo/inline Dockerfile; optional Buildah layer cache; live per-step SSE logs; one-click rollback |
| **Runtime & Config** | Per-env CPU/memory limits, replicas, health probes, ServiceAccount, node affinity, and cron restarts; ConfigMaps, Secrets, file mounts, and dotenv import/export |
| **Observability & Alerts** | Live & downloadable pod logs, browser terminal, pod file editor, K8s events, Prometheus usage charts, and Feishu pipeline/resource alerts |
| **Agent Automation** | Built-in stateless MCP server (`/mcp`), `/openapi/**` REST API, and self-updating [CLI Skill](skills/oops/SKILL.md) sharing personal access tokens and UI permissions |
| **Sandboxes** | Isolated K8s workspaces (similar to [OpenSandbox](https://github.com/alibaba/OpenSandbox)) for one-shot commands or long-lived instances with browser/API terminals |
| **Multi-Cluster** | Manage multiple clusters side by side, inspect node utilization/allocation, toggle node scheduling, and migrate apps across namespaces |
| **Domains & Access** | Environment-scoped & wildcard domains, auto/custom TLS, per-host HTTP Basic Auth, owner/collaborator RBAC, and Feishu OAuth with offboarding sync |
| **IDE & Assets** | Optional code-server IDE instances for Git apps and S3-backed static asset management |

## Connect AI Agents

Generate a personal access token in **Settings → Profile**, then connect your AI client directly to OOPS's built-in stateless Streamable HTTP MCP server:

```bash
claude mcp add --transport http oops https://oops.example.com/mcp \
  --header "Authorization: Bearer $OOPS_TOKEN"
```

Configuration snippets for **Cursor**, **Codex**, **VS Code**, and other MCP clients — along with the full tool list and `/openapi/**` reference — are built into the UI under **Help → MCP** (`/help/mcp`) and **Help → OpenAPI** (`/help/docs`). Prefer a CLI workflow? Use the self-updating [OOPS CLI Skill](skills/oops/SKILL.md).

## Requirements

| Component | Required | Purpose |
|---|---|---|
| Kubernetes cluster (1.22+) | Yes | Runtime for applications, pipelines, and IDEs |
| MySQL 8.x | Yes | Persistence for OOPS metadata and multi-server locks |
| Container image registry | For Git/ZIP builds | Pipeline image push / pull and optional layer cache |
| Traefik v3 | No | Ingress, HTTPS routing, and HTTP Basic Auth |
| S3-compatible object storage | No | ZIP source uploads and static assets |
| Prometheus-compatible backend | No | Historical pod CPU/memory usage charts and resource alerts |

## Quick Start

### Try locally in 1 command (k3d / kind)

Spin up a local Kubernetes cluster with a local image registry, install OOPS via Helm, and automatically register the cluster as the `local` environment:

```bash
./scripts/try-local.sh
# Tear down when finished:
./scripts/try-local.sh down
```

### Install on Kubernetes (Helm)

Install directly from the OCI Helm chart (published to GHCR on each release tag) or from `./charts/oops`:

```bash
helm install oops oci://ghcr.io/wellch4n/charts/oops \
  --namespace oops --create-namespace
```

Forward the proxy service (or enable `ingress.enabled=true` in [charts/oops/values.yaml](charts/oops/values.yaml)):

```bash
kubectl -n oops port-forward svc/oops 8080:80
```

### Docker Compose

Pulls prebuilt images (`ghcr.io/wellch4n/oops-backend:latest` and `ghcr.io/wellch4n/oops-frontend:latest`) with a bundled MySQL 8.4 container:

```bash
cp docker/application.yml.example docker/application.yml
# edit docker/application.yml — change secrets and any optional features
docker compose -f docker/docker-compose.yml up -d
```

Open <http://localhost:8080> and sign in with `admin` / `admin123` (override `oops.admin.password` in `application.yml` or `--set config.admin.password=...` in Helm).

<details>
<summary>Other installation options (build Docker images locally / run from source)</summary>

### Docker Compose (build from source)

Bundled MySQL:

```bash
docker compose -f docker/docker-compose.build.yml up -d --build
```

Existing MySQL — edit `database.dsn` in `docker/application.yml` first:

```bash
docker compose -f docker/docker-compose.local.yml up -d --build
```

### Run from source

Requires Go 1.27+ and Node.js 22+ with pnpm.

```bash
# Backend
cp config/application.yml.example config/application.yml
go run ./cmd/oops

# Frontend
cd web && pnpm install && pnpm dev
```

</details>

## More Screenshots

<details>
<summary>View 7 more UI screenshots (domains, app config, pipelines, live logs, pod status, cluster nodes, MCP)</summary>

| Domain Management | Application Config |
|---|---|
| ![domains.png](snapshots/domains.png) | ![app_config.png](snapshots/app_config.png) |

| Pipelines | Pipeline Details & Live Logs |
|---|---|
| ![pipelines.png](snapshots/pipelines.png) | ![pipeline_detail.png](snapshots/pipeline_detail.png) |

| Pod Runtime Status | Cluster Nodes |
|---|---|
| ![pod_status.png](snapshots/pod_status.png) | ![nodes.png](snapshots/nodes.png) |

### Built-in MCP Integration

![mcp_integration.png](snapshots/mcp_integration.png)

</details>

## Documentation

- [How OOPS Works](docs/architecture.md) — build & deploy pipeline flowchart and state machine
- [OOPS CLI Skill](skills/oops/SKILL.md) — agent-ready CLI launcher and end-to-end deploy workflow
- Built-in UI docs — interactive MCP setup (`/help/mcp`) and OpenAPI reference (`/help/docs`)

## License

This project is licensed under the Apache License 2.0. See the [LICENSE](LICENSE) file for details.
