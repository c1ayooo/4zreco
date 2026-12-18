// 改名前写入浏览器localStorage 与 Cookie 的键。服务端升级不会改写它们，所以
// 在这里做一次性迁移：新键没有而旧键有值，就搬到新键，再删掉旧键。否则升级
// 当天全员被登出、语言与列表偏好回到默认。
//
// 旧令牌最长 7 天过期；偏好键没有过期时间，这段要留到可以确认没有改名前写入
// 的浏览器为止（rename-compat）。
const LEGACY = "pojun"; // rename-compat
const CURRENT = "4zreco";
const LEGACY_KEY = /^pojun([_.:]|$)/; // rename-compat
const COOKIE_MAX_AGE = 7 * 24 * 60 * 60;

// 改名前随令牌一起写的 Cookie，以及界面语言 Cookie。其余 Cookie 都是几分钟的
// 挑战票据，不需要迁。语言 Cookie 的新名不带产品名（内联在未登录页的 HTML 里）。
const LEGACY_COOKIES: ReadonlyArray<readonly [legacy: string, current: string]> = [
  [`${LEGACY}_token`, `${CURRENT}_token`],
  [`${LEGACY}_locale`, "ui_locale"],
];

function readCookie(name: string): string | null {
  const m = document.cookie.match(new RegExp(`(?:^|; )${name}=([^;]*)`));
  return m ? decodeURIComponent(m[1]) : null;
}

function writeCookie(name: string, value: string, maxAge: number): void {
  document.cookie = `${name}=${encodeURIComponent(value)}; path=/; max-age=${maxAge}; samesite=lax`;
}

/** 把改名前写入的 localStorage 键与 Cookie 迁到新名。幂等，可在任意入口调用。 */
export function migrateLegacyStorage(): void {
  if (typeof window === "undefined") return;

  // 键名规则与代码里的改名一致：把开头的旧名换成新名，其余不动。
  const legacyKeys: string[] = [];
  for (let i = 0; i < localStorage.length; i++) {
    const key = localStorage.key(i);
    if (key && LEGACY_KEY.test(key)) legacyKeys.push(key);
  }
  for (const key of legacyKeys) {
    const next = CURRENT + key.slice(LEGACY.length);
    const value = localStorage.getItem(key);
    if (value !== null && localStorage.getItem(next) === null) {
      localStorage.setItem(next, value);
    }
    localStorage.removeItem(key);
  }

  for (const [legacy, next] of LEGACY_COOKIES) {
    const value = readCookie(legacy);
    if (value === null) continue;
    if (readCookie(next) === null) writeCookie(next, value, COOKIE_MAX_AGE);
    writeCookie(legacy, "", 0);
  }
}
