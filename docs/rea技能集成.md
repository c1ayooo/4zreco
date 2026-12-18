# rea 技能集成：评估与方案（issue #119）

> 关联 issue：#119「集成 rea 工具及配套 Skills，支持独立适配与脚本化更新」
> 上游：https://github.com/morluto/rea（TypeScript/Node，MIT License，desc:
> "Reverse engineer anything with agents, from app behavior down to native binaries."）
> 侦查基准：上游 main @ eac728f39d5daa45654ba29363b13fe45a383973（2026-12-01）

## 0. 结论（TL;DR）

**采用「技能层集成」**：不整体搬运 rea（248MB Node 重仓、与 4zreco Go 单体架构不匹配），
而是把 rea 最有价值的逆向方法论固化成 3 个 4zreco 内置技能
（`rea-binary-reversing` / `rea-app-behavior-analysis` / `rea-vuln-verification`），
工具侧全部复用 4zreco 已有能力（Bash + 宿主工具 + code_audit/js_audit/流量/资产/证据体系），
并配套 `scripts/sync-rea-skills.sh` 做按 pin 的脚本化更新。
rea 的 bridge 分析器（Ghidra/IDA/Cutter/pwndbg 等）**不做 Go 封装**，理由见 §4。

## 1. rea 能力清单（上游实测）

| rea 资产 | 内容 | 与渗透测试的相关性 |
|---|---|---|
| `.agents/skills/reverse-engineer-anything/SKILL.md`（34KB）+ 8 个 references | 核心方法论：先路由目标类型、摘要优先、Evidence 台账、静态/动态对照、观察-推断-未知三分 | **高**：方法论可移植 |
| `bridge/ghidra` `bridge/ida` `bridge/cutter` `hopper_bridge.py` | 外部反汇编器的 MCP/Python 桥 | 中：本质是把 GUI 工具暴露给 Agent 调 |
| `bridge/android` `bridge/mitmproxy` | APK 拆解/流量捕获桥 | 中：4zreco 已有同能力（apk-reverse skill + 平台 traffic） |
| `bridge/pwndbg` `bridge/pwntools` | 调试/利用开发桥 | 中：宿主 gdb/pwntools 可直接替代 |
| `bridge/native` `bridge/nativeaot` `bridge/process` `bridge/agentenv` | 原生分析/进程捕获/环境打包 | 中低：Bash 原生命令等价；AgentEnv 是 rea 独有产品形态 |
| `docs/guides/native/*`（ELF/PE/Mach-O/Go/Rust/固件）、`docs/guides/runtime/*`（frida/process-capture）、`docs/guides/web/*` | 分格式深挖手册（native-investigation 141KB 等） | 高：知识密度大，按需翻译 |
| `.agents/skills/rea-*`（bug-fix/changelog/ci-tests-audit/tool-design/analysis-optimization） | rea 开发者自用技能 | 无：与渗透目标无关，不搬 |

## 2. 能力映射表（决策依据）

### A. 直接映射（不搬代码，4zreco 已有等价能力）

| rea 能力 | 4zreco 现有等价 | 说明 |
|---|---|---|
| APK 拆解/Jadx/apktool/Frida 桥（bridge/android） | `apk-reverse`（自带 decode/frida-run/rebuild-sign-install 脚本）+ 宿主工具 | 已有，且比桥更贴合平台证据链 |
| 流量捕获（bridge/mitmproxy） | 平台 traffic 捕获（默认开）+ mitmproxy 宿主 | 已有，平台捕获带 MITM 留痕 |
| 浏览器场景回放（capture_browser_scenario） | `playwright-cli` skill | 已有 |
| Electron/JS 静态面 | `js_audit` + `binary-mobile-reversing`（asar 解包节） | 已有 |
| 组件/依赖 → CVE（inspect_go_binary/rust 依赖清单思路） | `go version -m` + `search_vulns`/`scan_with_nuclei` | 已有工具链 |
| 二进制加固检查（inspect_binary_hardening） | Bash `checksec`/`readelf -lW` | 命令级等价 |
| 进程观察（bridge/process） | Bash `strace`/`gdb`/`frida attach` | 命令级等价 |
| 证据/结论台账（Evidence 体系） | `save_evidence` + `record_fact` + `report_finding` | 平台原生，映射关系见 evidence-workflows.zh.md |

