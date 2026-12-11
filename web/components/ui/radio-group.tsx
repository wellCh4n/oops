"use client"

import { Radio as RadioPrimitive } from "@base-ui/react/radio"
import { RadioGroup as RadioGroupPrimitive } from "@base-ui/react/radio-group"

import { cn } from "@/lib/utils"

function RadioGroup({ className, ...props }: RadioGroupPrimitive.Props) {
  return (
    <RadioGroupPrimitive
      data-slot="radio-group"
      className={cn("grid w-full gap-3", className)}
      {...props}
    />
  )
}

function RadioGroupItem({ className, ...props }: RadioPrimitive.Root.Props) {
  return (
    <RadioPrimitive.Root
      data-slot="radio-group-item"
      className={cn(
        "group/radio-group-item peer relative flex aspect-square size-4 shrink-0 cursor-pointer rounded-full border border-foreground/18 bg-background shadow-xs transition-all outline-none after:absolute after:-inset-x-3 after:-inset-y-2 hover:border-foreground/28 focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 aria-invalid:aria-checked:border-primary dark:border-white/16 dark:bg-[oklch(0.21_0_0)] dark:hover:border-white/24 dark:aria-invalid:border-destructive/50 dark:aria-invalid:ring-destructive/40 data-checked:[--btn-bg:var(--primary)] dark:data-checked:[--btn-bg:color-mix(in_oklch,var(--primary),black_8%)] data-checked:border-[color-mix(in_oklch,var(--btn-bg),black_14%)] dark:data-checked:border-[color-mix(in_oklch,var(--btn-bg),black_20%)] data-checked:bg-linear-to-b data-checked:from-[color-mix(in_oklch,var(--btn-bg),white_15%)] data-checked:to-(--btn-bg) data-checked:text-primary-foreground data-checked:inset-shadow-[0_1px_0_0_color-mix(in_oklch,var(--btn-bg),white_32%)] dark:data-checked:inset-shadow-[0_1px_0_0_color-mix(in_oklch,var(--btn-bg),white_28%)]",
        className
      )}
      {...props}
    >
      <RadioPrimitive.Indicator
        data-slot="radio-group-indicator"
        className="flex size-4 items-center justify-center"
      >
        <span className="absolute top-1/2 left-1/2 size-2 -translate-x-1/2 -translate-y-1/2 rounded-full bg-white shadow-[0_1px_1px_0_rgb(0_0_0/0.2)]" />
      </RadioPrimitive.Indicator>
    </RadioPrimitive.Root>
  )
}

export { RadioGroup, RadioGroupItem }
