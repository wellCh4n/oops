"use client"

import { useCallback, useEffect, useMemo, useState } from "react"
import { toast } from "sonner"
import { Server } from "lucide-react"
import { fetchEnvironments } from "@/lib/api/environments"
import { fetchNodeMetrics, fetchNodes, setNodeSchedulable } from "@/lib/api/nodes"
import { Environment, NodeMetric, NodeStatus } from "@/lib/api/types"
import { useIsAdmin } from "@/hooks/use-client-auth"
import { SelectWithSearch } from "@/components/ui/select-with-search"
import { DataTable } from "@/components/ui/data-table"
import { ContentPage } from "@/components/content-page"
import { TableForm } from "@/components/ui/table-form"
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent,
  AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { useLanguage } from "@/contexts/language-context"
import { usePolling } from "@/hooks/use-polling"
import { getColumns } from "./columns"

export default function NodesPage() {
  const [environments, setEnvironments] = useState<Environment[]>([])
  const [selectedEnv, setSelectedEnv] = useState("")
  const [nodes, setNodes] = useState<NodeStatus[]>([])
  const [metricsByNode, setMetricsByNode] = useState<Record<string, NodeMetric>>({})
  const [metricsPendingCount, setMetricsPendingCount] = useState(0)
  const metricsLoading = metricsPendingCount > 0
  const [loading, setLoading] = useState(false)
  const [pendingNode, setPendingNode] = useState<NodeStatus | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const canManage = useIsAdmin()
  const { t } = useLanguage()

  const loadNodes = useMemo(
    () => async (env: string) => {
      if (!env) return
      setLoading(true)
      try {
        const res = await fetchNodes(env)
        setNodes(res.data ?? [])
      } catch {
        toast.error(t("nodes.fetchError"))
        setNodes([])
      } finally {
        setLoading(false)
      }
    },
    [t]
  )

  const loadMetrics = useCallback(
    async (signal?: AbortSignal): Promise<boolean> => {
      if (!selectedEnv) {
        setMetricsByNode({})
        return true
      }
      setMetricsPendingCount((count) => count + 1)
      try {
        const res = await fetchNodeMetrics(selectedEnv, signal)
        if (signal?.aborted) return true
        const map: Record<string, NodeMetric> = {}
        for (const metric of res.data ?? []) {
          map[metric.nodeName] = metric
        }
        setMetricsByNode(map)
        return true
      } catch {
        if (signal?.aborted) return true
        setMetricsByNode({})
        return false
      } finally {
        setMetricsPendingCount((count) => Math.max(0, count - 1))
      }
    },
    [selectedEnv]
  )

  const [metricsEnv, setMetricsEnv] = useState(selectedEnv)
  if (selectedEnv !== metricsEnv) {
    setMetricsEnv(selectedEnv)
    setMetricsByNode({})
  }

  // metrics-server samples roughly every 15s, matching the pod status page.
  usePolling(({ signal }) => loadMetrics(signal), {
    intervalMs: 15_000,
    enabled: Boolean(selectedEnv),
    resetKey: selectedEnv,
  })

  const columns = useMemo(
    () =>
      getColumns(t, {
        canManage,
        onToggleSchedulable: (node) => setPendingNode(node),
        metricsByNode,
        onRefreshMetrics: () => {
          void loadMetrics()
        },
        metricsLoading,
      }),
    [t, canManage, metricsByNode, loadMetrics, metricsLoading]
  )

  useEffect(() => {
    let cancelled = false
    void (async () => {
      try {
        const res = await fetchEnvironments()
        if (cancelled) return
        const envs = res.data ?? []
        setEnvironments(envs)
        if (envs.length > 0) {
          setSelectedEnv(envs[0].name)
        }
      } catch {
        if (!cancelled) {
          toast.error(t("nodes.fetchEnvError"))
        }
      }
    })()
    return () => {
      cancelled = true
    }
  }, [t])

  useEffect(() => {
    void (async () => {
      await loadNodes(selectedEnv)
    })()
  }, [selectedEnv, loadNodes])

  const confirmToggle = async () => {
    if (!pendingNode) return
    const nextSchedulable = !pendingNode.schedulable
    setSubmitting(true)
    try {
      await setNodeSchedulable(selectedEnv, pendingNode.name, nextSchedulable)
      toast.success(nextSchedulable ? t("nodes.uncordonSuccess") : t("nodes.cordonSuccess"))
      setPendingNode(null)
      await loadNodes(selectedEnv)
    } catch {
      toast.error(t("nodes.updateError"))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <ContentPage title={t("nodes.title")}>
      <TableForm
        options={
          <div className="flex flex-col gap-1.5">
            <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5"><Server className="size-4" />{t("common.environment")}</span>
            <SelectWithSearch
              value={selectedEnv}
              onValueChange={setSelectedEnv}
              options={environments.map((env) => ({ value: env.name, label: env.name }))}
              placeholder={t("common.selectEnvironment")}
              searchPlaceholder={t("common.search")}
              emptyText={t("common.noResults")}
              className="w-[220px]"
            />
          </div>
        }
        table={
          <DataTable
            columns={columns}
            data={nodes}
            loading={loading}
            getRowId={(row) => row.name}
          />
        }
      />

      <AlertDialog open={!!pendingNode} onOpenChange={(open) => { if (!open) setPendingNode(null) }}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {pendingNode?.schedulable ? t("nodes.cordonConfirmTitle") : t("nodes.uncordonConfirmTitle")}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {(pendingNode?.schedulable ? t("nodes.cordonConfirmDesc") : t("nodes.uncordonConfirmDesc"))
                .replace("{name}", pendingNode?.name ?? "")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={submitting} className="cursor-pointer">{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction disabled={submitting} onClick={(e) => { e.preventDefault(); void confirmToggle() }} className="cursor-pointer">
              {t("common.confirm")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </ContentPage>
  )
}
