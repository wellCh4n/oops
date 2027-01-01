"use client"

import { use, useState, useEffect, useRef, useMemo, useCallback } from "react"
import { getPipeline, deployPipeline, stopPipeline, adjustPipelineRollout } from "@/lib/api/pipelines"
import { getApplicationStatus, getClusterDomain, watchApplicationStatus } from "@/lib/api/applications"
import { Pipeline, ApplicationPodStatus, ClusterDomainInfo } from "@/lib/api/types"
import { ConnectionLostBanner } from "@/components/connection-lost-banner"
import { ContentPage } from "@/components/content-page"
import { toast } from "sonner"
import { useLanguage } from "@/contexts/language-context"
import { usePolling } from "@/hooks/use-polling"
import { PipelineErrorBanner, PipelineHeader } from "./pipeline-header"
import { PipelineParamsSheet } from "./pipeline-params-sheet"
import { PipelineBuildPanel } from "./pipeline-build-panel"
import { PipelineStatusPanel } from "./pipeline-status-panel"

const TERMINAL_PIPELINE_STATUSES = new Set(["SUCCEEDED", "ERROR", "STOPPED"])
const DEPLOY_REACHED_STATUSES = new Set(["DEPLOYING", "ROLLING_OUT", "PAUSED", "SUCCEEDED"])
const WATCH_POD_STATUSES = new Set(["DEPLOYING", "ROLLING_OUT", "PAUSED"])

interface PageProps {
  params: Promise<{
    namespace: string
    name: string
    pipelineId: string
  }>
}

function getDeployModeLabel(deployMode: Pipeline["deployMode"] | undefined, t: (key: string) => string): string | null {
  if (deployMode === "IMMEDIATE") return t("apps.pipeline.modeImmediate")
  if (deployMode === "MANUAL") return t("apps.pipeline.modeManual")
  return null
}

function getRolloutStrategyLabel(rolloutStrategy: Pipeline["rolloutStrategy"] | undefined, t: (key: string) => string): string | null {
  if (rolloutStrategy === "CANARY") return t("apps.publish.rolloutCanary")
  if (rolloutStrategy === "FULL") return t("apps.publish.rolloutFull")
  return null
}

function usePipelineClusterDomain(
  namespace: string,
  name: string,
  environment: string | undefined,
  hasReachedDeploy: boolean,
): ClusterDomainInfo | null {
  const [clusterDomain, setClusterDomain] = useState<ClusterDomainInfo | null>(null)

  // Cluster domains rarely change: fetch once when the environment is known, and re-fetch once
  // when the pipeline reaches deploy/succeeded in case this release created the Service/Ingress.
  useEffect(() => {
    if (!environment) return
    let cancelled = false
    getClusterDomain(namespace, name, environment)
      .then((res) => {
        if (!cancelled) setClusterDomain(res.data ?? null)
      })
      .catch(() => {
        if (!cancelled) setClusterDomain(null)
      })
    return () => {
      cancelled = true
    }
  }, [namespace, name, environment, hasReachedDeploy])

  return clusterDomain
}

function usePipelinePodStatus(
  namespace: string,
  name: string,
  environment: string | undefined,
  shouldWatch: boolean,
): { podStatuses: ApplicationPodStatus[]; statusLoading: boolean } {
  const [podStatuses, setPodStatuses] = useState<ApplicationPodStatus[]>([])
  const [loadedStatusKey, setLoadedStatusKey] = useState<string | null>(null)
  const loadedStatusKeyRef = useRef<string | null>(null)
  const statusKey = environment ? `${namespace}:${name}:${environment}` : null

  // Stream live pod status via SSE during deploy/rollout (when build streams are already closed,
  // avoiding 3 concurrent SSE streams under HTTP/1.1); outside rollout, fetch a single snapshot.
  useEffect(() => {
    if (!environment || !statusKey) return

    if (shouldWatch) {
      return watchApplicationStatus(namespace, name, environment, {
        events: {
          status: (statuses) => {
            loadedStatusKeyRef.current = statusKey
            setPodStatuses(statuses)
            setLoadedStatusKey(statusKey)
          },
        },
        onError: () => {
          setLoadedStatusKey(statusKey)
        },
      })
    }

    let cancelled = false
    getApplicationStatus(namespace, name, environment)
      .then((res) => {
        if (!cancelled) {
          loadedStatusKeyRef.current = statusKey
          setPodStatuses(res.data ?? [])
          setLoadedStatusKey(statusKey)
        }
      })
      .catch(() => {
        if (!cancelled) {
          if (loadedStatusKeyRef.current !== statusKey) {
            setPodStatuses([])
          }
          setLoadedStatusKey(statusKey)
        }
      })
    return () => {
      cancelled = true
    }
  }, [namespace, name, environment, statusKey, shouldWatch])

  const statusLoading = Boolean(statusKey && loadedStatusKey !== statusKey)
  return { podStatuses, statusLoading }
}

