import { useEffect, useRef } from "react"
import {
  startPollingController,
  type PollingContext,
  type PollingController,
} from "@/lib/polling-controller"

export type { PollingContext }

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
  const controllerRef = useRef<PollingController | null>(null)

  useEffect(() => {
    taskRef.current = task
  }, [task])

  useEffect(() => {
    repeatRef.current = repeat
    if (!repeat) {
      controllerRef.current?.cancelTimer()
    } else {
      controllerRef.current?.resumeIfIdle()
    }
  }, [repeat])

  useEffect(() => {
    if (!enabled) {
      controllerRef.current = null
      return
    }

    const controller = startPollingController({
      intervalMs,
      immediate,
      pauseWhenHidden,
      maxBackoffMs,
      getRepeat: () => repeatRef.current,
      runTask: (context) => taskRef.current(context),
    })
    controllerRef.current = controller

    return () => {
      controller.stop()
      controllerRef.current = null
    }
  }, [enabled, immediate, intervalMs, maxBackoffMs, pauseWhenHidden, resetKey])
}
