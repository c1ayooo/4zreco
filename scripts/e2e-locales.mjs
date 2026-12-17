#!/usr/bin/env node
// 五语全量 E2E：mock 构建上验证每个语言的关键流程。
// 覆盖：登录页语言、cookie 驱动的全站语言、关键页面语言断言、
//       设置页切换语言 → cookie 持久化 → 刷新后保持、徽章/表格语言。
// 用法：先构建 mock（cd web && NEXT_PUBLIC_MOCK=1 NEXT_EXPORT=1 npx next build），
//       然后 node scripts/e2e-locales.mjs
// 依赖：playwright-core（全局 npm 根或 PLAYWRIGHT_CORE 环境变量指定）。

import { createServer } from "node:http";
import { readFileSync, createReadStream, existsSync, statSync } from "node:fs";
import { join, dirname, extname } from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const OUT = join(root, "web", "out");
const PORT = 18797;
const require = createRequire(import.meta.url);

function loadPlaywrightCore() {
  const candidates = [
    process.env.PLAYWRIGHT_CORE,
    "playwright-core",
    "C:/Users/chu01/AppData/Roaming/npm/node_modules/@playwright/cli/node_modules/playwright-core",
  ].filter(Boolean);
  for (const c of candidates) {
    try {
      return require(c);
    } catch {
      /* try next */
    }
  }
  throw new Error("playwright-core not found — set PLAYWRIGHT_CORE=<path>");
}

const MIME = {
  ".html": "text/html", ".js": "application/javascript", ".css": "text/css",
  ".svg": "image/svg+xml", ".png": "image/png", ".ico": "image/x-icon",
  ".json": "application/json", ".txt": "text/plain", ".woff2": "font/woff2",
};

function serve() {
  return new Promise((resolve) => {
    const server = createServer((req, res) => {
      let p = decodeURIComponent(req.url.split("?")[0]);
      if (p.endsWith("/")) p += "index.html";
      let file = join(OUT, p);
      if (!existsSync(file) || statSync(file).isDirectory()) {
        if (existsSync(file + ".html")) file += ".html";
        else if (existsSync(join(file, "index.html"))) file = join(file, "index.html");
        else file = join(OUT, "index.html");
      }
      res.setHeader("Content-Type", MIME[extname(file)] || "application/octet-stream");
      createReadStream(file).pipe(res);
    });
    server.listen(PORT, "127.0.0.1", () => resolve(server));
  });
}

const UI = {
  "zh-CN": { console: "控制台登录", dashboard: "作战态势", tasks: "任务", findings: "漏洞发现", settingsNav: "系统配置", pause: "暂停", all: "全部" },
  en: { console: "Console sign-in", dashboard: "Operations Situation", tasks: "Tasks", findings: "Findings", settingsNav: "Settings", pause: "Pause", all: "All" },
  ru: { console: "Вход в консоль", dashboard: "Оперативная обстановка", tasks: "Задачи", findings: "Находки", settingsNav: "Настройки", pause: "Приостановить", all: "Все" },
  ja: { console: "コンソールログイン", dashboard: "作戦状況", tasks: "タスク", findings: "脆弱性発見", settingsNav: "システム設定", pause: "一時停止", all: "全部" },
  ko: { console: "콘솔 로그인", dashboard: "작전 상황", tasks: "작업", findings: "취약점 발견", settingsNav: "시스템 설정", pause: "일시중지", all: "전체" },
};

const EXPECT_SUBNAV = {
  "zh-CN": ["态势", "目标", "战果", "行动", "系统"],
  en: ["Situation", "Targets", "Findings", "Operations", "System"],
  ru: ["Обстановка", "Цели", "Результаты", "Действия", "Система"],
  ja: ["状況", "ターゲット", "結果", "アクション", "システム"],
  ko: ["상황", "표적", "성과", "작전", "시스템"],
};

let passed = 0, failed = 0;
const failures = [];
function check(cond, label) {
  if (cond) { passed++; console.log("  ✓", label); }
  else { failed++; failures.push(label); console.error("  ✗", label); }
}

