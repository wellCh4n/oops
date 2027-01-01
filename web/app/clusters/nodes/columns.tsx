"use client"

import { ColumnDef } from "@tanstack/react-table"
import { PauseCircle, PlayCircle, RefreshCw } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { NodeMetric, NodeStatus } from "@/lib/api/types"

interface ColumnOptions {
  canManage?: boolean
  onToggleSchedulable?: (node: NodeStatus) => void
  metricsByNode?: Record<string, NodeMetric>
  onRefreshMetrics?: () => void
  metricsLoading?: boolean
}

const MIB = 1024 * 1024
const GIB = 1024 * 1024 * 1024

function formatCoresCompact(millis: number): string {
  const cores = millis / 1000
  if (Number.isInteger(cores)) return String(cores)
  return Number(cores.toFixed(2)).toString()
}

function formatCpuValue(cpuMillis: number): string {
  return `${(cpuMillis / 1000).toFixed(2)} cores`
}

function formatStandaloneCpu(cpuMillis: number): string {
  if (cpuMillis >= 1000) {
    return `${(cpuMillis / 1000).toFixed(2)} cores`
  }
  return `${cpuMillis}m`
}

function formatMemoryValue(memoryBytes: number, useGiB: boolean): string {
  if (useGiB) {
    return `${(memoryBytes / GIB).toFixed(1)} GiB`
  }
  return `${Math.round(memoryBytes / MIB)} MiB`
}

function formatStandaloneMemory(memoryBytes: number): string {
  return formatMemoryValue(memoryBytes, memoryBytes >= GIB)
}

function usageBarColor(percent: number): string {
  if (percent >= 90) return "bg-destructive"
  if (percent >= 75) return "bg-warning"
  return "bg-primary"
}

function usagePercentColor(percent: number): string {
  if (percent >= 90) return "text-destructive font-medium"
  if (percent >= 75) return "text-warning font-medium"
  return "text-muted-foreground"
}

function requestPercentColor(percent: number): string {
  if (percent >= 100) return "text-destructive font-medium"
  if (percent >= 85) return "text-warning font-medium"
  return "text-muted-foreground"
}

function clampPercent(percent: number): number {
  return Math.min(100, Math.max(0, percent))
}

interface UsageTooltipRow {
  label: string
  value: string
  dotClass?: string
}

interface ResourceUsageCellProps {
  usedLabel: string
  totalLabel: string
  requestLabel: string
  limitLabel: string
  usagePercent?: number
  requestPercent?: number
  limitPercent?: number
  tooltipRows?: UsageTooltipRow[]
}

function ResourceUsageBar({
  usagePercent,
  requestPercent,
}: {
  usagePercent?: number
  requestPercent?: number
}) {
  if (usagePercent === undefined && requestPercent === undefined) {
    return null
  }
  const hasRequest = requestPercent !== undefined && requestPercent > 0
  return (
    <div className="relative h-[7px] w-full rounded-full bg-foreground/10">
      {hasRequest && (
        <div
          className="absolute inset-y-0 left-0 rounded-full bg-foreground/22 transition-[width]"
          style={{ width: `${clampPercent(requestPercent)}%` }}
        />
      )}
      {usagePercent !== undefined && (
        <div
          className={`absolute inset-y-0 left-0 rounded-full transition-[width] ${usageBarColor(usagePercent)}`}
          style={{ width: `${clampPercent(usagePercent)}%` }}
        />
      )}
      {hasRequest && (
        <div
          className="absolute -top-0.5 -bottom-0.5 w-0.5 -translate-x-px rounded-full bg-foreground/75 transition-[left]"
          style={{ left: `${clampPercent(requestPercent)}%` }}
        />
      )}
    </div>
  )
}

function ResourceUsageSubRow({
  requestLabel,
  limitLabel,
  requestPercent,
  limitPercent,
}: {
  requestLabel: string
  limitLabel: string
  requestPercent?: number
  limitPercent?: number
}) {
  if (requestPercent === undefined && limitPercent === undefined) {
    return null
  }
  return (
    <div className="flex items-baseline justify-between gap-3 whitespace-nowrap text-[11px] leading-tight">
      {requestPercent !== undefined ? (
        <span className={requestPercentColor(requestPercent)}>
          {requestLabel} {requestPercent}%
        </span>
      ) : (
        <span />
      )}
      {limitPercent !== undefined && (
        <span className={limitPercent > 100 ? "text-warning font-medium" : "text-muted-foreground"}>
          {limitLabel} {limitPercent}%
        </span>
      )}
    </div>
  )
}

function ResourceUsageTooltip({
  rows,
  children,
}: {
  rows: UsageTooltipRow[]
  children: React.ReactNode
}) {
  return (
    <Tooltip disableHoverablePopup>
      <TooltipTrigger render={<div className="cursor-default" />}>
        {children}
      </TooltipTrigger>
      <TooltipContent className="pointer-events-none min-w-48 flex-col items-stretch gap-0.5 px-2.5 py-2 text-xs tabular-nums">
        {rows.map((item) => (
          <div key={item.label} className="flex items-center justify-between gap-4">
            <span className="inline-flex items-center gap-1.5 opacity-75">
              {item.dotClass && (
                <span className={`inline-block size-1.5 rounded-full ${item.dotClass}`} />
              )}
              {item.label}
            </span>
            <span className="font-medium">{item.value}</span>
          </div>
        ))}
      </TooltipContent>
    </Tooltip>
  )
}

