"use client"

import { Switch as SwitchPrimitive } from "@base-ui/react/switch"

import { cn } from "@/lib/utils"

function Switch({
  className,
  size = "default",
  ...props
}: SwitchPrimitive.Root.Props & {
  size?: "sm" | "default"
}) {
  return (
    <SwitchPrimitive.Root
      data-slot="switch"
      data-size={size}
      className={cn(
        "peer group/switch relative inline-flex shrink-0 cursor-pointer items-center rounded-full border border-transparent transition-all outline-none after:absolute after:-inset-x-3 after:-inset-y-2 focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 data-[size=default]:h-[18.4px] data-[size=default]:w-[32px] data-[size=sm]:h-[14px] data-[size=sm]:w-[24px] dark:aria-invalid:border-destructive/50 dark:aria-invalid:ring-destructive/40 data-unchecked:border-foreground/10 data-unchecked:bg-input data-unchecked:inset-shadow-[0_1px_2px_0_rgb(0_0_0/0.1)] dark:data-unchecked:border-white/10 dark:data-unchecked:bg-input/80 dark:data-unchecked:inset-shadow-[0_1px_2px_0_rgb(0_0_0/0.35)] data-checked:[--btn-bg:var(--primary)] dark:data-checked:[--btn-bg:color-mix(in_oklch,var(--primary),black_8%)] data-checked:border-[color-mix(in_oklch,var(--btn-bg),black_14%)] data-checked:bg-linear-to-b data-checked:from-[color-mix(in_oklch,var(--btn-bg),white_12%)] data-checked:to-(--btn-bg) data-checked:inset-shadow-[0_1px_0_0_color-mix(in_oklch,var(--btn-bg),white_28%)] data-disabled:cursor-not-allowed data-disabled:opacity-50",
        className
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb
        data-slot="switch-thumb"
        className="pointer-events-none block rounded-full bg-white shadow-[0_1px_2px_0_rgb(0_0_0/0.22),0_0_0_0.5px_rgb(0_0_0/0.06)] ring-0 transition-transform group-data-[size=default]/switch:size-4 group-data-[size=sm]/switch:size-3 group-data-[size=default]/switch:data-checked:translate-x-[calc(100%-2px)] group-data-[size=sm]/switch:data-checked:translate-x-[calc(100%-2px)] group-data-[size=default]/switch:data-unchecked:translate-x-0 group-data-[size=sm]/switch:data-unchecked:translate-x-0"
      />
    </SwitchPrimitive.Root>
  )
}

export { Switch }
