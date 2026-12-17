/**
 * 系列轴（来自 4zrcin 大屏原型的十套配色身份）。
 * 只换强调色身份（--primary / --primary-solid / hover / --ring / 色块），
 * 明暗两套值在 globals.css 的 [data-series] 块各自成对，任意组合都成立。
 * 持久化走 localStorage['aspect-series']（首帧由 theme-boot 读取定稿）。
 */
export const THEME_SERIES = [
  { id: "ops", code: "01", name: "OPS", label: "纸面工程" },
  { id: "spider", code: "02", name: "SPIDER", label: "蛛网战术" },
  { id: "neural", code: "03", name: "NEURAL", label: "神经星环" },
  { id: "factory", code: "04", name: "FACTORY", label: "机器人工厂" },
  { id: "nebula", code: "05", name: "NEBULA", label: "星核蜘蛛" },
  { id: "forge", code: "06", name: "FORGE", label: "视界熔炉" },
  { id: "works", code: "07", name: "WORKS", label: "天工开物" },
  { id: "ion", code: "08", name: "ION", label: "离子回路" },
  { id: "park", code: "09", name: "PARK", label: "智造园区" },
  { id: "hq", code: "10", name: "HQ", label: "智能总部" },
] as const;

export const THEME_SERIES_IDS = THEME_SERIES.map((s) => s.id);

export type ThemeSeries = (typeof THEME_SERIES)[number]["id"];

/** 与 globals.css 基础令牌一致：不选系列时就是 FORGE 冰蓝脸面。 */
export const DEFAULT_THEME_SERIES: ThemeSeries = "forge";

const STORAGE_KEY = "aspect-series";

export function isThemeSeries(value: string | null | undefined): value is ThemeSeries {
  return THEME_SERIES.some((s) => s.id === value);
}

export function readThemeSeries(): ThemeSeries {
  if (typeof window === "undefined") return DEFAULT_THEME_SERIES;
  try {
    const v = window.localStorage.getItem(STORAGE_KEY);
    return isThemeSeries(v) ? v : DEFAULT_THEME_SERIES;
  } catch {
    return DEFAULT_THEME_SERIES;
  }
}

export function applyThemeSeries(series: ThemeSeries): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, series);
  } catch {
    // 持久化失败不影响本次生效。
  }
  document.documentElement.setAttribute("data-series", series);
}
