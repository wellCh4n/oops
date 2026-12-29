"use client"

import { Suspense, useCallback, useEffect, useMemo, useState } from "react"
import { useRouter, useSearchParams } from "next/navigation"
import {
  Activity,
  ChevronRight,
  Layers,
  LayoutGrid,
  RefreshCw,
  Search,
  Server,
  User,
} from "lucide-react"
import { toast } from "sonner"
import { fetchEnvironments } from "@/lib/api/environments"
import { fetchEnvironmentResourceUsage } from "@/lib/api/resources"
import {
  ApplicationResourceUsage,
  Environment,
  ResourceUsageRange,
} from "@/lib/api/types"
import { useIsAdmin, useUserId } from "@/hooks/use-client-auth"
import { ContentPage } from "@/components/content-page"
import { DataTable } from "@/components/ui/data-table"
import { TableForm } from "@/components/ui/table-form"
import { SelectWithSearch } from "@/components/ui/select-with-search"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Input } from "@/components/ui/input"
import { Button } from "@/components/ui/button"
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible"
import { ApplicationMetricsDrawer } from "@/app/apps/components/application-metrics-drawer"
import { useLanguage } from "@/contexts/language-context"
import { ALL_NAMESPACES } from "@/hooks/use-namespaces"
import {
  formatCpuCores,
  formatMemoryCompact,
  getColumns,
  MetricMode,
  RankedResourceUsage,
  ResourceSortKey,
  SortDirection,
} from "./columns"

const MONITORING_NOT_AVAILABLE = "MONITORING_NOT_AVAILABLE"
const RANGES: ResourceUsageRange[] = ["1h", "6h", "24h", "7d"]
const ALL_OWNERS = "all"
const MINE_OWNER = "__mine__"
const GIB = 1024 * 1024 * 1024

const VALID_RANGES = new Set<string>(RANGES)
const VALID_MODES = new Set<string>(["avg", "peak"])
const VALID_SORTS = new Set<string>([
  "waste",
  "cpuIdle",
  "cpuUtil",
  "cpuAllocated",
  "memoryIdle",
  "memoryUtil",
  "memoryAllocated",
])

function defaultSortDir(key: ResourceSortKey): SortDirection {
  return key === "cpuUtil" || key === "memoryUtil" ? "asc" : "desc"
}

function getIdleCpu(item: ApplicationResourceUsage, mode: MetricMode): number | null {
  return (mode === "avg" ? item.cpuAvgIdleMillis : item.cpuPeakIdleMillis) ?? null
}

function getIdleMemory(item: ApplicationResourceUsage, mode: MetricMode): number | null {
  return (mode === "avg" ? item.memoryAvgIdleBytes : item.memoryPeakIdleBytes) ?? null
}

function getCpuUtil(item: ApplicationResourceUsage, mode: MetricMode): number | null {
  return (mode === "avg" ? item.cpuAvgUtilizationPercent : item.cpuPeakUtilizationPercent) ?? null
}

function getMemoryUtil(item: ApplicationResourceUsage, mode: MetricMode): number | null {
  return (mode === "avg" ? item.memoryAvgUtilizationPercent : item.memoryPeakUtilizationPercent) ?? null
}

interface ClusterCapacity {
  cpuMillis: number | null
  memoryBytes: number | null
}

function wasteScore(
  item: ApplicationResourceUsage,
  mode: MetricMode,
  capacity: ClusterCapacity
): number {
  const cpuIdle = getIdleCpu(item, mode) ?? 0
  const memIdle = getIdleMemory(item, mode) ?? 0
  if (capacity.cpuMillis && capacity.cpuMillis > 0 && capacity.memoryBytes && capacity.memoryBytes > 0) {
    return cpuIdle / capacity.cpuMillis + memIdle / capacity.memoryBytes
  }
  return cpuIdle / 1000 + memIdle / (4 * GIB)
}

function allocatedScore(item: ApplicationResourceUsage, capacity: ClusterCapacity): number {
  const cpu = item.cpuAllocatedMillis ?? 0
  const mem = item.memoryAllocatedBytes ?? 0
  if (capacity.cpuMillis && capacity.cpuMillis > 0 && capacity.memoryBytes && capacity.memoryBytes > 0) {
    return cpu / capacity.cpuMillis + mem / capacity.memoryBytes
  }
  return cpu / 1000 + mem / (4 * GIB)
}

