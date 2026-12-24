"use client";

import * as React from "react";

import { CheckIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

// 提交状态变形（全站统一保存反馈）：idle → loading（Button 内建旋转）→
// success（打勾 + 「已保存」短驻）→ idle。固定 min-width 防止文案切换跳动。

export type SaveState = "idle" | "loading" | "success";

export function useSaveAction(save: () => Promise<void>, opts?: { successMs?: number }) {
  const [state, setState] = React.useState<SaveState>("idle");
  const timer = React.useRef<ReturnType<typeof setTimeout> | null>(null);

  React.useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );

  const run = React.useCallback(async () => {
    setState((prev) => {
      if (prev !== "idle") return prev;
      // 直接在这里串起整个流程，避免 state 闭包陈旧。
      queueMicrotask(() => {
        Promise.resolve()
          .then(save)
          .then(() => {
            setState("success");
            timer.current = setTimeout(() => setState("idle"), opts?.successMs ?? 1600);
          })
          .catch(() => setState("idle")); // 失败提示由 save 内部 toast 负责
      });
      return "loading";
    });
  }, [save, opts?.successMs]);

  return { state, run, busy: state === "loading" };
}

export type SaveButtonProps = Omit<React.ComponentProps<typeof Button>, "loading" | "onClick" | "children" | "type"> & {
  action: ReturnType<typeof useSaveAction>;
  label: React.ReactNode;
  loadingLabel?: React.ReactNode;
  successLabel?: React.ReactNode;
  /** 点击时除了 run 之外的额外逻辑（比如表单 attempt 标记）。 */
  onTrigger?: () => void;
};

export function SaveButton({
  action,
  label,
  loadingLabel = "保存中…",
  successLabel = "已保存",
  onTrigger,
  className,
  disabled,
  ...props
}: SaveButtonProps) {
  return (
    <Button
      type="button"
      loading={action.state === "loading"}
      loadingLabel={loadingLabel}
      disabled={disabled || action.state === "success"}
      onClick={() => {
        onTrigger?.();
        void action.run();
      }}
      className={cn("min-w-20", className)}
      {...props}
    >
      {action.state === "success" ? (
        <span key="saved" className="fade-in-0 zoom-in-90 inline-flex animate-in items-center gap-1.5 duration-200">
          <CheckIcon aria-hidden="true" />
          {successLabel}
        </span>
      ) : (
        label
      )}
    </Button>
  );
}
