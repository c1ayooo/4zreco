"use client";

import type { ReactNode } from "react";

import { usePathname } from "next/navigation";

import { ConsoleTopbar } from "@/components/console/console-topbar";

// 任务详情 / 漏洞详情自带页头与内边距，不再叠加全局命令栏；
// 其余页面统一由 ConsoleTopbar 提供面包屑、域内子导航与全局操作。
function isFullBleed(pathname: string) {
  const p = (() => {
    try {
      return decodeURIComponent(pathname);
    } catch {
      return pathname;
    }
  })();
  // 静态导出开了 trailingSlash，列表页自身的 pathname 是 "/function/tasks/"，
  // 先去掉尾斜杠再判前缀，否则列表页会被误判成详情页而丢掉全局头部。
  const normalized = p.replace(/\/+$/, "");
  return (
    normalized.startsWith("/function/tasks/") ||
    // 漏洞详情自带头部（返回/导出/状态），再叠一层全局头部会出现双头部、双汉堡，
    // 且滚动时内层 sticky 头被全局头遮住一半（v0.7.6）。
    normalized.startsWith("/function/findings/detail")
  );
}

export function MainContent({ children }: { children: ReactNode }) {
  const pathname = usePathname();

  if (isFullBleed(pathname)) {
    // 全幅页（任务/漏洞详情）必须吃满剩余视口高度：外层 flex 列 + 内部页头固定、
    // 内容区自己滚，避免页头高度一变就把底部输入框顶出屏幕。
    return (
      <div data-full-bleed className="flex min-h-0 min-w-0 flex-1 flex-col">
        {children}
      </div>
    );
  }

  return (
    <>
      <ConsoleTopbar />
      {/* 横向边距由 .c-body 统一提供，内容卡片与顶栏卡片落同一条边；
          这里只补顶栏与内容的纵向间距。 */}
      <div className="min-h-0 min-w-0 flex-1 overflow-x-hidden pb-6 has-data-[content-padding=false]:pb-0">
        {children}
      </div>
    </>
  );
}
