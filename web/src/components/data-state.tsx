"use client";

import type * as React from "react";

import { AlertTriangleIcon, InboxIcon, Loader2Icon, RefreshCwIcon } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

// 六态统一组件：loading / empty / error / partial / stale / running。
// 目的：禁止各页面用「空列表」伪装「加载失败」，也禁止首屏先显示「暂无」再跳变。

export function LoadingState({ label = "加载中…", className }: { label?: string; className?: string }) {
  return (
    <div className={cn("flex items-center justify-center gap-2 py-10 text-muted-foreground text-sm", className)}>
      <Loader2Icon className="size-4 motion-safe:animate-spin" />
      {label}
    </div>
  );
}

export function EmptyState({
  title = "暂无数据",
  description,
  action,
  className,
}: {
  title?: string;
  description?: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("flex flex-col items-center justify-center gap-2 py-10 text-center", className)}>
      <InboxIcon className="size-6 text-muted-foreground/60" />
      <p className="font-medium text-sm">{title}</p>
      {description ? <p className="max-w-md text-muted-foreground text-xs leading-relaxed">{description}</p> : null}
      {action}
    </div>
  );
}

export function ErrorState({
  title = "加载失败",
  description,
  onRetry,
  className,
}: {
  title?: string;
  description?: React.ReactNode;
  onRetry?: () => void;
  className?: string;
}) {
  return (
    <div className={cn("flex flex-col items-center justify-center gap-3 py-10 text-center", className)}>
      <AlertTriangleIcon className="size-6 text-destructive" />
      <p className="font-medium text-sm">{title}</p>
      {description ? <p className="max-w-lg break-words text-muted-foreground text-xs">{description}</p> : null}
      {onRetry ? (
        <Button size="sm" variant="outline" onClick={onRetry}>
          <RefreshCwIcon /> 重试
        </Button>
      ) : null}
    </div>
  );
}

export function PartialState({ message, className }: { message: React.ReactNode; className?: string }) {
  return (
    <Alert variant="destructive" className={className}>
      <AlertTitle>部分数据加载失败</AlertTitle>
      <AlertDescription>{message}</AlertDescription>
    </Alert>
  );
}

export function StaleBadge({ label = "数据可能已过期" }: { label?: string }) {
  return (
    <span className="inline-flex items-center rounded border border-warning/30 bg-warning/10 px-1.5 py-0.5 text-[11px] text-warning">
      {label}
    </span>
  );
}

export function RunningDot({ label = "运行中" }: { label?: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 text-[11px] text-info">
      <span className="relative flex size-2">
        <span className="absolute inline-flex size-full rounded-full bg-info opacity-60 motion-safe:animate-ping" />
        <span className="relative inline-flex size-2 rounded-full bg-info" />
      </span>
      {label}
    </span>
  );
}

// DataState 是「有数据就渲染、无数据按状态兜底」的薄包装，避免每个页面写三遍。
export function DataState({
  loading,
  error,
  empty,
  emptyTitle,
  emptyDescription,
  onRetry,
  children,
  className,
}: {
  loading?: boolean;
  error?: string | null;
  empty?: boolean;
  emptyTitle?: string;
  emptyDescription?: React.ReactNode;
  onRetry?: () => void;
  children: React.ReactNode;
  className?: string;
}) {
  if (loading) return <LoadingState className={className} />;
  if (error) return <ErrorState description={error} onRetry={onRetry} className={className} />;
  if (empty) return <EmptyState title={emptyTitle} description={emptyDescription} className={className} />;
  return <>{children}</>;
}
