import { API_BASE_URL } from "@/lib/api/config"
import {
  AUTH_USER_ID_KEY,
  AUTH_USERNAME_KEY,
  AUTH_ROLE_KEY,
} from "@/lib/auth-keys"
import type { ClientSession } from "@/lib/jwt"

export type { ClientSession }

const authChangeListeners = new Set<() => void>()
const sessionChangeListeners = new Set<(session: ClientSession | null) => void>()

export function onAuthChange(listener: () => void): () => void {
  authChangeListeners.add(listener)
  return () => {
    authChangeListeners.delete(listener)
  }
}

export function onSessionChange(listener: (session: ClientSession | null) => void): () => void {
  sessionChangeListeners.add(listener)
  return () => {
    sessionChangeListeners.delete(listener)
  }
}

function notifyAuthChange() {
  authChangeListeners.forEach((listener) => listener())
}

function notifySessionChange(session: ClientSession | null) {
  sessionChangeListeners.forEach((listener) => listener(session))
}

function clearLegacyLocalStorage() {
  if (typeof localStorage !== "undefined") {
    localStorage.removeItem(AUTH_USER_ID_KEY)
    localStorage.removeItem(AUTH_USERNAME_KEY)
    localStorage.removeItem(AUTH_ROLE_KEY)
  }
}

export function setClientSession(session: ClientSession) {
  notifyAuthChange()
  notifySessionChange(session)
}

export function syncClientSession(session: ClientSession) {
  notifySessionChange(session)
}

export function clearClientSession() {
  clearLegacyLocalStorage()
  notifyAuthChange()
  notifySessionChange(null)
}

let authFailureInFlight: Promise<void> | null = null

export function handleAuthFailure(): Promise<void> {
  clearClientSession()
  if (typeof window === "undefined") {
    return Promise.resolve()
  }
  if (authFailureInFlight) {
    return authFailureInFlight
  }
  const makeSignal = () =>
    typeof AbortSignal !== "undefined" && typeof AbortSignal.timeout === "function"
      ? AbortSignal.timeout(3000)
      : undefined

  // Clear via same-origin Next.js route first so the page host's HttpOnly cookie is removed
  // even when the backend is unavailable, plus notify backend when running cross-port.
  const clearRequests: Promise<unknown>[] = [
    fetch("/auth/logout", {
      method: "POST",
      credentials: "same-origin",
      signal: makeSignal(),
    }).catch(() => undefined),
  ]
  if (API_BASE_URL) {
    clearRequests.push(
      fetch(`${API_BASE_URL}/api/auth/logout`, {
        method: "POST",
        credentials: "include",
        signal: makeSignal(),
      }).catch(() => undefined)
    )
  }

  const request: Promise<void> = Promise.all(clearRequests)
    .then(() => undefined)
    .finally(() => {
      authFailureInFlight = null
      if (window.location.pathname !== "/login") {
        window.location.replace("/login")
      }
    })
  authFailureInFlight = request
  return request
}
