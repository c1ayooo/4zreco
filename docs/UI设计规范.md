# 4zreco UI 设计规范（4zrcin 设计语言）

> 版本：2026-12-17 · v0.14 设计语言对齐 4zrcin（安全运营面板）
> 适用范围：`web/` 全部页面。新页面/改版必须按本规范执行；与本文件冲突的旧样式逐步淘汰。
> 来源：整套令牌、组件配方与外壳语言移植自本地 `~/4zrcin`（`web/src/app.css` + `web/packages/ui`），
> 明/暗两套完整令牌 × 十套系列强调色全部迁入，`forge` 为默认系列。

## 1. 视觉基调

- **产品脸面**：暗色是默认主题（深空画布 `#05070a` + 卡片 `#080b10`），亮色是完整等价的冷白纸面
  （`#f2f5f9` + 纯白卡片）。所有中性色带一点冷蓝，两套主题同一气质。
- **颜色预算 60-30-10**：60% 画布 `--background`；30% 容器/surface + 细线；10% 品牌强调 `--primary`
  （CTA、激活标记、焦点环）。语义色（success/warning/info/caution/destructive/stopped）是判定结果
  不是装饰，只以小面积 tint（/12 底 + /25 边）出现。状态永远带文字，不允许只靠颜色区分。
- **系列轴**：`html[data-series]` 换强调色身份（`--primary/--primary-solid/--ring/色块`），共十套
  （ops/spider/neural/factory/nebula/forge/works/ion/park/hq），明暗各自成对，任意组合成立；
  系列不改语义色与 ink 阶梯。持久化 `localStorage['aspect-series']`，首帧由 theme-boot 定稿。
- **文本四级 ink**：`--ink-1/2/3`（`text-ink/text-ink-2/text-ink-3`）；层级来自 ink + 字重 + 字号，
  不靠单一灰。
- **卡片分离靠 tint + hairline 边框，不靠阴影堆叠**；浮置卡片一律纯色——禁 backdrop-blur、
  环境光斑、大面积渐变。
- **圆角**：`--radius: 6px`；`rounded-md`=6、`lg`=8、`xl`=10；按钮 xs/sm 封顶 10px。
- **密度**：正文 12-14px；数字列一律 `font-mono tabular-nums`；中文行高 ≥1.55。

## 2. Token（唯一真值 `src/app/globals.css`）

- 语义变量沿用 shadcn 命名（`--background/--card/--primary/--muted/--border/--ring/--success/
  --warning/--info/--destructive/--sidebar-*`），值全部来自 4zrcin 令牌；另有
  `--primary-solid/--primary-solid-hover/--hairline/--surface-1/2/3/--ink-*/--actor-1..8/
  --signal-attention/live/--sev-low..critical`。
- 页面**禁止**手写调色板类（`text-blue-500` 等）与 hex/oklch 字面量；统一语义令牌或在
  `src/lib/status.ts` 映射。画布/终端例外。
- 字体：全站一套字面（4zrcin 同款）——`JetBrains Mono`（拉丁与数字，400/500/700/800 本地打包）+
  `Noto Sans SC Variable`（中文，100-900 可变字重轴，按 unicode-range 切片）。运行时不拉远端字体。
  旧 data-font 切换保留但默认字体即上述栈。
- 阴影三档：`--shadow-soft`（卡片）、`--shadow-lifted`（tooltip）、`--shadow-elevated`（弹层）。

## 3. 布局与外壳（`src/styles/console.css`）

- 一级信息架构固定 5 个作战域：**态势 / 目标 / 战果 / 行动 / 系统**（`sidebarItems` 唯一来源）。
- **浮置卡片外壳**：根容器四周 12px + 列间 12px（`.c-app` 的 padding/gap）；rail、状态栏、顶栏、
  内容卡片落同一条边——rail 是 `surface-1` 底的圆角卡，状态栏与顶栏是 `card` 底圆角卡
  （hairline 边 + `--shadow-soft`），`.c-body` 统一横向内边距使业务卡片与顶栏卡片对齐。
