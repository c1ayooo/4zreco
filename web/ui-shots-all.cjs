// Capture ALL gallery pages in all 5 locales from the war-room console UI (mock build).
const { chromium } = require('C:/Users/chu01/AppData/Roaming/npm/node_modules/@playwright/cli/node_modules/playwright-core');
const http = require('http');
const fs = require('fs');
const path = require('path');

const OUT = path.join(__dirname, 'out');
const ROOT = path.join(__dirname, '..', 'screenshots');
const PORT = 18793;

const MIME = {
  '.html': 'text/html', '.js': 'application/javascript', '.css': 'text/css',
  '.svg': 'image/svg+xml', '.png': 'image/png', '.ico': 'image/x-icon',
  '.json': 'application/json', '.txt': 'text/plain', '.woff2': 'font/woff2',
};

// name → route (query params drive detail-page tabs; mock ids: t-acme-web / f-1)
const PAGES = [
  ['dashboard', '/dashboard'],
  ['tasks', '/function/tasks'],
  ['task-detail', '/function/tasks/detail?id=t-acme-web'],
  ['task-overview', '/function/tasks/detail?id=t-acme-web&tab=overview'],
  ['task-coverage', '/function/tasks/detail?id=t-acme-web&tab=coverage'],
  ['chat', '/chat'],
  ['findings', '/function/findings'],
  ['finding-detail', '/function/findings/detail?id=f-1'],
  ['traffic', '/function/traffic'],
  ['assets', '/function/assets'],
  ['egress', '/system/egress'],
  ['vulnintel', '/system/vulnintel'],
  ['skills', '/system/skills'],
  ['mcp', '/system/mcp'],
  ['agents', '/system/agents'],
  ['llm', '/system/llm'],
  ['hostenv', '/system/hostenv'],
  ['c2', '/system/c2'],
  ['logs', '/system/logs'],
  ['settings', '/system/settings'],
  ['login', '/login'],
];

const LOCALES = ['zh-CN', 'en', 'ru', 'ja', 'ko'];

const server = http.createServer((req, res) => {
  let p = decodeURIComponent(req.url.split('?')[0]);
  if (p.endsWith('/')) p += 'index.html';
  let file = path.join(OUT, p);
  if (!fs.existsSync(file) || fs.statSync(file).isDirectory()) {
    if (fs.existsSync(file + '.html')) file = file + '.html';
    else if (fs.existsSync(path.join(file, 'index.html'))) file = path.join(file, 'index.html');
    else file = path.join(OUT, 'index.html');
  }
  const ext = path.extname(file);
  res.setHeader('Content-Type', MIME[ext] || 'application/octet-stream');
  fs.createReadStream(file).pipe(res);
});

(async () => {
  await new Promise((r) => server.listen(PORT, '127.0.0.1', r));
  console.log('mock server on', PORT);
  const browser = await chromium.launch({ executablePath: 'C:/Program Files/Google/Chrome/Application/chrome.exe' });

  for (const locale of LOCALES) {
    const dir = path.join(ROOT, locale);
    fs.mkdirSync(dir, { recursive: true });
    const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    const page = await ctx.newPage();
    await page.addInitScript((loc) => {
      window.localStorage.setItem('pojun_token', 'mock-token');
      document.cookie = 'pojun_locale=' + loc + '; path=/; max-age=604800';
    }, locale);

    for (const [name, route] of PAGES) {
      await page.goto('http://127.0.0.1:' + PORT + route, { waitUntil: 'networkidle', timeout: 45000 }).catch(() => {});
      await page.waitForTimeout(1500);
      await page.screenshot({ path: path.join(dir, 'pojun-' + name + '.png'), fullPage: false });
    }
    // ---- 交互特写：FOFA 配置抽屉与设置页高级态 ----
    await page.goto('http://127.0.0.1:' + PORT + '/system/mcp', { waitUntil: 'networkidle', timeout: 45000 }).catch(() => {});
    await page.waitForTimeout(1200);
    const fofaEdit = page.locator('[data-slot=card]:has-text("fofa") [data-slot=card-title]').first();
    if (await fofaEdit.count()) {
      await fofaEdit.click();
      await page.waitForTimeout(1000);
      await page.screenshot({ path: path.join(dir, 'pojun-mcp-fofa.png'), fullPage: false });
    }
    await page.goto('http://127.0.0.1:' + PORT + '/system/settings', { waitUntil: 'networkidle', timeout: 45000 }).catch(() => {});
    await page.waitForTimeout(1200);
    const adv = page.locator('#show-advanced');
    if (await adv.count()) {
      await adv.click();
      await page.waitForTimeout(600);
      await page.screenshot({ path: path.join(dir, 'pojun-settings-advanced.png'), fullPage: false });
    }

    // ---- 移动端 3 张（390x844）：对话 / 任务 / 设置 ----
    const mctx = await browser.newContext({ viewport: { width: 390, height: 844 } });
    const mpage = await mctx.newPage();
    await mpage.addInitScript((loc) => {
      window.localStorage.setItem('pojun_token', 'mock-token');
      document.cookie = 'pojun_locale=' + loc + '; path=/; max-age=604800';
    }, locale);
    for (const [name, route] of [['mobile-chat', '/chat'], ['mobile-tasks', '/function/tasks'], ['mobile-settings', '/system/settings']]) {
      await mpage.goto('http://127.0.0.1:' + PORT + route, { waitUntil: 'networkidle', timeout: 45000 }).catch(() => {});
      await mpage.waitForTimeout(1500);
      await mpage.screenshot({ path: path.join(dir, 'pojun-' + name + '.png'), fullPage: false });
    }
    await mctx.close();

    console.log('locale done:', locale);
    await ctx.close();
  }

  await browser.close();
  server.close();
  console.log('ALL SCREENSHOTS DONE');
})();
