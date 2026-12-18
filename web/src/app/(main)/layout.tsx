"use client";

import type { ReactNode } from "react";
import * as React from "react";

import { ConsoleShell } from "@/components/console/console-shell";
import { EgressBanner } from "@/components/egress-banner";
import { StatusBar } from "@/components/status-bar";
import { auth } from "@/lib/auth";
import { withBase } from "@/lib/base-path";
import { ProjectStoreProvider } from "@/stores/project/project-provider";

import { MainContent } from "./_components/main-content";

export default function Layout({ children }: Readonly<{ children: ReactNode }>) {
  // Client-side auth gate — replaces the Next proxy/middleware that static export
  // disables. No token → bounce to /login; render nothing until confirmed so no
  // protected UI (or its API calls) flashes for a logged-out visitor.
  const [authed, setAuthed] = React.useState(false);
  React.useEffect(() => {
    if (auth.getToken()) {
      setAuthed(true);
    } else {
      // 客户端守卫认为未登录时，必须同时清掉 cookie：否则残留 cookie 会与
      // 本守卫来回弹跳形成无限重定向 → 白屏（cookie 与 localStorage 不一致时触发）。
      auth.clearToken();
      window.location.href = withBase("/login");
    }
  }, []);

  // 静态导出的首帧 authed=false；直接 return null 会白屏，加载 JS/校验期间
  // 给一个居中的过渡态（v0.7.6）。
  if (!authed) {
    return (
      <div className="flex min-h-svh items-center justify-center gap-2 text-muted-foreground">
        <div
          aria-hidden
          className="size-4 rounded-full border-2 border-current border-t-transparent motion-safe:animate-spin"
        />
        <span className="text-sm">正在加载控制台…</span>
      </div>
    );
  }

  return (
    <ProjectStoreProvider>
      <ConsoleShell>
        <StatusBar />
        <EgressBanner />
        <MainContent>{children}</MainContent>
      </ConsoleShell>
    </ProjectStoreProvider>
  );
}
