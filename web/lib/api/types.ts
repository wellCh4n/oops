export interface ClusterDomainInfo {
  internalDomain: string | null
  externalDomains: string[] | null
}

export interface ApiResponse<T> {
  success: boolean
  message: string
  data: T
}

export interface Page<T> {
  total: number
  data: T[]
  size: number
  totalPages: number
}

export interface Environment {
  id: string
  name: string
  kubernetesApiServer: KubernetesApiServer
  workNamespace: string
  imageRepository: ImageRepository
  gitCredential?: GitCredential
  buildStorageClass?: string
}

interface KubernetesApiServer {
  url: string,
  token: string
}

interface ImageRepository {
  url: string,
  username?: string,
  password?: string
}

interface GitCredential {
  username?: string,
  password?: string,
  privateKey?: string
}

export interface Namespace {
  id: string
  name: string
  description?: string
}

export interface NodeStatus {
  name: string
  hostname: string
  ready: boolean
  schedulable: boolean
  roles: string
  internalIP: string
  kubeletVersion: string
  osImage: string
  containerRuntimeVersion: string
  cpu: string
  cpuAllocatableMillis?: number | null
  memory: string
  memoryAllocatableBytes?: number | null
  pods: string
  creationTimestamp: string
}

export interface NodeMetric {
  nodeName: string
  cpuMillis?: number | null
  memoryBytes?: number | null
  cpuRequestMillis?: number | null
  cpuLimitMillis?: number | null
  memoryRequestBytes?: number | null
  memoryLimitBytes?: number | null
}

export interface Application {
  id: string
  workspaceId?: string
  name: string
  description?: string
  // The UI shows the application's initials when no emoji is set.
  icon?: string
  namespace: string
  owner?: string
  ownerName?: string
  collaborators?: string[]
  collaboratorNames?: Record<string, string>
  sourceType?: ApplicationSourceType
  createdTime?: string
  // Update only: the environment bindings, saved with the profile in one request. Omitted means unchanged.
  environments?: ApplicationEnvironment[]
}

// An in-flight pipeline, fetched for a whole namespace scope at once so the application
// list can mark the applications that are currently deploying.
export interface ActiveDeployment {
  namespace: string
  applicationName: string
  pipelineId: string
  environment: string
  status: PipelineStatus
  createdTime?: string
}

type DockerFileType = 'BUILTIN' | 'USER'

interface DockerFileConfig {
  type: DockerFileType
  path?: string
  content?: string
}

export interface ApplicationBuildConfig {
  id?: string
  namespace: string
  applicationName: string
  sourceType?: ApplicationSourceType
  // Git URL, used when sourceType is GIT.
  repository?: string
  // Image name without a tag, used when sourceType is IMAGE (the tag is chosen per publish).
  // Separate from repository so switching source keeps both values.
  image?: string
  dockerFileConfig?: DockerFileConfig
  buildImage?: string
  environmentConfigs?: ApplicationBuildEnvironmentConfig[]
}

export type ApplicationSourceType = 'GIT' | 'ZIP' | 'IMAGE'

interface GitDeployStrategyParam {
  type: 'GIT'
  branch?: string
}

interface ZipDeployStrategyParam {
  type: 'ZIP'
  objectKey?: string
  url?: string
}

interface ImageDeployStrategyParam {
  type: 'IMAGE'
  tag: string
}

export interface GitPublishConfig {
  type: 'GIT'
  repository?: string | null
  branch?: string | null
}

export interface ZipPublishConfig {
  type: 'ZIP'
  objectKey?: string | null
  url?: string | null
}

export interface ImagePublishConfig {
  type: 'IMAGE'
  repository?: string | null
  tag?: string | null
}

export type PublishConfig = GitPublishConfig | ZipPublishConfig | ImagePublishConfig

export type DeployStrategyParam = GitDeployStrategyParam | ZipDeployStrategyParam | ImageDeployStrategyParam

export interface DeployRequest {
  environment: string
  deployMode?: DeployMode
  rolloutStrategy?: RolloutStrategy
  strategy: DeployStrategyParam
}

/** An environment variable of the compile step, and a `--build-arg` of the image build. */
export interface BuildVariable {
  name: string
  value: string
}

