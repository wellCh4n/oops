import { API_BASE_URL } from "./config"
import {
  clearClientSession,
  handleAuthFailure,
  setClientSession,
  syncClientSession,
} from "@/lib/auth"
import { apiFetch } from "./client"
import { ApiResponse } from "./types"

export interface LoginResult {
  token: string
  id: string
  username: string
  role: string
}

export interface CurrentUser {
  id: string
  username: string
  email: string | null
  role: string
  accessToken: string | null
}

export async function getFeishuLoginUrl(): Promise<string> {
  const res = await apiFetch("/api/auth/external/feishu/redirect")
  const data = await res.json() as ApiResponse<string>
  if (!data.success || !data.data) {
    throw new Error(data.message || "Failed to get Feishu login URL")
  }
  return data.data
}

export async function getCurrentUser(): Promise<CurrentUser | null> {
  try {
    const res = await fetch(`${API_BASE_URL}/api/users/me`, {
      credentials: "include",
    })
    if (res.status === 401) {
      void handleAuthFailure()
      return null
    }
    if (!res.ok) {
      return null
    }
    const data = await res.json() as ApiResponse<CurrentUser>
    if (!data.success || !data.data) {
      return null
    }
    syncClientSession({
      userId: data.data.id,
      username: data.data.username,
      role: data.data.role,
    })
    return data.data
  } catch {
    return null
  }
}

export async function login(username: string, password: string): Promise<LoginResult> {
  const res = await fetch(`${API_BASE_URL}/api/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ username, password }),
  })
  if (!res.ok) {
    const err = await res.json().catch(() => null) as ApiResponse<unknown> | null
    throw new Error(err?.message || `Login failed (${res.status})`)
  }
  const data = await res.json() as ApiResponse<LoginResult>
  if (!data.success || !data.data) {
    throw new Error(data.message || "Login failed")
  }
  setClientSession({
    userId: data.data.id,
    username: data.data.username,
    role: data.data.role,
  })
  return data.data
}

export async function logout(): Promise<void> {
  const makeSignal = () =>
    typeof AbortSignal !== "undefined" && typeof AbortSignal.timeout === "function"
      ? AbortSignal.timeout(5000)
      : undefined

  // Same-origin Next.js route clears the HttpOnly cookie on the page host reliably
  // even if the backend API is temporarily unavailable.
  const res = await fetch("/auth/logout", {
    method: "POST",
    credentials: "same-origin",
    signal: makeSignal(),
  })
  if (!res.ok) {
    throw new Error(`Logout failed (${res.status})`)
  }
  if (API_BASE_URL) {
    await fetch(`${API_BASE_URL}/api/auth/logout`, {
      method: "POST",
      credentials: "include",
      signal: makeSignal(),
    }).catch(() => undefined)
  }
  clearClientSession()
}
