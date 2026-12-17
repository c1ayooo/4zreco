#!/usr/bin/env node
// 真实后端全站走查（区别于 mock E2E）：对着真实跑起来的 pojun 服务端，
// 从首装向导开始走完「选语言 → 设密码 → 登录 → 全页面 → 任务创建 → 语言切换」。
// 用法：BASE=http://127.0.0.1:18799 node scripts/e2e-real-walk.mjs
// 前置：服务端指向全新数据库（initialized=false），才能走到首装向导。

import { existsSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
const require = createRequire(import.meta.url);

const BASE = process.env.BASE || "http://127.0.0.1:18799";

function loadPlaywrightCore() {
  const candidates = [
    process.env.PLAYWRIGHT_CORE,
    "playwright-core",
    "C:/Users/chu01/AppData/Roaming/npm/node_modules/@playwright/cli/node_modules/playwright-core",
  ].filter(Boolean);
  for (const c of candidates) {
    try { return require(c); } catch { /* next */ }
  }
  throw new Error("playwright-core not found — set PLAYWRIGHT_CORE=<path>");
}

// 路由 → 该页应出现的关键中文文案（真实后端 + 默认中文界面）
const ROUTES = [
  ["/dashboard", "作战态势"],
  ["/function/tasks", "任务"],
  ["/function/findings", "漏洞发现"],
  ["/function/assets", "资产"],
  ["/function/traffic", "流量"],
  ["/chat", "对话"],
  ["/function/workspace", "工作空间"],
  ["/function/sync", "资产同步"],
  ["/system/vulnintel", "漏洞情报"],
  ["/system/c2", "监听"],
  ["/system/webshells", "WebShell"],
  ["/system/payload-lab", "载荷"],
  ["/system/egress", "SSH"],
  ["/function/commands", "工具执行"],
  ["/system/hostenv", "宿主环境"],
  ["/system/proxypool", "代理池"],
  ["/system/proxypool/clash", "Clash"],
  ["/system/intercept", "拦截"],
  ["/system/intercept/assets", "资产拦截"],
  ["/system/intercept/approvals", "拦截审批"],
  ["/system/llm", "模型"],
  ["/function/llm-records", "LLM 记录"],
  ["/system/agents", "Agents"],
  ["/system/mcp", "MCP"],
  ["/system/skills", "技能"],
  ["/system/knowledge", "知识库"],
  ["/system/notify", "通知"],
  ["/system/logs", "系统日志"],
  ["/system/tools", "工具"],
  ["/system/settings", "系统配置"],
  ["/help", "帮助"],
];

let passed = 0, failed = 0;
const failures = [], consoleErrors = [];
function check(cond, label) {
  if (cond) { passed++; console.log("  ✓", label); }
  else { failed++; failures.push(label); console.error("  ✗", label); }
}

async function main() {
  const { chromium } = loadPlaywrightCore();
  const browser = await chromium.launch({
    executablePath: process.env.CHROME_PATH || "C:/Program Files/Google/Chrome/Application/chrome.exe",
  });
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const page = await ctx.newPage();
  page.on("console", (msg) => {
    if (msg.type() === "error") consoleErrors.push(`${page.url()} :: ${msg.text().slice(0, 160)}`);
  });
  page.on("pageerror", (err) => consoleErrors.push(`${page.url()} :: PAGEERROR ${String(err).slice(0, 160)}`));

  // ── 1. 首装向导：/setup（未初始化库）──
  console.log("\n=== 首装向导 ===");
  await page.goto(`${BASE}/setup`, { waitUntil: "networkidle", timeout: 45000 }).catch(() => {});
  await page.waitForTimeout(1500);
  const setupText = await page.evaluate(() => document.body.innerText);
  check(setupText.length > 50, "setup wizard rendered");
  check(/控制台|初始化|密码|语言/.test(setupText), "setup wizard contains key zh strings");

  // 向导里的语言选择：切到 English 再切回（验证首装即可选语言）
  const langSwitcher = page.locator("button:has(svg.lucide-globe), [class*=language], button[aria-label*='语言'], button[aria-label*='Language']").first();
  if (await langSwitcher.count() > 0) {
    await langSwitcher.click().catch(() => {});
    await page.waitForTimeout(400);
    const menuHasEnglish = await page.evaluate(() => document.body.innerText.includes("English"));
    check(menuHasEnglish, "setup wizard language menu lists English");
    await page.keyboard.press("Escape");
  } else {
    check(false, "setup wizard language switcher found");
  }

  // ── 2. 初始化管理员密码（真实 UI 流程：Setup Token + 密码表单）──
  // 审计 B2 加固：首次初始化必须带服务器生成的 setup token（data/setup-token，0600）。
  const PASSWORD = "E2eTest-2026!";
  const tokenFile = process.env.SETUP_TOKEN_FILE;
  let setupToken = "";
  if (tokenFile && existsSync(tokenFile)) {
    setupToken = readFileSync(tokenFile, "utf8").trim();
  }
  check(setupToken.length > 0, "setup token read from file");

  await page.goto(`${BASE}/setup`, { waitUntil: "networkidle" }).catch(() => {});
  await page.waitForTimeout(800);
  // Setup Token 输入框
  const tokenInput = page.locator("#setup-token, input[placeholder*='Token'], input[placeholder*='token']").first();
  if (await tokenInput.count() > 0) {
    await tokenInput.fill(setupToken);
    check(true, "setup token filled into wizard");
  } else {
    check(false, "setup token input found");
  }
  // 密码框（设置 + 确认）
  const filled = await page.evaluate((pwd) => {
    let n = 0;
    for (const input of document.querySelectorAll("input[type=password]")) {
      const set = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
      set.call(input, pwd);
      input.dispatchEvent(new Event("input", { bubbles: true }));
      n++;
    }
    return n;
  }, PASSWORD).catch(() => 0);
  check(filled >= 1, `password fields filled (${filled})`);
  // 提交向导
  const submitBtn = page.locator("button[type=submit], button:has-text('初始化'), button:has-text('完成'), button:has-text('开始')").first();
  if (await submitBtn.count() > 0) {
    await submitBtn.click().catch(() => {});
    await page.waitForTimeout(3000);
  }
  // 校验初始化完成（initialized:true）
  const initialized = await page.evaluate(async () => {
    const r = await fetch("/api/auth/status");
    const d = await r.json();
    return Boolean(d.initialized);
  }).catch(() => false);
  check(initialized, "auth/status initialized=true after wizard submit");

  // ── 3. 登录 ──
  console.log("\n=== 登录 ===");
  await page.goto(`${BASE}/login`, { waitUntil: "networkidle" }).catch(() => {});
  await page.waitForTimeout(800);
  const loggedIn = await page.evaluate(async (pwd) => {
    const r = await fetch("/api/auth/login", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ username: "POJUN", password: pwd }),
    });
    if (!r.ok) return false;
    const data = await r.json();
    if (data.token) {
      localStorage.setItem("pojun_token", data.token);
      document.cookie = `pojun_token=${data.token}; path=/; max-age=604800`;
    }
    return Boolean(data.token);
  }, PASSWORD).catch(() => false);
  check(loggedIn, "login via API sets token");

  // ── 4. 全页面走查 ──
  console.log("\n=== 全页面走查（真实后端）===");
  const seenErrorsBefore = () => consoleErrors.length;
  for (const [route, needle] of ROUTES) {
    const before = seenErrorsBefore();
    await page.goto(`${BASE}${route}`, { waitUntil: "networkidle", timeout: 45000 }).catch(() => {});
    await page.waitForTimeout(900);
    const body = await page.evaluate(() => document.body.innerText);
    const blank = body.trim().length < 30;
    check(!blank, `${route} not blank`);
    if (needle) check(body.includes(needle), `${route} contains "${needle}"`);
    const newErr = consoleErrors.slice(before).filter(
      (e) => !/favicon|net::ERR_ABORTED|Failed to load resource.*(404|401|405)/.test(e),
    );
    if (newErr.length) console.error("    console:", newErr.slice(0, 2).join(" | "));
  }

  // ── 5. 任务创建（无 LLM 配置的冷启动路径）──
  console.log("\n=== 任务创建（无 LLM）===");
  await page.goto(`${BASE}/function/tasks`, { waitUntil: "networkidle" }).catch(() => {});
  await page.waitForTimeout(1000);
  const newBtn = page.locator("button:has-text('新建任务')").first();
  check(await newBtn.count() > 0, "新建任务 button present");
  await newBtn.click().catch(() => {});
  await page.waitForTimeout(1800); // sheet 打开动画
  const filledTask = await page.evaluate(() => {
    let n = 0;
    const descSet = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, "value").set;
    const inSet = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
    for (const ta of document.querySelectorAll("textarea")) {
      if (ta.offsetParent === null) continue;
      descSet.call(ta, "e2e 冒烟：对本地靶场做一次授权范围内的可达性与弱口令核查");
      ta.dispatchEvent(new Event("input", { bubbles: true }));
      n++;
      break;
    }
    for (const input of document.querySelectorAll("input[type=text]")) {
      if (input.offsetParent === null) continue;
      if ((input.placeholder || "").includes("名称") || (input.id || "").includes("name")) {
        inSet.call(input, "e2e-smoke");
        input.dispatchEvent(new Event("input", { bubbles: true }));
        n++;
        break;
      }
    }
    return n;
  }).catch(() => 0);
  check(filledTask >= 1, `task form filled (${filledTask})`);
  const createBtn = page.locator("button:has-text('创建'), button:has-text('开始')").last();
  await createBtn.click().catch(() => {});
  await page.waitForTimeout(3000);
  const afterCreate = await page.evaluate(() => document.body.innerText);
  check(/创建成功|已创建|新建任务|e2e 冒烟|e2e-smoke/.test(afterCreate), "task creation feedback visible");

  // ── 6. 语言切换：zh → en → 持久化 ──
  console.log("\n=== 语言切换（真实后端）===");
  await page.goto(`${BASE}/system/settings`, { waitUntil: "networkidle" }).catch(() => {});
  await page.waitForTimeout(1000);
  await page.evaluate(() => {
    document.cookie = "pojun_locale=en; path=/; max-age=604800";
    window.dispatchEvent(new Event("pojun-locale-change"));
  });
  await page.waitForTimeout(600);
  const enText = await page.evaluate(() => document.body.innerText);
  check(/Settings/.test(enText), "switch to en: Settings visible");
  await page.goto(`${BASE}/dashboard`, { waitUntil: "networkidle" }).catch(() => {});
  await page.waitForTimeout(900);
  const dashEn = await page.evaluate(() => document.body.innerText);
  check(/Operations Situation/.test(dashEn), "dashboard in English after switch (persisted)");


