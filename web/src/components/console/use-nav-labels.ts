"use client";

// 导航标签的统一翻译出口：sidebar item id（kebab-case）→ nav.<camelCase> 键，
// 分组（域）按 group id（1–5）→ nav.domain.* 键。字典未覆盖时回退中文原值，
// 保证 zh-CN 永远显示原文、其他语言缺键不裸露键名。

import { navItemKey, navDomainKey } from "@/lib/i18n/core";
import { useT } from "@/lib/i18n/i18n-provider";

import type { ConsoleDomain, ConsoleEntry } from "./console-nav";

export function useNavLabels() {
  const { tf } = useT();
  return {
    domainLabel: (domain: ConsoleDomain) => tf(navDomainKey(domain.id), domain.label),
    entryTitle: (entry: ConsoleEntry) => tf(navItemKey(entry.id), entry.title),
  };
}
