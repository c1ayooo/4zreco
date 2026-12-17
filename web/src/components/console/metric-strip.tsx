"use client";

import type * as React from "react";

import { cn } from "@/lib/utils";

export type StripTone = "neutral" | "ok" | "warn" | "danger" | "info" | "agent";

export interface StripMetric {
  label: string;
  value: React.ReactNode;
  icon?: React.ReactNode;
  tone?: StripTone;
}

const TONE_TEXT: Record<StripTone, string> = {
  neutral: "text-foreground",
  ok: "text-success",
  warn: "text-warning",
  danger: "text-destructive",
  info: "text-info",
  agent: "text-primary",
};

/**
 * 指标条：1px 分隔的平铺块，和 StatHero 右侧指标同一套材质。
 * 用于 5–6 个统计值（页面头部放不下时的独立一排）。
 */
export function MetricStrip({ metrics, className }: { metrics: StripMetric[]; className?: string }) {
  const cols =
    metrics.length >= 5 ? "grid-cols-2 sm:grid-cols-3 lg:grid-cols-6" : "grid-cols-2 sm:grid-cols-4";

  return (
    <div className={cn("grid gap-px overflow-hidden rounded-lg border bg-border", cols, className)}>
      {metrics.map((metric) => (
        <div key={metric.label} className="min-w-0 bg-card px-4 py-2.5">
          <div className="flex items-center gap-1 text-[10px] text-muted-foreground tracking-wide">
            {metric.icon}
            <span className="truncate">{metric.label}</span>
          </div>
          <div
            className={cn(
              "mt-1 font-mono font-semibold text-[22px] leading-none tabular-nums",
              TONE_TEXT[metric.tone ?? "neutral"],
            )}
          >
            {metric.value}
          </div>
        </div>
      ))}
    </div>
  );
}
