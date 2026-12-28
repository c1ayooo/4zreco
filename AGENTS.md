# AGENTS.md — AI 协作规范（Agent Harness 指引）

> 本文件给在本仓库工作的 AI 编码代理（Claude Code / ZCode / Codex 等）看。
> 目标：不读聊天记录也能正确构建、测试、发版，不踩已知的坑。
> 人读的文档见 [README.md](README.md) 与 [docs/](docs/)。

## 0. 项目一句话

4zreco = AI 自主渗透测试平台（Go 单体后端 + Next.js 静态导出前端 + PostgreSQL 唯一存储）。
planner/worker 双角色多 Agent 自主推进，双图架构（资产图×探索图），三层拦截规则，全程证据留痕。
接手自已删除的原作者仓库（基线 v0.3.15），现为独立演进项目，仓库 `c1ayooo/4zreco`。**仅供授权测试**（README 免责条款）。
项目曾用名 破军 / Pojun（更早 ARTEX）：保留旧名的行一律带 `rename-compat` 标记，规则见 §4。

## 1. 常用命令

```bash
# 后端构建（两条都要能过）
go build ./...

# 前端：类型检查 + 静态导出（注意：必须在 web/ 目录下跑；NEXT_EXPORT=1 是 Git Bash 语法，
# 不要用 `npm run build:static`——Windows cmd 下该 script 里的环境变量语法会挂）
cd web && npx tsc --noEmit
cd web && NEXT_EXPORT=1 npx next build

# 全量测试：连真 PG（Docker），-p 1 不能去（跨包死锁），先给新鲜库（共享库跑多轮会撞
# 固定名 fixture 的唯一键，产生假失败）
docker run -d --name 4zreco-audit-pg -e POSTGRES_PASSWORD=zrecotest -e POSTGRES_USER=zreco \
  -e POSTGRES_DB=zreco -p 15432:5432 postgres:16-alpine
# 注意：DROP/CREATE 必须拆成两条 -c。psql 单条 -c 的多语句会被 PG 当成一个隐式
# 事务块，DROP DATABASE 在事务块里跑会报 cannot run inside a transaction block
docker exec 4zreco-audit-pg psql -v ON_ERROR_STOP=1 -U zreco -d postgres \
  -c "DROP DATABASE IF EXISTS zreco_ci" -c "CREATE DATABASE zreco_ci OWNER zreco"
ZRECO_PG_DSN="postgres://zreco:zrecotest@127.0.0.1:15432/zreco_ci?sslmode=disable" go test -p 1 ./... -count=1

# 发版构建（本机交叉编译验证用；正式发版靠 CI）
ZRECO_SKIP_FRONTEND=1 ZRECO_SKIP_NPM_CI=1 ZRECO_COMPRESS=0 ZRECO_PACKAGE=0 \
  ZRECO_OUTPUT=/abs/path/4zreco ./build.sh --target linux/amd64
```

## 2. 测试基线（判定 FAIL 是否与你有关）

- **已知负载性 flaky**（单跑必过，全量偶发，勿当回归）：
  `TestNotifyDigestSegmentsAndDefersRemainder`（共享库脏数据）、
  `TestChatUnavailableReasonDistinguishesStates`（Windows TempDir 清理竞态）、
  `TestFindingTrafficAPIAndExport`、`TestFindingTrafficArchiveV3RoundTripAndRetry`、
  `TestTrafficRetentionStatusEndpoint`、`TestRecoverTaskFileStagingRestoresOrFinishes`
  （Windows 下 traffic 索引/transcripts 句柄未释放，TempDir 清理 unlinkat 报 directory is not empty）。
- **判定法**：`go test ./server/ -run <name> -count=1` 单跑，过 = 环境问题。
- **Windows 特有**：`evidence` 目录 fsync 已做 GOOS 分支；不要引入依赖目录 fsync 的新代码。

## 3. 发版流程（tag → CI → Release）

1. `CHANGELOG.md` 补节（**编辑前确认锚点存在**——历史上 str.replace 锚点失配静默吞过整节）。
2. commit → push main → `git tag v0.3.x` → push tag → GitHub Actions 自动出 5 平台 zip + SHA256SUMS + Docker + Release。
3. CI 门禁与本地等价：`go build ./...`、`go test -p 1`（真 PG）、前端 tsc + `NEXT_EXPORT=1 next build`。
4. **提示词改动会随 `SeedPromptVersioned` 自动下发**已部署实例（用户手改过的不受影响）——改 worker/planner 默认模板不用写迁移。
5. **拦截规则新增走 seed 批次**（v1…v5 先例）：除 `seedBuiltinInterceptRulesBatch` 外**必须**配按名补种 + enabled 工具集合并（v4/v5 有真实升级路径缺陷教训：flag 早退会吞掉新规则）。
6. git push 对 github.com 常因本机代理抖动失败——`git -c http.proxy= -c https.proxy= push` 直连 + 重试循环（30-45s 间隔）+ `git ls-remote` 确认落地。
7. **改名后的首个 Release 发出来之后**：核对 `.github/workflows/macos-install-smoke.yml` 的
   `ZRECO_SMOKE_VERSION`（现钉 `v0.4.141`）就是它。在那之前该工作流会在下载发行包一步失败，
   属于预期，不是回归。

