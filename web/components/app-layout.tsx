"use client"

import { usePathname } from "next/navigation"
import { Suspense, useEffect, useState } from "react"
import { SidebarProvider, SidebarInset } from "@/components/ui/sidebar"
import { AppSidebar } from "@/components/app-sidebar"
import { Toaster } from "@/components/ui/sonner"
import type { ClientSession } from "@/lib/auth"
import { AuthSessionProvider } from "@/contexts/auth-session-context"
import { useIsAdmin } from "@/hooks/use-client-auth"
import { LanguageProvider } from "@/contexts/language-context"
import { PreferencesProvider, usePreferences } from "@/contexts/preferences-context"
import { Locale } from "@/lib/i18n"
import { UserPreferences } from "@/lib/preferences"
import { useFeaturesStore } from "@/store/features"
import { CommandPalette } from "@/components/command-palette"
import { EmptyEnvironmentReminder } from "@/components/empty-environment-reminder"
import { isAdminOnlyPath } from "@/lib/nav-config"

export function AppLayout({
  children,
  defaultSidebarOpen,
  initialLocale,
  initialPreferences,
  initialSession,
}: {
  children: React.ReactNode
  defaultSidebarOpen?: boolean
  initialLocale: Locale
  initialPreferences: UserPreferences
  initialSession: ClientSession | null
}) {
  const pathname = usePathname()
  const isLoginPage = pathname === "/login"
  const loadFeatures = useFeaturesStore((s) => s.load)
  const [cmdOpen, setCmdOpen] = useState(false)

  useEffect(() => {
    loadFeatures()
  }, [loadFeatures])

  return (
    <AuthSessionProvider initialSession={initialSession}>
      <LanguageProvider initialLocale={initialLocale}>
        <PreferencesProvider initialPreferences={initialPreferences}>
          {isLoginPage ? (
            <>
              {children}
              <Toaster position="top-right" />
            </>
          ) : (
            <AppShell
              pathname={pathname}
              defaultSidebarOpen={defaultSidebarOpen}
              cmdOpen={cmdOpen}
              setCmdOpen={setCmdOpen}
            >
              {children}
            </AppShell>
          )}
        </PreferencesProvider>
      </LanguageProvider>
    </AuthSessionProvider>
  )
}

function AppShell({
  pathname,
  defaultSidebarOpen,
  cmdOpen,
  setCmdOpen,
  children,
}: {
  pathname: string
  defaultSidebarOpen?: boolean
  cmdOpen: boolean
  setCmdOpen: (open: boolean) => void
  children: React.ReactNode
}) {
  const { sidebarWidth, setSidebarWidth } = usePreferences()
  const admin = useIsAdmin()
  const adminBlocked = isAdminOnlyPath(pathname) && !admin

  return (
    <SidebarProvider
      defaultOpen={defaultSidebarOpen}
      defaultWidth={sidebarWidth}
      onWidthChange={setSidebarWidth}
    >
      <Suspense fallback={null}>
        <AppSidebar onOpenCommandPalette={() => setCmdOpen(true)} />
      </Suspense>
      <SidebarInset className="overflow-x-auto overflow-y-auto overscroll-y-none">
        <div className="flex min-h-full flex-col gap-4 p-4 min-w-[720px]">
          {adminBlocked ? null : children}
        </div>
      </SidebarInset>
      <Toaster position="top-right" />
      <CommandPalette open={cmdOpen} onOpenChange={setCmdOpen} />
      <EmptyEnvironmentReminder />
    </SidebarProvider>
  )
}
