"use client";

import * as React from "react";

import {
  GlobeIcon,
  PlugZapIcon,
  PlusIcon,
  RefreshCwIcon,
  ServerIcon,
  SquareTerminalIcon,
  Trash2Icon,
} from "lucide-react";
import { toast } from "sonner";

import { OptionCards, Reveal } from "@/components/forms/option-cards";
import { SaveButton, useSaveAction } from "@/components/forms/save-button";
import { AttemptProvider, hasFieldErrors, useAttempt, ValidatedField } from "@/components/forms/validated-field";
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
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import { useT } from "@/lib/i18n/i18n-provider";
import type { Agent, MCPServer, MCPTool } from "@/lib/types";

type Transport = "stdio" | "http" | "sse";
type FormState = {
  name: string;
  transport: Transport;
  command: string;
  args: string;
  url: string;
  env: string;
  insecure: boolean;
};
const emptyForm: FormState = {
  name: "",
  transport: "stdio",
  command: "",
  args: "",
  url: "",
  env: "",
  insecure: false,
};

// 常用 MCP 预设目录（v0.4.56）：一键填充表单，不用手记包名与启动参数。
// 只收录公开可用的官方/主流实现；依赖缺失时对话框里会提示（如 uvx 需先装 uv）。
type MCPPreset = {
  name: string;
  title: string;
  description: string;
  transport: Transport;
  command?: string;
  args?: string;
  url?: string;
  requires?: string; // 运行前提提示
  env?: string; // 预填的环境变量/请求头模板（每行 KEY=VALUE，用户补值即可用）
  tools?: string[]; // 官方 server 的工具清单（连接后以实际发现为准）
};

