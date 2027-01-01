"use client"

import { useState } from "react"
import dayjs from "dayjs"
import { AlertCircle, ChevronRight, Info } from "lucide-react"
import { getApplicationEvents } from "@/lib/api/applications"
import { ApplicationEvent } from "@/lib/api/types"
import { Badge } from "@/components/ui/badge"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { useLanguage } from "@/contexts/language-context"
import { usePolling } from "@/hooks/use-polling"

interface UseApplicationEventsOptions {
  namespace: string
  applicationName: string
  environment: string
  since?: string
  limit: number
  refreshIntervalMs: number
  /** When false nothing is fetched and the list is left empty. */
  enabled?: boolean
  /** When false fetches the initial snapshot once without periodic refreshes. Defaults to true. */
  polling?: boolean
}

/**
 * Polls the application's Kubernetes events. The list is cleared whenever the
 * query changes so a stale environment's events never show under a new one.
 */
export function useApplicationEvents({
  namespace,
  applicationName,
  environment,
  since,
  limit,
  refreshIntervalMs,
  enabled = true,
  polling = true,
}: UseApplicationEventsOptions) {
  const [events, setEvents] = useState<ApplicationEvent[]>([])
  const [pendingInitialCount, setPendingInitialCount] = useState(0)
  const loading = pendingInitialCount > 0
  const [reloadToken, setReloadToken] = useState(0)

  const eventsQueryKey = `${namespace}/${applicationName}/${environment}/${since}/${limit}/${enabled}`
  const [eventsQuery, setEventsQuery] = useState(eventsQueryKey)
  if (eventsQueryKey !== eventsQuery) {
    setEventsQuery(eventsQueryKey)
    setEvents([])
  }

  usePolling(
    async ({ isInitial, signal }) => {
      if (isInitial) setPendingInitialCount((count) => count + 1)
      try {
        const response = await getApplicationEvents(namespace, applicationName, environment, { since, limit })
        if (!signal.aborted) {
          setEvents(response.data ?? [])
        }
        return true
      } catch {
        if (!signal.aborted) {
          setEvents([])
        }
        return false
      } finally {
        if (isInitial) {
          setPendingInitialCount((count) => Math.max(0, count - 1))
        }
      }
    },
    {
      intervalMs: refreshIntervalMs,
      enabled: Boolean(environment) && enabled,
      repeat: polling,
      resetKey: `${namespace}:${applicationName}:${environment}:${since ?? ""}:${limit}:${reloadToken}`,
    }
  )

  const reload = () => {
    setEvents([])
    setReloadToken((token) => token + 1)
  }

  return { events, loading, reload }
}

export function EventTypeBadge({ type }: { type?: string | null }) {
  const { t } = useLanguage()
  const isWarning = type === "Warning"
  const label = isWarning
    ? t("apps.events.type.warning")
    : type === "Normal"
      ? t("apps.events.type.normal")
      : type || "-"
  return (
    <Badge variant={isWarning ? "destructive" : "secondary"} className="gap-1">
      {isWarning ? <AlertCircle className="size-3" /> : <Info className="size-3" />}
      {label}
    </Badge>
  )
}

interface ApplicationEventsListProps {
  events: ApplicationEvent[]
  loading: boolean
  compact?: boolean
}

