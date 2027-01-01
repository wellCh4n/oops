"use client"

import { Application, ApplicationBuildConfig, ApplicationRuntimeSpec as ApplicationRuntimeSpecType, ApplicationServiceConfig, ApplicationExpertConfig as ApplicationExpertConfigType } from "@/lib/api/types"
import { useRouter, usePathname, useSearchParams } from "next/navigation"
import { RefObject, Suspense, useEffect, useMemo, useRef, useState } from "react"
import { useIsAdmin, useUserId } from "@/hooks/use-client-auth"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { ApplicationBasicInfo } from "./components/application-basic-info"
import { ApplicationBuildInfo } from "./components/application-build-info"
import { ApplicationRuntimeSpec } from "./components/application-runtime-spec"
import { ApplicationConfigInfo } from "./components/application-config-info"
import { ApplicationServiceInfo } from "./components/application-service-info"
import { ApplicationExpertConfig } from "./components/application-expert-config"
import { ApplicationDangerZone } from "./components/application-danger-zone"
import { Skeleton } from "@/components/ui/skeleton"
import { useLanguage } from "@/contexts/language-context"
import { ApplicationEditorTabSkeleton } from "./components/application-editor-skeleton"
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { ApplicationTabHandle } from "./components/application-tab-handle"

interface ApplicationFormProps {
  loading?: boolean
  initialData?: Application
  initialBuildConfig?: ApplicationBuildConfig
  initialRuntimeSpec?: ApplicationRuntimeSpecType
  initialServiceConfig?: ApplicationServiceConfig
  initialExpertConfig?: ApplicationExpertConfigType
}

type ApplicationTab =
  | "app-info"
  | "build-config"
  | "runtime-spec"
  | "service-info"
  | "config-info"
  | "expert-config"
  | "danger-zone"

interface ApplicationFormState {
  application?: Application
  buildConfig?: ApplicationBuildConfig
  runtimeSpec?: ApplicationRuntimeSpecType
  serviceConfig?: ApplicationServiceConfig
  expertConfig?: ApplicationExpertConfigType
}

const DEFAULT_TAB: ApplicationTab = "app-info"
const VALID_TABS = new Set<ApplicationTab>([
  "app-info",
  "build-config",
  "runtime-spec",
  "service-info",
  "config-info",
  "expert-config",
  "danger-zone",
])


function resolveApplicationTab(rawTab: string | null): ApplicationTab {
  return rawTab && VALID_TABS.has(rawTab as ApplicationTab)
    ? rawTab as ApplicationTab
    : DEFAULT_TAB
}

function canViewDangerZone(
  loading: boolean | undefined,
  owner: string | undefined,
  admin: boolean,
  currentUserId: string | null
): boolean {
  if (loading) {
    return false
  }
  return admin || (!!owner && owner === currentUserId)
}

function ApplicationTabsHeader({
  loading,
  canSeeDangerZone,
  t,
}: {
  loading?: boolean
  canSeeDangerZone: boolean
  t: (key: string) => string
}) {
  if (loading) {
    return (
      <TabsList>
        <Skeleton className="h-7 w-16 rounded-sm mx-1" />
        <Skeleton className="h-7 w-20 rounded-sm mx-1" />
        <Skeleton className="h-7 w-20 rounded-sm mx-1" />
        <Skeleton className="h-7 w-20 rounded-sm mx-1" />
        <Skeleton className="h-7 w-20 rounded-sm mx-1" />
        <Skeleton className="h-7 w-20 rounded-sm mx-1" />
        <Skeleton className="h-7 w-20 rounded-sm mx-1" />
      </TabsList>
    )
  }

  return (
    <TabsList>
      <TabsTrigger value="app-info" className="px-6 cursor-pointer">{t("apps.tab.appInfo")}</TabsTrigger>
      <TabsTrigger value="build-config" className="px-6 cursor-pointer">{t("apps.tab.buildConfig")}</TabsTrigger>
      <TabsTrigger value="service-info" className="px-6 cursor-pointer">{t("apps.tab.serviceConfig")}</TabsTrigger>
      <TabsTrigger value="runtime-spec" className="px-6 cursor-pointer">{t("apps.tab.runtimeSpec")}</TabsTrigger>
      <TabsTrigger value="config-info" className="px-6 cursor-pointer">{t("apps.tab.configMgmt")}</TabsTrigger>
      <TabsTrigger value="expert-config" className="px-6 cursor-pointer">{t("apps.tab.expertConfig")}</TabsTrigger>
      {canSeeDangerZone && (
        <TabsTrigger value="danger-zone" className="px-6 cursor-pointer data-active:bg-destructive data-active:text-white dark:data-active:border-destructive">{t("apps.tab.dangerZone")}</TabsTrigger>
      )}
    </TabsList>
  )
}

