"use client"

import { Fragment, useEffect, useMemo, useRef, useState } from "react"
import { AlertTriangle, Ban, Check, CircleCheck, GitBranch, Loader2, Radio, Rocket, X } from "lucide-react"
import { streamPipelineStepLog, watchPipelineSteps } from "@/lib/api/pipelines"
import { Pipeline, PipelineStepStatus } from "@/lib/api/types"
import { Button } from "@/components/ui/button"
import { Copyable } from "@/components/ui/copyable"
import { RolloutControlCard } from "@/components/rollout-control-card"
import { PIPELINE_STATUS_LABEL_KEYS } from "@/lib/pipeline-status"
import { formatDurationBetween } from "@/lib/utils"
import { useLanguage } from "@/contexts/language-context"
import { DeployDialog } from "./pipeline-header"

interface LogRow {
  id: number
  text: string
  time?: string | null
}

// One step's log as received so far. `streamId` ties the rows to the subscription that produced
// them, so a batch from a stream the viewer already left can never land on the step they switched to.
interface StepLog {
  streamId: number
  step: string
  rows: LogRow[]
  error: string | null
  ended: boolean
}

const NO_ROWS: LogRow[] = []
const statusLabel = PIPELINE_STATUS_LABEL_KEYS

// Which step the page shows when the viewer has not picked one: the step the build is on, else the
// one that failed, else the last one that ran. Nothing yet means the pod has not started a step.
function followedStepOf(steps: PipelineStepStatus[]): string | null {
  const running = steps.find((step) => step.state === "RUNNING")
  if (running) return running.name
  const failed = steps.find((step) => step.state === "FAILED")
  if (failed) return failed.name
  const lastSucceeded = [...steps].reverse().find((step) => step.state === "SUCCEEDED")
  return lastSucceeded?.name ?? null
}

function stepDuration(step: PipelineStepStatus): string {
  return formatDurationBetween(step.startedAt, step.finishedAt)
}

// The build's wall time: its first step starting to its last step finishing, gaps included.
function buildDuration(steps: PipelineStepStatus[]): string {
  const starts = steps.map((step) => step.startedAt).filter((time): time is string => Boolean(time)).sort()
  const ends = steps.map((step) => step.finishedAt).filter((time): time is string => Boolean(time)).sort()
  return formatDurationBetween(starts[0], ends[ends.length - 1])
}

// Kubernetes stamps each line in UTC; a build is read in the timezone of whoever is watching it.
// Clock time only — a build log is a sequence of moments inside one run, and the run's date is
// already on the page. An unparseable or absent stamp yields an empty string, which the caller
// reads as "this line has no time" — the line's own text is never dropped.
function formatLogTime(time?: string): string {
  if (!time) return ""
  const parsed = new Date(time)
  if (Number.isNaN(parsed.getTime())) return ""
  return parsed.toLocaleTimeString([], {
    hour12: false,
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  })
}

function getStepLabelAlignment(index: number, total: number): string {
  if (index === 0) return "left-0 text-left"
  if (index === total - 1) return "right-0 text-right"
  return "left-1/2 -translate-x-1/2 text-center"
}

function getStepCircleClass(state: PipelineStepStatus["state"]): string {
  if (state === "FAILED") return "bg-destructive text-white"
  if (state === "PENDING") return "bg-muted text-muted-foreground"
  return "bg-primary text-primary-foreground"
}

function getStepDetail(step: PipelineStepStatus, buildFinished: boolean, notRunLabel: string): string {
  if (step.state === "FAILED") {
    return [`exit ${step.exitCode ?? "?"}`, step.reason].filter(Boolean).join(" / ")
  }
  if (step.state === "PENDING") {
    return buildFinished ? notRunLabel : (step.reason ?? "")
  }
  return stepDuration(step)
}

function getEmptyLogMessage(params: {
  viewedStep: string | null
  logEnded: boolean
  buildFinished: boolean
  isPipelineTerminal: boolean
  t: (key: string) => string
}): string {
  if (params.viewedStep) {
    return params.logEnded ? params.t("apps.pipeline.noLogs") : params.t("apps.pipeline.waitingForLogs")
  }
  return params.buildFinished || params.isPipelineTerminal
    ? params.t("apps.pipeline.noLogs")
    : params.t("apps.pipeline.waitingForBuild")
}

