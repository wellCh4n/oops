# AGENTS.md

This file provides guidance to AI coding agents when working with code in this repository.

## Project Overview

OOPS is a Kubernetes-based PaaS (Platform as a Service) for deploying applications. It provides a web UI for managing applications, environments, pipelines (CI/CD builds), and IDE instances backed by code-server.

## Architecture

### Backend (Go)

**Go version:** 1.27  
**Module:** `github.com/wellch4n/oops`

The backend follows a clean layered architecture:

- **`cmd/oops/main.go`**: Composition root, CLI flags (`--config`, `--port`), startup migrations, default admin bootstrap, K8s informer reconcile, schedulers, Feishu event client, HTTP/WS/SSE/MCP server, and graceful shutdown.
- **`internal/domain/`**: Pure domain model, value objects, read models, pagination, and transport-neutral stream contracts (`application`, `delivery`, `environment`, `routing`, `identity`, `sandbox`, `shared`, `views`, `specs`, `external`, `stream`, `pagination`) with zero framework or K8s SDK dependencies.
- **`internal/service/`**: Application services (use cases), consumer-defined repository/gateway interfaces (`interfaces.go`), and in-process async/sync event dispatcher (`events.go`, `user_service.go`, `environment_service.go`, `application_service.go`, `deployment_service.go`, `node_service.go`, `git_service.go`, `podfs_service.go`, `metrics_service.go`, `ide_service.go`, `asset_service.go`, `sandbox_service.go`).
- **`internal/store/`**: MySQL persistence (stdlib `database/sql` + `go-sql-driver/mysql`), Goose migrations (`migrations/`), AES-256-GCM secret column encryption, JSON column codecs, and the dedicated-connection `MysqlNamedLockRegistry`.
- **`internal/kubernetes/`**: Official Kubernetes `client-go` adapters (`ClientPool`, Traefik `v1alpha1` CRDs, `InformerManager` with live StatefulSet reverse-sync, Buildah pipeline builder, deploy processor chain with `RolloutUnsticker`, runtime/configmap/node/metrics/IDE/sandbox gateways, SSE log streaming, WebSocket TTY exec, PodFS).
- **`internal/metrics/`**, **`internal/storage/`**, **`internal/gitclient/`**, **`internal/registry/`**, **`internal/feishu/`**: Prometheus API-server-proxy metrics & alerts, AWS SDK v2 S3 presigned uploads/assets, `go-git` branch listing, OCI `/v2/` registry validation, and Feishu OAuth / card messaging / WebSocket event client.
- **`internal/scheduler/`**: Background schedulers (`PipelineInstanceScanJob`, `ScheduledRestartJob`, `ResourceAlertScanJob`) and minimal consumer interfaces (`interfaces.go`), coordinated via `NamedLockRegistry`.
- **`internal/transport/`**:
  - `httpapi/` — `chi` router serving `/api/**`, dual-mapped `/openapi/**`, Skill CLI (`/openapi/skill/oops.py`), SSE streams, WebSocket terminals, and `/mcp`
  - `mcp/` — Stateless Streamable HTTP MCP server (`github.com/modelcontextprotocol/go-sdk`)
  - `sse/` & `ws/` — SSE keepalive/flush adapter and Gorilla WebSocket terminal bridge
- **`internal/config/`**, **`internal/crypto/`**, **`internal/cronexpr/`**, **`internal/k8smeta/`**, **`internal/apperr/`**: YAML config loading, AES/JWT/bcrypt/NanoID/PEM helpers, 5-field cron evaluator, K8s resource quantity/name helpers, and application error types.
- **`migrations/`** & **`assets/`**: Embedded SQL migrations (`00001_initial_schema.sql`), `ide-default-config.json`, and `skill/oops.py`.

**Multi-host support**: Environment entity stores K8s API server credentials, allowing management of multiple clusters.

Key technologies:
- Official Kubernetes `client-go` (v0.38) for all cluster operations, informers, exec, logs, and metrics
- MySQL 8.x via stdlib `database/sql` + `go-sql-driver/mysql` + `goose` (all timezone handling delegated strictly to the MySQL driver DSN `parseTime=true&loc=...`, never converted in application code)
- `chi` v5 HTTP router, Gorilla WebSocket for terminals, SSE for pipeline/pod logs and status watch
- Official `modelcontextprotocol/go-sdk` for the stateless `/mcp` server
- JWT-based authentication (`golang-jwt/jwt/v5`) with Feishu (Lark) OAuth and event long-connection support

### Frontend (Next.js)

**Next.js:** 16.5.3  
**React:** 19.3.1  
**Package manager:** pnpm

Key directories:

- `web/app/`: Next.js App Router pages
- `web/components/`: React components including `app-layout.tsx`, `app-sidebar.tsx`
- `web/components/ui/`: Radix UI-based components (shadcn/ui style)
- `web/lib/`: Utilities including i18n, API clients
- `web/store/`: Zustand state management
- `web/hooks/`: Custom React hooks
- `web/locales/`: Translation files (`zh-CN`, `en-US`, `zh-TW`, `ja-JP`)

Key technologies:
- Tailwind CSS v4
- Radix UI primitives
- Zustand for state management
- Monaco Editor for code editing
- XTerm.js for terminal emulation
- React Hook Form + Zod for forms

## Development Commands

### Backend

```bash
# Run the application (requires config/config.toml — cp from config/config.toml.example; legacy application.yml is also supported)
go run ./cmd/oops

# Build static binary
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o oops ./cmd/oops

# Vet & run all unit tests with race detector
go vet ./...
go test -race ./...

# Run a single package or test
go test -v ./internal/service -run TestName

# Run MySQL persistence integration tests (requires a reachable MySQL 8.x)
OOPS_TEST_MYSQL_DSN="root:root@tcp(127.0.0.1:3306)/oops?parseTime=true&loc=Local&multiStatements=true" \
  go test -v -race ./internal/store -run '^TestMySQL$'
```

### Frontend

```bash
cd web

# Install dependencies
pnpm install

# Development server (runs on localhost:3000; API_BASE_URL defaults to localhost:8080)
pnpm dev

# Build
pnpm build

# Lint
pnpm lint
```

### Docker Build

Three compose/runtime layouts live under `docker/`:

- **Prebuilt multi-service stack**:
  ```bash
  docker compose -f docker/docker-compose.yml up -d
  ```
  Four services on a shared bridge network: `mysql` (8.4) + prebuilt `ghcr.io/wellch4n/oops-backend:latest` + prebuilt `ghcr.io/wellch4n/oops-frontend:latest` + `nginx` (1.27-alpine reverse proxy on host port 8080). Backend config is injected by bind-mounting `docker/config.toml` to `/app/config/config.toml`.
- **Local-build multi-service stack** (use when changing Dockerfiles or validating image builds):
  ```bash
  docker compose -f docker/docker-compose.build.yml up -d
  ```
  Same service topology as above, but builds backend and frontend from [docker/Dockerfile.backend](docker/Dockerfile.backend) and [docker/Dockerfile.frontend](docker/Dockerfile.frontend).
- **Local-build stack with external MySQL**:
  ```bash
  docker compose -f docker/docker-compose.local.yml up -d
  ```
  Builds backend/frontend locally and omits the bundled `mysql` service. Point the datasource in `docker/config.toml` at `host.docker.internal` or another reachable MySQL host.
- **All-in-one image** (single container, three processes):
  ```bash
  docker build -f docker/all-in-one/Dockerfile -t oops .
  ```
  Uses [docker/all-in-one/Dockerfile](docker/all-in-one/Dockerfile), [docker/all-in-one/nginx.conf](docker/all-in-one/nginx.conf), and [docker/all-in-one/entrypoint.sh](docker/all-in-one/entrypoint.sh). Mount your `config.toml` at `/app/config/config.toml` (legacy `/app/config/application.yml` is also recognized) or pass `--config` / `OOPS_CONFIG` (legacy `SPRING_CONFIG_LOCATION` is also recognized for compatibility). Requires an external MySQL — configure it in the mounted config file.

