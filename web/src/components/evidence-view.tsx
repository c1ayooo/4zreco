"use client";

import * as React from "react";

import { CopyIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { formatJsonForDisplay, parseEvidence } from "@/lib/evidence-format";
import { cn } from "@/lib/utils";

// EvidenceView 把 agent 写的 evidence 自由文本（curl 命令 + # 小节注释 + JSON
// 响应混排）渲染成可读的分块排版（用户反馈：原来一整坨 pre 太草率）。纯展示层
// 解析，不改数据：
//   - '# ' 开头        → 小节标题（主色、上边距分隔）
//   - ``` 围栏          → 代码块
//   - '{' 开头的长行    → JSON 美化 + 展开字符串里的 \n 转义，超长行自动换行
//   - 其余行            → 等宽段落（保留 curl 命令原样）
// 展开后必须能看到全部内容：这里不再做行数截断或横向滚动，长行一律换行显示。
export function EvidenceView({ text, className }: { text: string; className?: string }) {
  const blocks = React.useMemo(() => parseEvidence(text), [text]);
  const [copied, setCopied] = React.useState(false);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      /* clipboard 不可用时静默 */
    }
  };

  return (
    <div className={cn("relative min-w-0", className)}>
      <Button
        variant="ghost"
        size="icon-sm"
        className="absolute top-1 right-1 z-10"
        aria-label="复制证据原文"
        title="复制原文"
        onClick={() => void copy()}
      >
        <CopyIcon className={copied ? "text-primary" : undefined} />
      </Button>
      <div className="flex min-w-0 flex-col gap-2 pr-8 font-mono text-xs">
        {blocks.map((b, i) => {
          if (b.kind === "title") {
            return (
              <div
                key={i}
                className="mt-2 mb-1 border-primary/40 border-l-2 pl-2 font-semibold text-foreground first:mt-0"
              >
                {b.text}
              </div>
            );
          }
          if (b.kind === "json") {
            return <JsonBlock key={i} raw={b.text} />;
          }
          if (b.kind === "code") {
            return (
              <pre
                key={i}
                className="overflow-x-hidden rounded border bg-muted/60 px-2 py-1.5 whitespace-pre-wrap [overflow-wrap:anywhere]"
              >
                {b.text}
              </pre>
            );
          }
          if (b.kind === "list") {
            return (
              <div key={i} className="flex min-w-0 gap-1.5">
                <span className="text-muted-foreground select-none">•</span>
                <span className="min-w-0 whitespace-pre-wrap [overflow-wrap:anywhere]">{b.text}</span>
              </div>
            );
          }
          return (
            <div key={i} className="whitespace-pre-wrap [overflow-wrap:anywhere]">
              {b.text}
            </div>
          );
        })}
      </div>
    </div>
  );
}

function JsonBlock({ raw }: { raw: string }) {
  const display = React.useMemo(() => formatJsonForDisplay(raw), [raw]);
  return (
    <div className="min-w-0 overflow-hidden rounded border bg-muted/60">
      <pre className="overflow-x-hidden px-2 py-1.5 whitespace-pre-wrap [overflow-wrap:anywhere]">{display}</pre>
    </div>
  );
}
