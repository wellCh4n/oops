# OOPS Helm Chart

[OOPS](https://github.com/wellCh4n/oops) is a Kubernetes PaaS where **humans and AI Agents are equal first-class operators**. Deploy applications from Git, ZIP archives, or prebuilt container images, manage multiple clusters, run sandboxed commands, and configure domains — from a clean web UI or programmatically via the built-in MCP server (`/mcp`), OpenAPI (`/openapi/**`), and CLI Skill.

## Prerequisites

- Kubernetes 1.22+
- Helm 3.8+ (OCI registry support)
- External MySQL 8.x (optional — bundled MySQL 8.4 is enabled by default for quickstart)

## Install

Install directly from the GHCR OCI registry:

```bash
helm install oops oci://ghcr.io/wellch4n/charts/oops \
  --namespace oops --create-namespace
```

Forward the proxy service to access the Web UI, API, and MCP endpoint locally:

```bash
kubectl -n oops port-forward svc/oops 8080:80
```

Open <http://localhost:8080> and sign in with `admin` / `admin123` (override with `--set config.admin.password=...`).

### Install with Ingress and External MySQL

```bash
helm install oops oci://ghcr.io/wellch4n/charts/oops \
  --namespace oops --create-namespace \
  --set mysql.enabled=false \
  --set externalDatabase.dsn="oops:secret@tcp(mysql.example.com:3306)/oops?charset=utf8mb4&collation=utf8mb4_unicode_ci&parseTime=true&loc=Local" \
  --set config.admin.password="change-me" \
  --set ingress.enabled=true \
  --set ingress.className=traefik \
  --set ingress.hosts[0].host=oops.example.com
```

## Upgrade

Auto-generated `jwt.secret` and `crypto.secretKey` values are automatically preserved across upgrades via Helm `lookup`:

```bash
helm upgrade oops oci://ghcr.io/wellch4n/charts/oops \
  --namespace oops
```

## Uninstall

```bash
helm uninstall oops --namespace oops
```

## Key Configuration Parameters

| Parameter | Description | Default |
|---|---|---|
| `backend.replicaCount` | Number of Go backend replicas | `1` |
| `backend.image.repository` | Backend image repository | `ghcr.io/wellch4n/oops-backend` |
| `backend.image.tag` | Backend image tag (defaults to chart `appVersion`) | `""` |
| `frontend.replicaCount` | Number of Next.js frontend replicas | `1` |
| `frontend.image.repository` | Frontend image repository | `ghcr.io/wellch4n/oops-frontend` |
| `proxy.enabled` | Deploy internal Nginx proxy (SSE/WebSocket ready) | `true` |
| `proxy.service.type` | Proxy Service type (`ClusterIP`, `NodePort`, `LoadBalancer`) | `ClusterIP` |
| `proxy.service.nodePort` | Static NodePort when `proxy.service.type=NodePort` | `null` |
| `ingress.enabled` | Enable Kubernetes Ingress resource | `false` |
| `ingress.className` | IngressClass name | `""` |
| `ingress.hosts` | Ingress host rules | `[{ host: oops.local }]` |
| `mysql.enabled` | Deploy bundled MySQL 8.4 StatefulSet | `true` |
| `mysql.persistence.enabled` | Enable PVC for bundled MySQL | `true` |
| `mysql.persistence.size` | PVC size for bundled MySQL | `10Gi` |
| `externalDatabase.dsn` | External MySQL DSN (required when `mysql.enabled=false`) | `""` |
| `config.existingSecret` | Pre-created Secret containing `config.toml` or legacy `application.yml` | `""` |
| `config.admin.password` | Initial `admin` bootstrap password | `admin123` |
| `config.jwt.secret` | JWT signing key (auto-generated if empty, min 32 chars) | `""` |
| `config.crypto.secretKey` | Encryption key for cluster tokens (auto-generated if empty) | `""` |
| `config.logging.level` | Backend log level (`debug`, `info`, `warn`, `error`) | `info` |
| `config.logging.format` | Backend log format (`text`, `json`) | `text` |
| `config.sandbox.images` | Allowlisted images for Kubernetes Sandboxes | `["python:3.12-slim", "node:20-slim"]` |

See [values.yaml](https://github.com/wellCh4n/oops/blob/main/charts/oops/values.yaml) for the full list of supported options including Buildah cache, Prometheus metrics & alerts, S3 object storage, Feishu OAuth, and code-server IDE integration.

## Connect AI Agents (MCP)

Generate a Personal Access Token in **Settings -> Profile**, then connect your MCP client:

```bash
claude mcp add --transport http oops https://oops.example.com/mcp \
  --header "Authorization: Bearer $OOPS_TOKEN"
```