function canParticipateInRank(
  item: ApplicationResourceUsage,
  mode: MetricMode,
  sortBy: ResourceSortKey
): boolean {
  switch (sortBy) {
    case "waste":
      return getIdleCpu(item, mode) !== null || getIdleMemory(item, mode) !== null
    case "cpuIdle":
      return getIdleCpu(item, mode) !== null
    case "memoryIdle":
      return getIdleMemory(item, mode) !== null
    case "cpuUtil":
      return getCpuUtil(item, mode) !== null
    case "memoryUtil":
      return getMemoryUtil(item, mode) !== null
    case "cpuAllocated":
      return item.cpuAllocatedMillis != null && item.cpuAllocatedMillis > 0
    case "memoryAllocated":
      return item.memoryAllocatedBytes != null && item.memoryAllocatedBytes > 0
  }
}

function metricValueForSort(
  item: ApplicationResourceUsage,
  mode: MetricMode,
  sortBy: ResourceSortKey,
  capacity: ClusterCapacity
): number {
  switch (sortBy) {
    case "waste":
      return wasteScore(item, mode, capacity)
    case "cpuIdle":
      return getIdleCpu(item, mode) ?? 0
    case "memoryIdle":
      return getIdleMemory(item, mode) ?? 0
    case "cpuUtil":
      return getCpuUtil(item, mode) ?? 0
    case "memoryUtil":
      return getMemoryUtil(item, mode) ?? 0
    case "cpuAllocated":
      return item.cpuAllocatedMillis ?? 0
    case "memoryAllocated":
      return item.memoryAllocatedBytes ?? 0
  }
}

function compareRanked(
  a: ApplicationResourceUsage,
  b: ApplicationResourceUsage,
  mode: MetricMode,
  sortBy: ResourceSortKey,
  sortDir: SortDirection,
  capacity: ClusterCapacity
): number {
  const av = metricValueForSort(a, mode, sortBy, capacity)
  const bv = metricValueForSort(b, mode, sortBy, capacity)
  let diff = sortDir === "asc" ? av - bv : bv - av

  if (diff === 0 && (sortBy === "cpuUtil" || sortBy === "memoryUtil")) {
    diff =
      sortBy === "cpuUtil"
        ? (b.cpuAllocatedMillis ?? 0) - (a.cpuAllocatedMillis ?? 0)
        : (b.memoryAllocatedBytes ?? 0) - (a.memoryAllocatedBytes ?? 0)
  }
  if (diff !== 0) return diff

  const nsCmp = a.namespace.localeCompare(b.namespace)
  if (nsCmp !== 0) return nsCmp
  return a.applicationName.localeCompare(b.applicationName)
}

function compareUnranked(
  a: ApplicationResourceUsage,
  b: ApplicationResourceUsage,
  capacity: ClusterCapacity
): number {
  const allocDiff = allocatedScore(b, capacity) - allocatedScore(a, capacity)
  if (allocDiff !== 0) return allocDiff
  const nsCmp = a.namespace.localeCompare(b.namespace)
  if (nsCmp !== 0) return nsCmp
  return a.applicationName.localeCompare(b.applicationName)
}

export default function ResourcesPage() {
  return (
    <Suspense>
      <ResourcesContent />
    </Suspense>
  )
}

