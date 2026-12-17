import type { NavGroup, NavMainItem } from "@/navigation/sidebar/sidebar-items";
import { sidebarItems } from "@/navigation/sidebar/sidebar-items";

export interface ConsoleEntry {
  id: string;
  title: string;
  url: string;
  icon?: NavMainItem["icon"];
  disabled?: boolean;
  newTab?: boolean;
}

export interface ConsoleDomain {
  id: string;
  label: string;
  icon: NonNullable<NavGroup["icon"]>;
  items: ConsoleEntry[];
  /** 点击域时进入的默认页（域内第一项）。 */
  home: string;
}

function flatten(group: NavGroup): ConsoleEntry[] {
  return group.items.flatMap((item) => {
    if ("subItems" in item && item.subItems?.length) {
      return item.subItems.map((sub) => ({
        id: sub.id,
        title: sub.title,
        url: sub.url,
        icon: item.icon,
        disabled: sub.disabled,
        newTab: sub.newTab,
      }));
    }
    if (!("url" in item)) return [];
    return [
      {
        id: item.id,
        title: item.title,
        url: item.url,
        icon: item.icon,
        disabled: item.disabled,
        newTab: item.newTab,
      },
    ];
  });
}

export const CONSOLE_DOMAINS: ConsoleDomain[] = sidebarItems
  .filter((group): group is NavGroup & { icon: NonNullable<NavGroup["icon"]> } => Boolean(group.icon))
  .map((group) => {
    const items = flatten(group);
    return {
      id: String(group.id),
      label: group.label ?? "控制台",
      icon: group.icon,
      items,
      home: items[0]?.url ?? "/dashboard",
    };
  });

export function decodePath(pathname: string): string {
  try {
    return decodeURIComponent(pathname);
  } catch {
    return pathname;
  }
}

function normalize(pathname: string): string {
  const p = decodePath(pathname).replace(/\/+$/, "");
  return p || "/";
}

/** 最长前缀命中：/function/tasks/detail 仍归属「任务」，/system/proxypool/clash 优先命中 Clash。 */
export function domainForPath(pathname: string): { domain: ConsoleDomain; item?: ConsoleEntry } {
  const path = normalize(pathname);
  let bestDomain: ConsoleDomain = CONSOLE_DOMAINS[0];
  let bestItem: ConsoleEntry | undefined;
  let bestLength = -1;

  for (const domain of CONSOLE_DOMAINS) {
    for (const item of domain.items) {
      const url = item.url.replace(/\/+$/, "");
      const hit = path === url || path.startsWith(`${url}/`);
      if (hit && url.length > bestLength) {
        bestDomain = domain;
        bestItem = item;
        bestLength = url.length;
      }
    }
  }

  return { domain: bestDomain, item: bestItem };
}
