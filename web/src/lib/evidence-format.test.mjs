// evidence-format 纯函数测试（issue #142）：证据展开后必须可读、完整。

import { formatJsonForDisplay, parseEvidence, unescapeJsonNewlines } from "./evidence-format.ts";
import { strict as assert } from "node:assert";
import test from "node:test";

test("parseEvidence 识别小节、JSON、代码块与列表", () => {
  const blocks = parseEvidence(
    [
      "# 复现",
      "curl -s http://target/",
      '{"ok":true,"detail":"a long enough json line for detection"}',
      "```",
      "GET / HTTP/1.1",
      "```",
      "- 第一条",
    ].join("\n"),
  );
  assert.deepEqual(
    blocks.map((b) => b.kind),
    ["title", "text", "json", "code", "list"],
  );
});

test("formatJsonForDisplay 展开字符串里的转义换行", () => {
  const raw = JSON.stringify({
    by: "work#2",
    poc: "line one\nline two\nline three",
  });
  const out = formatJsonForDisplay(raw);
  assert.ok(out.includes("line one\n"));
  assert.ok(out.includes("line two\n"));
  assert.ok(!out.includes("\\n"));
});

test("unescapeJsonNewlines 保留转义反斜杠与引号", () => {
  const raw = '{"path":"C:\\\\tmp\\\\x","quote":"he said \\"hi\\"","multi":"a\\nb"}';
  const out = unescapeJsonNewlines(raw);
  assert.ok(out.includes("C:\\\\tmp\\\\x"));
  assert.ok(out.includes('he said \\"hi\\"'));
  assert.ok(out.includes("a\n"));
  assert.ok(!out.includes("a\\nb"));
});

test("formatJsonForDisplay 对非法 JSON 原样返回", () => {
  const raw = "not a json value";
  assert.equal(formatJsonForDisplay(raw), raw);
});

test("formatJsonForDisplay 不截断超长字符串", () => {
  const payload = "A".repeat(20_000);
  const out = formatJsonForDisplay(JSON.stringify({ poc: payload }));
  assert.ok(out.includes(payload));
});
