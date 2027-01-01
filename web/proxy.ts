import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"
import { AUTH_TOKEN_COOKIE } from "@/lib/auth-keys"
import { isAdminOnlyPath } from "@/lib/admin-paths"

function readRoleFromToken(token: string): string | null {
  try {
    const payload = token.split(".")[1]
    if (!payload) return null
    const normalized = payload.replace(/-/g, "+").replace(/_/g, "/")
    const padded = normalized + "=".repeat((4 - (normalized.length % 4)) % 4)
    const json = typeof atob === "function"
      ? atob(padded)
      : Buffer.from(padded, "base64").toString("utf-8")
    const parsed = JSON.parse(json) as { role?: unknown }
    return typeof parsed.role === "string" ? parsed.role : null
  } catch {
    return null
  }
}

export function proxy(request: NextRequest) {
  const token = request.cookies.get(AUTH_TOKEN_COOKIE)?.value
  const { pathname } = request.nextUrl

  if (pathname === "/login") {
    if (token) {
      return NextResponse.redirect(new URL("/", request.url))
    }
    return NextResponse.next()
  }

  if (!token && !pathname.startsWith("/auth/feishu/callback") && !pathname.startsWith("/api/auth/external")) {
    return NextResponse.redirect(new URL("/login", request.url))
  }

  if (token && isAdminOnlyPath(pathname) && readRoleFromToken(token) !== "ADMIN") {
    return NextResponse.redirect(new URL("/apps", request.url))
  }

  return NextResponse.next()
}

export const config = {
  matcher: ["/((?!_next/static|_next/image|favicon.ico|icon.png|icon.svg|logo.svg).*)"],
}
