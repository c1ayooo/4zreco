"use client";

import * as React from "react";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { Brand } from "@/components/brand";
import { api } from "@/lib/api";
import { useT } from "@/lib/i18n/i18n-provider";

import { CONSOLE_DOMAINS, domainForPath } from "./console-nav";
import { useNavLabels } from "./use-nav-labels";

export function ConsoleRail() {
  const pathname = usePathname();
  const { domainLabel } = useNavLabels();
  const { t, tf } = useT();
  const activeId = domainForPath(pathname).domain.id;
  const [workers, setWorkers] = React.useState<number | null>(null);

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

  return (
    <aside className="c-rail" aria-label={tf("shell.railDomain", "作战域")}>
      <Link prefetch={false} href="/dashboard" className="c-brand" aria-label="Pojun">
        {/* 品牌字标：CSS mask + --primary 着色，随主题/系列走；资产模块导入防枚举 */}
        <Brand width={44} />
        {/* 发行版角标：Logo 下方（内部版同位放「内部版」，公开版为「公开版」） */}
        <span className="c-brand-tag" title={t("shell.edition")}>
          {t("shell.edition")}
        </span>
      </Link>

      <nav className="c-nav">
        {CONSOLE_DOMAINS.map((domain) => {
          const Icon = domain.icon;
          const label = domainLabel(domain);
          return (
            <Link
              prefetch={false}
              key={domain.id}
              href={domain.home}
              className="c-nav-item"
              data-active={domain.id === activeId}
              title={label}
            >
              <Icon aria-hidden />
              <span>{label}</span>
            </Link>
          );
        })}
      </nav>

      <div className="c-rail-foot" title={tf("shell.runningWorkers", "运行中 Worker")}>
        <b className="tabular-nums">{workers ?? "—"}</b>
        <span>WORKERS</span>
      </div>
    </aside>
  );
}
