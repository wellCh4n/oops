import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"
import { AUTH_TOKEN_COOKIE } from "@/lib/auth-keys"
import { isAdminOnlyPath } from "@/lib/admin-paths"
import { decodeSessionToken } from "@/lib/jwt"

function isSecureRequest(request: NextRequest): boolean {
  const forwardedProto = request.headers.get("x-forwarded-proto")?.split(",")[0]?.trim().toLowerCase()
  if (forwardedProto) {
    return forwardedProto === "https"
  }
  return request.nextUrl.protocol === "https:"
}

function clearAuthCookie(response: NextResponse, request: NextRequest) {
  response.cookies.set(AUTH_TOKEN_COOKIE, "", {
    path: "/",
    httpOnly: true,
    sameSite: "lax",
    secure: isSecureRequest(request),
    maxAge: 0,
    expires: new Date(0),
  })
}

export function proxy(request: NextRequest) {
  const rawToken = request.cookies.get(AUTH_TOKEN_COOKIE)?.value
  const session = rawToken ? decodeSessionToken(rawToken) : null
  const hasInvalidCookie = Boolean(rawToken && !session)
  const { pathname } = request.nextUrl

  if (pathname === "/auth/logout") {
    return NextResponse.next()
  }

  if (pathname === "/login") {
    if (session) {
      return NextResponse.redirect(new URL("/", request.url))
    }
    const response = NextResponse.next()
    if (hasInvalidCookie) {
      clearAuthCookie(response, request)
    }
    return response
  }

  if (!session && !pathname.startsWith("/auth/feishu/callback") && !pathname.startsWith("/api/auth/external")) {
    const response = NextResponse.redirect(new URL("/login", request.url))
    if (hasInvalidCookie) {
      clearAuthCookie(response, request)
    }
    return response
  }

  if (session && isAdminOnlyPath(pathname) && session.role !== "ADMIN") {
    return NextResponse.redirect(new URL("/apps", request.url))
  }

  return NextResponse.next()
}

export const config = {
  matcher: ["/((?!_next/static|_next/image|favicon.ico|icon.png|icon.svg|logo.svg).*)"],
}
