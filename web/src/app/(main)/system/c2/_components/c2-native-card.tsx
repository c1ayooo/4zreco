"use client";

import * as React from "react";

import {
  CheckIcon,
  CopyIcon,
  DownloadIcon,
  KeyRoundIcon,
  MonitorIcon,
  PlayIcon,
  PlusIcon,
  RefreshCwIcon,
  SendIcon,
  SquareIcon,
  TerminalIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react";
import { toast } from "sonner";

import { Note } from "@/components/forms/note";
import { AttemptProvider, hasFieldErrors, useAttempt, ValidatedField } from "@/components/forms/validated-field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { useConfirm } from "@/components/ui/confirm-dialog";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import { useT } from "@/lib/i18n/i18n-provider";
import type { C2NativeEvent, C2NativeListener, C2NativeSession, C2NativeTask } from "@/lib/types";

// 原生 C2（脚本植入体）：HTTP Beacon 监听器 + HMAC 注册 + AES-GCM 会话。
// 公开版审批边界：植入体注册落 pending，必须人工批准才 online；拒绝是终态。

// 列表里统一用中文状态；未知值原样透出（后端新增状态时不会显示空白）。
const C2_STATUS_LABEL: Record<string, string> = {
  running: "运行中",
  stopped: "已停止",
  error: "异常",
  pending: "待审批",
  online: "在线",
  offline: "离线",
  rejected: "已拒绝",
  delivered: "已下发",
  done: "完成",
  failed: "失败",
  cancelled: "已取消",
  approved: "已批准",
  required: "待审批",
};
const c2Label = (s: string) => C2_STATUS_LABEL[s] ?? s;

const sessionBadgeVariant = (s: string) =>
  s === "online" ? "default" : s === "pending" ? "outline" : s === "rejected" ? "destructive" : "secondary";

export function C2NativeCard() {
  const { t, tf } = useT();
  const confirm = useConfirm();
  const [listeners, setListeners] = React.useState<C2NativeListener[]>([]);
  const [sessions, setSessions] = React.useState<C2NativeSession[]>([]);
  const [selectedListener, setSelectedListener] = React.useState<number | null>(null);
  const [selectedSession, setSelectedSession] = React.useState<C2NativeSession | null>(null);
  const [tasks, setTasks] = React.useState<C2NativeTask[]>([]);
  const [events, setEvents] = React.useState<C2NativeEvent[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [createOpen, setCreateOpen] = React.useState(false);
  const [creating, setCreating] = React.useState(false);
  const [form, setForm] = React.useState({ task_id: "", name: "", bind_host: "127.0.0.1", port: "", base_url: "" });
  const [payloadFor, setPayloadFor] = React.useState<C2NativeListener | null>(null);
  const [payloadForm, setPayloadForm] = React.useState({ os: "linux", format: "python", ttl: "1440" });
  const [payloadBusy, setPayloadBusy] = React.useState(false);
  const [script, setScript] = React.useState("");
  const [command, setCommand] = React.useState("");
  const [requireApproval, setRequireApproval] = React.useState(false);
  const [running, setRunning] = React.useState(false);
  const [approving, setApproving] = React.useState<number | null>(null);
  // 「新建监听器」对话框的必填校验 attempt 标记。
  const createAttempt = useAttempt();

  const load = React.useCallback(async () => {
    setLoading(true);
    try {
      const r = await api.c2NativeListeners();
      setListeners(r.listeners);
      const s = await api.c2NativeSessions({ listener_id: selectedListener ?? undefined });
      setSessions(s.sessions);
      if (selectedListener) {
        const e = await api.c2NativeEvents(selectedListener);
        setEvents(e.events);
      } else {
        setEvents([]);
      }
    } catch (e) {
      toast.error(`加载原生 C2 失败：${String(e)}`);
    } finally {
      setLoading(false);
    }
  }, [selectedListener]);

  React.useEffect(() => {
    void load();
  }, [load]);

  // 监听器状态/会话/事件在变（目标回连随时进来），8s 轮询与页面同节奏。
  React.useEffect(() => {
    const t = window.setInterval(() => void load(), 8000);
    return () => window.clearInterval(t);
  }, [load]);

  const loadTasks = React.useCallback(async (sessionId: number) => {
    try {
      const r = await api.c2NativeTasks(sessionId);
      setTasks(r.tasks);
    } catch (e) {
      toast.error(`读取任务失败：${String(e)}`);
    }
  }, []);

  React.useEffect(() => {
    if (!selectedSession) return;
    void loadTasks(selectedSession.id);
    const t = window.setInterval(() => void loadTasks(selectedSession.id), 5000);
    return () => window.clearInterval(t);
  }, [selectedSession, loadTasks]);

  // 「新建监听器」表单校验：任务 ID/端口/基地址必填；端口须为 1024-65535 的整数
  // （低端口绑定为特权操作）。缺省错误内联展示。
  const createTaskIdError = Number(form.task_id) > 0 ? null : "必填";
  const createPortError = (() => {
    if (form.port.trim() === "") return "必填";
    const p = Number(form.port);
    return Number.isInteger(p) && p >= 1024 && p <= 65535 ? null : "需为 1024-65535 的整数";
  })();
  const createBaseUrlError = form.base_url.trim() ? null : "必填";

  const create = async () => {
    createAttempt.markAttempted();
    if (hasFieldErrors({ task: createTaskIdError, port: createPortError, baseUrl: createBaseUrlError })) return;
    const taskId = Number(form.task_id);
    const port = Number(form.port);
    setCreating(true);
    try {
      await api.c2NativeCreateListener({
        task_id: taskId,
        name: form.name || undefined,
        kind: "http",
        bind_host: form.bind_host,
        port,
        base_url: form.base_url.trim(),
      });
      toast.success("监听器已创建并启动");
      setCreateOpen(false);
      setForm({ task_id: "", name: "", bind_host: "127.0.0.1", port: "", base_url: "" });
      void load();
    } catch (e) {
      toast.error(`创建失败：${String(e)}`);
    } finally {
      setCreating(false);
    }
  };

  const toggle = async (l: C2NativeListener) => {
    try {
      if (l.status === "running") await api.c2NativeStop(l.id);
      else await api.c2NativeStart(l.id);
      void load();
    } catch (e) {
      toast.error(`操作失败：${String(e)}`);
    }
  };

  const remove = async (l: C2NativeListener) => {
    const ok = await confirm({
      title: `删除监听器「${l.name}」？`,
      description: "已上线会话与任务历史会一并删除。",
      confirmText: "删除",
      destructive: true,
    });
    if (!ok) return;
    try {
      await api.c2NativeDelete(l.id);
      if (selectedListener === l.id) setSelectedListener(null);
      void load();
    } catch (e) {
      toast.error(`删除失败：${String(e)}`);
    }
  };

  const generate = async () => {
    if (!payloadFor) return;
    setPayloadBusy(true);
    try {
      const r = await api.c2NativePayload(payloadFor.id, {
        os: payloadForm.os,
        format: payloadForm.format,
        ttl_minutes: Number(payloadForm.ttl) || 1440,
      });
      setScript(r.script);
      toast.success("载荷已生成（脚本只显示这一次）");
    } catch (e) {
      toast.error(`生成失败：${String(e)}`);
    } finally {
      setPayloadBusy(false);
    }
  };

  // 会话审批：批准=放行上线（才能下发任务）；拒绝=终态（密钥丢弃）。
  const decideSession = async (s: C2NativeSession, approve: boolean) => {
    setApproving(s.id);
    try {
      await api.c2NativeApproveSession(s.id, approve);
      toast.success(approve ? `会话 #${s.id} 已批准上线` : `会话 #${s.id} 已拒绝（终态）`);
      if (selectedSession?.id === s.id && !approve) setSelectedSession(null);
      void load();
    } catch (e) {
      toast.error(`审批失败：${String(e)}`);
    } finally {
      setApproving(null);
    }
  };

  const run = async () => {
    if (!selectedSession || !command.trim()) return;
    setRunning(true);
    try {
      await api.c2NativeRun(selectedSession.id, command.trim(), requireApproval);
      setCommand("");
      toast.success(requireApproval ? "任务已入队，等待审批" : "任务已下发");
      void loadTasks(selectedSession.id);
    } catch (e) {
      toast.error(`下发失败：${String(e)}`);
    } finally {
      setRunning(false);
    }
  };

  const statusBadge = (s: string) => (
    <Badge
      variant={
        s === "running" || s === "online"
          ? "default"
          : s === "error" || s === "rejected"
            ? "destructive"
            : s === "pending"
              ? "outline"
              : "secondary"
      }
    >
      {c2Label(s)}
    </Badge>
  );

  const visibleSessions = selectedListener ? sessions.filter((s) => s.listener_id === selectedListener) : sessions;
  const pendingCount = visibleSessions.filter((s) => s.status === "pending").length;

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
        <div>
          <CardTitle className="flex items-center gap-2">
            <TerminalIcon aria-hidden="true" className="size-4 text-muted-foreground" /> {t("c2n.title")}
          </CardTitle>
          <p className="mt-1 text-muted-foreground text-xs">
            HTTP Beacon 监听器 + 脚本植入体（PowerShell 7 / Python）。植入体注册后必须人工审批才会上线；拒绝为终态。
          </p>
          <Note className="mt-1.5">
            <p>base_url 是植入体实际回连的地址（反代/TLS 终止后的地址），需目标可达；公网端口自行放行。</p>
          </Note>
        </div>
        <div className="flex gap-2">
          <Button variant="outline" size="icon" onClick={() => void load()} disabled={loading}>
            <RefreshCwIcon className={loading ? "size-4 motion-safe:animate-spin" : "size-4"} />
          </Button>
          <Button onClick={() => setCreateOpen(true)}>
            <PlusIcon className="size-4" /> {t("c2n.new")}
          </Button>
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        <Table className="w-full table-fixed">
          <TableHeader>
            <TableRow>
              <TableHead className="w-28">{t("tasks.table.name")}</TableHead>
              <TableHead className="w-40">{t("c2n.addr")}</TableHead>
              <TableHead className="w-24">{t("common.status")}</TableHead>
              <TableHead className="w-28">{t("c2n.onlineSessions")}</TableHead>
              <TableHead className="w-auto">{t("c2n.baseUrl")}</TableHead>
              <TableHead className="w-40 text-right">{t("common.actions")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {listeners.length === 0 && (
              <TableRow>
                <TableCell colSpan={6} className="py-8 text-center text-muted-foreground text-sm">
                  {loading ? t("common.loading") : t("c2n.empty")}
                </TableCell>
              </TableRow>
            )}
            {listeners.map((l) => {
              const online = sessions.filter((s) => s.listener_id === l.id && s.status === "online").length;
              const waiting = sessions.filter((s) => s.listener_id === l.id && s.status === "pending").length;
              return (
                <TableRow key={l.id} className={selectedListener === l.id ? "bg-muted/50" : ""}>
                  <TableCell className="text-xs">
                    <button
                      className="truncate font-medium hover:underline"
                      onClick={() => {
                        setSelectedListener(l.id);
                        setSelectedSession(null);
                      }}
                    >
                      {l.name}
                    </button>
                    <div className="text-[11px] text-muted-foreground">
                      #{l.id} · 任务 {l.task_id}
                    </div>
                  </TableCell>
                  <TableCell className="font-mono text-xs">
                    {l.bind_host}:{l.port}
                  </TableCell>
                  <TableCell>{statusBadge(l.status)}</TableCell>
                  <TableCell className="text-xs">
                    {online}
                    {waiting > 0 && (
                      <span className="text-muted-foreground">（{t("c2n.pendingN", { n: waiting })}）</span>
                    )}
                  </TableCell>
                  <TableCell className="truncate font-mono text-xs" title={l.base_url}>
                    {l.base_url || "—"}
                  </TableCell>
                  <TableCell className="text-right">
                    <div className="flex justify-end gap-1">
                      <Button
                        variant="ghost"
                        size="icon"
                        title={l.status === "running" ? "停止" : "启动"}
                        onClick={() => void toggle(l)}
                      >
                        {l.status === "running" ? <SquareIcon className="size-4" /> : <PlayIcon className="size-4" />}
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        title="生成载荷"
                        onClick={() => {
                          setPayloadFor(l);
                          setScript("");
                        }}
                      >
                        <KeyRoundIcon className="size-4" />
                      </Button>
                      <Button variant="ghost" size="icon" title="删除" onClick={() => void remove(l)}>
                        <Trash2Icon className="size-4 text-destructive" />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>

        <div className="grid gap-3 lg:grid-cols-2">
          <div className="rounded-lg border">
            <div className="flex items-center justify-between border-b px-3 py-2 font-medium text-xs">
              <span className="flex items-center gap-1">
                <MonitorIcon className="size-3.5" /> {t("c2n.sessions")}（{visibleSessions.length}
                {pendingCount > 0 && <>，{t("c2n.pendingN", { n: pendingCount })}</>}）
              </span>
              <span className="text-muted-foreground">
                {selectedListener ? t("c2n.pickedListener") : t("c2n.allListeners")}
              </span>
            </div>
            <div className="max-h-72 overflow-auto">
              {visibleSessions.length === 0 && (
                <p className="p-3 text-muted-foreground text-xs">{t("c2n.noSessions")}</p>
              )}
              {visibleSessions.map((s) => (
                <div
                  key={s.id}
                  className={`flex items-center gap-2 border-b px-3 py-2 text-xs last:border-0 ${
                    selectedSession?.id === s.id ? "bg-muted/60" : ""
                  }`}
                >
                  <button
                    className="flex min-w-0 flex-1 items-center gap-2 text-left"
                    onClick={() => setSelectedSession(s)}
                  >
                    <Badge variant={sessionBadgeVariant(s.status)} className="shrink-0">
                      {c2Label(s.status)}
                    </Badge>
                    <span className="min-w-0 flex-1 truncate" title={`${s.username}@${s.host}`}>
                      {s.username}@{s.host}
                    </span>
                    <span className="shrink-0 text-[11px] text-muted-foreground">
                      {s.os}/{s.arch}
                    </span>
                    <span className="shrink-0 font-mono text-[11px] text-muted-foreground" title={s.remote_addr}>
                      {s.remote_addr}
                    </span>
                  </button>
                  {s.status === "pending" && (
                    <span className="flex shrink-0 gap-1">
                      <Button
                        size="sm"
                        className="h-6 px-2"
                        disabled={approving === s.id}
                        title="批准上线（之后才能下发任务）"
                        onClick={() => void decideSession(s, true)}
                      >
                        <CheckIcon className="size-3" /> {t("assets.approve")}
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        className="h-6 px-2 text-destructive"
                        disabled={approving === s.id}
                        title="拒绝（终态，密钥丢弃）"
                        onClick={() => void decideSession(s, false)}
                      >
                        <XIcon className="size-3" /> {t("assets.reject")}
                      </Button>
                    </span>
                  )}
                </div>
              ))}
            </div>
          </div>

          <div className="rounded-lg border">
            <div className="flex items-center justify-between border-b px-3 py-2 font-medium text-xs">
              <span>{t("c2n.taskConsole")}</span>
              <span className="text-muted-foreground">
                {selectedSession
                  ? `${selectedSession.username}@${selectedSession.host}（${c2Label(selectedSession.status)}）`
                  : "未选择会话"}
              </span>
            </div>
            <div className="max-h-56 space-y-2 overflow-auto p-3">
              {tasks.length === 0 && (
                <p className="text-muted-foreground text-xs">
                  {selectedSession
                    ? selectedSession.status === "online"
                      ? tf("c2n.noTasks", "暂无任务")
                      : tf("c2n.sessionNotOnline", "会话：只有「在线」会话能下发任务")
                    : t("c2n.pickSession")}
                </p>
              )}
              {[...tasks].reverse().map((t) => (
                <div key={t.id} className="rounded-md bg-surface-2/40 p-2 text-xs">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Badge variant="outline" className="font-mono">
                      #{t.id}
                    </Badge>
                    <Badge
                      variant={t.status === "done" ? "default" : t.status === "failed" ? "destructive" : "secondary"}
                    >
                      {c2Label(t.status)}
                    </Badge>
                    {t.approval_status !== "approved" && (
                      <Badge variant={t.approval_status === "rejected" ? "destructive" : "outline"}>
                        审批：{c2Label(t.approval_status)}
                      </Badge>
                    )}
                    <code className="min-w-0 flex-1 truncate font-mono">{t.command}</code>
                    {t.approval_status === "required" && t.status === "pending" && (
                      <>
                        <Button
                          size="sm"
                          className="h-6 px-2"
                          onClick={() => {
                            const sid = selectedSession?.id;
                            if (sid == null) return;
                            void api.c2NativeApprove(t.id, true).then(() => loadTasks(sid));
                          }}
                        >
                          批准
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          className="h-6 px-2"
                          onClick={() => {
                            const sid = selectedSession?.id;
                            if (sid == null) return;
                            void api.c2NativeApprove(t.id, false).then(() => loadTasks(sid));
                          }}
                        >
                          拒绝
                        </Button>
                      </>
                    )}
                  </div>
                  {t.output && (
                    <pre className="mt-1 max-h-32 overflow-auto whitespace-pre-wrap break-words">{t.output}</pre>
                  )}
                  {t.error && <p className="mt-1 text-destructive">{t.error}</p>}
                </div>
              ))}
            </div>
            <div className="border-t p-3">
              <div className="flex gap-2">
                <Input
                  value={command}
                  onChange={(e) => setCommand(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && !e.shiftKey) {
                      e.preventDefault();
                      void run();
                    }
                  }}
                  placeholder={
                    selectedSession && selectedSession.status === "online" ? "id / whoami" : "先选择一条在线会话"
                  }
                  disabled={selectedSession?.status !== "online"}
                  className="font-mono text-xs"
                />
                <Button
                  onClick={() => void run()}
                  disabled={selectedSession?.status !== "online" || !command.trim() || running}
                >
                  <SendIcon className="size-4" /> {t("c2n.dispatch")}
                </Button>
              </div>
              <div className="mt-1 flex items-center gap-2 text-muted-foreground text-xs">
                <Checkbox
                  id="c2n-require-approval"
                  checked={requireApproval}
                  onCheckedChange={(v) => setRequireApproval(v === true)}
                />
                <Label htmlFor="c2n-require-approval" className="font-normal text-muted-foreground text-xs">
                  {t("c2n.approveFirst")}
                </Label>
              </div>
            </div>
          </div>
        </div>

        {selectedListener && events.length > 0 && (
          <div className="rounded-lg border">
            <div className="border-b px-3 py-2 font-medium text-xs">{t("c2n.events")}</div>
            <div className="max-h-40 overflow-auto p-3 text-xs">
              {events.map((e) => (
                <div key={e.id} className="flex gap-2 border-b py-1 last:border-0">
                  <span className="shrink-0 text-muted-foreground">
                    {new Date(e.created_at).toLocaleTimeString("zh-CN")}
                  </span>
                  <Badge variant={e.level === "error" ? "destructive" : "outline"} className="h-5 shrink-0">
                    {e.category || e.level}
                  </Badge>
                  <span className="min-w-0 break-words">{e.message}</span>
                </div>
              ))}
            </div>
          </div>
        )}
      </CardContent>

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>新建原生 C2 监听器</DialogTitle>
            <DialogDescription>
              监听器在本机端口启动；base_url 是植入体实际回连的地址（反代/TLS 终止后的地址）。植入体上线后需人工审批。
            </DialogDescription>
          </DialogHeader>
          <AttemptProvider attempted={createAttempt.attempted}>
            <div className="grid gap-3">
              <div className="grid grid-cols-2 gap-3">
                <ValidatedField label="任务 ID" error={createTaskIdError} className="space-y-1.5">
                  <Input
                    value={form.task_id}
                    onChange={(e) => setForm({ ...form, task_id: e.target.value })}
                    placeholder="必填"
                    aria-invalid={createTaskIdError ? true : undefined}
                  />
                </ValidatedField>
                <div className="space-y-1.5">
                  <Label>名称</Label>
                  <Input
                    value={form.name}
                    onChange={(e) => setForm({ ...form, name: e.target.value })}
                    placeholder="可空"
                  />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1.5">
                  <Label>绑定地址</Label>
                  <Input value={form.bind_host} onChange={(e) => setForm({ ...form, bind_host: e.target.value })} />
                </div>
                <ValidatedField label="端口" error={createPortError} className="space-y-1.5">
                  <Input
                    value={form.port}
                    onChange={(e) => setForm({ ...form, port: e.target.value })}
                    placeholder="1024-65535"
                    inputMode="numeric"
                    aria-invalid={createPortError ? true : undefined}
                  />
                </ValidatedField>
              </div>
              <ValidatedField label="回连基地址（base_url）" error={createBaseUrlError} className="space-y-1.5">
                <Input
                  value={form.base_url}
                  onChange={(e) => setForm({ ...form, base_url: e.target.value })}
                  placeholder="https://c2.example.com:8443"
                  className="font-mono text-xs"
                  aria-invalid={createBaseUrlError ? true : undefined}
                />
              </ValidatedField>
            </div>
          </AttemptProvider>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button onClick={() => void create()} disabled={creating} loading={creating} loadingLabel="创建中…">
              创建并启动
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={!!payloadFor} onOpenChange={(o) => !o && setPayloadFor(null)}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>生成载荷 · {payloadFor?.name}</DialogTitle>
            <DialogDescription>
              脚本含 bootstrap secret，只显示这一次；请立即投递或保存，不要粘贴到日志/聊天。
            </DialogDescription>
          </DialogHeader>
          <div className="flex flex-wrap items-end gap-2">
            <div className="space-y-1.5">
              <Label>目标系统</Label>
              <Select
                value={payloadForm.os}
                onValueChange={(v) =>
                  setPayloadForm({ ...payloadForm, os: v, format: v === "windows" ? "powershell" : "python" })
                }
              >
                <SelectTrigger className="w-32">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="linux">Linux</SelectItem>
                  <SelectItem value="windows">Windows</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label>格式</Label>
              <Select value={payloadForm.format} onValueChange={(v) => setPayloadForm({ ...payloadForm, format: v })}>
                <SelectTrigger className="w-36">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="python">Python</SelectItem>
                  <SelectItem value="powershell">PowerShell 7</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-1.5">
              <Label>有效期（分钟）</Label>
              <Input
                className="w-28"
                value={payloadForm.ttl}
                onChange={(e) => setPayloadForm({ ...payloadForm, ttl: e.target.value })}
              />
            </div>
            <Button onClick={() => void generate()} disabled={payloadBusy} loading={payloadBusy} loadingLabel="生成中…">
              生成
            </Button>
          </div>
          {script && (
            <>
              <Textarea readOnly value={script} rows={14} className="font-mono text-[11px]" />
              <div className="flex justify-end gap-2">
                <Button
                  variant="outline"
                  onClick={() => void navigator.clipboard.writeText(script).then(() => toast.success("已复制"))}
                >
                  <CopyIcon className="size-4" /> 复制
                </Button>
                <Button
                  variant="outline"
                  onClick={() => {
                    const blob = new Blob([script], { type: "text/plain" });
                    const a = document.createElement("a");
                    a.href = URL.createObjectURL(blob);
                    a.download = payloadForm.os === "windows" ? "update.ps1" : "update.py";
                    a.click();
                    URL.revokeObjectURL(a.href);
                  }}
                >
                  <DownloadIcon className="size-4" /> 下载
                </Button>
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>
    </Card>
  );
}
