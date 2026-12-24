"use client";

import * as React from "react";

import { CircleAlertIcon } from "lucide-react";

import { cn } from "@/lib/utils";

// 实时校验反馈：错误在首次失焦或保存尝试后平滑弹出，修正后自动恢复。
// 校验规则本身留在页面里（纯函数 value → errorMsg | null），这里只负责
// 展示时机（touched || attempted）与动效，避免引入表单库。

const AttemptContext = React.createContext(false);

/** 表单级「已尝试提交」标记：标记后所有未触碰字段的错误也显示。 */
export function useAttempt() {
  const [attempted, setAttempted] = React.useState(false);
  const markAttempted = React.useCallback(() => setAttempted(true), []);
  return { attempted, markAttempted };
}

/** 页面侧把各字段规则算成 Record 后用它得到「是否整体有效」。 */
export function hasFieldErrors(errors: Record<string, string | null | undefined>) {
  return Object.values(errors).some((e) => e != null && e !== "");
}

export function AttemptProvider({ attempted, children }: { attempted: boolean; children: React.ReactNode }) {
  return <AttemptContext.Provider value={attempted}>{children}</AttemptContext.Provider>;
}

export type ValidatedFieldProps = React.ComponentProps<"div"> & {
  label?: React.ReactNode;
  htmlFor?: string;
  /** 校验错误信息；null/undefined = 通过。 */
  error?: string | null;
  /** 常驻辅助说明（始终可见，与错误区分）。 */
  hint?: React.ReactNode;
  /** 错误区常驻高度占位，用于对齐多列布局（默认关）。 */
  reserveErrorSpace?: boolean;
};

export function ValidatedField({
  label,
  htmlFor,
  error,
  hint,
  reserveErrorSpace,
  className,
  children,
  ...props
}: ValidatedFieldProps) {
  const attempted = React.useContext(AttemptContext);
  const [touched, setTouched] = React.useState(false);
  const show = (touched || attempted) && error != null && error !== "";

  return (
    <div
      data-slot="validated-field"
      data-invalid={show || undefined}
      className={cn("flex min-w-0 flex-col gap-1", className)}
      onBlurCapture={() => setTouched(true)}
      {...props}
    >
      {label != null && (
        <label htmlFor={htmlFor} className={cn("flex w-fit items-center gap-1.5 text-sm", show && "text-destructive")}>
          {label}
        </label>
      )}
      {children}
      {hint != null && !show && <p className="text-muted-foreground text-xs leading-relaxed">{hint}</p>}
      <div
        aria-live="polite"
        className={cn(
          "grid transition-[grid-template-rows,opacity,visibility] duration-200 ease-out",
          show || reserveErrorSpace ? "grid-rows-[1fr] opacity-100" : "grid-rows-[0fr] opacity-0",
          !show && "pointer-events-none invisible",
        )}
      >
        <div className="overflow-hidden">
          {show ? (
            <p role="alert" className="flex items-start gap-1 pt-0.5 text-destructive text-xs leading-relaxed">
              <CircleAlertIcon aria-hidden="true" className="mt-px size-3.5 shrink-0" />
              <span>{error}</span>
            </p>
          ) : null}
        </div>
      </div>
    </div>
  );
}
