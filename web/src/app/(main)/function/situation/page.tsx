"use client";

import * as React from "react";

import { api } from "@/lib/api";
import { buildForgePayload, readActorColors, type ForgePayload } from "@/lib/forge-data";
import type { Activity, Finding, Task, TokenTotal } from "@/lib/types";
import { useProjectStore } from "@/stores/project/project-provider";

import { ForgeSituation } from "@/components/situation/forge/ForgeSituation";

/**
 * 运行态势大屏（4zrcin FORGE 视界熔炉移植版）：数据来自 4zreco 真实账本——
 * 任务槽位（左侧）、漏洞发现结果（右侧）、事件流 / Token / 严重度构成 / 遥测
 * （底部）。页面本身是普通控制台页：顶栏照常可用，按 F（或页内「全屏」）进入
 * 沉浸态——隐藏外壳请求浏览器全屏，Esc 退回，不离开路由。
 *
 * 轮询节奏：任务与事件流 5s（大屏的「活」感来自这两路）、Token 15s、发现 60s
 * （发现是长程数据）。全部失败保旧，大屏不打断。
 */
export default function SituationPage() {
  const [tasks, setTasks] = React.useState<Task[]>([]);
  const [activity, setActivity] = React.useState<Activity[]>([]);
  const [findings, setFindings] = React.useState<Finding[]>([]);
  const [usage, setUsage] = React.useState<TokenTotal | null>(null);
  const [ready, setReady] = React.useState(false);

  // 全局项目上下文：大屏跟随顶栏切换器选中的项目（0=全部任务）。
  const projectId = useProjectStore((s) => s.projectId);
  const project = useProjectStore((s) => s.projects.find((p) => p.id === s.projectId));

  // 任务 + 事件流：5s。
  React.useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const [tr, act] = await Promise.all([api.tasks(), api.activity(undefined, { limit: 50 })]);
        if (!alive) return;
        setTasks(tr.tasks);
        setActivity(act.items);
        setReady(true);
      } catch {
        // 保旧数据，下一轮重试。
        if (alive) setReady(true);
      }
    };
    void load();
    const timer = setInterval(load, 5000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, []);

  // 发现：60s 低频。
  React.useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const list = await api.findings();
        if (alive) setFindings(list);
      } catch {
        /* 保旧 */
      }
    };
    void load();
    const timer = setInterval(load, 60_000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, []);

  // Token 计量：15s。
  React.useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const r = await api.tokenStats();
        if (alive) setUsage(r.total ?? null);
      } catch {
        /* 保旧 */
      }
    };
    void load();
    const timer = setInterval(load, 15_000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, []);

  // 沉浸态（F 全屏 / Esc 退出），移植自 4zrcin views/Situation.tsx。
  const boxRef = React.useRef<HTMLDivElement>(null);
  const immersiveRef = React.useRef(false);
  const [immersive, setImmersive] = React.useState(false);
  const applyImmersive = React.useCallback((next: boolean) => {
    if (immersiveRef.current === next) return;
    immersiveRef.current = next;
    setImmersive(next);
    try {
      if (next) {
        Promise.resolve(boxRef.current?.requestFullscreen?.()).catch(() => {});
      } else if (typeof document !== "undefined" && document.fullscreenElement) {
        Promise.resolve(document.exitFullscreen?.()).catch(() => {});
      }
    } catch {
      /* 浏览器拒绝全屏（非用户手势）时，页面内仍按沉浸态渲染 */
    }
  }, []);

  React.useEffect(() => {
    const typing = (target: EventTarget | null) => {
      const el = target as HTMLElement | null;
      if (!el) return false;
      return el.isContentEditable || el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT";
    };
    const onKey = (event: KeyboardEvent) => {
      if (typing(event.target)) return;
      if (event.key === "f" || event.key === "F") {
        event.preventDefault();
        applyImmersive(!immersiveRef.current);
      } else if (event.key === "Escape" && immersiveRef.current) {
        applyImmersive(false);
      }
    };
    const onFullscreen = () => {
      if (!document.fullscreenElement) applyImmersive(false);
    };
    window.addEventListener("keydown", onKey);
    document.addEventListener("fullscreenchange", onFullscreen);
    return () => {
      window.removeEventListener("keydown", onKey);
      document.removeEventListener("fullscreenchange", onFullscreen);
      applyImmersive(false);
    };
  }, [applyImmersive]);

  const payload: ForgePayload | null = React.useMemo(() => {
    if (!ready) return null;
    return buildForgePayload({
      tasks,
      activity,
      findings,
      usage: usage ?? undefined,
      projectName: project?.name,
      projectID: projectId > 0 ? String(projectId) : undefined,
      colors: readActorColors(),
    });
  }, [ready, tasks, activity, findings, usage, project?.name, projectId]);

  return (
    // 内容区高度由外壳 flex 布局决定（statusbar/topbar 实际渲染高度与令牌
    // 不完全一致，硬算会差几十像素），这里直接继承父级的确定高度。
    <div data-content-padding="false" className="flex h-full min-h-0 flex-col">
      <div
        ref={boxRef}
        className={immersive ? "fixed inset-0 z-50 bg-background" : "relative min-h-0 flex-1"}
        data-testid="situation-forge"
      >
        {payload ? (
          <ForgeSituation payload={payload} immersive={immersive} onToggleImmersive={() => applyImmersive(!immersiveRef.current)} />
        ) : (
          <div className="flex h-full w-full items-center justify-center bg-background">
            <p className="text-muted-foreground text-sm">等待任务账本…</p>
          </div>
        )}
      </div>
    </div>
  );
}
