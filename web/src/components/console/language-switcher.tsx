"use client";

import * as React from "react";

import { GlobeIcon } from "lucide-react";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { LOCALE_OPTIONS, type LocaleKey } from "@/lib/i18n/core";
import { useLocaleState } from "@/lib/i18n/locale-state";

// 顶栏语言切换（v0.4.138）：仿 theme-switcher 的极简图标按钮 + 下拉五选。
// 保存即写 pojun_locale cookie 并即时应用；登录前也可用（登录页角标同款）。
export function LanguageSwitcher() {
  const { locale, setLocale } = useLocaleState();
  const current = LOCALE_OPTIONS.find((o) => o.value === locale);

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          className="c-iconbtn"
          aria-label={current?.label ?? "Language"}
          title={current?.label ?? "Language"}
        >
          <GlobeIcon className="size-4" />
          <span className="sr-only">{current?.label ?? "Language"}</span>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" sideOffset={6}>
        <DropdownMenuLabel>{current?.label ?? "Language"}</DropdownMenuLabel>
        {LOCALE_OPTIONS.map((o) => (
          <DropdownMenuItem
            key={o.value}
            onSelect={() => setLocale(o.value as LocaleKey)}
            data-active={o.value === locale}
            className="flex items-center justify-between gap-2"
          >
            <span>{o.label}</span>
            {o.value === locale ? <span className="text-primary">●</span> : null}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
