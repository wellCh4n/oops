import { apiFetch } from "./client"
import { watchSse, watchSseUntilEnd, SseEndingStreamHandlers, SseWatchOptions } from "./sse"
import { ActiveDeployment, Application, ApiResponse, ApplicationBuildConfig, ApplicationRuntimeSpec, ApplicationExpertConfig, ApplicationResource, PodMetric, PodMetricHistory, ApplicationEnvironment, ApplicationPodStatus, ApplicationEvent, ConfigMap, ApplicationServiceConfig, ClusterDomainInfo, DeployRequest, LogBatch, Page, LastSuccessfulPipelineInfo } from "./types"

export interface BuildSourceUploadRequest {
  fileName: string
  fileSize: number
  contentType?: string
}

export interface BuildSourceUploadResponse {
  objectKey: string
  objectUrl: string
  uploadUrl: string
  headers: Record<string, string>
}

export const getApplications = async (
  namespace: string,
  keyword?: string,
  page?: number,
  size?: number,
  ownerOnly?: boolean
): Promise<ApiResponse<Page<Application>>> => {
  const params = new URLSearchParams()
  if (keyword) params.set("keyword", keyword)
  if (page !== undefined) params.set("page", String(page))
  if (size !== undefined) params.set("size", String(size))
  if (ownerOnly !== undefined) params.set("ownerOnly", String(ownerOnly))
  const queryString = params.toString()
  const url = `/api/namespaces/${namespace}/applications${queryString ? `?${queryString}` : ""}`
  const response = await apiFetch(url)
  if (!response.ok) {
    throw new Error("Failed to fetch applications")
  }
  return response.json() as Promise<ApiResponse<Page<Application>>>
}

// Every in-flight pipeline of a namespace scope ("all" spans every namespace). Deliberately
// light so the application list can poll it without re-fetching the applications themselves.
export const getActiveDeployments = async (namespace: string): Promise<ApiResponse<ActiveDeployment[]>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/active-deployments`)
  if (!response.ok) {
    throw new Error("Failed to fetch active deployments")
  }
  return response.json() as Promise<ApiResponse<ActiveDeployment[]>>
}

export const getApplicationService = async (namespace: string, name: string): Promise<ApiResponse<ApplicationServiceConfig>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/service`)
  if (!response.ok) {
    throw new Error("Failed to fetch application service config")
  }
  return response.json() as Promise<ApiResponse<ApplicationServiceConfig>>
}

export const updateApplicationService = async (
  namespace: string,
  name: string,
  config: Pick<ApplicationServiceConfig, "port" | "internalPorts" | "environmentConfigs">
): Promise<ApiResponse<boolean>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/service`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(config),
  })
  if (!response.ok) {
    throw new Error("Failed to update application service config")
  }
  return response.json() as Promise<ApiResponse<boolean>>
}

export const getApplication = async (namespace: string, name: string): Promise<ApiResponse<Application>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}`)
  if (!response.ok) {
    throw new Error("Failed to fetch application")
  }
  return response.json() as Promise<ApiResponse<Application>>
}

export const createApplication = async (application: Partial<Application>): Promise<ApiResponse<string>> => {
  const response = await apiFetch(`/api/namespaces/${application.namespace}/applications`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(application),
  })
  if (!response.ok) {
    throw new Error("Failed to create application")
  }
  return response.json() as Promise<ApiResponse<string>>
}

export const updateApplication = async (application: Partial<Application>): Promise<ApiResponse<boolean>> => {
  const response = await apiFetch(`/api/namespaces/${application.namespace}/applications/${application.name}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(application),
  })
  if (!response.ok) {
    throw new Error("Failed to update application")
  }
  return response.json() as Promise<ApiResponse<boolean>>
}

export const deleteApplication = async (namespace: string, id: string): Promise<void> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${id}`, {
    method: "DELETE",
  })
  if (!response.ok) {
    throw new Error("Failed to delete application")
  }
}

export interface NamespaceMigrationResult {
  sourceNamespace: string
  targetNamespace: string
  migratedEnvironments: string[]
  failedEnvironments: string[]
}

