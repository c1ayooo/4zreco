"use client";

import * as React from "react";

import Link from "next/link";
import { useRouter } from "next/navigation";

import { CheckIcon, ChevronDownIcon, FolderKanbanIcon, PlusIcon, Settings2Icon } from "lucide-react";
import { toast } from "sonner";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useT } from "@/lib/i18n/i18n-provider";
import { cn } from "@/lib/utils";
import { useProjectStore } from "@/stores/project/project-provider";

// 顶栏全局项目切换器：切到哪个项目，任务列表就按该项目过滤、新建任务挂到该项目。
// projectId=0 = 全部（未筛选），存量未挂项目的任务保持可见。
export function ProjectSwitcher() {
  const router = useRouter();
  const { tf } = useT();
  const projects = useProjectStore((s) => s.projects);
  const projectId = useProjectStore((s) => s.projectId);
  const status = useProjectStore((s) => s.status);
  const setProject = useProjectStore((s) => s.setProject);

  const current = projects.find((p) => p.id === projectId) ?? null;

  function switchTo(id: number) {
    if (id === projectId) return;
    const target = projects.find((p) => p.id === id);
    setProject(id);
    toast.success(
      id === 0
        ? tf("shell.project.switchedAll", "已切到全部项目")
        : tf("shell.project.switched", "已切到项目「{name}」", { name: target?.name ?? id }),
    );
    // 切换后落到任务页：过滤视图立即反映新上下文。
    void router.push("/function/tasks");
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          className="c-crumb-trigger c-crumb-project"
          aria-label={tf("shell.project.switch", "切换项目")}
          title={tf("shell.project.current", "当前项目")}
          disabled={status !== "ready"}
        >
          <FolderKanbanIcon className="size-3" aria-hidden />
          <span className={cn("max-w-48 truncate", !current && "opacity-80")}>
            {status !== "ready" ? tf("shell.project.loading", "加载中…") : (current?.name ?? tf("shell.project.all", "全部项目"))}
          </span>
          <ChevronDownIcon className="c-sep size-3" aria-hidden />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" sideOffset={6} className="w-64">
        <DropdownMenuLabel>{tf("shell.project.switch", "切换项目")}</DropdownMenuLabel>
        <div className="max-h-72 overflow-y-auto">
          <DropdownMenuItem onClick={() => switchTo(0)} className="gap-2">
            <span className="min-w-0 flex-1">{tf("shell.project.all", "全部项目")}</span>
            {projectId === 0 ? <CheckIcon className="text-primary size-4 shrink-0" /> : null}
          </DropdownMenuItem>
          {projects.map((p) => (
            <DropdownMenuItem key={p.id} onClick={() => switchTo(p.id)} className="gap-2">
              <span className="min-w-0 flex-1 truncate">
                {p.name}
                {p.status === "archived" ? (
                  <span className="text-muted-foreground ml-1 text-[11px]">{tf("shell.project.archived", "已归档")}</span>
                ) : null}
              </span>
              <span className="text-muted-foreground shrink-0 text-[11px] tabular-nums">
                {tf("shell.project.taskCount", "{n} 任务", { n: p.task_count })}
              </span>
              {p.id === projectId ? <CheckIcon className="text-primary size-4 shrink-0" /> : null}
            </DropdownMenuItem>
          ))}
          {projects.length === 0 ? (
            <div className="text-muted-foreground px-2 py-3 text-center text-xs">
              {tf("shell.project.empty", "还没有项目，先新建一个")}
            </div>
          ) : null}
        </div>
        <DropdownMenuSeparator />
        <DropdownMenuItem onClick={() => void router.push("/function/projects")} className="gap-2">
          <Settings2Icon className="size-4" /> {tf("shell.project.manage", "管理项目")}
        </DropdownMenuItem>
        <DropdownMenuItem asChild className="gap-2">
          <Link prefetch={false} href="/function/projects?create=1">
            <PlusIcon className="size-4" /> {tf("shell.project.new", "新建项目")}
          </Link>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
