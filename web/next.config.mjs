import { fileURLToPath } from "node:url";

// 静态导出：`NEXT_EXPORT=1 next build` 产出纯静态目录到 web/out，可直接丢进
// nginx web 根目录运行。开发(next dev)不设该变量，保留 /api 反代与热更新。
const isExport = process.env.NEXT_EXPORT === "1";
// Vercel demo：整站走 mock，无后端，无需 /api 反代。
const isMock = process.env.NEXT_PUBLIC_MOCK === "1";

// 路径前缀哨兵（issue #34）：构建期写进 basePath，服务期由 Go 替换为实际前缀
// （关闭时替换为空串）。必须与 web/src/lib/base-path.ts 和 server/admin_prefix.go 一致。
const PJ_BASE_SENTINEL = "/__PJ_BASE__";

/** @type {import('next').NextConfig} */
const nextConfig = {
  // 避免父目录的 lockfile 影响根目录推断及资源路径生成。
  turbopack: { root: fileURLToPath(new URL(".", import.meta.url)) },
  reactCompiler: true,
  // 把 dev 后端地址暴露成构建期公共变量：SSE 不走 /api 反代（会缓冲流），
  // 前端 sseUrl 需要知道后端真实地址，否则 AUTOPENTEST_API 改了后端、
  // SSE 仍连默认 8787。普通 API 的 rewrite 仍在服务端运行时读取同名变量。
  env: { NEXT_PUBLIC_AUTOPENTEST_API: process.env.AUTOPENTEST_API ?? "" },
  // 允许从局域网 IP 访问 dev 资源（HMR），按需增删。
  // dev 阶段放开任意 IPv4 来源访问 /_next/* 与 HMR（局域网 IP 变动也不受影响）。
  // 注意：Next 出于安全禁止裸 "*"，需用分段通配；"*.*.*.*" 匹配任意 IPv4。
  allowedDevOrigins: ["*.*.*.*"],
  compiler: {
    removeConsole: process.env.NODE_ENV === "production",
  },
  ...(isExport
    ? {
        // 纯静态导出：无 Node 运行时；图片不经优化；每个路由产出 <route>/index.html。
        output: "export",
        images: { unoptimized: true },
        trailingSlash: true,
        // mock 构建仍是静态导出，但不插入哨兵（无后端，不需要前缀）。
        ...(isMock
          ? {}
          : {
              basePath: PJ_BASE_SENTINEL,
              env: { NEXT_PUBLIC_BASE_PATH: PJ_BASE_SENTINEL },
            }),
      }
    : isMock
      ? {
          // Vercel mock demo：无后端，不需要 /api 反代。
          images: { unoptimized: true },
        }
      : {
          // 开发：把 /api/* 反代到 Go 后端（默认 :8787，可用 AUTOPENTEST_API 覆盖）。
          // 后端默认只绑 IPv4 loopback，localhost 可能先解析到 ::1 而连不上。
          async rewrites() {
            const backend = process.env.AUTOPENTEST_API ?? "http://127.0.0.1:8787";
            return [{ source: "/api/:path*", destination: `${backend}/api/:path*` }];
          },
        }),
};

export default nextConfig;
