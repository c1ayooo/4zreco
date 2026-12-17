// 验收：Kali 全新安装后的首屏向导语言（用法: node web/kali-wizard-check.cjs <locale> [base]）
const { chromium } = require('C:/Users/chu01/AppData/Roaming/npm/node_modules/@playwright/cli/node_modules/playwright-core');

const locale = process.argv[2] || "zh-CN";
const BASE = process.argv[3] || "http://192.168.198.128:8787";

(async () => {
  const b = await chromium.launch({
    executablePath: process.env.CHROME_PATH || "C:/Program Files/Google/Chrome/Application/chrome.exe",
  });
  const pg = await b.newPage({ viewport: { width: 1440, height: 900 } });
  const errs = [];
  pg.on("pageerror", (e) => errs.push(String(e).slice(0, 120)));

  await pg.goto(BASE, { waitUntil: "load", timeout: 30000 });
  await pg.waitForTimeout(2500);
  const htmlLang = await pg.evaluate(() => document.documentElement.lang);
  const url = pg.url();
  const title = await pg.title();
  const bodyText = (await pg.evaluate(() => document.body.innerText)).slice(0, 300).replace(/\n+/g, " | ");

  console.log(JSON.stringify({ locale, htmlLang, url, title, pageErrors: errs }));
  console.log("BODY:", bodyText);

  const okLang = htmlLang === locale || htmlLang.startsWith(locale.split("-")[0]);
  if (!okLang) { console.error(`FAIL: html lang=${htmlLang}, want ${locale}`); await b.close(); process.exit(1); }
  console.log(`PASS: first screen renders in ${locale} (html lang=${htmlLang})`);
  await pg.screenshot({ path: `screenshots/kali-wizard-${locale}.png`, fullPage: false });
  await b.close();
})().catch((e) => { console.error("ERR:", e.message); process.exit(1); });
