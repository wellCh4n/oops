"use client"

import { useState, useEffect, useCallback, Suspense } from "react"
import { useRouter, useSearchParams } from "next/navigation"
import Link from "next/link"
import {
  Plus, Power, ExternalLink, RefreshCw, ChevronDown, Layers, LayoutGrid,
} from "lucide-react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs"
import { Skeleton } from "@/components/ui/skeleton"
import { LocalTime } from "@/components/ui/local-time"
import { Collapsible, CollapsibleTrigger, CollapsibleContent } from "@/components/ui/collapsible"
import { AppIdentityMark } from "@/components/app-identity-mark"
import { SelectWithSearch } from "@/components/ui/select-with-search"
import {
  Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription, DialogFooter,
} from "@/components/ui/dialog"
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent,
  AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { ContentPage } from "@/components/content-page"
import { TableForm } from "@/components/ui/table-form"
import { useLanguage } from "@/contexts/language-context"
import { getApplicationBuildConfig, getApplications } from "@/lib/api/applications"
import { ALL_NAMESPACES, useNamespaces } from "@/hooks/use-namespaces"
import { usePolling } from "@/hooks/use-polling"
import { ApplicationEnvironmentSelector } from "@/app/apps/components/application-environment-selector"
import { listIDEs, createIDE, deleteIDE, getDefaultIDEConfig, IDEInstance } from "@/lib/api/ide"
import { Application, ApplicationEnvironment, ApplicationSourceType } from "@/lib/api/types"

const SKELETON_ROWS = [
  { id: "sk-1", titleWidth: "w-32", subtitleWidth: "w-48" },
  { id: "sk-2", titleWidth: "w-40", subtitleWidth: "w-56" },
  { id: "sk-3", titleWidth: "w-28", subtitleWidth: "w-44" },
] as const

function parseIDESearchParams(searchParams: URLSearchParams) {
  // Every filter lives in the URL and nowhere else. `?app=` is a bare name under a
  // concrete namespace and `namespace/name` under the "all" scope.
  const selectedNamespace = searchParams.get("namespace") || ALL_NAMESPACES
  const appParam = searchParams.get("app") ?? ""
  const appSeparator = appParam.indexOf("/")
  const selectedApp = appSeparator >= 0 ? appParam.slice(appSeparator + 1) : appParam
  const appNamespace = appSeparator >= 0 ? appParam.slice(0, appSeparator) : ""
  const urlEnv = searchParams.get("environment") ?? ""
  return { selectedNamespace, selectedApp, appNamespace, urlEnv }
}

function mapAppToOption(app: Application, showNamespace: boolean) {
  return {
    value: app.id,
    label: showNamespace ? `${app.name} (${app.namespace})` : app.name,
    namespace: app.namespace,
    name: app.name,
    icon: <AppIdentityMark seed={app} />,
  }
}

