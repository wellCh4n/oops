"use client"

import { useState, useEffect, useMemo, useCallback, Suspense } from "react"
import { Plus, Search, Layers, LayoutGrid, User } from "lucide-react"
import { Button } from "@/components/ui/button"
import { toast } from "sonner"
import { DataTable } from "@/components/ui/data-table"
import { applicationKey, getColumns } from "./columns"
import { ActiveDeployment, Application } from "@/lib/api/types"
import { getActiveDeployments, getApplications } from "@/lib/api/applications"
import { useRouter, useSearchParams } from "next/navigation"
import { SelectWithSearch } from "@/components/ui/select-with-search"
import { Pagination } from "@/components/ui/pagination"
import { Input } from "@/components/ui/input"
import { ApplicationCreateDialog } from "./components/application-create-dialog"
import { ContentPage } from "@/components/content-page"
import { TableForm } from "@/components/ui/table-form"
import { useLanguage } from "@/contexts/language-context"
import { ALL_NAMESPACES, useNamespaces } from "@/hooks/use-namespaces"
import { usePolling } from "@/hooks/use-polling"
import { usePageSize, usePreferences } from "@/contexts/preferences-context"

// How often the "deploying" marks refresh. Only the deployment lookup is re-fetched — the
// applications themselves do not change on this cadence.
const DEPLOYING_POLL_INTERVAL_MS = 5000

export default function AppsPage() {
  return (
    <Suspense>
      <AppsContent />
    </Suspense>
  )
}

