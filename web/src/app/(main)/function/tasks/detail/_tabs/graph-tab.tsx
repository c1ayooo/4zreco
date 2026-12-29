"use client";

import * as React from "react";

import { Card, CardContent } from "@/components/ui/card";
import { ExplorationGraph } from "@/components/exploration-graph";
import { api } from "@/lib/api";
import type { Edge, TaskNode } from "@/lib/types";

// sigNode 取影响探索图渲染的字段做结构签名：payload 决定折叠摘要，
// inherited/source_task_id/blocked_reason 决定继承与阻塞的视觉标记——漏掉
// 这些字段时轮询会误判「无变化」，图上保留旧渲染。
function sigNode(n: TaskNode) {
  const extra = n as Partial<TaskNode> & {
    inherited?: boolean;
    source_task_id?: number;
    blocked_reason?: string;
  };
  return [n.id, n.type, n.state, n.priority, n.payload, extra.inherited, extra.source_task_id, extra.blocked_reason];
}

export function GraphTab({ taskId }: { taskId: string }) {
  const [nodes, setNodes] = React.useState<TaskNode[]>([]);
  const [edges, setEdges] = React.useState<Edge[]>([]);
  const [error, setError] = React.useState<string | null>(null);
  // 上一次图数据的签名:轮询拿到相同数据时跳过 setState,避免整图无谓重建(拖动时
  // 才不会被 20s 轮询打断而顿挫)。只取影响渲染的字段。
  const sigRef = React.useRef("");

  React.useEffect(() => {
    let cancelled = false;
    sigRef.current = ""; // 换任务:强制下一次刷新
    const load = () => {
      api
        .explorationGraph(taskId)
        .then((g) => {
          if (cancelled) return;
          const ns = g.nodes ?? [];
          const es = g.edges ?? [];
          const sig = JSON.stringify([
            ns.map(sigNode),
            es.map((e) => [e.src, e.dst, e.rel]),
          ]);
          if (sig === sigRef.current) return; // 无变化 → 不重建
          sigRef.current = sig;
          setError(null);
          setNodes(ns);
          setEdges(es);
        })
        .catch((err: Error) => {
          // 失败必须可见：保留旧数据渲染，但错误状态要暴露给用户，与
          // 「确实无图数据」区分开。
          if (!cancelled) setError(err.message);
        });
    };
    load();
    const timer = setInterval(load, 20000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [taskId]);

  return (
    <Card>
      <CardContent className="p-0">
        {error ? (
          <div className="border-destructive/40 bg-destructive/10 text-destructive px-3 py-2 text-xs">
            探索图加载失败（保留上一次数据）：{error}
          </div>
        ) : null}
        <ExplorationGraph nodes={nodes} edges={edges} className="h-[72vh]" />
      </CardContent>
    </Card>
  );
}
