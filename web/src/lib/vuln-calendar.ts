import type { Finding } from "./types";

/**
 * 漏洞日历热力图的纯聚合：把漏洞条目按「浏览器本地时间」落到日格或小时/分钟格。
 * 移植自 4zrcin web/src/lib/vuln-calendar.ts，数据源换成 4zreco 的 Finding
 * （时间字段 created_at → ts；severity 枚举两端一致）。
 *
 * 判定边界：这里只按 ts 聚合与按 severity 取主色，不改漏洞等级、不判断结论是否
 * 成立（已驳回仍计入当天的格子），也不凭空格编造数据。日格首列对齐周日；今日
 * 24 小时格、最近一小时 60 分钟格、最近三十分钟 30 分钟格都以当前时刻结束。
 * 格键用本地时间生成，月标签与格子因此同口径。
 */

export const CALENDAR_WINDOWS = [
  { id: "year", label: "过去一年", weeks: 53 },
  { id: "half", label: "近半年", weeks: 26 },
  { id: "today", label: "今日" },
  { id: "hour", label: "最近一小时", minutes: 60 },
  { id: "minute30", label: "最近三十分钟", minutes: 30 },
] as const;

export type CalendarWindowId = (typeof CALENDAR_WINDOWS)[number]["id"];
export type CalendarUnit = "day" | "hour" | "minute";

export interface CalendarDay {
  /** 本地格键：日格 YYYY-MM-DD，小时格 YYYY-MM-DDTHH，分钟格 YYYY-MM-DDTHH:mm。 */
  date: string;
  total: number;
  critical: number;
  high: number;
  medium: number;
  low: number;
  unlabelled: number;
  /** 当格最高严重度，决定格子主色。 */
  tone: "critical" | "high" | "medium" | "low" | "none";
}

export interface CalendarBuild {
  days: CalendarDay[];
  first: string;
  last: string;
  total: number;
  unit: CalendarUnit;
  window: CalendarWindowId | "weeks";
}

const pad = (n: number) => String(n).padStart(2, "0");

/** 本地日历日键，不借 toISOString（那会把日期换成 UTC）。 */
function localDay(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

function localHour(d: Date): string {
  return `${localDay(d)}T${pad(d.getHours())}`;
}

function localMinute(d: Date): string {
  return `${localHour(d)}:${pad(d.getMinutes())}`;
}

/** 生成 [last-(weeks*7-1), last] 的连续本地日键，首日对齐周日。 */
export function calendarRange(lastDate: string, weeks = 53): string[] {
  // 用本地中午解析，跨夏令时也不会把日期挪到前一天。
  const [y, m, d] = lastDate.split("-").map(Number);
  const last = new Date(y, m - 1, d, 12);
  if (Number.isNaN(last.getTime())) return [];
  const count = weeks * 7;
  const weekday = last.getDay(); // 0=周日
  const end = new Date(last.getFullYear(), last.getMonth(), last.getDate() + (6 - weekday), 12);
  const keys: string[] = [];
  for (let i = count - 1; i >= 0; i--) {
    keys.push(localDay(new Date(end.getFullYear(), end.getMonth(), end.getDate() - i, 12)));
  }
  return keys;
}

/** 当前窗口的格键；日格整周对齐，小时/分钟格以当前时刻收尾。 */
export function calendarKeys(window: CalendarWindowId | number, now: Date): { keys: string[]; unit: CalendarUnit } {
  if (typeof window === "number") return { keys: calendarRange(localDay(now), window), unit: "day" };
  const cfg = CALENDAR_WINDOWS.find((w) => w.id === window);
  if (!cfg) return { keys: calendarRange(localDay(now), 53), unit: "day" };
  if ("weeks" in cfg) return { keys: calendarRange(localDay(now), cfg.weeks), unit: "day" };
  const at = new Date(now.getFullYear(), now.getMonth(), now.getDate(), now.getHours(), now.getMinutes(), 0, 0);
  if (cfg.id === "today") {
    return {
      keys: Array.from({ length: 24 }, (_, h) => localHour(new Date(at.getFullYear(), at.getMonth(), at.getDate(), h))),
      unit: "hour",
    };
  }
  const count = cfg.minutes;
  return {
    keys: Array.from({ length: count }, (_, i) =>
      localMinute(new Date(at.getFullYear(), at.getMonth(), at.getDate(), at.getHours(), at.getMinutes() - (count - 1 - i))),
    ),
    unit: "minute",
  };
}

/**
 * 画格子的列分组：日窗按整周 7 天一列（GitHub 贡献图风格）；短窗按小时或
 * 分钟粒度每格一列，横向单行。短窗若把 24/60/30 个格子塞进同一个 flex-col，
 * 格子会被 w-full + aspect-square 撑到卡片宽，切「今日」时整卡变成一根巨柱。
 */
export function calendarColumns(days: CalendarDay[], unit: CalendarUnit): CalendarDay[][] {
  if (unit !== "day") return days.map((day) => [day]);
  const columns: CalendarDay[][] = [];
  for (let i = 0; i < days.length; i += 7) columns.push(days.slice(i, i + 7));
  return columns;
}

const TONE_RANK: Record<CalendarDay["tone"], number> = { none: 0, low: 1, medium: 2, high: 3, critical: 4 };

function bucket(key: string): CalendarDay {
  return { date: key, total: 0, critical: 0, high: 0, medium: 0, low: 0, unlabelled: 0, tone: "none" };
}

function keyOf(iso: string, unit: CalendarUnit): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  if (unit === "hour") return localHour(d);
  if (unit === "minute") return localMinute(d);
  return localDay(d);
}

/**
 * 把漏洞按窗口聚合；severity 的未知取值落入 unlabelled，不改写成某个等级。
 * 第二个参数兼容旧的「周数」调用（数字），界面传窗口 id。
 */
export function buildVulnCalendar(
  vulns: Finding[],
  window: CalendarWindowId | number = 53,
  now: Date = new Date(),
): CalendarBuild {
  const { keys, unit } = calendarKeys(window, now);
  const buckets = new Map<string, CalendarDay>();
  for (const key of keys) buckets.set(key, bucket(key));
  const wanted = new Set(keys);
  let total = 0;
  for (const v of vulns) {
    // inherited 是从来源任务继承的镜像行：全局口径下与本体重复，不计入格子。
    if (v.inherited) continue;
    const key = keyOf(v.ts, unit);
    if (!wanted.has(key)) continue; // 窗口外的旧漏洞不画，也不计入 total
    const day = buckets.get(key);
    if (!day) continue;
    day.total++;
    total++;
    const sev = (v.severity ?? "").toLowerCase();
    switch (sev) {
      case "critical":
        day.critical++;
        day.tone = "critical";
        break;
      case "high":
        day.high++;
        if (TONE_RANK.high > TONE_RANK[day.tone]) day.tone = "high";
        break;
      case "medium":
        day.medium++;
        if (TONE_RANK.medium > TONE_RANK[day.tone]) day.tone = "medium";
        break;
      case "low":
        day.low++;
        if (TONE_RANK.low > TONE_RANK[day.tone]) day.tone = "low";
        break;
      default:
        day.unlabelled++;
        break;
    }
  }
  return {
    days: keys.map((k) => buckets.get(k)!),
    first: keys[0] ?? "",
    last: keys[keys.length - 1] ?? "",
    total,
    unit,
    window: typeof window === "number" ? "weeks" : window,
  };
}