export const migrateApplicationNamespace = async (
  namespace: string,
  name: string,
  targetNamespace: string
): Promise<ApiResponse<NamespaceMigrationResult>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/namespace-migration`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ targetNamespace }),
  })
  if (!response.ok) {
    throw new Error("Failed to migrate application namespace")
  }
  return response.json() as Promise<ApiResponse<NamespaceMigrationResult>>
}

export const getApplicationBuildConfig = async (namespace: string, name: string): Promise<ApiResponse<ApplicationBuildConfig>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/build/config`)
  if (!response.ok) {
    throw new Error("Failed to fetch application build config")
  }
  return response.json() as Promise<ApiResponse<ApplicationBuildConfig>>
}

export interface GitBranch {
  name: string
  commitId: string
  commitMessage?: string | null
  commitAuthor?: string | null
  committedAt?: string | null
}

export const getApplicationBranches = async (
  namespace: string,
  name: string,
  env: string,
  branch?: string
): Promise<ApiResponse<GitBranch[]>> => {
  const params = new URLSearchParams({ environment: env })
  const trimmedBranch = branch?.trim()
  if (trimmedBranch) {
    params.set("branch", trimmedBranch)
  }
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/branches?${params.toString()}`)
  if (!response.ok) {
    throw new Error("Failed to fetch application branches")
  }
  return response.json() as Promise<ApiResponse<GitBranch[]>>
}

export const getApplicationBranchCommit = async (
  namespace: string,
  name: string,
  env: string,
  branch: string
): Promise<ApiResponse<GitBranch | null>> => {
  const params = new URLSearchParams({ environment: env, branch: branch.trim() })
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/branches/commit?${params.toString()}`)
  if (!response.ok) {
    throw new Error("Failed to fetch branch commit")
  }
  return response.json() as Promise<ApiResponse<GitBranch | null>>
}

export const updateApplicationBuildConfig = async (namespace: string, name: string, config: ApplicationBuildConfig): Promise<ApiResponse<boolean>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/build/config`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(config),
  })
  if (!response.ok) {
    throw new Error("Failed to update application build config")
  }
  return response.json() as Promise<ApiResponse<boolean>>
}

export const createApplicationBuildSourceUpload = async (
  namespace: string,
  name: string,
  payload: BuildSourceUploadRequest
): Promise<ApiResponse<BuildSourceUploadResponse>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/deployments/source-upload`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  })
  if (!response.ok) {
    throw new Error("Failed to create build source upload")
  }
  return response.json() as Promise<ApiResponse<BuildSourceUploadResponse>>
}

export const getApplicationRuntimeSpec = async (namespace: string, name: string): Promise<ApiResponse<ApplicationRuntimeSpec>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/runtime-spec`)
  if (!response.ok) {
    throw new Error("Failed to fetch application runtime spec")
  }
  return response.json() as Promise<ApiResponse<ApplicationRuntimeSpec>>
}

export const getApplicationExpertConfig = async (namespace: string, name: string): Promise<ApiResponse<ApplicationExpertConfig>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/expert-config`)
  if (!response.ok) {
    throw new Error("Failed to fetch application expert config")
  }
  return response.json() as Promise<ApiResponse<ApplicationExpertConfig>>
}

export const updateApplicationExpertConfig = async (
  namespace: string,
  name: string,
  expertConfig: Pick<ApplicationExpertConfig, "environmentConfigs">
): Promise<ApiResponse<boolean>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/expert-config`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(expertConfig),
  })
  if (!response.ok) {
    throw new Error("Failed to save application expert config")
  }
  return response.json() as Promise<ApiResponse<boolean>>
}

export const getApplicationResources = async (namespace: string, name: string, env: string): Promise<ApiResponse<ApplicationResource[]>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/resources?environment=${encodeURIComponent(env)}`)
  if (!response.ok) {
    throw new Error("Failed to fetch application resources")
  }
  return response.json() as Promise<ApiResponse<ApplicationResource[]>>
}

