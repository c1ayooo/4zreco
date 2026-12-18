"use client";

import * as React from "react";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { Bell, ChevronDown, ChevronRight, Ellipsis } from "lucide-react";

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
import { withBase } from "@/lib/base-path";
import { normalizeBuildId, readEmbeddedBuildId } from "@/lib/build-policy";
import { useT } from "@/lib/i18n/i18n-provider";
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
    fetch(withBase("/api/version"), { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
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
        "hidden font-medium text-[10px] tracking-wide tabular-nums sm:inline",
        stale ? "text-amber-600 dark:text-amber-400" : "text-muted-foreground",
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

export function ConsoleTopbar() {
  const pathname = usePathname();
  const { domain, item } = domainForPath(pathname);
  const { domainLabel, entryTitle } = useNavLabels();
  const { tf } = useT();
  const [workers, setWorkers] = React.useState<number | null>(null);
  const activeRef = React.useRef<HTMLAnchorElement | null>(null);

  React.useEffect(() => {
    let alive = true;
    const tick = () => {
      void api
        .sidebarStatus()
        .then((r) => {
          if (alive) setWorkers(r.tasks_running);
        })
        .catch(() => undefined);
    };
    tick();
    const timer = window.setInterval(tick, 15000);
    return () => {
      alive = false;
      window.clearInterval(timer);
    };
  }, []);

  // 1024 下子导航会横向溢出：把当前项滚进可视区，而不是让用户猜右边还有内容。
  const navRef = React.useRef<HTMLElement | null>(null);
  const [navOverflow, setNavOverflow] = React.useState(false);
  React.useEffect(() => {
    activeRef.current?.scrollIntoView({ block: "nearest", inline: "center" });
  }, [pathname]);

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
  }, [domain.id, pathname]);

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
                  {entry.id === item?.id ? <span className="text-primary">●</span> : null}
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
                  {entry.id === item?.id ? <span className="text-primary">●</span> : null}
                </Link>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : null}

      <span className="c-spacer" />

      <VersionChip />
      <span className="c-live" title={tf("shell.runningWorkers", "运行中 Worker")}>
        <i />
        {workers ?? "—"} WORKERS · LIVE
      </span>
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
