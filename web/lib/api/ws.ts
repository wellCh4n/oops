import { API_BASE_URL } from "./config"
import { getToken } from "@/lib/auth"

/**
 * Builds a WebSocket URL for a backend endpoint.
 *
 * When the backend shares the page's hostname (same-origin reverse proxy or localhost cross-port
 * development), the browser automatically sends the `auth_token` cookie during the WebSocket
 * upgrade handshake, keeping the JWT out of URLs and proxy access logs. Only falls back to
 * `?token=` when connecting to a different host where the cookie will not be attached.
 */
export function buildWebSocketUrl(path: string): string {
  const baseHttpUrl = API_BASE_URL.startsWith("http")
    ? API_BASE_URL
    : `${window.location.protocol}//${window.location.host}${API_BASE_URL}`
  const normalizedPath = path.startsWith("/") ? path : `/${path}`
  const url = new URL(`${baseHttpUrl}${normalizedPath}`)
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:"

  if (url.hostname !== window.location.hostname) {
    const token = getToken()
    if (token) {
      url.searchParams.set("token", token)
    }
  }

  return url.toString()
}
