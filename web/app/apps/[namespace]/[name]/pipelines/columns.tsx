"use client"

import { memo } from "react"
import { ColumnDef } from "@tanstack/react-table"
import { ApplicationPodStatus } from "@/lib/api/types"
import { Badge } from "@/components/ui/badge"
import { Copyable } from "@/components/ui/copyable"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { Check, X } from "lucide-react"
import Link from "next/link"

/**
 * The tag of an image reference, or "" when it carries none. The last colon only starts a tag if it
 * comes after the last slash — a registry host with a port (`registry:5000/app`) has one too.
 */
export function imageTag(image?: string | null): string {
  if (!image) return ""
  const colon = image.lastIndexOf(":")
  return colon > image.lastIndexOf("/") ? image.slice(colon + 1) : ""
}

const EMPTY_CONTAINERS: ApplicationPodStatus["containers"] = []

interface DeployStatusCellProps {
  containers: ApplicationPodStatus["containers"]
  podRevision?: string | null
  namespace: string
  appName: string
  expectedTag: string
  isCanaryActive?: boolean
  previousRevision?: string | null
  newVersionLabel?: string
  oldVersionLabel?: string
}

function isPodVersionMatched(
  tag: string,
  expectedTag: string,
  isCanaryActive?: boolean,
  previousRevision?: string | null,
  podRevision?: string | null,
): boolean {
  if (isCanaryActive && previousRevision && podRevision) {
    return podRevision !== previousRevision
  }
  return Boolean(tag) && tag === expectedTag
}

interface DeployVersionIndicatorProps {
  tag: string
  versionMatched: boolean
  namespace: string
  appName: string
  isCanaryActive?: boolean
  previousRevision?: string | null
  podRevision?: string | null
  newVersionLabel?: string
  oldVersionLabel?: string
}

function DeployVersionIndicator({
  tag,
  versionMatched,
  namespace,
  appName,
  isCanaryActive,
  previousRevision,
  podRevision,
  newVersionLabel,
  oldVersionLabel,
}: DeployVersionIndicatorProps) {
  if (!tag) return null

  if (isCanaryActive) {
    if (!podRevision && previousRevision) return null
    return (
      <Badge variant={versionMatched ? "success" : "outline"} className="text-[11px]">
        {versionMatched ? newVersionLabel : oldVersionLabel}
      </Badge>
    )
  }

  if (versionMatched) {
    return <Check className="size-4 text-success" />
  }

  return (
    <Link href={`/apps/${namespace}/${appName}/pipelines/${tag}`}>
      <X className="size-4 text-destructive cursor-pointer" />
    </Link>
  )
}

const DeployStatusCell = memo(({
  containers,
  podRevision,
  namespace,
  appName,
  expectedTag,
  isCanaryActive,
  previousRevision,
  newVersionLabel,
  oldVersionLabel,
}: DeployStatusCellProps) => {
  const primaryContainer = containers.find((c) => c.name === appName) ?? containers[0]
  const firstImage = primaryContainer?.image ?? ""
  const images = containers.map((c) => c.image)
  const tag = imageTag(firstImage)
  const versionMatched = isPodVersionMatched(tag, expectedTag, isCanaryActive, previousRevision, podRevision)

  return (
    <div className="flex items-center gap-1.5">
      {tag && (
        <Tooltip>
          <TooltipTrigger render={<span />}>
            <Copyable value={tag} copyValue={firstImage} maxLength={tag.length} displayClassName="text-xs text-muted-foreground" />
          </TooltipTrigger>
          <TooltipContent className="w-fit max-w-160 break-all">
            <div className="flex flex-col gap-1">
              {images.map((img) => (
                <span key={img}>{img}</span>
              ))}
            </div>
          </TooltipContent>
        </Tooltip>
      )}
      <DeployVersionIndicator
        tag={tag}
        versionMatched={versionMatched}
        namespace={namespace}
        appName={appName}
        isCanaryActive={isCanaryActive}
        previousRevision={previousRevision}
        podRevision={podRevision}
        newVersionLabel={newVersionLabel}
        oldVersionLabel={oldVersionLabel}
      />
    </div>
  )
})
DeployStatusCell.displayName = "DeployStatusCell"

export const getPipelineStatusColumns = (
  t: (key: string) => string,
  namespace: string,
  appName: string,
  // The tag this pipeline put in the cluster, not its id: an image is tagged with the id of the
  // pipeline that BUILT it, and a rollback redeploys its source's image untouched. Comparing the
  // pod against the id would mark every rollback as running the wrong version.
  expectedTag: string,
  isCanaryActive = false,
  previousRevision?: string | null
): ColumnDef<ApplicationPodStatus>[] => [
  {
    accessorKey: "name",
    header: "Pod",
    cell: ({ row }) => {
      const name = row.getValue("name") as string
      return <div className="max-w-48 truncate">{name}</div>
    },
  },
  {
    accessorKey: "status",
    header: t("apps.pipeline.col.status"),
    cell: ({ row }) => {
      const status = row.getValue("status") as string
      return (
        <Badge variant={status === "Running" ? "info" : "destructive"}>
          {status}
        </Badge>
      )
    },
  },
  {
    id: "deployStatus",
    header: t("apps.pipeline.col.currentVersion"),
    cell: ({ row }) => {
      return (
        <DeployStatusCell
          containers={row.original.containers ?? EMPTY_CONTAINERS}
          podRevision={row.original.revision}
          namespace={namespace}
          appName={appName}
          expectedTag={expectedTag}
          isCanaryActive={isCanaryActive}
          previousRevision={previousRevision}
          newVersionLabel={t("apps.pipeline.rollout.versionNew")}
          oldVersionLabel={t("apps.pipeline.rollout.versionOld")}
        />
      )
    },
  },
]
