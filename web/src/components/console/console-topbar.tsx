"use client";

import * as React from "react";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { Activity, Bell, ChevronDown, ChevronRight, Ellipsis } from "lucide-react";

import { SearchDialog } from "@/app/(main)/_components/sidebar/search-dialog";
import { ThemeMenu } from "@/app/(main)/_components/sidebar/theme-menu";
import { UpdateBadge } from "@/app/(main)/_components/update-badge";
import { Brand } from "@/components/brand";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { api } from "@/lib/api";
import { normalizeBuildId, readEmbeddedBuildId } from "@/lib/build-policy";
import { useT } from "@/lib/i18n/i18n-provider";
import type { Task } from "@/lib/types";
import { cn } from "@/lib/utils";

import { domainForPath } from "./console-nav";
import { ConsoleUserMenu } from "./console-user-menu";
import { LanguageSwitcher } from "./language-switcher";
import { ProjectSwitcher } from "./project-switcher";
import { useNavLabels } from "./use-nav-labels";

// 版本/代次小徽标（公开版 v0.4.136 保留旧全局头的信息量）：服务器版本 +
// 「本页前端代次落后于服务器」的琥珀提示。构建守卫（build-guard）已做全局
// 横幅，这里是常驻的静态指示。
function VersionChip() {
  const { t, tf } = useT();
  const [version, setVersion] = React.useState("");
  const [stale, setStale] = React.useState(false);

  React.useEffect(() => {
    api
      .version()
      .then((v: { version?: string; web_build?: string }) => {
        setVersion((v.version ?? "").replace(/^v(?=\d)/, ""));
        const server = normalizeBuildId(v.web_build) ?? "";
        const shell = readEmbeddedBuildId() ?? "";
        setStale(server !== "" && shell !== "" && server !== shell);
      })
      .catch(() => undefined);
  }, []);

  if (!version) return null;
  return (
    <span
      className={cn(
        "hidden font-medium text-[11px] tabular-nums tracking-wide sm:inline",
        stale ? "text-warning" : "text-muted-foreground",
      )}
      title={
        stale
          ? tf("shell.versionStaleTip", "本页前端代次落后于服务器，刷新后更新（/api/version）")
          : tf("shell.versionTip", "服务器版本（/api/version）")
      }
    >
      {stale ? t("shell.chipStale") : t("shell.chipVersion")}
      {version}
    </span>
  );
}

