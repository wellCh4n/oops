import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"
import { AUTH_TOKEN_COOKIE } from "@/lib/auth-keys"
import { decodeSessionToken } from "@/lib/jwt"
import { resolveServerApiBaseUrl } from "@/lib/server-api"
import type { ApiResponse } from "@/lib/api/types"

const DEFAULT_COOKIE_MAX_AGE_SECONDS = 7 * 24 * 3600

function isSecureRequest(request: NextRequest): boolean {
  const forwardedProto = request.headers.get("x-forwarded-proto")?.split(",")[0]?.trim().toLowerCase()
  if (forwardedProto) {
    return forwardedProto === "https"
  }
  return request.nextUrl.protocol === "https:"
}

function redirectTo(location: string): NextResponse {
  return new NextResponse(null, {
    status: 302,
    headers: { Location: location },
  })
}

export async function GET(request: NextRequest) {
  const code = request.nextUrl.searchParams.get("code")?.trim() ?? ""
  if (!code) {
    return redirectTo("/login")
  }

  const backendUrl = resolveServerApiBaseUrl()
  if (!backendUrl) {
    // Fallback for multi-container reverse-proxy deployments where INTERNAL_API_URL
    // is not injected into the frontend container: hand off over same-origin /api/.
    return redirectTo(`/api/auth/external/feishu/callback?code=${encodeURIComponent(code)}`)
  }

  try {
    const forwardedHeaders: Record<string, string> = {}
    const forwardedProto = request.headers.get("x-forwarded-proto")
    if (forwardedProto) {
      forwardedHeaders["X-Forwarded-Proto"] = forwardedProto
    } else if (request.nextUrl.protocol === "https:") {
      forwardedHeaders["X-Forwarded-Proto"] = "https"
    }

    const res = await fetch(
      `${backendUrl}/api/auth/external/feishu/callback?code=${encodeURIComponent(code)}`,
      {
        method: "POST",
        cache: "no-store",
        headers: forwardedHeaders,
        signal: AbortSignal.timeout(15000),
      }
    )
    if (!res.ok) {
      console.error("Feishu callback failed with HTTP status:", res.status)
      return redirectTo("/login?error=callback_failed")
    }
    const body = (await res.json().catch(() => null)) as ApiResponse<string> | null
    if (!body?.success || !body.data) {
      console.error("Feishu callback failed:", body?.message || "invalid response")
      return redirectTo("/login?error=callback_failed")
    }

    const token = body.data
    const claims = decodeSessionToken(token)
    const maxAge = claims?.exp
      ? Math.max(1, Math.floor(claims.exp - Date.now() / 1000))
      : DEFAULT_COOKIE_MAX_AGE_SECONDS

    const response = redirectTo("/")
    response.cookies.set(AUTH_TOKEN_COOKIE, token, {
      path: "/",
      httpOnly: true,
      sameSite: "lax",
      secure: isSecureRequest(request),
      maxAge,
    })
    return response
  } catch (err) {
    console.error("Feishu callback request error:", err)
    return redirectTo("/login?error=callback_failed")
  }
}
