export const PREFERENCE_COOKIES = {
  ownerOnly: "oops_owner_only",
  operatorMine: "oops_operator_mine",
  pageSize: "oops_page_size",
  sidebarGroups: "oops_sidebar_groups",
  sidebarWidth: "oops_sidebar_width",
} as const

export const DEFAULT_PAGE_SIZE = 10
export const DEFAULT_SIDEBAR_EXPANDED_GROUPS = ["nav.appManagement"]
export const DEFAULT_SIDEBAR_WIDTH = 256
export const MIN_SIDEBAR_WIDTH = 180
export const MAX_SIDEBAR_WIDTH = 480

const PREFERENCE_COOKIE_MAX_AGE = 60 * 60 * 24 * 365 // 1 year

export interface UserPreferences {
  ownerOnly: boolean
  operatorMine: boolean
  pageSize: number
  sidebarExpandedGroups: string[]
  sidebarWidth: number
}

export const DEFAULT_PREFERENCES: UserPreferences = {
  ownerOnly: true,
  operatorMine: true,
  pageSize: DEFAULT_PAGE_SIZE,
  sidebarExpandedGroups: DEFAULT_SIDEBAR_EXPANDED_GROUPS,
  sidebarWidth: DEFAULT_SIDEBAR_WIDTH,
}

export function parseBooleanPreference(
  raw: string | undefined,
  defaultValue: boolean
): boolean {
  if (raw === "true") return true
  if (raw === "false") return false
  return defaultValue
}

export function parsePageSize(
  raw: string | number | null | undefined,
  fallback: number = DEFAULT_PAGE_SIZE
): number {
  if (raw === null || raw === undefined || raw === "") {
    return fallback
  }
  const parsed = Number(raw)
  return Number.isInteger(parsed) && parsed > 0 ? parsed : fallback
}

export function parseSidebarExpandedGroups(raw: string | undefined): string[] {
  if (raw === undefined) {
    return [...DEFAULT_SIDEBAR_EXPANDED_GROUPS]
  }
  if (raw === "") {
    return []
  }
  let decoded = raw
  try {
    decoded = decodeURIComponent(raw)
  } catch {
    // Keep raw value if malformed
  }
  return decoded.split(",").filter(Boolean)
}

export function clampSidebarWidth(
  width: number,
  min: number = MIN_SIDEBAR_WIDTH,
  max: number = MAX_SIDEBAR_WIDTH
): number {
  return Math.round(Math.min(max, Math.max(min, width)))
}

export function parseSidebarWidth(
  raw: string | number | null | undefined,
  fallback: number = DEFAULT_SIDEBAR_WIDTH
): number {
  if (raw === null || raw === undefined || raw === "") {
    return fallback
  }
  const parsed = Number(raw)
  return Number.isFinite(parsed) && parsed > 0 ? clampSidebarWidth(parsed) : fallback
}

export function readPreferencesFromCookies(
  getCookie: (name: string) => string | undefined
): UserPreferences {
  return {
    ownerOnly: parseBooleanPreference(
      getCookie(PREFERENCE_COOKIES.ownerOnly),
      DEFAULT_PREFERENCES.ownerOnly
    ),
    operatorMine: parseBooleanPreference(
      getCookie(PREFERENCE_COOKIES.operatorMine),
      DEFAULT_PREFERENCES.operatorMine
    ),
    pageSize: parsePageSize(
      getCookie(PREFERENCE_COOKIES.pageSize),
      DEFAULT_PREFERENCES.pageSize
    ),
    sidebarExpandedGroups: parseSidebarExpandedGroups(
      getCookie(PREFERENCE_COOKIES.sidebarGroups)
    ),
    sidebarWidth: parseSidebarWidth(
      getCookie(PREFERENCE_COOKIES.sidebarWidth),
      DEFAULT_PREFERENCES.sidebarWidth
    ),
  }
}

export function writePreferenceCookie(name: string, value: string) {
  if (typeof document === "undefined") return
  document.cookie = `${name}=${encodeURIComponent(value)}; path=/; max-age=${PREFERENCE_COOKIE_MAX_AGE}; samesite=lax`
}
