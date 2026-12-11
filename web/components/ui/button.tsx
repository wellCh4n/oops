import { Button as ButtonPrimitive } from "@base-ui/react/button"
import { cva, type VariantProps } from "class-variance-authority"

import { cn } from "@/lib/utils"

// Cloudflare Kumo-inspired 4-layer tactile surface for solid emphasis buttons
// (default / destructive): subtle vertical top-lit gradient, 1px top inner bevel
// highlight, darker same-hue 1px border, and crisp drop shadow.
const emphasisSurface =
  "border border-[color-mix(in_oklch,var(--btn-bg),black_14%)] dark:border-[color-mix(in_oklch,var(--btn-bg),black_20%)] bg-linear-to-b from-[color-mix(in_oklch,var(--btn-bg),white_15%)] to-(--btn-bg) shadow-[0_1px_2px_0_rgb(0_0_0/0.08)] dark:shadow-[0_1px_2px_0_rgb(0_0_0/0.35)] inset-shadow-[0_1px_0_0_color-mix(in_oklch,var(--btn-bg),white_32%)] dark:inset-shadow-[0_1px_0_0_color-mix(in_oklch,var(--btn-bg),white_28%)] hover:from-[color-mix(in_oklch,var(--btn-bg),white_28%)] hover:to-[color-mix(in_oklch,var(--btn-bg),white_6%)] active:not-aria-[haspopup]:from-[color-mix(in_oklch,var(--btn-bg),black_4%)] active:not-aria-[haspopup]:to-(--btn-bg) active:not-aria-[haspopup]:shadow-none active:not-aria-[haspopup]:inset-shadow-[0_1px_2px_0_rgb(0_0_0/0.25)]"

