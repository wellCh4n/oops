"use client"

import dayjs from "dayjs"
import { Badge } from "@/components/ui/badge"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { useLanguage } from "@/contexts/language-context"
import { Pipeline } from "@/lib/api/types"
import { formatDurationBetween } from "@/lib/utils"

export const PIPELINE_STATUS_LABEL_KEYS: Record<string, string> = {
  BUILD_SUCCEEDED: "apps.pipeline.status.BUILD_SUCCEEDED",
  INITIALIZED: "apps.pipeline.status.INITIALIZED",
  RUNNING: "apps.pipeline.status.RUNNING",
  DEPLOYING: "apps.pipeline.status.DEPLOYING",
  ROLLING_OUT: "apps.pipeline.status.ROLLING_OUT",
  PAUSED: "apps.pipeline.status.PAUSED",
  SUCCEEDED: "apps.pipeline.status.SUCCEEDED",
  ERROR: "apps.pipeline.status.ERROR",
  STOPPED: "apps.pipeline.status.STOPPED",
}

function getPipelineStatusVariant(
  status: string
): "default" | "warning" | "success" | "destructive" | "outline" {
  if (status === "RUNNING" || status === "DEPLOYING" || status === "ROLLING_OUT") return "default"
  if (status === "PAUSED") return "warning"
  if (status === "SUCCEEDED") return "success"
  if (status === "ERROR" || status === "STOPPED") return "destructive"
  return "outline"
}

interface PipelineStatusBadgeProps {
  status: Pipeline["status"]
  createdTime?: string | null
  finishedTime?: string | null
}

export function PipelineStatusBadge({
  status,
  createdTime,
  finishedTime,
}: PipelineStatusBadgeProps) {
  const { t } = useLanguage()
  const label = t(PIPELINE_STATUS_LABEL_KEYS[status] ?? status)
  const duration =
    status === "SUCCEEDED" ? formatDurationBetween(createdTime, finishedTime) : ""
  const finishedAt =
    finishedTime && dayjs(finishedTime).isValid()
      ? dayjs(finishedTime).format("YYYY-MM-DD HH:mm:ss")
      : ""

  return (
    <Badge variant={getPipelineStatusVariant(status)} className={duration ? "gap-1.5" : undefined}>
      <span>{label}</span>
      {duration && (
        <>
          <span aria-hidden="true" className="h-2.5 w-px bg-success/30" />
          {finishedAt ? (
            <Tooltip>
              <TooltipTrigger render={<span className="text-[11.5px] font-normal opacity-85 tabular-nums" />}>
                {duration}
              </TooltipTrigger>
              <TooltipContent>{finishedAt}</TooltipContent>
            </Tooltip>
          ) : (
            <span className="text-[11.5px] font-normal opacity-85 tabular-nums">{duration}</span>
          )}
        </>
      )}
    </Badge>
  )
}
