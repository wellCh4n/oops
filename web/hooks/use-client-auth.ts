"use client"

import { useSyncExternalStore } from "react"
import { getUserId, isAdmin, onAuthChange } from "@/lib/auth"

export function useIsAdmin() {
  return useSyncExternalStore(onAuthChange, isAdmin, () => false)
}

export function useUserId() {
  return useSyncExternalStore(onAuthChange, getUserId, () => null)
}