## Configuration

OOPS uses a single `config.toml` (strict TOML, `snake_case`, flat top-level sections) for all configuration, while retaining backward compatibility with legacy `application.yml` files (both the Go YAML layout under `oops:` and Spring Boot `spring.datasource.*`). There are two checked-in templates:

- `config/config.toml.example` → cp to `config/config.toml` for local dev (`go run ./cmd/oops`). The Go binary loads `./config/config.toml` automatically when launched from the project root (falling back to `./config/application.yml`). The runtime file is gitignored.
- `docker/config.toml.example` → cp to `docker/config.toml` for any docker-compose stack. All compose files bind-mount `./config.toml` to `/app/config/config.toml`; the template's `[database]` block carries commented "scenario A / scenario B" alternatives for bundled vs external MySQL.

Key properties to configure:

- `database.dsn` (or legacy YAML `spring.datasource.*` fallback): MySQL driver DSN with `parseTime=true&loc=...` — timezone handling is delegated strictly to `go-sql-driver/mysql`, never converted in Go application code
- `admin.password`: default admin password (replaces the legacy `ADMIN_PASSWORD` env var)
- `jwt.secret`: JWT signing key (min 32 chars)
- `crypto.secret_key`: encryption key for environment K8s tokens
- `pipeline.image.*`: Clone, Buildah, and ZIP (curl) images for builds, `registry_mirrors`, and ZIP `unzip_excludes`
- `pipeline.cache.*`: Opt-in (default off) Buildah remote registry layer cache (`enabled`, `repository` default `oops-build-cache`, `ttl` default `168h`); reuses the environment's `imageRepository` credentials to share cached layers in `{imageRepository}/{repository}`
- `ingress.cert_resolver`: Traefik certificate resolver name
- `object_storage.*`: S3-compatible object storage for ZIP source uploads and asset hosting (`enabled`, `endpoint`, `region`, `bucket`, `access_key`, `secret_key`, `path_style_access`, `key_prefix`, `asset_key_prefix`, `asset_base_url`, URL expiration, max file size)
- `feishu.*`: Feishu (Lark) OAuth configuration (optional); the same credentials also drive the inbound event long connection, which additionally needs `sync_user_deactivation`
- `ide.*`: code-server IDE configuration (optional)
- `sandbox.*`: Sandbox runtime image allowlist and execution defaults
- `agent.prompt`: Optional free-form prompt injected directly into MCP (`instructions` + `get_platform_context`) and Skill CLI (`SkillScriptController` injects `SERVER_PROMPT` into `oops.py`, printed on `--help` and human `env ls`)
- `pod_filesystem.*`: Pod file browser limits, especially max download size
- `metrics.history.*`: usage-chart data source — `backend.namespace` / `backend.service_name` / `backend.port` locate the cluster's Prometheus-compatible Service (one convention for every environment, defaulting to kube-prometheus-stack's `monitoring/prometheus-operated:9090`; blank the namespace to hide the charts), plus `interval_seconds` and `max_range_hours` which shape the chart buckets
- `metrics.alert.*`: resource alert thresholds — `enabled`, `cpu.{threshold_percent,sustained_minutes}`, `memory.{threshold_percent,sustained_minutes}`, `repeat_interval_minutes`. One set for the whole installation; there is no per-application alert config

## Key Concepts

### Environments
An Environment represents a Kubernetes cluster. Each environment has:
- Kubernetes API server URL and token
- Work namespace and optional build storage class for builds
- Image registry credentials
- Optional Git credentials (`username`/`password` or `privateKey`) synced into the work namespace as the `git-credential` Secret for private repository clones

Applications can be deployed to any configured environment.

Environments are referenced **by name** everywhere, and the reference is uniformly called
`environment` — in DB columns, in the `environment_configs` JSON blobs, and in query parameters
alike (`?environment={name}`, never `?env=`). Nothing outside the `environment` table knows
environment ids.

### Pipelines
Build pipelines run as Kubernetes Jobs with init containers. The container names are what the step bar and the `steps` SSE event show, so they are part of the contract the integration suite pins — `fetch`, `dockerfile`, `compile`, `publish`, then the trailing `done` main container:
1. **fetch** (`CloneContainer`): Clones source code from git (or downloads ZIP via curl for ZIP source type). A Git clone then prints the commit it checked out (`git -c safe.directory=/workspace log -1`, chained with `&&` so a failed clone still fails the step, and grouped with `|| true` so an empty repository cannot fail a clone that already succeeded) — a publish names only a branch, so the log is where the resolved commit is recorded
2. **dockerfile** (optional): Writes an inline `USER` Dockerfile into the workspace
3. **compile** (optional, `CompileContainer`): Runs custom build commands
4. **publish** (`PublishContainer`): Builds and pushes Docker image using Buildah, with the `overlay` storage driver over the `container-storage` emptyDir that `ContainerStorageVolume` mounts at `/var/lib/containers`. Both halves matter: the store defaults into the container's writable layer, where every write pays an overlayfs copy-up, and `vfs` (used until the volume existed) copies the entire tree per layer — together they made a build of any size stall for minutes with no log output after its last line. Buildah's own image declares a `VOLUME` for this path, but Kubernetes ignores image `VOLUME` declarations, so the mount has to be explicit.

**Build variables**: each environment's build config carries `buildVariables` (`List<BuildVariable>` of `name`/`value`, inside the `environment_configs` JSON blob next to `buildCommand`). They reach the build two ways: `BaseContainer.addBuildVariables` sets them as environment variables **only on `compile`** (unprivileged, no `secretVolume`) — placed *before* any variables the step sets for itself, because Kubernetes lets the last entry of a repeated name win — and `PublishContainer` passes each as `--build-arg`, since the environment of the buildah process never reaches a Dockerfile `RUN` (the Dockerfile must declare a matching `ARG`). `fetch` mounts SSH private keys and `publish` is privileged with `REGISTRY_AUTH_FILE`, so neither receives the caller's variables in its environment. Kubelet expands `$(VAR_NAME)` in `container.env` values and `container.command` args before `execve`, so a value that contains `$(` is stored as `$$(` and reaches the process literally. The `--build-arg` pairs travel as trailing positional arguments that the script folds into `${1+"$@"}` (POSIX-safe under `set -u` when no extra args are passed), never as shell text. They are **not secrets**: a build arg stays readable in the image history, which is why the editor shows values as typed and the build summary prints them. Names are validated in `ApplicationBuildConfigPolicy.normalizeBuildVariables` (shell identifier grammar, unique per environment, reserved names `PATH`/`HOME`/`SHELL`/`ENV`/`BASH_ENV`/`IFS`/`REGISTRY_AUTH_FILE` and prefixes `LD_`/`GIT_`/`CONTAINERS_`/`BUILDAH_`/`STORAGE_` refused, at most 50 variables per environment, names at most 128 characters, values at most 4096 characters). `HTTP_PROXY` and similar ordinary build args stay allowed. In `PUT .../build/config` an environment entry whose `buildVariables` is omitted keeps its stored variables — the same "absent means unchanged" as the list itself, one level down — so the CLI's `--build-command` cannot wipe them; an explicit empty list clears them.

The job does not read them from the application: `DeploymentService` snapshots the environment's variables onto the pipeline as `build_config` (`PipelineBuildConfig`, a top-level record beside `PublishConfig` with its converter in `jpa/converter/`, the counterpart of `publish_config` — that one is what the operator chose at publish time, this one the slice of the application's build config that applied), and `PipelineExecuteTask` builds the containers from that snapshot. So the `done` step's build summary, which lists the variables with their values, shows what the build really ran with however the config has been edited since. The column is `NULL` for rollbacks, image publishes and pipelines older than V26; build image, build commands and the Dockerfile are still read live from the application and are not yet part of the snapshot.

