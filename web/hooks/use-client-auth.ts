"use client"

import { useAuthSession } from "@/contexts/auth-session-context"

export { useAuthSession }

export function useIsAuthenticated(): boolean {
  return useAuthSession() !== null
}

export function useIsAdmin(): boolean {
  return useAuthSession()?.role === "ADMIN"
}

export function useUserId(): string | null {
  return useAuthSession()?.userId || null
}