function ApplicationTabPanel({
  value,
  loading,
  children,
}: {
  value: ApplicationTab
  loading?: boolean
  children: React.ReactNode
}) {
  return (
    <TabsContent value={value}>
      {loading ? <ApplicationEditorTabSkeleton /> : children}
    </TabsContent>
  )
}

function UnsavedChangesDialog({
  open,
  savingBeforeLeave,
  onCancel,
  onDiscard,
  onSave,
  t,
}: {
  open: boolean
  savingBeforeLeave: boolean
  onCancel: () => void
  onDiscard: () => void
  onSave: () => void
  t: (key: string) => string
}) {
  return (
    <AlertDialog
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen && !savingBeforeLeave) {
          onCancel()
        }
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("apps.unsaved.title")}</AlertDialogTitle>
          <AlertDialogDescription>{t("apps.unsaved.desc")}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={savingBeforeLeave}>{t("common.cancel")}</AlertDialogCancel>
          <Button type="button" variant="outline" onClick={onDiscard} disabled={savingBeforeLeave}>
            {t("apps.unsaved.discard")}
          </Button>
          <Button type="button" onClick={onSave} disabled={savingBeforeLeave}>
            {savingBeforeLeave ? t("common.saving") : t("common.save")}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

export function ApplicationForm(props: ApplicationFormProps) {
  return (
    <Suspense fallback={null}>
      <ApplicationFormContent {...props} />
    </Suspense>
  )
}