### B. 需要新 skill（本 PR 落地）

| rea 方法论 | 新 skill | 原因 |
|---|---|---|
| 原生二进制/固件/打包产物的「先路由-再拆解」工作流 + 分格式手册 | `rea-binary-reversing` | 现有 `binary-mobile-reversing` 以移动端为主、原生二进制只有 4 行；rea 的 native 手册是同类里最全的 |
| 运行时观察（谁执行-观察谁、静态↔动态对照、hook/捕获纪律） | `rea-app-behavior-analysis` | 4zreco 没有独立的「动态行为分析」方法论技能；frida/strace/playwright 散在各处 |
| 逆向结论 → 可复算最小验证（复算/实调/差异对照/台账收口） | `rea-vuln-verification` | `pentest-verification` 是落库前影响阶梯自检，缺「逆向→验证」的技术执行链 |

### C. 工具封装评估（评估后不做）

| 候选 | 决策 | 理由 |
|---|---|---|
| bridge/ghidra、ida、cutter、hopper 的 Go 封装 | **不做** | 这些桥依赖宿主的 GUI/服务端（Ghidra/IDA 进程），封装只是再包一层协议；Bash 直调 headless 命令等价且零维护 |
| rea MCP server 整体接入 | **不做** | 与 4zreco Go 单体 + norma 技能体系不匹配；引入 Node 运行时与 MCP 注册复杂度，收益低于技能层集成 |
| AgentEnv 环境打包（environments/desktop-build） | **不做** | rea 独有产品形态，4zreco 无对应概念（无 AgentEnv 消费者） |
| 固件抽取（extract_firmware） | **不封装，命令直用** | `binwalk -e`/`unblob` 一行命令，技能里写清即可 |

### D. 后续可选（记入演进项，不在本 PR）

- 若现场频繁出现「需要 Ghidra headless 批处理」的诉求，可评估一个轻量
  `scripts/ghidra_headless.sh` 包装（非 Go 工具），先收集用量再决定。

## 3. 取舍理由（为什么不整体搬运）

1. **体积与形态**：rea 仓库 ~248MB，Node/TypeScript，含多 agent 框架适配层
   （.claude-plugin/.cursor-plugin/.codex-plugin）。4zreco 是 Go 单体 + PostgreSQL，
   skills 是 norma 从 `skills/` 目录加载的 SKILL.md——整体搬运意味着引入一整套
   无关运行时，且大部分内容（框架适配、npm 发布、CI）对渗透任务零价值。
2. **能力重叠**：rea 的 APK/流量/浏览器能力 4zreco 已有更贴合自身证据链的实现
   （§2-A），搬运只会制造双通道与维护负担。
3. **方法论才是核心资产**：rea 真正稀缺的是「逆向工作流纪律」——先路由、
   摘要优先、观察/推断/未知三分、静态≠运行、证据台账。这些以 SKILL.md 形式
   翻译成本地技能，成本最低、对模型提示最直接。
4. **许可与可持续**：rea 为 MIT，翻译+注明出处即合规；技能文本随仓库版本化，
   上游更新通过 pin 脚本可控引入（§5），避免「追上游 main」的漂移。

## 4. 三条技能线设计（本 PR 交付）

| skill | 角色 | 绑定（builtinSkillVisibility） | 触发场景 |
|---|---|---|---|
| `rea-binary-reversing` | 执行类 | pentest, worker | ELF/PE/Mach-O/.so、固件、Go/Rust/NativeAOT、打包可执行 |
| `rea-app-behavior-analysis` | 方向+执行 | planner, pentest, worker | 动态 Hook、进程/网络行为、静态↔动态对照（planner 据此判方向） |
| `rea-vuln-verification` | 执行类 | pentest, worker | 签名复算、密钥实调、接口实打、最小 PoC、版本差异对照 |

