"use client"

import React, { createContext, useCallback, useContext, useMemo, useState } from "react"
import {
  DEFAULT_PREFERENCES,
  PREFERENCE_COOKIES,
  UserPreferences,
  parsePageSize,
  parseSidebarWidth,
  writePreferenceCookie,
} from "@/lib/preferences"

interface PreferencesContextType extends UserPreferences {
  setOwnerOnly: (value: boolean) => void
  setOperatorMine: (value: boolean) => void
  setPageSize: (size: number) => void
  setSidebarGroupExpanded: (groupTitle: string, expanded: boolean) => void
  setSidebarWidth: (width: number) => void
}

const PreferencesContext = createContext<PreferencesContextType>({
  ...DEFAULT_PREFERENCES,
  setOwnerOnly: () => {},
  setOperatorMine: () => {},
  setPageSize: () => {},
  setSidebarGroupExpanded: () => {},
  setSidebarWidth: () => {},
})

export function PreferencesProvider({
  children,
  initialPreferences = DEFAULT_PREFERENCES,
}: {
  children: React.ReactNode
  initialPreferences?: UserPreferences
}) {
  const [ownerOnly, setOwnerOnlyState] = useState<boolean>(
    initialPreferences.ownerOnly
  )
  const [operatorMine, setOperatorMineState] = useState<boolean>(
    initialPreferences.operatorMine
  )
  const [pageSize, setPageSizeState] = useState<number>(
    initialPreferences.pageSize
  )
  const [sidebarExpandedGroups, setSidebarExpandedGroupsState] = useState<string[]>(
    initialPreferences.sidebarExpandedGroups
  )
  const [sidebarWidth, setSidebarWidthState] = useState<number>(
    initialPreferences.sidebarWidth
  )

  const setOwnerOnly = useCallback((value: boolean) => {
    setOwnerOnlyState(value)
    writePreferenceCookie(PREFERENCE_COOKIES.ownerOnly, value ? "true" : "false")
  }, [])

  const setOperatorMine = useCallback((value: boolean) => {
    setOperatorMineState(value)
    writePreferenceCookie(PREFERENCE_COOKIES.operatorMine, value ? "true" : "false")
  }, [])

  const setPageSize = useCallback((size: number) => {
    const valid = parsePageSize(size)
    setPageSizeState(valid)
    writePreferenceCookie(PREFERENCE_COOKIES.pageSize, String(valid))
  }, [])

  const setSidebarGroupExpanded = useCallback(
    (groupTitle: string, expanded: boolean) => {
      const next = expanded
        ? Array.from(new Set([...sidebarExpandedGroups, groupTitle]))
        : sidebarExpandedGroups.filter((title) => title !== groupTitle)
      setSidebarExpandedGroupsState(next)
      writePreferenceCookie(PREFERENCE_COOKIES.sidebarGroups, next.join(","))
    },
    [sidebarExpandedGroups]
  )

  const setSidebarWidth = useCallback((width: number) => {
    const valid = parseSidebarWidth(width)
    setSidebarWidthState(valid)
    writePreferenceCookie(PREFERENCE_COOKIES.sidebarWidth, String(valid))
  }, [])

  const value = useMemo<PreferencesContextType>(
    () => ({
      ownerOnly,
      operatorMine,
      pageSize,
      sidebarExpandedGroups,
      sidebarWidth,
      setOwnerOnly,
      setOperatorMine,
      setPageSize,
      setSidebarGroupExpanded,
      setSidebarWidth,
    }),
    [
      ownerOnly,
      operatorMine,
      pageSize,
      sidebarExpandedGroups,
      sidebarWidth,
      setOwnerOnly,
      setOperatorMine,
      setPageSize,
      setSidebarGroupExpanded,
      setSidebarWidth,
    ]
  )

  return (
    <PreferencesContext.Provider value={value}>
      {children}
    </PreferencesContext.Provider>
  )
}

export function usePreferences() {
  return useContext(PreferencesContext)
}

/**
 * Resolves the page size for a list: an explicit value (typically the `size` URL query
 * param) wins, otherwise the last size the user picked is restored.
 */
export function usePageSize(explicitSize?: string | number | null) {
  const { pageSize, setPageSize } = usePreferences()
  const size = parsePageSize(explicitSize, pageSize)
  return { size, rememberSize: setPageSize }
}