function ApplicationFormContent({
  loading,
  initialData,
  initialBuildConfig,
  initialRuntimeSpec,
  initialServiceConfig,
  initialExpertConfig
}: ApplicationFormProps) {
  const router = useRouter()
  const pathname = usePathname()
  const searchParams = useSearchParams()
  const currentTab = resolveApplicationTab(searchParams.get("tab"))
  const { t } = useLanguage()
  const admin = useIsAdmin()
  const currentUserId = useUserId()

  const canSeeDangerZone = canViewDangerZone(loading, initialData?.owner, admin, currentUserId)

  const pendingTabRef = useRef<ApplicationTab | null>(null)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [savingBeforeLeave, setSavingBeforeLeave] = useState(false)
  const [formStateOverrides, setFormStateOverrides] = useState<Partial<ApplicationFormState>>({})
  const basicInfoRef = useRef<ApplicationTabHandle>(null)
  const buildInfoRef = useRef<ApplicationTabHandle>(null)
  const runtimeSpecRef = useRef<ApplicationTabHandle>(null)
  const serviceInfoRef = useRef<ApplicationTabHandle>(null)
  const configInfoRef = useRef<ApplicationTabHandle>(null)
  const expertConfigRef = useRef<ApplicationTabHandle>(null)

  const formState = useMemo<ApplicationFormState>(() => ({
    application: initialData,
    buildConfig: initialBuildConfig,
    runtimeSpec: initialRuntimeSpec,
    serviceConfig: initialServiceConfig,
    expertConfig: initialExpertConfig,
    ...formStateOverrides,
  }), [
    formStateOverrides,
    initialBuildConfig,
    initialData,
    initialRuntimeSpec,
    initialServiceConfig,
    initialExpertConfig,
  ])

  const tabHandles = useMemo<Record<ApplicationTab, RefObject<ApplicationTabHandle | null>>>(() => ({
    "app-info": basicInfoRef,
    "build-config": buildInfoRef,
    "runtime-spec": runtimeSpecRef,
    "service-info": serviceInfoRef,
    "config-info": configInfoRef,
    "expert-config": expertConfigRef,
    "danger-zone": { current: null },
  }), [])

  const updateFormState = (patch: Partial<ApplicationFormState>) => {
    setFormStateOverrides((current) => ({
      ...current,
      ...patch,
    }))
  }

  const navigateToTab = (value: ApplicationTab) => {
    const params = new URLSearchParams(searchParams.toString())
    params.set("tab", value)
    router.push(`${pathname}?${params.toString()}`)
  }

  useEffect(() => {
    if (!loading && currentTab === "danger-zone" && !canSeeDangerZone) {
      navigateToTab(DEFAULT_TAB)
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [loading, canSeeDangerZone])

  const resetPendingNavigation = () => {
    pendingTabRef.current = null
    setConfirmOpen(false)
  }

  const handleTabChange = (value: string) => {
    if (!VALID_TABS.has(value as ApplicationTab) || value === currentTab) {
      return
    }

    const nextTab = value as ApplicationTab
    const currentTabHandle = tabHandles[currentTab]?.current
    if (currentTabHandle?.hasUnsavedChanges()) {
      pendingTabRef.current = nextTab
      setConfirmOpen(true)
      return
    }

    navigateToTab(nextTab)
  }

  const handleDiscardAndLeave = () => {
    const nextTab = pendingTabRef.current
    if (!nextTab) {
      return
    }

    resetPendingNavigation()
    navigateToTab(nextTab)
  }

  const handleSaveAndLeave = async () => {
    const currentTabHandle = tabHandles[currentTab]?.current
    const nextTab = pendingTabRef.current
    if (!currentTabHandle || !nextTab) {
      resetPendingNavigation()
      return
    }

    setSavingBeforeLeave(true)
    let saved = false
    try {
      saved = await currentTabHandle.save()
    } finally {
      setSavingBeforeLeave(false)
    }

    if (!saved) {
      return
    }

    resetPendingNavigation()
    navigateToTab(nextTab)
  }

  return (
    <div className="space-y-6 w-full">
      <Tabs value={currentTab} onValueChange={handleTabChange} className="w-full">
        <div className="flex items-center justify-between">
          <ApplicationTabsHeader loading={loading} canSeeDangerZone={canSeeDangerZone} t={t} />
        </div>

        <ApplicationTabPanel value="app-info" loading={loading}>
          <ApplicationBasicInfo
            ref={basicInfoRef}
            initialData={formState.application}
            onSaved={(nextApplication) => updateFormState({ application: nextApplication })}
          />
        </ApplicationTabPanel>

        <ApplicationTabPanel value="build-config" loading={loading}>
          <ApplicationBuildInfo
            ref={buildInfoRef}
            initialBuildConfig={formState.buildConfig}
            applicationName={formState.application?.name}
            namespace={formState.application?.namespace}
            onSaved={(nextBuildConfig) => updateFormState({ buildConfig: nextBuildConfig })}
          />
        </ApplicationTabPanel>

        <ApplicationTabPanel value="service-info" loading={loading}>
          <ApplicationServiceInfo
            ref={serviceInfoRef}
            initialServiceConfig={formState.serviceConfig}
            applicationName={formState.application?.name}
            namespace={formState.application?.namespace}
            onSaved={(nextServiceConfig) => updateFormState({ serviceConfig: nextServiceConfig })}
          />
        </ApplicationTabPanel>

        <ApplicationTabPanel value="runtime-spec" loading={loading}>
          <ApplicationRuntimeSpec
            ref={runtimeSpecRef}
            initialRuntimeSpec={formState.runtimeSpec}
            applicationId={formState.application?.id}
            applicationName={formState.application?.name}
            namespace={formState.application?.namespace}
            onSaved={(nextRuntimeSpec) => updateFormState({ runtimeSpec: nextRuntimeSpec })}
          />
        </ApplicationTabPanel>

        <ApplicationTabPanel value="config-info" loading={loading}>
          <ApplicationConfigInfo
            ref={configInfoRef}
            applicationName={formState.application?.name}
            namespace={formState.application?.namespace}
          />
        </ApplicationTabPanel>

        <ApplicationTabPanel value="expert-config" loading={loading}>
          <ApplicationExpertConfig
            ref={expertConfigRef}
            initialExpertConfig={formState.expertConfig}
            applicationName={formState.application?.name}
            namespace={formState.application?.namespace}
            onSaved={(nextExpertConfig) => updateFormState({ expertConfig: nextExpertConfig })}
          />
        </ApplicationTabPanel>

        {canSeeDangerZone && (
          <TabsContent value="danger-zone" className="rounded-md border border-destructive/30 bg-background p-4">
            <ApplicationDangerZone
              namespace={formState.application?.namespace ?? ""}
              name={formState.application?.name ?? ""}
            />
          </TabsContent>
        )}
      </Tabs>

      <UnsavedChangesDialog
        open={confirmOpen}
        savingBeforeLeave={savingBeforeLeave}
        onCancel={resetPendingNavigation}
        onDiscard={handleDiscardAndLeave}
        onSave={() => { void handleSaveAndLeave() }}
        t={t}
      />
    </div>
  )
}
