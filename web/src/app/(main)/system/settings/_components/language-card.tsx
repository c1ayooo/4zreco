"use client";

import { LanguagesIcon } from "lucide-react";

import { OptionCards } from "@/components/forms/option-cards";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { LOCALE_OPTIONS, type LocaleKey } from "@/lib/i18n/core";
import { useLocaleState } from "@/lib/i18n/locale-state";

// 界面语言卡片（v0.4.138）：P0 用客户端 cookie 即时生效；
// ui_locale 服务端持久化随二期登录对账补齐。
export function LanguageCard() {
  const { locale, setLocale } = useLocaleState();
  const t = (zh: string, en: string) => (locale === "en" ? en : zh);

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <LanguagesIcon className="size-4 text-muted-foreground" aria-hidden="true" />
          {t("界面语言", "Interface language")}
        </CardTitle>
        <CardDescription>
          {t(
            "控制台界面显示语言；保存后立即生效，浏览器会记住选择。",
            "Console display language; applies immediately and the browser remembers your choice.",
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-1 flex-col justify-center">
        <OptionCards
          value={locale}
          onValueChange={(v) => setLocale(v as LocaleKey)}
          columns={2}
          compact
          options={LOCALE_OPTIONS.map((o) => ({ value: o.value, title: o.label }))}
        />
      </CardContent>
    </Card>
  );
}