Three source types exist: `GIT` (default), `ZIP` and `IMAGE`. ZIP uploads use presigned S3 URLs via `BuildSourceObjectStorageService` — the frontend gets a presigned PUT URL from `POST .../deployments/source-upload`, uploads the file, then triggers the pipeline. ZIP builds use `oops.pipeline.image.zip` (defaults to `alpine/curl:8.17.0`) to download the archive.

**`IMAGE` runs no build at all.** The build config stores the image name without a tag (`ImageSourceConfig.image`, a field of its own rather than a reuse of the Git `repository`, so an application switching between the two sources keeps both values instead of offering a Git URL as an image name — `ApplicationBuildConfig.repository()` and `.image()` each answer for one source and `null` for the others), the publish names the tag (`ImageDeployStrategyParam.tag`, validated against the OCI tag grammar so it cannot smuggle another image or a digest), and `Pipeline.initializeWithArtifact` is born with `artifact = repository:tag` — the same shape the build path produces (`registry/app:pipelineId`), so `StatefulSetProcessor`, rollback, notifications and namespace migration need no special case. The pipeline never enters `RUNNING`: `IMMEDIATE` goes `INITIALIZED → DEPLOYING → ROLLING_OUT` through `ArtifactDeployRunner` (the deploy phase shared with rollback and manual deploy), `MANUAL` parks in `BUILD_SUCCEEDED` (the one `INITIALIZED → BUILD_SUCCEEDED` transition the state machine allows) for the ordinary `deployPipeline()` call. Consequences worth knowing: `Application.updateBuildConfig` drops the Dockerfile, build image and build commands for an IMAGE application rather than keep dead configuration; the pipeline page and list show no step bar and no special mark (`Pipeline.hasBuild()` is false, as for a rollback, but an image publish is an ordinary release, not a rollback, so it gets no badge or icon); the IDE is refused, like ZIP, because there is no repository to clone; a wrong tag fails the rollout as `ImagePullBackOff` rather than at publish time, since nothing checks the registry; re-publishing the same tag leaves the pod template unchanged and so restarts nothing; and rollback is by tag, not digest, so a tag overwritten in the registry rolls back to whatever it now holds. First version supports only images pullable without credentials — `ImagePullSecretProcessor` still copies just the environment's own registry secret.

Pipeline build logs are served over SSE, one container at a time (see **Pipeline log streaming** below). A `@Scheduled(fixedRate=5000)` job (`PipelineInstanceScanJob`) polls K8s for build completion and rollout convergence. Pipeline state transitions use optimistic locking: `PipelineRepository.updateStatusIfMatch()` does a conditional UPDATE and returns row count (0 = lost the race). **Every** status write goes through it, user-triggered ones included — `stopPipeline` transitions from the status the caller read and fails with "state changed concurrently" when that read is stale, and a lost `DEPLOYING → ROLLING_OUT` claim (the pipeline was stopped while its artifact was applied) is logged and not announced as rolling out. Two ways a pipeline could otherwise stick forever and block its application are recovered by the scan job: a RUNNING pipeline whose build Job the cluster no longer has (deleted, namespace cleaned, TTL-reaped) is failed at once, and a pipeline that has stayed DEPLOYING for 10 minutes (its driver died mid-deploy) is failed by whichever server can claim its lock — measured from when that server first saw it deploying, since no column records status-change time and the conditional updates bypass entity timestamps.

**Multi-server coordination**: Several backend servers can run at once, and all of them run every `@Scheduled` job; what stops them from doing the same work twice is `NamedLockRegistry` (`infrastructure/lock/`), implemented over MySQL user-level locks (`GET_LOCK` / `RELEASE_LOCK`) on **one dedicated connection per server that is opened outside the Hikari pool and kept for the life of the process**. A lock lives exactly as long as the session that took it, so a dead server's locks are freed the moment its TCP connection drops — no lease to renew, no clock involved. Two granularities:

- **Per pipeline** — `PipelineInstanceScanJob` only touches a pipeline whose `oops:pipeline:{id}` lock it holds, takes it the first time it sees the pipeline (build scan or rollout scan) and keeps it until the pipeline finishes, so one server drives a pipeline from build through rollout while other servers drive other pipelines. A lock whose pipeline was finished elsewhere (a user stopping it from any server) is swept by the rollout scan: it snapshots the held locks *before* querying the active pipelines and releases any snapshot lock that is no longer active — the snapshot ordering is what keeps a lock the build scan takes concurrently from being swept.
- **Per job, sticky** — `ScheduledRestartJob` and `ResourceAlertScanJob` take `oops:job:scheduled-restart` / `oops:job:resource-alert` on their first tick and never release, so one server leads each scan until it goes away; a scan that released its lock after each tick would let a second server's tick in the same minute fire the same restart or notification again.

The lock is **not a fence**: a server whose lock connection MySQL cut keeps believing it holds its locks until it next talks to the registry. That is why every pipeline transition still goes through `updateStatusIfMatch()` — the lock makes collisions rare, the CAS makes them harmless. The registry is fail-closed: with its connection down every `tryAcquire` answers false and that server simply drives nothing until it reconnects (it retries on the next call and validates the idle session every 30s).

**Duplicate deploy guard**: Before starting any pipeline, manual deploy, or rollback, `DeploymentConcurrencyPolicy.activePipelineStatuses()` checks for in-flight pipelines (status `RUNNING`, `DEPLOYING`, or `ROLLING_OUT`) through `PipelineRepository.existsByNamespaceAndApplicationNameAndStatusIn()`. If one exists, a `BizException("Application is being deployed")` is thrown. This is separate from optimistic locking — it's a pre-check to prevent duplicate concurrent deployments.

**Pipeline notifications**: A Spring event system sends notifications at each pipeline state transition. `PipelineNotificationEvent` is published and `PipelineNotificationListener` (`@EventListener`) formats messages sent to the operator via `ExternalMessageService` (Feishu). Notification types: `CREATED`, `BUILD_SUCCEEDED`, `DEPLOYING`, `ROLLING_OUT`, `SUCCEEDED`, `FAILED`, `STOPPED`.

### Application Deployment
Applications deploy as **StatefulSets** (not Deployments) with `enableServiceLinks(false)` to prevent K8s env var pollution. Ingress uses **Traefik IngressRoute CRDs** (not standard Kubernetes Ingress) — the code checks for CRD existence and skips gracefully if absent. ConfigMap named after the application is injected via `envFrom: configMapRef`.

**Config item metadata (no DB table)**: Env/file config items carry UI-only metadata — `mountPath` (file mounts), plus `group` and `comment` for organizing and documenting keys in the editor. Rather than a new table, `KubernetesConfigMapGateway` serializes this as JSON in resource annotations on each `{app}` / `{app}.files` ConfigMap/Secret: `oops.mounts` (`key → mountPath`) and `oops.config-meta` (`key → {group, comment}`). Each annotation only describes the keys in its own resource's `data`, so items moving between env/secret/mounted carry their metadata along on the next full-rewrite save. The metadata never enters the container. Frontend `application-config-info.tsx` renders collapsible per-group sections with key/comment search; `env-import-dialog.tsx` round-trips groups as `## group: xxx` markers and comments as `#` lines in the dotenv import/export format.

Deployment triggering logic lives in `DeploymentService` (not `PipelineService`). The `DeploymentController` at `/api/namespaces/{namespace}/applications/{name}/deployments` handles deploy triggers and source uploads.

