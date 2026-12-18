"use client";

// 界面语言的客户端状态（v0.4.138）：独立于 preferences 管道的最小实现。
// 持久化 = ui_locale cookie（7 天，随访问续期）；服务端事实源 = settings 表
// ui_locale（登录后设置页保存）。boot 脚本 pre-paint 应用避免闪烁。

import * as React from "react";

import {
  LOCALE_DEFAULT,
  normalizeLocale,
  type LocaleKey,
} from "@/lib/i18n/core";
import { setLocaleCookie } from "@/scripts/locale-boot";

const EVENT = "4zreco-locale-change";

function readCookie(): LocaleKey {
  if (typeof document === "undefined") return LOCALE_DEFAULT;
  const m = document.cookie.match(/(?:^|; )(?:ui_locale|pojun_locale)=([^;]*)/); // rename-compat: 改名前写入的 cookie
  if (!m) return LOCALE_DEFAULT;
  return normalizeLocale(decodeURIComponent(m[1]));
}

function applyDom(locale: LocaleKey) {
  document.documentElement.lang = locale;
  document.documentElement.setAttribute("data-locale", locale);
}

export function useLocaleState() {
  const [locale, setLocaleState] = React.useState<LocaleKey>(LOCALE_DEFAULT);

  React.useEffect(() => {
    setLocaleState(readCookie());
    const onExternal = () => setLocaleState(readCookie());
    window.addEventListener(EVENT, onExternal);
    return () => window.removeEventListener(EVENT, onExternal);
  }, []);

  const setLocale = React.useCallback((next: LocaleKey) => {
    setLocaleCookie(next);
    applyDom(next);
    setLocaleState(next);
    window.dispatchEvent(new Event(EVENT));
  }, []);

  return { locale, setLocale };
}

// setLocaleCookie / applyDom 也被 boot 与登录页等非 hook 场景使用。
export { applyDom, readCookie as readLocaleCookie };