export interface ApplicationBuildEnvironmentConfig {
  environment: string
  buildCommand?: string
  buildVariables?: BuildVariable[] | null
}

/** What a pipeline's build was started with, captured when the pipeline was created. */
export interface PipelineBuildConfig {
  buildVariables: BuildVariable[]
}

export interface ApplicationEnvironment {
  id?: string
  namespace: string
  applicationName: string
  environment: string
}

export interface ApplicationRuntimeSpec {
  id?: string
  namespace: string
  applicationName: string
  environmentConfigs?: ApplicationRuntimeSpecEnvironmentConfig[] | null
  healthCheck?: ApplicationRuntimeSpecHealthCheck | null
}

export interface ApplicationRuntimeSpecEnvironmentConfig {
  environment: string
  // Every field besides environment can come back null from the API (e.g. when unset in the
  // stored JSON blob or synced back from a cluster StatefulSet without CPU/memory limits).
  replicas?: number | null
  cpuRequest?: string | null
  cpuLimit?: string | null
  memoryRequest?: string | null
  memoryLimit?: string | null
}

export interface ApplicationExpertConfig {
  id?: string
  namespace: string
  applicationName: string
  environmentConfigs?: ApplicationExpertConfigEnvironmentConfig[]
}

export interface ApplicationExpertConfigEnvironmentConfig {
  environment: string
  // Every field but the environment is null for a config saved before that field existed: the stored
  // JSON blob has no entry for it and the API serializes the missing value as null.
  serviceAccountName?: string | null
  priority?: string | null
  scheduledRestartEnabled?: boolean | null
  scheduledRestartCron?: string | null
  nodeNames?: string[] | null
}

export interface ApplicationResource {
  kind: string
  name: string
  data: string
}

export interface PodMetric {
  podName: string
  cpuMillis: number
  memoryBytes: number
}

export interface PodMetricPoint {
  timestamp: number
  cpuMillis: number
  memoryBytes: number
}

export interface PodMetricSeries {
  podName: string
  points: PodMetricPoint[]
}

export interface PodMetricHistory {
  /** Spacing of the returned points in seconds, after server-side downsampling. */
  intervalSeconds: number
  /** How samples were combined into each returned point. */
  aggregation: "avg" | "max"
  series: PodMetricSeries[]
}

interface ApplicationRuntimeSpecHealthCheck {
  liveness?: ApplicationRuntimeSpecProbe | null
  readiness?: ApplicationRuntimeSpecProbe | null
}

interface ApplicationRuntimeSpecProbe {
  enabled?: boolean | null
  path?: string | null
  initialDelaySeconds?: number | null
  periodSeconds?: number | null
  timeoutSeconds?: number | null
  failureThreshold?: number | null
}

export interface ApplicationPodStatus {
  name: string
  namespace: string
  status: string
  podIP: string
  nodeName: string
  revision?: string | null
  containers: ApplicationContainerStatus[]
}

export interface ApplicationEvent {
  time: string
  type?: string | null
  resourceKind?: string | null
  resourceName?: string | null
  reason?: string | null
  message?: string | null
  count?: number | null
}

interface ApplicationContainerStatus {
  name: string
  image: string
  ready: boolean
  restartCount: number
  startedAt?: string | null
  reason?: string | null
}

type PipelineStatus = 'INITIALIZED' | 'RUNNING' | 'BUILD_SUCCEEDED' | 'DEPLOYING' | 'ROLLING_OUT' | 'PAUSED' | 'STOPPED' | 'SUCCEEDED' | 'ERROR'

export type DeployMode = 'IMMEDIATE' | 'MANUAL'

export type RolloutStrategy = 'FULL' | 'CANARY'

export interface RolloutState {
  totalReplicas: number
  targetReplicas: number
  previousRevision?: string | null
  previousArtifact?: string | null
}

export interface LastSuccessfulPipelineInfo {
  deployMode: DeployMode
  rolloutStrategy?: RolloutStrategy | null
  publishType?: ApplicationSourceType | null
  publishConfig?: PublishConfig | null
}

export type PipelineTriggerType = 'RELEASE' | 'ROLLBACK'

