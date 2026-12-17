"use client";

// 顶部状态栏（v0.12.14）：CPU / 内存 / 磁盘 / 运行时长，纯文字、常驻。
//
// 为什么常驻：多机部署时，翻到任务详情这类全屏页最需要知道「这台机器扛不扛得住」，
// 而全局头部在那些页面是刻意隐藏的（见 main-content.tsx 的 isFullBleed）。
// 所以状态栏独立于 MainContent，直接挂在 (main)/layout.tsx 的 SidebarInset 顶部，
// 用 sticky 保持在视口顶端；页面级 sticky 头部统一下移一个状态栏高度。
//
// 轮询 10s、页面隐藏时暂停：它只是个指示灯，不值得在后台持续打接口。

import * as React from "react";

import { api } from "@/lib/api";
import { useT } from "@/lib/i18n/i18n-provider";
import type { StatusBar as StatusBarData } from "@/lib/types";
import { cn } from "@/lib/utils";

function fmtBytesGB(n: number): string {
  const gb = n / 1024 / 1024 / 1024;
  // 整数容量显示「8G」而不是「8.0G」；只有真正带小数的（如 1.5G）才保留一位。
  const rounded = Math.round(gb);
  if (Math.abs(gb - rounded) < 0.05 || gb >= 10) return `${rounded}G`;
  return `${gb.toFixed(1)}G`;
}

function fmtUptime(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return "—";
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h${String(m).padStart(2, "0")}m`;
  return `${m}m`;
}

function pct(v: number): string {
  if (!Number.isFinite(v) || v < 0) return "—";
  return `${Math.round(v)}%`;
}

export function StatusBar() {
  const { t } = useT();
  const [data, setData] = React.useState<StatusBarData | null>(null);

  React.useEffect(() => {
    let alive = true;
    let timer: ReturnType<typeof setInterval> | null = null;

    const load = () => {
      api
        .statusBar()
        .then((d) => {
          if (alive) setData(d);
        })
        .catch(() => {
          // 状态栏是装饰：接口失败保留上一次的值，不弹错、不打断页面。
        });
    };
    const start = () => {
      if (timer) return;
      load();
      timer = setInterval(load, 10_000);
    };
    const stop = () => {
      if (timer) {
        clearInterval(timer);
        timer = null;
      }
    };
    const onVisibility = () => (document.hidden ? stop() : start());

    start();
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      alive = false;
      stop();
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, []);

  const available = data?.available === true;
  const cpu = available ? (data?.cpu_percent ?? NaN) : NaN;
  const memPct = available && data && data.mem_total > 0 ? (data.mem_used / data.mem_total) * 100 : NaN;
  const disk = available ? (data?.disk_used_percent ?? NaN) : NaN;
  const uptime = available ? (data?.uptime_seconds ?? 0) : 0;

  const hot = (v: number) => Number.isFinite(v) && v >= 85;

  return (
    <div
      className={cn(
        "sticky top-0 z-30 flex h-(--statusbar-h) shrink-0 items-center gap-2 overflow-hidden whitespace-nowrap rounded-xl border border-hairline bg-card px-4 font-mono text-[10px] text-muted-foreground tracking-wide shadow-soft sm:gap-3",
        "lg:px-5",
      )}
      role="status"
      aria-live="off"
    >
      {/* 窄屏（≤900px rail 隐藏）时发行版标识由状态栏承担，桌面端 rail 角标可见 */}
      <span className="c-status-edition" title={t("shell.edition")}>
        {t("shell.edition")}
      </span>
      <span aria-hidden className="h-3 w-px shrink-0 bg-border" />
      <span className={cn("tabular-nums", hot(cpu) && "font-medium text-destructive")}>
        {t("shell.status.cpu")} {pct(cpu)}
      </span>
      <span aria-hidden className="h-3 w-px shrink-0 bg-border" />
      <span className="tabular-nums">
        {t("shell.status.mem")} {pct(memPct)}
        {available && data && data.mem_total > 0 && (
          <span className="hidden text-muted-foreground/70 sm:inline"> / {fmtBytesGB(data.mem_total)}</span>
        )}
      </span>
      <span aria-hidden className="h-3 w-px shrink-0 bg-border" />
      <span className={cn("tabular-nums", hot(disk) && "font-medium text-destructive")}>
        {t("shell.status.disk")} {pct(disk)}
      </span>
      <span aria-hidden className="h-3 w-px shrink-0 bg-border" />
      <span className="tabular-nums">
        <span className="hidden sm:inline">{t("shell.status.uptime")} </span>
        {available ? fmtUptime(uptime) : "—"}
      </span>
    </div>
  );
}
