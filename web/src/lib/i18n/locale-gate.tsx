"use client";

// LocaleGate：持有 locale 状态并把 LocaleProvider 挂进根布局。
// 值来源 = pojun_locale cookie（useLocaleState）；服务端事实源（settings 表
// ui_locale）由设置页保存后写回 cookie，这里只认 cookie，避免静态导出下的
// 请求瀑布。首帧渲染 LOCALE_DEFAULT，挂载后按 cookie 重渲染（与主题管道
// 同构的 post-hydration 更新，不产生 hydration mismatch）。

import * as React from "react";

import { LocaleProvider } from "./i18n-provider";
import { useLocaleState } from "./locale-state";

export function LocaleGate({ children }: { children: React.ReactNode }) {
  const { locale } = useLocaleState();
  return <LocaleProvider locale={locale}>{children}</LocaleProvider>;
}
