// i18n 门禁（v0.4.138）：五语言键集一致 + web 字典与根字典一致 + 根字典无空值。
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const srcDir = join(root, "i18n", "locales");
const webDir = join(root, "web", "src", "lib", "i18n", "dictionaries");

let status = 0;
const fail = (msg) => { console.error(msg); status = 1; };

const read = (dir) => Object.fromEntries(
  readdirSync(dir).filter((f) => f.endsWith(".json")).map((f) => [f, JSON.parse(readFileSync(join(dir, f), "utf8"))])
);
const keysOf = (m) => new Set(Object.keys(m).sort());

const srcLocales = read(srcDir);
if (!srcLocales["zh-CN.json"]) fail("根字典缺少 zh-CN.json");

const baseKeys = keysOf(srcLocales["zh-CN.json"]);
if (baseKeys.size === 0) fail("zh-CN.json 为空");
for (const [f, m] of Object.entries(srcLocales)) {
  for (const [k, v] of Object.entries(m)) {
    if (typeof v !== "string" || v.trim() === "") fail(`${f}: 键 ${k} 值为空`);
  }
  const diff = [...keysOf(m)].filter((k) => !baseKeys.has(k));
  if (diff.length) fail(`${f} 含多余键: ${diff.join(", ")}`);
  const missing = [...baseKeys].filter((k) => !keysOf(m).has(k));
  if (missing.length) fail(`${f} 缺少 ${missing.length} 键: ${missing.slice(0, 8).join(", ")}…`);
}
// 根字典 = web 字典（字节级一致，由 sync-i18n.mjs 保证）
for (const f of Object.keys(srcLocales)) {
  const a = readFileSync(join(srcDir, f), "utf8");
  const bPath = join(webDir, f);
  try {
    const b = readFileSync(bPath, "utf8");
    if (a !== b) fail(`web/src/lib/i18n/dictionaries/${f} 与根字典不一致——运行 node scripts/sync-i18n.mjs`);
  } catch {
    fail(`缺少 web/src/lib/i18n/dictionaries/${f}`);
  }
}
// ---- 禁用译法门禁（内部版 v0.12.55 同款 QA；术语表见 docs/i18n-glossary.md）----
// 这些变体是机器直译的标志：出现即说明该键未经术语约束翻译。
const BANNED = {
  "ru.json": [
    ["работник", "Worker 应译作 воркер"],
    ["двигатель", "软件引擎应译作 движок"],
    ["комиссия", "费用不得译作 комиссия"],
    ["позвонить", "调用工具/API 不得译作 позвонить"],
  ],
  "ja.json": [
    ["作業者", "Worker 应译作 ワーカー"],
    ["意図", "产品实体「意图」应译作 インテント"],
  ],
  "ko.json": [
    ["작업자", "Worker 应译作 워커"],
    ["도면", "任务图应译作 작업 그래프"],
  ],
  "en.json": [
    ["employee", "Worker 不得译作 employee"],
    ["intention", "产品实体「意图」不得译作 intention"],
  ],
};
for (const [f, rules] of Object.entries(BANNED)) {
  const d = srcLocales[f];
  for (const [k, v] of Object.entries(d)) {
    if (typeof v !== "string") continue;
    for (const [word, why] of rules) {
      if (v.includes(word)) fail(`${f} 键 ${k} 含禁用译法「${word}」——${why}（术语表 docs/i18n-glossary.md）`);
    }
  }
}
if (status === 0) console.log("i18n gate: ok");
process.exit(status);
