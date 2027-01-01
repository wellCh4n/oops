"use client"

import { useState, useEffect, useCallback, Suspense } from "react"
import { useRouter, useSearchParams } from "next/navigation"
import { DataTable } from "@/components/ui/data-table"
import { getPipelinesInScope, stopPipeline, deployPipeline, rollbackPipeline, getCurrentImage } from "@/lib/api/pipelines"
import { getApplications, getApplicationEnvironments } from "@/lib/api/applications"
import { fetchEnvironments } from "@/lib/api/environments"
import { usePageSize, usePreferences } from "@/contexts/preferences-context"
import { Pipeline, Application } from "@/lib/api/types"
import { getPipelineColumns } from "./columns"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { RotateCcw, Layers, LayoutGrid, Server, User } from "lucide-react"
import { AppIdentityMark } from "@/components/app-identity-mark"
import { SelectWithSearch } from "@/components/ui/select-with-search"
import { Pagination } from "@/components/ui/pagination"
import { LocalTime } from "@/components/ui/local-time"
import { ContentPage } from "@/components/content-page"
import { TableForm } from "@/components/ui/table-form"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { useLanguage } from "@/contexts/language-context"
import { ALL_NAMESPACES, useNamespaces } from "@/hooks/use-namespaces"

// The application dropdown's "no filter" entry. Real options use application ids, so this
// cannot collide with one.
const ALL_APPS = "all"

const ROLLBACK_TIME_FORMAT: Intl.DateTimeFormatOptions = {
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
}

function parseAppParam(appParam: string): { selectedApp: string; appNamespace: string } {
  const separator = appParam.indexOf("/")
  if (separator < 0) {
    return { selectedApp: appParam, appNamespace: "" }
  }
  return {
    selectedApp: appParam.slice(separator + 1),
    appNamespace: appParam.slice(0, separator),
  }
}

function toAppOption(app: Application, showNamespace: boolean) {
  return {
    value: app.id,
    label: showNamespace ? `${app.name} (${app.namespace})` : app.name,
    namespace: app.namespace,
    name: app.name,
    icon: <AppIdentityMark seed={app} />,
  }
}

interface PipelinesFilterBarProps {
  namespaces: Array<{ id: string; name: string }>
  selectedNamespace: string
  selectedAppValue: string
  applications: Application[]
  effectiveEnv: string
  environments: string[]
  mine: boolean
  loading: boolean
  onUpdateParams: (updates: Record<string, string>) => void
  onSetMine: (mine: boolean) => void
  onRefresh: () => void
  t: (key: string) => string
}