- rail 70px（图标 + 域标签，当前域 = soft 主色底 + 左侧 3px primary 条）；顶栏含面包屑 +
  域内子导航（当前项 = raised surface `surface-3`，不占强调色）+ 搜索 + 通知 + 主题菜单 + 账户。
- 移动（≤900px）：隐藏 rail，底部 5 域浮置卡导航；顶栏收窄。
- 主题入口唯一：顶栏 `ThemeMenu`（`app/(main)/_components/sidebar/theme-menu.tsx`）——浮层里
  明/暗两键 + 十套系列色块。

## 4. 组件配方（`src/components/ui/*`）

- **Button**：`default` = 实心 CTA 读 `--primary-solid`（每屏至多一个）；`outline/secondary/ghost`
  次操作；`destructive` 实心危险动作；`soft` 主色 tint（工具条「启动/进入」）；`link`。新能力：
  `active`（选中态覆盖 + aria-pressed）、`loading/loadingLabel`（内建忙碌态）。高度沿用
  h-8/h-7/h-6 体系，圆角封顶 min(--radius-md, 9-10px)。
- **Badge**：语义 tint 变体 `success/warning/caution/info/primary/muted/danger`（/12 底 + /25 边 +
  同色文字）+ 中性 `default/secondary/outline`；`size="sm"` 紧凑方角档。
- **Card** = 4zrcin Panel：card 底 + hairline 系边 + 1px 柔影；浅色标题条
  （surface-2 42% 混色 + 底部 hairline）；禁止卡中卡、禁止叠阴影。
- **Input/Textarea/Select**：6px 圆角 + `surface-2/50` 半透底 + hover 提亮边 + 焦点环
  （`ring-ring/50`）；Select 弹层 hairline + elevated 阴影。
- **表格**：容器单层圆角边框；行 hover `bg-muted/50`；宽表 `table-fixed` + 列按重要性
  `hidden {sm|md|lg}:table-cell` 收窄。
- 弹窗 Dialog/Sheet、确认 AlertDialog、反馈 sonner、空态 Empty、加载 Skeleton 全部沿用
  shadcn 组件，样式随令牌自动换皮。

## 5. 页面骨架

- 页头模式（对齐 4zrcin 信息层级）：eyebrow（10px mono 大写）→ h1（20px/600）→ 一句说明
  （12px ink-2）→ 右侧动作组（主操作 default + 次操作 outline/ghost）。副标题只写一句，
  不堆功能说明段落。
- 四态齐备：首屏 Skeleton（对齐真实行高）、空态 Empty、错误 Alert destructive + 重试、
  成功 toast（sonner）。
- 页面级 sticky 头部统一 `top: var(--statusbar-h)`；全屏页（任务/漏洞详情）保持自有头部。

## 6. 动效

- 只保留高信号反馈：`animate-spin`（提交中）、`animate-pulse`（运行/骨架）、弹层出入、
  120-160ms 颜色过渡、按钮按压 `scale: 0.985`。禁入场淡入/错峰上浮/扫描线/呼吸光晕。
- `prefers-reduced-motion` 下停位移、保留颜色反馈；无限循环压成 1 次。

## 7. 无障碍与验收

- 全局 focus-visible 环（2px、ring 70% 透明、offset 2px）；图标按钮必须 `aria-label`；
  状态徽标带文字。
- 每页验收：暗/亮 + 至少一个非默认系列截图核对；1280/375 两档无横向溢出；
  主操作每屏一个 default；危险操作走 AlertDialog；数字列 mono + tabular-nums。
- 多主题截图存档：`screenshots/theme-check/`（dark-forge/spider/ops/ion、light-forge/nebula、
  主题菜单浮层、GitHub 情报页、空间测绘页）。
