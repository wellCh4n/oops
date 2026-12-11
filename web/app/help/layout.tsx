import { ReactNode } from "react"
import { cookies, headers } from "next/headers"
import { DocProvider } from "@/components/doc/doc-context"
import { AUTH_TOKEN_COOKIE } from "@/lib/auth-keys"
import type { CurrentUser } from "@/lib/api/auth"
import type { ApiResponse } from "@/lib/api/types"

function resolveServerApiBaseUrl(): string | null {
  const internal = process.env.INTERNAL_API_URL?.trim()
  if (internal) return internal.replace(/\/$/, "")

  const publicUrl = process.env.NEXT_PUBLIC_API_URL?.trim()
  if (publicUrl && /^https?:\/\//i.test(publicUrl)) {
    return publicUrl.replace(/\/$/, "")
  }

  const backendPort = process.env.BACKEND_PORT?.trim()
  if (backendPort) {
    return `http://127.0.0.1:${backendPort}`
  }

  if (process.env.NODE_ENV === "development") {
    return "http://localhost:8080"
  }

  return null
}

async function resolveInitialBaseUrl(): Promise<string> {
  const headerList = await headers()
  const host =
    headerList.get("x-forwarded-host")?.split(",")[0]?.trim() ||
    headerList.get("host")?.trim()
  if (!host) return ""
  const proto =
    headerList.get("x-forwarded-proto")?.split(",")[0]?.trim() || "http"
  return `${proto}://${host}`
}

async function fetchInitialCurrentUser(): Promise<{ user: CurrentUser | null; loaded: boolean }> {
  const backendUrl = resolveServerApiBaseUrl()
  if (!backendUrl) {
    return { user: null, loaded: false }
  }
  const cookieStore = await cookies()
  const token = cookieStore.get(AUTH_TOKEN_COOKIE)?.value
  if (!token) {
    return { user: null, loaded: false }
  }
  try {
    const response = await fetch(`${backendUrl}/api/users/me`, {
      headers: { Authorization: `Bearer ${token}` },
      cache: "no-store",
      signal: AbortSignal.timeout(500),
    })
    if (!response.ok) {
      return { user: null, loaded: false }
    }
    const payload = (await response.json()) as ApiResponse<CurrentUser>
    if (!payload.success || !payload.data) {
      return { user: null, loaded: false }
    }
    return { user: payload.data, loaded: true }
  } catch {
    return { user: null, loaded: false }
  }
}

export default async function HelpLayout({ children }: { children: ReactNode }) {
  const [initialBaseUrl, initialAuth] = await Promise.all([
    resolveInitialBaseUrl(),
    fetchInitialCurrentUser(),
  ])

  return (
    <DocProvider
      initialBaseUrl={initialBaseUrl}
      initialUser={initialAuth.user}
      initialLoaded={initialAuth.loaded}
    >
      {children}
    </DocProvider>
  )
}
