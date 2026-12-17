"use client";

import * as React from "react";

import { Check, Moon, Palette, Sun } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useT } from "@/lib/i18n/i18n-provider";
import { persistPreference } from "@/lib/preferences/preferences-storage";
import {
  applyThemeSeries,
  DEFAULT_THEME_SERIES,
  readThemeSeries,
  THEME_SERIES,
  type ThemeSeries,
} from "@/lib/preferences/series";
import { cn } from "@/lib/utils";
import { usePreferencesStore } from "@/stores/preferences/preferences-provider";

/**
 * 全站唯一的主题入口（4zrcin 设计语言）：页头右侧调色板按钮，浮层里是
 * 明/暗两键与十套系列。系列只换强调色身份，明暗两套各自成对，可任意组合。
 * 明暗走偏好存储（client-cookie + store），系列走 localStorage['aspect-series']。
 */
export function ThemeMenu() {
  const { tf } = useT();
  const themeMode = usePreferencesStore((s) => s.themeMode);
  const setThemeMode = usePreferencesStore((s) => s.setThemeMode);
  const [series, setSeries] = React.useState<ThemeSeries>(DEFAULT_THEME_SERIES);

  React.useEffect(() => {
    setSeries(readThemeSeries());
  }, []);

  const pickSeries = (id: ThemeSeries) => {
    setSeries(id);
    applyThemeSeries(id);
  };

  const isDark =
    themeMode === "dark" ||
    (themeMode === "system" && typeof document !== "undefined" && document.documentElement.classList.contains("dark"));
  const current = THEME_SERIES.find((s) => s.id === series) ?? THEME_SERIES[5];

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button size="icon" variant="outline" aria-label={tf("shell.themeMenu", "主题与系列")}>
          <Palette className="size-4" aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" sideOffset={6} className="w-64">
        <fieldset className="flex gap-1 rounded-lg border-0 bg-surface-2 p-1">
          {(
            [
              { id: "light", name: "亮色", Icon: Sun },
              { id: "dark", name: "暗色", Icon: Moon },
            ] as const
          ).map(({ id, name, Icon }) => {
            const active = isDark === (id === "dark");
            return (
              <button
                key={id}
                type="button"
                aria-label={name}
                aria-pressed={active}
                className={cn(
                  "flex flex-1 items-center justify-center gap-1.5 rounded-md px-2 py-1 text-caption transition-colors",
                  active ? "bg-card text-ink shadow-sm" : "text-ink-3 hover:text-ink",
                )}
                onClick={() => {
                  setThemeMode(id);
                  void persistPreference("theme_mode", id);
                }}
              >
                <Icon className="size-3.5" aria-hidden />
                <span>{name}</span>
              </button>
            );
          })}
        </fieldset>
        <DropdownMenuLabel className="pt-2">SERIES</DropdownMenuLabel>
        {THEME_SERIES.map((s) => {
          const active = s.id === series;
          return (
            <DropdownMenuItem
              key={s.id}
              aria-pressed={active}
              onSelect={() => pickSeries(s.id)}
              className={cn("gap-2", active && "bg-surface-2 text-ink")}
            >
              <span aria-hidden className="zrcin-series-dot" data-series={s.id} />
              <span className="min-w-0 truncate">
                <span className="font-mono text-ink-3 text-meta">{s.code}</span> {s.name}
                <span className="text-ink-3"> {s.label}</span>
              </span>
              {active ? <Check className="ml-auto size-3.5 shrink-0" aria-hidden /> : null}
            </DropdownMenuItem>
          );
        })}
        <span className="sr-only" aria-live="polite">
          {`当前系列 ${current.code} ${current.name} ${current.label}`}
        </span>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
