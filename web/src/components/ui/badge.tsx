import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"
import { Slot } from "radix-ui"

import { cn } from "@/lib/utils"

// 4zrcin 徽章配方：状态语义走小面积 tint（/12 底 + /25 边 + 同色文字），
// 不做大面积填充。default=实心主色，secondary/outline 是中性档，
// muted 是纯灰档，danger 与 destructive 同为危险 tint（保留别名兼容存量）。
const badgeVariants = cva(
  "group/badge inline-flex h-5 w-fit shrink-0 items-center justify-center gap-1 overflow-hidden rounded-full border px-2 py-0.5 text-xs font-medium whitespace-nowrap leading-none transition-colors focus-visible:ring-2 focus-visible:ring-ring/50 has-data-[icon=inline-end]:pr-1.5 has-data-[icon=inline-start]:pl-1.5 [&>svg]:pointer-events-none [&>svg]:size-3!",
  {
    variants: {
      variant: {
        default: "border-transparent bg-primary-solid text-primary-foreground",
        secondary: "border-hairline bg-secondary text-secondary-foreground",
        destructive: "border-transparent bg-destructive text-destructive-foreground",
        outline: "border-border bg-surface-2/60 text-ink-2",
        ghost: "border-transparent hover:bg-surface-2 hover:text-ink",
        link: "text-primary underline-offset-4 hover:underline",
        success: "border-success/25 bg-success/12 text-success",
        warning: "border-warning/25 bg-warning/12 text-warning",
        caution: "border-caution/25 bg-caution/12 text-caution",
        info: "border-info/25 bg-info/12 text-info",
        primary: "border-primary/25 bg-primary/12 text-primary",
        muted: "border-transparent bg-muted text-ink-3",
        danger: "border-destructive/25 bg-destructive/12 text-destructive",
      },
      size: {
        // 胶囊（默认形状）
        default: "",
        // 紧凑方角小档（密集上下文：发现标签、资产事实）
        sm: "rounded px-1.5 py-0.5 font-medium",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  }
)

function Badge({
  className,
  variant = "default",
  size = "default",
  asChild = false,
  ...props
}: React.ComponentProps<"span"> &
  VariantProps<typeof badgeVariants> & { asChild?: boolean }) {
  const Comp = asChild ? Slot.Root : "span"

  return (
    <Comp
      data-slot="badge"
      data-variant={variant}
      data-size={size}
      className={cn(badgeVariants({ variant, size }), className)}
      {...props}
    />
  )
}

export { Badge, badgeVariants }
