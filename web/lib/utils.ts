import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

// Resource name constraints: lowercase letters, digits, hyphens only.
// Must start and end with a letter or digit, max 24 chars.
export const NAME_MAX_LENGTH = 24
export const NAME_REGEX = /^[a-z]([-a-z0-9]*[a-z0-9])?$/

// Environment name constraint is slightly looser: uppercase letters are allowed
// because environment names are internal-only and never used as K8s resource names.
export const ENVIRONMENT_NAME_REGEX = /^[A-Za-z]([-A-Za-z0-9]*[A-Za-z0-9])?$/

export function shortImageName(image: string | null | undefined): string {
  if (!image) return ""
  const slashIndex = image.lastIndexOf("/")
  return slashIndex >= 0 ? image.slice(slashIndex + 1) : image
}

// Seconds as "1d2h3m" / "1h2m3s" / "2m40s" / "12s". Once a run crosses a day (e.g. a MANUAL
// release waiting on human approval), seconds stop carrying useful signal.
export function formatDuration(seconds: number): string {
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  const rest = seconds % 60
  if (days > 0) {
    return `${days}d${hours > 0 ? `${hours}h` : ""}${minutes > 0 ? `${minutes}m` : ""}`
  }
  return `${hours > 0 ? `${hours}h` : ""}${hours > 0 || minutes > 0 ? `${minutes}m` : ""}${rest}s`
}

export function secondsBetween(startedAt?: string | null, finishedAt?: string | null): number | null {
  if (!startedAt || !finishedAt) return null
  const seconds = Math.round((new Date(finishedAt).getTime() - new Date(startedAt).getTime()) / 1000)
  return Number.isNaN(seconds) || seconds < 0 ? null : seconds
}

export function formatDurationBetween(startedAt?: string | null, finishedAt?: string | null): string {
  const seconds = secondsBetween(startedAt, finishedAt)
  return seconds === null ? "" : formatDuration(seconds)
}
