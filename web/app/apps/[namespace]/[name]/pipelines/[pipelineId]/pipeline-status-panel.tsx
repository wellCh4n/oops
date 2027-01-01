"use client"

import { Fragment, useCallback, useMemo } from "react"
import Link from "next/link"
import dayjs from "dayjs"
import { ArrowUpRight, ExternalLink } from "lucide-react"
import { ApplicationPodStatus, ClusterDomainInfo, Pipeline } from "@/lib/api/types"
import { Badge } from "@/components/ui/badge"
import { Copyable } from "@/components/ui/copyable"
import { DataTable } from "@/components/ui/data-table"
import { RolloutControlCard } from "@/components/rollout-control-card"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { ApplicationEventsPanel } from "@/app/apps/components/application-events-panel"
import { useLanguage } from "@/contexts/language-context"
import { shortImageName } from "@/lib/utils"
import { getPipelineStatusColumns, imageTag } from "../columns"

function PodContainersTable({ pod }: { pod: ApplicationPodStatus }) {
  const { t } = useLanguage()
  const containers = pod.containers ?? []

  return (
    <div className="flex flex-col gap-2">
      <div className="text-sm font-medium text-muted-foreground">
        {t("apps.status.containers")} ({containers.length})
      </div>
      <div className="rounded-md border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="h-8 px-3">{t("apps.status.containerName")}</TableHead>
              <TableHead className="h-8 px-3">{t("apps.status.containerImage")}</TableHead>
              <TableHead className="h-8 px-3">{t("apps.status.containerReady")}</TableHead>
              <TableHead className="h-8 px-3">{t("apps.status.containerRestarts")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {containers.map((container) => (
              <TableRow key={container.name}>
                <TableCell className="px-3 py-2 font-medium">{container.name}</TableCell>
                <TableCell className="px-3 py-2 text-muted-foreground max-w-xs">
                  <Tooltip>
                    <TooltipTrigger render={<span className="truncate inline-block max-w-full align-bottom" />}>
                      {shortImageName(container.image)}
                    </TooltipTrigger>
                    <TooltipContent className="max-w-160 break-all font-mono text-xs">
                      {container.image}
                    </TooltipContent>
                  </Tooltip>
                </TableCell>
                <TableCell className="px-3 py-2">
                  <Badge variant={container.ready ? "info" : "destructive"}>
                    {container.ready ? "Ready" : "Not Ready"}
                  </Badge>
                </TableCell>
                <TableCell className={container.restartCount > 0 ? "px-3 py-2 text-destructive font-medium" : "px-3 py-2"}>
                  {container.restartCount}
                </TableCell>
              </TableRow>
            ))}
            {containers.length === 0 && (
              <TableRow>
                <TableCell colSpan={4} className="h-16 text-center text-muted-foreground">
                  {t("common.noData")}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  )
}

function ClusterDomainsSection({ clusterDomain }: { clusterDomain: ClusterDomainInfo | null }) {
  const { t } = useLanguage()
  const hasInternal = Boolean(clusterDomain?.internalDomain)
  const externalDomains = clusterDomain?.externalDomains ?? []
  if (!hasInternal && externalDomains.length === 0) return null

  return (
    <div className="flex flex-col gap-1 text-sm">
      {clusterDomain?.internalDomain && (
        <div className="flex items-center gap-2">
          <span className="font-medium">{t("apps.pipeline.internalDomain")}</span>
          <Copyable value={clusterDomain.internalDomain} maxLength={Infinity} />
        </div>
      )}
      {externalDomains.length > 0 && (
        <div className="grid grid-cols-[auto_auto] gap-x-2 gap-y-1 items-center w-fit">
          {externalDomains.map((domain, index) => (
            <Fragment key={domain}>
              <span className="font-medium whitespace-nowrap">{index === 0 ? t("apps.pipeline.externalDomain") : ""}</span>
              <span className="flex items-center gap-1.5">
                <Copyable value={domain} maxLength={Infinity} />
                <a href={domain} target="_blank" rel="noopener noreferrer" aria-label={domain} className="text-muted-foreground hover:text-foreground transition-colors">
                  <ExternalLink className="size-4" />
                </a>
              </span>
            </Fragment>
          ))}
        </div>
      )}
    </div>
  )
}

export function PipelineStatusPanel({
  namespace,
  name,
  pipelineId,
  pipeline,
  hasBuild,
  isCanaryActive,
  isPipelineTerminal,
  clusterDomain,
  podStatuses,
  statusLoading,
  onAdjustRollout,
}: {
  namespace: string
  name: string
  pipelineId: string
  pipeline: Pipeline
  hasBuild: boolean
  isCanaryActive: boolean
  isPipelineTerminal: boolean
  clusterDomain: ClusterDomainInfo | null
  podStatuses: ApplicationPodStatus[]
  statusLoading: boolean
  onAdjustRollout: (targetReplicas: number) => Promise<void>
}) {
  const { t } = useLanguage()

  // A rollback's artifact is its source's image, so its tag is the source's id — the pod running it
  // is the right version, and comparing against this pipeline's own id would call it the wrong one.
  // Before a build produces an artifact the pipeline's own id is the tag it is going to get.
  const expectedTag = imageTag(pipeline.artifact) || pipelineId
  const previousRevision = pipeline.rolloutState?.previousRevision
  const statusColumns = useMemo(
    () => getPipelineStatusColumns(t, namespace, name, expectedTag, isCanaryActive, previousRevision),
    [t, namespace, name, expectedTag, isCanaryActive, previousRevision]
  )

  const applicationEventSince = pipeline.createdTime ? dayjs(pipeline.createdTime).toISOString() : undefined
  const renderExpandedRow = useCallback((pod: ApplicationPodStatus) => <PodContainersTable pod={pod} />, [])

  return (
    <div className="flex-1 border rounded-md p-4 flex flex-col gap-3 overflow-y-auto">
      {/* With a build, the canary rollout control lives inside the `done` step summary panel;
          only a pipeline without build steps (an image publish) places it here. */}
      {isCanaryActive && !hasBuild && (
        <RolloutControlCard pipeline={pipeline} onAdjust={onAdjustRollout} />
      )}
      <div className="flex items-center justify-between">
        <h3 className="font-semibold">{t("apps.pipeline.runningStatus")}</h3>
        {pipeline.environment && (
          <Link
            href={`/apps/${namespace}/${name}/status?environment=${pipeline.environment}`}
            className="flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground transition-colors"
          >
            {t("apps.pipeline.viewDetails")}
            <ArrowUpRight className="size-3.5" />
          </Link>
        )}
      </div>
      <ClusterDomainsSection clusterDomain={clusterDomain} />
      <DataTable
        columns={statusColumns}
        data={podStatuses}
        loading={statusLoading}
        getRowId={(row) => row.name}
        renderExpandedRow={renderExpandedRow}
      />
      {pipeline.environment && (
        <ApplicationEventsPanel
          namespace={namespace}
          applicationName={name}
          environment={pipeline.environment}
          since={applicationEventSince}
          limit={100}
          polling={!isPipelineTerminal}
          compact
        />
      )}
    </div>
  )
}