function StepStateIcon({
  state,
  notRun,
  index,
}: {
  state: PipelineStepStatus["state"]
  notRun: boolean
  index: number
}) {
  if (state === "SUCCEEDED") return <Check className="size-3" />
  if (state === "FAILED") return <X className="size-3" />
  if (state === "RUNNING") return <Loader2 className="size-3 animate-spin" />
  return <>{notRun ? "–" : index + 1}</>
}

function BuildStepsBar({
  steps,
  viewedStep,
  buildFinished,
  onSelectStep,
}: {
  steps: PipelineStepStatus[]
  viewedStep: string | null
  buildFinished: boolean
  onSelectStep: (stepName: string) => void
}) {
  const { t } = useLanguage()
  if (steps.length === 0) return null

  return (
    <div className="flex items-start px-1 pt-1 pb-5">
      {steps.map((step, index) => {
        const isViewed = step.name === viewedStep
        // Labels hang below a 24px circle and are wider than it. The circles sit on
        // the panel's edges, so an end label is anchored to its circle's outer edge
        // instead of centred, or it would run past the panel and be clipped.
        const labelAlignment = getStepLabelAlignment(index, steps.length)
        // A pending step has no log yet; once the build has finished it never will.
        const notRun = step.state === "PENDING" && buildFinished
        const clickable = step.state !== "PENDING"
        const circle = getStepCircleClass(step.state)
        const detail = getStepDetail(step, buildFinished, t("apps.pipeline.stepNotRun"))

        return (
          <div key={step.name} className="flex items-center flex-1 last:flex-none">
            <button
              type="button"
              disabled={!clickable}
              onClick={() => onSelectStep(step.name)}
              title={detail || undefined}
              className="flex flex-col items-center relative w-6 cursor-pointer disabled:cursor-not-allowed"
            >
              <div className={`size-6 rounded-full flex items-center justify-center text-xs font-medium shrink-0 ${circle} ${isViewed ? "ring-2 ring-primary ring-offset-2 ring-offset-background" : ""}`}>
                <StepStateIcon state={step.state} notRun={notRun} index={index} />
              </div>
              <span className={`absolute top-full mt-1 text-xs truncate max-w-24 whitespace-nowrap ${labelAlignment} ${isViewed ? "text-foreground font-medium" : "text-muted-foreground"}`}>
                {step.name}
              </span>
            </button>
            {index < steps.length - 1 && (
              <div className={`flex-1 h-0.5 mx-1 ${step.state === "SUCCEEDED" ? "bg-primary" : "bg-muted"}`} />
            )}
          </div>
        )
      })}
    </div>
  )
}

function ReleaseStatusRow({
  pipeline,
  onDeploy,
}: {
  pipeline: Pipeline
  onDeploy: () => void
}) {
  const { t } = useLanguage()

  if (pipeline.status === "BUILD_SUCCEEDED") {
    return (
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="flex items-center gap-2">
          <Rocket className="size-4 text-console-muted" />
          {t("apps.pipeline.summary.awaitingDeploy")}
        </span>
        <DeployDialog environment={pipeline.environment} onConfirm={onDeploy} />
      </div>
    )
  }

  if (pipeline.status === "SUCCEEDED") {
    return (
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="flex items-center gap-2">
          <CircleCheck className="size-4 text-primary" />
          {t("apps.pipeline.summary.released")}
        </span>
      </div>
    )
  }

  if (pipeline.status === "PAUSED") {
    return (
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="flex items-center gap-2 text-warning">
          <Rocket className="size-4" />
          {t(statusLabel.PAUSED)}
        </span>
      </div>
    )
  }

  if (pipeline.status === "ERROR") {
    return (
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="flex items-center gap-2">
          <AlertTriangle className="size-4 text-destructive" />
          {t(statusLabel.ERROR)}
        </span>
      </div>
    )
  }

  if (pipeline.status === "STOPPED") {
    return (
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="flex items-center gap-2">
          <Ban className="size-4 text-console-muted" />
          {t(statusLabel.STOPPED)}
        </span>
      </div>
    )
  }

  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <span className="flex items-center gap-2">
        <Loader2 className="size-4 animate-spin text-console-muted" />
        {t(statusLabel[pipeline.status] ?? pipeline.status)}
      </span>
    </div>
  )
}

function resolveBuildSummarySource(publishConfig: Pipeline["publishConfig"]) {
  const gitBranch = publishConfig?.type === "GIT" ? publishConfig.branch?.trim() || null : null
  const gitRepository = publishConfig?.type === "GIT" ? publishConfig.repository?.trim() || null : null
  const zipSource = publishConfig?.type === "ZIP"
    ? (publishConfig.objectKey?.trim() || publishConfig.url?.trim() || null)
    : null
  return { gitBranch, gitRepository, zipSource }
}

