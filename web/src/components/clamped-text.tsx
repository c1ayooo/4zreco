"use client";

import * as React from "react";

import { cn } from "@/lib/utils";

// ClampedText 多行缩略文本：默认按 lines 截断，内容溢出时显示「展开全部 / 收起」。
// 用 ResizeObserver 实测是否真的溢出，短文本不显示无意义的展开按钮。
export function ClampedText({
  text,
  lines = 3,
  className,
  empty = "—",
}: {
  text?: string | null;
  lines?: number;
  className?: string;
  empty?: string;
}) {
  const content = text?.trim() ?? "";
  // 记录「哪段内容处于展开态」而不是布尔值：换内容/换任务时自动回到折叠态，
  // 不需要额外 effect 重置。
  const [expandedContent, setExpandedContent] = React.useState<string | null>(null);
  const expanded = expandedContent === content;
  const [overflowing, setOverflowing] = React.useState(false);
  const ref = React.useRef<HTMLDivElement>(null);

  React.useEffect(() => {
    const el = ref.current;
    if (!el || !content) return;
    const measure = () => {
      if (expanded) return;
      setOverflowing(el.scrollHeight > el.clientHeight + 1);
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [content, expanded]);

  if (!content) {
    return <div className={cn("text-muted-foreground", className)}>{empty}</div>;
  }

  const clampStyle: React.CSSProperties | undefined = expanded
    ? undefined
    : {
        display: "-webkit-box",
        WebkitBoxOrient: "vertical",
        WebkitLineClamp: lines,
        overflow: "hidden",
      };

  return (
    <div className={cn("min-w-0", className)}>
      <div ref={ref} className="whitespace-pre-wrap break-words" style={clampStyle}>
        {content}
      </div>
      {overflowing && (
        <button
          type="button"
          onClick={() => setExpandedContent(expanded ? null : content)}
          className="mt-1 inline-block cursor-pointer font-normal text-primary text-xs hover:underline"
        >
          {expanded ? "收起" : "展开全部"}
        </button>
      )}
    </div>
  );
}
