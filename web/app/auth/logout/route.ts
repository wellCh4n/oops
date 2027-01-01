import { NextResponse } from "next/server"
import type { NextRequest } from "next/server"
import { AUTH_TOKEN_COOKIE } from "@/lib/auth-keys"

function isSecureRequest(request: NextRequest): boolean {
  const forwardedProto = request.headers.get("x-forwarded-proto")?.split(",")[0]?.trim().toLowerCase()
  if (forwardedProto) {
    return forwardedProto === "https"
  }
  return request.nextUrl.protocol === "https:"
}

export async function POST(request: NextRequest) {
  const response = NextResponse.json({ success: true, message: null, data: true })
  response.cookies.set(AUTH_TOKEN_COOKIE, "", {
    path: "/",
    httpOnly: true,
    sameSite: "lax",
    secure: isSecureRequest(request),
    maxAge: 0,
    expires: new Date(0),
  })
  return response
}
