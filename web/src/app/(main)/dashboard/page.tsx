"use client";

import * as React from "react";

import Link from "next/link";

import {
  ActivityIcon,
  ArrowUpRightIcon,
  BugIcon,
  ClockIcon,
  NetworkIcon,
  ShieldCheckIcon,
  ZapIcon,
} from "lucide-react";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";

import { StatHero } from "@/components/stat-hero";
import { StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { type ChartConfig, ChartContainer, ChartTooltip, ChartTooltipContent } from "@/components/ui/chart";
import { Progress } from "@/components/ui/progress";
import { VulnCalendar } from "@/components/vuln-calendar";
import { api } from "@/lib/api";
import { useT } from "@/lib/i18n/i18n-provider";
import type {
  Activity,
  Agent,
  ConvTokenSummary,
  Finding,
  FindingStats,
  InterceptPending,
  LLMProfile,
  MCPServer,
  Settings,
  SkillItem,
  Stats,
  Task,
  TokenTotal,
  Tool,
  TrafficExchange,
  UsageStats,
} from "@/lib/types";
import { cn } from "@/lib/utils";

// ── chart constants ───────────────────────────────────────────────────────────

// Token 图表配置在组件内按 locale 构造（图例/tooltip 标签随语言切换）。
function tokenChartConfig(t: (k: string) => string) {
  return {
    input: { label: t("dashboard.inputMissed"), color: "var(--chart-2)" },
    output: { label: t("dashboard.output"), color: "var(--chart-3)" },
    cacheRead: { label: t("dashboard.cacheRead"), color: "var(--chart-1)" },
  } satisfies ChartConfig;
}

// ── helpers ──────────────────────────────────────────────────────────────────

function fmtRel(t: (k: string, p?: Record<string, unknown>) => string, ts?: string | number): string {
  if (!ts) return "—";
  const ms = Date.now() - (typeof ts === "number" ? ts * 1000 : Date.parse(ts as string));
  const s = Math.floor(ms / 1000);
  if (s < 60) return t("dashboard.relSec", { s });
  const m = Math.floor(s / 60);
  if (m < 60) return t("dashboard.relMin", { m });
  const h = Math.floor(m / 60);
  if (h < 24) return t("dashboard.relHour", { h });
  return t("dashboard.relDay", { d: Math.floor(h / 24) });
}

function fmtTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return String(n);
}

function assetTypeLabel(t: (k: string) => string, type: string): string {
  const known: Record<string, string> = {
    root_domain: t("dashboard.asset.rootDomain"),
    ip: "IP",
    subdomain: t("dashboard.asset.subdomain"),
    app: t("dashboard.asset.app"),
    service: t("dashboard.asset.service"),
    endpoint: t("dashboard.asset.endpoint"),
  };
  return known[type] ?? type;
}

const ASSET_COLORS: Record<string, string> = {
  root_domain: "bg-info",
  ip: "bg-info",
  subdomain: "bg-primary",
  app: "bg-primary",
  service: "bg-info",
  endpoint: "bg-success",
};

function statusColor(code: number): string {
  if (code < 300) return "text-success";
  if (code < 400) return "text-info";
  if (code < 500) return "text-warning";
  return "text-destructive";
}

function statusBg(code: number): string {
  if (code < 300) return "bg-success";
  if (code < 400) return "bg-info";
  if (code < 500) return "bg-warning";
  return "bg-destructive";
}

// ── sub-components ────────────────────────────────────────────────────────────

function SectionTitle({
  icon: Icon,
  children,
  sub,
}: {
  icon: React.ElementType;
  children: React.ReactNode;
  sub?: React.ReactNode;
}) {
  return (
    <div className="mb-3 flex items-center justify-between">
      <div className="flex items-center gap-1.5 font-semibold text-xs">
        <Icon className="size-3.5 text-muted-foreground" />
        {children}
      </div>
      {sub && <span className="text-[11px] text-muted-foreground">{sub}</span>}
    </div>
  );
}

// ── page ─────────────────────────────────────────────────────────────────────