export interface Pipeline {
  id: string
  namespace: string
  applicationName: string
  status: PipelineStatus
  artifact: string
  environment: string
  publishType?: ApplicationSourceType | null
  publishConfig?: PublishConfig | null
  /** Absent on a pipeline that ran no build (rollback, image publish) or predates the snapshot. */
  buildConfig?: PipelineBuildConfig | null
  createdTime: string
  finishedTime?: string | null
  deployMode?: DeployMode
  rolloutStrategy?: RolloutStrategy
  rolloutState?: RolloutState | null
  operatorId?: string
  operatorName?: string
  message?: string | null
  triggerType?: PipelineTriggerType
  rollbackFromPipelineId?: string | null
  applicationIcon?: string | null
  canStop?: boolean
  canAdjustRollout?: boolean
  rolloutActive?: boolean
}

// One build step as its container reports it. Times are the RFC3339 strings Kubernetes recorded.
export type PipelineStepState = "PENDING" | "RUNNING" | "SUCCEEDED" | "FAILED"

export interface PipelineStepStatus {
  name: string
  state: PipelineStepState
  exitCode?: number | null
  // The container's waiting or terminated reason (ImagePullBackOff, Error, OOMKilled…).
  reason?: string | null
  startedAt?: string | null
  finishedAt?: string | null
}

// Every step at one instant. A PENDING step under a finished phase never ran.
export interface PipelineStepsSnapshot {
  phase: string
  steps: PipelineStepStatus[]
}

// One line of a container log as the pipeline step and pod log streams carry it.
export interface LogLine {
  // When the container wrote the line, as Kubernetes recorded it; null for an unstamped line.
  time?: string | null
  text: string
}

export interface LogBatch {
  lines: LogLine[]
}

export interface ConfigMap {
  key: string
  value: string
  // When true the item is stored in the application Secret; otherwise the ConfigMap.
  secret?: boolean
  // Optional absolute file path. When set, the item is mounted as a file at this path.
  mountPath?: string
  // Optional display group used to organize items in the config editor. Pure UI metadata.
  group?: string
  // Optional free-text note describing the item. Pure UI metadata.
  comment?: string
}

export interface ApplicationServiceConfig {
  id?: string
  namespace?: string
  applicationName?: string
  port?: number
  internalPorts?: number[]
  environmentConfigs?: ApplicationServiceEnvironmentConfig[]
}

export interface ApplicationServiceEnvironmentConfig {
  environment: string
  host?: string
  https?: boolean
  basicAuthEnabled?: boolean
  basicAuthUsername?: string
  // Write-only. Sent when the user sets a new password; blank keeps the stored one.
  basicAuthPassword?: string
  // Read-only. Tells the UI a password is already stored — the hash itself is never returned.
  basicAuthPasswordSet?: boolean
}

export type ResourceUsageRange = "1h" | "6h" | "24h" | "7d"

export interface ApplicationResourceUsage {
  namespace: string
  applicationName: string
  description?: string | null
  icon?: string | null
  owner?: string | null
  ownerName?: string | null
  replicas?: number | null
  reportedPods: number
  cpuAllocatedMillis?: number | null
  cpuRequestMillis?: number | null
  cpuLimitMillis?: number | null
  cpuAllocatedFromLimit: boolean
  cpuAvgMillis?: number | null
  cpuPeakMillis?: number | null
  cpuAvgUtilizationPercent?: number | null
  cpuPeakUtilizationPercent?: number | null
  cpuAvgIdleMillis?: number | null
  cpuPeakIdleMillis?: number | null
  memoryAllocatedBytes?: number | null
  memoryRequestBytes?: number | null
  memoryLimitBytes?: number | null
  memoryAllocatedFromLimit: boolean
  memoryAvgBytes?: number | null
  memoryPeakBytes?: number | null
  memoryAvgUtilizationPercent?: number | null
  memoryPeakUtilizationPercent?: number | null
  memoryAvgIdleBytes?: number | null
  memoryPeakIdleBytes?: number | null
}

export interface EnvironmentResourceUsageReport {
  environment: string
  range: string
  clusterCpuAllocatableMillis?: number | null
  clusterMemoryAllocatableBytes?: number | null
  applications: ApplicationResourceUsage[]
}
