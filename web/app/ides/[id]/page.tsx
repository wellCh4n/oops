"use client"

import { Suspense, use, useEffect, useState } from "react"
import { useSearchParams, useRouter } from "next/navigation"
import { Rocket } from "lucide-react"
import { useLanguage } from "@/contexts/language-context"
import { ContentPage } from "@/components/content-page"
import { useFeaturesStore } from "@/store/features"
import { getApplication } from "@/lib/api/applications"
import { toast } from "sonner"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"

function IDEInstancePageContent({ id }: { id: string }) {
  const { t } = useLanguage()
  const { features, loaded } = useFeaturesStore()
  const searchParams = useSearchParams()
  const router = useRouter()
  const [showConfirm, setShowConfirm] = useState(false)
  const [publishVisible, setPublishVisible] = useState(false)

  const url = features.ideHost
    ? `${features.ideHttps ? "https" : "http"}://${id}.${features.ideHost}`
    : ""

  const namespace = searchParams.get("namespace")
  const app = searchParams.get("app")

  useEffect(() => {
    if (namespace && app) {
      getApplication(namespace, app)
        .then((res) => {
          if (res.data) {
            setPublishVisible(true)
          } else {
            setPublishVisible(false)
            toast.error(t("ide.publishAppNotFound"))
          }
        })
        .catch(() => {
          setPublishVisible(false)
          toast.error(t("ide.publishAppNotFound"))
        })
    }
  }, [namespace, app, t])

  const handleConfirmPublish = () => {
    setShowConfirm(false)
    if (namespace && app) {
      router.push(`/apps/${namespace}/${app}/publish`)
    }
  }

  return (
    <ContentPage
      title={id}
      disableGutter
      className="-m-4 w-[calc(100%+2rem)] gap-0 min-h-0 overflow-hidden self-stretch"
      bodyClassName="flex flex-1 min-h-0 flex-col pt-0 pb-0 overflow-hidden"
    >
      {url && loaded ? (
        <iframe
          src={url}
          title={t("ide.frameTitle")}
          className="flex-1 min-h-0 w-full border-0"
          allow="clipboard-read; clipboard-write"
        />
      ) : (
        <div className="flex-1 flex items-center justify-center text-muted-foreground text-sm">
          {t("ide.invalidUrl")}
        </div>
      )}

      {publishVisible && (
        <button
          onClick={() => setShowConfirm(true)}
          className="fixed top-0.75 right-3 z-30 flex cursor-pointer items-center gap-2 rounded-full border border-[color-mix(in_oklch,var(--btn-bg),black_14%)] bg-linear-to-b from-[color-mix(in_oklch,var(--btn-bg),white_15%)] to-(--btn-bg) px-3 py-1.5 text-xs font-medium text-primary-foreground shadow-[0_1px_2px_0_rgb(0_0_0/0.12)] inset-shadow-[0_1px_0_0_color-mix(in_oklch,var(--btn-bg),white_32%)] transition-all [--btn-bg:var(--primary)] hover:from-[color-mix(in_oklch,var(--btn-bg),white_28%)] active:translate-y-px active:shadow-none dark:[--btn-bg:color-mix(in_oklch,var(--primary),black_8%)]"
        >
          <Rocket className="size-3.5" />
          <span>{t("ide.publish")}</span>
        </button>
      )}

      <AlertDialog open={showConfirm} onOpenChange={setShowConfirm}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("ide.publishConfirmTitle")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("ide.publishConfirmDesc")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel onClick={() => setShowConfirm(false)}>
              {t("common.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction onClick={handleConfirmPublish}>
              {t("common.confirm")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </ContentPage>
  )
}

export default function IDEInstancePage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params)
  return (
    <Suspense fallback={null}>
      <IDEInstancePageContent id={id} />
    </Suspense>
  )
}
