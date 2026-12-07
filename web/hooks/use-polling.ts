import { useEffect, useRef } from "react"

export interface PollingContext {
  /** True for the first run after mount, re-enable, or a `resetKey` change. */
  isInitial: boolean
  /** Aborted when the effect tears down, disables, or `resetKey` changes. */
  signal: AbortSignal
}

export interface UsePollingOptions {
  /** Milliseconds to wait after one run finishes before starting the next. */
  intervalMs: number
  /** When false, nothing runs or is scheduled. Defaults to true. */
  enabled?: boolean
  /** Run immediately when enabled or when `resetKey` changes. Defaults to true. */
  immediate?: boolean
  /**
   * When false, performs at most the immediate run without scheduling follow-up ticks.
   * Switching from true to false cancels any pending timer without re-running `immediate`.
   * Defaults to true.
   */
  repeat?: boolean
  /** Pause while the tab is hidden and refresh immediately when returning. Defaults to true. */
  pauseWhenHidden?: boolean
  /** Upper bound for exponential backoff on consecutive failures. Defaults to max(intervalMs * 4, 60_000). */
  maxBackoffMs?: number
  /**
   * Identifier for the current query scope (e.g. namespace/app/env/reloadToken).
   * Changing it cancels the previous cycle, resets backoff, and starts fresh.
   */
  resetKey?: string | number | boolean | null
}

/**
 * Serialized polling hook that schedules the next tick only after the previous run settles,
 * pauses while the tab is hidden (refreshing immediately upon return), supports terminal
 * states via `repeat`, and backs off on consecutive failures.
 *
 * Returning `false` or throwing from `task` counts as a failure for backoff purposes.
 */
export function usePolling(
  task: (context: PollingContext) => Promise<boolean | void> | boolean | void,
  options: UsePollingOptions
): void {
  const {
    intervalMs,
    enabled = true,
    immediate = true,
    repeat = true,
    pauseWhenHidden = true,
    maxBackoffMs,
    resetKey = null,
  } = options

  const taskRef = useRef(task)
  const repeatRef = useRef(repeat)
  const cancelTimerRef = useRef<(() => void) | null>(null)
  const resumeIfIdleRef = useRef<(() => void) | null>(null)

  useEffect(() => {
    taskRef.current = task
  }, [task])

  useEffect(() => {
    repeatRef.current = repeat
    if (!repeat) {
      cancelTimerRef.current?.()
    } else {
      resumeIfIdleRef.current?.()
    }
  }, [repeat])

  useEffect(() => {
    if (!enabled) {
      cancelTimerRef.current = null
      resumeIfIdleRef.current = null
      return
    }

    const effectiveMaxBackoffMs = maxBackoffMs ?? Math.max(intervalMs * 4, 60_000)
    const abortController = new AbortController()
    let disposed = false
    let running = false
    let hasRunInitial = false
    let failureCount = 0
    let timerId: ReturnType<typeof setTimeout> | null = null

    const isHidden = () =>
      pauseWhenHidden && typeof document !== "undefined" && document.visibilityState === "hidden"

    const clearTimer = () => {
      if (timerId !== null) {
        clearTimeout(timerId)
        timerId = null
      }
    }

    const nextDelay = () => {
      if (failureCount <= 0) return intervalMs
      return Math.min(intervalMs * 2 ** failureCount, effectiveMaxBackoffMs)
    }

    const schedule = (delayMs: number) => {
      clearTimer()
      if (disposed || !repeatRef.current || isHidden()) return
      timerId = setTimeout(() => {
        timerId = null
        void run(false)
      }, delayMs)
    }

    const run = async (isInitial: boolean) => {
      if (disposed || running) return
      clearTimer()
      running = true
      if (isInitial) {
        hasRunInitial = true
      }
      let succeeded = true
      try {
        const result = await taskRef.current({ isInitial, signal: abortController.signal })
        if (result === false) {
          succeeded = false
        }
      } catch {
        succeeded = false
      } finally {
        running = false
      }

      if (disposed || abortController.signal.aborted) return

      failureCount = succeeded ? 0 : failureCount + 1
      if (repeatRef.current && !isHidden()) {
        schedule(nextDelay())
      }
    }

    cancelTimerRef.current = clearTimer
    resumeIfIdleRef.current = () => {
      if (disposed || running || timerId !== null || isHidden()) return
      schedule(nextDelay())
    }

    const handleVisibilityChange = () => {
      if (disposed) return
      if (isHidden()) {
        clearTimer()
        return
      }
      if (running) return
      if (immediate && !hasRunInitial) {
        void run(true)
      } else if (repeatRef.current) {
        void run(false)
      }
    }

    if (pauseWhenHidden && typeof document !== "undefined") {
      document.addEventListener("visibilitychange", handleVisibilityChange)
    }

    if (!isHidden()) {
      if (immediate) {
        void run(true)
      } else if (repeatRef.current) {
        schedule(intervalMs)
      }
    }

    return () => {
      disposed = true
      clearTimer()
      abortController.abort()
      cancelTimerRef.current = null
      resumeIfIdleRef.current = null
      if (pauseWhenHidden && typeof document !== "undefined") {
        document.removeEventListener("visibilitychange", handleVisibilityChange)
      }
    }
  }, [enabled, immediate, intervalMs, maxBackoffMs, pauseWhenHidden, resetKey])
}