每个 skill 结构统一：

```
skills/rea-*/
  SKILL.md                    # 触发条件/核心纪律/工作流/工具链映射/输出规范/出处标注
  references/*.zh.md          # 手写中文浓缩参考件（分格式深挖/运行时观察/证据对照）
  references/upstream/*.md    # 上游原文镜像（脚本生成，勿手改）
skills/rea-version.json       # 版本记录：pin/commit/fetched_at/文件-bloб sha 映射
```

## 5. 脚本化更新（scripts/sync-rea-skills.sh）

- **pin**：默认 pin 固化在脚本（当前 eac728f3…），`--pin <commit|tag>` 更新；
  无覆盖时优先读 `skills/rea-version.json` 里的现存 pin。
- **拉取**：blobless 浅克隆（`--filter=blob:none`，248MB 仓库只取选中路径的 blob），
  失败按 `REA_RETRIES`（默认 3）次平方退避重试。
- **转换**：上游 references 原文 + 出处头注（来源/提交/blob sha1）→ 本地
  `references/upstream/` 镜像；**手写 SKILL.md 与 *.zh.md 永不触碰**。
- **diff 后更新**：逐文件 `cmp`，变了才写；`--check` 模式只报告待更新（退出码 2）。
- **幂等**：pin 与上游均不变时，重复运行零文件改动、不重写版本文件
  （fetched_at 只在实际变化时刷新）。
- **映射白名单**：只同步与三条技能线强相关的 5 个 references；
  environments/desktop-build/connection-and-recovery 明确不搬（§2-C 理由）。
- 使用方式与缓存目录（默认 `~/.cache/4zreco/rea-upstream`）见脚本头注释与
  `skills/rea-version.json` 的 note 字段。

## 6. 提示词与注册调整

- `db/db.go` `builtinSkillVisibility`：新增 3 条绑定（§4），启动时
  `seedBuiltinSkillVisibility` 自动插入（ON CONFLICT DO NOTHING，不复活用户开关）。
- `agent/ops_tails.go` `skillRoutingGuidance`（prompt_chain.go 注册的
  `skill_routing` 硬尾巴）：新增二进制/行为分析/逆向后验证三条路由条目，
  并标注「非 APK」边界，与 `binary-mobile-reversing`/`apk-reverse` 不重叠。
- planner 侧无需改尾巴：绑定进表后，planner 的 `skill_index` 块
  （server/assembly.go `SkillIndexBlock`）自动列出其绑定的技能。

## 7. 许可合规

rea 为 MIT License。三个 SKILL.md 与 *.zh.md 头部均注明
「方法论翻译并适配自 morluto/rea（MIT），上游提交 eac728f3…」；
上游原文镜像文件头注含来源/提交/blob sha1；`skills/rea-version.json`
记录 source/license。无代码复制，无二次分发许可风险。

## 8. 质量验证

- `db/rea_skill_integration_test.go`：norma 加载、可见性绑定、出处标注、
  参考件/镜像齐全、版本记录可解析且与镜像一致。
- `agent/rea_skill_routing_test.go`：路由尾巴含三条引导与场景线索，
  rea 条目与移动端技能边界共存。
- 现有守门测试（`TestEveryShippedSkillIsBoundOrExplicitlyOptOut` 等）
  对本 PR 新增目录自动生效：新技能未绑定会直接红。
- 构建门禁：`go build ./...`、`go vet ./db ./agent`、`gofmt -l` 全绿（见 PR 描述）。

## 9. 后续演进

1. 观察三个技能的实际加载率（skill 使用统计），低加载率的条目在
   `skillRoutingGuidance` 里收紧触发词；
2. 上游 rea 更新后按 `--pin` 升级并 review diff（脚本输出已按文件列出变化）；
3. 现场高频需求出现后再评估 §2-D 的 headless 包装。
