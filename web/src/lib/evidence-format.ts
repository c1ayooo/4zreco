// EvidenceView 的纯展示层解析：agent 写的 evidence 是自由文本，常见形态是
// curl 命令 + '# ' 小节注释 + JSON 响应混排。这里只做分块与格式化，不改数据。
export type EvidenceBlock = { kind: "title" | "json" | "code" | "list" | "text"; text: string };

export function parseEvidence(text: string): EvidenceBlock[] {
  const lines = text.replace(/\r\n/g, "\n").split("\n");
  const blocks: EvidenceBlock[] = [];
  let buf: string[] = [];
  let inFence = false;

  const flushText = () => {
    if (buf.length) {
      blocks.push({ kind: "text", text: buf.join("\n") });
      buf = [];
    }
  };

  for (const ln of lines) {
    const trimmed = ln.trim();
    if (trimmed.startsWith("```")) {
      flushText();
      inFence = !inFence;
      continue;
    }
    if (inFence) {
      blocks.push({ kind: "code", text: ln });
      continue;
    }
    // JSON 行（以 { 或 [ 开头且能 parse → 独立美化块；跨行 JSON 由 parse 失败兜底原样）
    if ((trimmed.startsWith("{") || trimmed.startsWith("[")) && trimmed.length > 40) {
      flushText();
      blocks.push({ kind: "json", text: trimmed });
      continue;
    }
    if (/^#{1,4}\s/.test(trimmed)) {
      flushText();
      blocks.push({ kind: "title", text: trimmed.replace(/^#+\s*/, "") });
      continue;
    }
    if (/^[-*]\s/.test(trimmed)) {
      flushText();
      blocks.push({ kind: "list", text: trimmed.replace(/^[-*]\s*/, "") });
      continue;
    }
    if (trimmed === "") {
      flushText();
      continue;
    }
    buf.push(ln);
  }
  flushText();
  return blocks;
}

// 把 JSON 文本字符串值里的转义换行（\n）还原成真实换行，长 PoC / 报文摘要才
// 不会挤在一条横向滚动的长行里。转义反斜杠（\\n）与其它转义序列保持原样。
export function unescapeJsonNewlines(text: string): string {
  let out = "";
  let inString = false;
  let indent = "";
  let atLineStart = true;

  for (let i = 0; i < text.length; i++) {
    const ch = text[i];

    if (atLineStart && (ch === " " || ch === "\t")) {
      indent += ch;
      out += ch;
      continue;
    }
    if (ch === "\n") {
      out += ch;
      atLineStart = true;
      indent = "";
      continue;
    }
    atLineStart = false;

    if (inString && ch === "\\") {
      const next = text[i + 1] ?? "";
      if (next === "n") {
        out += `\n${indent}  `;
        i++;
        continue;
      }
      // 其余转义（\\、\"、\uXXXX 等）原样保留，避免破坏 JSON 语义。
      out += ch + next;
      i++;
      continue;
    }
    if (ch === '"') inString = !inString;
    out += ch;
  }
  return out;
}

// formatJsonForDisplay 先美化再展开转义换行；不是合法 JSON 时原样返回，
// 交给上层的文本/代码块排版处理。
export function formatJsonForDisplay(raw: string): string {
  try {
    return unescapeJsonNewlines(JSON.stringify(JSON.parse(raw), null, 2));
  } catch {
    return raw;
  }
}