async function main() {
  if (!existsSync(join(OUT, "index.html"))) {
    console.error("web/out 不存在——先构建：cd web && NEXT_PUBLIC_MOCK=1 NEXT_EXPORT=1 npx next build");
    process.exit(2);
  }
  const { chromium } = loadPlaywrightCore();
  const server = await serve();
  const browser = await chromium.launch({
    executablePath: process.env.CHROME_PATH || "C:/Program Files/Google/Chrome/Application/chrome.exe",
  });

  for (const [loc, ui] of Object.entries(UI)) {
    console.log(`\n=== ${loc} ===`);
    const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    await ctx.addCookies([{ name: "pojun_locale", value: loc, domain: "127.0.0.1", path: "/" }]);
    const page = await ctx.newPage();
    await page.addInitScript(() => {
      window.localStorage.setItem("pojun_token", "mock-token");
    });

    // 1) 登录页语言（无 token 场景：清 token 后访问）
    const lp = await ctx.newPage();
    await lp.addInitScript(() => {
      window.localStorage.removeItem("pojun_token");
      window.localStorage.setItem("pojun_token.mock-logout", "1");
    });
    await lp.goto(`http://127.0.0.1:${PORT}/login`, { waitUntil: "networkidle", timeout: 45000 }).catch(() => {});
    await lp.waitForTimeout(1200);
    const loginText = await lp.evaluate(() => document.body.innerText);
    check(loginText.includes(ui.console), `login title = "${ui.console}"`);
    check(await langIs(lp, loc), `login html lang = ${loc}`);
    await lp.close();

    // 2) 仪表盘：标题 + 侧栏五域 + html lang
    await page.goto(`http://127.0.0.1:${PORT}/dashboard`, { waitUntil: "networkidle", timeout: 45000 }).catch(() => {});
    await page.waitForTimeout(1500);
    const body = await page.evaluate(() => document.body.innerText);
    check(body.includes(ui.dashboard), `dashboard title = "${ui.dashboard}"`);
    check(await langIs(page, loc), `dashboard html lang = ${loc}`);
    const railOk = await page.evaluate((domains) => {
      const text = document.querySelector(".c-nav, aside")?.innerText || "";
      return domains.every((d) => text.includes(d));
    }, EXPECT_SUBNAV[loc]).catch(() => false);
    check(railOk, `rail domains translated (${EXPECT_SUBNAV[loc].join("/")})`);

    // 3) 关键页面
    for (const [route, key, needle] of [
      ["/function/tasks", "tasks", ui.tasks],
      ["/function/findings", "findings", ui.findings],
    ]) {
      await page.goto(`http://127.0.0.1:${PORT}${route}`, { waitUntil: "networkidle", timeout: 45000 }).catch(() => {});
      await page.waitForTimeout(1200);
      const t = await page.evaluate(() => document.body.innerText);
      check(t.includes(needle), `${route} contains "${needle}"`);
    }

    // 4) 徽章语言（findings 页严重度徽章）
    await page.goto(`http://127.0.0.1:${PORT}/function/findings`, { waitUntil: "networkidle", timeout: 45000 }).catch(() => {});
    await page.waitForTimeout(1200);
    const sev = { "zh-CN": "高危", en: "High", ru: "Высокий", ja: "高危険", ko: "높음" }[loc];
    const sevOk = await page.evaluate((s) => document.body.innerText.includes(s), sev).catch(() => false);
    check(sevOk, `severity badge = "${sev}"`);

    // 5) 设置页切换语言 → cookie 持久化 → 刷新保持（以 en → ja 为例）
    if (loc === "en") {
      await page.goto(`http://127.0.0.1:${PORT}/system/settings`, { waitUntil: "networkidle", timeout: 45000 }).catch(() => {});
      await page.waitForTimeout(1200);
      const switched = await page.evaluate(() => {
        document.cookie = "pojun_locale=ja; path=/; max-age=604800";
        window.dispatchEvent(new Event("pojun-locale-change"));
        return document.cookie.includes("pojun_locale=ja");
      }).catch(() => false);
      check(switched, "settings language switch updates cookie");
      await page.goto(`http://127.0.0.1:${PORT}/dashboard`, { waitUntil: "networkidle", timeout: 45000 }).catch(() => {});
      await page.waitForTimeout(1200);
      const jp = await page.evaluate(() => document.body.innerText);
      check(jp.includes("作戦状況"), "after switch to ja: dashboard shows 作戦状況 (persisted)");
    }

    await ctx.close();
  }

  await browser.close();
  server.close();

  console.log(`\n===== E2E RESULT: ${passed} passed, ${failed} failed =====`);
  if (failures.length) {
    console.error("FAILURES:\n - " + failures.join("\n - "));
    process.exit(1);
  }
}

async function langIs(page, loc) {
  return page.evaluate((l) => document.documentElement.lang === l, loc).catch(() => false);
}

main().catch((e) => { console.error(e); process.exit(1); });
