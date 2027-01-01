"use client"

import { createContext, useContext, useEffect, useMemo, useState, ReactNode } from "react"
import type { CurrentUser } from "@/lib/api/auth"
import { useCurrentUserStore } from "@/store/current-user"

interface DocContextValue {
  accessToken: string | null
  baseUrl: string
  ready: boolean
}

const DocContext = createContext<DocContextValue>({
  accessToken: null,
  baseUrl: "",
  ready: false,
})

interface DocProviderProps {
  initialBaseUrl?: string
  initialUser?: CurrentUser | null
  initialLoaded?: boolean
  children: ReactNode
}

export function DocProvider({
  initialBaseUrl = "",
  initialUser = null,
  initialLoaded = false,
  children,
}: DocProviderProps) {
  const [baseUrl, setBaseUrl] = useState(initialBaseUrl)
  const storeUser = useCurrentUserStore((state) => state.user)
  const storeLoaded = useCurrentUserStore((state) => state.loaded)
  const loadCurrentUser = useCurrentUserStore((state) => state.load)
  const setCurrentUser = useCurrentUserStore((state) => state.setUser)

  useEffect(() => {
    const origin = window.location.origin
    if (origin && origin !== baseUrl) {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setBaseUrl(origin)
    }
  }, [baseUrl])

  useEffect(() => {
    if (storeLoaded) return
    if (initialLoaded) {
      setCurrentUser(initialUser)
      return
    }
    loadCurrentUser()
  }, [storeLoaded, initialLoaded, initialUser, setCurrentUser, loadCurrentUser])

  const ready = storeLoaded || initialLoaded
  const accessToken = storeLoaded
    ? (storeUser?.accessToken ?? null)
    : (initialUser?.accessToken ?? null)

  const value = useMemo(
    () => ({ accessToken, baseUrl, ready }),
    [accessToken, baseUrl, ready]
  )

  return (
    <DocContext.Provider value={value}>
      {children}
    </DocContext.Provider>
  )
}

export function useDocContext() {
  return useContext(DocContext)
}
