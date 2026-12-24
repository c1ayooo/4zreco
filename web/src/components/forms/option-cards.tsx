"use client";

import type * as React from "react";

import type { LucideIcon } from "lucide-react";
import { CheckIcon } from "lucide-react";

import { cn } from "@/lib/utils";

// 条件表单展开：图文卡片替代单选框。选中 = primary 细边 + 主色浅底 + 右上
// 打勾；配套 Reveal 让依赖字段随选项切换平滑显隐。

export type OptionCardItem<T extends string> = {
  value: T;
  title: React.ReactNode;
  description?: React.ReactNode;
  icon?: LucideIcon;
  disabled?: boolean;
};

export type OptionCardsProps<T extends string> = {
  value: T;
  onValueChange: (value: T) => void;
  options: ReadonlyArray<OptionCardItem<T>>;
  name?: string;
  disabled?: boolean;
  /** 每行卡片数；不传则自适应（窄屏 1 列，>=sm 按选项数均分，最多 4）。 */
  columns?: 1 | 2 | 3 | 4;
  className?: string;
  /** 紧凑模式（卡片内边距与间距更小，适合 Sheet/Dialog 内使用）。 */
  compact?: boolean;
};

export function OptionCards<T extends string>({
  value,
  onValueChange,
  options,
  name,
  disabled,
  columns,
  className,
  compact,
}: OptionCardsProps<T>) {
  return (
    <div
      role="radiogroup"
      aria-label={name}
      className={cn(
        "grid gap-2",
        columns === 1 && "grid-cols-1",
        columns === 2 && "grid-cols-1 sm:grid-cols-2",
        columns === 3 && "grid-cols-1 sm:grid-cols-3",
        columns === 4 && "grid-cols-2 sm:grid-cols-4",
        !columns && "grid-cols-1 sm:grid-cols-2",
        className,
      )}
    >
      {options.map((opt) => {
        const selected = opt.value === value;
        const Icon = opt.icon;
        const optDisabled = disabled === true || opt.disabled === true;
        return (
          // biome-ignore lint/a11y/useSemanticElements: 图文卡片单选组，原生 radio 无法承载卡片布局；键盘可达由 button 焦点 + radiogroup 语义保证
          <button
            key={opt.value}
            type="button"
            role="radio"
            aria-checked={selected}
            disabled={optDisabled}
            onClick={() => onValueChange(opt.value)}
            className={cn(
              "group/opt relative flex select-none items-start gap-2.5 rounded-md border text-left outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring/60",
              compact ? "p-2.5" : "p-3",
              selected
                ? "border-primary/45 bg-primary/[0.06]"
                : "border-transparent bg-surface-2/60 hover:bg-surface-2",
              optDisabled && "pointer-events-none opacity-50",
            )}
          >
            {Icon && (
              <Icon
                aria-hidden="true"
                className={cn("mt-0.5 size-4 shrink-0", selected ? "text-primary" : "text-muted-foreground")}
              />
            )}
            <span className="flex min-w-0 flex-1 flex-col gap-0.5">
              <span className="font-medium text-sm leading-5">{opt.title}</span>
              {opt.description != null && (
                <span className="text-muted-foreground text-xs leading-relaxed">{opt.description}</span>
              )}
            </span>
            <span
              aria-hidden="true"
              className={cn(
                "absolute top-2 right-2 flex size-4 items-center justify-center transition-opacity",
                selected ? "opacity-100" : "opacity-0",
              )}
            >
              <CheckIcon className="size-3.5 text-primary" />
            </span>
          </button>
        );
      })}
    </div>
  );
}

/** 条件字段显隐容器：高度 + 透明度过渡，关闭时移出 tab 序。 */
export function Reveal({
  open,
  children,
  className,
}: {
  open: boolean;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div
      data-open={open || undefined}
      className={cn(
        "grid transition-[grid-template-rows,opacity,visibility] duration-300 ease-out",
        open ? "grid-rows-[1fr] opacity-100" : "grid-rows-[0fr] opacity-0",
        !open && "pointer-events-none invisible",
      )}
    >
      <div className={cn("overflow-hidden", className)}>{open ? children : <div className="h-0" />}</div>
    </div>
  );
}
