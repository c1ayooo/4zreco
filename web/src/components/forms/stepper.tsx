"use client";

import * as React from "react";

import { CheckIcon } from "lucide-react";

import { cn } from "@/lib/utils";

// 多步骤表单：长表单拆步 + 步骤导航，切换带方向感知的平滑过渡。
// 步内校验拦截前进：next(guard) 返回 false 时停在当前步。

export type StepDef = {
  id: string;
  title: string;
  description?: string;
};

export function useStepper(steps: ReadonlyArray<StepDef>) {
  const [index, setIndex] = React.useState(0);
  // 记录已到达过的步（允许自由回跳），方向用于内容切换动画。
  const [maxVisited, setMaxVisited] = React.useState(0);
  const [dir, setDir] = React.useState<1 | -1>(1);

  const goTo = React.useCallback(
    (i: number) => {
      const clamped = Math.max(0, Math.min(steps.length - 1, i));
      setDir(clamped >= index ? 1 : -1);
      setIndex(clamped);
      setMaxVisited((m) => Math.max(m, clamped));
    },
    [index, steps.length],
  );

  /** 前进一步；guard 返回错误文案时拦截（文案由调用方展示）。 */
  const next = React.useCallback(
    (guard?: () => string | null): boolean => {
      if (guard) {
        const err = guard();
        if (err) return false;
      }
      if (index < steps.length - 1) goTo(index + 1);
      return index + 1 >= steps.length;
    },
    [goTo, index, steps.length],
  );

  const back = React.useCallback(() => {
    if (index > 0) goTo(index - 1);
  }, [goTo, index]);

  return {
    index,
    step: steps[index],
    dir,
    maxVisited,
    goTo,
    next,
    back,
    isFirst: index === 0,
    isLast: index === steps.length - 1,
  };
}

export function StepperNav({
  steps,
  index,
  maxVisited,
  onStepClick,
  className,
}: {
  steps: ReadonlyArray<StepDef>;
  index: number;
  /** 已到达过的最大步号：只有 <= maxVisited 的步可点回跳。 */
  maxVisited: number;
  onStepClick: (i: number) => void;
  className?: string;
}) {
  return (
    <ol className={cn("flex items-center gap-2 overflow-x-auto", className)} aria-label="步骤">
      {steps.map((step, i) => {
        const done = i < index;
        const active = i === index;
        const reachable = i <= maxVisited && !active;
        return (
          <li key={step.id} className="flex min-w-0 items-center gap-2">
            <button
              type="button"
              disabled={!reachable}
              onClick={() => onStepClick(i)}
              className={cn(
                "group/step flex min-w-0 items-center gap-2 rounded-md py-1 pr-2 text-left outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring/60",
                reachable && "hover:bg-surface-2",
                !reachable && "cursor-default",
              )}
            >
              <span
                aria-hidden="true"
                className={cn(
                  "flex size-6 shrink-0 items-center justify-center rounded-full border font-mono text-[11px] transition-colors",
                  active && "border-primary bg-primary text-primary-foreground",
                  done && "border-primary/40 bg-primary/10 text-primary",
                  !active && !done && "border-border bg-transparent text-muted-foreground",
                )}
              >
                {done ? <CheckIcon className="size-3.5" /> : i + 1}
              </span>
              <span className="flex min-w-0 flex-col">
                <span
                  className={cn(
                    "truncate text-[13px] leading-4",
                    active ? "font-medium text-foreground" : done ? "text-foreground" : "text-muted-foreground",
                  )}
                >
                  {step.title}
                </span>
                {step.description && <span className="truncate text-muted-foreground text-xs">{step.description}</span>}
              </span>
            </button>
            {i < steps.length - 1 && (
              <span
                aria-hidden="true"
                className={cn("h-px w-6 shrink-0 transition-colors", i < index ? "bg-primary/40" : "bg-border")}
              />
            )}
          </li>
        );
      })}
    </ol>
  );
}

/** 步骤内容容器：以 key 重挂载驱动方向感知的进场动画；状态由父级持有，重挂载安全。 */
export function StepPanel({
  dir,
  stepKey,
  children,
  className,
}: {
  dir: 1 | -1;
  stepKey: React.Key;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div
      key={stepKey}
      className={cn(
        "fade-in-0 min-w-0 flex-1 animate-in duration-200",
        dir > 0 ? "slide-in-from-right-3" : "slide-in-from-left-3",
        className,
      )}
    >
      {children}
    </div>
  );
}
