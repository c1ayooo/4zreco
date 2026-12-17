"use client";

import type * as React from "react";

import { cn } from "@/lib/utils";

/** 一个统计块：标签 + 数值 + 图标。 */
export interface StatHeroStat {
  label: string;
  value: React.ReactNode;
  icon?: React.ReactNode;
  hint?: string;
}

interface StatHeroProps {
  /** 小写字母间距的大写眉标，例如 "TASK OPS"。 */
  eyebrow: string;
  title: string;
  description?: React.ReactNode;
  /** 主/次操作，放在标题下方（窄屏换行）。 */
  actions?: React.ReactNode;
  stats?: StatHeroStat[];
  className?: string;
}

/**
 * 页面级 Hero（v0.13 · 战情指挥台）：平铺面板 + 眉标/标题/说明 + 右侧指标条。
 * 不再是渐变光斑卡片——操作台要的是稳定层级与可扫描的数字。
 */
export function StatHero({ eyebrow, title, description, actions, stats, className }: StatHeroProps) {
  return (
    <section className={cn("overflow-hidden rounded-lg border bg-card", className)}>
      <div className="flex flex-col gap-4 p-4 md:p-5 lg:flex-row lg:items-center lg:justify-between lg:gap-8">
        <div className="min-w-0 max-w-3xl">
          <div className="flex items-center gap-2 font-mono text-[10px] text-muted-foreground uppercase tracking-[0.14em]">
            <span className="size-1.5 rounded-full bg-primary" />
            {eyebrow}
          </div>
          <h1 className="mt-1.5 font-semibold text-xl tracking-tight md:text-[22px]">{title}</h1>
          {description ? (
            <p className="mt-1.5 max-w-3xl text-muted-foreground text-xs leading-6">{description}</p>
          ) : null}
          {actions ? <div className="mt-3 flex flex-wrap gap-2">{actions}</div> : null}
        </div>
        {stats && stats.length > 0 ? (
          <div
            className={cn(
              "grid shrink-0 gap-px overflow-hidden rounded-md border bg-border",
              stats.length >= 4 ? "grid-cols-2 sm:grid-cols-4" : "grid-cols-3",
            )}
          >
            {stats.map((s) => (
              <StatTile key={s.label} label={s.label} value={s.value} icon={s.icon} hint={s.hint} />
            ))}
          </div>
        ) : null}
      </div>
    </section>
  );
}

/** 指标条单元：与 hero 同色的平铺块，靠 1px 分隔线分组。 */
export function StatTile({
  label,
  value,
  icon,
  hint,
}: {
  label: string;
  value: React.ReactNode;
  icon?: React.ReactNode;
  hint?: string;
}) {
  return (
    <div className="min-w-[96px] bg-card px-4 py-2.5" title={hint}>
      <div className="flex items-center gap-1 text-[10px] text-muted-foreground tracking-wide">
        {icon}
        {label}
      </div>
      <div className="mt-1 font-mono font-semibold text-[22px] tabular-nums leading-none">{value}</div>
    </div>
  );
}
