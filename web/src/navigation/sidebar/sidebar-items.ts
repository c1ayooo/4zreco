import {
  Activity,
  Ban,
  BellRing,
  BookOpen,
  Bot,
  Brain,
  Bug,
  Cable,
  CircleHelp,
  ClipboardList,
  Crosshair,
  FolderKanban,
  FolderOpen,
  FolderSync,
  GitBranch,
  LayoutDashboard,
  type LucideIcon,
  MessageSquare,
  MonitorCog,
  Network,
  Plug,
  Radar,
  RadarIcon,
  RadioTower,
  ScrollText,
  Settings2,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Target,
  Terminal,
  TerminalSquare,
  Wrench,
} from "lucide-react";

export type NavBadge = "new" | "soon";

export interface NavSubItem {
  id: string;
  title: string;
  url: string;
  icon?: LucideIcon;
  badge?: NavBadge;
  disabled?: boolean;
  newTab?: boolean;
}

interface NavItemBase {
  id: string;
  title: string;
  icon?: LucideIcon;
  badge?: NavBadge;
  disabled?: boolean;
  newTab?: boolean;
}

export interface NavMainLinkItem extends NavItemBase {
  url: string;
  subItems?: never;
}

export interface NavMainParentItem extends NavItemBase {
  subItems: NavSubItem[];
}

export type NavMainItem = NavMainLinkItem | NavMainParentItem;

export interface NavGroup {
  id: number;
  label?: string;
  /** 一级作战域图标；控制台 rail 用它，搜索分组忽略。 */
  icon?: LucideIcon;
  items: NavMainItem[];
}

// v0.4.136 信息架构（对齐内部版 v0.13）：5 个一级作战域（态势 → 目标 → 战果 → 行动 → 系统），
// 路由保持不变（书签/外链不受影响），只重排分组与命名。
// rail 只放 5 个域；域内明细进顶部子导航与 ⌘K 搜索。
// 公开版适配：experts/repeater/intranet/skill-proposals/credentials/武器库同步(/system/sync)
// 属内部版独有功能、页面不存在，不进导航；保留公开版特有的拦截三页（规则/资产拦截/审批）。
export const sidebarItems: NavGroup[] = [
  {
    id: 1,
    label: "态势",
    icon: LayoutDashboard,
    items: [
      { id: "dashboard", title: "总览", url: "/dashboard", icon: LayoutDashboard },
      { id: "situation", title: "态势大屏", url: "/function/situation", icon: Radar },
      { id: "chat", title: "对话", url: "/chat", icon: MessageSquare },
    ],
  },
  {
    id: 2,
    label: "目标",
    icon: Crosshair,
    items: [
      { id: "projects", title: "项目", url: "/function/projects", icon: FolderKanban },
      { id: "tasks", title: "任务", url: "/function/tasks", icon: Target },
      { id: "assets", title: "资产", url: "/function/assets", icon: Network },
      { id: "sync", title: "资产同步", url: "/function/sync", icon: FolderSync },
      { id: "vulnintel", title: "漏洞情报", url: "/system/vulnintel", icon: ShieldCheck },
    ],
  },
  {
    id: 3,
    label: "战果",
    icon: Bug,
    items: [
      { id: "findings", title: "漏洞发现", url: "/function/findings", icon: Bug },
      { id: "traffic", title: "流量", url: "/function/traffic", icon: Activity },
      { id: "workspace", title: "工作空间", url: "/function/workspace", icon: FolderOpen },
    ],
  },
  {
    id: 4,
    label: "行动",
    icon: Terminal,
    items: [
      { id: "c2", title: "监听器 / C2", url: "/system/c2", icon: RadioTower },
      { id: "webshells", title: "WebShell 台账", url: "/system/webshells", icon: TerminalSquare },
      { id: "payload-lab", title: "载荷实验室", url: "/system/payload-lab", icon: Target },
      { id: "egress", title: "SSH 跳板", url: "/system/egress", icon: Cable },
      { id: "commands", title: "工具执行", url: "/function/commands", icon: Terminal },
      { id: "hostenv", title: "宿主环境", url: "/system/hostenv", icon: MonitorCog },
      { id: "proxypool", title: "代理池", url: "/system/proxypool", icon: Network },
      { id: "clash-nodes", title: "Clash 节点", url: "/system/proxypool/clash", icon: Network, badge: "new" },
      { id: "intercept", title: "拦截规则", url: "/system/intercept", icon: ShieldAlert },
      { id: "asset-intercept", title: "资产拦截", url: "/system/intercept/assets", icon: Ban },
      { id: "approvals", title: "拦截审批", url: "/system/intercept/approvals", icon: ClipboardList },
    ],
  },
  {
    id: 5,
    label: "系统",
    icon: Settings2,
    items: [
      { id: "llm", title: "模型与路由", url: "/system/llm", icon: Brain },
      { id: "llm-records", title: "LLM 记录", url: "/function/llm-records", icon: ScrollText },
      { id: "agents", title: "Agents", url: "/system/agents", icon: Bot },
      { id: "mcp", title: "MCP", url: "/system/mcp", icon: Plug },
      { id: "skills", title: "技能库", url: "/system/skills", icon: Sparkles },
      { id: "knowledge", title: "知识库", url: "/system/knowledge", icon: BookOpen },
      { id: "github", title: "GitHub 情报", url: "/system/github", icon: GitBranch },
      { id: "spacemap", title: "空间测绘", url: "/system/spacemap", icon: RadarIcon },
      { id: "notify", title: "通知推送", url: "/system/notify", icon: BellRing },
      { id: "logs", title: "日志", url: "/system/logs", icon: ScrollText },
      { id: "tools", title: "工具", url: "/system/tools", icon: Wrench },
      { id: "settings", title: "系统配置", url: "/system/settings", icon: Settings2 },
      { id: "help", title: "帮助", url: "/help", icon: CircleHelp },
    ],
  },
];
