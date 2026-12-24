"use client";

import * as React from "react";

import { SaveIcon, SearchIcon } from "lucide-react";
import { toast } from "sonner";

import { Reveal } from "@/components/forms/option-cards";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api } from "@/lib/api";
import type { SpacemapConfig, SpacemapHost, SpacemapSearchResult } from "@/lib/types";

// 系统 → 空间测绘：五个公网测绘引擎的密钥配置 + 统一检索台。
// 结果是公网数据镜像，只作侦察线索；是否纳入任务范围由任务侧资产流程决定。
export default function SpacemapPage() {
  const [config, setConfig] = React.useState<SpacemapConfig | null>(null);
  const [loadError, setLoadError] = React.useState<string | null>(null);

  const reload = React.useCallback(() => {
    api
      .spacemapConfig()
      .then((c) => {
        setConfig(c);
        setLoadError(null);
      })
      .catch((e) => setLoadError(e instanceof Error ? e.message : String(e)));
  }, []);

  React.useEffect(() => {
    reload();
  }, [reload]);

  return (
    <div className="flex flex-1 flex-col gap-4 pb-6">
      <div>
        <p className="font-medium text-[11px] text-muted-foreground uppercase tracking-[0.14em]">SYSTEM / SPACEMAP</p>
        <h1 className="font-semibold text-xl tracking-tight">空间测绘</h1>
      </div>

      {loadError ? (
        <Card className="border-destructive/40">
          <CardContent className="flex items-center justify-between gap-3 py-3 text-destructive text-sm">
            <span>读取失败：{loadError}</span>
            <Button variant="outline" size="sm" onClick={reload}>
              重试
            </Button>
          </CardContent>
        </Card>
      ) : !config ? (
        <Card>
          <CardContent className="space-y-2 py-4">
            <Skeleton className="h-6 w-1/3" />
            <Skeleton className="h-4 w-2/3" />
          </CardContent>
        </Card>
      ) : (
        <>
          <SearchConsole config={config} />
          <EngineConfigCards config={config} reload={reload} />
        </>
      )}
    </div>
  );
}

/* ------------------------------ 检索台 ------------------------------ */