/** The event rows themselves — a table, or a stacked list when `compact`. */
export function ApplicationEventsList({ events, loading, compact = false }: ApplicationEventsListProps) {
  const { t } = useLanguage()

  if (compact) {
    return (
      <div>
        {loading && events.length === 0 && (
          <div className="px-3 py-8 text-center text-muted-foreground">{t("common.loading")}</div>
        )}
        {!loading && events.length === 0 && (
          <div className="px-3 py-8 text-center text-muted-foreground">{t("apps.events.empty")}</div>
        )}
        {(() => {
          const seen = new Map<string, number>()
          return events.map((event) => {
            const resource = [event.resourceKind, event.resourceName].filter(Boolean).join("/")
            const baseKey = `${event.time}-${event.resourceKind}-${event.resourceName}-${event.reason}-${event.message}`
            const count = (seen.get(baseKey) ?? 0) + 1
            seen.set(baseKey, count)
            const rowKey = count === 1 ? baseKey : `${baseKey}#${count}`
            return (
              <div
                key={rowKey}
                className="border-b px-3 py-3 transition-colors last:border-0 hover:bg-muted/50"
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1">
                    <EventTypeBadge type={event.type} />
                    <span className="text-xs text-muted-foreground">
                      {dayjs(event.time).format("MM-DD HH:mm:ss")}
                    </span>
                    <span className="min-w-0 max-w-full break-all font-mono text-xs text-muted-foreground">
                      {resource || "-"}
                    </span>
                  </div>
                  <Badge variant="outline" className="ml-auto shrink-0">
                    x{event.count ?? 1}
                  </Badge>
                </div>
                <div className="mt-2 min-w-0">
                  <div className="break-words font-medium [overflow-wrap:anywhere]">{event.reason || "-"}</div>
                  <div className="mt-1 break-words text-sm text-muted-foreground [overflow-wrap:anywhere]">
                    {event.message || "-"}
                  </div>
                </div>
              </div>
            )
          })
        })()}
      </div>
    )
  }

  return (
    <table className="w-full table-fixed text-sm">
      <colgroup>
        <col className="w-[10%]" />
        <col className="w-[10%]" />
        <col className="w-[18%]" />
        <col className="w-[14%]" />
        <col className="w-[40%]" />
        <col className="w-[8%]" />
      </colgroup>
      <thead>
        <tr className="border-b">
          <th className="h-10 whitespace-nowrap px-3 text-left align-middle font-medium">{t("apps.events.time")}</th>
          <th className="h-10 whitespace-nowrap px-3 text-left align-middle font-medium">{t("apps.events.type")}</th>
          <th className="h-10 whitespace-nowrap px-3 text-left align-middle font-medium">{t("apps.events.resource")}</th>
          <th className="h-10 whitespace-nowrap px-3 text-left align-middle font-medium">{t("apps.events.reason")}</th>
          <th className="h-10 whitespace-nowrap px-3 text-left align-middle font-medium">{t("apps.events.message")}</th>
          <th className="h-10 whitespace-nowrap px-3 text-right align-middle font-medium">{t("apps.events.count")}</th>
        </tr>
      </thead>
      <tbody>
        {loading && events.length === 0 && (
          <tr>
            <td colSpan={6} className="h-20 px-3 text-center text-muted-foreground">
              {t("common.loading")}
            </td>
          </tr>
        )}
        {!loading && events.length === 0 && (
          <tr>
            <td colSpan={6} className="h-20 px-3 text-center text-muted-foreground">
              {t("apps.events.empty")}
            </td>
          </tr>
        )}
        {(() => {
          const seen = new Map<string, number>()
          return events.map((event) => {
            const resource = [event.resourceKind, event.resourceName].filter(Boolean).join("/")
            const baseKey = `${event.time}-${event.resourceKind}-${event.resourceName}-${event.reason}-${event.message}`
            const count = (seen.get(baseKey) ?? 0) + 1
            seen.set(baseKey, count)
            const rowKey = count === 1 ? baseKey : `${baseKey}#${count}`
            return (
              <tr
                key={rowKey}
                className="border-b transition-colors last:border-0 hover:bg-muted/50"
              >
                <td className="px-3 py-2 align-top text-xs text-muted-foreground">
                  {dayjs(event.time).format("MM-DD HH:mm:ss")}
                </td>
                <td className="px-3 py-2 align-top">
                  <EventTypeBadge type={event.type} />
                </td>
                <td className="break-words px-3 py-2 align-top font-mono text-xs [overflow-wrap:anywhere]">
                  {resource || "-"}
                </td>
                <td className="break-words px-3 py-2 align-top font-medium [overflow-wrap:anywhere]">
                  {event.reason || "-"}
                </td>
                <td className="break-words px-3 py-2 align-top text-sm text-muted-foreground [overflow-wrap:anywhere]">
                  {event.message || "-"}
                </td>
                <td className="whitespace-nowrap px-3 py-2 text-right align-top text-muted-foreground">
                  {event.count ?? 1}
                </td>
              </tr>
            )
          })
        })()}
      </tbody>
    </table>
  )
}

interface ApplicationEventsPanelProps {
  namespace: string
  applicationName: string
  environment: string
  since?: string
  limit?: number
  refreshIntervalMs?: number
  polling?: boolean
  compact?: boolean
}

function formatEventResource(event?: ApplicationEvent): string {
  if (!event) return ""
  return [event.resourceKind, event.resourceName].filter(Boolean).join("/")
}