function BuildSummaryDetails({
  pipeline,
  ranSteps,
}: {
  pipeline: Pipeline
  ranSteps: PipelineStepStatus[]
}) {
  const { t } = useLanguage()
  const buildVariables = pipeline.buildConfig?.buildVariables ?? []
  const { gitBranch, gitRepository, zipSource } = resolveBuildSummarySource(pipeline.publishConfig)

  if (!pipeline.artifact && !gitBranch && !zipSource && buildVariables.length === 0 && ranSteps.length === 0) {
    return null
  }

  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
      {gitBranch && (
        <>
          <dt className="text-console-muted whitespace-nowrap">{t("apps.pipeline.summary.source")}</dt>
          <dd className="min-w-0 font-mono flex flex-wrap items-center gap-x-2 gap-y-1">
            <span className="inline-flex items-center gap-1">
              <GitBranch className="size-3.5 text-console-muted shrink-0" />
              <Copyable value={gitBranch} maxLength={Infinity} className="break-all" />
            </span>
            {gitRepository && (
              <span className="text-console-muted break-all">({gitRepository})</span>
            )}
          </dd>
        </>
      )}
      {zipSource && (
        <>
          <dt className="text-console-muted whitespace-nowrap">{t("apps.pipeline.summary.source")}</dt>
          <dd className="min-w-0 font-mono"><Copyable value={zipSource} maxLength={Infinity} className="break-all" /></dd>
        </>
      )}
      {pipeline.artifact && (
        <>
          <dt className="text-console-muted whitespace-nowrap">{t("apps.pipeline.summary.artifact")}</dt>
          <dd className="min-w-0 font-mono"><Copyable value={pipeline.artifact} maxLength={Infinity} className="break-all" /></dd>
        </>
      )}
      {/* The pipeline's own snapshot, not the application's current config: this is
          what the build ran with, whatever has been edited since. */}
      {buildVariables.length > 0 && (
        <>
          <dt className="text-console-muted whitespace-nowrap">{t("apps.pipeline.summary.variables")}</dt>
          <dd className="min-w-0 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 font-mono">
            {buildVariables.map((variable) => (
              <Fragment key={variable.name}>
                <span className="text-console-muted whitespace-nowrap">{variable.name}</span>
                <span className="min-w-0">
                  {variable.value
                    ? <Copyable value={variable.value} maxLength={Infinity} className="break-all" />
                    : <span className="text-console-muted">{t("apps.pipeline.summary.variableEmpty")}</span>}
                </span>
              </Fragment>
            ))}
          </dd>
        </>
      )}
      {ranSteps.length > 0 && (
        <>
          <dt className="text-console-muted whitespace-nowrap">{t("apps.pipeline.summary.steps")}</dt>
          <dd className="flex flex-wrap gap-x-3 gap-y-1 font-mono">
            {ranSteps.map((step) => (
              <span key={step.name}>
                {step.name} <span className="text-console-muted">{stepDuration(step)}</span>
              </span>
            ))}
          </dd>
        </>
      )}
    </dl>
  )
}

function BuildSummaryView({
  pipeline,
  stepStatuses,
  ranSteps,
  isCanaryActive,
  onDeploy,
  onAdjustRollout,
}: {
  pipeline: Pipeline
  stepStatuses: PipelineStepStatus[]
  ranSteps: PipelineStepStatus[]
  isCanaryActive: boolean
  onDeploy: () => void
  onAdjustRollout: (targetReplicas: number) => Promise<void>
}) {
  const { t } = useLanguage()
  const totalDuration = buildDuration(stepStatuses)

  return (
    <div className="flex-1 min-h-0 overflow-auto font-sans">
      <div className="flex flex-col gap-4 p-5">
        <div className="flex flex-wrap items-center gap-2">
          <div className="size-6 rounded-full bg-primary text-primary-foreground flex items-center justify-center shrink-0">
            <Check className="size-3.5" />
          </div>
          <span className="text-base font-medium">{t("apps.pipeline.summary.title")}</span>
          {totalDuration && (
            <span className="text-console-muted text-sm">{t("apps.pipeline.summary.duration")} {totalDuration}</span>
          )}
        </div>
        <BuildSummaryDetails pipeline={pipeline} ranSteps={ranSteps} />
        <div className="border-t border-console-border" />
        {/* Where the release is now. The pipeline is polled, so this row moves on by itself. */}
        {isCanaryActive ? (
          <RolloutControlCard pipeline={pipeline} onAdjust={onAdjustRollout} />
        ) : (
          <ReleaseStatusRow pipeline={pipeline} onDeploy={onDeploy} />
        )}
      </div>
    </div>
  )
}