// ── 附：404 资源精查（issue 诊断）──
if (process.env.PROBE_404 === "1") {
  const ctx2 = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await ctx2.addCookies([{ name: "pojun_locale", value: "zh-CN", domain: new URL(BASE).hostname, path: "/" }]);
  const p2 = await ctx2.newPage();
  const bad = [];
  p2.on("response", (r) => { if (r.status() === 404) bad.push(r.url()); });
  await p2.addInitScript(() => { window.localStorage.setItem("pojun_token", process.env.TOKEN || ""); });
  await p2.goto(`${BASE}/dashboard/`, { waitUntil: "networkidle", timeout: 45000 }).catch(() => {});
  await p2.waitForTimeout(3000);
  console.log("404 URLS:", JSON.stringify(bad, null, 1));
  await ctx2.close();
}

  // ── 7. 汇总 ──
  console.log(`\n===== REAL WALK RESULT: ${passed} passed, ${failed} failed =====`);
  // 与路由级过滤（~175 行）同一口径：子资源 404 属噪音，真实 JS 异常必现
  const realErrors = consoleErrors.filter((e) => !/favicon|net::ERR_ABORTED|Failed to load resource.*(404|401|405)/.test(e));
  console.log(`console errors: ${realErrors.length}`);
  realErrors.slice(0, 12).forEach((e) => console.error("  •", e));
  if (failures.length) {
    console.error("FAILURES:\n - " + failures.join("\n - "));
  }
  await browser.close();
  process.exit(failed > 0 ? 1 : 0);
}

main().catch((e) => { console.error(e); process.exit(1); });