function EventsHeaderBadges({
  open,
  eventCount,
  warningCount,
  latestEventType,
  t,
}: {
  open: boolean
  eventCount: number
  warningCount: number
  latestEventType?: string | null
  t: (key: string) => string
}) {
  if (!open) {
    if (latestEventType !== "Warning") {
      return null
    }
    return (
      <Badge variant="destructive" className="shrink-0">
        {t("apps.events.type.warning")}
      </Badge>
    )
  }

  return (
    <>
      {eventCount > 0 && (
        <Badge variant="secondary" className="shrink-0">
          {eventCount}
        </Badge>
      )}
      {warningCount > 0 && (
        <Badge variant="destructive" className="shrink-0">
          {warningCount} {t("apps.events.type.warning")}
        </Badge>
      )}
    </>
  )
}

function CollapsedLatestEventBar({
  loading,
  latestEvent,
  t,
}: {
  loading: boolean
  latestEvent?: ApplicationEvent
  t: (key: string) => string
}) {
  if (loading && !latestEvent) {
    return (
      <div className="grid grid-cols-[auto_auto_minmax(0,1fr)] items-center gap-3 border-t px-3 py-2 text-sm">
        <div className="col-span-3 text-muted-foreground">{t("common.loading")}</div>
      </div>
    )
  }

  if (!latestEvent) {
    return (
      <div className="grid grid-cols-[auto_auto_minmax(0,1fr)] items-center gap-3 border-t px-3 py-2 text-sm">
        <div className="col-span-3 text-muted-foreground">{t("apps.events.empty")}</div>
      </div>
    )
  }

  const latestResource = formatEventResource(latestEvent)
  return (
    <div className="grid grid-cols-[auto_auto_minmax(0,1fr)] items-center gap-3 border-t px-3 py-2 text-sm">
      <span className="text-xs text-muted-foreground whitespace-nowrap">
        {dayjs(latestEvent.time).format("MM-DD HH:mm:ss")}
      </span>
      <EventTypeBadge type={latestEvent.type} />
      <div className="min-w-0 truncate">
        <span className="font-medium">{latestEvent.reason || "-"}</span>
        <span className="text-muted-foreground">
          {latestResource ? ` · ${latestResource}` : ""}
          {latestEvent.message ? ` · ${latestEvent.message}` : ""}
        </span>
      </div>
    </div>
  )
}

/**
 * Collapsible events card: collapsed it shows only the latest event, expanded
 * it lists up to `limit`.
 */
export function ApplicationEventsPanel({
  namespace,
  applicationName,
  environment,
  since,
  limit = 200,
  refreshIntervalMs = 5000,
  polling = true,
  compact = false,
}: ApplicationEventsPanelProps) {
  const { t } = useLanguage()
  const [open, setOpen] = useState(false)
  const { events, loading } = useApplicationEvents({
    namespace,
    applicationName,
    environment,
    since,
    limit: open ? limit : 1,
    refreshIntervalMs,
    polling,
  })

  const warningCount = events.filter((event) => event.type === "Warning").length
  const latestEvent = events[0]

  return (
    <Collapsible open={open} onOpenChange={setOpen} className="min-w-0 rounded-md border">
      <CollapsibleTrigger className="flex min-h-12 w-full cursor-pointer items-center justify-between gap-3 px-3 py-2 text-left transition-colors hover:bg-muted/50">
        <div className="flex min-w-0 items-center gap-2">
          <ChevronRight className={`size-4 shrink-0 transition-transform ${open ? "rotate-90" : ""}`} />
          <span className="font-semibold">{t("apps.events.title")}</span>
          <EventsHeaderBadges
            open={open}
            eventCount={events.length}
            warningCount={warningCount}
            latestEventType={latestEvent?.type}
            t={t}
          />
        </div>
        {since && (
          <span className="shrink-0 text-xs text-muted-foreground">
            {t("apps.events.since")} {dayjs(since).format("YYYY-MM-DD HH:mm:ss")}
          </span>
        )}
      </CollapsibleTrigger>
      {!open && (
        <CollapsedLatestEventBar loading={loading} latestEvent={latestEvent} t={t} />
      )}
      <CollapsibleContent>
        <div className="border-t">
          <ApplicationEventsList events={events} loading={loading} compact={compact} />
        </div>
      </CollapsibleContent>
    </Collapsible>
  )
}