## 4. 关键坑（真实踩过的）

- **默认构建不含前端**：`go build ./cmd/4zreco` 出的是 stub（页面报「前端未内嵌」）。内嵌必须
  `-tags embedui` 且先 `cp -r web/out server/webui/dist`。别把无 tags 的现场编译版当正式版部署。
- **dev 版本号禁用一键更新**：`CompareVersions` 只认纯净三段式；`0.3.95-dev` 这类会被判不可比较。
  本机交叉编译验证时传 `ZRECO_BUILD_VERSION` 要注意。
- **next build 的 cwd 必须是 `web/`**——曾在 `web/src` 下误跑，产物 `.next` 被 `git add -A` 带进仓库。
- **短 sleep 等定时器的测试不许写**：`1ms 超时 + sleep 2ms 断言` 在 CI 高负载翻车（本地必过）。
  用有界轮询。
- **工具实现了必须注册**：`agent/tools_*.go` 里的领域工具要进
  `PlannerTools/WorkerTools/MainAgentTools` 三张清单（tools.go / tools_insert.go），
  还要考虑 `agent/toolcatalog.go` 的 BuiltinToolSeeds。listener（v0.3.87）和
  list_worker_traces（v0.3.89）都栽过「实现了没注册」。
- **静态导出不支持服务端 redirect()**：会被静默丢弃、路由导出成 404 页。用客户端
  `router.replace`（v0.3.88 根路由修复先例）。
- **纯读工具用 readTool/readExpTool**：writeTool 会丢 ReadOnly/Concurrent 标记，被调度串行化。
- **不要在对话/报告里写**：FOFA key、LLM API key、任何密码明文——凭据只进运行时配置。
- **命名规则（项目已改名 4zreco，曾用名见 §0）**：
  - 品牌、二进制、路径、服务名用 `4zreco`；原文全大写的语境保持大写 `4ZRECO`
    （登录用户名、JWT subject、mihomo 分组名、iptables 链）。
  - **不能以数字开头的标识符用 `zreco`**：Go 标识符（`ZrecoXxx`）、环境变量前缀 `ZRECO_`、
    Linux 用户与数据库角色。cookie/localStorage 键可以数字开头（`4zreco_token`）；
    界面语言 cookie（`ui_locale`）与构建代次 meta（`app-build`）刻意用中性名：
    前者的 boot 脚本内联在每个导出页、后者由服务端注入每个文档响应，都落在
    未登录可达的 HTML 里，「认证面无产品名」门禁不许那里出现新旧名。
  - 旧名只许出现在**同一行带 `rename-compat` 标记**的地方（CI「Legacy name gate」），
    且必须有存在理由：兼容层（`envcompat`、`web/src/lib/legacy-storage.ts`、install.sh
    的旧布局迁移、旧 cookie/标记/链名回读）、不归本仓库管的上游地址（`chu0119/pojun-skill` 等，rename-compat）、
    绑定既有数据的卷/网络/库名。CHANGELOG 已发布段落、`docs/改名影响面与执行计划.md`
    与词表校验快照属于历史记录，豁免。
  - **读环境变量一律走兼容层**：Go 用 `envcompat.Get("后缀")`——`ZRECO_X` 优先，没设时
    回读旧前缀（`POJUN_X`，rename-compat）；shell 用 `zreco_env_fallback`。别新写裸
    `os.Getenv("ZRECO_…")`，老部署的环境变量还是旧前缀。
  - 这些是**持久化标识，改了就出事故**：vault AAD `pojun-vault-v1`（rename-compat，改了
    密文解不开）、Docker 数据卷/网络名与既有部署的库名、路径前缀哨兵 `__PJ_BASE__`。
  - install.sh 顶部 `LEGACY_HELPERS` 段是改名前布局（旧目录/服务名/`.env` 前缀）的迁移逻辑，
    改它必须跑 `bash scripts/install_legacy_test.sh`。compose 服务名是 `4zreco`，
    jq 里要写 `.services."4zreco"`。
