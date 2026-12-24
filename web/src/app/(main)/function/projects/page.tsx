"use client";

import * as React from "react";

import { useRouter } from "next/navigation";

import {
  FolderKanbanIcon,
  ListTodoIcon,
  MessageSquareIcon,
  PencilIcon,
  PlusIcon,
  TargetIcon,
  Trash2Icon,
} from "lucide-react";
import { toast } from "sonner";

import { SaveButton, useSaveAction } from "@/components/forms/save-button";
import { AttemptProvider, useAttempt, ValidatedField } from "@/components/forms/validated-field";
import { ScopeTextEditor } from "@/components/scope-text-editor";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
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
import { Card } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import { parseCompanyScopeText } from "@/lib/company-scope";
import { useT } from "@/lib/i18n/i18n-provider";
import type { Project, ProjectScope } from "@/lib/types";
import { cn } from "@/lib/utils";
import { useProjectStore } from "@/stores/project/project-provider";

const MAX_NAME_RUNES = 120; // 与服务端上限一致

// 项目管理：项目 = 任务/对话的归属主轴。项目范围是组织定义；在该项目下建任务时
// 种入任务的初始范围。删除项目会级联删除挂在下面的任务与对话。
export default function ProjectsPage() {
  const { tf } = useT();
  const router = useRouter();
  const setProject = useProjectStore((s) => s.setProject);
  const reloadProjects = useProjectStore((s) => s.reloadProjects);
  const currentProjectId = useProjectStore((s) => s.projectId);

  const [list, setList] = React.useState<Project[]>([]);
  const [loaded, setLoaded] = React.useState(false);
  const [loadError, setLoadError] = React.useState("");
  // create/edit 弹窗：undefined 关闭；null 新建；否则编辑
  const [editTarget, setEditTarget] = React.useState<Project | null | undefined>(undefined);
  const [name, setName] = React.useState("");
  const [description, setDescription] = React.useState("");
  const [archived, setArchived] = React.useState(false);
  // 实时校验：名称超长 inline 提示（首次失焦或保存尝试后浮现），保存按钮走统一 SaveButton。
  const attempt = useAttempt();
  // 范围弹窗
  const [scopeTarget, setScopeTarget] = React.useState<Project | null>(null);
  const [scopeText, setScopeText] = React.useState("");
  const [scopeReason, setScopeReason] = React.useState("");
  const [scopeBusy, setScopeBusy] = React.useState(false);
  // 删除确认
  const [deleteTarget, setDeleteTarget] = React.useState<Project | null>(null);
  const [deleting, setDeleting] = React.useState(false);

  const load = React.useCallback(async () => {
    setLoadError("");
    try {
      const [projects] = await Promise.all([api.projects(), reloadProjects()]);
      setList(projects);
    } catch (e) {
      setLoadError((e as Error).message);
    } finally {
      setLoaded(true);
    }
  }, [reloadProjects]);

  React.useEffect(() => {
    void load();
  }, [load]);

  // 仅写稳定的 setState，useCallback([]) 保证深链 effect 只在挂载时跑一次。
  const openCreate = React.useCallback(() => {
    setName("");
    setDescription("");
    setArchived(false);
    setEditTarget(null);
  }, []);

  // ?create=1 深链（切换器/任务页引导）直接打开新建弹窗；用掉即清。
  React.useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    if (params.get("create") !== "1") return;
    openCreate();
    params.delete("create");
    const rest = params.toString();
    window.history.replaceState(null, "", `${window.location.pathname}${rest ? `?${rest}` : ""}`);
  }, [openCreate]);

  // 点卡片 = 切到该项目并去任务页（与顶栏切换器同一条路：写全局 store + 深链对齐）。
  function switchTo(id: number) {
    setProject(id);
    void router.push(`/function/tasks?project_id=${id}`);
  }

  // 在该项目下新建任务 = 切到该项目并直接拉起任务页的创建面板。
  function newTaskIn(id: number) {
    setProject(id);
    void router.push(`/function/tasks?create=1&project_id=${id}`);
  }

  // 名称超长 = 唯一的 inline 校验字段；空名由保存按钮 disabled 挡住。
  const nameError =
    name.trim() && [...name.trim()].length > MAX_NAME_RUNES
      ? tf("projects.nameTooLong", "项目名称最多 {n} 个字符", { n: MAX_NAME_RUNES })
      : null;

  // 校验失败：标记 attempt（错误浮现）并抛哨兵，SaveButton 不进入成功态；
  // 服务端失败 toast 后 rethrow。
  const save = React.useCallback(async () => {
    const trimmed = name.trim();
    if (!trimmed || editTarget === undefined) return;
    if (nameError) {
      attempt.markAttempted();
      throw new Error("invalid");
    }
    try {
      if (editTarget === null) {
        const created = await api.createProject(trimmed, description.trim());
        toast.success(tf("projects.created", "项目「{name}」已创建", { name: created.name }));
        setProject(created.id);
      } else {
        await api.updateProject(editTarget.id, {
          name: trimmed,
          description: description.trim(),
          status: archived ? "archived" : "active",
        });
        toast.success(tf("projects.saved", "项目已保存"));
      }
      setEditTarget(undefined);
      await load();
    } catch (e) {
      toast.error(tf("projects.saveFailed", "保存失败：{message}", { message: (e as Error).message }));
      throw e;
    }
  }, [attempt.markAttempted, archived, description, editTarget, load, name, nameError, setProject, tf]);
  const saveAction = useSaveAction(save);

  async function addScope() {
    if (!scopeTarget || !scopeText.trim() || scopeBusy) return;
    setScopeBusy(true);
    try {
      const r = await api.addProjectScope(scopeTarget.id, scopeText, scopeReason.trim());
      const problems = [...r.errors];
      if (r.added === 0 && problems.length === 0)
        problems.push(tf("projects.scopeNoNew", "没有新增规则（可能全部与已有规则重复）"));
      const summary =
        tf("projects.scopeAppended", "新增 {added} 条范围规则", { added: r.added }) +
        (r.skipped ? tf("projects.scopeSkipped", "，跳过重复 {n} 条", { n: r.skipped }) : "");
      if (problems.length > 0) toast.warning(summary, { description: problems.slice(0, 4).join("\n") });
      else toast.success(summary);
      setScopeText("");
      setScopeReason("");
      setScopeTarget(r.project);
      await load();
    } catch (e) {
      toast.error(tf("projects.scopeAppendFailed", "保存范围失败：{message}", { message: (e as Error).message }));
    } finally {
      setScopeBusy(false);
    }
  }

  async function removeScope(rule: ProjectScope) {
    if (!scopeTarget) return;
    try {
      await api.deleteProjectScope(scopeTarget.id, rule.id);
      setScopeTarget({ ...scopeTarget, scope: scopeTarget.scope.filter((x) => x.id !== rule.id) });
      await load();
    } catch (e) {
      toast.error(tf("projects.scopeRemoveFailed", "删除失败：{message}", { message: (e as Error).message }));
    }
  }

  async function removeProject() {
    if (!deleteTarget || deleting) return;
    const target = deleteTarget;
    setDeleting(true);
    try {
      const r = await api.deleteProject(target.id);
      const summary = tf("projects.deleted", "项目「{name}」已删除，{tasks} 个任务与 {conversations} 个对话一并删除", {
        name: target.name,
        tasks: r.tasks_deleted,
        conversations: r.conversations_deleted,
      });
      if (r.cleanup_warning) {
        toast.warning(`${summary}；${tf("projects.cleanupWarning", "部分外部数据清理未完成")}：${r.cleanup_warning}`);
      } else {
        toast.success(summary);
      }
      setDeleteTarget(null);
      await load();
    } catch (e) {
      toast.error(tf("projects.deleteFailed", "删除失败：{message}", { message: (e as Error).message }));
    } finally {
      setDeleting(false);
    }
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="font-semibold text-xl tracking-tight">{tf("projects.title", "项目")}</h1>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            className="h-8"
            onClick={() => void router.push("/function/tasks?create=1")}
          >
            <ListTodoIcon className="size-3.5" /> {tf("projects.newTask", "新建任务")}
          </Button>
          <Button size="sm" className="h-8" onClick={openCreate}>
            <PlusIcon className="size-3.5" /> {tf("projects.new", "新建项目")}
          </Button>
        </div>
      </div>

      {!loaded ? (
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {Array.from({ length: 6 }, (_, i) => (
            <Skeleton key={i} className="h-36 rounded-xl" />
          ))}
        </div>
      ) : loadError ? (
        <Alert variant="destructive">
          <AlertTitle>{tf("projects.loadFailed", "加载项目失败")}</AlertTitle>
          <AlertDescription className="flex flex-wrap items-center justify-between gap-2">
            <span>{loadError}</span>
            <Button variant="outline" size="sm" className="h-8" onClick={() => void load()}>
              {tf("projects.retry", "重试")}
            </Button>
          </AlertDescription>
        </Alert>
      ) : list.length === 0 ? (
        <Empty className="border border-dashed">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <FolderKanbanIcon />
            </EmptyMedia>
            <EmptyTitle>{tf("projects.emptyTitle", "还没有项目")}</EmptyTitle>
            <EmptyDescription>{tf("projects.emptyDesc", "新建项目后，任务和对话都归属到项目下。")}</EmptyDescription>
          </EmptyHeader>
          <Button size="sm" className="h-8" onClick={openCreate}>
            <PlusIcon className="size-3.5" /> {tf("projects.new", "新建项目")}
          </Button>
        </Empty>
      ) : (
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {list.map((p) => (
            <Card
              key={p.id}
              className={cn(
                "relative gap-2 p-4 transition-colors hover:bg-accent/50",
                p.id === currentProjectId && "border-primary/50",
              )}
            >
              <div className="flex min-w-0 items-center gap-2">
                {/* 标题按钮的伪元素铺满整张卡片：整卡可点，同时只暴露一个真实的按钮给键盘与读屏器 */}
                <button
                  type="button"
                  onClick={() => switchTo(p.id)}
                  title={tf("projects.switchTo", "切换到此项目")}
                  className="after:absolute after:inset-0 after:content-[''] focus-visible:outline-none focus-visible:after:rounded-xl focus-visible:after:ring-2 focus-visible:after:ring-ring/50"
                >
                  <span className="block max-w-full truncate text-left font-medium">{p.name}</span>
                </button>
                {p.id === currentProjectId && <Badge className="shrink-0">{tf("projects.current", "使用中")}</Badge>}
                {p.status === "archived" && (
                  <Badge variant="outline" className="shrink-0">
                    {tf("projects.archived", "已归档")}
                  </Badge>
                )}
              </div>
              {p.description ? <p className="line-clamp-2 text-muted-foreground text-xs">{p.description}</p> : null}
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-muted-foreground text-xs tabular-nums">
                <span className="inline-flex items-center gap-1">
                  <ListTodoIcon className="size-3" /> {tf("projects.tasks", "任务")} {p.task_count}
                </span>
                <span className="inline-flex items-center gap-1">
                  <MessageSquareIcon className="size-3" /> {tf("projects.conversations", "对话")} {p.conversation_count}
                </span>
                <span className="inline-flex items-center gap-1">
                  <TargetIcon className="size-3" /> {tf("projects.scopeCount", "范围")} {p.scope.length}
                </span>
              </div>
              {p.scope.length > 0 && (
                <div className="flex flex-wrap gap-1">
                  {p.scope.slice(0, 3).map((r) => (
                    <Badge key={r.id} variant="secondary" className="max-w-full px-1.5 py-0 font-mono text-[11px]">
                      <span className="truncate">{r.raw}</span>
                    </Badge>
                  ))}
                  {p.scope.length > 3 && (
                    <Badge variant="secondary" className="px-1.5 py-0 text-[11px]">
                      +{p.scope.length - 3}
                    </Badge>
                  )}
                </div>
              )}
              <div className="mt-auto flex items-center gap-1 pt-1 text-[11px] text-muted-foreground">
                <span className="tabular-nums">{new Date(p.created_at).toLocaleDateString()}</span>
                {/* 操作按钮叠在整卡点击层之上 */}
                <span className="relative ml-auto flex items-center gap-0.5">
                  {p.status !== "archived" && (
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      className="size-7"
                      aria-label={tf("projects.newTaskIn", "在「{name}」下新建任务", { name: p.name })}
                      title={tf("projects.newTaskIn", "在「{name}」下新建任务", { name: p.name })}
                      onClick={() => newTaskIn(p.id)}
                    >
                      <PlusIcon className="size-3.5" />
                    </Button>
                  )}
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    className="size-7"
                    aria-label={tf("projects.edit", "编辑")}
                    title={tf("projects.edit", "编辑")}
                    onClick={() => {
                      setName(p.name);
                      setDescription(p.description ?? "");
                      setArchived(p.status === "archived");
                      setEditTarget(p);
                    }}
                  >
                    <PencilIcon className="size-3.5" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    className="size-7"
                    aria-label={tf("projects.scope", "范围")}
                    title={tf("projects.scope", "范围")}
                    onClick={() => {
                      setScopeTarget(p);
                      setScopeText("");
                      setScopeReason("");
                    }}
                  >
                    <TargetIcon className="size-3.5" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    className="size-7 text-destructive hover:text-destructive"
                    aria-label={tf("projects.delete", "删除")}
                    title={tf("projects.delete", "删除")}
                    onClick={() => setDeleteTarget(p)}
                  >
                    <Trash2Icon className="size-3.5" />
                  </Button>
                </span>
              </div>
            </Card>
          ))}
        </div>
      )}

      {/* 新建 / 编辑 */}
      <Dialog open={editTarget !== undefined} onOpenChange={(o) => !o && setEditTarget(undefined)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {editTarget === null ? tf("projects.createTitle", "新建项目") : tf("projects.editTitle", "编辑项目")}
            </DialogTitle>
          </DialogHeader>
          <AttemptProvider attempted={attempt.attempted}>
            <div className="flex flex-col gap-4">
              <ValidatedField label={tf("projects.name", "名称")} htmlFor="project-name" error={nameError}>
                <Input
                  id="project-name"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder={tf("projects.namePlaceholder", "例如：某大学校内网")}
                  maxLength={MAX_NAME_RUNES * 2}
                  autoComplete="off"
                />
              </ValidatedField>
              <Field>
                <FieldLabel htmlFor="project-description">{tf("projects.description", "描述")}</FieldLabel>
                <Textarea
                  id="project-description"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  rows={3}
                  placeholder={tf("projects.descriptionPlaceholder", "委托背景、目标说明（可选）")}
                />
              </Field>
              {editTarget !== null && (
                <Field orientation="horizontal">
                  <Switch id="project-archived" checked={archived} onCheckedChange={setArchived} />
                  <FieldLabel htmlFor="project-archived">{tf("projects.archive", "归档")}</FieldLabel>
                </Field>
              )}
            </div>
          </AttemptProvider>
          <DialogFooter>
            <Button variant="outline" onClick={() => setEditTarget(undefined)}>
              {tf("projects.cancel", "取消")}
            </Button>
            <SaveButton
              action={saveAction}
              label={tf("projects.save", "保存")}
              loadingLabel={tf("projects.saving", "保存中…")}
              disabled={!name.trim()}
            />
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* 范围编辑 */}
      <Dialog open={scopeTarget !== null} onOpenChange={(o) => !o && setScopeTarget(null)}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>
              {tf("projects.scopeTitle", "项目范围 — {name}", { name: scopeTarget?.name ?? "" })}
            </DialogTitle>
            <DialogDescription>
              {tf("projects.scopeDesc", "范围是项目的组织定义；在该项目下新建任务时种入任务的初始范围。")}
            </DialogDescription>
          </DialogHeader>
          <ScopeTextEditor
            id="project-scope-input"
            value={scopeText}
            onValueChange={setScopeText}
            parsed={parseCompanyScopeText(scopeText)}
            label={tf("projects.scopeInputLabel", "追加范围")}
            description={tf(
              "projects.scopeInputDesc",
              "每行一条，自动识别域名、IP、CIDR、ICP 备案和关键词；*.example.com 即主域及其全部子域。",
            )}
          />
          <Field>
            <FieldLabel htmlFor="project-scope-reason">{tf("projects.scopeReason", "归属依据（可选）")}</FieldLabel>
            <Input
              id="project-scope-reason"
              value={scopeReason}
              onChange={(e) => setScopeReason(e.target.value)}
              placeholder={tf("projects.scopeReasonPlaceholder", "例如：委托书第 2 条")}
            />
            <FieldDescription>{tf("projects.scopeReasonDesc", "记录这条范围为什么属于本项目")}</FieldDescription>
          </Field>
          <div className="flex justify-end">
            <Button
              onClick={() => void addScope()}
              loading={scopeBusy}
              loadingLabel={tf("projects.saving", "保存中…")}
              disabled={!scopeText.trim()}
            >
              {tf("projects.scopeAppend", "追加范围")}
            </Button>
          </div>
          {scopeTarget && scopeTarget.scope.length > 0 && (
            <ScrollArea className="max-h-56 rounded-lg border">
              <div className="flex flex-col divide-y">
                {scopeTarget.scope.map((rule) => (
                  <div key={rule.id} className="flex items-center gap-2 px-3 py-2 text-sm">
                    <Badge variant="secondary" className="shrink-0 px-1.5 py-0 text-[11px]">
                      {scopeKindLabel(rule.kind, tf)}
                    </Badge>
                    <span className="min-w-0 flex-1 truncate font-mono text-xs">{rule.raw}</span>
                    {rule.reason && (
                      <span className="hidden max-w-48 truncate text-[11px] text-muted-foreground sm:inline">
                        {rule.reason}
                      </span>
                    )}
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      className="size-6 shrink-0 text-destructive hover:text-destructive"
                      aria-label={tf("projects.delete", "删除")}
                      onClick={() => void removeScope(rule)}
                    >
                      <Trash2Icon className="size-3.5" />
                    </Button>
                  </div>
                ))}
              </div>
            </ScrollArea>
          )}
        </DialogContent>
      </Dialog>

      {/* 删除确认：级联删除挂载的任务与对话，不可撤销 */}
      <AlertDialog open={deleteTarget !== null} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {tf("projects.deleteTitle", "删除项目「{name}」？", { name: deleteTarget?.name ?? "" })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {tf(
                "projects.deleteDesc",
                "项目范围随之删除；挂在该项目下的 {tasks} 个任务与 {conversations} 个对话会一并删除。此操作不可撤销。",
                { tasks: deleteTarget?.task_count ?? 0, conversations: deleteTarget?.conversation_count ?? 0 },
              )}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{tf("projects.cancel", "取消")}</AlertDialogCancel>
            {/* AlertDialogAction 经 asChild 包 Radix Action，吃不到 Button 的 loading prop：
                忙碌态用 disabled + 条件 Spinner（与 tasks/detail 的确认重启同款）。 */}
            <AlertDialogAction variant="destructive" onClick={() => void removeProject()} disabled={deleting}>
              {deleting && <Spinner data-icon="inline-start" />}
              {tf("projects.delete", "删除")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}

type Tf = (key: string, fallback: string, params?: Record<string, unknown>) => string;

function scopeKindLabel(kind: ProjectScope["kind"], tf: Tf): string {
  switch (kind) {
    case "domain":
      return tf("projects.kind.domain", "域名");
    case "ip":
      return tf("projects.kind.ip", "IP");
    case "cidr":
      return tf("projects.kind.cidr", "CIDR");
    case "icp":
      return tf("projects.kind.icp", "ICP");
    case "keyword":
      return tf("projects.kind.keyword", "关键词");
  }
}
