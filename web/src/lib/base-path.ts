// 前端唯一 URL 基址来源（issue #34）。
//
// 构建期 NEXT_PUBLIC_BASE_PATH 被内联成哨兵 /__PJ_BASE__，Go 在服务期替换为
// 当前路径前缀（关闭时替换为空串）。因此这里不要在运行时读 location 推断前缀：
// 保存前缀后旧页面必须刷新，由服务端重新下发带新前缀的 HTML。
export const BASE_PATH_SENTINEL = "__PJ_BASE__";

const RAW_BASE = process.env.NEXT_PUBLIC_BASE_PATH ?? "";

export function basePath(): string {
  return RAW_BASE;
}

export function withBase(p: string): string {
  if (!p) return p;
  // 绝对 URL（https://…、mailto:…）与协议相对 URL 原样返回。
  if (/^[a-z][a-z0-9+.-]*:/i.test(p) || p.startsWith("//")) return p;
  if (!p.startsWith("/")) return p;
  if (!RAW_BASE) return p;
  // 幂等：已经带前缀（或被 Go 替换成实际前缀）的路径不再重复拼接。
  if (p === RAW_BASE || p.startsWith(RAW_BASE + "/")) return p;
  return RAW_BASE + p;
}
