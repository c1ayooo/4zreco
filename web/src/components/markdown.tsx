"use client";

import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import { sameOriginImageSrc } from "@/lib/markdown-image";

// Tailwind-styled element overrides (no typography plugin in this project, so we
// style each element). `node` is stripped — it's not a valid DOM attribute.
const components: Components = {
  h1: ({ node, ...p }) => <div className="mt-2.5 font-semibold text-base" {...p} />,
  h2: ({ node, ...p }) => <div className="mt-2 font-semibold text-sm" {...p} />,
  h3: ({ node, ...p }) => <div className="mt-1.5 font-medium text-foreground/90 text-sm" {...p} />,
  h4: ({ node, ...p }) => <div className="mt-1.5 font-medium text-foreground/90 text-sm" {...p} />,
  p: ({ node, ...p }) => <p className="leading-relaxed" {...p} />,
  ul: ({ node, ...p }) => <ul className="my-1 list-disc space-y-0.5 pl-5" {...p} />,
  ol: ({ node, ...p }) => <ol className="my-1 list-decimal space-y-0.5 pl-5" {...p} />,
  strong: ({ node, ...p }) => <strong className="font-semibold" {...p} />,
  a: ({ node, ...p }) => (
    <a className="text-primary underline underline-offset-2" target="_blank" rel="noreferrer" {...p} />
  ),
  // 图片只放行同源受控路径（ARTEX 对照下放计划 P5）：目标内容里的远程图片
  // 会在渲染时由运营者浏览器外联，构成被动外传通道；拒载的显示占位文字。
  img: ({ node, alt, src, ...p }) => {
    const resolved = sameOriginImageSrc(
      typeof src === "string" ? src : undefined,
      typeof window !== "undefined" ? window.location.origin : undefined,
    );
    if (!resolved) {
      return <span className="text-muted-foreground text-xs">[图片已拦截：{alt || "外部图片"}]</span>;
    }
    return <img src={resolved} alt={alt ?? ""} loading="lazy" {...p} />;
  },
  hr: () => <hr className="my-2 border-border" />,
  blockquote: ({ node, ...p }) => (
    <blockquote className="my-1 border-border border-l-2 pl-2.5 text-muted-foreground" {...p} />
  ),
  pre: ({ node, ...p }) => (
    <pre className="my-1.5 overflow-auto rounded-md bg-muted/70 p-2.5 text-xs leading-relaxed" {...p} />
  ),
  code: ({ node, className, children, ...rest }) => {
    const block = /language-/.test(className || "");
    return block ? (
      <code className={`font-mono text-xs${className || ""}`} {...rest}>
        {children}
      </code>
    ) : (
      <code className="break-all rounded bg-muted px-1 py-0.5 font-mono text-[0.85em]" {...rest}>
        {children}
      </code>
    );
  },
  table: ({ node, ...p }) => (
    <div className="my-1.5 overflow-x-auto">
      <table className="w-full border-collapse text-xs" {...p} />
    </div>
  ),
  th: ({ node, ...p }) => (
    <th className="border border-border bg-muted/60 px-2 py-1 text-left font-medium" {...p} />
  ),
  td: ({ node, ...p }) => <td className="border border-border px-2 py-1 align-top" {...p} />,
};

export function Markdown({ text }: { text: string }) {
  return (
    <div className="min-w-0 space-y-1.5 text-sm [&>*:first-child]:mt-0">
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={components}>
        {text}
      </ReactMarkdown>
    </div>
  );
}
