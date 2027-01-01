"use client"

import { createContext, useContext, useEffect, useState } from "react"
import { onSessionChange, type ClientSession } from "@/lib/auth"

const AuthSessionContext = createContext<ClientSession | null>(null)

function serializeSessionKey(session: ClientSession | null): string {
  return session ? `${session.userId}:${session.username}:${session.role}` : ""
}

export function AuthSessionProvider({
  initialSession,
  children,
}: {
  initialSession: ClientSession | null
  children: React.ReactNode
}) {
  const initialKey = serializeSessionKey(initialSession)
  const [override, setOverride] = useState<{
    baseKey: string
    session: ClientSession | null
  } | null>(null)

  useEffect(() => {
    return onSessionChange((nextSession) => {
      setOverride({ baseKey: initialKey, session: nextSession })
    })
  }, [initialKey])

  const session = override && override.baseKey === initialKey
    ? override.session
    : initialSession

  return (
    <AuthSessionContext.Provider value={session}>
      {children}
    </AuthSessionContext.Provider>
  )
}

export function useAuthSession(): ClientSession | null {
  return useContext(AuthSessionContext)
}