const mcpPresets: MCPPreset[] = [
  {
    name: "playwright",
    title: "Playwright 浏览器",
    description: "浏览器自动化：真实渲染页面、截图、读取 DOM、填表单。",
    transport: "stdio",
    command: "npx",
    args: "@playwright/mcp@latest --headless --no-sandbox",
    requires: "镜像已内置；裸机需 node ≥ 20",
  },
  {
    name: "chrome-devtools",
    title: "Chrome DevTools",
    description: "Chrome 原生调试协议：性能追踪、网络请求、控制台与 DOM 检查。",
    transport: "stdio",
    command: "npx",
    args: "chrome-devtools-mcp@latest --headless",
    requires: "需本机 Chrome/Chromium",
  },
  {
    name: "burp",
    title: "Burp Suite MCP",
    description: "接 Burp 的代理历史与扫描能力（官方 MCP 扩展）。",
    transport: "sse",
    url: "http://127.0.0.1:9876/sse",
    requires: "需 Burp 安装 MCP 扩展并开启 9876 端口",
  },
  {
    name: "fetch",
    title: "Fetch 网页抓取",
    description: "抓取网页并把正文转成 Markdown 供分析（外部资料、文档）。",
    transport: "stdio",
    command: "uvx",
    args: "mcp-server-fetch",
    requires: "需 uv（pip install uv）",
  },
  {
    name: "sequential-thinking",
    title: "Sequential Thinking",
    description: "分步推理草稿板：把复杂问题拆成可回退的思考链。",
    transport: "stdio",
    command: "npx",
    args: "@modelcontextprotocol/server-sequential-thinking",
    requires: "需 node ≥ 18",
  },
  {
    name: "memory",
    title: "Memory 知识库",
    description: "跨会话持久化的实体/关系记忆（本地 JSON）。",
    transport: "stdio",
    command: "npx",
    args: "@modelcontextprotocol/server-memory",
    requires: "需 node ≥ 18",
  },
  {
    name: "filesystem",
    title: "Filesystem 文件访问",
    description: "读写指定目录下的文件（默认限定任务数据目录）。",
    transport: "stdio",
    command: "npx",
    args: "@modelcontextprotocol/server-filesystem /opt/4zreco/data",
    requires: "需 node ≥ 18；路径按需修改",
  },
  {
    name: "hexstrike",
    title: "HexStrike 工具桥",
    description: "桥接 150+ 安全工具（nmap/sqlmap/metasploit/nuclei/ghidra…），AI 统一调度。",
    transport: "stdio",
    command: "python3",
    args: "mcp-servers/hexstrike-ai/hexstrike_mcp.py --server http://127.0.0.1:5000",
    requires: "先把 hexstrike-ai 克隆到 mcp-servers/ 并启动 hexstrike_server.py（:5000）",
  },
  {
    name: "fofa",
    title: "FOFA 资产测绘",
    description: "按域名/证书/端口/指纹搜资产（内置 one-fox 通道与多账号轮换）。",
    transport: "stdio",
    command: "uv",
    args: "--directory mcp-servers/fofa run python fofa.py",
    requires:
      "需 uv（--with-tools 已装）；编辑时可填端点 URL（中转站）与 Keys（每行一个，轮换），或环境变量 FOFA_EMAIL/FOFA_KEY",
  },
  // 以下三个为资产测绘/空间引擎的官方 MCP（issue #103）：
  // - Quake / Censys 是官方托管（Streamable HTTP），env 即认证请求头；
  // - ZoomEye 是官方 PyPI 包（zoomeye-ai/mcp_zoomeye），uvx 直接拉起。
  // 均只填 Key 即可用；预设只是表单模板，保存前不落库，不会覆盖用户已有配置。
  {
    name: "quake",
    title: "Quake 资产测绘",
    description: "360 Quake 官方 MCP：按 DSL 搜 IP/端口/域名/服务资产，聚合统计、企业与单位资产查询、扫描任务历史。",
    transport: "http",
    url: "https://quake.360.net/mcp/",
    requires: "请求头填 X-QuakeToken=<个人中心 API Token>；按平台积分计费",
    env: "X-QuakeToken=",
    tools: [
      "quake_service_data",
      "quake_service_aggregation",
      "compound_expand",
      "compound_expand_status",
      "compound_expand_result",
      "scan_task_history",
      "runtime_scan_result",
      "scan_target",
      "quake_company_asset_search",
      "quake_company_asset_aggregation",
      "quake_company_unit_search",
      "quake_company_unit_aggregation",
      "quake_company_business_info_search",
    ],
  },
  {
    name: "censys",
    title: "Censys 资产测绘",
    description: "Censys 官方托管 MCP：自然语言转 CenQL 搜互联网资产、主机暴露面分析、CVE 影响排查与查询语法辅助。",
    transport: "http",
    url: "https://mcp.platform.censys.io/platform/mcp/",
    requires:
      "请求头填 Authorization=Bearer <个人访问令牌> 与 X-Organization-ID=<组织ID>；该 server 列工具也要认证，填好后点「刷新」",
    env: "Authorization=Bearer \nX-Organization-ID=",
    tools: [
      "investigate_host",
      "discover_attack_surface",
      "retrieve_cve_details",
      "investigate_cve",
      "validate_censys_query",
      "generate_query",
      "generate_and_search_query",
      "search_field_help",
      "get_query_examples",
      "list_available_data_definition_groups",
      "list_available_data_definitions",
      "get_data_definition",
    ],
  },
  {
    name: "zoomeye",
    title: "ZoomEye 资产测绘",
    description: "知道创宇 ZoomEye 官方 MCP：按 dork 搜主机/Web 资产（IPv4/IPv6/网站），附漏洞库按编号或关键词查询。",
    transport: "stdio",
    command: "uvx",
    args: "mcp-server-zoomeye",
    requires: "需 uv（--with-tools 已装，首次 uvx 自动拉包）；环境变量填 ZOOMEYE_API_KEY",
    env: "ZOOMEYE_API_KEY=",
    tools: ["zoomeye_search", "zoomeye_vuldb_by_id", "zoomeye_vuldb_by_keyword"],
  },
  {
    name: "context7",
    title: "Context7 文档检索",
    description: "按库名检索最新官方文档与用法（写 PoC 时查 API）。",
    transport: "stdio",
    command: "npx",
    args: "@upstash/context7-mcp",
    requires: "需 node ≥ 18；高频使用可在环境变量填 API_KEY",
  },
];