function AppsContent() {
  const router = useRouter()
  const searchParams = useSearchParams()

  const { namespaces } = useNamespaces()
  // The namespace filter lives in the URL and nowhere else: absent means every namespace.
  const selectedNamespace = searchParams.get("namespace") || ALL_NAMESPACES
  // The keyword lives in the URL too, so coming back from an application lands on the same
  // search. The input holds a draft that only reaches the URL when the search is submitted.
  const keyword = searchParams.get("keyword") ?? ""

  const [searchQuery, setSearchQuery] = useState(keyword)
  const [loading, setLoading] = useState(false)
  const [applications, setApplications] = useState<Application[]>([])
  const [totalPages, setTotalPages] = useState(0)
  const [total, setTotal] = useState(0)
  const [isCreateOpen, setIsCreateOpen] = useState(false)
  const [activeDeployments, setActiveDeployments] = useState<Record<string, ActiveDeployment[]>>({})
  const { t } = useLanguage()
  const columns = useMemo(() => getColumns(t), [t])

  const page = Number(searchParams.get("page") ?? "1")
  const { size, rememberSize } = usePageSize(searchParams.get("size"))
  const ownerOnlyUrl = searchParams.get("ownerOnly")
  const { ownerOnly: ownerOnlyPref, setOwnerOnly } = usePreferences()

  // URL has priority; fallback to cookie-backed preference on first load
  const ownerOnly = ownerOnlyUrl !== null ? ownerOnlyUrl !== "false" : ownerOnlyPref

  // Sync preference to URL when the URL param is absent so shared links stay explicit
  useEffect(() => {
    if (ownerOnlyUrl === null) {
      const params = new URLSearchParams(searchParams.toString())
      params.set("ownerOnly", ownerOnlyPref ? "true" : "false")
      router.replace(`/apps?${params.toString()}`)
    }
  }, [ownerOnlyUrl, ownerOnlyPref, router, searchParams])

  const updateParams = useCallback((updates: Record<string, string>) => {
    const params = new URLSearchParams(searchParams.toString())
    Object.entries(updates).forEach(([k, v]) => {
      if (v) params.set(k, v)
      else params.delete(k)
    })
    router.replace(`/apps?${params.toString()}`)
  }, [router, searchParams])

  // Browser navigation (back, a shared link) changes the keyword under the input: follow it.
  useEffect(() => {
    setSearchQuery(keyword)
  }, [keyword])

  useEffect(() => {
    fetchData()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedNamespace, keyword, page, size, ownerOnly])

  // The deploying marks refresh on their own, independently of the application list: a poll
  // that fails is simply skipped, leaving the marks that are already on screen in place.
  const fetchActiveDeployments = useCallback(async () => {
    try {
      const res = await getActiveDeployments(selectedNamespace)
      const grouped: Record<string, ActiveDeployment[]> = {}
      for (const deployment of res.data ?? []) {
        const key = applicationKey(deployment.namespace, deployment.applicationName)
        ;(grouped[key] ??= []).push(deployment)
      }
      setActiveDeployments(grouped)
      return true
    } catch (error) {
      console.error("Failed to fetch active deployments:", error)
      return false
    }
  }, [selectedNamespace])

  usePolling(fetchActiveDeployments, {
    intervalMs: DEPLOYING_POLL_INTERVAL_MS,
    resetKey: selectedNamespace,
  })

  const handleSearch = () => {
    const nextKeyword = searchQuery.trim()
    if (nextKeyword === keyword && page === 1) {
      // Nothing in the URL would change, so the effect above will not run: refresh by hand.
      fetchData()
      return
    }
    updateParams({ keyword: nextKeyword, page: "1" })
  }

  const fetchData = async () => {
    setLoading(true)
    try {
      const res = await getApplications(selectedNamespace, keyword || undefined, page, size, ownerOnly)
      if (res.data) {
        setApplications(res.data.data)
        setTotalPages(res.data.totalPages)
        setTotal(res.data.total)
      }
    } catch (error) {
      console.error("Failed to fetch applications:", error)
      toast.error(t("apps.fetchError"))
      setApplications([])
    } finally {
      setLoading(false)
    }
  }

  return (
    <ContentPage title={t("apps.title")}>
      <TableForm
        options={
          <div className="flex items-end justify-between gap-4 flex-wrap">
            <div className="flex items-end gap-4 flex-wrap">
              <div className="flex flex-col gap-1.5">
                <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5"><Layers className="size-4" />{t("apps.namespaceFilter")}</span>
                <SelectWithSearch
                  value={selectedNamespace}
                  onValueChange={(namespace: string) => updateParams({ namespace: namespace === ALL_NAMESPACES ? "" : namespace, page: "1" })}
                  options={[{ value: ALL_NAMESPACES, label: t("common.allNamespaces") }, ...namespaces.map(ns => ({ value: ns.id, label: ns.name }))]}
                  placeholder={t("common.selectNamespace")}
                  searchPlaceholder={t("common.search")}
                  emptyText={t("common.noResults")}
                  className="w-[200px]"
                />
              </div>
              <div className="flex flex-col gap-1.5">
                <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5"><User className="size-4" />{t("apps.ownerFilter")}</span>
                <div className="inline-flex h-9 rounded-lg border border-foreground/6 bg-muted p-0.5 inset-shadow-[0_1px_2px_0_rgb(0_0_0/0.04)] dark:border-white/8 dark:inset-shadow-[0_1px_2px_0_rgb(0_0_0/0.3)]">
                  <button
                    type="button"
                    onClick={() => {
                      setOwnerOnly(true)
                      updateParams({ ownerOnly: "true", page: "1" })
                    }}
                    className={`cursor-pointer rounded-md border px-3 py-1 text-sm font-medium transition-all ${
                      ownerOnly
                        ? "border-foreground/10 bg-background text-foreground shadow-xs dark:border-white/14 dark:bg-[oklch(0.24_0_0)] dark:shadow-[0_1px_2px_0_rgb(0_0_0/0.35)]"
                        : "border-transparent text-muted-foreground hover:text-foreground"
                    }`}
                  >
                    {t("apps.ownerMine")}
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setOwnerOnly(false)
                      updateParams({ ownerOnly: "false", page: "1" })
                    }}
                    className={`cursor-pointer rounded-md border px-3 py-1 text-sm font-medium transition-all ${
                      !ownerOnly
                        ? "border-foreground/10 bg-background text-foreground shadow-xs dark:border-white/14 dark:bg-[oklch(0.24_0_0)] dark:shadow-[0_1px_2px_0_rgb(0_0_0/0.35)]"
                        : "border-transparent text-muted-foreground hover:text-foreground"
                    }`}
                  >
                    {t("apps.ownerAll")}
                  </button>
                </div>
              </div>
              <div className="flex flex-col gap-1.5">
                <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5"><LayoutGrid className="size-4" />{t("apps.appNameFilter")}</span>
                <Input
                  className="w-[200px]"
                  placeholder={t("apps.searchPlaceholder")}
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      handleSearch()
                    }
                  }}
                />
              </div>
              <div className="flex flex-col gap-1.5">
                <span className="text-sm font-medium leading-none whitespace-nowrap flex items-center gap-1.5">&nbsp;</span>
                <Button variant="outline" onClick={handleSearch} className="h-9">
                  <Search className="size-4" />
                  {t("apps.searchBtn")}
                </Button>
              </div>
            </div>
            <Button onClick={() => setIsCreateOpen(true)}>
              <Plus className="size-4" />
              {t("apps.createBtn")}
            </Button>
          </div>
        }
        table={
          <>
            <DataTable
              columns={columns}
              data={applications}
              loading={loading}
              meta={{ activeDeployments }}
            />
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

      <ApplicationCreateDialog
        open={isCreateOpen}
        onOpenChange={setIsCreateOpen}
        namespaces={namespaces}
        defaultNamespace={selectedNamespace === ALL_NAMESPACES ? "" : selectedNamespace}
      />
    </ContentPage>
  )
}