export default function PipelineDetailPage({ params }: PageProps) {
  const { namespace, name, pipelineId } = use(params)
  const [pipeline, setPipeline] = useState<Pipeline | null>(null)
  const [streamLost, setStreamLost] = useState(false)
  const [stopping, setStopping] = useState(false)
  const { t } = useLanguage()

  // A rollback reuses a historic artifact and an image publish deploys one the operator named; neither
  // runs a build job, so neither has steps or build logs.
  const isRollback = pipeline?.triggerType === "ROLLBACK"
  const isImagePublish = pipeline?.publishType === "IMAGE"
  const hasBuild = pipeline !== null && !isRollback && !isImagePublish
  const isPipelineTerminal = pipeline !== null && TERMINAL_PIPELINE_STATUSES.has(pipeline.status)
  const pipelineEnvironment = pipeline?.environment
  const hasReachedDeploy = pipeline !== null && DEPLOY_REACHED_STATUSES.has(pipeline.status)
  const shouldWatchPodStatus = pipeline !== null && WATCH_POD_STATUSES.has(pipeline.status)
  const isCanaryActive = Boolean(pipeline?.rolloutActive)

  const fetchPipeline = useCallback(async (): Promise<boolean> => {
    try {
      const res = await getPipeline(namespace, name, pipelineId)
      if (res.data) {
        setPipeline(res.data)
      }
      return true
    } catch {
      toast.error(t("apps.pipeline.fetchError"))
      return false
    }
  }, [namespace, name, pipelineId, t])

  usePolling(fetchPipeline, {
    intervalMs: 5000,
    repeat: !isPipelineTerminal,
    resetKey: `${namespace}:${name}:${pipelineId}`,
  })

  const clusterDomain = usePipelineClusterDomain(namespace, name, pipelineEnvironment, hasReachedDeploy)
  const { podStatuses, statusLoading } = usePipelinePodStatus(namespace, name, pipelineEnvironment, shouldWatchPodStatus)

  const handleBuildEnd = useCallback(() => {
    if (!isPipelineTerminal) {
      void fetchPipeline()
    }
  }, [isPipelineTerminal, fetchPipeline])

  const handleStreamLost = useCallback(() => {
    setStreamLost(true)
  }, [])

  const handleDeploy = async () => {
    try {
      await deployPipeline(namespace, name, pipelineId)
      toast.success(t("apps.pipeline.deploySuccess"))
      void fetchPipeline()
    } catch {
      toast.error(t("apps.pipeline.deployError"))
    }
  }

  const handleStop = async () => {
    setStopping(true)
    try {
      await stopPipeline(namespace, name, pipelineId)
      toast.success(t("pipelines.stopSuccess"))
      void fetchPipeline()
    } catch {
      toast.error(t("pipelines.stopError"))
    } finally {
      setStopping(false)
    }
  }

  const handleAdjustRollout = async (targetReplicas: number) => {
    try {
      const res = await adjustPipelineRollout(namespace, name, pipelineId, targetReplicas)
      if (res.data) {
        setPipeline(res.data)
      }
      toast.success(
        targetReplicas === 0
          ? t("apps.pipeline.rollout.abortSubmitted")
          : t("apps.pipeline.rollout.adjustSubmitted")
      )
      void fetchPipeline()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("apps.pipeline.rollout.adjustError"))
      throw error
    }
  }

  const crashLoopPods = useMemo(
    () =>
      podStatuses.filter((pod) =>
        (pod.containers ?? []).some((container) => container.reason === "CrashLoopBackOff")
      ),
    [podStatuses]
  )

  const deployModeLabel = getDeployModeLabel(pipeline?.deployMode, t)
  const rolloutStrategyLabel = getRolloutStrategyLabel(pipeline?.rolloutStrategy, t)

  const paramsSheetTrigger = pipeline ? (
    <PipelineParamsSheet
      pipeline={pipeline}
      pipelineId={pipelineId}
      hasBuild={hasBuild}
      isRollback={isRollback}
      deployModeLabel={deployModeLabel}
      rolloutStrategyLabel={rolloutStrategyLabel}
    />
  ) : undefined

  return (
    <ContentPage title={t("apps.pipeline.title")} actions={paramsSheetTrigger} fullHeight>
      <div className="flex flex-1 min-h-0 flex-col gap-4">
        {streamLost && (
          <ConnectionLostBanner
            className="rounded-md"
            message={t("common.disconnected")}
            retryLabel={t("common.refresh")}
          />
        )}

        <PipelineErrorBanner
          namespace={namespace}
          name={name}
          pipeline={pipeline}
          crashLoopPods={crashLoopPods}
        />

        <PipelineHeader
          namespace={namespace}
          name={name}
          pipelineId={pipelineId}
          pipeline={pipeline}
          isRollback={isRollback}
          hasBuild={hasBuild}
          deployModeLabel={deployModeLabel}
          rolloutStrategyLabel={rolloutStrategyLabel}
          stopping={stopping}
          onDeploy={handleDeploy}
          onStop={handleStop}
        />

        {/* Content: logs left, status right. Held back until the pipeline is loaded: whether
            there is a build log to show depends on its trigger type, and rendering the log
            panel on the guess and pulling it away a moment later reads as a glitch. */}
        {pipeline && (
          <div className="flex-1 flex gap-4 overflow-hidden min-h-0">
            {/* Left column: steps + logs — a rollback or image publish runs no build job, so it has no log stream */}
            {hasBuild && (
              <PipelineBuildPanel
                namespace={namespace}
                name={name}
                pipelineId={pipelineId}
                pipeline={pipeline}
                isPipelineTerminal={isPipelineTerminal}
                isCanaryActive={isCanaryActive}
                onDeploy={handleDeploy}
                onAdjustRollout={handleAdjustRollout}
                onBuildEnd={handleBuildEnd}
                onStreamLost={handleStreamLost}
              />
            )}
            {/* Application Status (right) */}
            <PipelineStatusPanel
              namespace={namespace}
              name={name}
              pipelineId={pipelineId}
              pipeline={pipeline}
              hasBuild={hasBuild}
              isCanaryActive={isCanaryActive}
              isPipelineTerminal={isPipelineTerminal}
              clusterDomain={clusterDomain}
              podStatuses={podStatuses}
              statusLoading={statusLoading}
              onAdjustRollout={handleAdjustRollout}
            />
          </div>
        )}
      </div>
    </ContentPage>
  )
}