export const getApplicationMetrics = async (namespace: string, name: string, env: string): Promise<ApiResponse<PodMetric[]>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/metrics?environment=${encodeURIComponent(env)}`)
  if (!response.ok) {
    throw new Error("Failed to fetch application metrics")
  }
  return response.json() as Promise<ApiResponse<PodMetric[]>>
}

export type MetricHistoryRange = "30m" | "1h" | "6h" | "24h"
export type MetricAggregation = "avg" | "max"

export const getApplicationMetricsHistory = async (
  namespace: string,
  name: string,
  env: string,
  range: MetricHistoryRange,
  agg: MetricAggregation
): Promise<ApiResponse<PodMetricHistory>> => {
  const query = new URLSearchParams({ environment: env, range, agg })
  const response = await apiFetch(
    `/api/namespaces/${namespace}/applications/${name}/metrics/history?${query.toString()}`
  )
  if (!response.ok) {
    throw new Error("Failed to fetch application metrics history")
  }
  return response.json() as Promise<ApiResponse<PodMetricHistory>>
}

export const getApplicationEnvironments = async (namespace: string, name: string): Promise<ApiResponse<ApplicationEnvironment[]>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/environments`)
  if (!response.ok) {
    throw new Error("Failed to fetch application environments")
  }
  return response.json() as Promise<ApiResponse<ApplicationEnvironment[]>>
}

export const getApplicationConfigMaps = async (namespace: string, name: string, environment: string): Promise<ApiResponse<ConfigMap[]>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/configmaps?environment=${environment}`)
  if (!response.ok) {
    throw new Error("Failed to fetch application config maps")
  }
  return response.json() as Promise<ApiResponse<ConfigMap[]>>
}

export const updateApplicationConfigMaps = async (namespace: string, name: string, environment: string, configMaps: ConfigMap[]): Promise<ApiResponse<boolean>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/configmaps?environment=${environment}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(configMaps),
  })
  if (!response.ok) {
    throw new Error("Failed to update application config maps")
  }
  return response.json() as Promise<ApiResponse<boolean>>
}

export const updateApplicationRuntimeSpec = async (
  namespace: string,
  name: string,
  runtimeSpec: Pick<ApplicationRuntimeSpec, "environmentConfigs" | "healthCheck">
): Promise<ApiResponse<boolean>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/runtime-spec`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(runtimeSpec),
  })
  if (!response.ok) {
    throw new Error("Failed to save application runtime spec")
  }
  return response.json() as Promise<ApiResponse<boolean>>
}

export const deployApplication = async (
  namespace: string,
  name: string,
  payload: DeployRequest
): Promise<ApiResponse<string>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/deployments`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  })
  if (!response.ok) {
    throw new Error("Failed to deploy application")
  }
  return response.json() as Promise<ApiResponse<string>>
}

export const getApplicationStatus = async (namespace: string, name: string, env: string): Promise<ApiResponse<ApplicationPodStatus[]>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/status?environment=${env}`)
  if (!response.ok) {
    throw new Error("Failed to fetch application status")
  }
  return response.json() as Promise<ApiResponse<ApplicationPodStatus[]>>
}