**Deploy processor chain**: `ArtifactDeployTask` orchestrates deployment via a sequence of `DeployProcessor`s sharing a `DeployContext`:
1. `NamespaceProcessor` — ensures target namespace exists
2. `ImagePullSecretProcessor` — creates registry pull secret
3. `StatefulSetProcessor` — applies the StatefulSet (sets `ownerReference` on context), then runs `RolloutUnsticker` to delete the app's not-ready pods (best-effort — a failed delete is logged, never fails the deploy): under the default OrderedReady policy the controller never replaces a pod that isn't running-and-ready, so a crash-looping leftover from a failed release would otherwise block the new rollout forever. `applyRuntimeSpec` and `rolloutRestart` write a new pod-template revision too and run the same unstick. Relatedly, `getDeploymentHealth` only treats a fatal waiting reason (CrashLoopBackOff etc.) as a rollout failure once the controller has observed the current generation and only for pods on the StatefulSet's `updateRevision` — an old pod's crash must not fail a fresh rollout.
4. `ServiceProcessor` — creates Service with `ownerReference` → StatefulSet
5. `IngressRouteProcessor` — creates Traefik IngressRoutes with TLS/redirect logic and `ownerReference` → StatefulSet

The K8s client is created per-task and closed via try-with-resources in `ArtifactDeployTask.call()`.