export default function DashboardPage() {
  // data state
  const [tasks, setTasks] = React.useState<Task[]>([]);
  // 发现不再全量拉（体检 O4：此前 findings 无上限，发现多了首屏明显变慢）——
  // 计数/严重度分布走 findingStats（后端聚合），最近发现只拉 8 条（按时间倒序）。
  const [findingStatsData, setFindingStatsData] = React.useState<FindingStats | null>(null);
  const [findings, setFindings] = React.useState<Finding[]>([]); // 最近发现（≤8 条，仅列表用）
  const [stats, setStats] = React.useState<Stats | null>(null);
  const [settings, setSettings] = React.useState<Settings | null>(null);
  const [pending, setPending] = React.useState<InterceptPending[]>([]);
  const [activity, setActivity] = React.useState<Activity[]>([]);
  const [_tokens, setTokens] = React.useState<TokenTotal | null>(null);
  const [convTokens, setConvTokens] = React.useState<ConvTokenSummary[]>([]);
  const [usageStats, setUsageStats] = React.useState<UsageStats | null>(null);
  const [assetCounts, setAssetCounts] = React.useState<Record<string, number>>({});
  const [traffic, setTraffic] = React.useState<TrafficExchange[]>([]);
  const [trafficCount, setTrafficCount] = React.useState(0);
  const [partialError, setPartialError] = React.useState(false);
  const [_agents, setAgents] = React.useState<Agent[]>([]);
  const [_mcpServers, setMcpServers] = React.useState<MCPServer[]>([]);
  const [_skills, setSkills] = React.useState<SkillItem[]>([]);
  const [tools, setTools] = React.useState<Tool[]>([]);
  const [llmProfiles, setLLMProfiles] = React.useState<LLMProfile[]>([]);
  // 漏洞日历（4zrcin 移植）：全量发现列表（后端无分页路径上限 500 条、已瘦身）。
  // 独立低频轮询（60s）——日历是长程视图，不值得跟随 5s 快轮询。
  const [calendarFindings, setCalendarFindings] = React.useState<Finding[]>([]);
  const [calendarLoading, setCalendarLoading] = React.useState(true);

  // The task list is the most expensive dashboard source. Poll it independently
  // so a large history cannot hold back every other dashboard panel.
  React.useEffect(() => {
    let alive = true;
    let loading = false;
    let signature = "";
    const load = async () => {
      if (loading) return;
      loading = true;
      try {
        const tr = await api.tasks();
        if (!alive) return;
        const nextSignature = JSON.stringify(tr.tasks);
        if (nextSignature !== signature) {
          signature = nextSignature;
          setTasks(tr.tasks);
        }
      } catch {
        /* transient errors — next poll retries */
      } finally {
        loading = false;
      }
    };
    void load();
    const t = setInterval(load, 5000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);

  // The remaining fast sources stay batched so one poll causes a single render.
  React.useEffect(() => {
    let alive = true;
    let loading = false;
    const load = async () => {
      if (loading) return;
      loading = true;
      try {
        const [findingsPage, fstats, stats, settings, pending, activity, tokens, conversationTokens] =
          await Promise.all([
            api.findingsPage({ page: 1, pageSize: 8, sort: "time" }),
            api.findingStats(),
            api.stats(),
            api.settings(),
            api.interceptPending(),
            api.activity(undefined, { limit: 30 }),
            api.tokenStats(),
            api.conversationTokens(),
          ]);
        if (!alive) return;
        setFindings(findingsPage.items);
        setFindingStatsData(fstats);
        setStats(stats);
        setSettings(settings);
        setPending(pending);
        setActivity(activity.items);
        setTokens(tokens.total ?? null);
        setConvTokens(conversationTokens);
      } catch {
        // Preserve stale data and retry on the next interval.
      } finally {
        loading = false;
      }
    };
    void load();
    const timer = setInterval(load, 5000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, []);

  // slow poll: traffic, assets, system-static (every 15s)
  React.useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const [traf, counts, agentList, mcpList, skillList, toolList, profileList, usage] = await Promise.all([
          api.traffic(0, 50),
          api.assetCounts(),
          api.agents(),
          api.mcpServers(),
          api.skills(),
          api.tools(),
          api.llmProfiles(),
          api.usageStats(365),
        ]);
        if (!alive) return;
        setTraffic(traf.exchanges ?? []);
        setTrafficCount(traf.total ?? traf.exchanges?.length ?? 0);
        setAssetCounts(counts ?? {});
        setAgents(agentList);
        setMcpServers(mcpList);
        setSkills(skillList);
        setTools(toolList);
        setLLMProfiles(profileList);
        setUsageStats(usage);
        setPartialError(false);
      } catch {
        // 任一数据源失败都不该整页白屏：标记部分失败，横幅提示后继续渲染。
        setPartialError(true);
      }
    };
    void load();
    const t = setInterval(load, 15000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, []);

  // 漏洞日历数据源（60s 低频轮询；失败保旧，不打扰页面）。
  React.useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const list = await api.findings();
        if (!alive) return;
        setCalendarFindings(list);
        setCalendarLoading(false);
      } catch {
        if (alive) setCalendarLoading(false); // 保留上一次数据
      }
    };
    void load();
    const timer = setInterval(load, 60_000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, []);

  // ── derived ───────────────────────────────────────────────────────────────

  const tasksByStatus = React.useMemo(() => {
    const m: Record<string, number> = {};
    for (const t of tasks) m[t.status] = (m[t.status] ?? 0) + 1;
    return m;
  }, [tasks]);

  const sortedTasks = React.useMemo(
    () =>
      [...tasks]
        .sort((a, b) => (b.last_activity_unix ?? b.created_unix ?? 0) - (a.last_activity_unix ?? a.created_unix ?? 0))
        .slice(0, 5),
    [tasks],
  );

  const recentFindings = React.useMemo(
    () => [...findings].sort((a, b) => Date.parse(b.ts) - Date.parse(a.ts)).slice(0, 8),
    [findings],
  );

  const recentActivity = React.useMemo(
    () =>
      [...activity]
        .filter((a) => a.kind !== "usage")
        .sort((a, b) => b.seq - a.seq)
        .slice(0, 6),
    [activity],
  );

  const totalAssets = React.useMemo(() => Object.values(assetCounts).reduce((a, b) => a + b, 0), [assetCounts]);

  // asset type breakdown
  const assetByType = React.useMemo(() => {
    return Object.entries(assetCounts)
      .filter(([, n]) => n > 0)
      .sort(([, a], [, b]) => b - a)
      .slice(0, 8);
  }, [assetCounts]);

  const assetMax = assetByType[0]?.[1] ?? 1;

  // traffic status code breakdown
  const trafficByCodes = React.useMemo(() => {
    const m: Record<number, number> = {};
    for (const e of traffic) {
      const bucket = Math.floor(e.status / 100) * 100;
      m[bucket] = (m[bucket] ?? 0) + 1;
    }
    return Object.entries(m)
      .sort(([a], [b]) => Number(a) - Number(b))
      .map(([code, n]) => ({ code: Number(code), n }));
  }, [traffic]);

  const trafficMax = Math.max(...trafficByCodes.map((x) => x.n), 1);
  const recentTraffic = [...traffic].sort((a, b) => Date.parse(b.ts) - Date.parse(a.ts)).slice(0, 5);

  // system
  const activeProfile = llmProfiles.find((p) => p.is_default);
  const _enabledTools = tools.filter((t) => t.enabled);
  const pendingCount = pending.length;

  // ── token stats per LLM profile ──────────────────────────────────────────
  // tasks whose llm_profile_id is null/undefined used the active default profile
  const defaultProfileId = activeProfile ? Number(activeProfile.id) : null;

  // 数据源开关：旧版 = activity（task.tokens + 会话），新版 = llm_usage 计量账本。
  const [tokenVersion, setTokenVersion] = React.useState<"old" | "new">("old");
  // selected profile tab: "all" = 全部; number = specific profile id
  const [tokenTab, setTokenTab] = React.useState<number | null | "all">("all");
  // day range for the daily bar chart
  const [tokenDays, setTokenDays] = React.useState<7 | 30 | 90 | 180 | 365>(30);

  // profile 名 → id，用于把 llm_usage 的 profile_name 映射到现有 profile 分栏。
  const profileIdByName = React.useMemo(() => {
    const m = new Map<string, number>();
    for (const p of llmProfiles) m.set(p.name, Number(p.id));
    return m;
  }, [llmProfiles]);

  type Bucket = { input: number; output: number; cacheRead: number; cacheWrite: number; taskCount: number };

  // 旧版：按 profile 归桶（来自 activity 的 task.tokens + 会话用量）。
  const tokenByProfileOld = React.useMemo<Map<number | null, Bucket>>(() => {
    const m = new Map<number | null, Bucket>();
    const fold = (key: number | null, inp: number, out: number, cr: number, cw: number, addTask: boolean) => {
      const prev = m.get(key) ?? { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, taskCount: 0 };
      m.set(key, {
        input: prev.input + inp,
        output: prev.output + out,
        cacheRead: prev.cacheRead + cr,
        cacheWrite: prev.cacheWrite + cw,
        taskCount: prev.taskCount + (addTask ? 1 : 0),
      });
    };
    for (const t of tasks) {
      fold(
        t.llm_profile_id ?? defaultProfileId,
        t.tokens?.input_tokens ?? 0,
        t.tokens?.output_tokens ?? 0,
        t.tokens?.cache_read_tokens ?? 0,
        t.tokens?.cache_write_tokens ?? 0,
        true,
      );
    }
    for (const c of convTokens) {
      fold(
        c.llm_profile_id ?? defaultProfileId,
        c.input_tokens,
        c.output_tokens,
        c.cache_read_tokens,
        c.cache_write_tokens,
        false,
      );
    }
    return m;
  }, [tasks, convTokens, defaultProfileId]);

  // 新版：按 profile 归桶（来自 llm_usage 全局聚合，逐次调用精确）。
  const tokenByProfileNew = React.useMemo<Map<number | null, Bucket>>(() => {
    const m = new Map<number | null, Bucket>();
    for (const p of usageStats?.by_profile ?? []) {
      // 未匹配到现有 profile（改名/删除/空名）→ 落到默认桶，仍计入「全部」。
      const key = profileIdByName.get(p.profile_name) ?? defaultProfileId;
      const prev = m.get(key) ?? { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, taskCount: 0 };
      m.set(key, {
        input: prev.input + p.input_tokens,
        output: prev.output + p.output_tokens,
        cacheRead: prev.cacheRead + p.cache_read_tokens,
        cacheWrite: prev.cacheWrite + p.cache_write_tokens,
        taskCount: prev.taskCount + p.tasks,
      });
    }
    return m;
  }, [usageStats, profileIdByName, defaultProfileId]);

  const tokenByProfile = tokenVersion === "new" ? tokenByProfileNew : tokenByProfileOld;

  const displayedTokens = React.useMemo(() => {
    if (tokenTab === "all") {
      let input = 0,
        output = 0,
        cacheRead = 0,
        cacheWrite = 0,
        taskCount = 0;
      for (const v of tokenByProfile.values()) {
        input += v.input;
        output += v.output;
        cacheRead += v.cacheRead;
        cacheWrite += v.cacheWrite;
        taskCount += v.taskCount;
      }
      return { input, output, cacheRead, cacheWrite, taskCount };
    }
    const v = tokenByProfile.get(tokenTab as number | null);
    return v
      ? { input: v.input, output: v.output, cacheRead: v.cacheRead, cacheWrite: v.cacheWrite, taskCount: v.taskCount }
      : { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, taskCount: 0 };
  }, [tokenTab, tokenByProfile]);

  // 旧版每日：把任务/会话的总量按其创建日期归桶（近似，非真实每日消耗）。
  const dailyTokenDataOld = React.useMemo(() => {
    const now = new Date();
    now.setDate(now.getDate() - tokenDays);
    const cutoff = now.toISOString().slice(0, 10);
    const m = new Map<string, { input: number; output: number; cacheRead: number }>();
    const fold = (date: string, inp: number, out: number, cr: number) => {
      if (date < cutoff) return;
      const prev = m.get(date) ?? { input: 0, output: 0, cacheRead: 0 };
      m.set(date, { input: prev.input + inp, output: prev.output + out, cacheRead: prev.cacheRead + cr });
    };
    for (const t of tasks) {
      if (tokenTab !== "all" && (t.llm_profile_id ?? defaultProfileId) !== tokenTab) continue;
      fold(
        t.created_at.slice(0, 10),
        t.tokens?.input_tokens ?? 0,
        t.tokens?.output_tokens ?? 0,
        t.tokens?.cache_read_tokens ?? 0,
      );
    }
    for (const c of convTokens) {
      if (tokenTab !== "all" && (c.llm_profile_id ?? defaultProfileId) !== tokenTab) continue;
      fold(c.created_at.slice(0, 10), c.input_tokens, c.output_tokens, c.cache_read_tokens);
    }
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([date, v]) => ({ date: date.slice(5), ...v }));
  }, [tasks, convTokens, tokenDays, tokenTab, defaultProfileId]);

  // 新版每日：来自 llm_usage 的真实每日消耗（ts 是实际调用时刻）。
  const dailyTokenDataNew = React.useMemo(() => {
    const now = new Date();
    now.setDate(now.getDate() - tokenDays);
    const cutoff = now.toISOString().slice(0, 10);
    const m = new Map<string, { input: number; output: number; cacheRead: number }>();
    for (const d of usageStats?.daily ?? []) {
      if (d.date < cutoff) continue;
      if (tokenTab !== "all" && (profileIdByName.get(d.profile_name) ?? defaultProfileId) !== tokenTab) continue;
      const prev = m.get(d.date) ?? { input: 0, output: 0, cacheRead: 0 };
      m.set(d.date, {
        input: prev.input + d.input_tokens,
        output: prev.output + d.output_tokens,
        cacheRead: prev.cacheRead + d.cache_read_tokens,
      });
    }
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([date, v]) => ({ date: date.slice(5), ...v }));
  }, [usageStats, tokenDays, tokenTab, profileIdByName, defaultProfileId]);

  const dailyTokenData = tokenVersion === "new" ? dailyTokenDataNew : dailyTokenDataOld;

  // activity kind label
  function kindLabel(a: Activity): string {
    if (a.kind === "tool_use") return a.tool ?? "tool_use";
    if (a.kind === "tool_result") return "tool_result";
    return a.kind;
  }

  function _workerColor(w: string): string {
    if (w === "planner") return "text-primary";
    if (w === "mainagent") return "text-info";
    return "text-info";
  }

  function workerBg(w: string): string {
    if (w === "planner") return "bg-primary/10 text-primary border-primary/20";
    if (w === "mainagent") return "bg-info/10 text-info border-info/20";
    return "bg-info/10 text-info border-info/20";
  }

  // ── render ────────────────────────────────────────────────────────────────

  const { t, tf } = useT();
  const dailyTrendConfig = tokenChartConfig(t);

  return (
    <div className="flex flex-1 flex-col gap-4 pb-6">
      {/* ── Header ── */}
      <StatHero
        eyebrow={t("dashboard.eyebrow")}
        title={t("dashboard.title")}
        stats={[
          {
            label: t("dashboard.pendingFindings"),
            value: findingStatsData?.pending ?? 0,
            hint: tf(
              "dashboard.sevHint",
              `严重 ${findingStatsData?.critical ?? 0} · 高危 ${findingStatsData?.high ?? 0}`,
              {
                c: findingStatsData?.critical ?? 0,
                h: findingStatsData?.high ?? 0,
              },
            ),
          },
          {
            label: t("dashboard.runningTasks"),
            value: tasksByStatus.running ?? 0,
            hint: tf("dashboard.exploringHint", "探索中（含排队等待）"),
          },
          { label: t("dashboard.assets"), value: totalAssets },
          { label: t("dashboard.trafficExchanges"), value: trafficCount },
        ]}
      />

      {/* 行动中心：首屏先回答“我现在该处理什么”，而不是先看趋势图。 */}
      <div className="grid gap-3 sm:grid-cols-2">
        <Link href="/function/findings" className="block">
          <Card className="flex-row items-center justify-between gap-4 border-l-2 border-l-destructive/70 px-4 py-3 transition hover:border-destructive/50">
            <div className="flex items-center gap-2 text-xs">
              <BugIcon className="size-3.5 text-destructive" /> {t("dashboard.pendingFindings")}
            </div>
            <div className="flex items-baseline gap-2">
              <span className="font-mono font-semibold text-lg tabular-nums">{findingStatsData?.pending ?? 0}</span>
              <span className="text-[11px] text-muted-foreground">
                {tf(
                  "dashboard.sevHint",
                  `严重 ${findingStatsData?.critical ?? 0} · 高危 ${findingStatsData?.high ?? 0}`,
                  {
                    c: findingStatsData?.critical ?? 0,
                    h: findingStatsData?.high ?? 0,
                  },
                )}
              </span>
            </div>
          </Card>
        </Link>
        <Link href="/function/tasks" className="block">
          <Card className="flex-row items-center justify-between gap-4 border-l-2 border-l-info/70 px-4 py-3 transition hover:border-info/50">
            <div className="flex items-center gap-2 text-xs">
              <ZapIcon className="size-3.5 text-info" /> {t("dashboard.abnormalTasks")}
            </div>
            <div className="flex items-baseline gap-2">
              <span className="font-mono font-semibold text-lg tabular-nums">
                {(tasksByStatus.failed ?? 0) + (tasksByStatus.timeout ?? 0) + (tasksByStatus.paused ?? 0)}
              </span>
              <span className="text-[11px] text-muted-foreground">{tf("dashboard.failedHint", "失败/超时/暂停")}</span>
            </div>
          </Card>
        </Link>
      </div>

      {partialError && (
        <Alert variant="destructive">
          <AlertTitle>{tf("dashboard.partialErrorTitle", "部分数据加载失败")}</AlertTitle>
          <AlertDescription>
            {tf(
              "dashboard.partialErrorBody",
              "个别接口暂时不可用，下方面板可能不是最新态势；系统会每 5–15 秒自动重试。",
            )}
          </AlertDescription>
        </Alert>
      )}

      {/* ── Row 1.5: 漏洞日历（4zrcin 移植；宽表式热力图独占一行，Token 消耗殿后） ── */}
      <VulnCalendar vulns={calendarFindings} loading={calendarLoading} />

      {/* ── Row 2: LLM Token 消耗 ── */}
      <Card className="p-4">
        {/* Header */}
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-1.5 font-semibold text-xs">
            <ZapIcon className="size-3.5 text-muted-foreground" />
            {t("dashboard.tokenUsage")}
            {/* 数据源开关：旧版=activity 统计（含历史任务），新版=llm_usage 计量账本（更准，仅覆盖启用后） */}
            <div className="ml-1 flex gap-0.5 rounded-md border bg-muted/30 p-0.5">
              {(
                [
                  { v: "old", label: t("dashboard.tokenSourceOld") },
                  { v: "new", label: t("dashboard.tokenSourceNew") },
                ] as const
              ).map(({ v, label }) => (
                <button
                  type="button"
                  key={v}
                  onClick={() => setTokenVersion(v)}
                  title={
                    v === "new"
                      ? tf(
                          "dashboard.tokenNewTip",
                          "新版：来自 llm_usage 计量账本，逐次调用精确、含中断消耗；仅覆盖启用后的数据",
                        )
                      : tf(
                          "dashboard.tokenOldTip",
                          "旧版：来自 activity 统计（含历史任务），中断消耗不计、无法精确到模型",
                        )
                  }
                  className={cn(
                    "rounded px-2 py-0.5 font-medium text-[11px] transition-colors",
                    tokenVersion === v
                      ? "bg-background text-foreground shadow-sm"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {label}
                </button>
              ))}
            </div>
            <span className="font-normal text-[11px] text-muted-foreground">
              {tokenVersion === "new" ? "llm_usage" : "activity"}
            </span>
          </div>
          {/* Profile tabs */}
          <div className="flex flex-wrap items-center gap-1">
            <button
              type="button"
              onClick={() => setTokenTab("all")}
              className={cn(
                "rounded-md px-2.5 py-1 font-medium text-[11px] transition-colors",
                tokenTab === "all"
                  ? "bg-foreground text-background"
                  : "bg-muted/30 text-muted-foreground hover:text-foreground",
              )}
            >
              {t("common.all")}
            </button>
            {llmProfiles.map((p) => {
              const key = Number(p.id);
              const hasData = tokenByProfile.has(key) || (p.is_default && tokenByProfile.has(defaultProfileId));
              const resolvedKey = tokenByProfile.has(key) ? key : p.is_default ? defaultProfileId : key;
              return (
                <button
                  type="button"
                  key={p.id}
                  onClick={() => setTokenTab(resolvedKey)}
                  className={cn(
                    "flex items-center gap-1 rounded-md px-2.5 py-1 font-medium text-[11px] transition-colors",
                    tokenTab === resolvedKey
                      ? "bg-foreground text-background"
                      : "bg-muted/30 text-muted-foreground hover:text-foreground",
                    !hasData && "opacity-40",
                  )}
                >
                  {p.name}
                  {p.is_default && (
                    <span
                      className={cn(
                        "rounded px-1 py-0 text-[11px]",
                        tokenTab === resolvedKey ? "bg-background/20 text-background" : "bg-success/20 text-success",
                      )}
                    >
                      {tf("dashboard.defaultBadge", "默认")}
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        </div>

        {/* Body: metrics left + bar chart right */}
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-[220px_1fr]">
          {/* Left: key metrics */}
          <div className="flex flex-col gap-4">
            {/* Total */}
            <div>
              <div className="text-[11px] text-muted-foreground">{tf("dashboard.totalInOut", "合计 (输入+输出)")}</div>
              <div className="mt-0.5 font-bold text-3xl tabular-nums tracking-tight">
                {fmtTokens(displayedTokens.input + displayedTokens.output) || "—"}
              </div>
              <div className="mt-0.5 text-[11px] text-muted-foreground">
                {tf("dashboard.tasksCount", "{n} 个任务", { n: displayedTokens.taskCount })}
              </div>
            </div>

            {/* Per-type bars */}
            <div className="space-y-3">
              {(() => {
                // input 已含缓存；拆成不重叠三段：未命中输入 + 缓存命中 + 输出 = 总量。
                const total = displayedTokens.input + displayedTokens.output;
                return [
                  {
                    label: t("dashboard.inputMissed"),
                    value: displayedTokens.input - displayedTokens.cacheRead,
                    barColor: dailyTrendConfig.input.color!,
                    text: "text-info",
                  },
                  {
                    label: t("dashboard.cacheHit"),
                    value: displayedTokens.cacheRead,
                    barColor: dailyTrendConfig.cacheRead.color!,
                    text: "text-success",
                  },
                  {
                    label: t("dashboard.output"),
                    value: displayedTokens.output,
                    barColor: dailyTrendConfig.output.color!,
                    text: "text-primary",
                  },
                ].map(({ label, value, barColor, text }) => {
                  const pct = total > 0 ? (value / total) * 100 : 0;
                  return (
                    <div key={label}>
                      <div className="mb-1 flex items-center justify-between text-[11px]">
                        <span className="text-muted-foreground">{label}</span>
                        <span className={cn("font-mono font-semibold tabular-nums", text)}>{fmtTokens(value)}</span>
                      </div>
                      <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                        <div
                          className="h-full rounded-full transition-[width] duration-500"
                          style={{ width: `${pct}%`, background: barColor }}
                        />
                      </div>
                    </div>
                  );
                });
              })()}
            </div>

            {/* Cache hit rate */}
            {(() => {
              // input 已含缓存 → 命中率 = 缓存命中 / 总输入。
              const denominator = displayedTokens.input;
              const hitPct = denominator > 0 ? Math.round((displayedTokens.cacheRead / denominator) * 100) : 0;
              return (
                <div className="flex items-center justify-between rounded-lg border bg-muted/20 px-3 py-2 text-[11px]">
                  <span className="text-muted-foreground">{tf("dashboard.cacheHitRate", "缓存命中率")}</span>
                  <span className={cn("font-semibold tabular-nums", hitPct > 50 ? "text-success" : "text-warning")}>
                    {hitPct}%
                  </span>
                </div>
              );
            })()}
          </div>

          {/* Right: daily bar chart */}
          <div className="flex min-h-0 flex-col">
            <div className="mb-2 flex items-center justify-between">
              <div className="flex gap-3 text-[11px] text-muted-foreground">
                {(["input", "output", "cacheRead"] as const).map((k) => (
                  <span key={k} className="flex items-center gap-1">
                    <span
                      className="inline-block size-2 rounded-sm"
                      style={{ background: dailyTrendConfig[k].color }}
                    />
                    {dailyTrendConfig[k].label}
                  </span>
                ))}
              </div>
              <div className="flex gap-0.5 rounded-md border bg-muted/30 p-0.5">
                {(
                  [
                    { days: 7, label: t("dashboard.range7d") },
                    { days: 30, label: t("dashboard.range30d") },
                    { days: 90, label: t("dashboard.range3m") },
                    { days: 180, label: t("dashboard.range6m") },
                    { days: 365, label: t("dashboard.range1y") },
                  ] as const
                ).map(({ days, label }) => (
                  <button
                    type="button"
                    key={days}
                    onClick={() => setTokenDays(days)}
                    className={cn(
                      "rounded px-2.5 py-0.5 font-medium text-[11px] transition-colors",
                      tokenDays === days
                        ? "bg-background text-foreground shadow-sm"
                        : "text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </div>

            {dailyTokenData.length === 0 ? (
              <div
                className="flex flex-1 items-center justify-center rounded-lg border bg-muted/10 text-muted-foreground text-xs"
                style={{ minHeight: 180 }}
              >
                {tf("dashboard.noData", "暂无数据")}
              </div>
            ) : (
              <ChartContainer config={dailyTrendConfig} className="h-[200px] w-full">
                <BarChart data={dailyTokenData} margin={{ top: 4, right: 4, bottom: 0, left: 0 }} maxBarSize={40}>
                  <CartesianGrid vertical={false} />
                  <XAxis
                    dataKey="date"
                    tickLine={false}
                    axisLine={false}
                    tick={{ fontSize: 10 }}
                    tickMargin={6}
                    interval="preserveStartEnd"
                  />
                  <YAxis
                    tickFormatter={(v) => fmtTokens(Number(v))}
                    tickLine={false}
                    axisLine={false}
                    tick={{ fontSize: 10 }}
                    width={44}
                  />
                  <ChartTooltip
                    cursor={false}
                    content={
                      <ChartTooltipContent
                        indicator="line"
                        formatter={(value, name) => (
                          <div className="flex w-full items-center justify-between gap-4">
                            <span>
                              {(dailyTrendConfig as Record<string, { label: string }>)[String(name)]?.label ??
                                String(name)}
                            </span>
                            <span className="font-mono font-semibold tabular-nums">{fmtTokens(Number(value))}</span>
                          </div>
                        )}
                      />
                    }
                  />
                  <Bar dataKey="input" stackId="1" fill="var(--color-input)" radius={[0, 0, 0, 0]} />
                  <Bar dataKey="output" stackId="1" fill="var(--color-output)" radius={[0, 0, 0, 0]} />
                  <Bar dataKey="cacheRead" stackId="1" fill="var(--color-cacheRead)" radius={[4, 4, 0, 0]} />
                </BarChart>
              </ChartContainer>
            )}
          </div>
        </div>
      </Card>

      {/* ── Row 3: 活动流 | 发现 ── */}
      <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
        {/* 活动流 */}
        <Card className="p-4">
          <div className="mb-3 flex items-center justify-between">
            <div className="flex items-center gap-1.5 font-semibold text-xs">
              <ActivityIcon className="size-3.5 text-muted-foreground" />
              {t("dashboard.activityFeed")}
            </div>
            <div className="flex items-center gap-2">
              <span className="text-[11px] text-muted-foreground">
                {tf("dashboard.eventsCount", "{n} 条事件", { n: activity.filter((a) => a.kind !== "usage").length })}
              </span>
              <Link
                href="/function/tasks"
                className="flex items-center gap-0.5 text-[11px] text-muted-foreground hover:text-foreground"
              >
                {tf("dashboard.viewTasks", "查看任务")} <ArrowUpRightIcon className="size-3" />
              </Link>
            </div>
          </div>

          <div className="mb-2.5 flex flex-wrap gap-1.5">
            {(["tool_use", "tool_result", "text", "thinking", "result"] as const).map((kind) => {
              const count = activity.filter((a) => a.kind === kind).length;
              if (count === 0) return null;
              return (
                <span key={kind} className="rounded border bg-muted/20 px-1.5 py-0.5 text-[11px] text-muted-foreground">
                  {kind} <strong className="text-foreground/70">{count}</strong>
                </span>
              );
            })}
          </div>

          <div className="divide-y">
            {recentActivity.length === 0 ? (
              <div className="py-4 text-center text-muted-foreground text-xs">
                {tf("dashboard.noActivity", "暂无活动记录")}
              </div>
            ) : (
              recentActivity.map((a) => (
                <div key={a.seq} className="flex gap-2.5 py-2">
                  <span
                    className={cn(
                      "shrink-0 self-start rounded border px-1.5 py-0.5 font-mono text-[11px]",
                      workerBg(a.worker),
                    )}
                  >
                    {a.worker}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="font-medium text-[11px]">{kindLabel(a)}</div>
                    <div className="mt-0.5 truncate text-[11px] text-muted-foreground">{a.summary}</div>
                  </div>
                  <div className="shrink-0 text-right">
                    <Badge variant="outline" className="px-1.5 py-0 text-[11px] text-muted-foreground">
                      {a.kind}
                    </Badge>
                    <div className="mt-0.5 text-[11px] text-muted-foreground tabular-nums">{fmtRel(t, a.ts)}</div>
                  </div>
                </div>
              ))
            )}
          </div>
        </Card>

        {/* 发现 */}
        <Card className="p-4">
          <div className="mb-3 flex items-center justify-between">
            <div className="flex items-center gap-1.5 font-semibold text-xs">
              <BugIcon className="size-3.5 text-muted-foreground" />
              {t("dashboard.findingsFeed")}
            </div>
            <Link
              href="/function/findings"
              className="flex items-center gap-0.5 text-[11px] text-muted-foreground hover:text-foreground"
            >
              {t("dashboard.viewAll")} <ArrowUpRightIcon className="size-3" />
            </Link>
          </div>

          <div className="divide-y">
            {recentFindings.length === 0 ? (
              <div className="py-4 text-center text-muted-foreground text-xs">
                {tf("dashboard.noFindings", "暂无发现")}
              </div>
            ) : (
              recentFindings.map((f) => (
                <div key={f.id} className="flex items-start gap-2 py-2">
                  <StatusBadge
                    domain="severity"
                    value={f.severity}
                    className="mt-0.5 shrink-0 px-1.5 py-0 text-[11px]"
                  />
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-semibold text-[11px]">{f.vulnclass}</span>
                      {f.task_description && (
                        <span className="truncate text-[11px] text-muted-foreground">{f.task_description}</span>
                      )}
                    </div>
                    <div className="mt-0.5 line-clamp-2 text-[11px] text-muted-foreground leading-snug">
                      {f.summary}
                    </div>
                  </div>
                  <span className="shrink-0 text-[11px] text-muted-foreground tabular-nums">{fmtRel(t, f.ts)}</span>
                </div>
              ))
            )}
          </div>
        </Card>
      </div>

      {/* ── Row 4: 任务表格 ── */}
      <Card className="overflow-hidden p-0">
        <div className="flex items-center justify-between border-b px-4 py-3">
          <div className="flex items-center gap-1.5 font-semibold text-xs">
            <ClockIcon className="size-3.5 text-muted-foreground" />
            {t("tasks.title")}
          </div>
          <div className="flex items-center gap-2">
            <span className="text-[11px] text-muted-foreground">
              {tf("dashboard.tasksCount", "{n} 个任务", { n: tasks.length })}
            </span>
            <Link
              href="/function/tasks"
              className="flex items-center gap-0.5 text-[11px] text-muted-foreground hover:text-foreground"
            >
              {t("dashboard.viewAll")} <ArrowUpRightIcon className="size-3" />
            </Link>
          </div>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-xs">
            <thead>
              <tr className="border-b">
                {[
                  t("tasks.title"),
                  t("tasks.table.status"),
                  t("dashboard.engineCol"),
                  t("tasks.table.goalProgress"),
                  t("dashboard.inFlightCol"),
                  t("dashboard.lastActivityCol"),
                ].map((h) => (
                  <th
                    key={h}
                    className="px-4 py-2 text-left font-semibold text-[11px] text-muted-foreground uppercase tracking-widest first:pl-4"
                  >
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {sortedTasks.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-6 text-center text-muted-foreground text-xs">
                    {tf("dashboard.noTasks", "暂无任务")}
                  </td>
                </tr>
              ) : (
                sortedTasks.map((task) => {
                  const goalsPct = task.goals_total
                    ? Math.round(((task.goals_met ?? 0) / task.goals_total) * 100)
                    : null;
                  return (
                    <tr key={task.id} className="border-b transition-colors last:border-0 hover:bg-muted/30">
                      <td className="max-w-xs px-4 py-3">
                        <Link href={`/function/tasks/detail?id=${task.id}`} className="group flex flex-col">
                          <span className="truncate font-medium group-hover:underline">{task.description}</span>
                          <span className="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">{task.id}</span>
                        </Link>
                      </td>
                      <td className="px-4 py-3">
                        <StatusBadge domain="task" value={task.status} dot className="px-1.5 py-0 text-[11px]" />
                      </td>
                      <td className="px-4 py-3">
                        <StatusBadge
                          domain="engine"
                          value={task.engine_mode ?? "idle"}
                          className="px-1.5 py-0 text-[11px]"
                        />
                      </td>
                      <td className="px-4 py-3">
                        {goalsPct !== null ? (
                          <div className="flex items-center gap-2">
                            <Progress value={goalsPct} className="h-1 w-14" />
                            <span className="text-muted-foreground tabular-nums">
                              {task.goals_met ?? 0}/{task.goals_total}
                            </span>
                          </div>
                        ) : (
                          <span className="text-muted-foreground">—</span>
                        )}
                      </td>
                      <td className="px-4 py-3 tabular-nums">
                        {(task.in_flight ?? 0) > 0 ? (
                          <span className="font-semibold">{task.in_flight}</span>
                        ) : (
                          <span className="text-muted-foreground">—</span>
                        )}
                      </td>
                      <td className="px-4 py-3 text-muted-foreground tabular-nums">
                        {fmtRel(t, task.last_activity_unix ?? task.created_unix)}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </Card>

      {/* ── Row 5: 资产分布 | 流量状态码 | 拦截 & 待审批 ── */}
      <div className="grid grid-cols-1 gap-3 lg:grid-cols-3">
        {/* 资产分布 */}
        <Card className="p-4">
          <SectionTitle icon={NetworkIcon} sub={tf("dashboard.byType", "按类型")}>
            {tf("dashboard.assetDist", "资产分布")}
          </SectionTitle>

          {assetByType.length === 0 ? (
            <div className="py-6 text-center text-muted-foreground text-xs">
              {tf("dashboard.noAssets", "暂无资产数据")}
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              {assetByType.map(([type, count]) => (
                <div key={type} className="flex items-center gap-2 text-xs">
                  <span className="w-8 shrink-0 text-right text-[11px] text-muted-foreground">
                    {assetTypeLabel(t, type)}
                  </span>
                  <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-muted">
                    <div
                      className={cn("h-full rounded-full", ASSET_COLORS[type] ?? "bg-muted-foreground")}
                      style={{ width: `${(count / assetMax) * 100}%` }}
                    />
                  </div>
                  <span className="w-4 text-right tabular-nums">{count}</span>
                </div>
              ))}
            </div>
          )}

          <div className="mt-3 border-t pt-3 text-[11px] text-muted-foreground">
            {tf("dashboard.totalNodes", "共 {n} 节点", { n: totalAssets })}
          </div>
        </Card>

        {/* 流量状态码 */}
        <Card className="p-4">
          <SectionTitle icon={ActivityIcon} sub={tf("dashboard.requestsCount", "{n} 次请求", { n: traffic.length })}>
            {tf("dashboard.trafficCodes", "流量状态码")}
          </SectionTitle>

          {/* bar chart */}
          {trafficByCodes.length === 0 ? (
            <div className="py-6 text-center text-muted-foreground text-xs">
              {tf("dashboard.noTraffic", "暂无流量数据")}
            </div>
          ) : (
            <>
              <div className="mb-3 flex items-end gap-2" style={{ height: 52 }}>
                {trafficByCodes.map(({ code, n }) => (
                  <div key={code} className="flex flex-1 flex-col items-center gap-1">
                    <span className="text-[11px] text-muted-foreground tabular-nums">{n}</span>
                    <div
                      className={cn("min-h-1 w-full rounded-sm", statusBg(code), "opacity-80")}
                      style={{ height: Math.max(4, (n / trafficMax) * 36) }}
                    />
                    <span className={cn("font-mono text-[11px]", statusColor(code))}>{code}</span>
                  </div>
                ))}
              </div>

              <div className="border-t pt-2.5">
                <div className="mb-1.5 text-[11px] text-muted-foreground">
                  {tf("dashboard.recentRequests", "最近请求")}
                </div>
                <div className="flex flex-col gap-1.5">
                  {recentTraffic.map((e) => (
                    <div key={e.id} className="flex items-center gap-1.5 text-[11px]">
                      <span
                        className={cn(
                          "shrink-0 rounded border px-1 py-0 font-mono text-[11px]",
                          e.method === "GET"
                            ? "border-success/30 bg-success/10 text-success"
                            : "border-info/30 bg-info/10 text-info",
                        )}
                      >
                        {e.method}
                      </span>
                      <span className="min-w-0 flex-1 truncate text-muted-foreground">
                        {e.host}
                        {e.url.replace(/^https?:\/\/[^/]+/, "").substring(0, 30)}
                      </span>
                      <span className={cn("shrink-0 font-mono text-[11px]", statusColor(e.status))}>{e.status}</span>
                    </div>
                  ))}
                </div>
              </div>
            </>
          )}
        </Card>

        {/* 系统状态 & 待审批 */}
        <Card className="p-4">
          <SectionTitle icon={ShieldCheckIcon}>{tf("dashboard.systemStatus", "系统状态")}</SectionTitle>

          <div className="flex flex-col gap-2">
            <div className="flex items-center justify-between rounded-lg border bg-muted/20 px-3 py-2">
              <div className="text-[11px] text-muted-foreground">{tf("dashboard.llmConfig", "LLM 配置")}</div>
              <Badge
                variant="outline"
                className={cn(
                  "text-[11px]",
                  stats?.llm_configured
                    ? "border-success/30 bg-success/10 text-success"
                    : "border-destructive/30 bg-destructive/10 text-destructive",
                )}
              >
                {stats?.llm_configured ? tf("dashboard.configured", "已配置") : tf("dashboard.notConfigured", "未配置")}
              </Badge>
            </div>

            <div className="flex items-center justify-between rounded-lg border bg-muted/20 px-3 py-2">
              <div className="text-[11px] text-muted-foreground">{tf("dashboard.trafficCapture", "流量捕获")}</div>
              <Badge
                variant="outline"
                className={cn(
                  "text-[11px]",
                  settings?.traffic_capture ? "border-primary/30 bg-primary/10 text-primary" : "text-muted-foreground",
                )}
              >
                {settings?.traffic_capture ? t("common.on") : t("common.off")}
              </Badge>
            </div>

            {activeProfile && (
              <div className="flex items-center justify-between rounded-lg border bg-muted/20 px-3 py-2">
                <div className="text-[11px] text-muted-foreground">{tf("dashboard.activeModel", "激活模型")}</div>
                <span className="font-mono text-[11px]">{activeProfile.model}</span>
              </div>
            )}
          </div>

          {/* pending approvals */}
          {pendingCount > 0 && (
            <div className="mt-3">
              <div className="mb-1.5 font-medium text-[11px] text-warning">
                {tf("dashboard.pendingApprovals", "待审批 ({n})", { n: pendingCount })}
              </div>
              <div className="flex flex-col gap-1.5">
                {pending.slice(0, 3).map((p) => (
                  <Link
                    key={p.id}
                    href="/system/intercept/approvals"
                    className="flex items-center justify-between rounded-lg border border-warning/20 bg-warning/5 px-2.5 py-2 hover:bg-warning/10"
                  >
                    <div className="min-w-0">
                      <div className="font-medium text-[11px]">{p.tool_name}</div>
                      <div className="text-[11px] text-muted-foreground">{p.agent_name}</div>
                    </div>
                    <ArrowUpRightIcon className="size-3 shrink-0 text-warning" />
                  </Link>
                ))}
                {pendingCount > 3 && (
                  <Link
                    href="/system/intercept/approvals"
                    className="text-center text-[11px] text-muted-foreground hover:text-foreground"
                  >
                    {tf("dashboard.morePending", "还有 {n} 条…", { n: pendingCount - 3 })}
                  </Link>
                )}
              </div>
            </div>
          )}

          {pendingCount === 0 && (
            <div className="mt-3 rounded-lg border bg-muted/10 px-3 py-3 text-center text-[11px] text-muted-foreground">
              <ShieldCheckIcon className="mx-auto mb-1 size-4 text-success/50" />
              {tf("dashboard.noPending", "无待审批拦截")}
            </div>
          )}
        </Card>
      </div>
    </div>
  );
}
