import { API_BASE_URL } from "./config"

const DEFAULT_MAX_CONSECUTIVE_FAILURES = 10

export type SseEventHandlers<TEventMap> = {
  [K in keyof TEventMap]: (data: TEventMap[K]) => void
}

export interface SseWatchOptions<TEventMap extends Record<string, unknown>> {
  // Absolute URL or path. Relative paths are prefixed with API_BASE_URL.
  url: string
  // One handler per named SSE event. Event payloads are JSON-parsed.
  events: SseEventHandlers<TEventMap>
  // Fired whenever the connection is (re)established, before any event arrives.
  onOpen?: () => void
  // Per-failure callback, fired on every onerror except the one that
  // triggers onTerminate. Browser will auto-reconnect in this case.
  onError?: (event: Event) => void
  // Fired once after `maxConsecutiveFailures` consecutive errors with no
  // successful onopen in between. The EventSource is already closed.
  onTerminate?: () => void
  // Defaults to 10. With the browser's 3s reconnect interval this is ~30s
  // before we give up.
  maxConsecutiveFailures?: number
  // When set, closes the EventSource after the tab stays hidden for this long,
  // and reconnects immediately when the tab becomes visible again. Suited to
  // snapshot-based streams so idle background tabs do not consume HTTP/1.1's
  // 6-connection-per-origin browser pool.
  pauseWhenHiddenAfterMs?: number
}

export function watchSse<TEventMap extends Record<string, unknown>>(
  options: SseWatchOptions<TEventMap>
): () => void {
  const fullUrl = options.url.startsWith("http")
    ? options.url
    : `${API_BASE_URL}${options.url}`
  const maxFailures = options.maxConsecutiveFailures ?? DEFAULT_MAX_CONSECUTIVE_FAILURES
  const pauseWhenHiddenAfterMs = options.pauseWhenHiddenAfterMs

  let eventSource: EventSource | null = null
  let failureCount = 0
  let stopped = false
  let pausedForHidden = false
  let hiddenTimer: ReturnType<typeof setTimeout> | null = null

  const clearHiddenTimer = () => {
    if (hiddenTimer !== null) {
      clearTimeout(hiddenTimer)
      hiddenTimer = null
    }
  }

  const disconnect = () => {
    if (eventSource) {
      eventSource.close()
      eventSource = null
    }
  }

  const cleanupVisibility = () => {
    clearHiddenTimer()
    if (pauseWhenHiddenAfterMs !== undefined && typeof document !== "undefined") {
      document.removeEventListener("visibilitychange", handleVisibilityChange)
    }
  }

  const connect = () => {
    if (stopped || eventSource) return
    const source = new EventSource(fullUrl, { withCredentials: true })
    eventSource = source

    source.onopen = () => {
      if (eventSource !== source || stopped) return
      failureCount = 0
      options.onOpen?.()
    }

    for (const [eventName, handler] of Object.entries(options.events)) {
      source.addEventListener(eventName, (event) => {
        if (eventSource !== source || stopped) return
        try {
          const raw = (event as MessageEvent<string>).data
          const parsed = JSON.parse(raw) as TEventMap[keyof TEventMap]
          ;(handler as (data: TEventMap[keyof TEventMap]) => void)(parsed)
        } catch (error) {
          console.error(`Failed to parse SSE event "${eventName}":`, error)
        }
      })
    }

    source.onerror = (event) => {
      if (eventSource !== source || stopped) return
      // A non-200 or non-event-stream response — a JSON error body, say — makes the browser give
      // up for good rather than retry, so there is nothing to count down: it is over now.
      if (source.readyState === EventSource.CLOSED) {
        stopped = true
        cleanupVisibility()
        disconnect()
        options.onTerminate?.()
        return
      }
      failureCount += 1
      if (failureCount >= maxFailures) {
        stopped = true
        cleanupVisibility()
        disconnect()
        options.onTerminate?.()
        return
      }
      options.onError?.(event)
    }
  }

  const handleVisibilityChange = () => {
    if (stopped || pauseWhenHiddenAfterMs === undefined || typeof document === "undefined") return
    if (document.visibilityState === "hidden") {
      if (!eventSource || hiddenTimer !== null) return
      hiddenTimer = setTimeout(() => {
        hiddenTimer = null
        if (stopped || document.visibilityState !== "hidden") return
        disconnect()
        pausedForHidden = true
      }, pauseWhenHiddenAfterMs)
      return
    }

    clearHiddenTimer()
    if (pausedForHidden) {
      pausedForHidden = false
      failureCount = 0
      connect()
    }
  }

  if (pauseWhenHiddenAfterMs !== undefined && typeof document !== "undefined") {
    document.addEventListener("visibilitychange", handleVisibilityChange)
    if (document.visibilityState === "hidden") {
      // Opened in a background tab: wait until the user switches to it before claiming a slot.
      pausedForHidden = true
    } else {
      connect()
    }
  } else {
    connect()
  }

  return () => {
    stopped = true
    cleanupVisibility()
    disconnect()
  }
}

export interface SseEndingStreamHandlers {
  // The stream ran to its natural end; the source is already closed.
  onEnd?: () => void
  // The connection could not be kept up; the source is already closed.
  onTerminate?: () => void
  // The connection is up — again, after a drop the browser recovered from.
  onOpen?: () => void
  // Optional background-tab release delay for snapshot-based ending streams.
  pauseWhenHiddenAfterMs?: number
}

// For a stream that ends with an "end" event. A browser EventSource reconnects on its own after
// the server closes a response — that is what makes it resilient — so an ended stream has to be
// closed from here, or a finished log would be fetched again every few seconds forever.
export function watchSseUntilEnd<TEventMap extends Record<string, unknown>>(
  url: string,
  events: Omit<SseEventHandlers<TEventMap>, "end">,
  handlers: SseEndingStreamHandlers
): () => void {
  let close = () => {}
  close = watchSse<TEventMap & { end: unknown }>({
    url,
    events: {
      ...events,
      end: () => {
        close()
        handlers.onEnd?.()
      },
    } as SseEventHandlers<TEventMap & { end: unknown }>,
    onOpen: handlers.onOpen,
    onTerminate: handlers.onTerminate,
    pauseWhenHiddenAfterMs: handlers.pauseWhenHiddenAfterMs,
  })
  return close
}
