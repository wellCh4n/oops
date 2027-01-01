export interface SessionClaims {
  userId: string
  username: string
  role: string
  exp?: number
}

export interface ClientSession {
  userId: string
  username: string
  role: string
}

function decodeBase64UrlUtf8(segment: string): string {
  const normalized = segment.replace(/-/g, "+").replace(/_/g, "/")
  const padded = normalized + "=".repeat((4 - (normalized.length % 4)) % 4)
  if (typeof Buffer !== "undefined") {
    return Buffer.from(padded, "base64").toString("utf-8")
  }
  const binary = atob(padded)
  const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0))
  return new TextDecoder().decode(bytes)
}

export function decodeSessionToken(token: string, nowMs: number = Date.now()): SessionClaims | null {
  try {
    const payload = token.split(".")[1]
    if (!payload) return null
    const json = decodeBase64UrlUtf8(payload)
    const parsed = JSON.parse(json) as {
      sub?: unknown
      userId?: unknown
      role?: unknown
      exp?: unknown
    }
    const exp = typeof parsed.exp === "number" ? parsed.exp : undefined
    if (exp !== undefined && exp * 1000 <= nowMs) {
      return null
    }
    const userId = typeof parsed.userId === "string" ? parsed.userId : ""
    const username = typeof parsed.sub === "string" ? parsed.sub : ""
    if (!userId && !username) {
      return null
    }
    const role = typeof parsed.role === "string" ? parsed.role : ""
    return { userId, username, role, exp }
  } catch {
    return null
  }
}

export function toClientSession(claims: SessionClaims | null): ClientSession | null {
  if (!claims) return null
  return {
    userId: claims.userId,
    username: claims.username,
    role: claims.role,
  }
}
