"use client"

import { useCallback, useEffect, useState } from "react"
import dynamic from "next/dynamic"
const Editor = dynamic(() => import("@monaco-editor/react"), { ssr: false })
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { useTheme } from "next-themes"
import { getApplicationResources } from "@/lib/api/applications"
import { ApplicationResource } from "@/lib/api/types"
import { useLanguage } from "@/contexts/language-context"

/**
 * Loads the application's live Kubernetes manifests for one environment.
 * Fetches on mount and whenever the target changes; `reload` refetches on demand.
 */
export function useApplicationResources(namespace?: string, applicationName?: string, environment?: string) {
  const [resources, setResources] = useState<ApplicationResource[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState(false)

  const reload = useCallback(async () => {
    if (!namespace || !applicationName || !environment) return
    setLoading(true)
    setError(false)
    try {
      const res = await getApplicationResources(namespace, applicationName, environment)
      setResources(res.data ?? [])
    } catch {
      setError(true)
      setResources([])
    } finally {
      setLoading(false)
    }
  }, [namespace, applicationName, environment])

  useEffect(() => {
    void (async () => {
      await reload()
    })()
  }, [reload])

  return { resources, loading, error, reload }
}

interface ApplicationResourceViewerProps {
  environment?: string
  resources: ApplicationResource[]
  loading: boolean
  error: boolean
  /** Stretch the editor to fill the parent's height instead of a fixed 480px. */
  fill?: boolean
}

function buildActiveKindContent(resources: ApplicationResource[], effectiveKind: string): string {
  return resources
    .filter((resource) => resource.kind === effectiveKind)
    .map((resource) => `# ===== ${resource.name} =====\n${resource.data.trimEnd()}`)
    .join("\n---\n")
}

function ResourceViewerBody({
  error,
  loading,
  hasResources,
  fill,
  editorTheme,
  path,
  content,
  t,
}: {
  error: boolean
  loading: boolean
  hasResources: boolean
  fill: boolean
  editorTheme: string
  path: string
  content: string
  t: (key: string) => string
}) {
  if (error) {
    return <div className="px-3 py-6 text-sm text-muted-foreground text-center">{t("apps.status.resourcesError")}</div>
  }
  if (loading) {
    return <div className="px-3 py-6 text-sm text-muted-foreground text-center">{t("common.loading")}</div>
  }
  if (!hasResources) {
    return <div className="px-3 py-6 text-sm text-muted-foreground text-center">{t("apps.status.resourcesEmpty")}</div>
  }

  return (
    <div className={fill ? "min-h-0 flex-1" : "h-[480px]"}>
      <Editor
        height="100%"
        defaultLanguage="yaml"
        theme={editorTheme}
        path={path}
        value={content}
        options={{
          readOnly: true,
          minimap: { enabled: false },
          lineNumbers: "on",
          scrollBeyondLastLine: false,
          automaticLayout: true,
          padding: { top: 10 },
        }}
      />
    </div>
  )
}

/** Read-only YAML view of the resources, one tab per Kubernetes kind. */
export function ApplicationResourceViewer({ environment, resources, loading, error, fill = false }: ApplicationResourceViewerProps) {
  const { t } = useLanguage()
  const { resolvedTheme } = useTheme()
  const editorTheme = resolvedTheme === "dark" ? "vs-dark" : "vs"
  const [activeKind, setActiveKind] = useState<string>("")

  const kinds = Array.from(new Set(resources.map((resource) => resource.kind)))
  // Fall back to the first kind when the selection is stale (first load, or a refetch that dropped it).
  const effectiveKind = kinds.includes(activeKind) ? activeKind : (kinds[0] ?? "")
  const activeContent = buildActiveKindContent(resources, effectiveKind)

  return (
    <Tabs value={effectiveKind} onValueChange={setActiveKind} className={fill ? "h-full min-h-0 w-full gap-2" : "w-full"}>
      {kinds.length > 0 && (
        <TabsList className="h-auto flex-wrap">
          {kinds.map((kind) => (
            <TabsTrigger key={kind} value={kind} className="cursor-pointer">{kind}</TabsTrigger>
          ))}
        </TabsList>
      )}
      <div className={fill ? "flex min-h-0 flex-1 flex-col overflow-hidden rounded-md border" : "border rounded-md overflow-hidden"}>
        <ResourceViewerBody
          error={error}
          loading={loading}
          hasResources={resources.length > 0}
          fill={fill}
          editorTheme={editorTheme}
          path={`${environment}/${effectiveKind}`}
          content={activeContent}
          t={t}
        />
      </div>
    </Tabs>
  )
}
