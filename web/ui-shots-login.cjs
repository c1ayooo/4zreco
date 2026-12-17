// Re-capture login page in all 5 locales WITHOUT auth token (so /login doesn't bounce).
const { chromium } = require('C:/Users/chu01/AppData/Roaming/npm/node_modules/@playwright/cli/node_modules/playwright-core');
const http = require('http');
const fs = require('fs');
const path = require('path');

const OUT = path.join(__dirname, 'out');
const ROOT = path.join(__dirname, '..', 'screenshots');
const PORT = 18794;

const MIME = {
  '.html': 'text/html', '.js': 'application/javascript', '.css': 'text/css',
  '.svg': 'image/svg+xml', '.png': 'image/png', '.ico': 'image/x-icon',
  '.json': 'application/json', '.txt': 'text/plain', '.woff2': 'font/woff2',
};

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
  const browser = await chromium.launch({ executablePath: 'C:/Program Files/Google/Chrome/Application/chrome.exe' });

  for (const locale of ['zh-CN', 'en', 'ru', 'ja', 'ko']) {
    const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    const page = await ctx.newPage();
    await page.addInitScript((loc) => {
      document.cookie = 'pojun_locale=' + loc + '; path=/; max-age=604800';
      // Mock 登出开关（auth.ts）：让登录页真正渲染出来
      window.localStorage.setItem('pojun_token.mock-logout', '1');
    }, locale);
    await page.goto('http://127.0.0.1:' + PORT + '/login', { waitUntil: 'networkidle', timeout: 45000 }).catch(() => {});
    await page.waitForTimeout(1500);
    await page.screenshot({ path: path.join(ROOT, locale, 'pojun-login.png'), fullPage: false });
    console.log('login done:', locale);
    await ctx.close();
  }

  await browser.close();
  server.close();
  console.log('LOGIN SHOTS DONE');
})();
