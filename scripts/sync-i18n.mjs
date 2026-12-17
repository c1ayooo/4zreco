// 同步根 i18n/locales/*.json → web/src/lib/i18n/dictionaries/*.json
// 单一事实源是根 i18n/locales/（Go go:embed 同源）；本脚本保持前端构建产物一致。
// CI 用 scripts/i18n-check.mjs 校验两边一致。
import { readdirSync, readFileSync, writeFileSync, mkdirSync } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const src = join(root, "i18n", "locales");
const dst = join(root, "web", "src", "lib", "i18n", "dictionaries");

mkdirSync(dst, { recursive: true });
for (const f of readdirSync(src)) {
  if (!f.endsWith(".json")) continue;
  const raw = readFileSync(join(src, f), "utf8");
  const flat = JSON.parse(raw);
  const sorted = Object.fromEntries(Object.entries(flat).sort(([a], [b]) => (a < b ? -1 : 1)));
  writeFileSync(join(dst, f), JSON.stringify(sorted, null, 2) + "\n");
  console.log("synced", f, Object.keys(sorted).length, "keys");
}
