"use client"

import { useEffect } from "react"
import { usePathname, useRouter } from "next/navigation"
import { toast } from "sonner"
import { fetchEnvironments } from "@/lib/api/environments"
import { useLanguage } from "@/contexts/language-context"
import { onAuthChange } from "@/lib/auth"
import { useIsAdmin, useIsAuthenticated } from "@/hooks/use-client-auth"

let checked = false
let checking = false

onAuthChange(() => {
  checked = false
  checking = false
})

export function EmptyEnvironmentReminder() {
  const pathname = usePathname()
  const router = useRouter()
  const { t } = useLanguage()
  const isAuthenticated = useIsAuthenticated()
  const admin = useIsAdmin()

  useEffect(() => {
    if (!isAuthenticated) return
    if (pathname.startsWith("/settings/environments")) return
    if (checked || checking) return
    checking = true

    let cancelled = false
    fetchEnvironments()
      .then((res) => {
        if (cancelled) return
        if (!res.success) return
        checked = true
        if (res.data && res.data.length > 0) return
        if (admin) {
          toast.warning(t("env.emptyWarning"), {
            duration: 10000,
            action: {
              label: t("env.goConfigure"),
              onClick: () => router.push("/settings/environments"),
            },
          })
        } else {
          toast.warning(t("env.emptyWarningUser"), { duration: 10000 })
        }
      })
      .catch(() => {})
      .finally(() => {
        checking = false
      })

    return () => {
      cancelled = true
      checking = false
    }
  }, [admin, isAuthenticated, pathname, router, t])

  return null
}
