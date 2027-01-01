"use client"

import Link from "next/link"
import { ColumnDef } from "@tanstack/react-table"
import {
  ArrowDown,
  ArrowUp,
  BarChart3,
  ChevronDown,
  Info,
  SlidersHorizontal,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { AppIdentityMark } from "@/components/app-identity-mark"
import { ApplicationResourceUsage } from "@/lib/api/types"

export type MetricMode = "avg" | "peak"

export type ResourceSortKey =
  | "waste"
  | "cpuIdle"
  | "cpuUtil"
  | "cpuAllocated"
  | "memoryIdle"
  | "memoryUtil"
  | "memoryAllocated"

export type SortDirection = "asc" | "desc"

export interface RankedResourceUsage extends ApplicationResourceUsage {
  rank: number | null
}

interface ColumnOptions {
  environment: string
  mode: MetricMode
  sortBy: ResourceSortKey
  sortDir: SortDirection
  hasClusterCapacity: boolean
  onSelectSort: (key: ResourceSortKey, toggleIfSame?: boolean) => void
  onOpenCharts: (app: ApplicationResourceUsage) => void
  interactiveHeaders?: boolean
}

const MIB = 1024 * 1024
const GIB = 1024 * 1024 * 1024

export function formatCoresCompact(cpuMillis: number): string {
  if (cpuMillis <= 0) return "0"
  const cores = cpuMillis / 1000
  if (Number.isInteger(cores)) return String(cores)
  if (cores < 0.01) return Number(cores.toFixed(3)).toString()
  return Number(cores.toFixed(2)).toString()
}

export function formatCpuCores(cpuMillis: number): string {
  return `${formatCoresCompact(cpuMillis)} cores`
}

export function formatMemoryCompact(bytes: number): string {
  if (bytes >= GIB) {
    const gib = bytes / GIB
    return `${gib >= 10 ? gib.toFixed(1) : Number(gib.toFixed(2))} GiB`
  }
  return `${Math.round(bytes / MIB)} MiB`
}

function formatMemoryShort(bytes: number, useGiB: boolean): string {
  if (useGiB) {
    const gib = bytes / GIB
    return gib >= 10 ? gib.toFixed(1) : String(Number(gib.toFixed(2)))
  }
  return String(Math.round(bytes / MIB))
}

function clampPercent(percent: number): number {
  return Math.min(100, Math.max(0, percent))
}

function formatPercent(percent: number): string {
  if (percent >= 10) return `${Math.round(percent)}%`
  return `${percent.toFixed(1)}%`
}

function SortArrow({ dir }: { dir: SortDirection }) {
  return dir === "asc" ? <ArrowUp className="size-3.5" /> : <ArrowDown className="size-3.5" />
}

interface MetricHeaderProps {
  label: string
  metricPrefix: "cpu" | "memory"
  sortBy: ResourceSortKey
  sortDir: SortDirection
  onSelectSort: (key: ResourceSortKey, toggleIfSame?: boolean) => void
  t: (key: string) => string
}

function MetricSortHeader({
  label,
  metricPrefix,
  sortBy,
  sortDir,
  onSelectSort,
  t,
}: MetricHeaderProps) {
  const idleKey: ResourceSortKey = metricPrefix === "cpu" ? "cpuIdle" : "memoryIdle"
  const utilKey: ResourceSortKey = metricPrefix === "cpu" ? "cpuUtil" : "memoryUtil"
  const allocKey: ResourceSortKey = metricPrefix === "cpu" ? "cpuAllocated" : "memoryAllocated"

  const isActive = sortBy === idleKey || sortBy === utilKey || sortBy === allocKey
  const activeSubLabel =
    sortBy === idleKey
      ? t("resources.sort.sub.idle")
      : sortBy === utilKey
        ? t("resources.sort.sub.util")
        : sortBy === allocKey
          ? t("resources.sort.sub.allocated")
          : null

  return (
    <div className="inline-flex items-center gap-0.5">
      <button
        type="button"
        onClick={() => onSelectSort(isActive ? sortBy : idleKey, true)}
        className={`inline-flex items-center gap-1 cursor-pointer rounded px-1 -ml-1 py-0.5 transition-colors hover:text-foreground ${
          isActive ? "text-foreground font-semibold" : "text-muted-foreground"
        }`}
      >
        <span>{label}</span>
        {activeSubLabel && (
          <span className="text-xs font-normal text-muted-foreground">· {activeSubLabel}</span>
        )}
        {isActive && <SortArrow dir={sortDir} />}
      </button>

      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <button
              type="button"
              aria-label={t("resources.sort.menuAria")}
              className="inline-flex size-5 items-center justify-center rounded cursor-pointer text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
            />
          }
        >
          <ChevronDown className="size-3.5" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          <DropdownMenuRadioGroup
            value={isActive ? sortBy : ""}
            onValueChange={(value) => onSelectSort(value as ResourceSortKey, false)}
          >
            <DropdownMenuRadioItem value={idleKey}>
              {t("resources.sort.option.idle")}
            </DropdownMenuRadioItem>
            <DropdownMenuRadioItem value={utilKey}>
              {t("resources.sort.option.util")}
            </DropdownMenuRadioItem>
            <DropdownMenuRadioItem value={allocKey}>
              {t("resources.sort.option.allocated")}
            </DropdownMenuRadioItem>
          </DropdownMenuRadioGroup>
          {isActive && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem onClick={() => onSelectSort("waste", false)}>
                {t("resources.sort.option.resetDefault")}
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  )
}

interface MetricCellProps {
  usedLabel?: string
  allocatedLabel?: string
  allocatedFromLimit?: boolean
  percent?: number | null
  idleLabel?: string
  statusText?: string
  tooltipRows?: Array<{ label: string; value: string; muted?: boolean }>
  t: (key: string) => string
}

function MetricCell({
  usedLabel,
  allocatedLabel,
  allocatedFromLimit,
  percent,
  idleLabel,
  statusText,
  tooltipRows,
  t,
}: MetricCellProps) {
  if (!allocatedLabel) {
    return (
      <div className="flex flex-col gap-0.5 tabular-nums text-xs">
        {usedLabel && <span className="font-medium text-foreground">{usedLabel}</span>}
        <span className="text-muted-foreground">{statusText ?? "-"}</span>
      </div>
    )
  }

  const content = (
    <div className="flex flex-col gap-1 tabular-nums">
      <div className="flex items-baseline justify-between gap-2 whitespace-nowrap text-xs">
        <span>
          <span className="font-medium text-foreground">{usedLabel ?? "-"}</span>
          <span className="text-muted-foreground"> / {allocatedLabel}</span>
          {allocatedFromLimit && (
            <span
              className="ml-1 rounded bg-muted px-1 py-0 text-[10px] text-muted-foreground"
              title={t("resources.cell.limitFallbackBadge")}
            >
              L
            </span>
          )}
        </span>
        {percent != null ? (
          <span className="text-muted-foreground">{formatPercent(percent)}</span>
        ) : (
          <span className="text-[11px] text-muted-foreground">{statusText ?? "-"}</span>
        )}
      </div>
      <div className="relative h-[6px] w-full rounded-full bg-foreground/10">
        {percent != null && (
          <div
            className="absolute inset-y-0 left-0 rounded-full bg-primary transition-[width]"
            style={{ width: `${clampPercent(percent)}%` }}
          />
        )}
      </div>
      <div className="whitespace-nowrap text-[11px] leading-tight">
        {idleLabel ? (
          <span className="font-medium text-foreground">{idleLabel}</span>
        ) : (
          <span className="text-muted-foreground">&nbsp;</span>
        )}
      </div>
    </div>
  )

  if (!tooltipRows || tooltipRows.length === 0) {
    return content
  }

  return (
    <Tooltip disableHoverablePopup>
      <TooltipTrigger render={<div className="cursor-default" />}>
        {content}
      </TooltipTrigger>
      <TooltipContent className="pointer-events-none min-w-52 flex-col items-stretch gap-0.5 px-2.5 py-2 text-xs tabular-nums">
        {tooltipRows.map((item) => (
          <div key={item.label} className="flex items-center justify-between gap-4">
            <span className="opacity-75">{item.label}</span>
            <span className={item.muted ? "opacity-75" : "font-medium"}>{item.value}</span>
          </div>
        ))}
      </TooltipContent>
    </Tooltip>
  )
}

export function getColumns(
  t: (key: string) => string,
  options: ColumnOptions
): ColumnDef<RankedResourceUsage>[] {
  const {
    environment,
    mode,
    sortBy,
    sortDir,
    hasClusterCapacity,
    onSelectSort,
    onOpenCharts,
    interactiveHeaders = true,
  } = options

  const isCompositeSort = sortBy === "waste"

  return [
    {
      id: "rank",
      size: 76,
      header: () => {
        if (!interactiveHeaders) {
          return <span className="text-muted-foreground">{t("resources.col.rank")}</span>
        }
        return (
          <Tooltip>
            <TooltipTrigger
              render={
                <button
                  type="button"
                  onClick={() => onSelectSort("waste", isCompositeSort)}
                  className={`inline-flex items-center gap-1 cursor-pointer rounded px-1 -ml-1 py-0.5 transition-colors hover:text-foreground ${
                    isCompositeSort ? "text-foreground font-semibold" : "text-muted-foreground"
                  }`}
                />
              }
            >
              <span>{t("resources.col.composite")}</span>
              {isCompositeSort && <SortArrow dir={sortDir} />}
            </TooltipTrigger>
            <TooltipContent className="max-w-xs">
              {isCompositeSort
                ? t(
                    hasClusterCapacity
                      ? "resources.sort.compositeClusterHint"
                      : "resources.sort.compositeHint"
                  )
                : t(
                    hasClusterCapacity
                      ? "resources.sort.resetCompositeClusterHint"
                      : "resources.sort.resetCompositeHint"
                  )}
            </TooltipContent>
          </Tooltip>
        )
      },
      cell: ({ row }) => {
        const rank = row.original.rank
        if (rank == null) {
          return <span className="text-sm text-muted-foreground tabular-nums">-</span>
        }
        return <span className="text-sm text-muted-foreground tabular-nums">{rank}</span>
      },
    },
    {
      id: "app",
      header: t("resources.col.app"),
      cell: ({ row }) => {
        const item = row.original
        const statusHref = `/apps/${encodeURIComponent(item.namespace)}/${encodeURIComponent(item.applicationName)}/status?environment=${encodeURIComponent(environment)}`
        const content = (
          <div className="inline-flex max-w-full items-center gap-2.5 min-w-0">
            <AppIdentityMark
              seed={{
                namespace: item.namespace,
                name: item.applicationName,
                icon: item.icon ?? undefined,
              }}
            />
            <div className="flex flex-col min-w-0">
              <Link
                href={statusHref}
                className="font-medium truncate hover:underline text-foreground"
              >
                {item.applicationName}
              </Link>
              <span className="text-xs text-muted-foreground truncate">{item.namespace}</span>
            </div>
          </div>
        )

        if (!item.description) {
          return content
        }
        return (
          <Tooltip disableHoverablePopup>
            <TooltipTrigger render={<div className="inline-flex max-w-full min-w-0" />}>
              {content}
            </TooltipTrigger>
            <TooltipContent className="max-w-sm">
              <p className="whitespace-pre-wrap">{item.description}</p>
            </TooltipContent>
          </Tooltip>
        )
      },
    },
    {
      id: "owner",
      header: t("resources.col.owner"),
      size: 112,
      cell: ({ row }) => {
        const { owner, ownerName } = row.original
        if (!owner) {
          return <span className="text-muted-foreground">{t("common.unassigned")}</span>
        }
        if (!ownerName) {
          return (
            <Tooltip>
              <TooltipTrigger className="cursor-help">
                <span className="text-muted-foreground">{t("common.deletedUser")}</span>
              </TooltipTrigger>
              <TooltipContent>
                <p>{owner}</p>
              </TooltipContent>
            </Tooltip>
          )
        }
        return <span className="whitespace-nowrap">{ownerName}</span>
      },
    },
    {
      id: "replicas",
      header: t("resources.col.replicas"),
      size: 72,
      cell: ({ row }) => {
        const { replicas, reportedPods } = row.original
        if (replicas == null) {
          return (
            <Tooltip>
              <TooltipTrigger render={<span className="cursor-default text-muted-foreground tabular-nums" />}>
                -
              </TooltipTrigger>
              <TooltipContent>{t("resources.cell.unconfigured")}</TooltipContent>
            </Tooltip>
          )
        }
        if (replicas <= 0) {
          return (
            <Tooltip>
              <TooltipTrigger render={<span className="cursor-default text-muted-foreground tabular-nums" />}>
                0
              </TooltipTrigger>
              <TooltipContent>{t("resources.cell.scaledDown")}</TooltipContent>
            </Tooltip>
          )
        }
        if (reportedPods !== replicas) {
          return (
            <Tooltip>
              <TooltipTrigger
                render={
                  <span className="cursor-default inline-flex items-center gap-1 tabular-nums text-muted-foreground" />
                }
              >
                <span className="font-medium text-foreground">{reportedPods}</span>
                <span>/{replicas}</span>
                <Info className="size-3 text-muted-foreground" />
              </TooltipTrigger>
              <TooltipContent className="max-w-xs">
                {t("resources.cell.partialSampling")
                  .replace("{reported}", String(reportedPods))
                  .replace("{replicas}", String(replicas))}
              </TooltipContent>
            </Tooltip>
          )
        }
        return <span className="tabular-nums">{replicas}</span>
      },
    },
    {
      id: "cpu",
      size: 220,
      header: () =>
        interactiveHeaders ? (
          <MetricSortHeader
            label={t("resources.col.cpu")}
            metricPrefix="cpu"
            sortBy={sortBy}
            sortDir={sortDir}
            onSelectSort={onSelectSort}
            t={t}
          />
        ) : (
          <span className="text-muted-foreground">{t("resources.col.cpu")}</span>
        ),
      cell: ({ row }) => {
        const item = row.original
        const used = mode === "avg" ? item.cpuAvgMillis : item.cpuPeakMillis
        const percent = mode === "avg" ? item.cpuAvgUtilizationPercent : item.cpuPeakUtilizationPercent
        const idle = mode === "avg" ? item.cpuAvgIdleMillis : item.cpuPeakIdleMillis

        if (item.replicas === 0) {
          return <MetricCell statusText={t("resources.cell.scaledDown")} t={t} />
        }
        if (item.cpuAllocatedMillis == null) {
          return (
            <MetricCell
              usedLabel={used != null ? formatCpuCores(used) : undefined}
              statusText={t("resources.cell.unconfigured")}
              t={t}
            />
          )
        }

        const allocatedLabel = formatCpuCores(item.cpuAllocatedMillis)
        const usedLabel = used != null ? formatCoresCompact(used) : undefined

        const tooltipRows: Array<{ label: string; value: string; muted?: boolean }> = []
        if (item.cpuAvgMillis != null) {
          tooltipRows.push({
            label: t("resources.cell.avg"),
            value:
              item.cpuAvgUtilizationPercent != null
                ? `${formatCpuCores(item.cpuAvgMillis)} (${formatPercent(item.cpuAvgUtilizationPercent)})`
                : formatCpuCores(item.cpuAvgMillis),
          })
        }
        if (item.cpuPeakMillis != null) {
          tooltipRows.push({
            label: t("resources.cell.peak"),
            value:
              item.cpuPeakUtilizationPercent != null
                ? `${formatCpuCores(item.cpuPeakMillis)} (${formatPercent(item.cpuPeakUtilizationPercent)})`
                : formatCpuCores(item.cpuPeakMillis),
          })
        }
        if (idle != null) {
          tooltipRows.push({
            label: t("resources.cell.idle"),
            value: formatCpuCores(idle),
          })
        }
        tooltipRows.push({
          label: item.cpuAllocatedFromLimit
            ? t("resources.cell.allocatedFromLimit")
            : t("resources.cell.request"),
          value: formatCpuCores(item.cpuAllocatedMillis),
        })
        if (item.cpuLimitMillis != null && !item.cpuAllocatedFromLimit) {
          tooltipRows.push({
            label: t("resources.cell.limit"),
            value: formatCpuCores(item.cpuLimitMillis),
            muted: true,
          })
        }

        return (
          <MetricCell
            usedLabel={usedLabel}
            allocatedLabel={allocatedLabel}
            allocatedFromLimit={item.cpuAllocatedFromLimit}
            percent={percent}
            idleLabel={
              idle != null ? `${t("resources.cell.idle")} ${formatCpuCores(idle)}` : undefined
            }
            statusText={used == null ? t("resources.cell.noMetrics") : undefined}
            tooltipRows={tooltipRows}
            t={t}
          />
        )
      },
    },
    {
      id: "memory",
      size: 220,
      header: () =>
        interactiveHeaders ? (
          <MetricSortHeader
            label={t("resources.col.memory")}
            metricPrefix="memory"
            sortBy={sortBy}
            sortDir={sortDir}
            onSelectSort={onSelectSort}
            t={t}
          />
        ) : (
          <span className="text-muted-foreground">{t("resources.col.memory")}</span>
        ),
      cell: ({ row }) => {
        const item = row.original
        const used = mode === "avg" ? item.memoryAvgBytes : item.memoryPeakBytes
        const percent = mode === "avg" ? item.memoryAvgUtilizationPercent : item.memoryPeakUtilizationPercent
        const idle = mode === "avg" ? item.memoryAvgIdleBytes : item.memoryPeakIdleBytes

        if (item.replicas === 0) {
          return <MetricCell statusText={t("resources.cell.scaledDown")} t={t} />
        }
        if (item.memoryAllocatedBytes == null) {
          return (
            <MetricCell
              usedLabel={used != null ? formatMemoryCompact(used) : undefined}
              statusText={t("resources.cell.unconfigured")}
              t={t}
            />
          )
        }

        const useGiB = item.memoryAllocatedBytes >= GIB
        const allocatedLabel = formatMemoryCompact(item.memoryAllocatedBytes)
        const usedLabel = used != null ? formatMemoryShort(used, useGiB) : undefined

        const tooltipRows: Array<{ label: string; value: string; muted?: boolean }> = []
        if (item.memoryAvgBytes != null) {
          tooltipRows.push({
            label: t("resources.cell.avg"),
            value:
              item.memoryAvgUtilizationPercent != null
                ? `${formatMemoryCompact(item.memoryAvgBytes)} (${formatPercent(item.memoryAvgUtilizationPercent)})`
                : formatMemoryCompact(item.memoryAvgBytes),
          })
        }
        if (item.memoryPeakBytes != null) {
          tooltipRows.push({
            label: t("resources.cell.peak"),
            value:
              item.memoryPeakUtilizationPercent != null
                ? `${formatMemoryCompact(item.memoryPeakBytes)} (${formatPercent(item.memoryPeakUtilizationPercent)})`
                : formatMemoryCompact(item.memoryPeakBytes),
          })
        }
        if (idle != null) {
          tooltipRows.push({
            label: t("resources.cell.idle"),
            value: formatMemoryCompact(idle),
          })
        }
        tooltipRows.push({
          label: item.memoryAllocatedFromLimit
            ? t("resources.cell.allocatedFromLimit")
            : t("resources.cell.request"),
          value: formatMemoryCompact(item.memoryAllocatedBytes),
        })
        if (item.memoryLimitBytes != null && !item.memoryAllocatedFromLimit) {
          tooltipRows.push({
            label: t("resources.cell.limit"),
            value: formatMemoryCompact(item.memoryLimitBytes),
            muted: true,
          })
        }

        return (
          <MetricCell
            usedLabel={usedLabel}
            allocatedLabel={allocatedLabel}
            allocatedFromLimit={item.memoryAllocatedFromLimit}
            percent={percent}
            idleLabel={idle != null ? `${t("resources.cell.idle")} ${formatMemoryCompact(idle)}` : undefined}
            statusText={used == null ? t("resources.cell.noMetrics") : undefined}
            tooltipRows={tooltipRows}
            t={t}
          />
        )
      },
    },
    {
      id: "actions",
      header: "",
      cell: ({ row }) => {
        const item = row.original
        const editHref = `/apps/${encodeURIComponent(item.namespace)}/${encodeURIComponent(item.applicationName)}?tab=runtime-spec&environment=${encodeURIComponent(environment)}`
        return (
          <div className="flex items-center justify-end gap-2 whitespace-nowrap">
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="cursor-pointer"
              onClick={() => onOpenCharts(item)}
            >
              <BarChart3 className="size-4" />
              {t("resources.action.charts")}
            </Button>
            <Button
              render={<Link href={editHref} />}
              variant="outline"
              size="sm"
            >
              <SlidersHorizontal className="size-4" />
              {t("resources.action.editSpec")}
            </Button>
          </div>
        )
      },
    },
  ]
}