const buttonVariants = cva(
  // No border on the base: ghost and link stay borderless while tactile variants
  // carry their own 1px border (border-box keeps visual height identical across all).
  "group/button inline-flex shrink-0 cursor-pointer items-center justify-center rounded-md text-sm font-medium whitespace-nowrap transition-all outline-none select-none disabled:cursor-not-allowed focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 active:not-aria-[haspopup]:translate-y-px disabled:pointer-events-none disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 dark:aria-invalid:border-destructive/50 dark:aria-invalid:ring-destructive/40 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
  {
    variants: {
      variant: {
        default: cn(
          "[--btn-bg:var(--primary)] dark:[--btn-bg:color-mix(in_oklch,var(--primary),black_8%)] text-primary-foreground",
          emphasisSurface
        ),
        outline:
          "border border-foreground/12 bg-background bg-clip-padding text-foreground shadow-xs hover:border-foreground/16 hover:bg-muted active:not-aria-[haspopup]:bg-[color-mix(in_oklab,var(--muted),black_2.5%)] active:not-aria-[haspopup]:shadow-none active:not-aria-[haspopup]:inset-shadow-[0_1px_2px_0_rgb(0_0_0/0.06)] aria-expanded:bg-muted aria-expanded:text-foreground dark:border-white/14 dark:bg-[oklch(0.21_0_0)] dark:shadow-[0_1px_2px_0_rgb(0_0_0/0.35)] dark:hover:border-white/20 dark:hover:bg-[oklch(0.255_0_0)] dark:active:not-aria-[haspopup]:bg-[oklch(0.195_0_0)] dark:active:not-aria-[haspopup]:inset-shadow-[0_1px_2px_0_rgb(0_0_0/0.35)] dark:aria-expanded:bg-input/50",
        secondary:
          "border border-foreground/8 bg-secondary bg-clip-padding text-secondary-foreground shadow-[0_1px_1px_0_rgb(0_0_0/0.03)] hover:border-foreground/12 hover:bg-[color-mix(in_oklab,var(--secondary),black_3.5%)] active:not-aria-[haspopup]:shadow-none active:not-aria-[haspopup]:inset-shadow-[0_1px_2px_0_rgb(0_0_0/0.06)] aria-expanded:bg-secondary aria-expanded:text-secondary-foreground dark:border-white/10 dark:shadow-[0_1px_2px_0_rgb(0_0_0/0.25)] dark:hover:border-white/16 dark:hover:bg-[color-mix(in_oklab,var(--secondary),white_6%)]",
        ghost:
          "hover:bg-muted hover:text-foreground aria-expanded:bg-muted aria-expanded:text-foreground dark:hover:bg-muted/50",
        // The three semantic variants below are the project's own: destructive
        // shares the solid emphasis tactile treatment, warning/success stay tinted-outlined.
        destructive: cn(
          "[--btn-bg:var(--destructive)] dark:[--btn-bg:oklch(0.55_0.22_25)] text-white focus-visible:ring-destructive/20 dark:focus-visible:ring-destructive/40",
          emphasisSurface
        ),
        warning:
          "border border-warning/42 bg-[color-mix(in_oklab,var(--warning)_8%,var(--background))] bg-clip-padding text-[color-mix(in_oklab,var(--warning),black_22%)] shadow-[0_1px_2px_0_rgb(0_0_0/0.04)] hover:border-warning/58 hover:bg-[color-mix(in_oklab,var(--warning)_14%,var(--background))] active:not-aria-[haspopup]:shadow-none focus-visible:ring-warning/20 dark:border-warning/35 dark:bg-[color-mix(in_oklab,var(--warning)_11%,oklch(0.19_0_0))] dark:text-warning dark:shadow-[0_1px_2px_0_rgb(0_0_0/0.3)] dark:hover:border-warning/50 dark:hover:bg-[color-mix(in_oklab,var(--warning)_18%,oklch(0.19_0_0))] dark:focus-visible:ring-warning/40",
        success:
          "border border-success/40 bg-[color-mix(in_oklab,var(--success)_8%,var(--background))] bg-clip-padding text-[color-mix(in_oklab,var(--success),black_14%)] shadow-[0_1px_2px_0_rgb(0_0_0/0.04)] hover:border-success/56 hover:bg-[color-mix(in_oklab,var(--success)_14%,var(--background))] active:not-aria-[haspopup]:shadow-none focus-visible:ring-success/20 dark:border-success/35 dark:bg-[color-mix(in_oklab,var(--success)_11%,oklch(0.19_0_0))] dark:text-success dark:shadow-[0_1px_2px_0_rgb(0_0_0/0.3)] dark:hover:border-success/50 dark:hover:bg-[color-mix(in_oklab,var(--success)_18%,oklch(0.19_0_0))] dark:focus-visible:ring-success/40",
        link: "text-primary underline-offset-4 hover:underline",
      },
      size: {
        // base-vega sizes its icon padding off a `data-icon` attribute that the
        // lucide icons used throughout this app never emit, so every button with
        // an icon collapsed to the tightest padding. The `has-[>svg]:` rules below
        // are the project's original scale and do match plain SVG children.
        default:
          "h-9 gap-2 px-4 py-2 has-[>svg]:px-3 in-data-[slot=button-group]:rounded-md",
        xs: "h-6 gap-1 rounded-[min(var(--radius-md),8px)] px-2 text-xs has-[>svg]:px-1.5 in-data-[slot=button-group]:rounded-md [&_svg:not([class*='size-'])]:size-3",
        sm: "h-8 gap-1.5 rounded-[min(var(--radius-md),10px)] px-3 has-[>svg]:px-2.5 in-data-[slot=button-group]:rounded-md",
        lg: "h-10 gap-2 px-6 has-[>svg]:px-4",
        icon: "size-9",
        "icon-xs":
          "size-6 rounded-[min(var(--radius-md),8px)] in-data-[slot=button-group]:rounded-md [&_svg:not([class*='size-'])]:size-3",
        "icon-sm":
          "size-8 rounded-[min(var(--radius-md),10px)] in-data-[slot=button-group]:rounded-md",
        "icon-lg": "size-10",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  }
)

function Button({
  className,
  variant = "default",
  size = "default",
  ...props
}: ButtonPrimitive.Props & VariantProps<typeof buttonVariants>) {
  return (
    <ButtonPrimitive
      data-slot="button"
      className={cn(buttonVariants({ variant, size, className }))}
      {...props}
    />
  )
}

export { Button, buttonVariants }