function PipelinesFilterBar({
  namespaces,
  selectedNamespace,
  selectedAppValue,
  applications,
  effectiveEnv,
  environments,
  mine,
  loading,
  onUpdateParams,
  onSetMine,
  onRefresh,
  t,
}: PipelinesFilterBarProps) {
  const isAllNamespaces = selectedNamespace === ALL_NAMESPACES

  const handleAppOptionSelect = (option: { value: string; namespace?: string; name?: string }) => {
    if (option.value === ALL_APPS) {
      onUpdateParams({ app: "", environment: "", page: "1" })
      return
    }
    if (!option.namespace || !option.name) return
    const appValue = isAllNamespaces ? `${option.namespace}/${option.name}` : option.name
    // The environment belongs to the app, so changing app resets it.
    onUpdateParams({ app: appValue, environment: "", page: "1" })
  }

  const handleAppSearch = async (query: string) => {
    const res = await getApplications(selectedNamespace, query || undefined, 1, 20)
    const found = (res.data?.data ?? []).map((app) => toAppOption(app, isAllNamespaces))
    return query ? found : [{ value: ALL_APPS, label: t("pipelines.allApps") }, ...found]
  }

  return (
    <div className="flex items-end justify-between flex-wrap gap-4">
      <div className="flex items-center gap-4 flex-wrap">
        <div className="flex flex-col gap-1.5">
          <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5"><Layers className="size-4" />{t("pipelines.nsLabel")}</span>
          <SelectWithSearch
            value={selectedNamespace}
            // Changing the scope drops the app and env filters: they belonged to the old one.
            onValueChange={(namespace: string) => onUpdateParams({ namespace: namespace === ALL_NAMESPACES ? "" : namespace, app: "", environment: "", page: "1" })}
            options={[{ value: ALL_NAMESPACES, label: t("common.allNamespaces") }, ...namespaces.map(ns => ({ value: ns.id, label: ns.name }))]}
            placeholder={t("pipelines.selectNs")}
            searchPlaceholder={t("common.search")}
            emptyText={t("common.noResults")}
            className="w-[200px]"
          />
        </div>
        <div className="flex flex-col gap-1.5">
          <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5"><LayoutGrid className="size-4" />{t("pipelines.appLabel")}</span>
          <SelectWithSearch
            value={selectedAppValue}
            onOptionSelect={handleAppOptionSelect}
            options={[{ value: ALL_APPS, label: t("pipelines.allApps") }, ...applications.map((app) => toAppOption(app, isAllNamespaces))]}
            // The dropdown re-runs this with an empty query as soon as it opens and shows
            // the result in place of `options`, so the "all" entry has to be in it too or
            // it vanishes a moment after opening.
            onSearch={handleAppSearch}
            placeholder={t("pipelines.allApps")}
            searchPlaceholder={t("common.search")}
            emptyText={t("common.noResults")}
            className="w-[200px]"
          />
        </div>
        <div className="flex flex-col gap-1.5">
          <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5"><Server className="size-4" />{t("pipelines.envLabel")}</span>
          <SelectWithSearch
            value={effectiveEnv}
            onValueChange={(env: string) => onUpdateParams({ environment: env === "all" ? "" : env, page: "1" })}
            options={[{ value: "all", label: t("pipelines.allEnv") }, ...environments.map(env => ({ value: env, label: env }))]}
            placeholder={t("pipelines.selectEnv")}
            searchPlaceholder={t("common.search")}
            emptyText={t("common.noResults")}
            className="w-[200px]"
          />
        </div>
        <div className="flex flex-col gap-1.5">
          <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5"><User className="size-4" />{t("pipelines.operatorFilter")}</span>
          <div className="inline-flex rounded-lg border bg-muted p-0.5 h-9">
            {[true, false].map((mineOption) => (
              <button
                key={String(mineOption)}
                type="button"
                onClick={() => {
                  onSetMine(mineOption)
                  onUpdateParams({ mine: mineOption ? "true" : "false", page: "1" })
                }}
                className={`px-3 py-1 text-sm font-medium rounded-md transition-all cursor-pointer ${
                  mine === mineOption
                    ? "bg-background shadow-sm text-foreground"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                {mineOption ? t("pipelines.operatorMine") : t("pipelines.operatorAll")}
              </button>
            ))}
          </div>
        </div>
      </div>
      <Button variant="outline" onClick={onRefresh} disabled={loading}>
        <RotateCcw className={`size-4 ${loading ? 'animate-spin' : ''}`} />
        {t("pipelines.refresh")}
      </Button>
    </div>
  )
}

function DeployPipelineDialog({
  target,
  onClose,
  onConfirm,
  t,
}: {
  target: Pipeline | null
  onClose: () => void
  onConfirm: () => void
  t: (key: string) => string
}) {
  return (
    <AlertDialog open={!!target} onOpenChange={(open) => { if (!open) onClose() }}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("pipelines.confirmTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {t("pipelines.confirmDescPrefix")}<strong>{target?.environment}</strong>{t("pipelines.confirmDescSuffix")}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
          <AlertDialogAction onClick={onConfirm}>{t("pipelines.confirm")}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

function StopPipelineDialog({
  target,
  stopping,
  onClose,
  onConfirm,
  t,
}: {
  target: Pipeline | null
  stopping: boolean
  onClose: () => void
  onConfirm: () => void
  t: (key: string) => string
}) {
  return (
    <AlertDialog open={!!target} onOpenChange={(open) => { if (!open && !stopping) onClose() }}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("pipelines.stopConfirmTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {target?.status === "PAUSED"
              ? t("pipelines.stopPausedConfirmDesc")
              : t("pipelines.stopConfirmDesc")}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={stopping}>{t("common.cancel")}</AlertDialogCancel>
          <Button onClick={onConfirm} disabled={stopping}>
            {stopping ? t("pipelines.stopping") : t("pipelines.stopConfirm")}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

function RollbackPipelineDialog({
  target,
  rolling,
  onClose,
  onConfirm,
  t,
}: {
  target: Pipeline | null
  rolling: boolean
  onClose: () => void
  onConfirm: () => void
  t: (key: string) => string
}) {
  return (
    <AlertDialog open={!!target} onOpenChange={(open) => { if (!open && !rolling) onClose() }}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("pipelines.rollbackConfirmTitle")}</AlertDialogTitle>
          <AlertDialogDescription>{t("pipelines.rollbackConfirmDesc")}</AlertDialogDescription>
        </AlertDialogHeader>
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 rounded-md border bg-muted/40 p-3 text-sm">
          <dt className="text-muted-foreground">{t("pipelines.rollback.namespace")}</dt>
          <dd className="font-medium break-all">{target?.namespace}</dd>
          <dt className="text-muted-foreground">{t("pipelines.rollback.application")}</dt>
          <dd className="font-medium break-all">{target?.applicationName}</dd>
          <dt className="text-muted-foreground">{t("pipelines.rollback.environment")}</dt>
          <dd className="font-medium break-all">{target?.environment}</dd>
          <dt className="text-muted-foreground">{t("pipelines.rollback.image")}</dt>
          <dd className="font-medium break-all">{target?.artifact}</dd>
          <dt className="text-muted-foreground">{t("pipelines.rollback.publishedAt")}</dt>
          <dd className="font-medium">
            <LocalTime value={target?.createdTime} options={ROLLBACK_TIME_FORMAT} />
          </dd>
        </dl>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={rolling}>{t("common.cancel")}</AlertDialogCancel>
          <Button onClick={onConfirm} disabled={rolling}>
            {rolling ? t("pipelines.rolling") : t("pipelines.rollbackConfirm")}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

export default function PipelinesPage() {
  return (
    <Suspense>
      <PipelinesContent />
    </Suspense>
  )
}

function usePipelineApplications(selectedNamespace: string, fetchErrorMessage: string): Application[] {
  const [applications, setApplications] = useState<Application[]>([])

  // The application dropdown's options. Nothing is auto-selected: with no app in
  // the URL the list simply spans the whole scope.
  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const res = await getApplications(selectedNamespace)
        if (!cancelled) {
          setApplications(res.data?.data ?? [])
        }
      } catch {
        if (!cancelled) {
          toast.error(fetchErrorMessage)
          setApplications([])
        }
      }
    }
    load()
    return () => {
      cancelled = true
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedNamespace])

  return applications
}

function usePipelineEnvironments(activeNamespace: string, selectedApp: string): string[] {
  const [environments, setEnvironments] = useState<string[]>([])

  // The environment dropdown's options: the selected app's environments, or every
  // configured environment when the list spans applications.
  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        if (selectedApp && activeNamespace) {
          const res = await getApplicationEnvironments(activeNamespace, selectedApp)
          if (cancelled) return
          setEnvironments((res.data ?? []).reduce<string[]>((acc, environment) => {
            if (environment.environment) acc.push(environment.environment)
            return acc
          }, []))
        } else {
          const res = await fetchEnvironments()
          if (cancelled) return
          setEnvironments((res.data ?? []).map((environment) => environment.name))
        }
      } catch {
        if (!cancelled) {
          setEnvironments([])
        }
      }
    }
    load()
    return () => {
      cancelled = true
    }
  }, [activeNamespace, selectedApp])

  return environments
}

function useCurrentPipelineId(activeNamespace: string, selectedApp: string, effectiveEnv: string): string | null {
  const [currentPipelineId, setCurrentPipelineId] = useState<string | null>(null)
  // Load the current live image to highlight which pipeline is deployed.
  // Only meaningful when a concrete environment is selected.
  const currentImageKey = `${activeNamespace ?? ""}/${selectedApp ?? ""}/${effectiveEnv}`
  const [currentImageQuery, setCurrentImageQuery] = useState(currentImageKey)
  if (currentImageKey !== currentImageQuery) {
    setCurrentImageQuery(currentImageKey)
    setCurrentPipelineId(null)
  }

  useEffect(() => {
    if (!activeNamespace || !selectedApp || effectiveEnv === "all") {
      return
    }
    let cancelled = false
    const load = async () => {
      try {
        const res = await getCurrentImage(activeNamespace, selectedApp, effectiveEnv)
        if (cancelled) return
        const image = res.data
        setCurrentPipelineId(image ? image.split(":").pop() ?? null : null)
      } catch {
        if (!cancelled) {
          setCurrentPipelineId(null)
        }
      }
    }
    load()
    return () => {
      cancelled = true
    }
  }, [activeNamespace, selectedApp, effectiveEnv])

  return currentPipelineId
}

function PipelinesContent() {
  const router = useRouter()
  const searchParams = useSearchParams()
  const { t } = useLanguage()
  const { namespaces } = useNamespaces()

  // Every filter lives in the URL and nowhere else. `?app=` is a bare name under a
  // concrete namespace and `namespace/name` under the "all" scope, so a shared link
  // still says which application it meant.
  const selectedNamespace = searchParams.get("namespace") || ALL_NAMESPACES
  const { selectedApp, appNamespace } = parseAppParam(searchParams.get("app") ?? "")
  const selectedEnv = searchParams.get("environment") ?? ""

  // "Mine / all", mirroring the application list's owner filter: the URL wins, the
  // remembered preference fills in on a first visit and is then written to the URL.
  const mineUrl = searchParams.get("mine")
  const { operatorMine: minePref, setOperatorMine: setMine } = usePreferences()
  const mine = mineUrl !== null ? mineUrl !== "false" : minePref

  const [pipelines, setPipelines] = useState<Pipeline[]>([])
  const [loading, setLoading] = useState(false)
  const [totalPages, setTotalPages] = useState(0)
  const [total, setTotal] = useState(0)
  const [deployTarget, setDeployTarget] = useState<Pipeline | null>(null)
  const [stopTarget, setStopTarget] = useState<Pipeline | null>(null)
  const [stopping, setStopping] = useState(false)
  const [rollbackTarget, setRollbackTarget] = useState<Pipeline | null>(null)
  const [rolling, setRolling] = useState(false)

  const page = Number(searchParams.get("page") ?? "1")
  const { size, rememberSize } = usePageSize(searchParams.get("size"))
  // An absent environment means "no filter" here, which this page spells "all".
  const effectiveEnv = selectedEnv || "all"

  const applications = usePipelineApplications(selectedNamespace, t("pipelines.fetchAppsError"))
  const selectedApplication = applications.find(
    (app) => app.name === selectedApp && (!appNamespace || app.namespace === appNamespace)
  )
  const selectedAppValue = selectedApplication?.id ?? (selectedApp || ALL_APPS)
  // The concrete namespace of the selected application: the scope itself unless
  // that is "all", in which case the URL carries it alongside the app name.
  const activeNamespace = selectedNamespace === ALL_NAMESPACES
    ? (appNamespace || selectedApplication?.namespace || "")
    : selectedNamespace

  const environments = usePipelineEnvironments(activeNamespace, selectedApp)
  const currentPipelineId = useCurrentPipelineId(activeNamespace, selectedApp, effectiveEnv)

  const updateParams = useCallback((updates: Record<string, string>) => {
    const params = new URLSearchParams(searchParams.toString())
    Object.entries(updates).forEach(([k, v]) => {
      if (v) params.set(k, v)
      else params.delete(k)
    })
    router.replace(`/pipelines?${params.toString()}`)
  }, [router, searchParams])

  useEffect(() => {
    if (mineUrl === null) {
      const params = new URLSearchParams(searchParams.toString())
      params.set("mine", minePref ? "true" : "false")
      window.history.replaceState(null, "", `/pipelines?${params.toString()}`)
    }
  }, [mineUrl, minePref, searchParams])

  // Fetch pipelines. With an application selected the scope narrows to its own
  // namespace, so two same-named applications in different namespaces never mix.
  const fetchPipelines = useCallback(async () => {
    setLoading(true)
    try {
      const scope = selectedApp && activeNamespace ? activeNamespace : selectedNamespace
      const res = await getPipelinesInScope(scope, { app: selectedApp, environment: effectiveEnv, mine }, page, size)
      if (res.data) {
        setPipelines(res.data.data)
        setTotalPages(res.data.totalPages)
        setTotal(res.data.total)
      }
    } catch {
      toast.error(t("pipelines.fetchError"))
    } finally {
      setLoading(false)
    }
  }, [selectedNamespace, activeNamespace, selectedApp, effectiveEnv, mine, page, size, t])

  useEffect(() => {
    void (async () => {
      await fetchPipelines()
    })()
  }, [fetchPipelines])

  const handleStop = (pipeline: Pipeline) => {
    setStopTarget(pipeline)
  }

  const confirmStop = async () => {
    if (!stopTarget) return
    setStopping(true)
    try {
      await stopPipeline(stopTarget.namespace, stopTarget.applicationName, stopTarget.id)
      toast.success(t("pipelines.stopSuccess"))
      fetchPipelines()
    } catch {
      toast.error(t("pipelines.stopError"))
    } finally {
      setStopping(false)
      setStopTarget(null)
    }
  }

  const handleDeploy = (pipeline: Pipeline) => {
    setDeployTarget(pipeline)
  }

  const handleRollback = (pipeline: Pipeline) => {
    setRollbackTarget(pipeline)
  }

  const confirmRollback = async () => {
    if (!rollbackTarget) return
    setRolling(true)
    try {
      await rollbackPipeline(rollbackTarget.namespace, rollbackTarget.applicationName, rollbackTarget.id)
      toast.success(t("pipelines.rollbackSuccess"))
      fetchPipelines()
    } catch {
      toast.error(t("pipelines.rollbackError"))
    } finally {
      setRolling(false)
      setRollbackTarget(null)
    }
  }

  const confirmDeploy = async () => {
    if (!deployTarget) return
    try {
      await deployPipeline(deployTarget.namespace, deployTarget.applicationName, deployTarget.id)
      toast.success(t("pipelines.deploySuccess"))
      fetchPipelines()
    } catch {
      toast.error(t("pipelines.deployError"))
    } finally {
      setDeployTarget(null)
    }
  }

  return (
    <ContentPage title={t("pipelines.title")}>
      <TableForm
        options={
          <PipelinesFilterBar
            namespaces={namespaces}
            selectedNamespace={selectedNamespace}
            selectedAppValue={selectedAppValue}
            applications={applications}
            effectiveEnv={effectiveEnv}
            environments={environments}
            mine={mine}
            loading={loading}
            onUpdateParams={updateParams}
            onSetMine={setMine}
            onRefresh={fetchPipelines}
            t={t}
          />
        }
        table={
          <>
            <div className="overflow-x-auto">
              <DataTable
                // Rollback needs the live version to compare against, which is only looked up
                // once an application and a concrete environment are selected.
                columns={getPipelineColumns(t, handleStop, handleDeploy, handleRollback, currentPipelineId, !!selectedApp && effectiveEnv !== "all", !selectedApp)}
                data={pipelines}
                loading={loading}
              />
            </div>
            <Pagination
              page={page}
              totalPages={totalPages}
              total={total}
              onPageChange={(next) => updateParams({ page: String(next) })}
              size={size}
              onSizeChange={(next) => {
                rememberSize(next)
                updateParams({ size: String(next), page: "1" })
              }}
              loading={loading}
            />
          </>
        }
      />
      <DeployPipelineDialog
        target={deployTarget}
        onClose={() => setDeployTarget(null)}
        onConfirm={confirmDeploy}
        t={t}
      />
      <StopPipelineDialog
        target={stopTarget}
        stopping={stopping}
        onClose={() => setStopTarget(null)}
        onConfirm={confirmStop}
        t={t}
      />
      <RollbackPipelineDialog
        target={rollbackTarget}
        rolling={rolling}
        onClose={() => setRollbackTarget(null)}
        onConfirm={confirmRollback}
        t={t}
      />
    </ContentPage>
  )
}
