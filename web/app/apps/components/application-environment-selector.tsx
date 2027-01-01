"use client"

import { useState, useEffect } from "react"
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { ApplicationEnvironment } from "@/lib/api/types"
import { getApplicationEnvironments } from "@/lib/api/applications"
import { toast } from "sonner"
import { Server, ExternalLink } from "lucide-react"
import { useLanguage } from "@/contexts/language-context"
import Link from "next/link"

interface ApplicationEnvironmentSelectorProps {
  namespace?: string
  applicationName?: string
  value?: string
  onValueChange?: (value: string) => void
  onEnvironmentsLoaded?: (envs: ApplicationEnvironment[]) => void
  onLoadingChange?: (loading: boolean) => void
  children?: React.ReactNode
  className?: string
}

export function ApplicationEnvironmentSelector({
  namespace,
  applicationName,
  value,
  onValueChange,
  onEnvironmentsLoaded,
  onLoadingChange,
  children,
  className,
}: ApplicationEnvironmentSelectorProps) {
  const [environments, setEnvironments] = useState<ApplicationEnvironment[]>([])
  const selectorKey = namespace && applicationName ? `${namespace}/${applicationName}` : null
  const [loadedSelectorKey, setLoadedSelectorKey] = useState<string | null>(null)
  const isLoading = Boolean(selectorKey && loadedSelectorKey !== selectorKey)
  const { t } = useLanguage()

  useEffect(() => {
    let cancelled = false
    const loadEnvironments = async () => {
      if (!namespace || !applicationName || !selectorKey) {
        onLoadingChange?.(false)
        return
      }

      onLoadingChange?.(true)
      try {
        const res = await getApplicationEnvironments(namespace, applicationName)
        if (cancelled) return
        if (res.data) {
          setEnvironments(res.data)
          onEnvironmentsLoaded?.(res.data)
        }
      } catch (error) {
        if (cancelled) return
        console.error(error)
        toast.error(t("apps.envSelector.fetchError"))
      } finally {
        if (!cancelled) {
          setLoadedSelectorKey(selectorKey)
          onLoadingChange?.(false)
        }
      }
    }
    loadEnvironments()
    return () => {
      cancelled = true
    }
  }, [namespace, applicationName, selectorKey]) // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <Tabs value={value ?? ""} onValueChange={onValueChange} className={className}>
      <div className="flex items-center gap-2">
        <span className="flex items-center gap-1 text-sm text-muted-foreground whitespace-nowrap"><Server className="size-3.5" />{t("apps.envSelector.label")}</span>
        {isLoading ? null : environments.length === 0 ? (
          <div className="text-sm text-muted-foreground px-3 py-1.5 border rounded-md border-dashed">
            {t("apps.publish.noEnvPrefix")}
            <Link
              href={`/apps/${namespace}/${applicationName}?tab=app-info`}
              className="inline-flex items-center gap-0.5 text-primary ml-1 mr-1"
            >
              <span className="hover:underline">{t("apps.publish.noEnvLink")}</span>
              <ExternalLink className="size-3" />
            </Link>
            {t("apps.publish.noEnvSuffix")}
          </div>
        ) : (
          <TabsList className="justify-start h-auto flex-wrap">
            {environments.map((env) => (
              <TabsTrigger
                key={env.environment}
                value={env.environment}
                className="px-6 cursor-pointer"
              >
                {env.environment}
              </TabsTrigger>
            ))}
          </TabsList>
        )}
      </div>

      {children}
    </Tabs>
  )
}
