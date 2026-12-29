"use client"

import { Suspense, useEffect, useRef } from "react"
import { useRouter, useSearchParams } from "next/navigation"
import { Loader2 } from "lucide-react"
import { setAuth } from "@/lib/auth"
import { getCurrentUser, feishuCallback } from "@/lib/api/auth"
import { useLanguage } from "@/contexts/language-context"

function CallbackLoading({ message }: { message: string }) {
  return (
    <div className="flex h-screen flex-col items-center justify-center gap-4 bg-background">
      <Loader2 className="size-10 animate-spin text-primary" />
      <p className="text-sm text-muted-foreground">{message}</p>
    </div>
  )
}

function FeishuCallbackContent() {
  const router = useRouter()
  const searchParams = useSearchParams()
  const { t } = useLanguage()
  const exchangedRef = useRef(false)

  useEffect(() => {
    const code = searchParams.get("code")

    if (!code) {
      router.replace("/login")
      return
    }

    if (exchangedRef.current) {
      return
    }
    exchangedRef.current = true

    feishuCallback(code)
      .then((token) => {
        setAuth(token)
        return getCurrentUser()
      })
      .then((user) => {
        if (!user) {
          throw new Error(t("login.error"))
        }
        router.replace("/")
      })
      .catch((err: Error) => {
        alert(t("login.callback.error") + err.message)
        router.replace("/login")
      })
  }, [router, searchParams, t])

  return <CallbackLoading message={t("login.callback.processing")} />
}

export default function FeishuCallbackPage() {
  return (
    <Suspense fallback={<CallbackLoading message="" />}>
      <FeishuCallbackContent />
    </Suspense>
  )
}
