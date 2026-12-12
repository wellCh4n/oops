"use client"

import { appColorClass } from "@/lib/app-color"
import { appInitials, normalizeAppIcon } from "@/lib/app-icons"
import { cn } from "@/lib/utils"

interface AppIdentityMarkProps {
  seed: {
    namespace: string
    name: string
    icon?: string | null
  }
  className?: string
}

export function AppIdentityMark({ seed, className }: AppIdentityMarkProps) {
  const icon = normalizeAppIcon(seed.icon)
  const mark = icon ?? appInitials(seed.name)

  return (
    <span
      aria-hidden
      className={cn(
        "inline-flex size-5 shrink-0 select-none items-center justify-center overflow-hidden rounded-[4px] border leading-none",
        icon
          ? "border-black/10 bg-muted/40 text-[18px] dark:border-white/15"
          : [
              appColorClass(seed.namespace, seed.name),
              "font-[650] tracking-[-0.03em] tabular-nums",
              // Two wide capitals can exceed the 18px inside the border.
              /^[MW]{2}$/.test(mark) ? "text-[8.5px]" : "text-[9.5px]",
            ],
        className
      )}
    >
      {mark}
    </span>
  )
}
