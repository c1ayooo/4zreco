"use client";

import * as React from "react";

import {
  CopyIcon,
  GitBranchIcon,
  Loader2Icon,
  PlayIcon,
  PlusIcon,
  RefreshCwIcon,
  RotateCcwIcon,
  ShieldCheckIcon,
  SquareIcon,
  Trash2Icon,
} from "lucide-react";
import { toast } from "sonner";

import { SaveButton, useSaveAction } from "@/components/forms/save-button";
import { AttemptProvider, useAttempt, ValidatedField } from "@/components/forms/validated-field";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import type {
  GithubFinding,
  GithubMeta,
  GithubQuery,
  GithubQueryInput,
  GithubQueryKind,
  GithubRule,
} from "@/lib/types";

const KIND_LABEL: Record<GithubQueryKind, string> = {
  code: "代码",
  repositories: "仓库",
  commits: "提交",
  issues: "Issue",
  users: "用户",
};

const CATEGORY_LABEL: Record<string, string> = {
  credential: "凭据",
  asset: "资产",
  keyword: "关键词",
};

const STATE_LABEL: Record<string, string> = {
  new: "新发现",
  accepted: "已确认",
  false_positive: "误报",
};

function severityBadge(sev: string) {
  switch (sev) {
    case "critical":
      return <Badge variant="destructive">严重</Badge>;
    case "high":
      return <Badge variant="warning">高危</Badge>;
    case "medium":
      return <Badge variant="info">中危</Badge>;
    default:
      return <Badge variant="muted">低危</Badge>;
  }
}

function statusBadge(status: string) {
  switch (status) {
    case "new":
      return <Badge variant="info">{STATE_LABEL.new}</Badge>;
    case "accepted":
      return <Badge variant="success">{STATE_LABEL.accepted}</Badge>;
    case "false_positive":
      return <Badge variant="muted">{STATE_LABEL.false_positive}</Badge>;
    default:
      return <Badge variant="outline">{status}</Badge>;
  }
}

function auditBadge(level?: string) {
  switch (level) {
    case "safe":
      return <Badge variant="success">审计安全</Badge>;
    case "suspicious":
      return <Badge variant="warning">审计可疑</Badge>;
    case "dangerous":
      return <Badge variant="destructive">审计危险</Badge>;
    default:
      return null;
  }
}

function fmtTime(v?: string | null): string {
  if (!v) return "—";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return v;
  return d.toLocaleString();
}