**One editor tab, one request**: every tab of the application editor saves through exactly one endpoint, in one transaction — the build tab's per-environment build commands ride inside `PUT .../build/config` as `environmentConfigs`, and the basic-info tab's environment bindings ride inside `PUT .../applications/{name}` as `environments`. In both, an omitted list means unchanged, so an OpenAPI caller that does not know about the list (a profile PUT built from an older client, or the CLI's `app build set` without `--build-command`) cannot wipe it; `PUT .../environments` still exists for changing the bindings alone. Never chain a second request to save part of a form: the first call can wipe what the second restores, and a failed second call leaves a half-saved record behind a generic error toast.

**Per-application config entities**:
- `ApplicationBuildConfig`: Stores source type (`GIT`/`ZIP`/`IMAGE`), repository or image name (`SourceConfig` JSON blob: `GitSourceConfig`, `ZipSourceConfig`, `ImageSourceConfig`), build image, per-environment build commands and build variables, and Dockerfile config (`BUILTIN` path or inline `USER` content). Frontend: `application-build-info.tsx` (the variable rows are `build-variables-editor.tsx`; the environment selector sits above both the variables and the build command, since both belong to the environment it shows); the publish page renders the IMAGE tag as a prefixed input (`components/ui/input-group.tsx`) with the image name fixed in front of it.
- `ApplicationServiceConfig`: Stores container `port` and per-environment hostname/HTTPS overrides (`List<EnvironmentConfig>` as JSON blob). Frontend: `application-service-info.tsx`.

  Each host can also carry **HTTP basic auth** (`basicAuthEnabled` / `basicAuthUsername` / `basicAuthPasswordHash`, set in the host editor dialog `apps/components/host-editor-dialog.tsx`, which is the single add/edit form for a host's name, HTTPS and basic auth). Only the BCrypt hash is stored — the plaintext is hashed in `ApplicationService.updateApplicationServiceConfig` and never returned, so the DTO exposes a write-only `basicAuthPassword` plus a read-only `basicAuthPasswordSet` marker, and a blank password on update carries the stored hash forward. At deploy time `IngressRouteProcessor` writes an htpasswd Secret and a Traefik `basicAuth` Middleware named `{app}-basic-auth-{host}` (labelled `oops.resource=basic-auth` so hosts that turn auth off get their pair deleted), attached to the route that actually serves traffic — for an HTTPS host that is the `websecure` route, since the `web` one only redirects. Note the endpoint rewrites the whole service config: a client that PUTs `environmentConfigs` without these fields (e.g. `oops app service set`) clears basic auth, exactly as it already clears unlisted hosts.
- `ApplicationRuntimeSpec`: Stores per-environment resource limits (`cpuRequest`, `cpuLimit`, `memoryRequest`, `memoryLimit`, `replicas`) plus global health check settings split into `liveness` and `readiness` probes. Frontend: `application-runtime-spec.tsx`.
- `ApplicationExpertConfig`: Stores per-environment advanced deployment settings: the ServiceAccount name applied to the StatefulSet pod template, plus the scheduled-restart fields (`scheduledRestartEnabled`, `scheduledRestartCron`). Frontend: `application-expert-config.tsx` (the cron picker is `apps/components/cron-schedule-builder.tsx`); service account options come from `ServiceAccountController`.

**Application resource viewer**: `GET /api/namespaces/{namespace}/applications/{name}/resources?environment=...` returns read-only Kubernetes resources for expert inspection.

**Application status & metrics**: `GET .../applications/{name}/status?environment=...` returns per-pod status views and `GET .../applications/{name}/events?environment=...` returns recent K8s events. Resource usage comes from two independent sources:

- **Live readings** — `GET .../applications/{name}/metrics?environment=...` returns `List<PodMetricSnapshot>` (`podName`, `cpuMillis`, `memoryBytes`) via `ApplicationMetricsGateway` → `KubernetesApplicationMetricsGateway`, which reads the K8s `PodMetrics` API (requires metrics-server). The status table renders per-pod CPU/memory from this.
- **History** — `GET .../applications/{name}/metrics/history?environment=&range=&agg=` returns `PodMetricHistory` for the usage charts. **OOPS stores no history of its own**: `PodMetricHistoryService` resolves the window and bucket width (snapping both ends to the bucket grid, so refreshing does not shift every point), then `PodMetricHistoryProvider` → `PrometheusPodMetricHistoryProvider` runs a `query_range` against whatever Prometheus-compatible backend the cluster already runs. `ApiServerProxyPrometheusTransport` reaches that in-cluster ClusterIP through the API server service proxy, so no ingress or second credential is needed — but the environment's token needs `services/proxy`. Pods are matched by StatefulSet naming (`{app}-[0-9]+`) rather than the `oops.app.name` label, because kubelet/cAdvisor metrics carry no pod labels; namespace and application names are validated before being interpolated into the PromQL matcher. With no backend reachable the service throws `MONITORING_NOT_AVAILABLE`, which the drawer renders as a setup prompt rather than an empty chart.

Frontend: `apps/[namespace]/[name]/status/page.tsx`; the charts live in `apps/components/application-metrics-drawer.tsx`, which also draws the environment's `ApplicationRuntimeSpec` request/limit as reference lines.

`resources/vmsingle.yaml` is a minimal VictoriaMetrics manifest for clusters with no monitoring installed — one pod scraping the kubelet `/metrics/resource` endpoint, which carries exactly the two series the charts read.

`resources/inotify-limits.yaml` is a DaemonSet that raises `fs.inotify.max_user_instances` (default 128) on every node. Each followed container log costs the kubelet one inotify instance, and the count is per uid, so every root process on the node draws on the kubelet's pool — each `containerd-shim` holds two, so a node running a few hundred containers spends the default on shims alone; once it is spent every log request answers `failed to create fsnotify watcher: too many open files`. Note that with the Vert.x HTTP client `LogWatch.close()` does **not** release that instance — only closing the `KubernetesClient` that owns the connection does — which is why every log-following gateway opens a client of its own per stream and closes it with the stream.

**Resource alerts**: `ResourceAlertScanJob` (`infrastructure/scheduler/`, `@Scheduled(cron = "0 * * * * *")`) warns an application's owner when CPU or memory sits against its limit. **Off unless `oops.metrics.alert.enabled` is set** — it messages real people and queries a backend not every cluster runs, so it is opt-in. Configured **only globally** under `oops.metrics.alert` (`ResourceAlertProperties`) — there is no per-application alert setting; once on, an application becomes alertable by having limits in its `ApplicationRuntimeSpec` for that environment, and one without limits is skipped because `/metrics/resource` carries no limits series to take a percentage of (that would need kube-state-metrics). Thresholds differ per metric by design: memory 90%/5min (an OOMKill is fatal, so warn early), CPU 95%/10min (throttling only degrades latency, and `container_cpu_cfs_throttled_seconds_total` — the metric that would really show it — is cAdvisor-only, so "sitting against the limit" is a proxy that needs headroom).

The whole "sustained for N minutes" condition lives in PromQL: `ResourceAlertProbe` → `PrometheusResourceAlertProbe` runs one instant query per target of the form `min_over_time((…)[Ns:Is]) > threshold`, so a returned row *is* a pod that never dropped below the line — OOPS keeps no time series and no rolling buffer. `PrometheusSelectors` holds the pod matcher shared with the charts.

The scan is three phases and only the middle one fans out: targets and previous state are each read in one query on the scan thread, the network-bound probes run on virtual threads touching no database, and transitions are written back in one batch. `application_alert_state` (one row per app + environment + metric) makes it edge-triggered — notify on OK→FIRING, repeat every `repeat-interval-minutes`, notify once on recovery; a failed probe leaves state untouched so an unreachable backend neither repeats nor falsely resolves. Transitions publish `ApplicationAlertEvent`, and `ApplicationAlertListener` (`@Async("notificationTaskExecutor")`) resolves the owner and sends via `ExternalMessageService` — one message per application listing the offending pods, not one per pod.

**Scheduled rolling restart**: `ScheduledRestartJob` (`infrastructure/scheduler/`, `@Scheduled(cron = "0 * * * * *")`) scans every minute for applications whose `ApplicationExpertConfig` has `scheduledRestartEnabled` for an environment, matches the per-environment `scheduledRestartCron` (5-field cron, evaluated via `shared/util/CronSchedule`), and calls `ApplicationRuntimeGateway.rolloutRestart()`. `CronController` exposes `GET /api/cron/next?expression=...&count=N` to preview upcoming fire times for the UI.

**Application deletion**: The "Danger Zone" tab (`application-danger-zone.tsx`) provides cascade deletion that cleans up Kubernetes resources (StatefulSet, Service, IngressRoute) alongside the database record.

**Namespace migration**: The Danger Zone also migrates an application to another namespace. `POST .../applications/{name}/namespace-migration` → `NamespaceMigrationService.migrateNamespace()` updates the `application` and `pipeline` tables (via the repositories' `migrateNamespace()`) and attempts to move the live K8s workloads per environment, returning a `NamespaceMigrationResult` with per-environment success/failure.

### IDE Integration
Optional code-server integration (`oops.ide.enabled=true`) creates IDE instances as StatefulSets in the work namespace. `IDEConfig` and `IDEService` are both `@ConditionalOnProperty(prefix="oops.ide", name="enabled", havingValue="true")` — fully absent when disabled.

IDE-specific `oops.ide.*` properties:
- `domain`: base domain for IDE hostnames — IDE URL = `{statefulset-name}.{domain}`
- `https`: boolean, controls `websecure` vs `web` Traefik entrypoint
- `image`: code-server image
- `middleware`: comma-separated Traefik middleware names applied to IDE IngressRoute

IDE StatefulSet name: `{applicationName}-ide-{ideId}`. On delete, only the StatefulSet is deleted — Service and IngressRoute are cascade-deleted by K8s via `ownerReference`. IDE IngressRoutes set `syntax: "v3"` (application IngressRoutes do not).

Default IDE config (extensions, settings) is stored at `assets/ide-default-config.json` (embedded via `assets/embed.go`). An environment-scoped `ide-config` ConfigMap in the work namespace overrides it and is auto-created on first `GetDefaultIDEConfig()` call.

### Application Ownership & Collaborators
`Application` has an `owner` field (User NanoId) and a `List<ApplicationCollaborator> collaborators`. `createApplication` stamps the caller's `userId` as `owner` automatically. `ApplicationResponse` includes both `owner` (ID) and `ownerName` (resolved via `UserService.getUsernameMapByIds()`).

Owners can grant other users access to their applications via collaborators (`Application.setCollaboratorUserIds()` de-duplicates and excludes the owner). The Danger Zone (cascade delete) is restricted to the owner and admins; collaborators have read/operate access but cannot delete.

### External Accounts
`ExternalAccount` entity stores linked OAuth accounts (`email`, `provider`, `providerUserId`). Used by the notification system to route pipeline status messages to the user's linked provider (e.g., Feishu).

### External Event Subscriptions (inbound)

Providers can also push events *into* OOPS. The path is split so a provider knows nothing about OOPS's domain and a business handler knows nothing about the provider:

`FeishuEventClient` (infrastructure adapter, receives and translates) → publishes a **provider-neutral Spring event** → a listener in `application/event/` acts on it.

**Transport is a long connection, not a webhook.** `FeishuEventClient` dials out with the SDK's `com.lark.oapi.ws.Client`, feeding an `EventDispatcher` that routes by event type. OOPS is self-hosted and frequently has no address Feishu's servers can reach, so having the backend dial out is the mode that works everywhere; it also removes the webhook attack surface entirely — no public endpoint, no verification token, no encrypt key, because the connection authenticates with the app credentials themselves. **Nothing beyond `oops.feishu.enabled` / `app-id` / `app-secret` needs configuring**, and in the Feishu console the subscription method must be 长连接, not 开发者服务器. The trade-off is that events only arrive while the process is up; acceptable because the only subscription is idempotent and nothing else depends on it.

- **Off unless both `oops.feishu.enabled` and `oops.feishu.sync-user-deactivation` are true** — `@ConditionalOnProperty` with two names requires both. Opt-in for the same reason resource alerts are: it takes people's access away on a signal from outside OOPS, so it must not switch itself on at upgrade. The gate sits on the bean rather than inside the handler because resignations are the only subscription — with the switch off there is nothing to listen for and no socket worth opening. (`ExternalUserDeactivatedListener` still exists either way; with no client it simply never hears anything.)
- It connects on `ApplicationReadyEvent` from a virtual thread, so an unreachable Feishu cannot hold up startup. **Reconnection is left entirely to the SDK**: `autoReconnect` already defaults to true and `Client.start()` routes ordinary failures into it, so the only thing it hands back is the kind of error (bad credentials) no retry fixes. There is no de-duplication either — delivery is at least once, but disabling an already-disabled account is a no-op.
- **Subscribed events.** `contact.user.deleted_v3` (resignation) → `ExternalUserDeactivatedEvent` → `ExternalUserDeactivatedListener` disables the OOPS account (`enabled=false`), which login, `JwtAuthFilter` and `OpenApiAuthFilter` all already enforce, so an issued JWT and an OpenAPI access token both stop working on the next request. It resolves the person by `ExternalAccount.providerUserId` first and falls back to email; someone with no OOPS account is an info log, not an error. Disabling rather than deleting keeps owned applications with a resolvable owner and lets an admin reverse a mistake. `UserService.deactivateUser()` refuses to disable the **last enabled admin** (`UserRepository.countEnabledByRole`) — an external directory has no idea it is holding the only key to the installation.
- The listener is **synchronous**, unlike the notification listeners: it is a single-row update running on the SDK's own connection thread, so an `@Async` hop would buy nothing. Nothing in this path touches an OOPS request, scheduler or pipeline thread. Note that `Client.handleDataFrame` catches whatever the handler throws **and acknowledges the event anyway**, so a failure is lost rather than redelivered — hence the listener logs the account it could not disable. Every event is logged twice at INFO, once on receipt and once for the outcome (disabled / no linked account / left as is): resignations are rare enough for the volume not to matter, and the SDK logs nothing at INFO, so without those lines an event that matched no account would leave no trace of having arrived.

Adding a provider means one new client adapter; adding a business reaction means one new listener. Neither touches the other. `FeishuEventClientTests` drives payloads straight through `EventDispatcher.doWithoutValidation()`, so the event handling is covered without a socket.

### Domain Management
`Domain` entities store managed domains with `host`, `https`, `certMode` (`AUTO` or `UPLOADED`), and optional PEM cert/key. Domains are admin-managed at `/api/domains` (ADMIN-only writes) and listed at `/networks/domains`. Domain lookup uses longest-suffix matching (supports wildcard by stripping `*.`).

When `IngressRouteProcessor` creates Traefik IngressRoutes, it resolves the domain for each host:
- **UPLOADED**: Syncs a TLS Secret (`domain-{host}`) into the application namespace and references it in the IngressRoute TLS block.
- **AUTO**: Uses the Traefik `certResolver` from `IngressConfig`.

HTTPS applications automatically get an HTTP→HTTPS redirect Middleware (`oops-redirect-https`) applied to a companion `web` entrypoint IngressRoute.

### Pipeline Deploy Modes
`Pipeline.deployMode` is either `IMMEDIATE` (default) or `MANUAL`. With `MANUAL`, `PipelineInstanceScanJob` transitions the pipeline to `BUILD_SUCCEEDED` after the K8s Job completes but does **not** automatically deploy — a separate `deployPipeline()` call is required. With `IMMEDIATE`, it continues through `DEPLOYING → ROLLING_OUT`; the scan job then marks `ROLLING_OUT → SUCCEEDED` or `ERROR` after checking StatefulSet rollout health.

### Pipeline Rollback
`PipelineController` supports `POST .../pipelines/{id}/rollback`. Rollback creates a new pipeline with `triggerType=ROLLBACK`, reuses the historic successful artifact, skips the build job, and transitions directly through the deploy path (`INITIALIZED → DEPLOYING → ROLLING_OUT`). Normal releases use `triggerType=RELEASE`.

### Sandbox Execution
The `domain/sandbox` aggregate plus `SandboxController` (`/api/sandbox`, `/openapi/sandbox`) run arbitrary commands inside isolated Kubernetes Jobs. Each execution selects a per-environment runtime image and supports configurable CPU/memory limits, timeout, and TTL after completion. Two response modes: non-streaming (poll) and streaming via SSE. Long-lived sandbox instances support terminal and file operations. Configured via `SandboxProperties` (`oops.sandbox.*`).

### Pod Filesystem Browser
`PodFileSystemController` at `/api/namespaces/{namespace}/applications/{name}/pods/{pod}/files` lists, downloads, reads, writes, uploads, deletes, renames, and creates directories inside a pod. Backed by `PodFileSystemProperties` (`oops.pod-filesystem.*`) — typically constrained by max download size.

### Static Assets
`StaticAssetController` at `/api/assets` lists and deletes object-storage-backed assets and creates presigned upload URLs. Frontend route: `/assets`. Static assets require `oops.object-storage.enabled=true`.

## API Patterns

### Response Envelope
All REST endpoints return `Result<T>` — a record with `boolean success`, `String message`, `T data`. Use `Result.success(data)` and `Result.failure(message)`. The frontend `ApiResponse<T>` mirrors this exactly.

### URL Convention
All REST controllers are namespaced under `/api/namespaces/{namespace}/...`. Applications are keyed by `name` in URLs (not numeric id).

**Two parallel API surfaces:**
- `/api/**` — UI-facing, authenticated by `JwtAuthFilter` (Bearer JWT or `?token=` query param for WebSocket).
- `/openapi/**` — Machine/CLI-facing, authenticated by `OpenApiAuthFilter` using `Authorization: Bearer <user access token>` (not the UI JWT). `ApplicationController`, `DeploymentController`, `PipelineController`, `ConfigMapController`, and `SandboxController` expose selected dual mappings; `OpenApiDiscoveryController` serves discovery under `/openapi`. The repo-vendored deploy CLI (`skills/oops/scripts/launcher.py`) targets this surface. Methods annotated `@OpenApiHidden` return 405 on `/openapi/**`; currently application deletion is hidden while sandbox instance teardown remains available because it is part of the sandbox lifecycle.

**Exceptions to namespacing:**
- `GET /api/health` — health check, no auth required (explicitly permitted in `SecurityConfig`)
- `GET /api/search/applications?keyword=&size=5` — cross-namespace application search for command palette (defaults to 5 results)
- `GET /api/nodes?environment={name}` — node list for a given environment (frontend route `/clusters/nodes`)
- `GET|POST /api/users`, `PUT|DELETE /api/users/{id}` — user management (ADMIN-only writes)
- `GET /api/users/me` — current user from JWT principal
- `PUT /api/users/me`, `PUT /api/users/me/password`, `POST /api/users/me/access-token/reset` — profile, password, and OpenAPI access token self-service
- `/api/auth/external/**` — OAuth provider/callback endpoints and `ExternalAccount` management
- `GET /api/features` — feature flags (`feishu`, `ide`, `objectStorage`, `ideHost`, `ideHttps`)
- `GET /api/assets`, `POST /api/assets/upload-url`, `DELETE /api/assets` — object-storage-backed static asset browsing and upload URL creation
- `POST /api/image-repositories/validations` — validate image registry credentials
- `POST /api/kubernetes/validations` — validate K8s connectivity
- `POST /api/kubernetes/namespaces` — create a K8s namespace
- `GET /api/namespaces/{namespace}/service-accounts?environment={name}` — list ServiceAccounts for application expert config
- `GET /api/cron/next?expression=&count=` — preview upcoming fire times for a 5-field cron expression (scheduled-restart UI)
- `POST /api/index/pipelines`, `POST /api/index/applications` — cross-namespace queries

### Entity Identity
All entities extend `BaseDataObject` which auto-generates a 24-char NanoId via `@PrePersist` (using the `jnanoid` library). Complex collection fields (e.g. `List<EnvironmentConfig>`) are stored as JSON blobs via a custom `@AttributeConverter` — follow this pattern for new nested object collections.

### Pagination
`Page<T>` is a record `(long total, List<T> data, int size, int totalPages)`. `GET /api/namespaces/{namespace}/applications` returns `Page<ApplicationResponse>` with query params `keyword`, `page` (1-based), `size`. The frontend `Page<T>` type mirrors this exactly.

### JWT Claims
Token claims: `sub` = username, `userId` (custom), `role` (`ADMIN` or `USER`). `JwtAuthFilter` falls back to DB lookup by username if `userId` claim is absent (backward compat). `AuthUserPrincipal` is a record `(String userId, String username)` implementing `Principal`; Spring method security uses `ROLE_ADMIN` / `ROLE_USER`.

### Kubernetes Client
The `internal/domain` layer holds no `client-go` dependency — `domain.KubernetesApiServer` is just a config holder (`URL`, `Token`). `client-go` clients are constructed in `internal/kubernetes` via `ClientPool` (TTL cache keyed by `url|token`, 10-minute idle eviction) or `NewDirectClient` for short-lived tasks, validation/migration, log streams, and WebSocket terminals.

`internal/service` and `internal/transport` must NOT import `k8s.io/client-go` or `internal/kubernetes`. Instead, each consumer defines the minimal interface it needs (e.g. `internal/service/interfaces.go`, `internal/scheduler/interfaces.go`, `internal/transport/ws.TerminalOpener`), satisfied implicitly by concrete structs in `internal/kubernetes/`.

## WebSocket Protocols

Two handlers registered in `WebSocketConfiguration` (all allow `setAllowedOrigins("*")`), both terminals — WebSocket is kept only where the browser has to *send* a byte stream:

| Path | Purpose |
|---|---|
| `.../pods/{pod}/terminal` | Binary+text stdin, Fabric8 `exec` with TTY (`xterm-256color`) |
| `/api/sandbox/instances/{sandboxId}/terminal` | Binary+text stdin for a long-lived sandbox instance terminal (also mapped at `/openapi/sandbox/instances/{sandboxId}/terminal`, authenticated by `OpenApiAuthFilter` via `Authorization` header on the upgrade request — CLI/machine clients only, no `?token=` fallback) |

Terminal handlers write text/binary payloads to the remote TTY, so do not use text `"ping"` as a terminal heartbeat. JWT is accepted as `?token=` query param for WebSocket connections (browsers cannot set custom headers on upgrade).

## Log streaming (SSE)

Pipeline build logs and pod logs are **not** WebSockets: they only flow one way, and an `EventSource` reconnects and resumes on its own, which a WebSocket client has to be taught. All of them are authenticated like any `/api` request (`JwtAuthFilter` falls back to the `auth_token` cookie because `EventSource` cannot set headers):

| Path | Events |
|---|---|
| `GET .../pipelines/{id}/steps/watch` | `steps` (container names in execution order, once), `status` (a `PipelineStepsSnapshot`: pod `phase` + per-step `{name, state, exitCode, reason, startedAt, finishedAt}`, on every change of the build pod), `error`, `end` |
| `GET .../pipelines/{id}/log?container=X` | `log` (`{"lines":[{"time","text"},…]}`, batched, event `id` = last stamped time), `error`, `end` |
| `GET .../applications/{name}/pods/{pod}/log?environment=` | the same `log` / `error` / `end` shape: the last 2000 lines, then followed until the container's output ends |

The build steps are init containers, which Kubernetes runs strictly one after another, so at any moment at most one of them has a log worth following — streaming every container in sequence on one connection replayed the whole build for every viewer, hence a stream per container. The pipeline streams are `PipelineLogStreamGateway` → `KubernetesPipelineLogStreamGateway`, the pod one `PodLogStreamGateway` → `KubernetesPodLogStreamGateway` (reached through `ApplicationService.streamPodLog`); all push into the transport-neutral `EventStreamSink` port, share `LogBatch` and `TimestampedLogLine`, and are served by `interfaces/sse/SseEventStream`, the `SseEmitter` adapter that owns the 25s keepalive (the spec's comment line, `:keepalive`, which the browser discards without raising an event; a failed write is also how a departed viewer is noticed and the gateway's handle released) and closes the gateway's handle when the receiver disconnects. Rules that matter when touching this:

- **Every stream ends with `end`.** An `EventSource` reconnects on its own after the server closes a response, so the frontend (`watchSseUntilEnd` in `web/lib/api/sse.ts`) closes the source on `end` — without it a finished log would be refetched every few seconds forever. `error` is a message saying why there is nothing more (`Logs expired: the build job has been cleaned up` once the Job's 3-day TTL has passed; `Pod not found` for a pod that is gone), always followed by `end`. The one deliberate exception is the pod stream when its read breaks while the pod is still there: it closes with no `end`, so the browser's own reconnect resumes it.
- **The pipeline log stream is per container.** A finished container replays and ends at once; a running one is followed until it terminates; one that has not started is waited for. Lines are batched (≤500 lines / 64KB, flushed whenever the reader has nothing more buffered) because git and buildah redraw progress with bare `\r`, which the reader ends a line on, so per-line framing outweighs the log itself. The browser's `Last-Event-ID` comes back as `sinceTime` plus an exact-time filter (kubelet's `sinceTime` is second-grained), so a reconnect does not replay the step. The pod stream resumes the same way, and only a fresh one (no `Last-Event-ID`) tails.
- **The status stream drives the step bar**, not the log. The frontend (`apps/[namespace]/[name]/pipelines/[pipelineId]/page.tsx`) shows one step's log at a time: by default the running step (following it to the next when it finishes), else the failed one, else the last that ran; clicking a step pins it, and a "follow latest" button unpins. The trailing `done` container (`echo done!`) is a step like any other in the bar, but its log says nothing, so viewing it — by following a finished build or by clicking it — shows a build summary in the log panel instead: duration, artifact, per-step timings, then the pipeline's phase (deploying / rolled out / awaiting a manual deploy, where the deploy button lives; the header keeps that button only for a pipeline without a build, i.e. an image publish). A `PENDING` step under a finished `phase` never ran.

## Frontend Patterns

### Navigation
Sidebar navigation is defined in `web/lib/nav-config.ts` with five groups:
- **Cluster**: Nodes (`/clusters/nodes`, admin-only)
- **Network**: Domains (`/networks/domains`)
- **App Management**: Apps (`/apps`), Pipelines (`/pipelines`), IDEs (`/ides`), Sandboxes (`/sandboxes`), Assets (`/assets`)
- **System Settings**: Users (`/settings/users`), Environments (`/settings/environments`), Namespaces (`/settings/namespaces`)
- **Help**: OpenAPI docs (`/help/docs/authentication`)

### Auth & Routing
JWT stored in cookie `auth_token` (SameSite=Lax, 7 days). The Next.js middleware is `web/proxy.ts` (not `middleware.ts`) — it reads the cookie and redirects unauthenticated requests to `/login`. Paths `/auth/feishu/callback` and `/api/auth/external` are exempt. `apiFetch` reads the cookie to attach `Authorization: Bearer` and hard-redirects to `/login` on HTTP 401.

Frontend also stores `userId`, `username`, and `role` in `localStorage` (keys `auth_user_id`, `auth_username`, `auth_role`). `isAdmin()` reads `auth_role` from localStorage. Login accepts username **or** email.

### Where you are is the URL
Nothing remembers a namespace, application or environment across pages — a remembered scope that is not visible anywhere is exactly what made "why am I looking at this namespace?" a recurring question. The rules:

- **List pages** (`/apps`, `/pipelines`, `/ides`) take every filter from their own query string and default to every namespace: `?namespace=` (absent = `all`), `?app=` (a bare name under a concrete namespace, `namespace/name` under `all` so a shared link still says which app it meant), `?environment=`, and on `/apps` the name search as `?keyword=` (the input is a draft that reaches the URL on submit, so coming back from an application lands on the same search). Changing the namespace drops the app and env filters; changing the app drops env. Sidebar links are bare URLs, so a sidebar click always lands on the page's default view. The namespace dropdown's options come from `hooks/use-namespaces.ts`, fetched per mount, never persisted. `/pipelines` lists the whole scope through the per-application endpoint, `GET .../applications/{name}/pipelines?environment=&mine=`, where `{name}` takes `all` as a wildcard exactly like `{namespace}` does; `mine` keeps the caller's own pipelines, the counterpart of `ownerOnly` on the application list, defaulting to on via cookie-backed `PreferencesProvider` (`oops_operator_mine`) the same way.
- **An application is a route**, `/apps/{namespace}/{name}/...`. The environment is `?environment=` on those pages and `app-detail-nav.tsx` carries it between Edit / Publish / Status; without it the app's first environment is shown, and only the user's own choice is written back to the URL.
- **The one thing remembered** is the last application opened, in `store/recent-app.ts` (`localStorage` key `oops:recent-app`). It is shown as a labelled shortcut at the top of the command palette and read nowhere else.

### Feature Flags
`useFeaturesStore` (not persisted) loads feature flags once on mount and exposes `{ feishu, ide, objectStorage, ideHost, ideHttps }`. Check this store before rendering IDE, Feishu-dependent, or ZIP-upload UI.

### Localization
Four locales: `zh-CN` (default), `en-US`, `zh-TW`, `ja-JP`. Stored in cookie `locale` (max-age 1 year) and `localStorage`. Use `web/locales/` for all user-facing strings. `t()` falls back to the key itself if a translation is missing.

### OpenAPI Docs Copy
The `/help/docs` pages hold no prose — every title, endpoint summary, field description and paragraph is a key in `locales/*/doc.ts` (`doc.<topic>.<section>.<slot>`), passed down as `titleKey` / `summaryKey` / `descriptionKey` / `textKey` so the pages stay server components. Paragraph strings carry an inline markup dialect rendered by `components/doc/doc-markup.tsx`: `` `text` `` → `InlineCode`, `**text**` → bold, and bold may wrap code. Code spans are opaque, so a glob like `` `/openapi/**` `` is never read as a bold marker. Section anchors are derived from the key by `doc-anchor.ts`, never from the rendered title, which keeps `#configmaps-write` pointing at the same heading in every locale — pass an explicit `id` only to keep an existing anchor alive.

### Command Palette
Triggered by pressing `/` (outside input/textarea). Two-stage: select command (Status, Deploy, IDEs, Pipeline, App), then search for an application via `/api/search/applications` with 150ms debounce. The last application opened (see **Where you are is the URL**) heads the list as a shortcut. Backspace with empty input returns to command selection.

### Other Frontend State
- Sidebar open/closed persisted in cookie `sidebar_state` (`"true"`/`"false"`), read server-side in root layout.
- Theme via `next-themes` with `defaultTheme="system"`.
- `API_BASE_URL` is empty string in production (same-origin), `http://localhost:8080` in dev — set via `NEXT_PUBLIC_API_URL`.
- UI preferences (`ownerOnly`, `operatorMine`, `pageSize`, `sidebarExpandedGroups`) are persisted in cookies (`oops_owner_only`, `oops_operator_mine`, `oops_page_size`, `oops_sidebar_groups`), read server-side in `app/layout.tsx`, and provided via `contexts/preferences-context.tsx` so SSR and client hydration stay in sync without flicker or duplicate fetches.

## Database Migrations

OOPS uses **Goose** (`github.com/pressly/goose/v3`) with embedded SQL files under `migrations/` to apply migrations automatically during startup (`store.Migrate`).

- Upgrading from the Java backend requires running the latest Java version (Flyway V26) first. Consequently, `migrations/00001_initial_schema.sql` is an idempotent `CREATE TABLE IF NOT EXISTS` snapshot of the complete V26 schema (all 14 tables and indexes), so it safely creates tables on a fresh database and no-ops on an already-migrated V26 database.
- Future schema changes must be added as append-only numbered Goose SQL files (`00002_...sql`, etc.).
- Never declare a new enum-backed column as a MySQL `ENUM(...)` — always use `varchar(255)`.
- Never perform timezone conversions in Go code; rely on the MySQL driver's `loc` parameter in `database.dsn` (`parseTime=true&loc=Local` or `Asia%2FShanghai`, etc.).

## Configuration Notes

Default admin credentials: `admin` / `admin.password` from `config.toml` (or legacy `oops.admin.password` in `application.yml`, defaults to `admin123` if unset), created on first startup if no admin exists.

MySQL and all other OOPS settings are provided in `config.toml` (or legacy `application.yml`). All compose stacks bind-mount `docker/config.toml` to `/app/config/config.toml`; `docker-compose.yml` and `docker-compose.build.yml` expect scenario A (bundled `mysql` service hostname), while `docker-compose.local.yml` expects scenario B (external MySQL via `host.docker.internal` or any reachable host).

**All-in-one container** (`docker/all-in-one/`): Nginx (port 80) reverse-proxies `/api/`, `/openapi/`, and `/mcp` to the Go backend (port 8080) and `/` to Next.js (port 3000). Runtime image is `node:22-slim` with the statically linked `/app/oops` Go binary copied from the `golang:1.27-alpine` builder stage. `NEXT_PUBLIC_API_URL=/api` and `TZ=Asia/Shanghai` are set. The entrypoint monitors all three PIDs (Go backend, Node, Nginx); if any process dies it kills the others and exits non-zero.

**Multi-service stack**: `docker/docker-compose.yml` uses prebuilt backend/frontend images; `docker/docker-compose.build.yml` and `docker/docker-compose.local.yml` build locally. The backend runtime image from [docker/Dockerfile.backend](docker/Dockerfile.backend) is `alpine:3.21` (~70MB with the statically linked Go binary); the frontend runtime image from [docker/Dockerfile.frontend](docker/Dockerfile.frontend) is `node:22-slim`; nginx uses `nginx:1.27-alpine` with [docker/nginx.conf](docker/nginx.conf) bind-mounted to `/etc/nginx/conf.d/default.conf`. Upstreams use Docker DNS service names (`backend:8080`, `frontend:3000`).

**Config injection precedence**: `--config` flag → `OOPS_CONFIG` env → legacy `SPRING_CONFIG_LOCATION` env → `./config/config.toml` (and `/app/config/config.toml`, `./config.toml`) → legacy `./config/application.yml` (and `/app/config/application.yml`, `./application.yml`) → built-in defaults.

**Nginx**: `client_max_body_size 50m`. `proxy_read_timeout 1h` and `add_header X-Accel-Buffering no` on `/api/` and `/openapi/` for streaming/WebSocket. Both `nginx.conf` files share these settings.

## Testing

- **Backend unit & race tests**: `go test -race ./...` covers `config`, `crypto`, `cronexpr`, `k8smeta`, `domain`, `store` (unit + MySQL integration via `OOPS_TEST_MYSQL_DSN`), `kubernetes` (fake client-go + dynamic client), `metrics`, `storage`, `gitclient`, `registry`, `feishu`, `service`, `scheduler`, `transport/httpapi`, and `transport/mcp`.
- **Frontend tests**: `cd web && pnpm test && pnpm lint && pnpm build`.
- **Skill CLI tests**: `python3 -m unittest discover -s tests/skill -p 'test_*.py' -v`.
- **End-to-end integration suite**: `tests/integration/run.sh` (supports `--contract`, `--module ...`, and full k3s cluster runs; optional `OOPS_TEST_MYSQL_PORT` and `OOPS_TEST_BACKEND_PORT` overrides).

## Code Style

### Backend
- Idiomatic Go (`gofmt`, `go vet`, explicit error handling, `context.Context` propagation, race-free concurrency).
- Consumer-defined interfaces: callers declare minimal interfaces for dependencies they invoke; concrete infrastructure packages (`store`, `kubernetes`, `feishu`, `storage`, `metrics`, `gitclient`) return concrete structs and never import interface packages.
- Constructor-based dependency injection wired in `cmd/oops/main.go`.
- Clear descriptive identifiers and clean package boundaries (`domain` and `service` never import `k8s.io/client-go`, `database/sql`, or HTTP transport packages).

### Frontend
- ESLint config in `web/eslint.config.mjs`
- TypeScript strict mode enabled
- Tailwind CSS for styling
- Component imports use `@/components/` path alias
- Try shadcn/ui components first. Use the auto-install feature: `npx shadcn add <component>`
- **All interactive elements must show the pointer cursor on hover** — add `cursor-pointer` to every clickable element (`<button>`, icon buttons, clickable `<div>`/`<span>`, custom controls). Tailwind v4 no longer defaults buttons to `cursor: pointer`, so it must be explicit. Pair it with `disabled:cursor-not-allowed` for elements that can be disabled.

## Repo-Vendored Deploy CLI

`skills/oops/SKILL.md` ships a Python launcher (`skills/oops/scripts/launcher.py`) for end-to-end deploys: create app → configure build → bind env → set service → set runtime → trigger pipeline → wait for rollout. The business CLI lives in `assets/skill/oops.py` and ships embedded inside the Go binary; change that file when adding commands. `SkillScriptController` serves its SHA-256 at `GET /openapi/skill/oops.py/hash` and its exact source bytes at `GET /openapi/skill/oops.py`, both authenticated with the normal OpenAPI token and marked `no-store`. Before every business command, the launcher checks the hash, downloads changed source, verifies it and atomically caches it by endpoint under `~/.oops/cache/skill/`; update failures stop execution instead of using stale code. Only local `auth set/status` and unconfigured bootstrap help skip the check. Existing skill installations must adopt the launcher once; later business-script changes follow the connected server automatically. The launcher protocol and local auth/config format are stable compatibility contracts. It targets the `/openapi/**` surface and is the preferred entry point when an agent needs to drive OOPS programmatically — prefer it over hand-rolled curl chains. The skill enforces a per-step confirmation policy for write actions.

## Collaboration

When committing, follow the repository's existing detailed commit style:

- Use a conventional commit subject (`type(scope): summary`).
- Include a meaningful body for non-trivial changes, explaining what changed and why in concise paragraphs.
- Include co-author information for the assisting AI coding agent using a `Co-authored-by:` trailer.