function ResourceUsageCell({
  usedLabel,
  totalLabel,
  requestLabel,
  limitLabel,
  usagePercent,
  requestPercent,
  limitPercent,
  tooltipRows,
}: ResourceUsageCellProps) {
  const content = (
    <div className="flex flex-col gap-1 tabular-nums">
      <div className="flex items-baseline justify-between gap-2 whitespace-nowrap text-xs">
        <span>
          <span className="font-medium text-foreground">{usedLabel}</span>
          <span className="text-muted-foreground"> / {totalLabel}</span>
        </span>
        {usagePercent !== undefined && (
          <span className={usagePercentColor(usagePercent)}>{usagePercent}%</span>
        )}
      </div>
      <ResourceUsageBar usagePercent={usagePercent} requestPercent={requestPercent} />
      <ResourceUsageSubRow
        requestLabel={requestLabel}
        limitLabel={limitLabel}
        requestPercent={requestPercent}
        limitPercent={limitPercent}
      />
    </div>
  )

  if (!tooltipRows || tooltipRows.length === 0) {
    return content
  }

  return <ResourceUsageTooltip rows={tooltipRows}>{content}</ResourceUsageTooltip>
}

export const getColumns = (
  t: (key: string) => string,
  options: ColumnOptions = {}
): ColumnDef<NodeStatus>[] => {
  const {
    canManage = false,
    onToggleSchedulable,
    metricsByNode = {},
    onRefreshMetrics,
    metricsLoading = false,
  } = options

  const metricHeader = (label: string) => (
    <div className="flex items-center gap-1">
      {label}
      {onRefreshMetrics && (
        <button
          type="button"
          onClick={onRefreshMetrics}
          disabled={metricsLoading}
          title={t("nodes.metricsRefresh")}
          className="cursor-pointer text-muted-foreground transition-colors hover:text-foreground disabled:cursor-not-allowed"
        >
          <RefreshCw className={`size-3.5 ${metricsLoading ? "animate-spin" : ""}`} />
        </button>
      )}
    </div>
  )

  const columns: ColumnDef<NodeStatus>[] = [
    {
      accessorKey: "name",
      header: t("nodes.col.name"),
      cell: ({ row }) => <span className="font-medium">{row.original.name}</span>,
    },
    {
      id: "status",
      header: t("nodes.col.status"),
      size: 100,
      cell: ({ row }) => (
        <Badge variant={row.original.ready ? "success" : "destructive"}>
          {row.original.ready ? t("nodes.status.ready") : t("nodes.status.notReady")}
        </Badge>
      ),
    },
    {
      id: "scheduling",
      header: t("nodes.col.scheduling"),
      size: 100,
      cell: ({ row }) => (
        <Badge variant={row.original.schedulable ? "success" : "warning"}>
          {row.original.schedulable
            ? t("nodes.scheduling.enabled")
            : t("nodes.scheduling.disabled")}
        </Badge>
      ),
    },
    {
      accessorKey: "roles",
      header: t("nodes.col.role"),
      cell: ({ row }) => row.original.roles || "-",
    },
    {
      accessorKey: "internalIP",
      header: t("nodes.col.ip"),
      cell: ({ row }) => row.original.internalIP || "-",
    },
    {
      accessorKey: "cpu",
      header: () => metricHeader(t("nodes.col.cpu")),
      size: 220,
      cell: ({ row }) => {
        const metric = metricsByNode[row.original.name]
        const allocatable = row.original.cpuAllocatableMillis
        const cpuMillis = metric?.cpuMillis
        const cpuRequestMillis = metric?.cpuRequestMillis
        const cpuLimitMillis = metric?.cpuLimitMillis

        if (allocatable != null && allocatable > 0) {
          const totalLabel = `${formatCoresCompact(allocatable)} cores`
          const usagePercent =
            cpuMillis != null ? Math.round((cpuMillis / allocatable) * 100) : undefined
          const requestPercent =
            cpuRequestMillis != null
              ? Math.round((cpuRequestMillis / allocatable) * 100)
              : undefined
          const limitPercent =
            cpuLimitMillis != null
              ? Math.round((cpuLimitMillis / allocatable) * 100)
              : undefined

          const tooltipRows = metric
            ? [
                {
                  label: t("nodes.metric.usage"),
                  value:
                    cpuMillis != null && usagePercent !== undefined
                      ? `${formatCpuValue(cpuMillis)} (${usagePercent}%)`
                      : "-",
                  dotClass:
                    usagePercent !== undefined ? usageBarColor(usagePercent) : "bg-background/35",
                },
                ...(cpuRequestMillis != null && requestPercent !== undefined
                  ? [
                      {
                        label: t("nodes.metric.request"),
                        value: `${formatCpuValue(cpuRequestMillis)} (${requestPercent}%)`,
                        dotClass: "bg-background/55",
                      },
                    ]
                  : []),
                ...(cpuLimitMillis != null && limitPercent !== undefined
                  ? [
                      {
                        label: t("nodes.metric.limit"),
                        value: `${formatCpuValue(cpuLimitMillis)} (${limitPercent}%)`,
                        dotClass: "bg-background/30",
                      },
                    ]
                  : []),
                {
                  label: t("nodes.metric.allocatable"),
                  value: totalLabel,
                },
              ]
            : undefined

          return (
            <ResourceUsageCell
              usedLabel={cpuMillis != null ? (cpuMillis / 1000).toFixed(2) : "-"}
              totalLabel={totalLabel}
              requestLabel={t("nodes.metric.request")}
              limitLabel={t("nodes.metric.limit")}
              usagePercent={usagePercent}
              requestPercent={requestPercent}
              limitPercent={limitPercent}
              tooltipRows={tooltipRows}
            />
          )
        }
        if (cpuMillis != null) {
          return <span className="tabular-nums">{formatStandaloneCpu(cpuMillis)}</span>
        }
        return row.original.cpu || "-"
      },
    },
    {
      accessorKey: "memory",
      header: () => metricHeader(t("nodes.col.memory")),
      size: 220,
      cell: ({ row }) => {
        const metric = metricsByNode[row.original.name]
        const allocatable = row.original.memoryAllocatableBytes
        const memoryBytes = metric?.memoryBytes
        const memoryRequestBytes = metric?.memoryRequestBytes
        const memoryLimitBytes = metric?.memoryLimitBytes

        if (allocatable != null && allocatable > 0) {
          const useGiB = allocatable >= GIB
          const totalLabel = formatMemoryValue(allocatable, useGiB)
          const usagePercent =
            memoryBytes != null ? Math.round((memoryBytes / allocatable) * 100) : undefined
          const requestPercent =
            memoryRequestBytes != null
              ? Math.round((memoryRequestBytes / allocatable) * 100)
              : undefined
          const limitPercent =
            memoryLimitBytes != null
              ? Math.round((memoryLimitBytes / allocatable) * 100)
              : undefined

          const usedLabel =
            memoryBytes != null
              ? useGiB
                ? (memoryBytes / GIB).toFixed(1)
                : String(Math.round(memoryBytes / MIB))
              : "-"

          const tooltipRows = metric
            ? [
                {
                  label: t("nodes.metric.usage"),
                  value:
                    memoryBytes != null && usagePercent !== undefined
                      ? `${formatMemoryValue(memoryBytes, useGiB)} (${usagePercent}%)`
                      : "-",
                  dotClass:
                    usagePercent !== undefined ? usageBarColor(usagePercent) : "bg-background/35",
                },
                ...(memoryRequestBytes != null && requestPercent !== undefined
                  ? [
                      {
                        label: t("nodes.metric.request"),
                        value: `${formatMemoryValue(memoryRequestBytes, useGiB)} (${requestPercent}%)`,
                        dotClass: "bg-background/55",
                      },
                    ]
                  : []),
                ...(memoryLimitBytes != null && limitPercent !== undefined
                  ? [
                      {
                        label: t("nodes.metric.limit"),
                        value: `${formatMemoryValue(memoryLimitBytes, useGiB)} (${limitPercent}%)`,
                        dotClass: "bg-background/30",
                      },
                    ]
                  : []),
                {
                  label: t("nodes.metric.allocatable"),
                  value: totalLabel,
                },
              ]
            : undefined

          return (
            <ResourceUsageCell
              usedLabel={usedLabel}
              totalLabel={totalLabel}
              requestLabel={t("nodes.metric.request")}
              limitLabel={t("nodes.metric.limit")}
              usagePercent={usagePercent}
              requestPercent={requestPercent}
              limitPercent={limitPercent}
              tooltipRows={tooltipRows}
            />
          )
        }
        if (memoryBytes != null) {
          return <span className="tabular-nums">{formatStandaloneMemory(memoryBytes)}</span>
        }
        return row.original.memory || "-"
      },
    },
    {
      accessorKey: "kubeletVersion",
      header: t("nodes.col.version"),
      cell: ({ row }) => row.original.kubeletVersion || "-",
    },
  ]

  if (canManage) {
    columns.push({
      id: "actions",
      header: "",
      cell: ({ row }) => (
        <div className="flex justify-end">
          <Button
            variant="outline"
            size="sm"
            className="cursor-pointer"
            onClick={() => onToggleSchedulable?.(row.original)}
          >
            {row.original.schedulable ? (
              <>
                <PauseCircle className="size-4" />
                {t("nodes.action.cordon")}
              </>
            ) : (
              <>
                <PlayCircle className="size-4" />
                {t("nodes.action.uncordon")}
              </>
            )}
          </Button>
        </div>
      ),
    })
  }

  return columns
}
