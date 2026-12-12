"use client"

import { usePathname, useRouter } from "next/navigation"
import { Suspense, useEffect, useState } from "react"
import { SidebarProvider, SidebarInset } from "@/components/ui/sidebar"
import { AppSidebar } from "@/components/app-sidebar"
import { Toaster } from "@/components/ui/sonner"
import { getToken, isAdmin } from "@/lib/auth"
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
}: {
  children: React.ReactNode
  defaultSidebarOpen?: boolean
  initialLocale: Locale
  initialPreferences: UserPreferences
}) {
  const pathname = usePathname()
  const router = useRouter()
  const isLoginPage = pathname === "/login"
  const isPublicPage = pathname === "/auth/feishu/callback"
  const loadFeatures = useFeaturesStore((s) => s.load)
  const [cmdOpen, setCmdOpen] = useState(false)
  const [mounted, setMounted] = useState(false)

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setMounted(true)
  }, [])

  useEffect(() => {
    if (!isLoginPage && !isPublicPage && !getToken()) {
      router.replace("/login")
    }
  }, [isLoginPage, isPublicPage, router])

  useEffect(() => {
    if (!isLoginPage && !isPublicPage && getToken() && isAdminOnlyPath(pathname) && !isAdmin()) {
      router.replace("/apps")
    }
  }, [isLoginPage, isPublicPage, pathname, router])

  useEffect(() => {
    loadFeatures()
  }, [loadFeatures])

  const adminBlocked = mounted
    && !isLoginPage
    && !isPublicPage
    && isAdminOnlyPath(pathname)
    && !isAdmin()

  const layout = (
    <LanguageProvider initialLocale={initialLocale}>
      <PreferencesProvider initialPreferences={initialPreferences}>
        {children}
        <Toaster position="top-right" />
      </PreferencesProvider>
    </LanguageProvider>
  )

  if (isLoginPage || isPublicPage) {
    return layout
  }

  return (
    <LanguageProvider initialLocale={initialLocale}>
      <PreferencesProvider initialPreferences={initialPreferences}>
        <AppShell
          defaultSidebarOpen={defaultSidebarOpen}
          adminBlocked={adminBlocked}
          cmdOpen={cmdOpen}
          setCmdOpen={setCmdOpen}
        >
          {children}
        </AppShell>
      </PreferencesProvider>
    </LanguageProvider>
  )
}

function AppShell({
  defaultSidebarOpen,
  adminBlocked,
  cmdOpen,
  setCmdOpen,
  children,
}: {
  defaultSidebarOpen?: boolean
  adminBlocked: boolean
  cmdOpen: boolean
  setCmdOpen: (open: boolean) => void
  children: React.ReactNode
}) {
  const { sidebarWidth, setSidebarWidth } = usePreferences()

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
