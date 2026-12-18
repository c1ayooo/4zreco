"use client";

import * as React from "react";

import { useRouter } from "next/navigation";

import { Search } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from "@/components/ui/command";
import { navDomainKey, navItemKey } from "@/lib/i18n/core";
import { useT } from "@/lib/i18n/i18n-provider";
import type { NavMainItem } from "@/navigation/sidebar/sidebar-items";
import { sidebarItems } from "@/navigation/sidebar/sidebar-items";

type SearchItem = {
  id: string;
  group: string;
  groupKey: string;
  label: string;
  labelKey: string;
  url: string;
  icon?: NavMainItem["icon"];
  disabled?: boolean;
  newTab?: boolean;
};

const searchItems: SearchItem[] = sidebarItems.flatMap((group) =>
  group.items.flatMap((item) => {
    const groupKey = navDomainKey(group.id ?? "");
    if (item.subItems) {
      return item.subItems.map((sub) => ({
        id: sub.id,
        group: group.label ?? "Other",
        groupKey,
        label: sub.title,
        labelKey: navItemKey(sub.id),
        url: sub.url,
        icon: item.icon,
        disabled: sub.disabled,
        newTab: sub.newTab,
      }));
    }
    return [
      {
        id: item.id,
        group: group.label ?? "Other",
        groupKey,
        label: item.title,
        labelKey: navItemKey(item.id),
        url: item.url,
        icon: item.icon,
        disabled: item.disabled,
        newTab: item.newTab,
      },
    ];
  }),
);

function getAvailableItems(items: SearchItem[]) {
  return items.filter((item) => !item.disabled && !item.url.includes("coming-soon"));
}

const recommendations = getAvailableItems(searchItems);

function groupBy(items: SearchItem[]) {
  const groups = [...new Set(items.map((item) => item.group))];
  return groups.map((group) => ({
    group,
    items: items.filter((item) => item.group === group),
  }));
}

export function SearchDialog() {
  const { t, tf } = useT();
  const [open, setOpen] = React.useState(false);
  const [query, setQuery] = React.useState("");
  const router = useRouter();

  React.useEffect(() => {
    const down = (e: KeyboardEvent) => {
      if (e.key === "j" && (e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        setOpen((prev) => !prev);
      }
    };
    document.addEventListener("keydown", down);
    return () => document.removeEventListener("keydown", down);
  }, []);

  const handleOpenChange = (value: boolean) => {
    setOpen(value);
    if (!value) setQuery("");
  };

  const handleSelect = (item: SearchItem) => {
    if (item.disabled) return;
    handleOpenChange(false);
    if (item.newTab) {
      window.open(item.url, "_blank", "noopener,noreferrer");
    } else {
      router.push(item.url);
    }
  };

  // 展示层按 locale 翻译；过滤值保留原文，保证任一语言下都能用中文原词搜到。
  const localized = (item: SearchItem) => ({
    group: tf(item.groupKey, item.group),
    label: tf(item.labelKey, item.label),
  });

  const renderGroups = (items: SearchItem[]) =>
    groupBy(items).map(({ group, items: groupItems }, index) => (
      <React.Fragment key={group}>
        {index > 0 && <CommandSeparator />}
        <CommandGroup
          heading={(() => {
            const src = searchItems.find((i) => i.group === group);
            return src ? tf(src.groupKey, src.group) : group;
          })()}
        >
          {groupItems.map((item) => {
            const l = localized(item);
            return (
              <CommandItem
                disabled={item.disabled}
                key={`${group}-${item.id}`}
                value={`${item.group} ${item.label} ${l.group} ${l.label}`}
                onSelect={() => handleSelect(item)}
              >
                <span className="flex min-w-0 items-center gap-2">
                  {item.icon && <item.icon />}
                  <span className="truncate">{l.label}</span>
                </span>
              </CommandItem>
            );
          })}
        </CommandGroup>
      </React.Fragment>
    ));

  return (
    <>
      <Button
        onClick={() => handleOpenChange(true)}
        variant="link"
        className="c-search-trigger min-w-7 justify-center px-0! font-normal text-muted-foreground hover:no-underline"
        aria-label={t("common.search")}
      >
        <Search data-icon="inline-start" />
        {/* 窄屏（≤1280px）由 console.css 收成纯图标，可访问名走 aria-label */}
        <span className="c-search-label">{t("common.search")}</span>
        <kbd className="inline-flex h-5 select-none items-center gap-1 rounded border bg-muted px-1.5 font-medium text-[11px]">
          <span className="text-xs">⌘</span>J
        </kbd>
      </Button>
      <CommandDialog open={open} onOpenChange={handleOpenChange}>
        <Command>
          <CommandInput
            placeholder={tf("shell.searchPlaceholder", "Search dashboards, users, and more…")}
            value={query}
            onValueChange={setQuery}
          />
          <CommandList>
            <CommandEmpty>{tf("shell.noResults", "No results found.")}</CommandEmpty>
            {query ? renderGroups(searchItems) : renderGroups(recommendations)}
          </CommandList>
        </Command>
      </CommandDialog>
    </>
  );
}
