"use client"

import { useState } from "react"
import Link from "next/link"
import dayjs from "dayjs"
import { AlertTriangle, Ban, ChevronDown, FileText, Rocket, Undo2 } from "lucide-react"
import { ApplicationPodStatus, Pipeline } from "@/lib/api/types"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Copyable } from "@/components/ui/copyable"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { ConfirmDialogContent } from "@/components/confirm-dialog-content"
import { PipelineStatusBadge } from "@/components/pipeline-status-badge"
import { useLanguage } from "@/contexts/language-context"

// The confirm-and-deploy control for a MANUAL pipeline parked in BUILD_SUCCEEDED. It sits in the
// build summary card when there is a build, and in the header when there is none (an image
// publish has no left column to hold the card).
export function DeployDialog({ environment, onConfirm }: { environment: string; onConfirm: () => void }) {
  const { t } = useLanguage()
  return (
    <AlertDialog>
      <AlertDialogTrigger render={<Button variant="default" size="sm" />}>
        <Rocket className="size-4" />
        {t("apps.pipeline.deployBtn")}
      </AlertDialogTrigger>
      <ConfirmDialogContent
        title={t("apps.pipeline.confirmTitle")}
        description={<>{t("apps.pipeline.confirmDescPrefix")}<strong>{environment}</strong>{t("apps.pipeline.confirmDescSuffix")}</>}
        cancelLabel={t("common.cancel")}
        confirmLabel={t("apps.pipeline.confirm")}
        onConfirm={onConfirm}
      />
    </AlertDialog>
  )
}

function CrashLoopLogLinks({
  namespace,
  name,
  environment,
  crashLoopPods,
}: {
  namespace: string
  name: string
  environment: string
  crashLoopPods: ApplicationPodStatus[]
}) {
  const { t } = useLanguage()
  const [menuOpen, setMenuOpen] = useState(false)

  if (crashLoopPods.length === 0) return null

  if (crashLoopPods.length === 1) {
    return (
      <Button
        render={<Link href={`/apps/${namespace}/${name}/pods/${crashLoopPods[0].name}/logs?environment=${encodeURIComponent(environment)}`} />}
        variant="destructive"
        size="xs"
        className="shrink-0"
      >
        <FileText className="size-3" />
        {t("apps.pipeline.viewLogs")}
      </Button>
    )
  }

  return (
    <Popover open={menuOpen} onOpenChange={setMenuOpen}>
      <PopoverTrigger
        render={
          <Button
            variant="destructive"
            size="xs"
            className="shrink-0"
            onMouseEnter={() => setMenuOpen(true)}
            onMouseLeave={() => setMenuOpen(false)}
          />
        }
      >
        <FileText className="size-3" />
        {t("apps.pipeline.viewLogs")}
        <ChevronDown className="size-3" />
      </PopoverTrigger>
      <PopoverContent
        align="start"
        className="w-48 p-1"
        onMouseEnter={() => setMenuOpen(true)}
        onMouseLeave={() => setMenuOpen(false)}
      >
        <div className="flex flex-col">
          {crashLoopPods.map((pod) => (
            <Link
              key={pod.name}
              href={`/apps/${namespace}/${name}/pods/${pod.name}/logs?environment=${encodeURIComponent(environment)}`}
              className="cursor-pointer truncate rounded-sm px-2 py-1.5 text-sm text-foreground hover:bg-accent"
              onClick={() => setMenuOpen(false)}
            >
              {pod.name}
            </Link>
          ))}
        </div>
      </PopoverContent>
    </Popover>
  )
}

export function PipelineErrorBanner({
  namespace,
  name,
  pipeline,
  crashLoopPods,
}: {
  namespace: string
  name: string
  pipeline: Pipeline | null
  crashLoopPods: ApplicationPodStatus[]
}) {
  const { t } = useLanguage()
  if (!pipeline || (pipeline.status !== "ERROR" && pipeline.status !== "PAUSED") || !pipeline.message) {
    return null
  }

  return (
    <div
      role="alert"
      className="flex shrink-0 items-start gap-2 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-foreground"
    >
      <AlertTriangle className="mt-0.5 size-4 shrink-0 text-destructive" />
      <div className="min-w-0">
        <div className="font-medium">{t("apps.pipeline.message")}</div>
        <div className="mt-1 flex flex-wrap items-center gap-2">
          <span className="whitespace-pre-wrap break-words">{pipeline.message}</span>
          <CrashLoopLogLinks
            namespace={namespace}
            name={name}
            environment={pipeline.environment}
            crashLoopPods={crashLoopPods}
          />
        </div>
      </div>
    </div>
  )
}

