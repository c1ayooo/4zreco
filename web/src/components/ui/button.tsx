import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"
import { Loader2 } from "lucide-react"
import { Slot } from "radix-ui"

import { cn } from "@/lib/utils"

// 4zrcin 按钮配方：default 是每屏唯一的实心 CTA（读 --primary-solid），
// outline/secondary/ghost 是次操作，destructive 是危险动作实心。
// active 是工具条/行内的「选中态」覆盖（soft 主色 tint + aria-pressed），
// loading 是内建忙碌态（disabled + aria-busy + 旋转指示）。
const buttonVariants = cva(
  "group/button inline-flex shrink-0 items-center justify-center rounded-md text-sm font-medium whitespace-nowrap transition-colors outline-none select-none focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:pointer-events-none disabled:opacity-40 aria-invalid:border-destructive aria-invalid:ring-2 aria-invalid:ring-destructive/30 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
  {
    variants: {
      variant: {
        default: "bg-primary-solid text-primary-foreground hover:bg-primary-solid-hover",
        outline:
          "border border-border bg-transparent text-ink hover:border-ink-3/40 hover:bg-surface-2 aria-expanded:bg-surface-2 aria-expanded:text-ink",
        secondary:
          "bg-secondary text-secondary-foreground hover:bg-accent aria-expanded:bg-accent aria-expanded:text-accent-foreground",
        ghost:
          "text-ink-2 hover:bg-surface-2 hover:text-ink aria-expanded:bg-surface-2 aria-expanded:text-ink",
        destructive:
          "bg-destructive text-destructive-foreground hover:bg-destructive/90 focus-visible:ring-destructive/40",
        // 实心危险操作（确认删除/回滚这类"主按钮就是危险动作"）。保留别名：
        // 存量调用点多，语义与 destructive 一致（4zrcin 的 destructive 就是实心）。
        "destructive-solid":
          "bg-destructive text-destructive-foreground hover:bg-destructive/90 focus-visible:ring-destructive/40",
        link: "text-primary underline-offset-4 hover:underline",
        // soft 主色 tint：「启动/进入」类工具条按钮，替代手拼 bg-primary/10 text-primary。
        soft: "bg-primary/12 text-primary hover:bg-primary/18",
      },
      size: {
        default:
          "h-8 gap-1.5 px-3 has-data-[icon=inline-end]:pr-2 has-data-[icon=inline-start]:pl-2",
        xs: "h-6 gap-1 rounded-[min(var(--radius-md),10px)] px-2 text-xs in-data-[slot=button-group]:rounded-lg has-data-[icon=inline-end]:pr-1.5 has-data-[icon=inline-start]:pl-1.5 [&_svg:not([class*='size-'])]:size-3",
        sm: "h-7 gap-1.5 rounded-[min(var(--radius-md),9px)] px-2.5 text-[0.8rem] in-data-[slot=button-group]:rounded-lg has-data-[icon=inline-end]:pr-1.5 has-data-[icon=inline-start]:pl-1.5 [&_svg:not([class*='size-'])]:size-3.5",
        lg: "h-9 gap-2 rounded-lg px-4 has-data-[icon=inline-end]:pr-2.5 has-data-[icon=inline-start]:pl-2.5",
        icon: "size-8",
        "icon-xs":
          "size-6 rounded-[min(var(--radius-md),10px)] in-data-[slot=button-group]:rounded-lg [&_svg:not([class*='size-'])]:size-3",
        "icon-sm":
          "size-7 rounded-[min(var(--radius-md),9px)] in-data-[slot=button-group]:rounded-lg",
        "icon-lg": "size-9",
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
  asChild = false,
  active = false,
  loading = false,
  loadingLabel,
  disabled,
  children,
  ...props
}: React.ComponentProps<"button"> &
  VariantProps<typeof buttonVariants> & {
    asChild?: boolean
    /** 按压/选中态：soft 主色 tint 覆盖当前变体，并写 aria-pressed。 */
    active?: boolean
    /** 忙碌态：disabled + aria-busy，内容替换为旋转指示（继承按钮文字色）。 */
    loading?: boolean
    /** 忙碌时显示在旋转指示旁的文案；不传则只有图标。 */
    loadingLabel?: React.ReactNode
  }) {
  const Comp = asChild ? Slot.Root : "button"

  return (
    <Comp
      data-slot="button"
      data-variant={variant}
      data-size={size}
      className={cn(
        buttonVariants({ variant, size }),
        active && "bg-primary/10 text-primary hover:bg-primary/10 hover:text-primary",
        className,
      )}
      aria-pressed={active || undefined}
      aria-busy={loading || undefined}
      disabled={loading ? true : disabled}
      {...props}
    >
      {loading ? (
        <>
          <Loader2 aria-hidden="true" className="size-4 shrink-0 motion-safe:animate-spin" />
          {loadingLabel}
        </>
      ) : (
        children
      )}
    </Comp>
  )
}

export { Button, buttonVariants }
