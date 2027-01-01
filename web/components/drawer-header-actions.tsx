"use client"

import { RefreshCw, X } from "lucide-react"
import { Button } from "@/components/ui/button"
import { DrawerClose } from "@/components/ui/drawer"
import { useLanguage } from "@/contexts/language-context"

interface DrawerHeaderActionsProps {
  onRefresh: () => void
  loading: boolean
  refreshLabel: string
}

export function DrawerHeaderActions({
  onRefresh,
  loading,
  refreshLabel,
}: DrawerHeaderActionsProps) {
  const { t } = useLanguage()

  return (
    <div className="flex items-center gap-1">
      <Button
        variant="ghost"
        size="icon-sm"
        onClick={onRefresh}
        disabled={loading}
        aria-label={refreshLabel}
      >
        <RefreshCw className={loading ? "animate-spin" : undefined} />
      </Button>
      <DrawerClose
        render={<Button variant="ghost" size="icon-sm" aria-label={t("common.close")} />}
      >
        <X />
      </DrawerClose>
    </div>
  )
}
