export interface PollingContext {
  /** True for the first run after mount, re-enable, or a `resetKey` change. */
  isInitial: boolean
  /** Aborted when the effect tears down, disables, or `resetKey` changes. */
  signal: AbortSignal
}

export interface PollingControllerOptions {
  intervalMs: number
  immediate: boolean
  pauseWhenHidden: boolean
  maxBackoffMs?: number
  getRepeat: () => boolean
  runTask: (context: PollingContext) => Promise<boolean | void> | boolean | void
}

export interface PollingController {
  cancelTimer: () => void
  resumeIfIdle: () => void
  stop: () => void
}

export function startPollingController({
  intervalMs,
  immediate,
  pauseWhenHidden,
  maxBackoffMs,
  getRepeat,
  runTask,
}: PollingControllerOptions): PollingController {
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
    if (disposed || !getRepeat() || isHidden()) return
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
      const result = await runTask({ isInitial, signal: abortController.signal })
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
    if (getRepeat() && !isHidden()) {
      schedule(nextDelay())
    }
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
    } else if (getRepeat()) {
      void run(false)
    }
  }

  if (pauseWhenHidden && typeof document !== "undefined") {
    document.addEventListener("visibilitychange", handleVisibilityChange)
  }

  if (!isHidden()) {
    if (immediate) {
      void run(true)
    } else if (getRepeat()) {
      schedule(intervalMs)
    }
  }

  return {
    cancelTimer: clearTimer,
    resumeIfIdle: () => {
      if (disposed || running || timerId !== null || isHidden()) return
      schedule(nextDelay())
    },
    stop: () => {
      disposed = true
      clearTimer()
      abortController.abort()
      if (pauseWhenHidden && typeof document !== "undefined") {
        document.removeEventListener("visibilitychange", handleVisibilityChange)
      }
    },
  }
}
