
"use client"

import { Suspense, useState, useEffect, useEffectEvent } from "react"
import Link from "next/link"
import { useParams } from "next/navigation"
import { Button } from "@/components/ui/button"
import { ApplicationForm } from "@/app/apps/application-form"
import {
  getApplication,
  getApplicationBuildConfig,
  getApplicationRuntimeSpec,
  getApplicationService,
  getApplicationExpertConfig
} from "@/lib/api/applications"
import {
  Application,
  ApplicationBuildConfig,
  ApplicationRuntimeSpec,
  ApplicationServiceConfig,
  ApplicationExpertConfig
} from "@/lib/api/types"
import { toast } from "sonner"
import { useLanguage } from "@/contexts/language-context"
import { ContentPage } from "@/components/content-page"
import { AppDetailNav } from "@/app/apps/components/app-detail-nav"
import { useRecentAppStore } from "@/store/recent-app"

export default function EditAppPage() {
  const params = useParams()
  const namespace = params.namespace as string
  const name = params.name as string

  const [application, setApplication] = useState<Application | null>(null)
  const [buildConfig, setBuildConfig] = useState<ApplicationBuildConfig | undefined>(undefined)
  const [runtimeSpec, setRuntimeSpec] = useState<ApplicationRuntimeSpec | undefined>(undefined)
  const [serviceConfig, setServiceConfig] = useState<ApplicationServiceConfig | undefined>(undefined)
  const [expertConfig, setExpertConfig] = useState<ApplicationExpertConfig | undefined>(undefined)
  
  const [loading, setLoading] = useState(true)
  const [fetchFailed, setFetchFailed] = useState(false)
  const [reloadTick, setReloadTick] = useState(0)
  const { t } = useLanguage()
  const rememberApp = useRecentAppStore((state) => state.remember)

  const appKey = `${namespace}/${name}`
  const [trackedAppKey, setTrackedAppKey] = useState(appKey)
  if (appKey !== trackedAppKey) {
    setTrackedAppKey(appKey)
    setLoading(true)
    setFetchFailed(false)
    setApplication(null)
    setBuildConfig(undefined)
    setRuntimeSpec(undefined)
    setServiceConfig(undefined)
    setExpertConfig(undefined)
  }

  const notifyFetchError = useEffectEvent(() => {
    toast.error(t("apps.detail.fetchError"))
  })

  useEffect(() => {
    let cancelled = false
    const fetchApp = async () => {
      try {
        const [appRes, buildConfigRes, runtimeSpecRes, serviceRes, expertRes] = await Promise.all([
          getApplication(namespace, name),
          getApplicationBuildConfig(namespace, name),
          getApplicationRuntimeSpec(namespace, name),
          getApplicationService(namespace, name),
          getApplicationExpertConfig(namespace, name),
        ])
        if (cancelled) return

        if (
          !appRes.success ||
          !buildConfigRes.success ||
          !runtimeSpecRes.success ||
          !serviceRes.success ||
          !expertRes.success
        ) {
          setFetchFailed(true)
          notifyFetchError()
          return
        }

        setFetchFailed(false)
        if (appRes.data) {
          setApplication(appRes.data)
          rememberApp({
            namespace: appRes.data.namespace,
            name: appRes.data.name,
            description: appRes.data.description,
            ownerName: appRes.data.ownerName,
            icon: appRes.data.icon,
          })
        }
        
        if (buildConfigRes.data) {
            setBuildConfig(buildConfigRes.data)
        }

        if (runtimeSpecRes.data) {
            setRuntimeSpec(runtimeSpecRes.data)
        }

        if (serviceRes.data) {
            setServiceConfig(serviceRes.data)
        }

        if (expertRes.data) {
            setExpertConfig(expertRes.data)
        }

      } catch (error) {
        if (cancelled) return
        console.error("Failed to fetch application:", error)
        setFetchFailed(true)
        notifyFetchError()
      } finally {
        if (!cancelled) {
          setLoading(false)
        }
      }
    }
    fetchApp()
    return () => {
      cancelled = true
    }
  }, [namespace, name, rememberApp, reloadTick])

  if (!loading && !application) {
    return (
      <ContentPage title={name}>
        <div className="flex flex-col items-start gap-3">
          <p className="text-sm text-muted-foreground">
            {fetchFailed ? t("apps.detail.fetchError") : t("apps.detail.notFound")}
          </p>
          <div className="flex items-center gap-2">
            {fetchFailed && (
              <Button
                type="button"
                variant="default"
                size="sm"
                onClick={() => {
                  setLoading(true)
                  setFetchFailed(false)
                  setReloadTick((tick) => tick + 1)
                }}
              >
                {t("common.refresh")}
              </Button>
            )}
            <Button variant="outline" size="sm" render={<Link href="/apps" />}>
              {t("nav.apps")}
            </Button>
          </div>
        </div>
      </ContentPage>
    )
  }

  return (
    <ContentPage
      title={application?.name ?? name}
      actions={<AppDetailNav namespace={namespace} name={name} active="edit" />}
    >
      <Suspense fallback={null}>
        <ApplicationForm
          key={`${namespace}/${name}`}
          loading={loading}
          initialData={application ?? undefined}
          initialBuildConfig={buildConfig}
          initialRuntimeSpec={runtimeSpec}
          initialServiceConfig={serviceConfig}
          initialExpertConfig={expertConfig}
        />
      </Suspense>
    </ContentPage>
  )
}
