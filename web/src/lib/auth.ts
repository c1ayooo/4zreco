import { migrateLegacyStorage } from "@/lib/legacy-storage";

const TOKEN_KEY = "4zreco_token";
const COOKIE_MAX_AGE = 7 * 24 * 60 * 60; // 7 天（秒）

// 改名前写入的令牌与偏好键先迁到新名。放在模块顶层是有意的：受保护页面的布局
// 在渲染前就会求值本模块，页面里的 localStorage 初读因此已经拿到新键。
if (typeof window !== "undefined") migrateLegacyStorage();

export interface CurrentUser {
  id: string;
  name: string;
  username: string;
  email: string;
  avatar: string;
  role: string;
}

export const auth = {
  getToken(): string | null {
    if (typeof window === "undefined") return null;
    // Mock demo：无真实登录，返回一个假 token 让路由守卫放行、直接进主界面；
    // 写 localStorage["4zreco_token.mock-logout"]="1" 可模拟「已登出」，预览登录页。
    if (localStorage.getItem(`${TOKEN_KEY}.mock-logout`) === "1") return localStorage.getItem(TOKEN_KEY);
    return localStorage.getItem(TOKEN_KEY) ?? (process.env.NEXT_PUBLIC_MOCK === "1" ? "mock-demo" : null);
  },

  setToken(token: string): void {
    localStorage.setItem(TOKEN_KEY, token);
    // 同步写 cookie，供 Next.js middleware 服务端读取
    document.cookie = `${TOKEN_KEY}=${encodeURIComponent(token)}; path=/; max-age=${COOKIE_MAX_AGE}; SameSite=Lax`;
  },

  clearToken(): void {
    // mock demo：登出必须落「已登出」标记，否则 getToken 的 mock-demo 兜底
    // 会把用户立刻送回主界面，登录页永远停不住。
    if (process.env.NEXT_PUBLIC_MOCK === "1") {
      localStorage.setItem(`${TOKEN_KEY}.mock-logout`, "1");
    }
    localStorage.removeItem(TOKEN_KEY);
    document.cookie = `${TOKEN_KEY}=; path=/; max-age=0`;
  },

  // 从 JWT payload 的 sub 字段解析当前用户，仅用于展示，不做签名验证。
  getCurrentUser(): CurrentUser | null {
    const token = this.getToken();
    if (!token) return null;
    try {
      const parts = token.split(".");
      if (parts.length !== 3) return null;
      // base64url → base64
      const payload = JSON.parse(atob(parts[1].replace(/-/g, "+").replace(/_/g, "/")));
      const username: string = payload.sub ?? "4ZRECO";
      return { id: "1", name: username, username, email: "", avatar: "", role: "operator" };
    } catch {
      return null;
    }
  },
};