export const getApplicationEvents = async (
  namespace: string,
  name: string,
  env: string,
  options?: { since?: string; limit?: number }
): Promise<ApiResponse<ApplicationEvent[]>> => {
  const params = new URLSearchParams({ environment: env })
  if (options?.since) params.set("since", options.since)
  if (options?.limit !== undefined) params.set("limit", String(options.limit))

  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/events?${params.toString()}`)
  if (!response.ok) {
    throw new Error("Failed to fetch application events")
  }
  return response.json() as Promise<ApiResponse<ApplicationEvent[]>>
}

// Events streamed by GET /api/namespaces/{ns}/applications/{name}/status/watch.
// Backend emits `status` with the full pod list snapshot whenever any pod
// in the application changes.
export type ApplicationStatusEvents = {
  status: ApplicationPodStatus[]
}

const SNAPSHOT_SSE_HIDDEN_PAUSE_MS = 30_000

export const watchApplicationStatus = (
  namespace: string,
  name: string,
  env: string,
  options: Omit<SseWatchOptions<ApplicationStatusEvents>, "url">
): (() => void) => {
  return watchSse<ApplicationStatusEvents>({
    url: `/api/namespaces/${namespace}/applications/${name}/status/watch?environment=${encodeURIComponent(env)}`,
    pauseWhenHiddenAfterMs: SNAPSHOT_SSE_HIDDEN_PAUSE_MS,
    ...options,
  })
}

export interface PodLogHandlers extends SseEndingStreamHandlers {
  onLog: (batch: LogBatch) => void
  // A message from the server saying why there is nothing to show (the pod is gone…).
  onError: (message: string) => void
}

// Tails a pod's log and follows it until the container's output ends. A dropped connection is
// the browser's own reconnect, resuming from the last event id, so nothing is replayed.
export const streamPodLog = (
  namespace: string,
  name: string,
  podName: string,
  env: string,
  handlers: PodLogHandlers
): (() => void) => {
  return watchSseUntilEnd<{ log: LogBatch; error: string }>(
    `/api/namespaces/${namespace}/applications/${name}/pods/${podName}/log?environment=${encodeURIComponent(env)}`,
    {
      log: handlers.onLog,
      error: handlers.onError,
    },
    handlers
  )
}

// Fetches one pod's log between two instants (either optional) as a text blob for saving; the
// file name comes from the server's Content-Disposition so it matches what the API named it.
export const downloadPodLog = async (
  namespace: string,
  name: string,
  podName: string,
  env: string,
  window: { since?: Date; until?: Date }
): Promise<{ blob: Blob; fileName: string }> => {
  const search = new URLSearchParams({ environment: env })
  if (window.since) search.set("since", window.since.toISOString())
  if (window.until) search.set("until", window.until.toISOString())
  const response = await apiFetch(
    `/api/namespaces/${namespace}/applications/${name}/pods/${podName}/log/download?${search.toString()}`
  )
  if (!response.ok) {
    throw new Error("Failed to download pod log")
  }
  const contentType = response.headers.get("content-type") ?? ""
  if (contentType.includes("application/json")) {
    const body = (await response.json()) as ApiResponse<unknown>
    throw new Error(body.message || "Failed to download pod log")
  }
  const disposition = response.headers.get("content-disposition") ?? ""
  const match = /filename\*=UTF-8''([^;]+)|filename="?([^";]+)"?/i.exec(disposition)
  const fileName = match ? decodeURIComponent(match[1] ?? match[2]) : `${podName}.log`
  return { blob: await response.blob(), fileName }
}

export interface PodLogRetention {
  maxFileSize: string | null
  maxFiles: number | null
}

export const getPodLogRetention = async (namespace: string, name: string, podName: string, env: string): Promise<PodLogRetention> => {
  const response = await apiFetch(
    `/api/namespaces/${namespace}/applications/${name}/pods/${podName}/log/retention?environment=${encodeURIComponent(env)}`
  )
  const body = (await response.json()) as ApiResponse<PodLogRetention>
  return body.data ?? { maxFileSize: null, maxFiles: null }
}

export const restartApplicationPod = async (namespace: string, name: string, podName: string, env: string): Promise<ApiResponse<boolean>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/pods/${podName}/restart?environment=${env}`, {
    method: "PUT",
  })
  if (!response.ok) {
    throw new Error("Failed to restart application pod")
  }
  return response.json() as Promise<ApiResponse<boolean>>
}

export interface ServiceHostConflict {
  namespace: string
  applicationName: string
  environment: string
}

export const checkApplicationServiceHost = async (
  namespace: string,
  name: string,
  host: string
): Promise<ApiResponse<ServiceHostConflict | null>> => {
  const response = await apiFetch(
    `/api/namespaces/${namespace}/applications/${name}/service/host-check?host=${encodeURIComponent(host)}`
  )
  if (!response.ok) {
    throw new Error("Failed to check service host")
  }
  return response.json() as Promise<ApiResponse<ServiceHostConflict | null>>
}

export const getClusterDomain = async (namespace: string, name: string, env: string): Promise<ApiResponse<ClusterDomainInfo>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/service/cluster-domain?environment=${env}`)
  if (!response.ok) {
    throw new Error("Failed to fetch cluster domain")
  }
  return response.json() as Promise<ApiResponse<ClusterDomainInfo>>
}

export const getLastSuccessfulPipeline = async (namespace: string, name: string): Promise<ApiResponse<LastSuccessfulPipelineInfo | null>> => {
  const response = await apiFetch(`/api/namespaces/${namespace}/applications/${name}/last-successful-pipeline`)
  if (!response.ok) {
    throw new Error("Failed to fetch last successful pipeline")
  }
  return response.json() as Promise<ApiResponse<LastSuccessfulPipelineInfo | null>>
}

export const searchAllApplications = async (keyword: string = ""): Promise<ApiResponse<Application[]>> => {
  const url = `/api/search/applications?keyword=${encodeURIComponent(keyword)}`
  const response = await apiFetch(url)
  if (!response.ok) {
    throw new Error("Failed to search applications")
  }
  return response.json() as Promise<ApiResponse<Application[]>>
}
