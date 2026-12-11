"use client"

import { Checkbox as CheckboxPrimitive } from "@base-ui/react/checkbox"

import { cn } from "@/lib/utils"
import { CheckIcon } from "lucide-react"

function Checkbox({ className, ...props }: CheckboxPrimitive.Root.Props) {
  return (
    <CheckboxPrimitive.Root
      data-slot="checkbox"
      className={cn(
        "peer relative flex size-4 shrink-0 cursor-pointer items-center justify-center rounded-[4px] border border-foreground/18 bg-background shadow-xs transition-all outline-none group-has-disabled/field:opacity-50 after:absolute after:-inset-x-3 after:-inset-y-2 hover:border-foreground/28 focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 aria-invalid:aria-checked:border-primary dark:border-white/16 dark:bg-[oklch(0.21_0_0)] dark:hover:border-white/24 dark:aria-invalid:border-destructive/50 dark:aria-invalid:ring-destructive/40 data-checked:[--btn-bg:var(--primary)] dark:data-checked:[--btn-bg:color-mix(in_oklch,var(--primary),black_8%)] data-checked:border-[color-mix(in_oklch,var(--btn-bg),black_14%)] dark:data-checked:border-[color-mix(in_oklch,var(--btn-bg),black_20%)] data-checked:bg-linear-to-b data-checked:from-[color-mix(in_oklch,var(--btn-bg),white_15%)] data-checked:to-(--btn-bg) data-checked:text-primary-foreground data-checked:inset-shadow-[0_1px_0_0_color-mix(in_oklch,var(--btn-bg),white_32%)] dark:data-checked:inset-shadow-[0_1px_0_0_color-mix(in_oklch,var(--btn-bg),white_28%)]",
        className
      )}
      {...props}
    >
      <CheckboxPrimitive.Indicator
        data-slot="checkbox-indicator"
        className="grid place-content-center text-current transition-none [&>svg]:size-3.5"
      >
        <CheckIcon />
      </CheckboxPrimitive.Indicator>
    </CheckboxPrimitive.Root>
  )
}

export { Checkbox }
