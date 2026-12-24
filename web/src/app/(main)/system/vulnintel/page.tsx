"use client";

import * as React from "react";

import {
  ActivityIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  DatabaseIcon,
  FolderGitIcon,
  Loader2Icon,
  PlugZapIcon,
  RefreshCwIcon,
  SaveIcon,
  SearchIcon,
  ShieldAlertIcon,
  SquareIcon,
  StarIcon,
  TriangleAlertIcon,
} from "lucide-react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
  Tooltip as RTooltip,
  Scatter,
  ScatterChart,
  XAxis,
  YAxis,
  ZAxis,
} from "recharts";
import { toast } from "sonner";

import { SaveButton, useSaveAction } from "@/components/forms/save-button";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { type ChartConfig, ChartContainer, ChartTooltip, ChartTooltipContent } from "@/components/ui/chart";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { api } from "@/lib/api";
import { useT } from "@/lib/i18n/i18n-provider";
import type { ReconStatus, VulnIntelDetailResp, VulnIntelHit, VulnIntelOverview, VulnIntelStatus } from "@/lib/types";

const SOURCE_LABEL: Record<string, string> = {
  nvd: "NVD(CVE 全量/增量)",
  kev: "CISA KEV(在野利用)",
  poc: "GitHub PoC 聚合",
  epss: "FIRST EPSS(利用概率评分)",
  ghsa: "GitHub Advisory(版本区间补充)",
  nvd_fastlane: "NVD 快通道(近期高危)",
};

const SEV_ORDER = ["CRITICAL", "HIGH", "MEDIUM", "LOW", "UNKNOWN", "NONE"];

const SEV_COLOR: Record<string, string> = {
  CRITICAL: "var(--destructive)",
  HIGH: "var(--warning)",
  MEDIUM: "var(--info)",
  LOW: "var(--chart-2)",
  UNKNOWN: "var(--muted-foreground)",
  NONE: "var(--muted-foreground)",
};

const SEV_TEXT: Record<string, string> = {
  CRITICAL: "text-destructive",
  HIGH: "text-warning",
  MEDIUM: "text-info",
  LOW: "text-muted-foreground",
  UNKNOWN: "text-muted-foreground",
  NONE: "text-muted-foreground",
};

const EPSS_LABEL: Record<string, string> = {
  none: "未评分",
  "0-0.1": "0–0.1",
  "0.1-0.5": "0.1–0.5",
  "0.5-0.9": "0.5–0.9",
  "0.9-1": "0.9–1",
};

type ProbeRow = {
  source: string;
  target: string;
  ok: boolean;
  status: number;
  latency_ms: number;
  error?: string;
  hint?: string;
};

function fmtTime(v?: string): string {
  if (!v) return "—";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return v;
  return d.toLocaleString();
}

function fmtNum(n?: number): string {
  return (n ?? 0).toLocaleString();
}

function shortSHA(s?: string): string {
  if (!s) return "—";
  return s.length > 8 ? s.slice(0, 8) : s;
}

function SeverityBadge({ severity }: { severity: string }) {
  const s = (severity || "UNKNOWN").toUpperCase();
  return (
    <span
      className={`font-mono font-semibold text-[10px] uppercase tracking-wider ${SEV_TEXT[s] ?? "text-muted-foreground"}`}
    >
      {s}
    </span>
  );
}