export default function GithubIntelPage() {
  const [tab, setTab] = React.useState<"intel" | "rules" | "settings">("intel");
  const [meta, setMeta] = React.useState<GithubMeta | null>(null);
  const [metaError, setMetaError] = React.useState<string | null>(null);
  const [loaded, setLoaded] = React.useState(false);

  const reloadMeta = React.useCallback(() => {
    api
      .githubMeta()
      .then((m) => {
        setMeta(m);
        setMetaError(null);
        setLoaded(true);
      })
      .catch((e) => setMetaError(e instanceof Error ? e.message : String(e)));
  }, []);

  React.useEffect(() => {
    reloadMeta();
    const timer = window.setInterval(reloadMeta, 5000);
    return () => window.clearInterval(timer);
  }, [reloadMeta]);

  async function runNow() {
    try {
      await api.githubRun();
      toast.success("已开始运行一轮检索");
      reloadMeta();
    } catch (e) {
      toast.error(`运行失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  async function cancelRun() {
    try {
      await api.githubCancel();
      toast.success("已请求取消");
      reloadMeta();
    } catch (e) {
      toast.error(`取消失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  return (
    <div className="flex flex-1 flex-col gap-4 pb-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <p className="font-medium text-[11px] text-muted-foreground uppercase tracking-[0.14em]">
            SYSTEM / GITHUB INTEL
          </p>
          <h1 className="font-semibold text-xl tracking-tight">GitHub 情报</h1>
        </div>
        <div className="flex items-center gap-2">
          {meta?.running ? (
            <Button variant="outline" size="sm" onClick={cancelRun}>
              <SquareIcon /> 取消
            </Button>
          ) : null}
          <Button
            size="sm"
            onClick={runNow}
            disabled={!meta || meta.running}
            loading={!!meta?.running}
            loadingLabel="运行中…"
          >
            <PlayIcon /> 立即运行
          </Button>
          <Button variant="ghost" size="icon" aria-label="刷新" onClick={reloadMeta}>
            <RefreshCwIcon />
          </Button>
        </div>
      </div>

      {metaError ? (
        <Card className="border-destructive/40">
          <CardContent className="flex items-center justify-between gap-3 py-3 text-destructive text-sm">
            <span>读取失败：{metaError}</span>
            <Button variant="outline" size="sm" onClick={reloadMeta}>
              重试
            </Button>
          </CardContent>
        </Card>
      ) : null}
      {meta?.last_error ? (
        <Card className="border-warning/40">
          <CardContent className="py-2.5 text-sm text-warning">上一轮错误：{meta.last_error}</CardContent>
        </Card>
      ) : null}

      <Tabs value={tab} onValueChange={(v) => setTab(v as typeof tab)}>
        <TabsList>
          <TabsTrigger value="intel">线索</TabsTrigger>
          <TabsTrigger value="rules">检测规则</TabsTrigger>
          <TabsTrigger value="settings">查询与设置</TabsTrigger>
        </TabsList>
      </Tabs>

      {!loaded && !metaError ? (
        <Card>
          <CardContent className="space-y-2 py-4">
            <Skeleton className="h-6 w-1/3" />
            <Skeleton className="h-4 w-2/3" />
            <Skeleton className="h-4 w-1/2" />
          </CardContent>
        </Card>
      ) : tab === "intel" ? (
        <IntelTab meta={meta} />
      ) : tab === "rules" ? (
        <RulesTab onChanged={reloadMeta} />
      ) : (
        <SettingsTab meta={meta} reloadMeta={reloadMeta} />
      )}
    </div>
  );
}

/* ------------------------------- 线索 ------------------------------- */

function IntelTab({ meta }: { meta: GithubMeta | null }) {
  const [category, setCategory] = React.useState("all");
  const [state, setState] = React.useState("all");
  const [queryId, setQueryId] = React.useState("all");
  const [q, setQ] = React.useState("");
  const [limit, setLimit] = React.useState(100);
  const [rows, setRows] = React.useState<GithubFinding[]>([]);
  const [total, setTotal] = React.useState(0);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);
  const [auditTarget, setAuditTarget] = React.useState<GithubFinding | null>(null);
  const [auditResult, setAuditResult] = React.useState<{ level: string; summary: string; report: string } | null>(null);
  const [auditing, setAuditing] = React.useState(false);

  const load = React.useCallback(
    async (lim: number) => {
      setLoading(true);
      setError(null);
      try {
        const res = await api.githubFindings({
          category: category === "all" ? undefined : category,
          state: state === "all" ? undefined : state,
          query: queryId === "all" ? undefined : queryId,
          q: q.trim() || undefined,
          limit: lim,
        });
        setRows(res.findings);
        setTotal(res.total);
      } catch (e) {
        setError(e instanceof Error ? e.message : String(e));
      } finally {
        setLoading(false);
      }
    },
    [category, state, queryId, q],
  );

  React.useEffect(() => {
    const t = window.setTimeout(() => void load(limit), 250);
    return () => window.clearTimeout(t);
  }, [load, limit]);

  async function setStatus(f: GithubFinding, status: string) {
    try {
      await api.githubSetFindingStatus(f.id, status);
      toast.success(status === "accepted" ? "已确认该线索" : "已标记为误报");
      void load(limit);
    } catch (e) {
      toast.error(`操作失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  async function runAudit(f: GithubFinding) {
    setAuditTarget(f);
    setAuditResult(null);
    setAuditing(true);
    try {
      const res = await api.githubAuditFinding(f.id);
      setAuditResult(res);
    } catch (e) {
      toast.error(`审计失败：${e instanceof Error ? e.message : String(e)}`);
      setAuditTarget(null);
    } finally {
      setAuditing(false);
    }
  }

  function copySecret(f: GithubFinding) {
    void navigator.clipboard.writeText(f.secret).then(
      () => toast.success("已复制原值"),
      () => toast.error("复制失败"),
    );
  }

  const filtered = category !== "all" || state !== "all" || queryId !== "all" || q.trim() !== "";

  return (
    <Card>
      <CardHeader>
        <CardTitle>线索</CardTitle>
        <CardDescription>
          {meta ? `新发现 ${meta.stats.new} · 已确认 ${meta.stats.accepted} · 误报 ${meta.stats.false_positive}` : "—"}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <Select value={category} onValueChange={setCategory}>
            <SelectTrigger size="sm" className="w-28">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">全部类别</SelectItem>
              {meta?.categories.map((c) => (
                <SelectItem key={c.id} value={c.id}>
                  {c.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select value={state} onValueChange={setState}>
            <SelectTrigger size="sm" className="w-28">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">全部状态</SelectItem>
              {meta?.states.map((s) => (
                <SelectItem key={s.id} value={s.id}>
                  {s.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select value={queryId} onValueChange={setQueryId}>
            <SelectTrigger size="sm" className="w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">全部查询</SelectItem>
              {meta?.queries.map((qr) => (
                <SelectItem key={qr.id} value={qr.id}>
                  {qr.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="搜索仓库 / 路径 / 规则"
            className="w-52"
          />
          {filtered ? (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setCategory("all");
                setState("all");
                setQueryId("all");
                setQ("");
              }}
            >
              <RotateCcwIcon /> 清空筛选
            </Button>
          ) : null}
          <span className="ml-auto text-muted-foreground text-xs tabular-nums">
            {loading ? "读取中…" : `${rows.length} / ${total} 条`}
          </span>
        </div>

        {error ? (
          <p className="text-destructive text-sm" role="alert">
            {error}
          </p>
        ) : loading && rows.length === 0 ? (
          <div className="space-y-2">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-10 w-full" />
            ))}
          </div>
        ) : rows.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyMedia>
                <GitBranchIcon />
              </EmptyMedia>
              <EmptyTitle>还没有线索</EmptyTitle>
              <EmptyDescription>
                配置查询与令牌后点「立即运行」，首次运行会把当前命中记为基线，之后的新命中才会出现在这里。
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <div className="overflow-x-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-20">级别</TableHead>
                  <TableHead className="w-16">类别</TableHead>
                  <TableHead className="w-44">规则</TableHead>
                  <TableHead>仓库 · 路径</TableHead>
                  <TableHead className="hidden lg:table-cell">命中片段</TableHead>
                  <TableHead className="w-36">发现时间</TableHead>
                  <TableHead className="w-24">状态</TableHead>
                  <TableHead className="w-44 text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((f) => (
                  <TableRow key={f.id}>
                    <TableCell>
                      <div className="flex flex-col items-start gap-1">
                        {severityBadge(f.severity)}
                        {auditBadge(f.audit_level)}
                      </div>
                    </TableCell>
                    <TableCell className="text-xs">{CATEGORY_LABEL[f.category] ?? f.category}</TableCell>
                    <TableCell className="text-xs">
                      <div className="font-medium">{f.rule_name}</div>
                      <div className="font-mono text-[11px] text-muted-foreground">{f.rule_id}</div>
                    </TableCell>
                    <TableCell className="max-w-[16rem]">
                      <a
                        href={f.url}
                        target="_blank"
                        rel="noreferrer"
                        className="block truncate font-mono text-primary text-xs hover:underline"
                        title={`${f.repo} · ${f.path}`}
                      >
                        {f.repo} · {f.path}
                      </a>
                    </TableCell>
                    <TableCell className="hidden max-w-[20rem] lg:table-cell">
                      <span className="line-clamp-2 font-mono text-[11px] text-muted-foreground">{f.context}</span>
                    </TableCell>
                    <TableCell className="text-muted-foreground text-xs tabular-nums">
                      {fmtTime(f.first_seen)}
                    </TableCell>
                    <TableCell>{statusBadge(f.status)}</TableCell>
                    <TableCell>
                      <div className="flex items-center justify-end gap-1">
                        {f.status === "new" ? (
                          <>
                            <Button variant="ghost" size="xs" onClick={() => void setStatus(f, "accepted")}>
                              确认
                            </Button>
                            <Button variant="ghost" size="xs" onClick={() => void setStatus(f, "false_positive")}>
                              误报
                            </Button>
                          </>
                        ) : null}
                        <Button
                          variant="ghost"
                          size="xs"
                          onClick={() => void runAudit(f)}
                          disabled={auditing}
                          title="运行第三方文件审计（fail-closed）"
                        >
                          审计
                        </Button>
                        {f.secret ? (
                          <Button
                            variant="ghost"
                            size="icon-xs"
                            aria-label="复制原值"
                            title="复制命中原值"
                            onClick={() => copySecret(f)}
                          >
                            <CopyIcon />
                          </Button>
                        ) : null}
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}

        {rows.length < total ? (
          <div className="flex justify-center">
            <Button variant="outline" size="sm" onClick={() => setLimit((l) => l + 100)} disabled={loading}>
              加载更多
            </Button>
          </div>
        ) : null}
      </CardContent>

      <Dialog open={auditTarget !== null} onOpenChange={(open) => !open && setAuditTarget(null)}>
        <DialogContent className="max-w-xl">
          <DialogHeader>
            <DialogTitle>文件审计</DialogTitle>
            <DialogDescription>{auditTarget ? `${auditTarget.repo} · ${auditTarget.path}` : ""}</DialogDescription>
          </DialogHeader>
          {auditResult ? (
            <div className="space-y-2 text-sm">
              <div>
                结论：{" "}
                {auditResult.level === "safe" ? (
                  <Badge variant="success">安全</Badge>
                ) : auditResult.level === "suspicious" ? (
                  <Badge variant="warning">可疑</Badge>
                ) : (
                  <Badge variant="destructive">危险</Badge>
                )}
              </div>
              <p className="whitespace-pre-wrap text-muted-foreground">{auditResult.summary || "（无摘要）"}</p>
              {auditResult.report ? (
                <p className="break-all font-mono text-muted-foreground text-xs">报告目录：{auditResult.report}</p>
              ) : null}
            </div>
          ) : (
            <div className="flex items-center gap-2 text-muted-foreground text-sm">
              <Loader2Icon className="size-4 motion-safe:animate-spin" /> 正在拉取文件并运行审计（最长 180 秒）…
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setAuditTarget(null)}>
              关闭
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Card>
  );
}

/* ------------------------------- 规则 ------------------------------- */

function RulesTab({ onChanged }: { onChanged: () => void }) {
  const [rules, setRules] = React.useState<GithubRule[]>([]);
  const [builtinChanged, setBuiltinChanged] = React.useState(false);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);
  const [q, setQ] = React.useState("");
  const [editing, setEditing] = React.useState<GithubRule | "new" | null>(null);
  const [confirmAction, setConfirmAction] = React.useState<"restore" | null>(null);
  const [deleteTarget, setDeleteTarget] = React.useState<GithubRule | null>(null);

  const load = React.useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.githubRules();
      setRules(res.rules);
      setBuiltinChanged(res.builtin_changed);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  React.useEffect(() => {
    void load();
  }, [load]);

  async function syncBuiltin() {
    try {
      const res = await api.githubSyncRules();
      toast.success(`已同步内置新增 ${res.added} 条`);
      void load();
      onChanged();
    } catch (e) {
      toast.error(`同步失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  async function restoreBuiltin() {
    setConfirmAction(null);
    try {
      await api.githubRestoreRules();
      toast.success("已恢复内置规则表");
      void load();
    } catch (e) {
      toast.error(`恢复失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  async function removeRule(r: GithubRule) {
    setDeleteTarget(null);
    try {
      await api.githubDeleteRule(r.id);
      toast.success("已删除规则");
      void load();
    } catch (e) {
      toast.error(`删除失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  async function toggleRule(r: GithubRule, enabled: boolean) {
    try {
      await api.githubSetRuleEnabled(r.id, enabled);
      void load();
    } catch (e) {
      toast.error(`切换失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  const needle = q.trim().toLowerCase();
  const visible = needle
    ? rules.filter(
        (r) =>
          r.id.toLowerCase().includes(needle) ||
          r.name.toLowerCase().includes(needle) ||
          r.pattern.toLowerCase().includes(needle),
      )
    : rules;
  const enabledCount = rules.filter((r) => r.enabled).length;

  return (
    <Card>
      <CardHeader>
        <CardTitle>检测规则</CardTitle>
        <CardDescription>{loading ? "读取中…" : `${enabledCount} / ${rules.length} 条启用`}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <Input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="按 ID / 名称 / 正则过滤"
            className="w-60"
          />
          <div className="ml-auto flex items-center gap-2">
            <Button variant="outline" size="sm" onClick={() => setEditing("new")}>
              <PlusIcon /> 新建规则
            </Button>
            <Button variant="outline" size="sm" onClick={() => setConfirmAction("restore")}>
              恢复内置
            </Button>
          </div>
        </div>

        {builtinChanged ? (
          <div className="flex items-center justify-between gap-3 rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-sm text-warning">
            <span>二进制内置规则表有更新，同步后会追加缺失的规则（保留你的修改）。</span>
            <Button variant="outline" size="sm" onClick={() => void syncBuiltin()}>
              同步内置新增
            </Button>
          </div>
        ) : null}

        {error ? (
          <p className="text-destructive text-sm" role="alert">
            {error}
          </p>
        ) : loading ? (
          <div className="space-y-2">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-10 w-full" />
            ))}
          </div>
        ) : rules.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyMedia>
                <ShieldCheckIcon />
              </EmptyMedia>
              <EmptyTitle>还没有规则</EmptyTitle>
              <EmptyDescription>点「恢复内置」载入 91 条内置检测规则，或自己新建。</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <div className="overflow-x-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-16">启用</TableHead>
                  <TableHead>名称 · ID</TableHead>
                  <TableHead className="w-16">类别</TableHead>
                  <TableHead className="w-20">级别</TableHead>
                  <TableHead className="hidden md:table-cell">正则</TableHead>
                  <TableHead className="w-24 text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {visible.map((r) => (
                  <TableRow key={r.id}>
                    <TableCell>
                      <Switch
                        checked={r.enabled}
                        onCheckedChange={(v) => void toggleRule(r, v)}
                        aria-label={`启用 ${r.name}`}
                      />
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center gap-1.5 font-medium text-xs">
                        {r.name}
                        {r.builtin ? (
                          <Badge variant="outline" size="sm">
                            内置
                          </Badge>
                        ) : null}
                      </div>
                      <div className="font-mono text-[11px] text-muted-foreground">{r.id}</div>
                    </TableCell>
                    <TableCell className="text-xs">{CATEGORY_LABEL[r.category] ?? r.category}</TableCell>
                    <TableCell>{severityBadge(r.severity)}</TableCell>
                    <TableCell className="hidden max-w-[22rem] md:table-cell">
                      <span className="block truncate font-mono text-[11px] text-muted-foreground" title={r.pattern}>
                        {r.pattern}
                      </span>
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center justify-end gap-1">
                        <Button variant="ghost" size="xs" onClick={() => setEditing(r)}>
                          编辑
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-xs"
                          aria-label={`删除规则 ${r.name}`}
                          onClick={() => setDeleteTarget(r)}
                        >
                          <Trash2Icon />
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>

      <RuleDialog
        open={editing !== null}
        rule={editing === "new" ? null : editing}
        onClose={() => setEditing(null)}
        onSaved={() => {
          setEditing(null);
          void load();
        }}
      />

      <AlertDialog open={confirmAction === "restore"} onOpenChange={(o) => !o && setConfirmAction(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>恢复内置规则？</AlertDialogTitle>
            <AlertDialogDescription>
              整份规则表会被内置规则覆盖，你新建和修改过的规则会丢失。此操作不可撤销。
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>取消</AlertDialogCancel>
            <AlertDialogAction onClick={() => void restoreBuiltin()}>恢复内置</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog open={deleteTarget !== null} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>删除规则？</AlertDialogTitle>
            <AlertDialogDescription>
              {deleteTarget?.builtin
                ? `内置规则「${deleteTarget?.name}」会被删除，可用「恢复内置」找回。`
                : `规则「${deleteTarget?.name}」将被删除，此操作不可撤销。`}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>取消</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground"
              onClick={() => deleteTarget && void removeRule(deleteTarget)}
            >
              删除
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Card>
  );
}

function RuleDialog({
  open,
  rule,
  onClose,
  onSaved,
}: {
  open: boolean;
  rule: GithubRule | null;
  onClose: () => void;
  onSaved: () => void;
}) {
  const isEdit = rule !== null;
  const [name, setName] = React.useState("");
  const [category, setCategory] = React.useState("credential");
  const [severity, setSeverity] = React.useState("high");
  const [pattern, setPattern] = React.useState("");
  const [entropy, setEntropy] = React.useState("0");
  const [enabled, setEnabled] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);
  const [sample, setSample] = React.useState("");
  const [hits, setHits] = React.useState<{ rule_name: string; match: string; line: number }[] | null>(null);
  const [testing, setTesting] = React.useState(false);
  const { attempted, markAttempted } = useAttempt();

  React.useEffect(() => {
    if (!open) return;
    setName(rule?.name ?? "");
    setCategory(rule?.category ?? "credential");
    setSeverity(rule?.severity ?? "high");
    setPattern(rule?.pattern ?? "");
    setEntropy(String(rule?.entropy ?? 0));
    setEnabled(rule?.enabled ?? true);
    setError(null);
    setHits(null);
    setSample("");
  }, [open, rule]);

  const saveAction = useSaveAction(async () => {
    markAttempted();
    setError(null);
    const payload = {
      name: name.trim(),
      category,
      severity,
      pattern: pattern.trim(),
      entropy: Number(entropy) || 0,
      enabled,
    };
    try {
      if (isEdit && rule) {
        await api.githubUpdateRule(rule.id, payload);
        toast.success("规则已保存");
      } else {
        await api.githubCreateRule(payload);
        toast.success("规则已创建");
      }
      onSaved();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      throw e;
    }
  });

  async function test() {
    setTesting(true);
    setHits(null);
    try {
      const res = await api.githubTestRule({ pattern: pattern.trim(), entropy: Number(entropy) || 0, text: sample });
      setHits(res.hits);
    } catch (e) {
      toast.error(`试跑失败：${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setTesting(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{isEdit ? "编辑规则" : "新建规则"}</DialogTitle>
          <DialogDescription>正则使用 Go RE2 语法；熵阈值用于过滤随机串误报，0 表示不做熵校验。</DialogDescription>
        </DialogHeader>
        <AttemptProvider attempted={attempted}>
          <div className="grid gap-3">
            <div className="grid grid-cols-2 gap-3">
              <div className="grid gap-1.5">
                <Label htmlFor="gh-rule-name">名称</Label>
                <Input id="gh-rule-name" value={name} onChange={(e) => setName(e.target.value)} />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="gh-rule-cat">类别</Label>
                <Select value={category} onValueChange={setCategory}>
                  <SelectTrigger id="gh-rule-cat">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="credential">凭据</SelectItem>
                    <SelectItem value="asset">资产</SelectItem>
                    <SelectItem value="keyword">关键词</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div className="grid gap-1.5">
                <Label htmlFor="gh-rule-sev">级别</Label>
                <Select value={severity} onValueChange={setSeverity}>
                  <SelectTrigger id="gh-rule-sev">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="critical">严重</SelectItem>
                    <SelectItem value="high">高危</SelectItem>
                    <SelectItem value="medium">中危</SelectItem>
                    <SelectItem value="low">低危</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="gh-rule-entropy">熵阈值（0-8）</Label>
                <Input
                  id="gh-rule-entropy"
                  type="number"
                  min="0"
                  max="8"
                  step="0.1"
                  value={entropy}
                  onChange={(e) => setEntropy(e.target.value)}
                />
              </div>
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="gh-rule-pattern">正则</Label>
              <Textarea
                id="gh-rule-pattern"
                value={pattern}
                onChange={(e) => setPattern(e.target.value)}
                className="font-mono text-xs"
                rows={3}
              />
            </div>
            <div className="flex items-center gap-2">
              <Switch id="gh-rule-enabled" checked={enabled} onCheckedChange={setEnabled} />
              <Label htmlFor="gh-rule-enabled">启用</Label>
            </div>

            <div className="rounded-lg bg-surface-2/50 p-3">
              <div className="mb-2 flex items-center justify-between">
                <span className="font-medium text-muted-foreground text-xs">样本试跑（不保存）</span>
                <Button
                  variant="outline"
                  size="xs"
                  onClick={() => void test()}
                  disabled={!pattern || !sample}
                  loading={testing}
                  loadingLabel="试跑中…"
                >
                  试跑
                </Button>
              </div>
              <Textarea
                value={sample}
                onChange={(e) => setSample(e.target.value)}
                placeholder="粘贴一段样本文本，验证正则能否命中"
                rows={3}
                className="font-mono text-xs"
              />
              {hits !== null ? (
                <div className="mt-2 space-y-1 text-xs">
                  {hits.length === 0 ? (
                    <p className="text-muted-foreground">没有命中。正则太严或样本不含目标格式。</p>
                  ) : (
                    hits.slice(0, 10).map((h, i) => (
                      <p key={i} className="break-all font-mono">
                        <span className="text-muted-foreground">行 {h.line}：</span>
                        {h.match}
                      </p>
                    ))
                  )}
                </div>
              ) : null}
            </div>

            {error ? <ValidatedField error={error} /> : null}
          </div>
        </AttemptProvider>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            取消
          </Button>
          <SaveButton action={saveAction} label="保存" disabled={!name.trim() || !pattern.trim()} />
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/* ------------------------------- 查询与设置 ------------------------------- */

function SettingsTab({ meta, reloadMeta }: { meta: GithubMeta | null; reloadMeta: () => void }) {
  return (
    <div className="grid gap-4 xl:grid-cols-2">
      <QueriesPanel queries={meta?.queries ?? []} reloadMeta={reloadMeta} />
      <TokensPanel tokens={meta?.tokens ?? { count: 0, items: [] }} reloadMeta={reloadMeta} />
      <MonitorSettingsPanel meta={meta} reloadMeta={reloadMeta} />
    </div>
  );
}

function QueriesPanel({ queries, reloadMeta }: { queries: GithubQuery[]; reloadMeta: () => void }) {
  const [editing, setEditing] = React.useState<GithubQuery | "new" | null>(null);
  const [deleteTarget, setDeleteTarget] = React.useState<GithubQuery | null>(null);

  async function removeQuery(qr: GithubQuery) {
    setDeleteTarget(null);
    try {
      await api.githubDeleteQuery(qr.id);
      toast.success("已删除查询");
      reloadMeta();
    } catch (e) {
      toast.error(`删除失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  async function toggleNotify(qr: GithubQuery, notify: boolean) {
    try {
      await api.githubUpdateQuery(qr.id, {
        name: qr.name,
        syntax: qr.syntax,
        kind: qr.kind,
        limit: qr.limit,
        notify,
      });
      reloadMeta();
    } catch (e) {
      toast.error(`切换失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>查询</CardTitle>
        <Button variant="outline" size="sm" onClick={() => setEditing("new")}>
          <PlusIcon /> 新建查询
        </Button>
      </CardHeader>
      <CardContent className="space-y-3">
        {queries.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyMedia>
                <GitBranchIcon />
              </EmptyMedia>
              <EmptyTitle>还没有查询</EmptyTitle>
              <EmptyDescription>每条查询是一段 GitHub 检索语法，首轮运行记基线，之后只报新命中。</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <div className="overflow-x-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>名称 · 语法</TableHead>
                  <TableHead className="w-16">类型</TableHead>
                  <TableHead className="w-20">基线</TableHead>
                  <TableHead className="w-14">通知</TableHead>
                  <TableHead className="w-20 text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {queries.map((qr) => (
                  <TableRow key={qr.id}>
                    <TableCell>
                      <div className="font-medium text-xs">{qr.name}</div>
                      <div
                        className="max-w-[22rem] truncate font-mono text-[11px] text-muted-foreground"
                        title={qr.syntax}
                      >
                        {qr.syntax}
                      </div>
                      {qr.last_error ? <div className="text-[11px] text-destructive">{qr.last_error}</div> : null}
                    </TableCell>
                    <TableCell className="text-xs">{KIND_LABEL[qr.kind]}</TableCell>
                    <TableCell>
                      {qr.baseline ? <Badge variant="success">已建</Badge> : <Badge variant="outline">未建</Badge>}
                    </TableCell>
                    <TableCell>
                      <Switch
                        checked={qr.notify}
                        onCheckedChange={(v) => void toggleNotify(qr, v)}
                        aria-label={`命中通知 ${qr.name}`}
                      />
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center justify-end gap-1">
                        <Button variant="ghost" size="xs" onClick={() => setEditing(qr)}>
                          编辑
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-xs"
                          aria-label={`删除查询 ${qr.name}`}
                          onClick={() => setDeleteTarget(qr)}
                        >
                          <Trash2Icon />
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>

      <QueryDialog
        open={editing !== null}
        query={editing === "new" ? null : editing}
        onClose={() => setEditing(null)}
        onSaved={() => {
          setEditing(null);
          reloadMeta();
        }}
      />

      <AlertDialog open={deleteTarget !== null} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>删除查询？</AlertDialogTitle>
            <AlertDialogDescription>
              查询「{deleteTarget?.name}」与其基线状态会一并删除，已落库的线索保留。此操作不可撤销。
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>取消</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground"
              onClick={() => deleteTarget && void removeQuery(deleteTarget)}
            >
              删除
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Card>
  );
}

function QueryDialog({
  open,
  query,
  onClose,
  onSaved,
}: {
  open: boolean;
  query: GithubQuery | null;
  onClose: () => void;
  onSaved: () => void;
}) {
  const isEdit = query !== null;
  const [name, setName] = React.useState("");
  const [syntax, setSyntax] = React.useState("");
  const [kind, setKind] = React.useState<GithubQueryKind>("code");
  const [limit, setLimit] = React.useState("20");
  const [notify, setNotify] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const { attempted, markAttempted } = useAttempt();

  React.useEffect(() => {
    if (!open) return;
    setName(query?.name ?? "");
    setSyntax(query?.syntax ?? "");
    setKind(query?.kind ?? "code");
    setLimit(String(query?.limit ?? 20));
    setNotify(query?.notify ?? false);
    setError(null);
  }, [open, query]);

  const saveAction = useSaveAction(async () => {
    markAttempted();
    setError(null);
    const payload: GithubQueryInput = {
      name: name.trim(),
      syntax: syntax.trim(),
      kind,
      limit: Math.max(1, Math.min(100, Number(limit) || 20)),
      notify,
    };
    try {
      if (isEdit && query) {
        await api.githubUpdateQuery(query.id, payload);
        toast.success("查询已保存");
      } else {
        await api.githubCreateQuery(payload);
        toast.success("查询已创建");
      }
      onSaved();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      throw e;
    }
  });

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-xl">
        <DialogHeader>
          <DialogTitle>{isEdit ? "编辑查询" : "新建查询"}</DialogTitle>
          <DialogDescription>语法原样传给 GitHub 检索，如：AES key filename:.env language:yaml</DialogDescription>
        </DialogHeader>
        <AttemptProvider attempted={attempted}>
          <div className="grid gap-3">
            <div className="grid gap-1.5">
              <Label htmlFor="gh-q-name">名称</Label>
              <Input id="gh-q-name" value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="gh-q-syntax">检索语法</Label>
              <Textarea
                id="gh-q-syntax"
                value={syntax}
                onChange={(e) => setSyntax(e.target.value)}
                rows={2}
                className="font-mono text-xs"
              />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div className="grid gap-1.5">
                <Label htmlFor="gh-q-kind">类型</Label>
                <Select value={kind} onValueChange={(v) => setKind(v as GithubQueryKind)}>
                  <SelectTrigger id="gh-q-kind">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {(Object.keys(KIND_LABEL) as GithubQueryKind[]).map((k) => (
                      <SelectItem key={k} value={k}>
                        {KIND_LABEL[k]}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="gh-q-limit">单轮上限（1-100）</Label>
                <Input
                  id="gh-q-limit"
                  type="number"
                  min="1"
                  max="100"
                  value={limit}
                  onChange={(e) => setLimit(e.target.value)}
                />
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Switch id="gh-q-notify" checked={notify} onCheckedChange={setNotify} />
              <Label htmlFor="gh-q-notify">命中时发送通知</Label>
            </div>
            {error ? <ValidatedField error={error} /> : null}
          </div>
        </AttemptProvider>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            取消
          </Button>
          <SaveButton action={saveAction} label="保存" disabled={!name.trim() || !syntax.trim()} />
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function TokensPanel({
  tokens,
  reloadMeta,
}: {
  tokens: { count: number; items: { label: string; masked: string; state: string; last_used: string | null }[] };
  reloadMeta: () => void;
}) {
  const [label, setLabel] = React.useState("");
  const [token, setToken] = React.useState("");
  const [deleteTarget, setDeleteTarget] = React.useState<string | null>(null);

  const addAction = useSaveAction(async () => {
    try {
      await api.githubSaveTokens({ add: [{ label: label.trim(), token: token.trim() }] });
      toast.success("令牌已加入池");
      setLabel("");
      setToken("");
      reloadMeta();
    } catch (e) {
      toast.error(`添加失败：${e instanceof Error ? e.message : String(e)}`);
      throw e;
    }
  });

  async function remove(labelId: string) {
    setDeleteTarget(null);
    try {
      await api.githubSaveTokens({ remove: [labelId] });
      toast.success("令牌已移除");
      reloadMeta();
    } catch (e) {
      toast.error(`移除失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  function stateBadge(state: string) {
    switch (state) {
      case "active":
        return <Badge variant="success">正常</Badge>;
      case "cooling":
        return <Badge variant="warning">冷却中</Badge>;
      case "invalid":
        return <Badge variant="destructive">失效</Badge>;
      default:
        return <Badge variant="outline">{state}</Badge>;
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>令牌池</CardTitle>
        <CardDescription>{tokens.count} 个令牌 · 轮换使用，只回显掩码</CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex gap-2">
          <Input
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder="标签（如 gh-1）"
            className="w-36"
          />
          <Input
            type="password"
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder="GitHub Personal Access Token"
            className="flex-1"
          />
          <SaveButton
            action={addAction}
            label={
              <>
                <PlusIcon /> 加入
              </>
            }
            successLabel="已加入"
            disabled={!label.trim() || !token.trim()}
          />
        </div>
        {tokens.items.length === 0 ? (
          <p className="text-muted-foreground text-xs">还没有令牌。没有令牌时检索会走匿名限额，很快耗尽。</p>
        ) : (
          <div className="overflow-hidden rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>标签 · 掩码</TableHead>
                  <TableHead className="w-24">状态</TableHead>
                  <TableHead className="w-40">上次使用</TableHead>
                  <TableHead className="w-14 text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {tokens.items.map((t) => (
                  <TableRow key={t.label}>
                    <TableCell>
                      <div className="font-medium text-xs">{t.label}</div>
                      <div className="font-mono text-[11px] text-muted-foreground">{t.masked}</div>
                    </TableCell>
                    <TableCell>{stateBadge(t.state)}</TableCell>
                    <TableCell className="text-muted-foreground text-xs tabular-nums">{fmtTime(t.last_used)}</TableCell>
                    <TableCell>
                      <div className="flex justify-end">
                        <Button
                          variant="ghost"
                          size="icon-xs"
                          aria-label={`移除令牌 ${t.label}`}
                          onClick={() => setDeleteTarget(t.label)}
                        >
                          <Trash2Icon />
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>

      <AlertDialog open={deleteTarget !== null} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>移除令牌？</AlertDialogTitle>
            <AlertDialogDescription>正在使用该令牌的查询本轮会停下，下一轮换用池里其他令牌。</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>取消</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground"
              onClick={() => deleteTarget && void remove(deleteTarget)}
            >
              移除
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Card>
  );
}

function MonitorSettingsPanel({ meta, reloadMeta }: { meta: GithubMeta | null; reloadMeta: () => void }) {
  const [enabled, setEnabled] = React.useState(false);
  const [interval, setInterval] = React.useState("60");
  const [confirmReset, setConfirmReset] = React.useState(false);
  const [dirty, setDirty] = React.useState(false);

  React.useEffect(() => {
    if (!meta || dirty) return;
    setEnabled(meta.enabled);
    setInterval(String(meta.interval_minutes));
  }, [meta, dirty]);

  const saveAction = useSaveAction(async () => {
    try {
      await api.githubSaveSettings({
        enabled,
        interval_minutes: Math.max(5, Math.min(1440, Number(interval) || 60)),
      });
      toast.success("设置已保存");
      setDirty(false);
      reloadMeta();
    } catch (e) {
      toast.error(`保存失败：${e instanceof Error ? e.message : String(e)}`);
      throw e;
    }
  });

  async function resetBaseline() {
    setConfirmReset(false);
    try {
      await api.githubBaselineReset();
      toast.success("已重建基线：当前命中记为基线，不删除已见集合");
      reloadMeta();
    } catch (e) {
      toast.error(`重建失败：${e instanceof Error ? e.message : String(e)}`);
    }
  }

  return (
    <Card className="xl:col-span-2">
      <CardHeader>
        <CardTitle>监控设置</CardTitle>
        <CardDescription>
          自动巡检间隔 5-1440 分钟；审计二进制{meta?.audit_bin_set ? "已配置" : "未配置（github_file 将拒绝输出正文）"}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex flex-wrap items-center gap-6">
          <div className="flex items-center gap-2">
            <Switch
              id="gh-enabled"
              checked={enabled}
              onCheckedChange={(v) => {
                setEnabled(v);
                setDirty(true);
              }}
            />
            <Label htmlFor="gh-enabled">启用自动巡检</Label>
          </div>
          <div className="flex items-center gap-2">
            <Label htmlFor="gh-interval" className="text-sm">
              间隔（分钟）
            </Label>
            <Input
              id="gh-interval"
              type="number"
              min="5"
              max="1440"
              value={interval}
              onChange={(e) => {
                setInterval(e.target.value);
                setDirty(true);
              }}
              className="w-24"
            />
          </div>
          <SaveButton action={saveAction} label="保存" disabled={!dirty} size="sm" />
          <Button variant="outline" size="sm" onClick={() => setConfirmReset(true)}>
            重建基线
          </Button>
          <span className="ml-auto text-muted-foreground text-xs tabular-nums">
            上轮运行：{fmtTime(meta?.last_run ?? null)}
          </span>
        </div>
      </CardContent>

      <AlertDialog open={confirmReset} onOpenChange={setConfirmReset}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>重建基线？</AlertDialogTitle>
            <AlertDialogDescription>
              只把当前命中标记为基线（不推送），已落库线索与已见集合不受影响；运行进行中无法执行。
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>取消</AlertDialogCancel>
            <AlertDialogAction onClick={() => void resetBaseline()}>重建基线</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Card>
  );
}
