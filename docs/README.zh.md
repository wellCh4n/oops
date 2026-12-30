# OOPS
> Kubernetes Is All You Need

<img src="../web/public/icon.png" width="120" alt="OOPS logo">

OOPS 是一个 Kubernetes PaaS，**人和 AI Agent 都是平等的操作者**。部署应用、管理多集群、运行沙箱命令、配置域名——既能在简洁的 Web UI 中完成，也可以通过内置的 MCP 服务（`/mcp`）、OpenAPI 或 [OOPS CLI Skill](../skills/oops/SKILL.md) 由程序驱动。

[English](../README.md)

[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/oops)](https://artifacthub.io/packages/search?repo=oops)
[![React Doctor](https://www.react.doctor/share/badge?p=oops&s=84&w=232&f=60)](https://www.react.doctor/share?p=oops&s=84&w=232&f=60)

![应用列表](../snapshots/applications.png)

## 为什么选择 OOPS？

KubeSphere、Rainbond、ArgoCD 各自解决了 Kubernetes 的一块真实问题——但它们都默认**人**是唯一的操作者。OOPS 保留完整的用户体验，同时让 Agent 也能用同一套接口操作平台：

| 项目 | 服务对象 | OOPS 的差别 |
|---|---|---|
| **KubeSphere** | 用插件生态搭建企业 IDP 的平台团队 | 接口少而聚焦——同一个动作在 UI 和 API 上都能完成，不用研究插件框架 |
| **Rainbond** | 不想学习 Kubernetes 的开发者 | 对开发者同样简单，并额外提供 API，让 Agent 也能驱动 |
| **ArgoCD** | 把 Git 和集群保持一致的 GitOps 流水线 | 人或 Agent 都能从 Git、代码压缩包或预构建容器镜像部署，Git 不是必须 |

## 功能特性

| 模块 | 能力 |
|---|---|
| **构建与部署** | 支持 Git、ZIP 或预构建镜像（跳过构建）；仓库/内联 Dockerfile；可选 Buildah 层缓存；分步 SSE 实时日志；一键回滚 |
| **运行与配置** | 按环境配置 CPU/内存配额、副本数、探针、ServiceAccount、节点亲和性与定时重启；ConfigMap、Secret、文件挂载与 dotenv 导入导出 |
| **观测与告警** | Pod 实时日志与按时段下载、浏览器终端、在线文件编辑、K8s 事件、Prometheus 历史用量图表，以及飞书流水线通知与资源告警 |
| **Agent 自动化** | 内置无状态 MCP 服务（`/mcp`）、`/openapi/**` 接口与自动跟随服务端更新的 [CLI Skill](../skills/oops/SKILL.md)，共用个人 Access Token 与权限 |
| **内置沙箱** | 类似 [OpenSandbox](https://github.com/alibaba/OpenSandbox) 的 K8s 隔离工作区，支持一次性流式执行与带浏览器/API 终端的长驻实例 |
| **多集群管理** | 多集群统一控制台、节点资源用量与分配视图、暂停/恢复节点调度，以及应用跨命名空间迁移 |
| **域名与权限** | 按环境管理域名与通配符域名、自动/自定义 TLS、单域名 HTTP Basic Auth、归属者/协作者权限控制，以及飞书 OAuth 与离职自动禁用 |
| **IDE 与静态资产** | 支持为 Git 应用按需启动 code-server IDE，并提供基于 S3 的静态资产管理 |

## 接入 AI Agent

在 **系统设置 → 个人资料** 中生成个人 Access Token 后，即可直接接入 OOPS 内置的无状态 Streamable HTTP MCP 服务：

```bash
claude mcp add --transport http oops https://oops.example.com/mcp \
  --header "Authorization: Bearer $OOPS_TOKEN"
```

**Cursor**、**Codex**、**VS Code** 及通用 MCP 客户端的配置片段，以及完整工具清单和 `/openapi/**` 文档均已内置在 UI 的 **帮助 → MCP**（`/help/mcp`）与 **帮助 → OpenAPI**（`/help/docs`）页面中。偏好 CLI 流程时，也可直接使用自动跟随服务端更新的 [OOPS CLI Skill](../skills/oops/SKILL.md)。

## 环境要求

| 组件 | 是否必需 | 用途 |
|---|---|---|
| Kubernetes 集群（1.22+） | 是 | 运行应用、流水线和 IDE |
| MySQL 8.x | 是 | 持久化 OOPS 元数据与多实例协调锁 |
| 容器镜像仓库 | Git/ZIP 构建必需 | 流水线镜像推送 / 拉取及可选层缓存 |
| Traefik v3 | 否 | Ingress、HTTPS 路由与 HTTP Basic Auth |
| S3 兼容对象存储 | 否 | ZIP 源码上传与静态资产 |
| Prometheus 兼容监控后端 | 否 | Pod 历史 CPU / 内存用量图表与资源告警 |

## 快速开始

### 一行命令本地完整体验（k3d / kind）

自动创建本地 Kubernetes 集群与本地镜像仓库，通过 Helm 部署 OOPS，并将该集群自动注册为默认环境 `local`：

```bash
./scripts/try-local.sh
# 体验结束后一键清理：
./scripts/try-local.sh down
```

### Kubernetes 部署（Helm）

直接从 GHCR OCI Chart 仓库安装（随每次版本 Tag 自动发布），或使用仓库内 `./charts/oops`：

```bash
helm install oops oci://ghcr.io/wellch4n/charts/oops \
  --namespace oops --create-namespace
```

端口转发访问（或在 [charts/oops/values.yaml](../charts/oops/values.yaml) 中开启 `ingress.enabled=true`）：

```bash
kubectl -n oops port-forward svc/oops 8080:80
```

### Docker Compose

拉取预构建镜像（`ghcr.io/wellch4n/oops-backend:latest` 与 `ghcr.io/wellch4n/oops-frontend:latest`）并附带 MySQL 8.4：

```bash
cp docker/application.yml.example docker/application.yml
# 编辑 docker/application.yml — 修改密钥及可选功能配置
docker compose -f docker/docker-compose.yml up -d
```

打开 <http://localhost:8080>，使用默认管理员账号 `admin` / `admin123` 登录（可在 `application.yml` 中修改 `oops.admin.password`，或在 Helm 中通过 `--set config.admin.password=...` 覆盖）。

<details>
<summary>其他部署方式（本地构建 Docker 镜像 / 从源码运行）</summary>

### Docker Compose（源码构建）

自带 MySQL：

```bash
docker compose -f docker/docker-compose.build.yml up -d --build
```

已有 MySQL — 先修改 `docker/application.yml` 中的 `database.dsn` 配置：

```bash
docker compose -f docker/docker-compose.local.yml up -d --build
```

### 从源码运行

需要 Go 1.27+ 和 Node.js 22+（搭配 pnpm）。

```bash
# 后端
cp config/application.yml.example config/application.yml
go run ./cmd/oops

# 前端
cd web && pnpm install && pnpm dev
```

</details>

## 更多截图

<details>
<summary>展开查看其余 7 张界面截图（域名管理、应用配置、流水线、发布详情、Pod 状态、集群节点、MCP 集成）</summary>

| 域名管理 | 应用配置 |
|---|---|
| ![domains.png](../snapshots/domains.png) | ![app_config.png](../snapshots/app_config.png) |

| 流水线列表 | 发布详情与实时日志 |
|---|---|
| ![pipelines.png](../snapshots/pipelines.png) | ![pipeline_detail.png](../snapshots/pipeline_detail.png) |

| Pod 运行状态 | 集群节点 |
|---|---|
| ![pod_status.png](../snapshots/pod_status.png) | ![nodes.png](../snapshots/nodes.png) |

### 内置 MCP 集成

![mcp_integration.png](../snapshots/mcp_integration.png)

</details>

## 文档

- [工作原理](architecture.zh.md) — 应用构建与部署流水线流程图及状态机
- [OOPS CLI Skill](../skills/oops/SKILL.md) — 面向 Agent 的 CLI 启动器与端到端部署流程
- 内置文档 — UI 内提供交互式 MCP 接入文档（`/help/mcp`）与 OpenAPI 文档（`/help/docs`）

## 许可证

本项目基于 Apache License 2.0 开源。详见 [LICENSE](../LICENSE) 文件。
