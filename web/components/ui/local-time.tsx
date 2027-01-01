"use client"

import { useSyncExternalStore } from "react"

interface LocalTimeProps {
  value: string | number | Date | null | undefined
  fallback?: string
  className?: string
  options?: Intl.DateTimeFormatOptions
}

const emptySubscribe = () => () => {}

function format(
  value: LocalTimeProps["value"],
  fallback: string,
  options?: Intl.DateTimeFormatOptions
): string {
  if (value === null || value === undefined || value === "") return fallback
  const date = new Date(value)
  if (isNaN(date.getTime())) return fallback
  return date.toLocaleString(undefined, options)
}

// Renders a timestamp formatted in the user's locale, deferring until after
// hydration so SSR output (UTC default) doesn't mismatch the client (local TZ).
export function LocalTime({ value, fallback = "-", className, options }: LocalTimeProps) {
  const mounted = useSyncExternalStore(emptySubscribe, () => true, () => false)

  return (
    <span className={className} suppressHydrationWarning>
      {mounted ? format(value, fallback, options) : fallback}
    </span>
  )
}