// 旧库/未检查的服可能只有 mcp_tools_cache 没有 tool_count，两者取大值。
function mcpToolCount(server: MCPServer): number {
  return Math.max(server.tool_count ?? 0, server.tools?.length ?? 0);
}

// McpHealthBadge 展示最近一次启动/手动检查的结果：未检查 / 健康（延迟）/ 异常。
// 异常时 title 带脱敏错误，卡片正文还会显示一行错误摘要。
function McpHealthBadge({ server }: { server: MCPServer }) {
  if (!server.enabled) {
    return <Badge variant="outline">已停用</Badge>;
  }
  if (server.last_ok == null) {
    return <Badge variant="outline">未检查</Badge>;
  }
  if (server.last_ok) {
    return (
      <Badge variant="secondary" className="gap-1" title={server.last_check_at}>
        <span className="size-1.5 rounded-full bg-success" />
        健康
        {server.last_latency_ms ? ` · ${server.last_latency_ms}ms` : ""}
      </Badge>
    );
  }
  return (
    <Badge variant="destructive" title={server.last_error || "健康检查失败"}>
      异常
    </Badge>
  );
}

export default function MCPPage() {
  const { t, tf } = useT();
  const [servers, setServers] = React.useState<MCPServer[]>([]);
  const [agents, setAgents] = React.useState<Agent[]>([]);
  const [visibility, setVisibility] = React.useState<Record<number, string[]>>({});

  const [open, setOpen] = React.useState(false);
  const [editing, setEditing] = React.useState<MCPServer | null>(null); // null = add mode
  // 删除二次确认（对齐 tasks/skills 的标准交互：删除直接改 agent 可用的工具面，必须确认）
  const [pendingDelete, setPendingDelete] = React.useState<MCPServer | null>(null);
  const [deleting, setDeleting] = React.useState(false);
  const [tab, setTab] = React.useState<"config" | "tools">("config");
  const [form, setForm] = React.useState<FormState>(emptyForm);
  // 预设带来的 Key 变量名模板与官方工具清单（只在「从预设添加」时有值）。
  const [presetEnv, setPresetEnv] = React.useState("");
  const [presetTools, setPresetTools] = React.useState<string[]>([]);
  const [tools, setTools] = React.useState<MCPTool[]>([]);
  const [toolsLoading, setToolsLoading] = React.useState(false);
  const [refreshing, setRefreshing] = React.useState(false);
  const { attempted, markAttempted } = useAttempt();

  const load = React.useCallback(() => {
    api
      .agents()
      .then(setAgents)
      .catch(() => {});
    api
      .mcpServers()
      .then((ss) => {
        setServers(ss);
        ss.forEach((s) =>
          api
            .resourceVisibility("mcp", s.id)
            .then((ids) => setVisibility((v) => ({ ...v, [s.id]: ids })))
            .catch(() => {}),
        );
      })
      .catch(() => {});
  }, []);
  React.useEffect(() => {
    load();
  }, [load]);

  function setF(patch: Partial<FormState>) {
    setForm((f) => ({ ...f, ...patch }));
  }

  function parseEnv(text: string): Record<string, string> {
    const out: Record<string, string> = {};
    for (const line of text.split("\n")) {
      const trimmed = line.trim();
      if (!trimmed) continue;
      const idx = trimmed.indexOf("=");
      if (idx > 0) {
        const key = trimmed.slice(0, idx).trim();
        if (key) out[key] = trimmed.slice(idx + 1).trim();
      }
    }
    return out;
  }
  function envToText(env: Record<string, string> | undefined): string {
    return Object.entries(env ?? {})
      .map(([k, v]) => `${k}=${v}`)
      .join("\n");
  }

  /** 读 env 文本里某个 KEY 的值（FOFA 专属面板用）。 */
  function envValue(envText: string, key: string): string {
    for (const line of envText.split("\n")) {
      const i = line.indexOf("=");
      if (i > 0 && line.slice(0, i).trim() === key) return line.slice(i + 1);
    }
    return "";
  }

  /** 写/删 env 文本里的某个 KEY（value 空串 = 删除该行），其余行原样保留。 */
  function setEnvValue(envText: string, key: string, value: string): string {
    const lines = envText.split("\n").filter((l) => {
      const i = l.indexOf("=");
      return !(i > 0 && l.slice(0, i).trim() === key);
    });
    if (value.trim() !== "") lines.push(`${key}=${value}`);
    return lines.join("\n");
  }

  const [fofaTesting, setFofaTesting] = React.useState(false);
  const [fofaTestMsg, setFofaTestMsg] = React.useState<{ ok: boolean; text: string } | null>(null);

  // 与原 toast 校验同文案的内联规则；保存时标记 attempt 让错误浮现。
  const fieldErrors = {
    name: form.name.trim() ? null : "请填写名称",
    command: form.transport === "stdio" && !form.command.trim() ? "请填写命令" : null,
    url: form.transport !== "stdio" && !form.url.trim() ? "请填写远程 URL" : null,
  };
  const formInvalid = hasFieldErrors(fieldErrors);

  // FOFA 连接测试：主号（带邮箱）→ key-only 备用，按 /api/mcp/fofa/test 的顺序探测。
  async function testFofa() {
    setFofaTesting(true);
    setFofaTestMsg(null);
    try {
      const keys = envValue(form.env, "FOFA_KEYS")
        .split(/[\s,;]+/)
        .map((k) => k.trim())
        .filter(Boolean);
      const r = await api.testFofa({
        base_url: envValue(form.env, "FOFA_BASE_URL").trim() || undefined,
        email: envValue(form.env, "FOFA_EMAIL").trim() || undefined,
        key: envValue(form.env, "FOFA_KEY").trim() || undefined,
        keys: keys.length ? keys.join("\n") : undefined,
      });
      setFofaTestMsg(
        r.ok
          ? {
              ok: true,
              text: `连接成功${r.count != null ? ` · 返回 ${r.count} 条样例` : ""}${r.endpoint ? ` · ${r.endpoint}` : ""}`,
            }
          : { ok: false, text: r.error || "连接失败" },
      );
    } catch (e) {
      setFofaTestMsg({ ok: false, text: (e as Error).message });
    } finally {
      setFofaTesting(false);
    }
  }

  function openAdd() {
    setEditing(null);
    setForm(emptyForm);
    setPresetEnv("");
    setPresetTools([]);
    setTools([]);
    setTab("config");
    setOpen(true);
  }

  function openPreset(p: MCPPreset) {
    setEditing(null);
    setForm({
      name: p.name,
      transport: p.transport,
      command: p.command ?? "",
      args: p.args ?? "",
      url: p.url ?? "",
      env: p.env ?? "",
      insecure: false,
    });
    // 记住该预设声明的 Key 变量名与官方工具清单，供表单下方提示展示。
    setPresetEnv(p.env ?? "");
    setPresetTools(p.tools ?? []);
    setTools([]);
    setTab("config");
    setOpen(true);
  }

  function openEdit(s: MCPServer) {
    setEditing(s);
    setForm({
      name: s.name,
      transport: s.transport,
      command: s.command ?? "",
      args: (s.args ?? []).join(" "),
      url: s.url ?? "",
      env: envToText(s.env),
      insecure: s.insecure ?? false,
    });
    setPresetEnv("");
    setPresetTools([]);
    setTab("config");
    setOpen(true);
    loadTools(s.id);
  }

  async function loadTools(id: number) {
    setToolsLoading(true);
    try {
      setTools(await api.mcpTools(id));
    } catch {
      setTools([]);
    } finally {
      setToolsLoading(false);
    }
  }

  const saveAction = useSaveAction(async () => {
    if (formInvalid) {
      markAttempted();
      throw new Error("invalid");
    }
    try {
      const base =
        form.transport !== "stdio"
          ? {
              transport: form.transport,
              url: form.url.trim(),
              command: "",
              args: [] as string[],
              env: parseEnv(form.env), // 远程模式下 env 即请求头
              insecure: form.insecure,
            }
          : {
              transport: "stdio" as const,
              command: form.command.trim(),
              args: form.args.trim() ? form.args.trim().split(/\s+/) : [],
              env: parseEnv(form.env),
              insecure: false,
            };
      await api.saveMcpServer({
        ...(editing ? { id: editing.id } : {}),
        name: form.name.trim(),
        enabled: editing ? editing.enabled : true,
        ...base,
      });
      toast.success(editing ? "已保存" : "已添加 MCP 服务器");
      if (!editing) setOpen(false);
      load();
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  });

  async function refreshTools() {
    if (!editing) return;
    setRefreshing(true);
    try {
      const t = await api.refreshMcpServer(editing.id);
      setTools(t);
      toast.success(`发现 ${t.length} 个工具`);
      load();
    } catch (e) {
      toast.error(`刷新失败：${(e as Error).message}`);
    } finally {
      setRefreshing(false);
    }
  }

  async function removeServer(s: MCPServer) {
    setDeleting(true);
    try {
      await api.deleteMcpServer(s.id);
      toast.success(`已删除：${s.name}`);
      setOpen(false);
      load();
      setPendingDelete(null);
    } catch (e) {
      toast.error(`删除失败：${(e as Error).message}`);
    } finally {
      setDeleting(false);
    }
  }

  async function toggleEnabled(s: MCPServer) {
    try {
      await api.saveMcpServer({ ...s, enabled: !s.enabled });
      load();
    } catch (e) {
      toast.error(`操作失败：${(e as Error).message}`);
    }
  }

  async function toggleVisibility(serverId: number, agentId: string, agentName: string) {
    const on = (visibility[serverId] ?? []).includes(agentId);
    try {
      await api.toggleVisibility(agentId, "mcp", serverId, !on);
      toast.success(`${on ? "取消" : "授予"}「${agentName}」可见`);
      load();
    } catch (e) {
      toast.error(`操作失败：${(e as Error).message}`);
    }
  }

  function renderForm() {
    return (
      <AttemptProvider attempted={attempted}>
        <div className="grid gap-4 py-4">
          <div className="grid gap-2">
            <Label>传输方式</Label>
            <OptionCards
              columns={3}
              compact
              value={form.transport}
              onValueChange={(v) => setF({ transport: v })}
              options={[
                { value: "stdio", title: "stdio（本地）", description: "本地起进程", icon: SquareTerminalIcon },
                { value: "http", title: "http（远程）", description: "远程 Streamable HTTP", icon: GlobeIcon },
                { value: "sse", title: "sse（旧版）", description: "旧版远程协议", icon: PlugZapIcon },
              ]}
            />
          </div>
          <ValidatedField label="名称" htmlFor="m-name" error={fieldErrors.name}>
            <Input
              id="m-name"
              placeholder="filesystem"
              value={form.name}
              onChange={(e) => setF({ name: e.target.value })}
            />
          </ValidatedField>
          <Reveal open={form.transport === "stdio"} className="grid gap-4">
            <div className="grid gap-4">
              <ValidatedField label="命令" htmlFor="m-cmd" error={fieldErrors.command}>
                <Input
                  id="m-cmd"
                  className="font-mono"
                  placeholder="npx"
                  value={form.command}
                  onChange={(e) => setF({ command: e.target.value })}
                />
              </ValidatedField>
              <div className="grid gap-2">
                <Label htmlFor="m-args">参数（空格分隔）</Label>
                <Input
                  id="m-args"
                  className="font-mono"
                  placeholder="-y @modelcontextprotocol/server-filesystem /data"
                  value={form.args}
                  onChange={(e) => setF({ args: e.target.value })}
                />
              </div>
            </div>
          </Reveal>
          <Reveal open={form.transport !== "stdio"} className="grid gap-4">
            <div className="grid gap-4">
              <ValidatedField label="远程 URL" htmlFor="m-url" error={fieldErrors.url}>
                <Input
                  id="m-url"
                  className="font-mono"
                  placeholder="https://mcp.example.com/mcp"
                  value={form.url}
                  onChange={(e) => setF({ url: e.target.value })}
                />
                <label className="flex items-center gap-2 text-sm">
                  <Checkbox checked={form.insecure} onCheckedChange={(v) => setF({ insecure: v === true })} />
                  跳过 TLS 证书校验（自签证书）
                </label>
              </ValidatedField>
            </div>
          </Reveal>
          {/* FOFA 专属配置面板：端点 URL + Keys 多行（每行一个 key，key-only 轮换）。
            仍是单一事实源 form.env：这里改的是 env 里对应 KEY，高级编辑器照常可用。 */}
          <Reveal open={form.transport === "stdio" && form.name === "fofa"}>
            <div className="grid gap-3 rounded-md bg-surface-2/50 p-3">
              <div className="grid gap-1.5">
                <Label htmlFor="m-fofa-base">端点 URL（中转站，可留空 = 官方 fofa.info）</Label>
                <Input
                  id="m-fofa-base"
                  className="font-mono text-sm"
                  placeholder="https://fofazhongzhuan.com/api/v1/"
                  value={envValue(form.env, "FOFA_BASE_URL")}
                  onChange={(e) => setF({ env: setEnvValue(form.env, "FOFA_BASE_URL", e.target.value) })}
                />
                <span className="text-muted-foreground text-xs">
                  填站点根（https://relay.example.com）会自动补 /api/v1/search/all；协议兼容官方即可。
                </span>
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="m-fofa-keys">Keys（每行一个，轮换使用；key-only 模式，可不配邮箱）</Label>
                <Textarea
                  id="m-fofa-keys"
                  className="min-h-20 font-mono"
                  placeholder={"key-1111...\nkey-2222...\nkey-3333..."}
                  value={envValue(form.env, "FOFA_KEYS")}
                  onChange={(e) => setF({ env: setEnvValue(form.env, "FOFA_KEYS", e.target.value) })}
                />
                <span className="text-muted-foreground text-xs">
                  每行一个 FOFA Key，触发限流自动换下一个；与下方环境变量里的 FOFA_EMAIL/FOFA_KEY 成对配置并存（重复 key
                  只留一个）。
                </span>
              </div>
              <div className="flex items-center gap-3">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => void testFofa()}
                  loading={fofaTesting}
                  loadingLabel="测试中…"
                >
                  测试连接
                </Button>
                {fofaTestMsg && (
                  <span className={fofaTestMsg.ok ? "text-success text-xs" : "text-destructive text-xs"}>
                    {fofaTestMsg.text}
                  </span>
                )}
              </div>
            </div>
          </Reveal>
          <div className="grid gap-2">
            <Label htmlFor="m-env">
              {form.transport !== "stdio"
                ? "请求头（每行 KEY=VALUE，如 Authorization=Bearer xxx）"
                : "环境变量（每行 KEY=VALUE）"}
            </Label>
            <Textarea
              id="m-env"
              className="font-mono"
              placeholder={form.transport !== "stdio" ? "Authorization=Bearer xxxx" : "API_KEY=xxxx\nFOO=bar"}
              value={form.env}
              onChange={(e) => setF({ env: e.target.value })}
            />
            {presetEnv ? (
              <p className="text-muted-foreground text-xs">
                补全预设模板「<code className="font-mono">{presetEnv.trim()}</code>
                」的值即可；无需的变量行可删掉。
              </p>
            ) : null}
            {presetTools.length > 0 ? (
              <p className="text-muted-foreground text-xs leading-relaxed">
                官方工具（连接后以实际发现为准）：
                <span className="font-mono">{presetTools.join("、")}</span>
              </p>
            ) : null}
          </div>
        </div>
      </AttemptProvider>
    );
  }

  function renderTools() {
    return (
      <div className="flex flex-col gap-3 py-4">
        <div className="flex items-center justify-between">
          <span className="text-muted-foreground text-sm">{tf("mcp.toolsN", "{n} 个工具", { n: tools.length })}</span>
          <Button
            size="sm"
            variant="outline"
            loading={refreshing}
            loadingLabel="刷新中…"
            onClick={() => void refreshTools()}
          >
            <RefreshCwIcon /> 刷新
          </Button>
        </div>
        {toolsLoading ? (
          <p className="text-muted-foreground text-sm">加载中…</p>
        ) : tools.length === 0 ? (
          <p className="text-muted-foreground text-sm">尚未发现工具，点击刷新重新获取。</p>
        ) : (
          <div className="flex flex-col divide-y">
            {tools.map((t) => (
              <div key={t.name} className="py-2.5">
                <code className="font-mono text-sm">{t.name}</code>
                {t.description && (
                  <p className="mt-0.5 text-muted-foreground text-xs leading-relaxed">{t.description}</p>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="flex flex-1 flex-col gap-4 md:gap-6">
      <div>
        <h1 className="font-semibold text-xl tracking-tight">MCP</h1>
      </div>

      <div className="flex flex-col gap-2">
        <div className="flex items-baseline gap-2">
          <h2 className="font-medium text-sm">{t("mcp.presets")}</h2>
          <span className="text-muted-foreground text-xs">点击即填充配置，确认后再保存（依赖见每个预设的说明）</span>
        </div>
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-4">
          {mcpPresets.map((p) => (
            <button
              key={p.name}
              type="button"
              onClick={() => openPreset(p)}
              className="flex min-w-0 flex-col items-start gap-1 rounded-lg border bg-card p-3 text-left transition hover:border-primary/60 hover:shadow-sm"
            >
              <span className="flex items-center gap-2 font-medium text-sm">
                <ServerIcon className="size-4 text-muted-foreground" /> {tf(`mcp.preset.${p.name}.title`, p.title)}
              </span>
              {/* 说明里的 "nmap/sqlmap/…" 是不可断长串：不强制可断会把预设卡撑出内容区 */}
              <span className="line-clamp-2 text-muted-foreground text-xs leading-relaxed [overflow-wrap:anywhere]">
                {tf(`mcp.preset.${p.name}.desc`, p.description)}
              </span>
              {p.requires ? (
                <span className="text-[11px] text-muted-foreground/80">
                  {tf(`mcp.preset.${p.name}.requires`, p.requires)}
                </span>
              ) : null}
              {p.tools?.length ? (
                <span className="text-[11px] text-muted-foreground/80">官方工具 {p.tools.length} 个</span>
              ) : null}
            </button>
          ))}
        </div>
      </div>

      {/* 1024 下四列每卡不到 210px，放不下标题行；四列从 xl 起 */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <button
          type="button"
          onClick={openAdd}
          className="flex min-h-[116px] flex-col items-center justify-center gap-2 rounded-xl border border-foreground/70 border-dashed text-foreground/70 transition hover:bg-muted/60 hover:shadow-sm"
        >
          <PlusIcon className="size-6" />
          <span className="text-sm">{t("mcp.add")}</span>
        </button>

        {servers.map((s) => (
          <Card
            key={s.id}
            onClick={() => openEdit(s)}
            className="cursor-pointer gap-3 transition hover:border-primary/60 hover:shadow-sm"
          >
            <CardHeader>
              {/* 标题行可换行：此前不换行，窄卡里右端的开关和删除被卡片 overflow-hidden 切掉 */}
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <ServerIcon className="size-4 shrink-0 text-muted-foreground" />
                <CardTitle className="min-w-0 flex-[1_1_6rem] truncate text-base">{s.name}</CardTitle>
                <Badge variant="outline" className="uppercase">
                  {s.transport}
                </Badge>
                <McpHealthBadge server={s} />
                <div className="ml-auto flex shrink-0 items-center gap-2" onClick={(e) => e.stopPropagation()}>
                  <Switch checked={s.enabled} onCheckedChange={() => toggleEnabled(s)} aria-label="启用" />
                  <Button size="icon" variant="outline" aria-label="删除" onClick={() => setPendingDelete(s)}>
                    <Trash2Icon className="text-destructive" />
                  </Button>
                </div>
              </div>
            </CardHeader>
            <CardContent className="grid gap-3">
              <p className="flex flex-wrap items-center gap-2 text-muted-foreground text-sm">
                {mcpToolCount(s) > 0
                  ? tf("mcp.toolsN", "{n} 个工具", { n: mcpToolCount(s) })
                  : tf("mcp.noTools", "尚未发现工具")}
                {s.tools_changed ? (
                  <Badge
                    variant="outline"
                    className="border-warning/50 text-warning"
                    title={s.tools_hash_at || "工具描述与上次发现不同"}
                  >
                    描述已变更
                  </Badge>
                ) : null}
                {(s.tools_suspicious ?? 0) > 0 ? (
                  <Badge variant="destructive" title="工具描述命中提示注入话术；只告警，不自动禁用">
                    疑似注入 {s.tools_suspicious}
                  </Badge>
                ) : null}
              </p>
              {s.enabled && s.last_ok === false && s.last_error ? (
                <p className="line-clamp-2 break-all text-destructive text-xs" title={s.last_error}>
                  {s.last_error}
                </p>
              ) : null}
              <div className="grid gap-2" onClick={(e) => e.stopPropagation()}>
                <span className="text-muted-foreground text-xs">{t("mcp.visibility")}</span>
                <div className="flex flex-wrap gap-x-4 gap-y-2">
                  {agents.map((a) => (
                    <label key={a.key} className="flex items-center gap-2 text-sm">
                      <Checkbox
                        checked={(visibility[s.id] ?? []).includes(a.id)}
                        onCheckedChange={() => toggleVisibility(s.id, a.id, a.name)}
                      />
                      {a.name}
                    </label>
                  ))}
                </div>
              </div>
            </CardContent>
          </Card>
        ))}
      </div>

      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent side="right" className="w-full data-[side=right]:sm:max-w-lg">
          <SheetHeader>
            <SheetTitle>{editing ? editing.name : t("mcp.addServer")}</SheetTitle>
            <SheetDescription>stdio（本地起进程）或 http（远程 Streamable HTTP）</SheetDescription>
          </SheetHeader>

          {editing ? (
            <Tabs
              value={tab}
              onValueChange={(v) => setTab(v as "config" | "tools")}
              className="flex min-h-0 flex-1 flex-col px-4"
            >
              <TabsList>
                <TabsTrigger value="config">配置</TabsTrigger>
                <TabsTrigger value="tools">工具列表{tools.length ? `（${tools.length}）` : ""}</TabsTrigger>
              </TabsList>
              <TabsContent value="config" className="min-h-0 flex-1 overflow-y-auto">
                {renderForm()}
                <div className="flex gap-2 pt-2 pb-6">
                  <SaveButton action={saveAction} label="保存" />
                </div>
              </TabsContent>
              <TabsContent value="tools" className="min-h-0 flex-1 overflow-y-auto">
                {renderTools()}
              </TabsContent>
            </Tabs>
          ) : (
            <div className="flex min-h-0 flex-1 flex-col overflow-y-auto px-4">
              {renderForm()}
              <div className="pt-2 pb-6">
                <SaveButton
                  action={saveAction}
                  label={
                    <>
                      <PlusIcon /> 添加
                    </>
                  }
                  successLabel="已添加"
                />
              </div>
            </div>
          )}
        </SheetContent>
      </Sheet>

      {/* ── 删除二次确认 ── */}
      <AlertDialog
        open={!!pendingDelete}
        onOpenChange={(o) => {
          if (!o) setPendingDelete(null);
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>删除 MCP 服务器「{pendingDelete?.name}」？</AlertDialogTitle>
            <AlertDialogDescription>
              将移除该服务器及其全部工具发现结果；引用其工具的 Agent 会立即失去这些工具。此操作不可撤销。
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deleting}>取消</AlertDialogCancel>
            <AlertDialogAction
              disabled={deleting}
              onClick={(e) => {
                e.preventDefault();
                if (pendingDelete) void removeServer(pendingDelete);
              }}
            >
              {deleting ? "删除中…" : "删除"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
