"use client"

import { ColumnDef } from "@tanstack/react-table"
import { PauseCircle, PlayCircle, RefreshCw } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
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

function formatStandaloneCpu(cpuMillis: number): string {
  if (cpuMillis >= 1000) {
    return `${(cpuMillis / 1000).toFixed(2)} cores`
  }
  return `${cpuMillis}m`
}

function formatStandaloneMemory(memoryBytes: number): string {
  if (memoryBytes >= GIB) {
    return `${(memoryBytes / GIB).toFixed(1)} GiB`
  }
  return `${Math.round(memoryBytes / MIB)} MiB`
}

function usageBarColor(percent: number): string {
  if (percent >= 90) return "bg-destructive"
  if (percent >= 75) return "bg-warning"
  return "bg-primary"
}

function ResourceUsageCell({
  usedLabel,
  totalLabel,
  percent,
}: {
  usedLabel: string
  totalLabel: string
  percent?: number
}) {
  return (
    <div className="flex flex-col gap-1 tabular-nums">
      <div className="flex items-baseline justify-between gap-2 whitespace-nowrap text-xs">
        <span>
          <span className="font-medium text-foreground">{usedLabel}</span>
          <span className="text-muted-foreground"> / {totalLabel}</span>
        </span>
        {percent !== undefined && (
          <span className="text-muted-foreground">{percent}%</span>
        )}
      </div>
      {percent !== undefined && (
        <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
          <div
            className={`h-full rounded-full transition-all ${usageBarColor(percent)}`}
            style={{ width: `${Math.min(100, Math.max(0, percent))}%` }}
          />
        </div>
      )}
    </div>
  )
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
      size: 190,
      cell: ({ row }) => {
        const metric = metricsByNode[row.original.name]
        const allocatable = row.original.cpuAllocatableMillis
        if (allocatable != null && allocatable > 0) {
          const totalLabel = `${formatCoresCompact(allocatable)} cores`
          if (metric) {
            const percent = Math.round((metric.cpuMillis / allocatable) * 100)
            return (
              <ResourceUsageCell
                usedLabel={(metric.cpuMillis / 1000).toFixed(2)}
                totalLabel={totalLabel}
                percent={percent}
              />
            )
          }
          return <ResourceUsageCell usedLabel="-" totalLabel={totalLabel} />
        }
        if (metric) {
          return <span className="tabular-nums">{formatStandaloneCpu(metric.cpuMillis)}</span>
        }
        return row.original.cpu || "-"
      },
    },
    {
      accessorKey: "memory",
      header: () => metricHeader(t("nodes.col.memory")),
      size: 200,
      cell: ({ row }) => {
        const metric = metricsByNode[row.original.name]
        const allocatable = row.original.memoryAllocatableBytes
        if (allocatable != null && allocatable > 0) {
          const useGiB = allocatable >= GIB
          const totalLabel = useGiB
            ? `${(allocatable / GIB).toFixed(1)} GiB`
            : `${Math.round(allocatable / MIB)} MiB`
          if (metric) {
            const usedLabel = useGiB
              ? (metric.memoryBytes / GIB).toFixed(1)
              : String(Math.round(metric.memoryBytes / MIB))
            const percent = Math.round((metric.memoryBytes / allocatable) * 100)
            return (
              <ResourceUsageCell
                usedLabel={usedLabel}
                totalLabel={totalLabel}
                percent={percent}
              />
            )
          }
          return <ResourceUsageCell usedLabel="-" totalLabel={totalLabel} />
        }
        if (metric) {
          return <span className="tabular-nums">{formatStandaloneMemory(metric.memoryBytes)}</span>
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