function SearchConsole({ config }: { config: SpacemapConfig }) {
  const [engine, setEngine] = React.useState(config.engines[0]?.id ?? "");
  const [query, setQuery] = React.useState("");
  const [limit, setLimit] = React.useState("20");
  const [running, setRunning] = React.useState(false);
  const [result, setResult] = React.useState<SpacemapSearchResult | null>(null);
  const [error, setError] = React.useState<string | null>(null);

  const current = config.engines.find((e) => e.id === engine);
  const queryDoc = current?.query_doc ?? "";

  async function run() {
    setRunning(true);
    setError(null);
    try {
      const res = await api.spacemapSearch({
        engine,
        query: query.trim(),
        limit: Math.max(1, Math.min(200, Number(limit) || 20)),
      });
      setResult(res);
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      setError(msg);
      setResult(null);
    } finally {
      setRunning(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>检索</CardTitle>
        <CardDescription>{queryDoc || "选择引擎后显示其查询语法说明。"}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <Select value={engine} onValueChange={setEngine}>
            <SelectTrigger size="sm" className="w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {config.engines.map((e) => (
                <SelectItem key={e.id} value={e.id}>
                  {e.label}
                  {!e.key_set ? "（未配密钥）" : ""}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder='如 domain="example.com"'
            className="min-w-[16rem] flex-1 font-mono text-xs"
            onKeyDown={(e) => {
              if (e.key === "Enter" && query.trim() && !running) void run();
            }}
          />
          <Input
            type="number"
            min="1"
            max="200"
            value={limit}
            onChange={(e) => setLimit(e.target.value)}
            className="w-20"
            aria-label="返回条数"
          />
          <Button
            onClick={() => void run()}
            disabled={running || !query.trim()}
            loading={running}
            loadingLabel="检索中…"
          >
            <SearchIcon /> 检索
          </Button>
        </div>

        {error ? (
          <p className="text-destructive text-sm" role="alert">
            {error}
          </p>
        ) : null}

        {result ? (
          <HostTable
            hosts={result.hosts}
            footer={`引擎 ${result.engine} · ${result.total_hint} · ${result.elapsed_ms} ms`}
          />
        ) : null}
      </CardContent>
    </Card>
  );
}

function HostTable({ hosts, footer }: { hosts: SpacemapHost[]; footer?: string }) {
  if (hosts.length === 0) {
    return <p className="text-muted-foreground text-sm">没有返回结果。放宽条件或换引擎再试。</p>;
  }
  return (
    <div className="space-y-2">
      <div className="overflow-x-auto rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-36">IP</TableHead>
              <TableHead className="w-16">端口</TableHead>
              <TableHead>域名 / 主机</TableHead>
              <TableHead className="w-24">协议/服务</TableHead>
              <TableHead className="hidden md:table-cell">标题</TableHead>
              <TableHead className="hidden lg:table-cell">组织</TableHead>
              <TableHead className="hidden w-32 lg:table-cell">地区</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {hosts.map((h, i) => (
              <TableRow key={i}>
                <TableCell className="font-mono text-xs">{h.ip || "—"}</TableCell>
                <TableCell className="font-mono text-xs tabular-nums">{h.port || "—"}</TableCell>
                <TableCell className="max-w-[16rem] truncate font-mono text-xs" title={h.host || h.domain}>
                  {h.host || h.domain || "—"}
                </TableCell>
                <TableCell className="text-xs">{h.protocol || "—"}</TableCell>
                <TableCell className="hidden max-w-[14rem] truncate text-xs md:table-cell" title={h.title}>
                  {h.title || "—"}
                </TableCell>
                <TableCell className="hidden max-w-[14rem] truncate text-xs lg:table-cell" title={h.org}>
                  {h.org || "—"}
                </TableCell>
                <TableCell className="hidden text-xs lg:table-cell">
                  {[h.country, h.city].filter(Boolean).join(" · ") || "—"}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      {footer ? <p className="text-muted-foreground text-xs tabular-nums">{footer}</p> : null}
    </div>
  );
}

/* ------------------------------ 引擎配置 ------------------------------ */

function EngineConfigCards({ config, reload }: { config: SpacemapConfig; reload: () => void }) {
  return (
    <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
      {config.engines.map((e) => (
        <EngineCard key={e.id} engine={e} reload={reload} />
      ))}
      <ProxyCard proxySet={config.proxy_set} reload={reload} />
    </div>
  );
}

function EngineCard({
  engine,
  reload,
}: {
  engine: {
    id: string;
    label: string;
    key_set: boolean;
    email_set?: boolean;
    needs_email?: boolean;
    base_url_set?: boolean;
    query_doc: string;
  };
  reload: () => void;
}) {
  const [editing, setEditing] = React.useState(false);
  const [key, setKey] = React.useState("");
  const [email, setEmail] = React.useState("");
  const [baseUrl, setBaseUrl] = React.useState("");
  const [saving, setSaving] = React.useState(false);
  const [testing, setTesting] = React.useState(false);

  async function save(clear = false) {
    setSaving(true);
    try {
      await api.spacemapSaveEngine({
        engine: engine.id,
        ...(clear
          ? { clear_key: true, clear_email: true, clear_base_url: true }
          : {
              key: key || undefined,
              email: email || undefined,
              base_url: baseUrl || undefined,
            }),
      });
      toast.success(clear ? "已清除密钥" : "密钥已保存");
      setKey("");
      setEmail("");
      setBaseUrl("");
      setEditing(false);
      reload();
    } catch (e) {
      toast.error(`保存失败：${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setSaving(false);
    }
  }

  async function test() {
    setTesting(true);
    try {
      const res = await api.spacemapTest({ engine: engine.id });
      if (res.ok) {
        toast.success(`连通正常（${res.elapsed_ms} ms）`);
      } else {
        toast.error(`连通异常：${res.message}`);
      }
    } catch (e) {
      toast.error(`测试失败：${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setTesting(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{engine.label}</CardTitle>
        {engine.key_set ? <Badge variant="success">已配置</Badge> : <Badge variant="muted">未配置</Badge>}
      </CardHeader>
      <CardContent className="space-y-3">
        <p className="text-muted-foreground text-xs leading-relaxed">{engine.query_doc}</p>
        {editing ? (
          <div className="space-y-2">
            <div className="grid gap-1.5">
              <Label htmlFor={`sk-${engine.id}`}>密钥</Label>
              <Input
                id={`sk-${engine.id}`}
                type="password"
                value={key}
                onChange={(e) => setKey(e.target.value)}
                placeholder="留空 = 保持现有值"
              />
            </div>
            <Reveal open={!!engine.needs_email}>
              <div className="grid gap-1.5">
                <Label htmlFor={`se-${engine.id}`}>邮箱</Label>
                <Input
                  id={`se-${engine.id}`}
                  type="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="留空 = 保持现有值"
                />
              </div>
            </Reveal>
            <div className="grid gap-1.5">
              <Label htmlFor={`sb-${engine.id}`}>中转地址（可选）</Label>
              <Input
                id={`sb-${engine.id}`}
                value={baseUrl}
                onChange={(e) => setBaseUrl(e.target.value)}
                placeholder="留空 = 官方地址"
              />
            </div>
            <div className="flex items-center gap-2">
              <Button
                size="sm"
                onClick={() => void save(false)}
                disabled={saving}
                loading={saving}
                loadingLabel="保存中…"
              >
                <SaveIcon /> 保存
              </Button>
              {engine.key_set ? (
                <Button variant="outline" size="sm" onClick={() => void save(true)} disabled={saving}>
                  清除密钥
                </Button>
              ) : null}
              <Button variant="ghost" size="sm" onClick={() => setEditing(false)}>
                取消
              </Button>
            </div>
          </div>
        ) : (
          <div className="flex items-center gap-2">
            <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
              配置密钥
            </Button>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => void test()}
              disabled={testing || !engine.key_set}
              loading={testing}
            >
              测试连通
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function ProxyCard({ proxySet, reload }: { proxySet: boolean; reload: () => void }) {
  const [proxy, setProxy] = React.useState("");
  const [saving, setSaving] = React.useState(false);

  async function save(clear = false) {
    setSaving(true);
    try {
      await api.spacemapSaveProxy(clear ? { clear_proxy: true } : { proxy: proxy.trim() });
      toast.success(clear ? "已清除测绘代理" : "测绘代理已保存");
      setProxy("");
      reload();
    } catch (e) {
      toast.error(`保存失败：${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setSaving(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>出站代理</CardTitle>
        {proxySet ? <Badge variant="success">已配置</Badge> : <Badge variant="muted">直连</Badge>}
      </CardHeader>
      <CardContent className="space-y-3">
        <p className="text-muted-foreground text-xs leading-relaxed">
          只作用于五个测绘引擎的检索与连通性测试；留空 = 直连。
        </p>
        <div className="grid gap-1.5">
          <Label htmlFor="spacemap-proxy">代理地址</Label>
          <Input
            id="spacemap-proxy"
            value={proxy}
            onChange={(e) => setProxy(e.target.value)}
            placeholder="http://127.0.0.1:7890 或 socks5://host:1080"
          />
        </div>
        <div className="flex items-center gap-2">
          <Button size="sm" onClick={() => void save(false)} disabled={saving || !proxy.trim()}>
            <SaveIcon /> 保存
          </Button>
          {proxySet ? (
            <Button variant="outline" size="sm" onClick={() => void save(true)} disabled={saving}>
              清除
            </Button>
          ) : null}
        </div>
      </CardContent>
    </Card>
  );
}