- **范围控制 S 系列（v0.4.134，内部版下放）的不变量**——改这些入口时必须成对维持，
  否则会把「智能体自授权」的口子重新撕开：
  - 两个硬谓词：**授权** = `state='approved' AND source<>'auto'`；**覆盖** =
    `state IN ('approved','coverage')`。`loadScopeBaseline`/`ScopeAllowsHost`/
    `ClassifyAssetsForTask`/`CandidatesInApprovedScope` 只认授权谓词。
  - `AddAgentScope(source="agent")` 落 `pending`（批准前不放行）；只有 goals 拆解
    （`scopeSource="manual"`）与运营者 UI 直接 approved。拒绝公共后缀与过宽网段。
  - `http_request`/`session_login` 发送**前**判范围（`targetScopeError`），
    查询失败 fail-closed；拦截记 `scope_violations`（best-effort，不阻断拦截）。
  - `scopeGuardError` 是硬守卫（fail-closed）：fact/finding 锚点只能自有范围资产；
    `scopeWarning` 是放行后的归因提示，两者都要接。
  - `insert_assets` 写前过 `CheckAssetCandidatesIntercept` + `CandidatesInApprovedScope`：
    拦截命中不落库；越界资产全局登记 + 隔离区（不挂任务）。
  - 自动扩范围（`AddAutoScope`）只认运营者基线；无基线的老任务
    `CandidatesInApprovedScope`/锚点过滤保持兼容放行（`hasScope=false`）。
  - IP 出口 P0：代理池「已配置但全部熔断」必须失败关闭（traffic 上游回调与
    `Manager.ProxyAddr` 两处都要）；启动时不再自动接管本机 Clash 端口。
  - 管理面加固 #34（v0.4.135）：四个设置键 `admin.path_prefix_enabled/path_prefix/`
    `admin.host_allow_enabled/host_allowlist` 刻意不进 settingsPayload（诊断包不带
    Host 拓扑）；adminGuard 在 securityHeaders 外壳层，全关时逐字段透传；路径前缀
    哨兵 `__PJ_BASE__` 三处常量（next.config.mjs/base-path.ts/admin_prefix.go）必须
    一致，CI 两道门禁 + 前端根绝对 URL 必须过 `withBase()`/`sseUrl()`（例外行要
    `base-path-allow` 注释）；TOTP 状态 `data/mfa` 在 workspaceProtectedDirs 且
    wsSecret 全 handler 拦截；改这层保留 admin_guard_host/prefix、mfa_api、totp、
    prefix_transform、listen_addr、workspace_protected、webui_embed 测试。
  - 守门测试：`db/task_scope_s0_test.go`、`db/task_scope_s1_test.go`、
    `db/company_scope_state_test.go`、`db/task_asset_quarantine_test.go`、
    `db/scope_violations_test.go`、`agent/scope_s0_test.go`、`agent/scope_s1b_test.go`、
    `agent/scope_s2_test.go`、`server/assets_scope_test.go`、`server/proxypool_test.go`
    的 `TestExtractExitIPV4AndV6`。
- **测试里改 PATH 再读体检结果**：`hosttools.Inventory()` 带进程级 60s 缓存。`t.Setenv("PATH", …)`
  之后先 `hosttools.InvalidateInventory()` 再探测，并用 `t.Cleanup` 再清一次——否则读到的是
  上一个测试留下的探测结果（先例：`hosttools/hosttools_test.go`、`server/hostenv_job_test.go`）。

## 5. 目录速览

```
cmd/            入口（4zreco / 4zreco-hostd 特权助手 / 4zreco-maint 维护工具）
agent/          多 Agent 层（planner/worker/mainagent 提示词与工具；三张工具清单在 tools.go/tools_insert.go）
db/             PostgreSQL 唯一存储（schema.sql 幂等迁移；拦截规则 seed 批次 v1-v5）
server/         HTTP 面与引擎调度（全部路由注册在 server.go:680-1000 一带）
intercept/      三层拦截（规则+LLM judge+ask 审批；judge prompt 在 prompt.go）
listener/       回连接收器；guard/        审批门（Attributions 已回流 planner 态势）
traffic/ vulnintel/ llmpool/ selfupdate/ report/（手写 OOXML，勿引第三方文档库） skills/
envcompat/     环境变量读取（ZRECO_ 前缀优先，没设时回读旧前缀；新代码别绕开它）
web/            Next.js 前端（src/app 路由；lib/api.ts 单一 API 封装）
docs/           设计文档 + 阶段报告（按日期命名的是阶段性快照，越新的越权威）
```

## 6. 文档权威顺序（同一话题以新为准）

`docs/深度优化方案-2026-10-31.md`（当前路线图）> `docs/产品全面体检-2026-10-31.md`（缺陷基线）>
`docs/模型路由策略.md`（模型选型）> `docs/红队能力建设-2026-10-30.md` > `docs/产品优化清单-2026-10-29.md`
（历史，35% 完成度快照）。部署与排障：`docs/部署手册.md`（含 LAN 源安装配方）。
接手背景：`docs/项目交接文档.md`。