function BuildStepLogView({
  viewedStep,
  pinnedStep,
  followedStep,
  logRows,
  logError,
  stepsError,
  logEnded,
  buildFinished,
  isPipelineTerminal,
  onFollowLatest,
}: {
  viewedStep: string | null
  pinnedStep: string | null
  followedStep: string | null
  logRows: LogRow[]
  logError: string | null
  stepsError: string | null
  logEnded: boolean
  buildFinished: boolean
  isPipelineTerminal: boolean
  onFollowLatest: () => void
}) {
  const { t } = useLanguage()
  const logContainerRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (logContainerRef.current) {
      logContainerRef.current.scrollTop = logContainerRef.current.scrollHeight
    }
  }, [logRows])

  return (
    <>
      {/* Fixed height with the content centred in it: the follow button comes and
          goes, and the header must neither change height nor shift its text with it. */}
      {viewedStep && (
        <div className="flex h-10 shrink-0 items-center justify-between gap-2 px-4 border-b border-console-border font-sans text-xs">
          <span className="text-console-muted leading-none">
            {t("apps.pipeline.stepLogTitle")} <span className="font-mono text-console-foreground">{viewedStep}</span>
          </span>
          {/* Pinning a step must not yank the viewer along when the build moves on; this is
              the way back to following it. */}
          {pinnedStep !== null && pinnedStep !== followedStep && (
            <Button variant="ghost" size="xs" className="h-6 cursor-pointer text-console-muted hover:text-console-foreground" onClick={onFollowLatest}>
              <Radio className="size-3" />
              {t("apps.pipeline.followLatest")}
            </Button>
          )}
        </div>
      )}
      {/* The padding lives inside the scroll viewport so it scrolls away with the lines,
          as on the pod log page; outside it, it is a fixed blank band that half-scrolled
          lines get clipped against. */}
      <div ref={logContainerRef} className="flex-1 min-h-0 overflow-auto whitespace-pre">
        <div className="p-4">
          {logRows.map((row) => {
            // Only a stamped line gets the time gutter. The unstamped ones are OOPS's own
            // notices, not container output, so an empty gutter would just indent them away
            // from the left edge for a column that says nothing.
            const time = formatLogTime(row.time ?? undefined)
            return (
              <div key={row.id}>
                {time && (
                  <span className="inline-block w-[4.5rem] shrink-0 select-none text-console-muted tabular-nums">
                    {time}
                  </span>
                )}
                {row.text}
              </div>
            )
          })}
          {logError && <div className="text-destructive">[ERROR] {logError}</div>}
          {stepsError && <div className="text-destructive">[ERROR] {stepsError}</div>}
          {logRows.length === 0 && !logError && !stepsError && (
            <div className="text-console-muted">
              {getEmptyLogMessage({ viewedStep, logEnded, buildFinished, isPipelineTerminal, t })}
            </div>
          )}
        </div>
      </div>
    </>
  )
}