function RollbackBadge({
  namespace,
  name,
  rollbackFromPipelineId,
}: {
  namespace: string
  name: string
  rollbackFromPipelineId?: string | null
}) {
  const { t } = useLanguage()
  const badge = (
    <Badge variant="outline" className="gap-1 whitespace-nowrap">
      <Undo2 className="size-3" />
      {t("pipelines.col.rollbackTag")}
    </Badge>
  )

  if (!rollbackFromPipelineId) return badge

  return (
    <Tooltip>
      <TooltipTrigger render={<Link href={`/apps/${namespace}/${name}/pipelines/${rollbackFromPipelineId}`} className="cursor-pointer" />}>
        {badge}
      </TooltipTrigger>
      <TooltipContent>
        {t("pipelines.col.rollbackFrom")}
        <span className="font-mono">{rollbackFromPipelineId}</span>
      </TooltipContent>
    </Tooltip>
  )
}

function StopPipelineDialog({
  isPaused,
  stopping,
  onConfirm,
}: {
  isPaused: boolean
  stopping: boolean
  onConfirm: () => void
}) {
  const { t } = useLanguage()
  return (
    <AlertDialog>
      <AlertDialogTrigger render={<Button variant="destructive" size="sm" disabled={stopping} />}>
        <Ban className="size-4" />
        {stopping ? t("pipelines.stopping") : t("pipelines.col.stop")}
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("pipelines.stopConfirmTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {isPaused ? t("pipelines.stopPausedConfirmDesc") : t("pipelines.stopConfirmDesc")}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={stopping}>{t("common.cancel")}</AlertDialogCancel>
          <AlertDialogAction onClick={onConfirm} disabled={stopping}>{t("pipelines.stopConfirm")}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

export function PipelineHeader({
  namespace,
  name,
  pipelineId,
  pipeline,
  isRollback,
  hasBuild,
  deployModeLabel,
  rolloutStrategyLabel,
  stopping,
  onDeploy,
  onStop,
}: {
  namespace: string
  name: string
  pipelineId: string
  pipeline: Pipeline | null
  isRollback: boolean
  hasBuild: boolean
  deployModeLabel: string | null
  rolloutStrategyLabel: string | null
  stopping: boolean
  onDeploy: () => void
  onStop: () => void
}) {
  const { t } = useLanguage()

  return (
    <div className="flex items-center justify-between border-b pb-4">
      <div className="flex min-w-0 items-center gap-4">
        {/* Each label sticks to its own badge; the row wraps between pairs rather than
            breaking a label across two lines when the badges outgrow the width. */}
        <div className="flex min-w-0 flex-wrap items-center gap-2 text-sm text-muted-foreground">
          {pipeline && (
            <>
              <span className="flex items-center gap-2 whitespace-nowrap">
                {t("apps.pipeline.id")} <Badge variant="outline"><Copyable value={pipelineId} maxLength={Infinity} /></Badge>
              </span>
              <span className="flex items-center gap-2 whitespace-nowrap">
                {t("apps.pipeline.envLabel")} <Badge variant="outline">{pipeline.environment}</Badge>
              </span>
              <span className="flex items-center gap-2 whitespace-nowrap">
                {t("apps.pipeline.statusLabel")}{" "}
                <PipelineStatusBadge
                  status={pipeline.status}
                  createdTime={pipeline.createdTime}
                  finishedTime={pipeline.finishedTime}
                />
              </span>
            </>
          )}
          {/* With the build log gone, this badge is the only thing on the page saying why. The
              header is already a dense row of labelled badges, so the source id stays in the
              tooltip and the badge itself links to it. */}
          {isRollback && (
            <RollbackBadge
              namespace={namespace}
              name={name}
              rollbackFromPipelineId={pipeline?.rollbackFromPipelineId}
            />
          )}
          {pipeline && (
            <span className="flex items-center gap-2 whitespace-nowrap">
              {t("apps.pipeline.createdAt")} <Badge variant="outline">{dayjs(pipeline.createdTime).format("YYYY-MM-DD HH:mm:ss")}</Badge>
            </span>
          )}
          {deployModeLabel && (
            <span className="flex items-center gap-2 whitespace-nowrap">
              {t("apps.pipeline.deployMode")} <Badge variant="outline">{deployModeLabel}</Badge>
            </span>
          )}
          {rolloutStrategyLabel && !isRollback && (
            <span className="flex items-center gap-2 whitespace-nowrap">
              {t("apps.pipeline.rolloutStrategy")} <Badge variant="outline">{rolloutStrategyLabel}</Badge>
            </span>
          )}
          {pipeline?.operatorName && (
            <span className="flex items-center gap-2 whitespace-nowrap">
              {t("apps.pipeline.operator")} <Badge variant="outline">{pipeline.operatorName}</Badge>
            </span>
          )}
        </div>
      </div>
      <div className="flex items-center gap-2">
        {/* With a build, the deploy control is in the build summary card; only a pipeline
            without one (an image publish) keeps it up here. */}
        {pipeline?.status === "BUILD_SUCCEEDED" && !hasBuild && (
          <DeployDialog environment={pipeline.environment} onConfirm={onDeploy} />
        )}
        {pipeline?.canStop && (
          <StopPipelineDialog
            isPaused={pipeline.status === "PAUSED"}
            stopping={stopping}
            onConfirm={onStop}
          />
        )}
      </div>
    </div>
  )
}