// ── 详情抽屉：单条 CVE 的完整信息 + 现成 PoC 链接 ────────────────────────────
function VulnDetailSheet({ cve, onOpenChange }: { cve: string; onOpenChange: (open: boolean) => void }) {
  const [data, setData] = React.useState<VulnIntelDetailResp | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    if (!cve) {
      setData(null);
      return;
    }
    setLoading(true);
    setError("");
    api
      .vulnintelVulnDetail(cve)
      .then(setData)
      .catch((e) => setError(String(e)))
      .finally(() => setLoading(false));
  }, [cve]);

  const v = data?.vuln;
  return (
    <Sheet open={!!cve} onOpenChange={onOpenChange}>
      <SheetContent side="right" className="w-full overflow-y-auto sm:max-w-2xl">
        <SheetHeader>
          <SheetTitle className="font-mono text-base">{cve}</SheetTitle>
          <SheetDescription>{v?.title || (loading ? "加载中…" : "")}</SheetDescription>
        </SheetHeader>
        <div className="space-y-4 px-4 pb-8 text-sm">
          {error && <p className="text-destructive text-xs">{error}</p>}
          {v && (
            <>
              <div className="flex flex-wrap items-center gap-2">
                <SeverityBadge severity={v.severity} />
                {v.kev && <Badge variant="destructive">KEV 在野利用</Badge>}
                {v.source && <Badge variant="secondary">{v.source.toUpperCase()}</Badge>}
                {v.cvss_score != null && (
                  <span className="text-xs">
                    CVSS <span className="font-mono font-semibold tabular-nums">{v.cvss_score.toFixed(1)}</span>
                  </span>
                )}
                {v.epss != null && (
                  <span className="text-xs">
                    EPSS <span className="font-mono font-semibold tabular-nums">{(v.epss * 100).toFixed(1)}%</span>
                  </span>
                )}
                {v.published && <span className="text-muted-foreground text-xs">发布 {fmtTime(v.published)}</span>}
              </div>
              {v.cwes && v.cwes.length > 0 && (
                <div className="flex flex-wrap gap-1">
                  {v.cwes.map((c) => (
                    <Badge key={c} variant="outline" className="font-mono text-[10px]">
                      {c}
                    </Badge>
                  ))}
                </div>
              )}
              <p className="text-muted-foreground leading-relaxed">{v.description}</p>
              {data?.products && data.products.length > 0 && (
                <div>
                  <p className="mb-1 font-medium text-xs">受影响产品（CPE 索引）</p>
                  <div className="flex flex-wrap gap-1">
                    {data.products.slice(0, 20).map((p) => (
                      <Badge key={p} variant="secondary" className="font-mono text-[10px]">
                        {p}
                      </Badge>
                    ))}
                  </div>
                </div>
              )}
              {v.version_ranges && v.version_ranges.length > 0 && (
                <div>
                  <p className="mb-1 font-medium text-xs">版本区间</p>
                  <div className="overflow-x-auto rounded-md border">
                    <table className="w-full text-xs">
                      <thead>
                        <tr className="border-b text-left text-muted-foreground">
                          <th className="px-2 py-1.5 font-medium">产品</th>
                          <th className="px-2 py-1.5 font-medium">区间</th>
                          <th className="px-2 py-1.5 font-medium">来源</th>
                        </tr>
                      </thead>
                      <tbody>
                        {v.version_ranges.map((r, i) => (
                          <tr key={i} className="border-b last:border-0">
                            <td className="px-2 py-1.5 font-mono">
                              {r.vendor}/{r.product}
                            </td>
                            <td className="px-2 py-1.5 font-mono text-[11px]">
                              {[
                                r.start_including && `>= ${r.start_including}`,
                                r.start_excluding && `> ${r.start_excluding}`,
                                r.end_including && `<= ${r.end_including}`,
                                r.end_excluding && `< ${r.end_excluding}`,
                              ]
                                .filter(Boolean)
                                .join(" ") || "—"}
                            </td>
                            <td className="px-2 py-1.5 font-mono">{r.source || "nvd"}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </div>
              )}
              {v.references && v.references.length > 0 && (
                <div>
                  <p className="mb-1 font-medium text-xs">参考链接</p>
                  <ul className="space-y-1 text-xs">
                    {v.references.slice(0, 15).map((u) => (
                      <li key={u} className="truncate">
                        <a
                          href={u}
                          target="_blank"
                          rel="noreferrer"
                          className="underline decoration-border hover:decoration-foreground"
                        >
                          {u}
                        </a>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
              {data?.pocs && data.pocs.length > 0 && (
                <div>
                  <p className="mb-1 font-medium text-xs">现成 PoC / 利用</p>
                  <ul className="space-y-1 text-xs">
                    {data.pocs.slice(0, 10).map((p) => (
                      <li key={p.url} className="flex items-center justify-between gap-2">
                        <a
                          href={p.url}
                          target="_blank"
                          rel="noreferrer"
                          className="truncate underline decoration-border hover:decoration-foreground"
                        >
                          {p.title || p.url}
                        </a>
                        <span className="inline-flex shrink-0 items-center gap-0.5 font-mono text-muted-foreground">
                          {p.source}
                          <StarIcon className="size-3" aria-hidden="true" />
                          {p.stars}
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </>
          )}
          {loading && !v && (
            <div className="flex items-center gap-2 text-muted-foreground text-xs">
              <Loader2Icon className="size-4 animate-spin" /> 加载详情…
            </div>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}

// ── 概览页签：KPI + 图表 + 高危列表 + CVE 检索 ─────────────────────────────
function OverviewTab({ t }: { t: (k: string) => string }) {
  const [overview, setOverview] = React.useState<VulnIntelOverview | null>(null);
  const [recon, setRecon] = React.useState<ReconStatus | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");

  const [cveDetail, setCveDetail] = React.useState("");
  const [qInput, setQInput] = React.useState("");
  const [q, setQ] = React.useState("");
  const [severity, setSeverity] = React.useState("");
  const [kevOnly, setKevOnly] = React.useState(false);
  const [days, setDays] = React.useState(0);
  const [page, setPage] = React.useState(1);
  const [list, setList] = React.useState<{ items: VulnIntelHit[]; total: number; page: number; limit: number } | null>(
    null,
  );
  const [listLoading, setListLoading] = React.useState(false);
  const [listError, setListError] = React.useState("");

  const load = React.useCallback(() => {
    setLoading(true);
    Promise.all([
      api.vulnintelOverview().then(setOverview),
      api
        .reconStatus()
        .then(setRecon)
        .catch(() => setRecon(null)),
    ])
      .catch((e) => setError(String(e)))
      .finally(() => setLoading(false));
  }, []);
  React.useEffect(load, [load]);

  React.useEffect(() => {
    const timer = setTimeout(() => {
      setQ(qInput.trim());
      setPage(1);
    }, 300);
    return () => clearTimeout(timer);
  }, [qInput]);

  React.useEffect(() => {
    setListLoading(true);
    setListError("");
    api
      .vulnintelVulns({
        q: q || undefined,
        severity: severity || undefined,
        kev: kevOnly ? "1" : undefined,
        days: days || undefined,
        page,
        limit: 15,
      })
      .then(setList)
      .catch((e) => setListError(String(e)))
      .finally(() => setListLoading(false));
  }, [q, severity, kevOnly, days, page]);

  const trendData = React.useMemo(() => {
    const map = new Map<string, Record<string, number | string>>();
    for (const r of overview?.trend ?? []) {
      let row = map.get(r.date);
      if (!row) {
        row = { date: r.date };
        for (const s of SEV_ORDER) row[s] = 0;
        map.set(r.date, row);
      }
      row[r.severity] = Number(row[r.severity] ?? 0) + r.count;
    }
    return Array.from(map.values()).sort((a, b) => String(a.date).localeCompare(String(b.date)));
  }, [overview]);

  const severityData = React.useMemo(() => {
    const map = new Map((overview?.severity ?? []).map((s) => [s.severity.toUpperCase(), s.count]));
    return SEV_ORDER.filter((s) => (map.get(s) ?? 0) > 0).map((s) => ({ severity: s, count: map.get(s) ?? 0 }));
  }, [overview]);

  const severityConfig: ChartConfig = React.useMemo(() => {
    const cfg: ChartConfig = {};
    for (const s of SEV_ORDER) cfg[s] = { label: s, color: SEV_COLOR[s] };
    return cfg;
  }, []);

  const trendConfig: ChartConfig = React.useMemo(() => {
    const cfg: ChartConfig = {};
    for (const s of ["CRITICAL", "HIGH", "MEDIUM", "LOW", "UNKNOWN", "NONE"]) {
      cfg[s] = { label: s, color: SEV_COLOR[s] };
    }
    return cfg;
  }, []);

  const epssData = React.useMemo(
    () => (overview?.epss_buckets ?? []).map((b) => ({ name: EPSS_LABEL[b.bucket] ?? b.bucket, count: b.count })),
    [overview],
  );

  const scatterKev = React.useMemo(() => (overview?.scatter ?? []).filter((p) => p.kev), [overview]);
  const scatterOther = React.useMemo(() => (overview?.scatter ?? []).filter((p) => !p.kev), [overview]);

  const epssScored = React.useMemo(
    () => (overview?.epss_buckets ?? []).filter((b) => b.bucket !== "none").reduce((a, b) => a + b.count, 0),
    [overview],
  );
  const epssPct = overview && overview.total > 0 ? (epssScored * 100) / overview.total : 0;
  const rangePct = overview && overview.total > 0 ? (overview.with_range * 100) / overview.total : 0;

  const totalPages = list ? Math.max(1, Math.ceil(list.total / list.limit)) : 1;

  const ScatterTip = ({
    active,
    payload,
  }: {
    active?: boolean;
    payload?: Array<{ payload?: { cve_id: string; cvss?: number; epss?: number; kev: boolean } }>;
  }) => {
    if (!active || !payload || payload.length === 0 || !payload[0].payload) return null;
    const p = payload[0].payload;
    return (
      <div className="rounded-lg border bg-background px-2 py-1 text-xs shadow-sm">
        <div className="font-mono font-semibold">{p.cve_id}</div>
        <div className="text-muted-foreground">
          CVSS {p.cvss?.toFixed(1) ?? "—"} · EPSS {p.epss != null ? `${(p.epss * 100).toFixed(1)}%` : "—"}
          {p.kev ? " · KEV" : ""}
        </div>
      </div>
    );
  };

  return (
    <div className="flex flex-col gap-4">
      {error && <p className="text-destructive text-sm">{error}</p>}

      {/* KPI 卡片 */}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Card>
          <CardHeader className="pb-1">
            <CardTitle className="flex items-center gap-2 font-medium text-muted-foreground text-xs">
              <DatabaseIcon className="size-4" /> {t("vi.cveRecords")}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <p className="font-mono font-semibold text-2xl tabular-nums">{fmtNum(overview?.total)}</p>
            <p className="text-muted-foreground text-xs">近 30 天 +{fmtNum(overview?.recent30)}</p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardTitle className="font-medium text-muted-foreground text-xs">{t("vi.kev")}</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="font-mono font-semibold text-2xl text-destructive tabular-nums">{fmtNum(overview?.kev)}</p>
            <p className="text-muted-foreground text-xs">CISA 已知在野利用</p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardTitle className="font-medium text-muted-foreground text-xs">近 7 天新增</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="font-mono font-semibold text-2xl tabular-nums">{fmtNum(overview?.recent7)}</p>
            <p className="text-muted-foreground text-xs">其中 CRITICAL {fmtNum(overview?.critical)}</p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardTitle className="font-medium text-muted-foreground text-xs">{t("vi.epssScored")}</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="font-mono font-semibold text-2xl tabular-nums">{fmtNum(epssScored)}</p>
            <p className="text-muted-foreground text-xs">覆盖率 {epssPct.toFixed(1)}%</p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardTitle className="font-medium text-muted-foreground text-xs">版本区间覆盖</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="font-mono font-semibold text-2xl tabular-nums">{rangePct.toFixed(1)}%</p>
            <p className="text-muted-foreground text-xs">{fmtNum(overview?.with_range)} 条可判版本</p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardTitle className="font-medium text-muted-foreground text-xs">{t("vi.pocRepo")}</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="font-mono font-semibold text-2xl tabular-nums">{fmtNum(overview?.pocs)}</p>
            <p className="text-muted-foreground text-xs">覆盖 {fmtNum(overview?.cves_with_poc)} 条 CVE</p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardTitle className="font-medium text-muted-foreground text-xs">指纹 / POC 模板</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="font-mono font-semibold text-2xl tabular-nums">
              {recon?.engine.loaded ? `${fmtNum(recon.engine.fingers)} / ${fmtNum(recon.engine.pocs)}` : "—"}
            </p>
            <p className="text-muted-foreground text-xs">
              {recon?.engine.loaded
                ? `知识 ${fmtNum(recon.engine.entries)} · ${shortSHA(recon.sync.commit)}`
                : recon?.engine.error || "模板未同步"}
            </p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardTitle className="font-medium text-muted-foreground text-xs">GHSA 补充</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="font-mono font-semibold text-2xl tabular-nums">{fmtNum(overview?.ghsa)}</p>
            <p className="text-muted-foreground text-xs">补版本区间 / CWE</p>
          </CardContent>
        </Card>
      </div>

      {/* 趋势 + 严重度 + 风险象限 */}
      <div className="grid grid-cols-1 gap-3 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader className="pb-2">
            <CardTitle className="font-medium text-sm">近 30 天新增漏洞（按严重度堆叠）</CardTitle>
          </CardHeader>
          <CardContent>
            {loading ? (
              <div className="flex h-[220px] items-center justify-center text-muted-foreground text-xs">
                <Loader2Icon className="mr-1 size-4 animate-spin" /> 加载中…
              </div>
            ) : trendData.length === 0 ? (
              <div className="flex h-[220px] items-center justify-center text-muted-foreground text-xs">
                暂无趋势数据
              </div>
            ) : (
              <ChartContainer config={trendConfig} className="h-[220px] w-full">
                <BarChart data={trendData} margin={{ top: 4, right: 4, bottom: 0, left: 0 }} maxBarSize={40}>
                  <CartesianGrid vertical={false} />
                  <XAxis
                    dataKey="date"
                    tickLine={false}
                    axisLine={false}
                    tick={{ fontSize: 10 }}
                    tickMargin={6}
                    tickFormatter={(v) => String(v).slice(5)}
                    interval="preserveStartEnd"
                  />
                  <YAxis tickLine={false} axisLine={false} tick={{ fontSize: 10 }} width={40} />
                  <ChartTooltip cursor={false} content={<ChartTooltipContent indicator="line" />} />
                  {["CRITICAL", "HIGH", "MEDIUM", "LOW", "UNKNOWN"].map((s) => (
                    <Bar key={s} dataKey={s} stackId="1" fill={`var(--color-${s})`} radius={[0, 0, 0, 0]} />
                  ))}
                </BarChart>
              </ChartContainer>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="font-medium text-sm">严重度分布</CardTitle>
          </CardHeader>
          <CardContent>
            {severityData.length === 0 ? (
              <div className="flex h-[220px] items-center justify-center text-muted-foreground text-xs">暂无数据</div>
            ) : (
              <div className="flex items-center gap-3">
                <ChartContainer config={severityConfig} className="h-[190px] w-[190px] shrink-0">
                  <PieChart>
                    <ChartTooltip
                      content={
                        <ChartTooltipContent
                          hideLabel
                          formatter={(value, name) => (
                            <div className="flex w-full items-center justify-between gap-4">
                              <span>{String(name)}</span>
                              <span className="font-mono font-semibold tabular-nums">{fmtNum(Number(value))}</span>
                            </div>
                          )}
                        />
                      }
                    />
                    <Pie
                      data={severityData}
                      dataKey="count"
                      nameKey="severity"
                      innerRadius={48}
                      outerRadius={78}
                      paddingAngle={1}
                      strokeWidth={0}
                    >
                      {severityData.map((entry) => (
                        <Cell key={entry.severity} fill={SEV_COLOR[entry.severity] ?? "var(--chart-3)"} />
                      ))}
                    </Pie>
                  </PieChart>
                </ChartContainer>
                <ul className="flex-1 space-y-1 text-xs">
                  {severityData.map((s) => (
                    <li key={s.severity} className="flex items-center justify-between gap-2">
                      <span className="flex items-center gap-1.5">
                        <span
                          className="inline-block size-2 rounded-sm"
                          style={{ background: SEV_COLOR[s.severity] }}
                        />
                        <span className="font-mono font-semibold text-[10px] tracking-wider">{s.severity}</span>
                      </span>
                      <span className="font-mono tabular-nums">{fmtNum(s.count)}</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </CardContent>
        </Card>
      </div>

      {/* 风险象限 + EPSS 分布 + Top 产品/CWE */}
      <div className="grid grid-cols-1 gap-3 lg:grid-cols-3">
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="font-medium text-sm">CVSS × EPSS 风险象限</CardTitle>
            <CardDescription className="text-xs">近 500 条双评分 CVE；红点=KEV 在野利用</CardDescription>
          </CardHeader>
          <CardContent>
            {overview && overview.scatter.length > 0 ? (
              <ChartContainer
                config={{
                  kev: { label: "KEV", color: "var(--destructive)" },
                  other: { label: "其他", color: "var(--chart-1)" },
                }}
                className="h-[220px] w-full"
              >
                <ScatterChart margin={{ top: 6, right: 8, bottom: 4, left: 0 }}>
                  <CartesianGrid />
                  <XAxis
                    dataKey="cvss"
                    type="number"
                    domain={[0, 10]}
                    tick={{ fontSize: 10 }}
                    tickLine={false}
                    axisLine={false}
                    name="CVSS"
                  />
                  <YAxis
                    dataKey="epss"
                    type="number"
                    domain={[0, 1]}
                    tick={{ fontSize: 10 }}
                    tickLine={false}
                    axisLine={false}
                    width={36}
                    name="EPSS"
                  />
                  <ZAxis range={[14, 14]} />
                  <RTooltip content={<ScatterTip />} />
                  <Scatter name="other" data={scatterOther} fill="var(--chart-1)" fillOpacity={0.45} />
                  <Scatter name="kev" data={scatterKev} fill="var(--destructive)" fillOpacity={0.9} />
                </ScatterChart>
              </ChartContainer>
            ) : (
              <div className="flex h-[220px] items-center justify-center text-muted-foreground text-xs">
                暂无 EPSS 评分数据（开启 EPSS 同步后出现）
              </div>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="font-medium text-sm">EPSS 利用概率分布</CardTitle>
          </CardHeader>
          <CardContent>
            <ChartContainer config={{ count: { label: "CVE", color: "var(--chart-2)" } }} className="h-[220px] w-full">
              <BarChart data={epssData} margin={{ top: 4, right: 4, bottom: 0, left: 0 }} maxBarSize={38}>
                <CartesianGrid vertical={false} />
                <XAxis dataKey="name" tickLine={false} axisLine={false} tick={{ fontSize: 10 }} tickMargin={6} />
                <YAxis tickLine={false} axisLine={false} tick={{ fontSize: 10 }} width={40} />
                <ChartTooltip cursor={false} content={<ChartTooltipContent />} />
                <Bar dataKey="count" fill="var(--color-count)" radius={[4, 4, 0, 0]} />
              </BarChart>
            </ChartContainer>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="font-medium text-sm">Top CWE 弱点</CardTitle>
          </CardHeader>
          <CardContent>
            {overview && overview.top_cwe.length > 0 ? (
              <ChartContainer
                config={{ count: { label: "CVE", color: "var(--chart-3)" } }}
                className="h-[220px] w-full"
              >
                <BarChart
                  data={overview.top_cwe.map((c) => ({ name: c.cwe.replace("CWE-", ""), full: c.cwe, count: c.count }))}
                  layout="vertical"
                  margin={{ top: 0, right: 8, bottom: 0, left: 0 }}
                  maxBarSize={14}
                >
                  <XAxis type="number" hide />
                  <YAxis
                    dataKey="name"
                    type="category"
                    width={42}
                    tick={{ fontSize: 10 }}
                    tickLine={false}
                    axisLine={false}
                  />
                  <ChartTooltip
                    cursor={false}
                    content={
                      <ChartTooltipContent
                        formatter={(value, _name, item) => (
                          <div className="flex w-full items-center justify-between gap-4">
                            <span className="font-mono">
                              {(item?.payload as { full?: string } | undefined)?.full ?? ""}
                            </span>
                            <span className="font-mono font-semibold tabular-nums">{fmtNum(Number(value))}</span>
                          </div>
                        )}
                      />
                    }
                  />
                  <Bar dataKey="count" fill="var(--color-count)" radius={[0, 4, 4, 0]} />
                </BarChart>
              </ChartContainer>
            ) : (
              <div className="flex h-[220px] items-center justify-center text-muted-foreground text-xs">
                暂无 CWE 数据
              </div>
            )}
          </CardContent>
        </Card>
      </div>

      {/* Top 产品 + 最近 KEV */}
      <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="font-medium text-sm">Top 受影响产品</CardTitle>
            <CardDescription className="text-xs">按关联 CVE 数量（CPE 索引）</CardDescription>
          </CardHeader>
          <CardContent>
            {overview && overview.top_products.length > 0 ? (
              <ChartContainer
                config={{ count: { label: "CVE", color: "var(--chart-1)" } }}
                className="h-[300px] w-full"
              >
                <BarChart
                  data={overview.top_products.map((p) => ({
                    name: p.vendor ? `${p.vendor}/${p.product}` : p.product,
                    count: p.count,
                  }))}
                  layout="vertical"
                  margin={{ top: 0, right: 12, bottom: 0, left: 0 }}
                  maxBarSize={12}
                >
                  <XAxis type="number" hide />
                  <YAxis
                    dataKey="name"
                    type="category"
                    width={130}
                    tick={{ fontSize: 10 }}
                    tickLine={false}
                    axisLine={false}
                  />
                  <ChartTooltip cursor={false} content={<ChartTooltipContent />} />
                  <Bar dataKey="count" fill="var(--color-count)" radius={[0, 4, 4, 0]} />
                </BarChart>
              </ChartContainer>
            ) : (
              <div className="flex h-[300px] items-center justify-center text-muted-foreground text-xs">
                暂无产品数据
              </div>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="font-medium text-sm">最近进入 KEV 的在野利用漏洞</CardTitle>
          </CardHeader>
          <CardContent>
            <div className="overflow-x-auto">
              <table className="w-full text-xs">
                <thead>
                  <tr className="border-b text-left text-muted-foreground">
                    <th className="py-1.5 pr-2 font-medium">CVE</th>
                    <th className="py-1.5 pr-2 font-medium">严重度</th>
                    <th className="py-1.5 pr-2 font-medium">CVSS</th>
                    <th className="py-1.5 pr-2 font-medium">EPSS</th>
                    <th className="py-1.5 pr-2 font-medium">标题</th>
                    <th className="py-1.5 font-medium">KEV 收录</th>
                  </tr>
                </thead>
                <tbody>
                  {(overview?.recent_kev ?? []).map((k) => (
                    <tr
                      key={k.cve_id}
                      className="cursor-pointer border-b last:border-0 hover:bg-muted/40"
                      onClick={() => setCveDetail(k.cve_id)}
                    >
                      <td className="py-1.5 pr-2 font-mono">{k.cve_id}</td>
                      <td className="py-1.5 pr-2">
                        <SeverityBadge severity={k.severity} />
                      </td>
                      <td className="py-1.5 pr-2 font-mono tabular-nums">{k.cvss_score?.toFixed(1) ?? "—"}</td>
                      <td className="py-1.5 pr-2 font-mono tabular-nums">
                        {k.epss != null ? `${(k.epss * 100).toFixed(1)}%` : "—"}
                      </td>
                      <td className="max-w-[220px] truncate py-1.5 pr-2 text-muted-foreground">{k.title}</td>
                      <td className="py-1.5 font-mono text-[11px]">{k.kev_date_added || "—"}</td>
                    </tr>
                  ))}
                  {(overview?.recent_kev ?? []).length === 0 && (
                    <tr>
                      <td colSpan={6} className="py-3 text-muted-foreground">
                        暂无 KEV 数据（同步 KEV 源后出现）
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </CardContent>
        </Card>
      </div>

      {/* CVE 检索列表 */}
      <Card>
        <CardHeader className="pb-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <CardTitle className="font-medium text-sm">CVE 检索</CardTitle>
            <div className="flex flex-wrap items-center gap-2">
              <div className="relative">
                <SearchIcon className="absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-muted-foreground" />
                <Input
                  className="h-7 w-44 pl-7 text-xs"
                  placeholder="搜索 CVE 编号 / 标题"
                  value={qInput}
                  onChange={(e) => setQInput(e.target.value)}
                />
              </div>
              <select
                className="h-7 rounded-md border bg-background px-2 text-xs"
                value={severity}
                onChange={(e) => {
                  setSeverity(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">全部严重度</option>
                <option value="CRITICAL">CRITICAL</option>
                <option value="HIGH">HIGH</option>
                <option value="MEDIUM">MEDIUM</option>
                <option value="LOW">LOW</option>
                <option value="UNKNOWN">UNKNOWN</option>
              </select>
              <select
                className="h-7 rounded-md border bg-background px-2 text-xs"
                value={days}
                onChange={(e) => {
                  setDays(Number(e.target.value));
                  setPage(1);
                }}
              >
                <option value={0}>全部时间</option>
                <option value={7}>近 7 天</option>
                <option value={30}>近 30 天</option>
                <option value={90}>近 90 天</option>
              </select>
              <label className="flex items-center gap-1.5 text-xs">
                <Checkbox
                  checked={kevOnly}
                  onCheckedChange={(v) => {
                    setKevOnly(v === true);
                    setPage(1);
                  }}
                />
                仅 KEV
              </label>
              <Button variant="outline" size="sm" onClick={load} loading={loading} loadingLabel="刷新">
                <RefreshCwIcon className="size-3.5" />
                刷新
              </Button>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {listError && <p className="text-destructive text-xs">{listError}</p>}
          <div className="overflow-x-auto">
            <table className="w-full text-xs">
              <thead>
                <tr className="border-b text-left text-muted-foreground">
                  <th className="py-1.5 pr-2 font-medium">CVE</th>
                  <th className="py-1.5 pr-2 font-medium">严重度</th>
                  <th className="py-1.5 pr-2 font-medium">CVSS</th>
                  <th className="py-1.5 pr-2 font-medium">EPSS</th>
                  <th className="py-1.5 pr-2 font-medium">KEV</th>
                  <th className="py-1.5 pr-2 font-medium">发布时间</th>
                  <th className="py-1.5 font-medium">标题</th>
                </tr>
              </thead>
              <tbody>
                {(list?.items ?? []).map((it) => (
                  <tr
                    key={it.cve_id}
                    className="cursor-pointer border-b last:border-0 hover:bg-muted/40"
                    onClick={() => setCveDetail(it.cve_id)}
                  >
                    <td className="py-1.5 pr-2 font-mono">{it.cve_id}</td>
                    <td className="py-1.5 pr-2">
                      <SeverityBadge severity={it.severity} />
                    </td>
                    <td className="py-1.5 pr-2 font-mono tabular-nums">{it.cvss_score?.toFixed(1) ?? "—"}</td>
                    <td className="py-1.5 pr-2 font-mono tabular-nums">
                      {it.epss != null ? `${(it.epss * 100).toFixed(1)}%` : "—"}
                    </td>
                    <td className="py-1.5 pr-2">{it.kev ? <Badge variant="destructive">KEV</Badge> : "—"}</td>
                    <td className="py-1.5 pr-2 font-mono text-[11px]">
                      {it.published ? it.published.slice(0, 10) : "—"}
                    </td>
                    <td className="max-w-[320px] truncate py-1.5 text-muted-foreground">{it.title}</td>
                  </tr>
                ))}
                {!listLoading && (list?.items ?? []).length === 0 && (
                  <tr>
                    <td colSpan={7} className="py-4 text-center text-muted-foreground">
                      没有匹配的 CVE
                    </td>
                  </tr>
                )}
                {listLoading && (
                  <tr>
                    <td colSpan={7} className="py-4 text-center text-muted-foreground">
                      <Loader2Icon className="mr-1 inline size-3.5 animate-spin" /> 查询中…
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
          <div className="mt-2 flex items-center justify-between text-muted-foreground text-xs">
            <span>共 {fmtNum(list?.total)} 条</span>
            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                disabled={page <= 1 || listLoading}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
              >
                <ChevronLeftIcon className="size-3.5" />
              </Button>
              <span className="font-mono tabular-nums">
                {page} / {totalPages}
              </span>
              <Button
                variant="outline"
                size="sm"
                disabled={page >= totalPages || listLoading}
                onClick={() => setPage((p) => p + 1)}
              >
                <ChevronRightIcon className="size-3.5" />
              </Button>
            </div>
          </div>
        </CardContent>
      </Card>

      <VulnDetailSheet
        cve={cveDetail}
        onOpenChange={(o) => {
          if (!o) setCveDetail("");
        }}
      />
    </div>
  );
}

// ── 配置页签：同步配置 + 源状态 + 模板仓（4zrecon + nuclei） + 连通性自检 ────
function ConfigTab({ t }: { t: (k: string) => string }) {
  const [status, setStatus] = React.useState<VulnIntelStatus | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");
  const [syncing, setSyncing] = React.useState(false);
  const [cancelling, setCancelling] = React.useState(false);
  const [probing, setProbing] = React.useState(false);
  const [probeRows, setProbeRows] = React.useState<ProbeRow[]>([]);

  const [recon, setRecon] = React.useState<ReconStatus | null>(null);
  const [reconSyncing, setReconSyncing] = React.useState(false);
  const [rRepo, setRRepo] = React.useState("");
  const [rRef, setRRef] = React.useState("");
  const [rToken, setRToken] = React.useState("");
  const [rProxy, setRProxy] = React.useState("");
  const [rInterval, setRInterval] = React.useState(360);

  const [nvdKey, setNvdKey] = React.useState("");
  const [ghToken, setGhToken] = React.useState("");
  const [proxy, setProxy] = React.useState("");
  const [pocEnabled, setPocEnabled] = React.useState(false);
  const [epssEnabled, setEpssEnabled] = React.useState(false);
  const [backfillDays, setBackfillDays] = React.useState(0);
  const [maxRuntimeMin, setMaxRuntimeMin] = React.useState(30);

  const load = React.useCallback(() => {
    setLoading(true);
    api
      .vulnintelStatus()
      .then((s) => {
        setStatus(s);
        setError("");
        const c = s.config;
        if (c) {
          setNvdKey("");
          setGhToken("");
          setProxy(c.proxy ?? "");
          setPocEnabled(!!c.poc_enabled);
          setEpssEnabled(!!c.epss_enabled);
          setBackfillDays(c.backfill_days ?? 0);
          setMaxRuntimeMin(c.max_runtime_minutes ?? 30);
        }
      })
      .catch((e) => setError(String(e)))
      .finally(() => setLoading(false));
  }, []);
  React.useEffect(load, [load]);

  const loadRecon = React.useCallback(() => {
    api
      .reconStatus()
      .then((r) => {
        setRecon(r);
        setRRepo(r.config.repo);
        setRRef(r.config.ref);
        setRToken("");
        setRProxy(r.config.proxy);
        setRInterval(r.config.interval_minutes);
      })
      .catch(() => setRecon(null));
  }, []);
  React.useEffect(loadRecon, [loadRecon]);

  const saveConfigAction = useSaveAction(async () => {
    try {
      await api.vulnintelSaveConfig({
        enabled: status?.enabled,
        nvd_api_key: nvdKey.trim() || undefined,
        github_token: ghToken.trim() || undefined,
        proxy: proxy.trim(),
        poc_enabled: pocEnabled,
        epss_enabled: epssEnabled,
        backfill_days: backfillDays,
        max_runtime_minutes: maxRuntimeMin,
      });
      toast.success("配置已保存，下一轮同步生效");
      load();
    } catch (e) {
      toast.error(`保存失败: ${e}`);
      throw e;
    }
  });

  const syncNow = async () => {
    setSyncing(true);
    try {
      await api.vulnintelSyncNow();
      toast.success("已触发同步，稍后刷新查看水位");
    } catch (e) {
      toast.error(`触发失败: ${e}`);
    } finally {
      setSyncing(false);
    }
  };

  const cancelSync = async () => {
    setCancelling(true);
    try {
      await api.vulnintelSyncCancel();
      toast.success("已发出中断请求，正在收尾");
    } catch (e) {
      toast.error(`中断失败: ${e}`);
    } finally {
      setCancelling(false);
    }
  };

  const probe = async () => {
    setProbing(true);
    try {
      const res = await api.vulnintelProbe();
      setProbeRows(res.results ?? []);
      const bad = (res.results ?? []).filter((r) => !r.ok).length;
      if (bad === 0) toast.success("所有数据源连通正常");
      else toast.warning(`${bad} 个数据源不可用，展开看修复建议`);
    } catch (e) {
      toast.error(`检测失败: ${e}`);
    } finally {
      setProbing(false);
    }
  };

  const toggleEnabled = async (on: boolean) => {
    try {
      await api.vulnintelSaveConfig({ enabled: on });
      toast.success(on ? "已开启同步" : "已关闭同步");
      load();
    } catch (e) {
      toast.error(`设置失败: ${e}`);
    }
  };

  const saveReconAction = useSaveAction(async () => {
    try {
      await api.reconSaveConfig({
        repo: rRepo.trim(),
        ref: rRef.trim(),
        token: rToken.trim() || undefined,
        proxy: rProxy.trim(),
        interval_minutes: rInterval,
      });
      toast.success("模板仓配置已保存，下一趟同步生效");
      loadRecon();
    } catch (e) {
      toast.error(`保存失败: ${e}`);
      throw e;
    }
  });

  const reconSyncNow = async () => {
    setReconSyncing(true);
    try {
      await api.reconSyncNow();
      toast.success("已触发模板同步（含 nuclei/），稍后刷新查看状态");
      setTimeout(loadRecon, 1500);
    } catch (e) {
      toast.error(`触发失败: ${e}`);
    } finally {
      setReconSyncing(false);
    }
  };

  const reconCancel = async () => {
    try {
      await api.reconSyncCancel();
      toast.success("已发出中断请求");
      setTimeout(loadRecon, 800);
    } catch (e) {
      toast.error(`中断失败: ${e}`);
    }
  };

  const reconRollback = async () => {
    try {
      const r = await api.reconRollback();
      toast.success(`已触发回退${r.commit ? ` → ${shortSHA(r.commit)}` : ""}`);
      setTimeout(loadRecon, 1500);
    } catch (e) {
      toast.error(`回退失败: ${e}`);
    }
  };

  const cfg = status?.config;

  return (
    <div className="flex flex-col gap-4">
      {error && <p className="text-destructive text-sm">{error}</p>}

      <Card>
        <CardHeader className="pb-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <CardTitle className="font-medium text-sm">{t("vi.syncStatus")}</CardTitle>
              {status && (
                <Badge variant={status.enabled ? "default" : "secondary"}>
                  {status.enabled ? t("vi.syncOn") : t("vi.syncOff")}
                </Badge>
              )}
              {status?.sync_running && (
                <Badge variant="outline" className="max-w-md">
                  <Loader2Icon className="mr-1 size-3 shrink-0 animate-spin" />
                  <span className="truncate">同步进行中{status.sync_phase ? ` · ${status.sync_phase}` : ""}</span>
                </Badge>
              )}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Button variant="outline" size="sm" onClick={probe} loading={probing} loadingLabel={t("vi.testConn")}>
                <PlugZapIcon className="size-4" />
                {t("vi.testConn")}
              </Button>
              {status?.sync_running && (
                <Button
                  variant="outline"
                  size="sm"
                  className="text-destructive"
                  onClick={cancelSync}
                  loading={cancelling}
                  loadingLabel={t("vi.stopping")}
                >
                  <SquareIcon className="size-4" />
                  {t("vi.stopSync")}
                </Button>
              )}
              <Button variant="outline" size="sm" onClick={syncNow} loading={syncing} loadingLabel={t("vi.syncNow")}>
                <RefreshCwIcon className="size-4" />
                {t("vi.syncNow")}
              </Button>
              <Button variant="outline" size="sm" onClick={load} loading={loading} loadingLabel={t("common.refresh")}>
                <RefreshCwIcon className="size-4" />
                {t("common.refresh")}
              </Button>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {status && (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b text-left text-muted-foreground">
                    <th className="py-2 pr-4 font-medium">{t("vi.source")}</th>
                    <th className="py-2 pr-4 font-medium">{t("vi.lastSync")}</th>
                    <th className="py-2 pr-4 font-medium">{t("vi.processed")}</th>
                    <th className="py-2 pr-4 font-medium">{t("common.status")}</th>
                  </tr>
                </thead>
                <tbody>
                  {status.sources.length === 0 && (
                    <tr>
                      <td colSpan={4} className="py-3 text-muted-foreground">
                        尚未开始同步（首次启动约 90 秒后开始；全量回填需数轮）
                      </td>
                    </tr>
                  )}
                  {status.sources.map((s) => (
                    <tr key={s.source} className="border-b align-top last:border-0">
                      <td className="py-2 pr-4">{SOURCE_LABEL[s.source] ?? s.source}</td>
                      <td className="py-2 pr-4 font-mono tabular-nums">{fmtTime(s.last_sync_at)}</td>
                      <td className="py-2 pr-4 font-mono tabular-nums">{s.total_synced.toLocaleString()}</td>
                      <td className="py-2 pr-4">
                        {s.last_error ? (
                          <div className="space-y-1">
                            <Badge variant="destructive" className="gap-1">
                              <TriangleAlertIcon className="size-3" />
                              有错误
                            </Badge>
                            <p className="max-w-xl text-muted-foreground text-xs">{s.last_error}</p>
                            {s.error_hint && <p className="max-w-xl text-warning text-xs">建议：{s.error_hint}</p>}
                          </div>
                        ) : (
                          <Badge variant="default">{t("vi.ok")}</Badge>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="pb-2">
          <CardTitle className="font-medium text-sm">{t("vi.syncConfig")}</CardTitle>
          <CardDescription className="text-xs">
            凭据只写不读：留空表示保持当前值不变。改完点「{t("vi.saveConfig")}」，下一轮同步生效。
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          <div className="flex items-center gap-3">
            <Switch checked={!!status?.enabled} onCheckedChange={toggleEnabled} id="vi-enabled" />
            <Label htmlFor="vi-enabled" className="text-sm">
              {t("vi.enableSchedule")}
            </Label>
            <span className="text-muted-foreground text-xs">{status?.next_tick_hint}</span>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="grid gap-1.5">
              <Label htmlFor="vi-nvd" className="text-xs">
                NVD API Key{cfg?.nvd_key_set ? "（已配置）" : "（未配置）"}
              </Label>
              <Input
                id="vi-nvd"
                type="password"
                value={nvdKey}
                onChange={(e) => setNvdKey(e.target.value)}
                placeholder={cfg?.nvd_key_set ? "••••••••" : "留空 = 匿名（5 次/30 秒）"}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="vi-gh" className="text-xs">
                GitHub Token{cfg?.github_token_set ? "（已配置）" : "（未配置）"}
              </Label>
              <Input
                id="vi-gh"
                type="password"
                value={ghToken}
                onChange={(e) => setGhToken(e.target.value)}
                placeholder={cfg?.github_token_set ? "••••••••" : "留空 = 匿名（PoC 聚合会限速）"}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="vi-proxy" className="text-xs">
                同步专用代理（留空 = 跟随维护代理）
              </Label>
              <Input
                id="vi-proxy"
                value={proxy}
                onChange={(e) => setProxy(e.target.value)}
                placeholder={cfg?.maintenance_proxy || "http://proxy.example:3128"}
              />
              {cfg?.maintenance_proxy && (
                <span className="text-muted-foreground text-xs">当前维护代理：{cfg.maintenance_proxy}</span>
              )}
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="vi-backfill" className="text-xs">
                首次回填天数（0 = 全量）
              </Label>
              <Input
                id="vi-backfill"
                type="number"
                min={0}
                value={backfillDays}
                onChange={(e) => setBackfillDays(Math.max(0, Number(e.target.value) || 0))}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="vi-runtime" className="text-xs">
                单轮上限（分钟）
              </Label>
              <Input
                id="vi-runtime"
                type="number"
                min={5}
                value={maxRuntimeMin}
                onChange={(e) => setMaxRuntimeMin(Math.max(5, Number(e.target.value) || 5))}
              />
            </div>
            <div className="flex items-end gap-3">
              <div className="flex items-center gap-2">
                <Switch checked={pocEnabled} onCheckedChange={setPocEnabled} id="vi-poc" />
                <Label htmlFor="vi-poc" className="text-sm">
                  聚合 GitHub PoC 仓库
                </Label>
              </div>
            </div>
            <div className="flex items-end gap-3">
              <div className="flex items-center gap-2">
                <Switch checked={epssEnabled} onCheckedChange={setEpssEnabled} id="vi-epss" />
                <Label htmlFor="vi-epss" className="text-sm">
                  同步 EPSS 每日评分
                </Label>
              </div>
              <span className="text-muted-foreground text-xs">
                只更新库内已有 CVE，用于 search_vulns 排序（KEV &gt; EPSS &gt; 版本区间 &gt; CVSS）
              </span>
            </div>
          </div>
          <div className="flex justify-end">
            <SaveButton
              action={saveConfigAction}
              label={
                <>
                  <SaveIcon className="size-4" />
                  {t("vi.saveConfig")}
                </>
              }
              size="sm"
            />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="pb-2">
          <CardTitle className="flex items-center gap-2 font-medium text-sm">
            <FolderGitIcon className="size-4" /> 模板仓（4zrecon：指纹 / POC / 知识 / nuclei 模板）
          </CardTitle>
          <CardDescription className="text-xs">
            一个仓统一管理：fingers/ pocs/ entries/ aliases/ + nuclei/（官方 nuclei-templates 镜像）。 按 commit
            同步；token 只写不读。
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          {!recon && <p className="text-muted-foreground text-xs">加载中或未启用…</p>}
          {recon && (
            <>
              <div className="flex flex-wrap items-center gap-2 text-xs">
                {recon.engine.loaded ? (
                  <Badge variant="default">
                    引擎已加载 · 指纹 {recon.engine.fingers.toLocaleString()} · POC {recon.engine.pocs.toLocaleString()}{" "}
                    · 知识 {recon.engine.entries.toLocaleString()}
                  </Badge>
                ) : (
                  <Badge variant="secondary">引擎未加载</Badge>
                )}
                {recon.sync.running && (
                  <Badge variant="outline">
                    <Loader2Icon className="mr-1 size-3 animate-spin" />
                    同步中{recon.sync.phase ? ` · ${recon.sync.phase}` : ""}
                  </Badge>
                )}
                {recon.sync.commit && (
                  <span className="font-mono text-muted-foreground">
                    commit {shortSHA(recon.sync.commit)} · {recon.sync.file_count} 文件
                  </span>
                )}
                {recon.sync.synced_at && (
                  <span className="text-muted-foreground">上次同步 {fmtTime(recon.sync.synced_at)}</span>
                )}
                {recon.sync.previous_commit && (
                  <span className="font-mono text-muted-foreground">可回退 {shortSHA(recon.sync.previous_commit)}</span>
                )}
              </div>
              {(recon.engine.error || recon.sync.state_error) && (
                <p className="text-destructive text-xs">{recon.sync.state_error || recon.engine.error}</p>
              )}
              {recon.sync.last_result?.error && (
                <p className="text-destructive text-xs">最近一趟失败：{recon.sync.last_result.error}</p>
              )}
              <div className="grid gap-3 sm:grid-cols-2">
                <div className="grid gap-1.5">
                  <Label htmlFor="recon-repo" className="text-xs">
                    模板仓（owner/repo 或 GitHub URL）
                  </Label>
                  <Input
                    id="recon-repo"
                    value={rRepo}
                    onChange={(e) => setRRepo(e.target.value)}
                    placeholder={recon.defaults.repo}
                  />
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="recon-ref" className="text-xs">
                    分支 / tag（留空=默认分支）
                  </Label>
                  <Input
                    id="recon-ref"
                    value={rRef}
                    onChange={(e) => setRRef(e.target.value)}
                    placeholder={recon.defaults.ref}
                  />
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="recon-token" className="text-xs">
                    GitHub Token
                    {recon.config.token_set ? "（已配置）" : "（未配置，留空回退漏洞情报 token / 环境变量）"}
                  </Label>
                  <Input
                    id="recon-token"
                    type="password"
                    value={rToken}
                    onChange={(e) => setRToken(e.target.value)}
                    placeholder={recon.config.token_set ? "••••••••" : "ghp_...（读私有仓用）"}
                  />
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="recon-proxy" className="text-xs">
                    同步代理（留空=跟随漏洞情报/维护代理）
                  </Label>
                  <Input
                    id="recon-proxy"
                    value={rProxy}
                    onChange={(e) => setRProxy(e.target.value)}
                    placeholder={recon.config.maintenance_proxy || "http://proxy.example:3128"}
                  />
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="recon-interval" className="text-xs">
                    自动检查间隔（分钟，0=仅手动）
                  </Label>
                  <Input
                    id="recon-interval"
                    type="number"
                    min={0}
                    value={rInterval}
                    onChange={(e) => setRInterval(Math.max(0, Number(e.target.value) || 0))}
                  />
                </div>
                <div className="grid gap-1.5">
                  <Label className="text-xs">nuclei 模板树（随模板仓 nuclei/ 同步）</Label>
                  <p className="text-muted-foreground text-xs">
                    {status?.nuclei?.templates ? `${status.nuclei.templates.toLocaleString()} 个模板` : "暂无"}
                    {status?.nuclei?.hint ? ` · ${status.nuclei.hint}` : ""}
                  </p>
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <SaveButton
                  action={saveReconAction}
                  label={
                    <>
                      <SaveIcon className="size-4" />
                      保存模板仓配置
                    </>
                  }
                  loadingLabel="保存中…"
                  size="sm"
                />
                <Button
                  variant="outline"
                  size="sm"
                  onClick={reconSyncNow}
                  disabled={recon.sync.running}
                  loading={reconSyncing}
                  loadingLabel="立即同步模板"
                >
                  <RefreshCwIcon className="size-4" />
                  立即同步模板
                </Button>
                {recon.sync.running && (
                  <Button variant="outline" size="sm" className="text-destructive" onClick={reconCancel}>
                    <SquareIcon className="mr-1 size-4" />
                    中断
                  </Button>
                )}
                {recon.sync.previous_commit && (
                  <Button variant="outline" size="sm" onClick={reconRollback} disabled={recon.sync.running}>
                    回退到上一版
                  </Button>
                )}
                <Button variant="outline" size="sm" onClick={loadRecon}>
                  <RefreshCwIcon className="mr-1 size-4" />
                  刷新状态
                </Button>
              </div>
              {recon.next_tick_hint && <p className="text-muted-foreground text-xs">{recon.next_tick_hint}</p>}
            </>
          )}
        </CardContent>
      </Card>

      {probeRows.length > 0 && (
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="flex items-center gap-2 font-medium text-sm">
              <ActivityIcon className="size-4" /> {t("vi.connCheck")}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b text-left text-muted-foreground">
                    <th className="py-2 pr-4 font-medium">{t("vi.source")}</th>
                    <th className="py-2 pr-4 font-medium">结果</th>
                    <th className="py-2 pr-4 font-medium">耗时</th>
                    <th className="py-2 pr-4 font-medium">说明</th>
                  </tr>
                </thead>
                <tbody>
                  {probeRows.map((r) => (
                    <tr key={r.source} className="border-b align-top last:border-0">
                      <td className="py-2 pr-4">{SOURCE_LABEL[r.source] ?? r.source}</td>
                      <td className="py-2 pr-4">
                        {r.ok ? (
                          <Badge variant="default">通 {r.status}</Badge>
                        ) : (
                          <Badge variant="destructive">{r.status ? `HTTP ${r.status}` : "失败"}</Badge>
                        )}
                      </td>
                      <td className="py-2 pr-4 font-mono tabular-nums">{r.latency_ms} ms</td>
                      <td className="py-2 pr-4 text-xs">
                        {r.error && <p className="text-destructive">{r.error}</p>}
                        {r.hint && <p className="text-warning">{r.hint}</p>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </CardContent>
        </Card>
      )}
    </div>
  );
}

export default function VulnintelPage() {
  const { t } = useT();
  const [tab, setTab] = React.useState("overview");
  return (
    <div className="flex h-full flex-col gap-4 overflow-y-auto p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <ShieldAlertIcon aria-hidden="true" className="size-4 text-muted-foreground" />
          <h1 className="font-semibold text-lg">{t("vi.title")}</h1>
        </div>
        <Tabs value={tab} onValueChange={setTab}>
          <TabsList>
            <TabsTrigger value="overview">情报概览</TabsTrigger>
            <TabsTrigger value="config">同步与配置</TabsTrigger>
          </TabsList>
        </Tabs>
      </div>
      {tab === "overview" ? <OverviewTab t={t} /> : <ConfigTab t={t} />}
    </div>
  );
}