// RunningTaskChip 顶栏的「正在跑的任务」快捷入口：轮询任务列表（15s，页签不可见
// 时暂停），有 running 任务才渲染——点击直接跳到任务详情；多个任务时下拉选择。
// 运营者在系统页配置 Agent 时经常看不到任务还活着，这个入口就是给「马上回去看」用。
function RunningTaskChip() {
  const { tf } = useT();
  const [running, setRunning] = React.useState<Task[]>([]);

  React.useEffect(() => {
    let cancelled = false;
    const load = () => {
      if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
      api
        .tasks()
        .then((r) => {
          if (cancelled) return;
          setRunning((r.tasks ?? []).filter((t) => t.status === "running"));
        })
        .catch(() => undefined);
    };
    load();
    const timer = setInterval(load, 15000);
    const onVisible = () => load();
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      cancelled = true;
      clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, []);

  if (running.length === 0) return null;
  const label = tf("shell.runningTask", "正在跑的任务");
  const taskLabel = (t: Task) => (t.name?.trim() ? t.name.trim() : t.description || `#${t.id}`);
  const href = (t: Task) => `/function/tasks/detail?id=${encodeURIComponent(t.id)}`;

  if (running.length === 1) {
    const t = running[0];
    return (
      <Link
        prefetch={false}
        href={href(t)}
        className="c-running-chip hidden font-medium text-[11px] tabular-nums text-success sm:inline-flex sm:items-center sm:gap-1.5"
        title={`${label}: ${taskLabel(t)}`}
        aria-label={`${label}: ${taskLabel(t)}`}
      >
        <Activity className="size-3.5 motion-safe:animate-pulse" aria-hidden />
        <span className="max-w-[220px] truncate">{taskLabel(t)}</span>
      </Link>
    );
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          className="c-running-chip hidden items-center gap-1.5 font-medium text-[11px] text-success sm:inline-flex"
          aria-label={`${label}（${running.length}）`}
        >
          <Activity className="size-3.5 motion-safe:animate-pulse" aria-hidden />
          {label}（{running.length}）
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" sideOffset={6} className="max-h-80 w-72 overflow-y-auto">
        <DropdownMenuLabel>{label}</DropdownMenuLabel>
        {running.map((t) => (
          <DropdownMenuItem key={t.id} asChild>
            <Link prefetch={false} href={href(t)} className="flex items-center justify-between gap-2">
              <span className="max-w-[220px] truncate">{taskLabel(t)}</span>
              <span aria-hidden="true" className="size-1.5 rounded-full bg-success motion-safe:animate-pulse" />
            </Link>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function ConsoleTopbar() {
  const pathname = usePathname();
  const { domain, item } = domainForPath(pathname);
  const { domainLabel, entryTitle } = useNavLabels();
  const { tf } = useT();
  const activeRef = React.useRef<HTMLAnchorElement | null>(null);

  // 1024 下子导航会横向溢出：把当前项滚进可视区，而不是让用户猜右边还有内容。
  const navRef = React.useRef<HTMLElement | null>(null);
  const [navOverflow, setNavOverflow] = React.useState(false);
  React.useEffect(() => {
    activeRef.current?.scrollIntoView({ block: "nearest", inline: "center" });
  }, []);

  // 只有真正溢出时才淡出两端并接管纵向滚轮；否则最后一页会被无谓裁切。
  React.useEffect(() => {
    const el = navRef.current;
    if (!el) return;
    const update = () => setNavOverflow(el.scrollWidth > el.clientWidth + 1);
    const onWheel = (ev: WheelEvent) => {
      if (el.scrollWidth <= el.clientWidth + 1) return;
      if (Math.abs(ev.deltaY) <= Math.abs(ev.deltaX)) return;
      el.scrollLeft += ev.deltaY;
      ev.preventDefault();
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    window.addEventListener("resize", update);
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => {
      ro.disconnect();
      window.removeEventListener("resize", update);
      el.removeEventListener("wheel", onWheel);
    };
  }, []);

  const dLabel = domainLabel(domain);
  return (
    <header className="c-topbar">
      <div className="c-crumbs">
        <span className="c-crumb-app">
          <Brand width={52} label="4zreco" />
          <ChevronRight className="c-sep size-3" aria-hidden />
        </span>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              className="c-crumb-trigger c-crumb-page"
              aria-label={tf("shell.switchDomainPages", "切换域内页面")}
            >
              <span>{dLabel}</span>
              <ChevronRight className="c-sep c-crumb-current size-3" aria-hidden />
              {item ? <b className="c-crumb-current">{entryTitle(item)}</b> : null}
              <ChevronDown className="c-sep hidden size-3 max-[900px]:inline" aria-hidden />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" sideOffset={6} className="max-h-80 w-60 overflow-y-auto">
            <DropdownMenuLabel>{dLabel}</DropdownMenuLabel>
            {domain.items.map((entry) => (
              <DropdownMenuItem key={entry.id} asChild>
                <Link
                  prefetch={false}
                  href={entry.url}
                  data-active={entry.id === item?.id}
                  className="flex items-center justify-between gap-2"
                >
                  <span>{entryTitle(entry)}</span>
                  {entry.id === item?.id ? (
                    <span aria-hidden="true" className="size-1.5 rounded-full bg-primary" />
                  ) : null}
                </Link>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
        {/* 全局项目上下文：任务列表按它过滤、新建任务挂到它 */}
        <ProjectSwitcher />
      </div>

      <nav
        className="c-subnav"
        aria-label={`${dLabel} ${tf("shell.subnavFeatures", "功能")}`}
        ref={navRef}
        data-overflow={navOverflow ? "true" : "false"}
      >
        {domain.items.map((entry) => (
          <Link
            prefetch={false}
            key={entry.id}
            href={entry.url}
            ref={entry.id === item?.id ? activeRef : undefined}
            data-active={entry.id === item?.id}
            target={entry.newTab ? "_blank" : undefined}
            rel={entry.newTab ? "noreferrer" : undefined}
          >
            {entryTitle(entry)}
          </Link>
        ))}
      </nav>

      {navOverflow ? (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button type="button" className="c-iconbtn" aria-label={tf("shell.expandPages", "展开全部页面")}>
              <Ellipsis className="size-4" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" sideOffset={6} className="max-h-80 w-60 overflow-y-auto">
            <DropdownMenuLabel>{dLabel}</DropdownMenuLabel>
            {domain.items.map((entry) => (
              <DropdownMenuItem key={entry.id} asChild>
                <Link
                  prefetch={false}
                  href={entry.url}
                  data-active={entry.id === item?.id}
                  className="flex items-center justify-between gap-2"
                >
                  <span>{entryTitle(entry)}</span>
                  {entry.id === item?.id ? (
                    <span aria-hidden="true" className="size-1.5 rounded-full bg-primary" />
                  ) : null}
                </Link>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : null}

      <span className="c-spacer" />

      <VersionChip />
      <RunningTaskChip />
      <SearchDialog />
      <LanguageSwitcher />
      <Link prefetch={false} href="/system/notify" className="c-iconbtn" aria-label={tf("nav.notify", "通知推送")}>
        <Bell className="size-4" />
      </Link>
      <ThemeMenu />
      <UpdateBadge />
      <ConsoleUserMenu />
    </header>
  );
}