export function PipelineBuildPanel({
  namespace,
  name,
  pipelineId,
  pipeline,
  isPipelineTerminal,
  isCanaryActive,
  onDeploy,
  onAdjustRollout,
  onBuildEnd,
  onStreamLost,
}: {
  namespace: string
  name: string
  pipelineId: string
  pipeline: Pipeline
  isPipelineTerminal: boolean
  isCanaryActive: boolean
  onDeploy: () => void
  onAdjustRollout: (targetReplicas: number) => Promise<void>
  onBuildEnd: () => void
  onStreamLost: () => void
}) {
  const [stepStatuses, setStepStatuses] = useState<PipelineStepStatus[]>([])
  const [buildPhase, setBuildPhase] = useState("Pending")
  const [stepsError, setStepsError] = useState<string | null>(null)
  // The step the viewer clicked, or null to follow whichever step the build is on.
  const [pinnedStep, setPinnedStep] = useState<string | null>(null)
  const [stepLog, setStepLog] = useState<StepLog | null>(null)
  const logIdRef = useRef(0)
  const streamIdRef = useRef(0)

  const onBuildEndRef = useRef(onBuildEnd)
  const onStreamLostRef = useRef(onStreamLost)
  useEffect(() => {
    onBuildEndRef.current = onBuildEnd
  }, [onBuildEnd])
  useEffect(() => {
    onStreamLostRef.current = onStreamLost
  }, [onStreamLost])

  const buildFinished = buildPhase === "Succeeded" || buildPhase === "Failed"
  const followedStep = useMemo(() => followedStepOf(stepStatuses), [stepStatuses])
  const viewedStep = pinnedStep ?? followedStep
  // The trailing `done` container is the last step, and the one whose log says nothing: reached by
  // following the build or by clicking it, it shows the build summary instead of a log.
  const lastStep = stepStatuses[stepStatuses.length - 1]
  const showSummary =
    (lastStep !== undefined && viewedStep === lastStep.name && (lastStep.state === "RUNNING" || lastStep.state === "SUCCEEDED"))
    || (stepStatuses.length === 0 && isCanaryActive && pinnedStep === null)

  const ranSteps = useMemo(
    () => stepStatuses.filter((step) => step.state === "SUCCEEDED" && stepDuration(step) !== ""),
    [stepStatuses]
  )
  const logRows = stepLog?.step === viewedStep ? stepLog.rows : NO_ROWS
  const logError = stepLog?.step === viewedStep ? stepLog.error : null
  const logEnded = stepLog?.step === viewedStep && stepLog.ended

  // Follow the build's steps for as long as the build runs. This stream carries one status
  // snapshot per container transition and no log lines, so it is cheap to hold open.
  useEffect(() => {
    return watchPipelineSteps(namespace, name, pipelineId, {
      onSteps: (names) =>
        setStepStatuses((prev) => (prev.length > 0 ? prev : names.map((stepName) => ({ name: stepName, state: "PENDING" as const })))),
      onStatus: (snapshot) => {
        setStepStatuses(snapshot.steps)
        setBuildPhase(snapshot.phase)
      },
      onError: setStepsError,
      onEnd: () => onBuildEndRef.current(),
      onTerminate: () => onStreamLostRef.current(),
    })
  }, [namespace, name, pipelineId])

  // One log stream at a time, for the step being viewed. Switching steps closes the old stream
  // and opens a new one; the server replays a finished step at once and follows a running one.
  useEffect(() => {
    if (!viewedStep || showSummary) return
    const step = viewedStep
    const streamId = ++streamIdRef.current
    return streamPipelineStepLog(namespace, name, pipelineId, step, {
      onLog: (batch) =>
        setStepLog((prev) => {
          const rows = batch.lines.map((line) => ({ id: ++logIdRef.current, text: line.text, time: line.time }))
          return prev?.streamId === streamId
            ? { ...prev, rows: prev.rows.concat(rows) }
            : { streamId, step, rows, error: null, ended: false }
        }),
      onError: (message) =>
        setStepLog((prev) =>
          prev?.streamId === streamId
            ? { ...prev, error: message }
            : { streamId, step, rows: [], error: message, ended: false }
        ),
      onEnd: () =>
        setStepLog((prev) =>
          prev?.streamId === streamId
            ? { ...prev, ended: true }
            : { streamId, step, rows: [], error: null, ended: true }
        ),
      onTerminate: () => onStreamLostRef.current(),
    })
  }, [namespace, name, pipelineId, viewedStep, showSummary])

  return (
    <div className="flex-1 flex flex-col gap-3 overflow-hidden min-h-0">
      {/* Steps Progress Bar — driven by the build pod's container statuses, not by which
          log happens to be arriving, so every step reads right even when its log is not loaded. */}
      <BuildStepsBar
        steps={stepStatuses}
        viewedStep={viewedStep}
        buildFinished={buildFinished}
        onSelectStep={setPinnedStep}
      />
      {/* Logs Area — or, on the `done` step, the build summary in the same panel, so the
          page keeps its shape. */}
      <div className="flex-1 bg-console text-console-foreground border border-console-border rounded-md font-mono text-sm overflow-hidden flex flex-col min-h-0">
        {showSummary ? (
          <BuildSummaryView
            pipeline={pipeline}
            stepStatuses={stepStatuses}
            ranSteps={ranSteps}
            isCanaryActive={isCanaryActive}
            onDeploy={onDeploy}
            onAdjustRollout={onAdjustRollout}
          />
        ) : (
          <BuildStepLogView
            viewedStep={viewedStep}
            pinnedStep={pinnedStep}
            followedStep={followedStep}
            logRows={logRows}
            logError={logError}
            stepsError={stepsError}
            logEnded={logEnded}
            buildFinished={buildFinished}
            isPipelineTerminal={isPipelineTerminal}
            onFollowLatest={() => setPinnedStep(null)}
          />
        )}
      </div>
    </div>
  )
}
