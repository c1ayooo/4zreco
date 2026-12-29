"use client";

import * as React from "react";

import { ListPlusIcon } from "lucide-react";
import { toast } from "sonner";

import { SaveButton, useSaveAction } from "@/components/forms/save-button";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import { useProjectStore } from "@/stores/project/project-provider";

// 批量建任务（S2 下放自内部版）：每行一个目标；行内可用 "描述 | 目标" 覆盖共享目标。
// 逐条创建，单条失败不影响其他条目；创建后与单任务走同一 launchTask。
// 归属项目=全局当前项目（与单任务创建同一强绑定口径）。
export function BatchCreateDialog({ onCreated }: { onCreated: () => void }) {
  const [open, setOpen] = React.useState(false);
  const [text, setText] = React.useState("");
  const [sharedGoal, setSharedGoal] = React.useState("");
  const [autopilot, setAutopilot] = React.useState(false);
  const globalProjectId = useProjectStore((s) => s.projectId);
  const globalProjects = useProjectStore((s) => s.projects);
  const boundProject = globalProjects.find((p) => p.id === globalProjectId) ?? null;

  const lines = text
    .split("\n")
    .map((l) => l.trim())
    .filter(Boolean);

  const submit = async () => {
    if (lines.length === 0) {
      toast.error("至少填一行目标");
      throw new Error("empty"); // SaveButton 保持 idle，不误报成功
    }
    // 与新建任务抽屉同一约束：任务必须挂项目，「全部」视图不能批量创建——
    // 后端在已有项目的部署里会对裸创建返回 400（requireTaskProject）。
    if (globalProjectId <= 0) {
      toast.error(
        globalProjects.length === 0
          ? "还没有项目：任务必须挂在项目下——先创建项目，再回来批量新建"
          : "请先在顶栏选择具体项目（「全部」视图不能创建任务）",
        { duration: 6000 },
      );
      throw new Error("no project");
    }
    const items = lines.map((line) => {
      const [description, goal] = line.split("|").map((x) => x.trim());
      return { description, goal: goal || undefined };
    });
    try {
      const r = await api.createTasksBatch({
        items,
        shared_goal: sharedGoal.trim() || undefined,
        autopilot,
        project_id: globalProjectId > 0 ? globalProjectId : undefined,
      });
      const failed = r.items.filter((i) => i.error);
      if (failed.length) {
        toast.warning(
          `已创建 ${r.created}/${r.total}；失败：${failed
            .slice(0, 3)
            .map((f) => `#${f.index + 1} ${f.error}`)
            .join("；")}`,
        );
      } else {
        toast.success(`已创建 ${r.created} 个任务`);
      }
      setOpen(false);
      setText("");
      onCreated();
    } catch (e) {
      toast.error(`批量创建失败：${String(e)}`);
      throw e; // rethrow 让 SaveButton 回到 idle
    }
  };
  const submitAction = useSaveAction(submit);

  // inline 预览：总行数 vs 解析出的有效目标行数，输入时即时反馈。
  const totalLines = text.split("\n").length;

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="outline">
          <ListPlusIcon className="size-4" /> 批量建任务
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>批量建任务</DialogTitle>
          <DialogDescription>
            每行一个目标，格式「描述 | 目标」；只写描述时使用下方共享目标。逐条创建，失败行会单独提示。
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-3">
          <div className="space-y-1.5">
            <Label>目标列表</Label>
            <Textarea
              rows={8}
              value={text}
              onChange={(e) => setText(e.target.value)}
              placeholder={"https://a.example.com | 拿下该站管理员权限\nhttps://b.example.com | 验证未授权访问"}
            />
            {lines.length > 0 && (
              <p className="text-muted-foreground text-xs">
                共 {totalLines} 行 · {lines.length} 个目标
              </p>
            )}
          </div>
          <div className="space-y-1.5">
            <Label>共享目标（可选）</Label>
            <Input
              value={sharedGoal}
              onChange={(e) => setSharedGoal(e.target.value)}
              placeholder="例如：完成授权范围内的漏洞验证"
            />
          </div>
          <p className="text-muted-foreground text-xs">
            归属项目：{boundProject ? boundProject.name : "未选择（顶栏切换器选择项目后创建）"}
          </p>
          <label htmlFor="batch-autopilot" className="flex items-center gap-2 text-muted-foreground text-xs">
            <Checkbox id="batch-autopilot" checked={autopilot} onCheckedChange={(v) => setAutopilot(!!v)} />
            新建任务立即开启自主推进
          </label>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => setOpen(false)} disabled={submitAction.busy}>
            取消
          </Button>
          <SaveButton
            action={submitAction}
            label={`创建 ${lines.length} 个任务`}
            loadingLabel="创建中…"
            successLabel="已创建"
            disabled={lines.length === 0}
          />
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
