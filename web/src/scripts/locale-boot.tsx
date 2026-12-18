"use client";

// LocaleBootScript：pre-paint 把 cookie 里的界面语言写到 <html lang> 与
// <html data-locale>，防止语言切换/刷新时的混合语言闪烁（仿 theme-boot 模式）。
// 语言的服务端事实源是 settings 表 ui_locale；登录后由设置页/前端 provider 对账。
// Cookie 名与它同名、刻意不带产品名：这段脚本内联在每个导出页的 HTML 里（含未登录
// 的 /login、/setup），CI 门禁要求未鉴权 HTML 不出现产品名。

import { LOCALE_DEFAULT, type LocaleKey, normalizeLocale } from "@/lib/i18n/core";

export function LocaleBootScript() {
  const code = `
(function(){
  try {
    var m = document.cookie.match(/(?:^|; )ui_locale=([^;]*)/);
    var v = m ? decodeURIComponent(m[1]) : "${LOCALE_DEFAULT}";
    v = v.replace(/[^a-zA-Z-]/g, "").slice(0, 10) || "${LOCALE_DEFAULT}";
    var loc = (function(s){
      s = s.toLowerCase();
      if (!s || s === "zh" || s.indexOf("zh-") === 0) return "zh-CN";
      if (s.indexOf("en") === 0) return "en";
      if (s.indexOf("ru") === 0) return "ru";
      if (s.indexOf("ja") === 0) return "ja";
      if (s.indexOf("ko") === 0) return "ko";
      return "${LOCALE_DEFAULT}";
    })(v);
    document.documentElement.lang = loc;
    document.documentElement.setAttribute("data-locale", loc);
  } catch (e) {}
})();
`;
  return <script dangerouslySetInnerHTML={{ __html: code }} />;
}

// setLocaleCookie 语言切换/登录后写 cookie（7 天，随访问续期）。
export function setLocaleCookie(locale: LocaleKey) {
  document.cookie = `ui_locale=${encodeURIComponent(locale)}; path=/; max-age=604800; samesite=lax`;
}