function ResourcesContent() {
  const router = useRouter()
  const searchParams = useSearchParams()
  const { t } = useLanguage()

  const [environments, setEnvironments] = useState<Environment[]>([])
  const [envsLoaded, setEnvsLoaded] = useState(false)
  const [applications, setApplications] = useState<ApplicationResourceUsage[]>([])
  const [clusterCapacity, setClusterCapacity] = useState<ClusterCapacity>({
    cpuMillis: null,
    memoryBytes: null,
  })
  const [loading, setLoading] = useState(false)
  const [monitoringUnavailable, setMonitoringUnavailable] = useState(false)
  const currentUserId = useUserId()
  const adminUser = useIsAdmin()
  const [unrankedOpen, setUnrankedOpen] = useState(false)
  const [chartTarget, setChartTarget] = useState<{ namespace: string; applicationName: string } | null>(null)

  const urlEnv = searchParams.get("environment") ?? ""
  const rawRange = searchParams.get("range") ?? "24h"
  const range: ResourceUsageRange = VALID_RANGES.has(rawRange) ? (rawRange as ResourceUsageRange) : "24h"
  const rawMode = searchParams.get("mode") ?? "peak"
  const mode: MetricMode = VALID_MODES.has(rawMode) ? (rawMode as MetricMode) : "peak"
  const selectedNamespace = searchParams.get("namespace") || ALL_NAMESPACES
  const selectedOwnerParam = searchParams.get("owner") || ALL_OWNERS
  const rawSort = searchParams.get("sort") ?? "waste"
  const sortBy: ResourceSortKey = VALID_SORTS.has(rawSort) ? (rawSort as ResourceSortKey) : "waste"
  const rawDir = searchParams.get("dir")
  const sortDir: SortDirection =
    rawDir === "asc" || rawDir === "desc" ? rawDir : defaultSortDir(sortBy)
  const keyword = searchParams.get("keyword") ?? ""
  const [searchDraft, setSearchDraft] = useState(keyword)

  const selectedEnv = useMemo(() => {
    if (urlEnv && environments.some((env) => env.name === urlEnv)) {
      return urlEnv
    }
    return environments[0]?.name ?? ""
  }, [urlEnv, environments])

  const [keywordFromUrl, setKeywordFromUrl] = useState(keyword)
  if (keyword !== keywordFromUrl) {
    setKeywordFromUrl(keyword)
    setSearchDraft(keyword)
  }

  const updateParams = useCallback(
    (updates: Record<string, string>) => {
      const params = new URLSearchParams(searchParams.toString())
      Object.entries(updates).forEach(([k, v]) => {
        if (v) params.set(k, v)
        else params.delete(k)
      })
      const query = params.toString()
      router.replace(query ? `/resources?${query}` : "/resources")
    },
    [router, searchParams]
  )

  useEffect(() => {
    void (async () => {
      try {
        const res = await fetchEnvironments()
        setEnvironments(res.data ?? [])
      } catch {
        toast.error(t("resources.fetchEnvError"))
      } finally {
        setEnvsLoaded(true)
      }
    })()
  }, [t])

  const loadUsage = useCallback(
    async (env: string, windowRange: ResourceUsageRange, signal?: AbortSignal) => {
      if (!env) {
        setApplications([])
        setClusterCapacity({ cpuMillis: null, memoryBytes: null })
        setMonitoringUnavailable(false)
        return
      }
      setLoading(true)
      setMonitoringUnavailable(false)
      try {
        const res = await fetchEnvironmentResourceUsage(env, windowRange, signal)
        if (signal?.aborted) return
        if (!res.success) {
          if (res.message === MONITORING_NOT_AVAILABLE) {
            setMonitoringUnavailable(true)
            setApplications([])
            setClusterCapacity({ cpuMillis: null, memoryBytes: null })
            return
          }
          toast.error(res.message || t("resources.fetchError"))
          setApplications([])
          setClusterCapacity({ cpuMillis: null, memoryBytes: null })
          return
        }
        setApplications(res.data?.applications ?? [])
        setClusterCapacity({
          cpuMillis: res.data?.clusterCpuAllocatableMillis ?? null,
          memoryBytes: res.data?.clusterMemoryAllocatableBytes ?? null,
        })
      } catch (error) {
        if (signal?.aborted) return
        console.error("Failed to fetch resource usage:", error)
        toast.error(t("resources.fetchError"))
        setApplications([])
        setClusterCapacity({ cpuMillis: null, memoryBytes: null })
      } finally {
        if (!signal?.aborted) {
          setLoading(false)
        }
      }
    },
    [t]
  )

  useEffect(() => {
    if (!selectedEnv) return
    const controller = new AbortController()
    void (async () => {
      await loadUsage(selectedEnv, range, controller.signal)
    })()
    return () => controller.abort()
  }, [selectedEnv, range, loadUsage])

  const namespaceOptions = useMemo(() => {
    const names = Array.from(new Set(applications.map((item) => item.namespace))).sort()
    return [
      { value: ALL_NAMESPACES, label: t("common.allNamespaces") },
      ...names.map((ns) => ({ value: ns, label: ns })),
    ]
  }, [applications, t])

  const ownerOptions = useMemo(() => {
    const map = new Map<string, string>()
    for (const item of applications) {
      if (item.owner) {
        map.set(item.owner, item.ownerName || item.owner)
      }
    }
    const entries = Array.from(map.entries()).sort((a, b) => a[1].localeCompare(b[1]))
    return [
      { value: ALL_OWNERS, label: t("resources.filter.allOwners") },
      ...(currentUserId ? [{ value: MINE_OWNER, label: t("resources.filter.onlyMine") }] : []),
      ...entries
        .filter(([id]) => id !== currentUserId)
        .map(([id, name]) => ({ value: id, label: name })),
    ]
  }, [applications, currentUserId, t])

  const ownerSelectValue = useMemo(() => {
    if (selectedOwnerParam === ALL_OWNERS) return ALL_OWNERS
    if (currentUserId && selectedOwnerParam === currentUserId) return MINE_OWNER
    return selectedOwnerParam
  }, [selectedOwnerParam, currentUserId])

  const { rankedRows, unrankedRows, filteredCount, totalCpuIdle, totalMemIdle } = useMemo(() => {
    const needle = keyword.trim().toLowerCase()
    const filtered = applications.filter((item) => {
      if (selectedNamespace !== ALL_NAMESPACES && item.namespace !== selectedNamespace) {
        return false
      }
      if (selectedOwnerParam !== ALL_OWNERS && item.owner !== selectedOwnerParam) {
        return false
      }
      if (needle) {
        const matchName = item.applicationName.toLowerCase().includes(needle)
        const matchNs = item.namespace.toLowerCase().includes(needle)
        const matchDesc = (item.description ?? "").toLowerCase().includes(needle)
        const matchOwner = (item.ownerName ?? "").toLowerCase().includes(needle)
        if (!matchName && !matchNs && !matchDesc && !matchOwner) {
          return false
        }
      }
      return true
    })

    const participating: ApplicationResourceUsage[] = []
    const excluded: ApplicationResourceUsage[] = []
    let cpuIdleSum = 0
    let memIdleSum = 0

    for (const item of filtered) {
      const cpuIdle = getIdleCpu(item, mode)
      const memIdle = getIdleMemory(item, mode)
      if (cpuIdle != null) cpuIdleSum += cpuIdle
      if (memIdle != null) memIdleSum += memIdle

      if (canParticipateInRank(item, mode, sortBy)) {
        participating.push(item)
      } else {
        excluded.push(item)
      }
    }

    participating.sort((a, b) => compareRanked(a, b, mode, sortBy, sortDir, clusterCapacity))
    excluded.sort((a, b) => compareUnranked(a, b, clusterCapacity))

    return {
      rankedRows: participating.map<RankedResourceUsage>((item, idx) => ({ ...item, rank: idx + 1 })),
      unrankedRows: excluded.map<RankedResourceUsage>((item) => ({ ...item, rank: null })),
      filteredCount: filtered.length,
      totalCpuIdle: cpuIdleSum,
      totalMemIdle: memIdleSum,
    }
  }, [applications, selectedNamespace, selectedOwnerParam, keyword, mode, sortBy, sortDir, clusterCapacity])

  const handleSelectSort = useCallback(
    (nextKey: ResourceSortKey, toggleIfSame = false) => {
      let nextDir = defaultSortDir(nextKey)
      if (toggleIfSame && nextKey === sortBy) {
        nextDir = sortDir === "asc" ? "desc" : "asc"
      }
      updateParams({
        sort: nextKey === "waste" ? "" : nextKey,
        dir: nextDir === defaultSortDir(nextKey) ? "" : nextDir,
      })
    },
    [sortBy, sortDir, updateParams]
  )

  const handleSearchSubmit = () => {
    const next = searchDraft.trim()
    if (next === keyword) {
      if (selectedEnv) void loadUsage(selectedEnv, range)
      return
    }
    updateParams({ keyword: next })
  }

  const hasClusterCapacity = Boolean(
    clusterCapacity.cpuMillis &&
      clusterCapacity.cpuMillis > 0 &&
      clusterCapacity.memoryBytes &&
      clusterCapacity.memoryBytes > 0
  )

  const columns = useMemo(
    () =>
      getColumns(t, {
        environment: selectedEnv,
        mode,
        sortBy,
        sortDir,
        hasClusterCapacity,
        onSelectSort: handleSelectSort,
        onOpenCharts: (app) =>
          setChartTarget({ namespace: app.namespace, applicationName: app.applicationName }),
        interactiveHeaders: true,
      }),
    [t, selectedEnv, mode, sortBy, sortDir, hasClusterCapacity, handleSelectSort]
  )

  const unrankedColumns = useMemo(
    () =>
      getColumns(t, {
        environment: selectedEnv,
        mode,
        sortBy,
        sortDir,
        hasClusterCapacity,
        onSelectSort: handleSelectSort,
        onOpenCharts: (app) =>
          setChartTarget({ namespace: app.namespace, applicationName: app.applicationName }),
        interactiveHeaders: false,
      }),
    [t, selectedEnv, mode, sortBy, sortDir, hasClusterCapacity, handleSelectSort]
  )

  const drawerInitialRange = range === "7d" ? "24h" : range
  const drawerInitialAggregation = mode === "peak" ? "max" : "avg"
  const drawerNotice = range === "7d" ? t("resources.drawer.rangeCappedNotice") : undefined

  return (
    <ContentPage title={t("resources.title")}>
      <TableForm
        options={
          <div className="flex items-end justify-between gap-4 flex-wrap">
            <div className="flex items-end gap-4 flex-wrap">
              <div className="flex flex-col gap-1.5">
                <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">
                  <Server className="size-4" />
                  {t("resources.filter.environment")}
                </span>
                <SelectWithSearch
                  value={selectedEnv}
                  onValueChange={(env) =>
                    updateParams({ environment: env, namespace: "", owner: "" })
                  }
                  options={environments.map((env) => ({ value: env.name, label: env.name }))}
                  placeholder={t("common.selectEnvironment")}
                  searchPlaceholder={t("common.search")}
                  emptyText={t("common.noResults")}
                  className="w-[180px]"
                />
              </div>

              <div className="flex flex-col gap-1.5">
                <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">
                  <Layers className="size-4" />
                  {t("resources.filter.namespace")}
                </span>
                <SelectWithSearch
                  value={selectedNamespace}
                  onValueChange={(ns) =>
                    updateParams({ namespace: ns === ALL_NAMESPACES ? "" : ns })
                  }
                  options={namespaceOptions}
                  placeholder={t("common.selectNamespace")}
                  searchPlaceholder={t("common.search")}
                  emptyText={t("common.noResults")}
                  className="w-[180px]"
                />
              </div>

              <div className="flex flex-col gap-1.5">
                <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">
                  <User className="size-4" />
                  {t("resources.filter.owner")}
                </span>
                <SelectWithSearch
                  value={ownerSelectValue}
                  onValueChange={(value) => {
                    if (value === ALL_OWNERS) {
                      updateParams({ owner: "" })
                    } else if (value === MINE_OWNER && currentUserId) {
                      updateParams({ owner: currentUserId })
                    } else {
                      updateParams({ owner: value })
                    }
                  }}
                  options={ownerOptions}
                  searchPlaceholder={t("common.search")}
                  emptyText={t("common.noResults")}
                  className="w-[180px]"
                />
              </div>

              <div className="flex flex-col gap-1.5">
                <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">
                  <LayoutGrid className="size-4" />
                  {t("resources.filter.keyword")}
                </span>
                <div className="flex items-center gap-2">
                  <Input
                    value={searchDraft}
                    onChange={(e) => setSearchDraft(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        handleSearchSubmit()
                      }
                    }}
                    placeholder={t("resources.filter.keywordPlaceholder")}
                    className="h-9 w-[200px]"
                  />
                  <Button
                    type="button"
                    variant="outline"
                    className="h-9 cursor-pointer"
                    onClick={handleSearchSubmit}
                  >
                    <Search className="size-4" />
                    {t("common.search")}
                  </Button>
                </div>
              </div>
            </div>

            {selectedEnv && (
              <Button
                type="button"
                variant="outline"
                className="h-9 cursor-pointer"
                disabled={loading}
                onClick={() => void loadUsage(selectedEnv, range)}
              >
                <RefreshCw className={`size-4 ${loading ? "animate-spin" : ""}`} />
                {t("resources.refresh")}
              </Button>
            )}
          </div>
        }
        table={
          envsLoaded && environments.length === 0 ? (
            <div className="rounded-md border py-12 text-center text-sm text-muted-foreground">
              {t("resources.emptyEnv")}
            </div>
          ) : monitoringUnavailable ? (
            <div className="flex flex-col items-center justify-center gap-2 rounded-md border py-12 text-center">
              <Activity className="size-8 text-muted-foreground/60" />
              <p className="text-sm font-medium">{t("resources.notAvailable.title")}</p>
              <p className="max-w-lg text-xs text-muted-foreground">
                {t("resources.notAvailable.desc")}
              </p>
              {adminUser && (
                <p className="max-w-lg text-xs text-muted-foreground">
                  {t("resources.notAvailable.adminHint")}
                </p>
              )}
            </div>
          ) : (
            <div className="space-y-3">
              <div className="flex items-center justify-between gap-4 flex-wrap">
                <div className="flex items-center gap-1.5 text-sm text-muted-foreground flex-wrap">
                  <span>
                    {t("resources.summary.prefix")}{" "}
                    <span className="font-medium text-foreground tabular-nums">{filteredCount}</span>{" "}
                    {t("resources.summary.appsUnit")}
                  </span>
                  <span>·</span>
                  <span>
                    {t("resources.summary.cpuIdle")}{" "}
                    <span className="font-medium text-foreground tabular-nums">
                      {formatCpuCores(totalCpuIdle)}
                    </span>
                  </span>
                  <span>·</span>
                  <span>
                    {t("resources.summary.memoryIdle")}{" "}
                    <span className="font-medium text-foreground tabular-nums">
                      {formatMemoryCompact(totalMemIdle)}
                    </span>
                  </span>
                </div>

                <div className="flex items-center gap-2">
                  <Select
                    value={range}
                    onValueChange={(next) => {
                      if (!next) return
                      updateParams({ range: next === "24h" ? "" : next })
                    }}
                  >
                    <SelectTrigger className="w-[136px] cursor-pointer">
                      <SelectValue>
                        {t(`resources.range.${range}`)}
                      </SelectValue>
                    </SelectTrigger>
                    <SelectContent>
                      {RANGES.map((r) => (
                        <SelectItem key={r} value={r} className="cursor-pointer">
                          {t(`resources.range.${r}`)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>

                  <div className="inline-flex rounded-lg border bg-muted p-0.5 h-9">
                    {(["peak", "avg"] as const).map((option) => (
                      <button
                        key={option}
                        type="button"
                        aria-pressed={mode === option}
                        onClick={() =>
                          updateParams({ mode: option === "peak" ? "" : option })
                        }
                        className={`px-3 py-1 text-sm font-medium rounded-md transition-all cursor-pointer ${
                          mode === option
                            ? "bg-background shadow-sm text-foreground"
                            : "text-muted-foreground hover:text-foreground"
                        }`}
                      >
                        {t(`resources.mode.${option}`)}
                      </button>
                    ))}
                  </div>
                </div>
              </div>

              <DataTable
                columns={columns}
                data={rankedRows}
                loading={loading}
                getRowId={(row) => `${row.namespace}/${row.applicationName}`}
              />

              {!loading && unrankedRows.length > 0 && (
                <Collapsible open={unrankedOpen} onOpenChange={setUnrankedOpen}>
                  <CollapsibleTrigger className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground hover:text-foreground cursor-pointer py-1">
                    <ChevronRight
                      className={`size-3.5 transition-transform ${unrankedOpen ? "rotate-90" : ""}`}
                    />
                    <span>
                      {t("resources.unranked.toggle").replace(
                        "{count}",
                        String(unrankedRows.length)
                      )}
                    </span>
                  </CollapsibleTrigger>
                  <CollapsibleContent className="pt-2">
                    <DataTable
                      columns={unrankedColumns}
                      data={unrankedRows}
                      getRowId={(row) => `unranked:${row.namespace}/${row.applicationName}`}
                    />
                  </CollapsibleContent>
                </Collapsible>
              )}
            </div>
          )
        }
      />

      {chartTarget && selectedEnv && (
        <ApplicationMetricsDrawer
          open={Boolean(chartTarget)}
          onOpenChange={(open) => {
            if (!open) setChartTarget(null)
          }}
          namespace={chartTarget.namespace}
          applicationName={chartTarget.applicationName}
          environment={selectedEnv}
          initialRange={drawerInitialRange}
          initialAggregation={drawerInitialAggregation}
          notice={drawerNotice}
        />
      )}
    </ContentPage>
  )
}
