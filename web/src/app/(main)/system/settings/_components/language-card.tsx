"use client";

import * as React from "react";

import { CheckIcon, LanguagesIcon } from "lucide-react";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { LOCALE_OPTIONS, type LocaleKey } from "@/lib/i18n/core";
import { useLocaleState } from "@/lib/i18n/locale-state";

// 界面语言卡片（v0.4.138）：P0 用客户端 cookie 即时生效；
// ui_locale 服务端持久化随二期登录对账补齐。
export function LanguageCard() {
  const { locale, setLocale } = useLocaleState();
  const t = (zh: string, en: string) => (locale === "en" ? en : zh);

  return (
    <Card data-content-padding={false}>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <LanguagesIcon className="size-4" />
          {t("界面语言", "Interface language")}
        </CardTitle>
        <CardDescription>
          {t(
            "控制台界面显示语言；保存后立即生效，浏览器会记住选择。",
            "Console display language; applies immediately and the browser remembers your choice.",
          )}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <RadioGroup
          value={locale}
          onValueChange={(v) => setLocale(v as LocaleKey)}
          className="grid gap-2 sm:grid-cols-2"
        >
          {LOCALE_OPTIONS.map((o) => (
            <Label
              key={o.value}
              htmlFor={"locale-" + o.value}
              className="flex cursor-pointer items-center gap-2 rounded-md border p-2.5 text-sm hover:bg-muted/40 has-[[data-state=checked]]:border-primary"
            >
              <RadioGroupItem id={"locale-" + o.value} value={o.value} />
              <span>{o.label}</span>
              {o.value === locale ? <CheckIcon className="ml-auto size-4 text-primary" /> : null}
            </Label>
          ))}
        </RadioGroup>
      </CardContent>
    </Card>
  );
}