function formatSettingsJson(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

export default function IDEPage() {
  return (
    <Suspense>
      <IDEPageContent />
    </Suspense>
  )
}

function IDEPageContent() {
  const searchParams = useSearchParams()
  const router = useRouter()
  const { t } = useLanguage()
  const { namespaces } = useNamespaces()

  const { selectedNamespace, selectedApp, appNamespace, urlEnv } = parseIDESearchParams(searchParams)

  const updateParams = useCallback((updates: Record<string, string>) => {
    const params = new URLSearchParams(searchParams.toString())
    Object.entries(updates).forEach(([key, value]) => {
      if (value) params.set(key, value)
      else params.delete(key)
    })
    const query = params.toString()
    router.replace(query ? `/ides?${query}` : "/ides")
  }, [router, searchParams])

  const [applications, setApplications] = useState<Application[]>([])
  const [environments, setEnvironments] = useState<ApplicationEnvironment[]>([])
  const [ides, setIdes] = useState<IDEInstance[]>([])
  const [loading, setLoading] = useState(false)
  const [sourceType, setSourceType] = useState<ApplicationSourceType>("GIT")
  const [deleteTarget, setDeleteTarget] = useState<IDEInstance | null>(null)

  const selectedApplication = applications.find(
    (app) => app.name === selectedApp && (!appNamespace || app.namespace === appNamespace)
  )
  const selectedAppValue = selectedApplication?.id ?? selectedApp
  // The concrete namespace of the selected application: the scope itself unless
  // that is "all", in which case the URL carries it alongside the app name.
  const activeNamespace = selectedNamespace === ALL_NAMESPACES
    ? (appNamespace || selectedApplication?.namespace || "")
    : selectedNamespace
  // An environment the URL names is used if this app has it; otherwise the first
  // one, without rewriting the URL — only the user's own choice is written back.
  const activeEnv = environments.some((environment) => environment.environment === urlEnv)
    ? urlEnv
    : (environments[0]?.environment ?? "")

  // The application dropdown's options. Nothing is auto-selected: with no app in
  // the URL the user picks one.
  useEffect(() => {
    let cancelled = false
    const loadApps = async () => {
      try {
        const res = await getApplications(selectedNamespace)
        if (!cancelled) {
          setApplications(res.data?.data ?? [])
        }
      } catch {
        if (!cancelled) {
          toast.error(t("apps.fetchError"))
        }
      }
    }
    loadApps()
    return () => {
      cancelled = true
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedNamespace])

  const sourceTypeKey = `${activeNamespace}/${selectedApp}`
  const [sourceTypeQuery, setSourceTypeQuery] = useState(sourceTypeKey)
  if (sourceTypeKey !== sourceTypeQuery) {
    setSourceTypeQuery(sourceTypeKey)
    setSourceType("GIT")
  }

  useEffect(() => {
    if (!activeNamespace || !selectedApp) {
      return
    }
    let cancelled = false
    getApplicationBuildConfig(activeNamespace, selectedApp)
      .then((res) => {
        if (!cancelled) {
          setSourceType(res.data?.sourceType || "GIT")
        }
      })
      .catch(() => {
        if (!cancelled) {
          setSourceType("GIT")
        }
      })
    return () => {
      cancelled = true
    }
  }, [activeNamespace, selectedApp])

  const fetchIDEs = useCallback(async (): Promise<boolean> => {
    if (!activeNamespace || !selectedApp || !activeEnv) return true
    setLoading(true)
    try {
      const res = await listIDEs(activeNamespace, selectedApp, activeEnv)
      setIdes(res.data ?? [])
      return true
    } catch {
      toast.error(t("ide.fetchError"))
      return false
    } finally {
      setLoading(false)
    }
  }, [activeNamespace, selectedApp, activeEnv, t])

  const [idesEnv, setIdesEnv] = useState(activeEnv)
  if (activeEnv !== idesEnv) {
    setIdesEnv(activeEnv)
    if (!activeEnv) {
      setIdes([])
    }
  }

  useEffect(() => {
    if (!activeEnv) return
    void (async () => {
      await fetchIDEs()
    })()
  }, [activeEnv, fetchIDEs])

  const hasPendingIDEs = ides.some((ide) => !ide.ready)

  usePolling(fetchIDEs, {
    intervalMs: 5000,
    enabled: hasPendingIDEs && Boolean(activeNamespace && selectedApp && activeEnv),
    immediate: false,
    resetKey: `${activeNamespace}:${selectedApp}:${activeEnv}`,
  })

  return (
    <ContentPage title={t("nav.ide")}>
      <TableForm
        options={
          <IDEFilterBar
            namespaces={namespaces}
            applications={applications}
            selectedNamespace={selectedNamespace}
            selectedAppValue={selectedAppValue}
            onNamespaceChange={(namespace) =>
              updateParams({ namespace: namespace === ALL_NAMESPACES ? "" : namespace, app: "", environment: "" })
            }
            onAppChange={(appValue) => updateParams({ app: appValue, environment: "" })}
          />
        }
        table={
          !selectedApp ? (
            <div className="py-16 text-center text-muted-foreground text-sm border rounded-md border-dashed">
              {t("ide.page.selectAppHint")}
            </div>
          ) : (
            <IDEListSection
              activeNamespace={activeNamespace}
              selectedApp={selectedApp}
              activeEnv={activeEnv}
              environments={environments}
              ides={ides}
              loading={loading}
              sourceType={sourceType}
              onEnvChange={(env) => updateParams({ environment: env })}
              onEnvironmentsLoaded={setEnvironments}
              onRefresh={fetchIDEs}
              onRequestDelete={setDeleteTarget}
            />
          )
        }
      />

      <DeleteIDEDialog
        target={deleteTarget}
        namespace={activeNamespace}
        applicationName={selectedApp}
        environment={activeEnv}
        onClose={() => setDeleteTarget(null)}
        onDeleted={fetchIDEs}
      />
    </ContentPage>
  )
}

interface IDEFilterBarProps {
  namespaces: Array<{ id: string; name: string }>
  applications: Application[]
  selectedNamespace: string
  selectedAppValue: string
  onNamespaceChange: (namespace: string) => void
  onAppChange: (appValue: string) => void
}

function IDEFilterBar({
  namespaces,
  applications,
  selectedNamespace,
  selectedAppValue,
  onNamespaceChange,
  onAppChange,
}: IDEFilterBarProps) {
  const { t } = useLanguage()
  const showNamespace = selectedNamespace === ALL_NAMESPACES

  return (
    <div className="flex items-center gap-4 flex-wrap">
      <div className="flex flex-col gap-1.5">
        <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">
          <Layers className="size-4" />{t("apps.namespaceFilter")}
        </span>
        <SelectWithSearch
          value={selectedNamespace}
          // Changing the scope drops the app and env filters: they belonged to the old one.
          onValueChange={onNamespaceChange}
          options={[
            { value: ALL_NAMESPACES, label: t("common.allNamespaces") },
            ...namespaces.map((ns) => ({ value: ns.id, label: ns.name })),
          ]}
          placeholder={t("common.selectNamespace")}
          searchPlaceholder={t("common.search")}
          emptyText={t("common.noResults")}
          className="w-[200px]"
        />
      </div>
      <div className="flex flex-col gap-1.5">
        <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">
          <LayoutGrid className="size-4" />{t("apps.appNameFilter")}
        </span>
        <SelectWithSearch
          value={selectedAppValue}
          onOptionSelect={(option) => {
            if (!option.namespace || !option.name) return
            const appValue = showNamespace ? `${option.namespace}/${option.name}` : option.name
            // The environment belongs to the app, so changing app resets it.
            onAppChange(appValue)
          }}
          options={applications.map((app) => mapAppToOption(app, showNamespace))}
          onSearch={async (query) => {
            const res = await getApplications(selectedNamespace, query || undefined, 1, 20)
            return (res.data?.data ?? []).map((app) => mapAppToOption(app, showNamespace))
          }}
          placeholder={t("ide.page.selectApp")}
          searchPlaceholder={t("common.search")}
          emptyText={t("common.noResults")}
          className="w-[200px]"
        />
      </div>
    </div>
  )
}

interface IDEListSectionProps {
  activeNamespace: string
  selectedApp: string
  activeEnv: string
  environments: ApplicationEnvironment[]
  ides: IDEInstance[]
  loading: boolean
  sourceType: ApplicationSourceType
  onEnvChange: (env: string) => void
  onEnvironmentsLoaded: (envs: ApplicationEnvironment[]) => void
  onRefresh: () => void
  onRequestDelete: (ide: IDEInstance) => void
}

function IDEListSection({
  activeNamespace,
  selectedApp,
  activeEnv,
  environments,
  ides,
  loading,
  sourceType,
  onEnvChange,
  onEnvironmentsLoaded,
  onRefresh,
  onRequestDelete,
}: IDEListSectionProps) {
  const { t } = useLanguage()
  const hasSelection = Boolean(activeNamespace && selectedApp && activeEnv)

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <ApplicationEnvironmentSelector
            namespace={activeNamespace}
            applicationName={selectedApp}
            value={activeEnv}
            onValueChange={onEnvChange}
            onEnvironmentsLoaded={onEnvironmentsLoaded}
          />
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={onRefresh}
            disabled={loading || !hasSelection}
          >
            <RefreshCw className={`size-4 ${loading ? "animate-spin" : ""}`} />
            {t("pipelines.refresh")}
          </Button>
          <CreateIDEDialog
            namespace={activeNamespace}
            applicationName={selectedApp}
            environment={activeEnv}
            sourceType={sourceType}
            disabled={!hasSelection || sourceType !== "GIT"}
            onCreated={onRefresh}
          />
        </div>
      </div>

      {sourceType !== "GIT" && (
        <div className="rounded-md border border-dashed px-3 py-2 text-sm text-muted-foreground">
          {t("ide.zipUnsupportedDesc")}
        </div>
      )}

      <IDEListBody
        activeNamespace={activeNamespace}
        selectedApp={selectedApp}
        activeEnv={activeEnv}
        hasEnvironments={environments.length > 0}
        ides={ides}
        loading={loading}
        onRequestDelete={onRequestDelete}
      />
    </div>
  )
}

interface IDEListBodyProps {
  activeNamespace: string
  selectedApp: string
  activeEnv: string
  hasEnvironments: boolean
  ides: IDEInstance[]
  loading: boolean
  onRequestDelete: (ide: IDEInstance) => void
}

function IDEListBody({
  activeNamespace,
  selectedApp,
  activeEnv,
  hasEnvironments,
  ides,
  loading,
  onRequestDelete,
}: IDEListBodyProps) {
  const { t } = useLanguage()

  if (!activeEnv) {
    if (!hasEnvironments) return null
    return (
      <div className="py-8 text-center text-muted-foreground text-sm border rounded-md border-dashed">
        {t("apps.envSelector.noEnv")}
      </div>
    )
  }

  if (loading) {
    return (
      <div className="space-y-2">
        {SKELETON_ROWS.map((row) => (
          <div key={row.id} className="flex items-center justify-between rounded-md border px-3 py-2">
            <div className="flex items-center gap-2">
              <Skeleton className="size-2 rounded-full" />
              <div className="flex flex-col gap-1">
                <Skeleton className={`h-4 ${row.titleWidth}`} />
                <Skeleton className={`h-3 ${row.subtitleWidth}`} />
              </div>
            </div>
            <Skeleton className="size-8" />
          </div>
        ))}
      </div>
    )
  }

  if (ides.length === 0) {
    return (
      <div className="py-8 text-center text-muted-foreground text-sm border rounded-md border-dashed">
        {t("ide.empty")}
      </div>
    )
  }

  return (
    <div className="space-y-2">
      {ides.map((ide) => (
        <IDEInstanceRow
          key={ide.id}
          ide={ide}
          activeNamespace={activeNamespace}
          selectedApp={selectedApp}
          activeEnv={activeEnv}
          onRequestDelete={onRequestDelete}
        />
      ))}
    </div>
  )
}

interface IDEInstanceRowProps {
  ide: IDEInstance
  activeNamespace: string
  selectedApp: string
  activeEnv: string
  onRequestDelete: (ide: IDEInstance) => void
}

function IDEInstanceRow({
  ide,
  activeNamespace,
  selectedApp,
  activeEnv,
  onRequestDelete,
}: IDEInstanceRowProps) {
  const { t } = useLanguage()
  // The detail page wants the concrete namespace and bare app name, not this
  // page's scope filter, which under "all" spells the app as `namespace/name`.
  const detailHref = ide.ready
    ? `/ides/${ide.id}?namespace=${encodeURIComponent(activeNamespace)}&app=${encodeURIComponent(selectedApp)}&environment=${encodeURIComponent(activeEnv)}`
    : "#"

  return (
    <div className="flex items-center justify-between rounded-md border px-3 py-2 text-sm">
      <div className="flex items-center gap-2 min-w-0">
        <span
          className={`shrink-0 size-2 rounded-full ${ide.ready ? "bg-success" : "bg-warning animate-pulse"}`}
          title={ide.ready ? t("ide.statusReady") : t("ide.statusPending")}
        />
        <div className="flex flex-col gap-0.5 min-w-0">
          <div className="flex items-center gap-1.5 min-w-0">
            <Link
              href={detailHref}
              className={`font-mono text-sm truncate ${ide.ready ? "text-primary hover:underline cursor-pointer" : "text-muted-foreground cursor-not-allowed pointer-events-none"}`}
            >
              {ide.name}
            </Link>
            {ide.ready && (
              <a
                href={`${ide.https ? "https" : "http"}://${ide.host}`}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={ide.host}
                className="shrink-0 text-muted-foreground hover:text-primary"
                onClick={(e) => e.stopPropagation()}
              >
                <ExternalLink className="size-3" />
              </a>
            )}
          </div>
          <span className="text-xs text-muted-foreground">
            {ide.id !== ide.name && <>{ide.id} · </>}
            {ide.createdAt && <LocalTime value={ide.createdAt} />}
          </span>
        </div>
      </div>
      <Button
        variant="ghost"
        size="icon"
        aria-label={t("ide.deleteConfirmBtn")}
        className="text-destructive hover:text-destructive shrink-0"
        onClick={() => onRequestDelete(ide)}
      >
        <Power className="size-4" />
      </Button>
    </div>
  )
}

interface CreateIDEDialogProps {
  namespace: string
  applicationName: string
  environment: string
  sourceType: ApplicationSourceType
  disabled: boolean
  onCreated: () => void
}

function CreateIDEDialog({
  namespace,
  applicationName,
  environment,
  sourceType,
  disabled,
  onCreated,
}: CreateIDEDialogProps) {
  const { t } = useLanguage()
  const [open, setOpen] = useState(false)
  const [name, setName] = useState("")
  const [branch, setBranch] = useState("")
  const [settings, setSettings] = useState("")
  const [envVars, setEnvVars] = useState("")
  const [extensions, setExtensions] = useState("")
  const [creating, setCreating] = useState(false)
  const [configLoading, setConfigLoading] = useState(false)

  const handleOpen = async () => {
    if (!namespace || !applicationName || !environment) return
    if (sourceType !== "GIT") {
      toast.error(t("ide.zipUnsupported"))
      return
    }
    setOpen(true)
    setConfigLoading(true)
    try {
      const res = await getDefaultIDEConfig(namespace, applicationName, environment)
      setSettings(formatSettingsJson(res.data?.settings ?? ""))
      setEnvVars(res.data?.env ?? "")
      setExtensions(res.data?.extensions ?? "")
    } catch {
      toast.error(t("ide.fetchError"))
    } finally {
      setConfigLoading(false)
    }
  }

  const handleCreate = async () => {
    if (!namespace || !applicationName || !environment) return
    if (sourceType !== "GIT") {
      toast.error(t("ide.zipUnsupported"))
      return
    }
    setCreating(true)
    try {
      await createIDE(namespace, applicationName, environment, {
        name: name.trim() || undefined,
        branch: branch.trim() || undefined,
        settings,
        env: envVars,
        extensions,
      })
      toast.success(t("ide.createSuccess"))
      setOpen(false)
      setBranch("")
      setName("")
      onCreated()
    } catch {
      toast.error(t("ide.createError"))
    } finally {
      setCreating(false)
    }
  }

  return (
    <>
      <Button size="sm" onClick={handleOpen} disabled={disabled}>
        <Plus className="size-4" />
        {t("ide.create")}
      </Button>

      <Dialog
        open={open}
        onOpenChange={(nextOpen) => {
          setOpen(nextOpen)
          if (!nextOpen) {
            setBranch("")
            setName("")
          }
        }}
      >
        <DialogContent className="w-[80vw] grid-cols-1">
          <DialogHeader>
            <DialogTitle>{t("ide.create")}</DialogTitle>
            <DialogDescription>{applicationName}</DialogDescription>
          </DialogHeader>
          <div className="space-y-3 min-w-0">
            <Input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t("ide.namePlaceholder")}
            />
            <Input
              value={branch}
              onChange={(e) => setBranch(e.target.value)}
              placeholder={t("ide.branchPlaceholder")}
            />
            <Collapsible>
              <CollapsibleTrigger className="flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground [&[data-state=open]>svg]:rotate-180">
                <ChevronDown className="size-4 transition-transform duration-200" />
                {t("ide.advancedConfig")}
              </CollapsibleTrigger>
              <CollapsibleContent className="mt-2 min-w-0">
                {configLoading ? (
                  <Skeleton className="h-52 w-full" />
                ) : (
                  <Tabs defaultValue="env">
                    <TabsList className="w-full">
                      <TabsTrigger value="env" className="flex-1 cursor-pointer">{t("ide.tabEnv")}</TabsTrigger>
                      <TabsTrigger value="extensions" className="flex-1 cursor-pointer">{t("ide.tabExtensions")}</TabsTrigger>
                      <TabsTrigger value="settings" className="flex-1 cursor-pointer">{t("ide.tabSettings")}</TabsTrigger>
                    </TabsList>
                    <TabsContent value="env">
                      <Textarea
                        value={envVars}
                        onChange={(e) => setEnvVars(e.target.value)}
                        placeholder="KEY=VALUE"
                        className="h-40 w-full font-mono text-sm resize-none break-all"
                      />
                    </TabsContent>
                    <TabsContent value="extensions">
                      <Textarea
                        value={extensions}
                        onChange={(e) => setExtensions(e.target.value)}
                        placeholder="anthropic.claude-code"
                        className="h-40 w-full font-mono text-sm resize-none break-all"
                      />
                    </TabsContent>
                    <TabsContent value="settings">
                      <Textarea
                        value={settings}
                        onChange={(e) => setSettings(e.target.value)}
                        placeholder="{}"
                        className="h-40 w-full font-mono text-sm resize-none break-all"
                      />
                    </TabsContent>
                  </Tabs>
                )}
              </CollapsibleContent>
            </Collapsible>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setOpen(false)} disabled={creating}>
              {t("common.cancel")}
            </Button>
            <Button onClick={handleCreate} disabled={creating || configLoading}>
              {creating ? t("ide.creating") : t("common.create")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}

interface DeleteIDEDialogProps {
  target: IDEInstance | null
  namespace: string
  applicationName: string
  environment: string
  onClose: () => void
  onDeleted: () => void
}

function DeleteIDEDialog({
  target,
  namespace,
  applicationName,
  environment,
  onClose,
  onDeleted,
}: DeleteIDEDialogProps) {
  const { t } = useLanguage()
  const [confirmText, setConfirmText] = useState("")
  const [deleting, setDeleting] = useState(false)

  const handleDelete = async () => {
    if (!namespace || !applicationName || !environment || !target) return
    setDeleting(true)
    try {
      await deleteIDE(namespace, applicationName, target.id, environment)
      toast.success(t("ide.deleteSuccess"))
      setConfirmText("")
      onClose()
      onDeleted()
    } catch {
      toast.error(t("ide.deleteError"))
    } finally {
      setDeleting(false)
    }
  }

  return (
    <AlertDialog
      open={!!target}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          setConfirmText("")
          onClose()
        }
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("ide.deleteConfirmTitle")}</AlertDialogTitle>
          <AlertDialogDescription>{t("ide.deleteConfirmDesc")}</AlertDialogDescription>
        </AlertDialogHeader>
        <Input
          value={confirmText}
          onChange={(e) => setConfirmText(e.target.value)}
          placeholder={t("ide.deleteConfirmPlaceholder")}
          className="mt-2"
        />
        <AlertDialogFooter>
          <AlertDialogCancel disabled={deleting}>{t("common.cancel")}</AlertDialogCancel>
          <AlertDialogAction
            onClick={handleDelete}
            disabled={deleting || confirmText.toUpperCase() !== "OK"}
            className="!bg-destructive !text-destructive-foreground hover:!bg-destructive/90"
          >
            {deleting ? t("ide.deleting") : t("ide.deleteConfirmBtn")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
