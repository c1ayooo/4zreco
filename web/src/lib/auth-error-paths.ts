// 哪些路径的 401 表示「凭据本身错了」而不是「会话失效」
// （ARTEX 对照下放计划 P4，docs/ARTEX对照下放计划-2026-12-20.md）。
//
// 后端约定：登录与登录阶段 TOTP 校验在密码/验证码错误时返回 401（此时还没有
// 会话可登出）；其余一切 401 都表示会话缺失/过期/被吊销。会话有效前提下的
// 「旧密码错误 / 再认证验证码错误」返回 403，同样不触发登出。
const CREDENTIAL_401_PATHS = new Set(["/auth/login", "/auth/mfa/verify"]);

export function shouldLogoutOn401(path: string): boolean {
  return !CREDENTIAL_401_PATHS.has(path);
}
