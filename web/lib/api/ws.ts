import { API_BASE_URL } from "./config"

/**
 * Builds a WebSocket URL for a backend endpoint.
 *
 * The browser automatically sends the HttpOnly `auth_token` cookie during the
 * WebSocket upgrade handshake (both in same-origin reverse-proxy deployments
 * and localhost cross-port development), keeping credentials out of URLs and
 * proxy access logs.
 */
export function buildWebSocketUrl(path: string): string {
  const baseHttpUrl = API_BASE_URL.startsWith("http")
    ? API_BASE_URL
    : `${window.location.protocol}//${window.location.host}${API_BASE_URL}`
  const normalizedPath = path.startsWith("/") ? path : `/${path}`
  const url = new URL(`${baseHttpUrl}${normalizedPath}`)
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:"
  return url.toString()
}
