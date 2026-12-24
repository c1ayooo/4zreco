"use client";

import * as React from "react";

import {
  BanIcon,
  BotIcon,
  CpuIcon,
  DatabaseIcon,
  FlaskConicalIcon,
  GaugeIcon,
  GlobeIcon,
  KeyboardIcon,
  KeyRoundIcon,
  RadioTowerIcon,
  SearchIcon,
  ShieldAlertIcon,
  ShieldCheckIcon,
  SparklesIcon,
  TimerResetIcon,
  UserIcon,
  WalletIcon,
  ZapIcon,
} from "lucide-react";
import { toast } from "sonner";

import { Note } from "@/components/forms/note";
import { OptionCards, Reveal } from "@/components/forms/option-cards";
import { SaveButton, useSaveAction } from "@/components/forms/save-button";
import { StepPanel, StepperNav, useStepper } from "@/components/forms/stepper";
import { AttemptProvider, hasFieldErrors, useAttempt, ValidatedField } from "@/components/forms/validated-field";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  ComboboxTrigger,
} from "@/components/ui/combobox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { api } from "@/lib/api";
import { CHAT_SEND_MODE_OPTIONS, type ChatSendMode, setChatSendMode, useChatSendMode } from "@/lib/chat-send-mode";
import { useT } from "@/lib/i18n/i18n-provider";
import type { Settings } from "@/lib/types";

import { HostAllowlistCard } from "./_components/host-allowlist-card";
import { LanguageCard } from "./_components/language-card";
import { MFACard } from "./_components/mfa-card";
import { PathPrefixCard } from "./_components/path-prefix-card";
import { PeakValleyCard } from "./_components/peak-valley-card";
import { ResourceCard } from "./_components/resource-card";
import { TLSCard } from "./_components/tls-card";
import { UpdateCard } from "./_components/update-card";

const SETTING_SECTIONS = [
  { id: "version", title: "settings.section.version" },
  { id: "uilang", title: "settings.section.uilang" },
  { id: "network", title: "settings.section.network" },
  { id: "security", title: "settings.section.security" },
  { id: "runtime", title: "settings.section.runtime" },
  { id: "model", title: "settings.section.model" },
  { id: "prefs", title: "settings.section.prefs" },
  { id: "maintenance", title: "settings.section.maintenance" },
];

// ---- 校验规则（与后端约束一致，页面内实时反馈；保存仍以服务端为准）----
type FieldRule = (value: string) => string | null;

const ruleIntIn =
  (label: string, min: number, max: number, note?: string): FieldRule =>
  (v) => {
    const n = Number(v);
    if (!Number.isInteger(n)) return `${label}必须是整数`;
    if (n < min || n > max) return `${label}必须在 ${min}–${max} 之间${note ? `（${note}）` : ""}`;
    return null;
  };

const rulePositiveInt =
  (label: string): FieldRule =>
  (v) => {
    const n = Number(v);
    if (v.trim() === "") return null;
    if (!Number.isInteger(n) || n <= 0) return `${label}必须是大于 0 的整数，留空恢复默认`;
    return null;
  };

const ruleNonNegativeInt =
  (label: string, note?: string): FieldRule =>
  (v) => {
    const n = Number(v);
    if (!Number.isInteger(n) || n < 0) return `${label}必须是不小于 0 的整数${note ? `（${note}）` : ""}`;
    return null;
  };

const ruleOptionalProxy =
  (label: string): FieldRule =>
  (v) => {
    const s = v.trim();
    if (s === "") return null;
    if (!/^(https?|socks5):\/\/\S+$/i.test(s)) return `${label}支持 http / https / socks5 地址，留空为直连`;
    return null;
  };

// 分区容器：两列栅格 + 分区标题（标题是网格外的行，天然在新区块行首）。
function SettingsSection({ id, title, children }: { id: string; title: string; children: React.ReactNode }) {
  return (
    <section id={id} className="scroll-mt-24 space-y-4">
      <h2 className="flex items-center gap-3 font-medium text-muted-foreground text-xs uppercase tracking-wider">
        {title}
        <span aria-hidden="true" className="h-px flex-1 bg-hairline" />
      </h2>
      <div className="grid grid-cols-1 items-stretch gap-4 lg:grid-cols-2 [&_[data-slot=card-content]]:flex-1 [&_[data-slot=card]]:h-full">
        {children}
      </div>
    </section>
  );
}

function CardTitleWithIcon({
  icon: Icon,
  children,
}: {
  icon: React.ComponentType<{ className?: string }>;
  children: React.ReactNode;
}) {
  return (
    <CardTitle className="flex items-center gap-2">
      <Icon className="size-4 text-muted-foreground" aria-hidden="true" />
      {children}
    </CardTitle>
  );
}

export default function SystemSettingsPage() {
  const { t, tf } = useT();
  // A2 分区化：默认只显示日常设置项；开关打开后追加高级卡（约束注入/预算/压缩/实验等）。
  const [showAdvanced, setShowAdvanced] = React.useState(false);
  // scope_auto_approve（Agent 自主审批）：off/covered/all，默认 covered（上游 #1695 后收紧）。
  const [scopeAutoApprove, setScopeAutoApprove] = React.useState("all");
  const [_trafficCapture, setTrafficCapture] = React.useState(false);
  const [trafficMode, setTrafficMode] = React.useState<"off" | "evidence" | "full">("off");
  const [retentionCfg, setRetentionCfg] = React.useState({
    evidenceHours: 24,
    evidenceMaxGB: 2,
    llmKeepDays: 0,
    llmMaxRows: 0,
  });
  const [agentTrafficBinding, setAgentTrafficBinding] = React.useState(false);
  const [webSearch, setWebSearch] = React.useState(false);
  const [backend, setBackend] = React.useState("ddgs");
  // DeepSeek 独立搜索凭据（v0.12.47 下放）：base_url 明文回显，key 只回显是否已设。
  const [dsBaseUrl, setDsBaseUrl] = React.useState("");
  const [dsKeyInput, setDsKeyInput] = React.useState("");
  const [dsKeySet, setDsKeySet] = React.useState(false);
  const [braveKeySet, setBraveKeySet] = React.useState(false);
  const [braveKeyInput, setBraveKeyInput] = React.useState("");
  const [tavilyKeySet, setTavilyKeySet] = React.useState(false);
  const [tavilyKeyInput, setTavilyKeyInput] = React.useState("");
  const [proxyInput, setProxyInput] = React.useState("");
  const [globalProxyInput, setGlobalProxyInput] = React.useState("");
  const [savedGlobalProxy, setSavedGlobalProxy] = React.useState(""); // #33：状态提示跟已保存值，不跟草稿
  const [artMaxCount, setArtMaxCount] = React.useState("");
  const [artMaxBytes, setArtMaxBytes] = React.useState("");
  const [testing, setTesting] = React.useState(false);
  const [loaded, setLoaded] = React.useState(false);
  // 诊断包导出
  const [diagDetail, setDiagDetail] = React.useState(false);
  const [saving, setSaving] = React.useState(false);
  const [pyInterp, setPyInterp] = React.useState("");
  const [workers, setWorkers] = React.useState("3");
  // 任务自动收尾（v0.5.0）。
  const [autoFinishEnabled, setAutoFinishEnabled] = React.useState(true);
  const [autoFinishIdle, setAutoFinishIdle] = React.useState("3");
  const [autoFinishMin, setAutoFinishMin] = React.useState("5");
  const [autoFinishCoverage, setAutoFinishCoverage] = React.useState("0");
  const [autoFinishMax, setAutoFinishMax] = React.useState("80");
  const [intentBudgetEnabled, setIntentBudgetEnabled] = React.useState(true);
  const [intentBudgetTokens, setIntentBudgetTokens] = React.useState("3000000");
  const [intentBudgetMinutes, setIntentBudgetMinutes] = React.useState("0");
  const [intentBudgetMode, setIntentBudgetMode] = React.useState("soft");
  // 任务级预算（v0.4.101）：0=不限；达到 warn_pct 提醒，100% 收尾。
  const [taskBudgetTokens, setTaskBudgetTokens] = React.useState("0");
  const [taskBudgetUSD, setTaskBudgetUSD] = React.useState("0");
  const [taskBudgetMinutes, setTaskBudgetMinutes] = React.useState("0");
  const [taskBudgetWarnPct, setTaskBudgetWarnPct] = React.useState("80");
  // 冷节点压缩的输出预算与墙钟上限。0=用默认值(65536 token / 20 分钟)。
  const [compactionTokens, setCompactionTokens] = React.useState("0");
  const [compactionTimeout, setCompactionTimeout] = React.useState("0");
  const [compactionMembers, setCompactionMembers] = React.useState("0");
  // B10:压缩器钉住的 LLM 配置。"0"=跟随规划器(历史行为)。选项来自 LLM 配置列表,
  // 加载失败时不挡页面,只显示「跟随规划器」一项。
  const [compactorProfile, setCompactorProfile] = React.useState("0");
  const [llmProfileOpts, setLlmProfileOpts] = React.useState<{ id: string; name: string }[]>([]);
  // 操作约束注入范围(默认都开)。
  const [injectPlanner, setInjectPlanner] = React.useState(true);
  const [injectWorker, setInjectWorker] = React.useState(true);
  // 实验功能:noa 上下文压缩(默认关)。
  const [noaCompaction, setNoaCompaction] = React.useState(false);
  // 纯前端偏好：不走 /api/settings，直接读写 localStorage。
  const sendMode = useChatSendMode();
  // 实时校验：保存尝试后未触碰的字段错误也显示。
  const attempt = useAttempt();

  const apply = React.useCallback((s: Settings) => {
    setTrafficCapture(!!s.traffic_capture);
    setTrafficMode(s.traffic_mode ?? (s.traffic_capture ? "full" : "off"));
    setRetentionCfg({
      evidenceHours: s.traffic_evidence_window_hours ?? 24,
      evidenceMaxGB: s.traffic_evidence_max_gb ?? 2,
      llmKeepDays: s.storage_llm_keep_days ?? 0,
      llmMaxRows: s.storage_llm_max_rows ?? 0,
    });
    setAgentTrafficBinding(!!s.agent_traffic_binding);
    setWebSearch(!!s.web_search_enabled);
    setBackend(s.web_search_backend || "ddgs");
    setBraveKeySet(!!s.brave_key_set);
    setTavilyKeySet(!!s.tavily_key_set);
    setDsBaseUrl(s.web_search_base_url ?? "");
    setScopeAutoApprove(s.scope_auto_approve || "covered");
    setDsKeySet(!!s.web_search_api_key_set);
    setProxyInput(s.web_search_proxy ?? "");
    setGlobalProxyInput(s.global_proxy ?? "");
    setSavedGlobalProxy(s.global_proxy ?? "");
    setArtMaxCount(String(s.artifact_max_count ?? ""));
    setArtMaxBytes(String(Math.round((s.artifact_max_bytes ?? 0) / (1024 * 1024)) || ""));
    setPyInterp(s.python_interpreter ?? "");
    setWorkers(String(s.workers ?? 3));
    setCompactionTokens(String(s.compaction_max_tokens ?? 0));
    setCompactionTimeout(String(s.compaction_timeout_seconds ?? 0));
    setCompactionMembers(String(s.compaction_max_members ?? 0));
    setCompactorProfile(String(s.compactor_profile_id ?? 0));
    setInjectPlanner(s.constraints_inject_planner !== false);
    setInjectWorker(s.constraints_inject_worker !== false);
    setNoaCompaction(!!s.noa_compaction);
    setAutoFinishEnabled(s.auto_finish_enabled !== false);
    setAutoFinishIdle(String(s.auto_finish_idle_rounds ?? 3));
    setAutoFinishMin(String(s.auto_finish_min_rounds ?? 5));
    setAutoFinishCoverage(String(s.auto_finish_coverage_pct ?? 0));
    setAutoFinishMax(String(s.auto_finish_max_rounds ?? 80));
    setIntentBudgetEnabled(s.intent_budget_enabled !== false);
    setIntentBudgetTokens(String(s.intent_budget_tokens ?? 3000000));
    setIntentBudgetMinutes(String(s.intent_budget_minutes ?? 0));
    setIntentBudgetMode(s.intent_budget_mode === "hard" ? "hard" : "soft");
    setTaskBudgetTokens(String(s.task_budget_tokens ?? 0));
    setTaskBudgetUSD(String(s.task_budget_usd ?? 0));
    setTaskBudgetMinutes(String(s.task_budget_minutes ?? 0));
    setTaskBudgetWarnPct(String(s.task_budget_warn_pct ?? 80));
  }, []);

  React.useEffect(() => {
    api
      .settings()
      .then(apply)
      .catch(() => undefined)
      .finally(() => setLoaded(true));
    // B10:压缩器模型下拉需要配置列表。best-effort——失败只是少几个选项。
    api
      .llmProfiles()
      .then((ps) => setLlmProfileOpts(ps.map((p) => ({ id: p.id, name: p.name }))))
      .catch(() => setLlmProfileOpts([]));
  }, [apply]);

  // ---- 实时校验错误表（渲染期计算，保存入口复用同一份）----
  const workersError = (() => {
    const n = Number(workers);
    if (!Number.isInteger(n) || n <= 0) return "并发数必须是大于 0 的整数";
    return null;
  })();
  const autoFinishErrors = {
    idle: ruleIntIn("连续无新增轮数", 2, 20)(autoFinishIdle),
    min: ruleIntIn("最少规划轮数", 1, 50)(autoFinishMin),
    coverage: ruleIntIn("覆盖率阈值 %", 0, 100, "0 = 关闭")(autoFinishCoverage),
    max: ruleIntIn("最大规划轮数", 0, 500, "0 = 不限")(autoFinishMax),
  };
  const intentBudgetErrors = {
    tokens: ruleIntIn("单意图 token 预算", 500000, 20000000)(intentBudgetTokens),
    minutes: ruleIntIn("墙钟预算（分钟）", 0, 240, "0 = 关")(intentBudgetMinutes),
  };
  const taskBudgetErrors = {
    tokens:
      Number(taskBudgetTokens) === 0
        ? null
        : ruleIntIn("任务 token 上限", 100000, 2000000000, "0 = 不限")(taskBudgetTokens),
    usd: (() => {
      const n = Number(taskBudgetUSD);
      if (!Number.isFinite(n) || n < 0 || n > 1000000) return "USD 上限必须在 0–1000000 之间（0 = 不限）";
      return null;
    })(),
    minutes: ruleIntIn("任务墙钟上限（分钟）", 0, 10080, "0 = 不限")(taskBudgetMinutes),
    warnPct: ruleIntIn("预警阈值 %", 50, 95)(taskBudgetWarnPct),
  };
  const compactionErrors = {
    tokens: ruleNonNegativeInt("输出预算 (token)", "0 = 默认")(compactionTokens),
    timeout: ruleNonNegativeInt("单次超时 (秒)", "0 = 默认")(compactionTimeout),
    members: ruleNonNegativeInt("单块节点数上限", "0 = 默认")(compactionMembers),
  };
  const retentionErrors = {
    hours: ruleIntIn("证据模式保留（小时）", 0, 8760, "0 = 不按时间清理")(String(retentionCfg.evidenceHours)),
    gb: ruleIntIn("证据模式容量上限（GB）", 0, 4096, "0 = 不限")(String(retentionCfg.evidenceMaxGB)),
    days: ruleIntIn("LLM 审计保留（天）", 0, 3650, "0 = 关闭")(String(retentionCfg.llmKeepDays)),
    rows: ruleIntIn("LLM 审计行数上限", 0, 10000000, "0 = 不限")(String(retentionCfg.llmMaxRows)),
  };
  const artifactErrors = {
    count: rulePositiveInt("证据附件件数")(artMaxCount),
    mb: rulePositiveInt("证据附件总量 (MB)")(artMaxBytes),
  };
  const searchProxyError = ruleOptionalProxy("搜索出口代理")(proxyInput);
  const globalProxyError = ruleOptionalProxy("全局代理")(globalProxyInput);
  const dsBaseUrlError = (() => {
    const s = dsBaseUrl.trim();
    if (s === "") return null;
    if (s.includes("://") && !/^https?:\/\//i.test(s)) return "Base URL 支持 http / https 地址";
    return null;
  })();

  // 校验失败：标记 attempt（错误浮现）并抛出哨兵，SaveButton 不进入成功态。
  class InvalidForm extends Error {}

  const saveWorkers = async () => {
    if (workersError) {
      attempt.markAttempted();
      throw new InvalidForm();
    }
    try {
      const s = await api.setSettings({ workers: Number(workers) });
      apply(s);
      toast.success("已保存并发工作 Agent 数（对之后启动的任务生效）");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const workersAction = useSaveAction(saveWorkers);

  const saveAutoFinish = async () => {
    if (hasFieldErrors(autoFinishErrors)) {
      attempt.markAttempted();
      throw new InvalidForm();
    }
    try {
      const s = await api.setSettings({
        auto_finish_enabled: autoFinishEnabled,
        auto_finish_idle_rounds: Number(autoFinishIdle),
        auto_finish_min_rounds: Number(autoFinishMin),
        auto_finish_coverage_pct: Number(autoFinishCoverage),
        auto_finish_max_rounds: Number(autoFinishMax),
      });
      apply(s);
      toast.success("已保存自动收尾设置（下一轮规划生效）");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const autoFinishAction = useSaveAction(saveAutoFinish);

  const saveIntentBudget = async () => {
    if (hasFieldErrors(intentBudgetErrors)) {
      attempt.markAttempted();
      throw new InvalidForm();
    }
    try {
      const s = await api.setSettings({
        intent_budget_enabled: intentBudgetEnabled,
        intent_budget_tokens: Number(intentBudgetTokens),
        intent_budget_minutes: Number(intentBudgetMinutes),
        intent_budget_mode: intentBudgetMode,
      });
      apply(s);
      toast.success("已保存意图预算（对之后启动的意图生效）");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const intentBudgetAction = useSaveAction(saveIntentBudget);

  const saveTaskBudget = async () => {
    if (hasFieldErrors(taskBudgetErrors)) {
      attempt.markAttempted();
      throw new InvalidForm();
    }
    try {
      const s = await api.setSettings({
        task_budget_tokens: Number(taskBudgetTokens),
        task_budget_usd: Number(taskBudgetUSD),
        task_budget_minutes: Number(taskBudgetMinutes),
        task_budget_warn_pct: Number(taskBudgetWarnPct),
      });
      apply(s);
      toast.success("已保存任务级预算（每一轮规划前检查）");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const taskBudgetAction = useSaveAction(saveTaskBudget);

  const saveCompaction = async () => {
    if (hasFieldErrors(compactionErrors)) {
      attempt.markAttempted();
      throw new InvalidForm();
    }
    try {
      const s = await api.setSettings({
        compaction_max_tokens: Number(compactionTokens),
        compaction_timeout_seconds: Number(compactionTimeout),
        compaction_max_members: Number(compactionMembers),
      });
      apply(s);
      toast.success("已保存压缩参数（对之后启动的任务生效）");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const compactionAction = useSaveAction(saveCompaction);

  const savePython = async () => {
    try {
      const s = await api.setSettings({ python_interpreter: pyInterp.trim() });
      apply(s);
      toast.success("已保存 Python 解释器配置");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const pythonAction = useSaveAction(savePython);

  const detectPython = () => {
    setSaving(true);
    api
      .detectPython()
      .then((r) => setPyInterp(r.python_interpreter))
      .catch(() => undefined)
      .finally(() => setSaving(false));
  };

  const changeTrafficMode = (mode: "off" | "evidence" | "full") => {
    const prev = trafficMode;
    setTrafficMode(mode); // optimistic
    setTrafficCapture(mode !== "off");
    setSaving(true);
    api
      .setSettings({ traffic_mode: mode })
      .then(apply)
      .catch(() => {
        setTrafficMode(prev);
        setTrafficCapture(prev !== "off");
      })
      .finally(() => setSaving(false));
  };

  const saveRetention = async () => {
    if (hasFieldErrors(retentionErrors)) {
      attempt.markAttempted();
      throw new InvalidForm();
    }
    try {
      const s = await api.setSettings({
        traffic_evidence_window_hours: retentionCfg.evidenceHours,
        traffic_evidence_max_gb: retentionCfg.evidenceMaxGB,
        storage_llm_keep_days: retentionCfg.llmKeepDays,
        storage_llm_max_rows: retentionCfg.llmMaxRows,
      });
      apply(s);
      toast.success("已保存留存策略（由后台巡检执行，不会立即删除）");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const retentionAction = useSaveAction(saveRetention);

  const toggleInjectPlanner = (v: boolean) => {
    setInjectPlanner(v); // optimistic
    api
      .setSettings({ constraints_inject_planner: v })
      .then(apply)
      .catch(() => setInjectPlanner(!v)); // revert on failure
  };

  const toggleAgentTrafficBinding = (v: boolean) => {
    setAgentTrafficBinding(v);
    setSaving(true);
    api
      .setSettings({ agent_traffic_binding: v })
      .then((s) => {
        apply(s);
        toast.success(v ? "已开启 Agent 自动绑定流量" : "已关闭 Agent 自动绑定流量");
      })
      .catch((e) => {
        setAgentTrafficBinding(!v);
        toast.error(`保存失败：${(e as Error).message}`);
      })
      .finally(() => setSaving(false));
  };

  const toggleInjectWorker = (v: boolean) => {
    setInjectWorker(v); // optimistic
    api
      .setSettings({ constraints_inject_worker: v })
      .then(apply)
      .catch(() => setInjectWorker(!v)); // revert on failure
  };

  const toggleNoaCompaction = (v: boolean) => {
    setNoaCompaction(v); // optimistic
    api
      .setSettings({ noa_compaction: v })
      .then((s) => {
        apply(s);
        toast.success(v ? "已开启 noa 上下文压缩（对之后启动的运行生效）" : "已关闭 noa 上下文压缩（恢复内置压缩）");
      })
      .catch((e) => {
        setNoaCompaction(!v); // revert on failure
        toast.error(`保存失败：${(e as Error).message}`);
      });
  };

  // B10:压缩器钉住的配置，onValueChange 即存（乐观更新）。对之后启动的任务与
  // 运行中任务的下一轮生效——后端会在保存时重建任务 agent 集合。
  const saveCompactorProfile = (v: string) => {
    const prev = compactorProfile;
    setCompactorProfile(v);
    api
      .setSettings({ compactor_profile_id: Number(v) })
      .then((s) => {
        apply(s);
        toast.success(Number(v) > 0 ? "已保存压缩器模型（对之后启动的任务生效）" : "已恢复压缩器跟随规划器");
      })
      .catch((e) => {
        setCompactorProfile(prev); // revert on failure
        toast.error(`保存失败：${(e as Error).message}`);
      });
  };

  // Persist a web-search patch (enable and/or backend). Optimistic with refetch.
  const saveWebSearch = (patch: Partial<Settings>) => {
    setSaving(true);
    api
      .setSettings(patch)
      .then((s) => {
        apply(s);
        toast.success("已保存网络搜索配置");
      })
      .catch((e) => {
        toast.error(`保存失败：${(e as Error).message}`);
        api
          .settings()
          .then(apply)
          .catch(() => undefined);
      })
      .finally(() => setSaving(false));
  };

  const saveScopeAutoApprove = (v: string) => {
    const prev = scopeAutoApprove;
    setScopeAutoApprove(v);
    api
      .setSettings({ scope_auto_approve: v })
      .then((s) => {
        apply(s);
        toast.success(
          v === "all"
            ? "Agent 范围申请将全部自动批准（危险范围校验仍生效）"
            : v === "covered"
              ? "命中已批准归属的范围才自动批准"
              : "已切换为人工审批：Agent 申请落待审，任务页逐条批准",
        );
      })
      .catch((e) => {
        setScopeAutoApprove(prev);
        toast.error(`保存失败：${(e as Error).message}`);
      });
  };

  // DeepSeek 独立搜索凭据（原生 /v1/tools/search 接口）：与 brave/tavily 同款
  // 「留空不变，填了覆盖」。base_url 做与后端一致的归一预览后再保存。
  const saveDsCreds = async () => {
    if (dsBaseUrlError) {
      attempt.markAttempted();
      throw new InvalidForm();
    }
    const patch: Partial<Settings> = { web_search_base_url: dsBaseUrl.trim() };
    if (dsKeyInput.trim() !== "") patch.web_search_api_key = dsKeyInput.trim();
    try {
      const s = await api.setSettings(patch);
      apply(s);
      setDsKeyInput("");
      toast.success("已保存 DeepSeek 搜索凭据");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      api
        .settings()
        .then(apply)
        .catch(() => undefined);
      throw e;
    }
  };
  const dsCredsAction = useSaveAction(saveDsCreds);

  // 与后端 parseDeepSeekBase 同一规则：裸域名补 https；根地址 / /v1 / 完整端点 / 旧
  // anthropic 地址都归一成最终请求端点展示。
  const dsEndpointPreview = (() => {
    let b = dsBaseUrl.trim();
    if (b === "") return "https://api.deepseek.com/v1/tools/search";
    if (!b.includes("://")) b = `https://${b}`;
    b = b.replace(/\/+$/, "");
    if (/\/chat\/completions$|\/messages$/.test(b)) {
      return b.replace(/\/chat\/completions$|\/messages$/, "/tools/search");
    }
    if (/\/v\d+$/.test(b)) return `${b}/tools/search`;
    if (/\/v\d+\/tools\/search$/.test(b)) return b;
    return `${b}/v1/tools/search`;
  })();

  const saveBraveKey = async () => {
    try {
      const s = await api.setSettings({ brave_search_api_key: braveKeyInput });
      apply(s);
      setBraveKeyInput("");
      toast.success("已保存 Brave API Key");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const braveKeyAction = useSaveAction(saveBraveKey);

  const saveTavilyKey = async () => {
    try {
      const s = await api.setSettings({ tavily_search_api_key: tavilyKeyInput });
      apply(s);
      setTavilyKeyInput("");
      toast.success("已保存 Tavily API Key");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const tavilyKeyAction = useSaveAction(saveTavilyKey);

  const saveSearchProxy = async () => {
    if (searchProxyError) {
      attempt.markAttempted();
      throw new InvalidForm();
    }
    try {
      const s = await api.setSettings({ web_search_proxy: proxyInput.trim() });
      apply(s);
      toast.success(proxyInput.trim() ? "已保存出口代理" : "已清除出口代理（改为直连）");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const searchProxyAction = useSaveAction(saveSearchProxy);

  const saveGlobalProxy = async () => {
    if (globalProxyError) {
      attempt.markAttempted();
      throw new InvalidForm();
    }
    try {
      const s = await api.setSettings({ global_proxy: globalProxyInput.trim() });
      apply(s);
      toast.success(globalProxyInput.trim() ? "已保存全局代理" : "已清除全局代理（改为直连）");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const globalProxyAction = useSaveAction(saveGlobalProxy);

  // #45/#50：证据附件限额（空值=恢复默认 300 件 / 500MB）。
  const saveArtifactQuota = async () => {
    if (hasFieldErrors(artifactErrors)) {
      attempt.markAttempted();
      throw new InvalidForm();
    }
    const cnt = parseInt(artMaxCount, 10);
    const mb = parseInt(artMaxBytes, 10);
    try {
      const s = await api.setSettings({
        artifact_max_count: Number.isFinite(cnt) && cnt > 0 ? cnt : 0,
        artifact_max_bytes: Number.isFinite(mb) && mb > 0 ? mb * 1024 * 1024 : 0,
      });
      apply(s);
      toast.success("已保存证据附件限额");
    } catch (e) {
      toast.error(`保存失败：${(e as Error).message}`);
      throw e;
    }
  };
  const artifactQuotaAction = useSaveAction(saveArtifactQuota);

  // Run a real "test" search ("test") against the CURRENT form values (backend +
  // proxy + entered key), falling back to saved values server-side. Toasts result.
  const runTest = () => {
    setTesting(true);
    api
      .testWebSearch({
        web_search_backend: backend,
        web_search_proxy: proxyInput.trim(),
        brave_search_api_key: braveKeyInput,
        tavily_search_api_key: tavilyKeyInput,
        web_search_base_url: dsBaseUrl.trim(),
        web_search_api_key: dsKeyInput.trim(),
      })
      .then((r) => {
        if (r.ok) toast.success(`搜索测试成功 · ${r.backend} 返回 ${r.count} 条结果`);
        else toast.error(`搜索测试失败：${r.error || "未知错误"}`);
      })
      .catch((e) => toast.error(`搜索测试失败：${(e as Error).message}`))
      .finally(() => setTesting(false));
  };

  // brave-free selected but no key stored and none being entered → tool stays off.
  const braveNeedsKey = webSearch && backend === "brave-free" && !braveKeySet;

  const exportDiagnostics = async () => {
    try {
      await api.exportDiagnostics({ detail: diagDetail });
      toast.success("诊断包已开始下载");
    } catch (e) {
      toast.error(`导出失败：${(e as Error).message}`);
      throw e;
    }
  };
  const diagnosticsAction = useSaveAction(exportDiagnostics);

  // 网络搜索卡的三步导航：启用与来源 → 凭据 → 代理与测试。
  const SEARCH_STEPS = [
    { id: "enable", title: "启用与来源" },
    { id: "credentials", title: "凭据" },
    { id: "egress", title: "代理与测试" },
  ] as const;
  const searchStepper = useStepper(SEARCH_STEPS);

  const compactorIDs = React.useMemo(() => ["0", ...llmProfileOpts.map((p) => p.id)], [llmProfileOpts]);
  const compactorLabel = React.useCallback(
    (id: string) => {
      if (id === "0") return "跟随规划器";
      return llmProfileOpts.find((p) => p.id === id)?.name ?? `配置 #${id}`;
    },
    [llmProfileOpts],
  );

  return (
    <AttemptProvider attempted={attempt.attempted}>
      <div className="flex flex-1 flex-col gap-4 md:gap-6">
        <PageHeader eyebrow={t("settings.eyebrow")} title={t("settings.title")} />

        {/* A2 分区化：吸顶工具行（高级设置开关 + 分区锚点导航）。实心底 + hairline，不用 blur。 */}
        <div className="sticky top-(--statusbar-h) z-20 -mx-2 flex flex-wrap items-center gap-x-4 gap-y-2 border-hairline border-b bg-background px-2 py-2">
          <div className="flex items-center gap-2">
            <Switch id="show-advanced" checked={showAdvanced} onCheckedChange={setShowAdvanced} />
            <Label htmlFor="show-advanced" className="font-normal text-muted-foreground text-sm">
              {t("settings.showAdvanced")}
            </Label>
          </div>
          <nav className="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto">
            {SETTING_SECTIONS.map((sec) => (
              <a
                key={sec.id}
                href={`#${sec.id}`}
                className="whitespace-nowrap rounded-md px-2 py-1 text-muted-foreground text-xs hover:bg-surface-2 hover:text-foreground"
              >
                {t(sec.title)}
              </a>
            ))}
          </nav>
        </div>

        <div className="space-y-8">
          <SettingsSection id="version" title={t("settings.section.version")}>
            <div className="lg:col-span-2">
              <UpdateCard />
            </div>
          </SettingsSection>

          <SettingsSection id="uilang" title={t("settings.section.uilang")}>
            <div className="lg:col-span-2">
              <LanguageCard />
            </div>
          </SettingsSection>

          <SettingsSection id="network" title={t("settings.section.network")}>
            <Card>
              <CardHeader>
                <CardTitleWithIcon icon={RadioTowerIcon}>流量捕获</CardTitleWithIcon>
                <CardDescription>Agent 目标流量的抓取模式，切换即时生效。</CardDescription>
              </CardHeader>
              <CardContent className="flex flex-1 flex-col gap-3">
                <OptionCards
                  value={trafficMode}
                  onValueChange={(v) => changeTrafficMode(v as "off" | "evidence" | "full")}
                  disabled={!loaded || saving}
                  columns={3}
                  options={[
                    { value: "off", icon: BanIcon, title: "完全关闭", description: "不记录、不注入代理" },
                    {
                      value: "evidence",
                      icon: ShieldCheckIcon,
                      title: "仅证据相关",
                      description: "默认。只长期保留绑定到漏洞 / 证据的流量",
                    },
                    { value: "full", icon: DatabaseIcon, title: "全量保存", description: "按留存策略清理" },
                  ]}
                />
                <Note>
                  <p>仅证据模式下，未绑定证据的流量按短窗口自动清理；绑定到漏洞 / 证据的记录始终保留。</p>
                  <p>切换后即时重建 Agent 生效；全量保存的保留天数在「系统维护 → 留存治理」调整。</p>
                </Note>
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitleWithIcon icon={RadioTowerIcon}>Agent 自动绑定流量</CardTitleWithIcon>
                <CardDescription>
                  漏洞入库时，报告 Agent 自动核对已有 HTTP 流量并关联后再写报告。会增加 Token 消耗；对下一轮 Agent
                  生效。
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-1 flex-col justify-between gap-3">
                <div className="flex items-center justify-between gap-4">
                  <Label htmlFor="agent-traffic-binding" className="font-normal text-muted-foreground text-sm">
                    {agentTrafficBinding ? "已开启 · 会增加 Token 消耗" : "已关闭 · 可继续人工绑定"}
                  </Label>
                  <Switch
                    id="agent-traffic-binding"
                    aria-describedby="agent-traffic-binding-description"
                    checked={agentTrafficBinding}
                    disabled={!loaded || saving}
                    onCheckedChange={toggleAgentTrafficBinding}
                  />
                </div>
                <Note>
                  <p>TCP、未抓包或无匹配流量时仍可正常上报。</p>
                  <p>不影响流量捕获、人工绑定及已保存证据的查看；关闭后立即拒绝新的自动绑定。</p>
                </Note>
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitleWithIcon icon={GlobeIcon}>全局代理</CardTitleWithIcon>
                <CardDescription>
                  所有 Agent 的目标流量经此代理出网，支持 http / https / socks5（可带 <code>user:pass</code>
                  ）。留空直连。
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-1 flex-col gap-3">
                <ValidatedField label="代理地址" htmlFor="global-proxy" error={globalProxyError}>
                  <div className="flex items-center gap-2">
                    <Input
                      id="global-proxy"
                      autoComplete="off"
                      className="font-mono text-sm"
                      placeholder="socks5://user:pass@host:1080 或 http://host:port"
                      value={globalProxyInput}
                      aria-invalid={!!globalProxyError || undefined}
                      disabled={!loaded}
                      onChange={(e) => setGlobalProxyInput(e.target.value)}
                    />
                    <SaveButton action={globalProxyAction} label="保存" loadingLabel="保存中…" disabled={!loaded} />
                  </div>
                </ValidatedField>
                <p className="text-muted-foreground text-xs">
                  {savedGlobalProxy.trim() ? "已配置 · 所有目标流量经此代理出网" : "未配置 · 目标流量直连出网"}
                  {globalProxyInput.trim() !== savedGlobalProxy.trim() && (
                    <span className="ml-2 rounded bg-warning/15 px-1.5 py-0.5 text-warning">未保存 · 保存后生效</span>
                  )}
                </p>
                <Note>
                  <p>
                    开启流量捕获时作为记录代理的上游（流量先全量落库再出网）；关闭捕获时直接注入 bash / WebFetch 出网。
                  </p>
                  <p>与网络搜索代理、LLM 代理相互独立。检查和下载程序更新优先使用「装机代理」。</p>
                  <p>
                    socks5 在关闭捕获时依赖各工具对 ALL_PROXY 的支持；若主要用 socks5，建议开启流量捕获（MITM
                    亲自拨号，稳定生效）。
                  </p>
                </Note>
              </CardContent>
            </Card>
            {showAdvanced && (
              <Card>
                <CardHeader>
                  <CardTitleWithIcon icon={DatabaseIcon}>留存治理</CardTitleWithIcon>
                  <CardDescription>
                    流量与 LLM 审计的保留窗口和容量上限，由后台巡检执行（每 6 小时），保存后不会立即删除。
                  </CardDescription>
                </CardHeader>
                <CardContent className="flex flex-1 flex-col gap-3">
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <ValidatedField label="证据模式保留（小时）" error={retentionErrors.hours}>
                      <Input
                        type="number"
                        min={0}
                        max={8760}
                        className="font-mono text-sm"
                        value={retentionCfg.evidenceHours}
                        aria-invalid={!!retentionErrors.hours || undefined}
                        disabled={!loaded}
                        onChange={(e) => setRetentionCfg({ ...retentionCfg, evidenceHours: Number(e.target.value) })}
                      />
                    </ValidatedField>
                    <ValidatedField label="证据模式上限（GB）" error={retentionErrors.gb}>
                      <Input
                        type="number"
                        min={0}
                        max={4096}
                        className="font-mono text-sm"
                        value={retentionCfg.evidenceMaxGB}
                        aria-invalid={!!retentionErrors.gb || undefined}
                        disabled={!loaded}
                        onChange={(e) => setRetentionCfg({ ...retentionCfg, evidenceMaxGB: Number(e.target.value) })}
                      />
                    </ValidatedField>
                    <ValidatedField label="LLM 审计保留（天）" error={retentionErrors.days}>
                      <Input
                        type="number"
                        min={0}
                        max={3650}
                        className="font-mono text-sm"
                        value={retentionCfg.llmKeepDays}
                        aria-invalid={!!retentionErrors.days || undefined}
                        disabled={!loaded}
                        onChange={(e) => setRetentionCfg({ ...retentionCfg, llmKeepDays: Number(e.target.value) })}
                      />
                    </ValidatedField>
                    <ValidatedField label="LLM 审计行数上限" error={retentionErrors.rows}>
                      <Input
                        type="number"
                        min={0}
                        max={10000000}
                        className="font-mono text-sm"
                        value={retentionCfg.llmMaxRows}
                        aria-invalid={!!retentionErrors.rows || undefined}
                        disabled={!loaded}
                        onChange={(e) => setRetentionCfg({ ...retentionCfg, llmMaxRows: Number(e.target.value) })}
                      />
                    </ValidatedField>
                  </div>
                  <p className="text-muted-foreground text-xs">数值填 0 = 不限 / 关闭。</p>
                  <div>
                    <SaveButton
                      action={retentionAction}
                      label="保存留存策略"
                      loadingLabel="保存中…"
                      disabled={!loaded}
                    />
                  </div>
                </CardContent>
              </Card>
            )}
            {/* HTTPS 与证书：与「网络与流量」同区，跨两列。 */}
            <div className="lg:col-span-2">
              <TLSCard />
            </div>
          </SettingsSection>

          <SettingsSection id="security" title={t("settings.section.security")}>
            <div className="lg:col-span-2">
              <MFACard />
            </div>
            <div className="lg:col-span-2">
              <HostAllowlistCard />
            </div>
            <div className="lg:col-span-2">
              <PathPrefixCard />
            </div>
            <div className="lg:col-span-2">
              <Card>
                <CardHeader>
                  <CardTitleWithIcon icon={ShieldCheckIcon}>Agent 范围申请自动审批</CardTitleWithIcon>
                  <CardDescription>
                    Agent 用 add_task_scope
                    扩大授权范围时的批准口径。公共后缀、过宽网段、目标拼写变体等危险范围始终拒绝。
                  </CardDescription>
                </CardHeader>
                <CardContent className="flex flex-1 flex-col gap-3">
                  <OptionCards
                    value={scopeAutoApprove}
                    onValueChange={saveScopeAutoApprove}
                    disabled={!loaded || saving}
                    columns={1}
                    options={[
                      {
                        value: "all",
                        icon: BotIcon,
                        title: "Agent 自主审批",
                        description: "申请即批准。适合 SRC / 众测等 Agent 自主推进场景",
                      },
                      {
                        value: "covered",
                        icon: ShieldCheckIcon,
                        title: "命中已批准归属才批准",
                        description: "候选在已批准范围或已登记企业资产内才批准，其余落待审",
                      },
                      {
                        value: "off",
                        icon: UserIcon,
                        title: "人工审批",
                        description: "申请落待审，任务页「测试范围」卡逐条批准；批准前不放行连接",
                      },
                    ]}
                  />
                  <Note>
                    <p>Agent 可用 remove_task_scope 撤回自己添加的范围；运营者 / 导入 / 系统自动行受保护。</p>
                    <p>策略调宽后会自动把存量待审按新口径收口一次。</p>
                  </Note>
                </CardContent>
              </Card>
            </div>
          </SettingsSection>

          <SettingsSection id="runtime" title={t("settings.section.runtime")}>
            <Card>
              <CardHeader>
                <CardTitleWithIcon icon={CpuIcon}>工作并发 · Work Agent 数</CardTitleWithIcon>
                <CardDescription>每个任务并发运行的工作 Agent 数（默认 3），对之后启动的任务生效。</CardDescription>
              </CardHeader>
              <CardContent className="flex flex-1 flex-col justify-center gap-3">
                <ValidatedField label="并发数" htmlFor="workers-count" error={workersError} className="max-w-48">
                  <Input
                    id="workers-count"
                    type="number"
                    min={1}
                    className="font-mono text-sm"
                    placeholder="3"
                    value={workers}
                    aria-invalid={!!workersError || undefined}
                    disabled={!loaded}
                    onChange={(e) => setWorkers(e.target.value)}
                  />
                </ValidatedField>
                <div>
                  <SaveButton action={workersAction} label="保存" loadingLabel="保存中…" disabled={!loaded} />
                </div>
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitleWithIcon icon={TimerResetIcon}>任务自动收尾</CardTitleWithIcon>
                <CardDescription>
                  满足任一条件即自动收尾：连续 N 轮无新增、覆盖率达标（可关）、达到最大规划轮数。终态统一落
                  done，原因写入活动流。
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-1 flex-col gap-4">
                <div className="flex items-center justify-between gap-4 rounded-md bg-surface-2/50 px-3 py-2">
                  <div className="flex flex-col">
                    <span className="font-medium text-sm">启用自动收尾</span>
                    <span className="text-muted-foreground text-xs">关闭后只能靠任务超时或目标闭环结束</span>
                  </div>
                  <Switch checked={autoFinishEnabled} disabled={!loaded} onCheckedChange={setAutoFinishEnabled} />
                </div>
                <div className="grid gap-3 sm:grid-cols-2">
                  <ValidatedField label="连续无新增轮数" error={autoFinishErrors.idle}>
                    <Input
                      type="number"
                      min={2}
                      max={20}
                      className="font-mono text-sm"
                      value={autoFinishIdle}
                      aria-invalid={!!autoFinishErrors.idle || undefined}
                      disabled={!loaded}
                      onChange={(e) => setAutoFinishIdle(e.target.value)}
                    />
                  </ValidatedField>
                  <ValidatedField label="最少规划轮数" error={autoFinishErrors.min}>
                    <Input
                      type="number"
                      min={1}
                      max={50}
                      className="font-mono text-sm"
                      value={autoFinishMin}
                      aria-invalid={!!autoFinishErrors.min || undefined}
                      disabled={!loaded}
                      onChange={(e) => setAutoFinishMin(e.target.value)}
                    />
                  </ValidatedField>
                  <ValidatedField label="覆盖率阈值 %" error={autoFinishErrors.coverage} hint="0 = 关闭">
                    <Input
                      type="number"
                      min={0}
                      max={100}
                      className="font-mono text-sm"
                      value={autoFinishCoverage}
                      aria-invalid={!!autoFinishErrors.coverage || undefined}
                      disabled={!loaded}
                      onChange={(e) => setAutoFinishCoverage(e.target.value)}
                    />
                  </ValidatedField>
                  <ValidatedField label="最大规划轮数" error={autoFinishErrors.max} hint="0 = 不限">
                    <Input
                      type="number"
                      min={0}
                      max={500}
                      className="font-mono text-sm"
                      value={autoFinishMax}
                      aria-invalid={!!autoFinishErrors.max || undefined}
                      disabled={!loaded}
                      onChange={(e) => setAutoFinishMax(e.target.value)}
                    />
                  </ValidatedField>
                </div>
                <div>
                  <SaveButton action={autoFinishAction} label="保存" loadingLabel="保存中…" disabled={!loaded} />
                </div>
                <Note>
                  <p>
                    无新增 = facts / findings / 已测资产都无增长且没有在跑意图；planner
                    判定目标达成（goal_met）且无在跑意图时也直接结束。
                  </p>
                  <p>暂停 / 排队中的任务不判定。</p>
                </Note>
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitleWithIcon icon={WalletIcon}>任务级预算（token / USD / 墙钟）</CardTitleWithIcon>
                <CardDescription>
                  覆盖整个任务的所有模型调用。达预警阈值注入一次收敛提醒，达 100% 直接收尾（终态记「未完成」）。三项 0 =
                  不限，每轮规划前检查。
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-1 flex-col gap-4">
                <div className="grid gap-3 sm:grid-cols-2">
                  <ValidatedField label="任务 token 上限" error={taskBudgetErrors.tokens} hint="0 = 不限">
                    <Input
                      type="number"
                      min={0}
                      step={100000}
                      className="font-mono text-sm"
                      value={taskBudgetTokens}
                      aria-invalid={!!taskBudgetErrors.tokens || undefined}
                      disabled={!loaded}
                      onChange={(e) => setTaskBudgetTokens(e.target.value)}
                    />
                  </ValidatedField>
                  <ValidatedField label="任务 USD 上限" error={taskBudgetErrors.usd} hint="0 = 不限">
                    <Input
                      type="number"
                      min={0}
                      step={0.01}
                      className="font-mono text-sm"
                      value={taskBudgetUSD}
                      aria-invalid={!!taskBudgetErrors.usd || undefined}
                      disabled={!loaded}
                      onChange={(e) => setTaskBudgetUSD(e.target.value)}
                    />
                  </ValidatedField>
                  <ValidatedField label="任务墙钟上限（分钟）" error={taskBudgetErrors.minutes} hint="0 = 不限">
                    <Input
                      type="number"
                      min={0}
                      max={10080}
                      className="font-mono text-sm"
                      value={taskBudgetMinutes}
                      aria-invalid={!!taskBudgetErrors.minutes || undefined}
                      disabled={!loaded}
                      onChange={(e) => setTaskBudgetMinutes(e.target.value)}
                    />
                  </ValidatedField>
                  <ValidatedField label="预警阈值 %" error={taskBudgetErrors.warnPct}>
                    <Input
                      type="number"
                      min={50}
                      max={95}
                      className="font-mono text-sm"
                      value={taskBudgetWarnPct}
                      aria-invalid={!!taskBudgetErrors.warnPct || undefined}
                      disabled={!loaded}
                      onChange={(e) => setTaskBudgetWarnPct(e.target.value)}
                    />
                  </ValidatedField>
                </div>
                <div>
                  <SaveButton action={taskBudgetAction} label="保存" loadingLabel="保存中…" disabled={!loaded} />
                </div>
                <Note>
                  <p>与意图级预算互补；USD 按内置参考价估算，无定价模型按 0 计（仅作为下限）。</p>
                </Note>
              </CardContent>
            </Card>
            {showAdvanced && (
              <div className="lg:col-span-1">
                <PeakValleyCard />
              </div>
            )}
            {showAdvanced && (
              <Card>
                <CardHeader>
                  <CardTitleWithIcon icon={ShieldAlertIcon}>操作约束注入</CardTitleWithIcon>
                  <CardDescription>
                    把任务的操作约束（allow / deny 条目）拼进对应 Agent
                    的系统提示以框定探索边界。切换即时生效（下一轮读取）。
                  </CardDescription>
                </CardHeader>
                <CardContent className="flex flex-1 flex-col justify-center gap-4">
                  <div className="flex items-center justify-between gap-4">
                    <Label htmlFor="inject-planner" className="font-normal text-muted-foreground text-sm">
                      注入规划者（planner）{injectPlanner ? " · 已开启" : " · 已关闭"}
                    </Label>
                    <Switch
                      id="inject-planner"
                      checked={injectPlanner}
                      disabled={!loaded}
                      onCheckedChange={toggleInjectPlanner}
                    />
                  </div>
                  <div className="flex items-center justify-between gap-4">
                    <Label htmlFor="inject-worker" className="font-normal text-muted-foreground text-sm">
                      注入执行者（worker）{injectWorker ? " · 已开启" : " · 已关闭"}
                    </Label>
                    <Switch
                      id="inject-worker"
                      checked={injectWorker}
                      disabled={!loaded}
                      onCheckedChange={toggleInjectWorker}
                    />
                  </div>
                </CardContent>
              </Card>
            )}
            {showAdvanced && (
              <Card>
                <CardHeader>
                  <CardTitleWithIcon icon={GaugeIcon}>意图级软预算与重复调用拦截</CardTitleWithIcon>
                  <CardDescription>
                    单意图累计 token 超预算后向 worker 注入一次收尾提醒（软提醒，不杀进程）。重复调用拦截随此开关联动。
                  </CardDescription>
                </CardHeader>
                <CardContent className="flex flex-1 flex-col gap-4">
                  <div className="flex items-center justify-between gap-4 rounded-md bg-surface-2/50 px-3 py-2">
                    <div className="flex flex-col">
                      <span className="font-medium text-sm">启用意图预算提醒</span>
                      <span className="text-muted-foreground text-xs">关闭后不注入提醒，也不做重复调用拦截</span>
                    </div>
                    <Switch checked={intentBudgetEnabled} disabled={!loaded} onCheckedChange={setIntentBudgetEnabled} />
                  </div>
                  <div className="grid gap-3 sm:grid-cols-2">
                    <ValidatedField label="单意图 token 预算" error={intentBudgetErrors.tokens}>
                      <Input
                        type="number"
                        min={500000}
                        max={20000000}
                        step={100000}
                        className="font-mono text-sm"
                        value={intentBudgetTokens}
                        aria-invalid={!!intentBudgetErrors.tokens || undefined}
                        disabled={!loaded}
                        onChange={(e) => setIntentBudgetTokens(e.target.value)}
                      />
                    </ValidatedField>
                    <ValidatedField label="墙钟预算（分钟）" error={intentBudgetErrors.minutes} hint="0 = 关">
                      <Input
                        type="number"
                        min={0}
                        max={240}
                        className="font-mono text-sm"
                        value={intentBudgetMinutes}
                        aria-invalid={!!intentBudgetErrors.minutes || undefined}
                        disabled={!loaded}
                        onChange={(e) => setIntentBudgetMinutes(e.target.value)}
                      />
                    </ValidatedField>
                  </div>
                  <ValidatedField label="超预算模式">
                    <OptionCards
                      value={intentBudgetMode}
                      onValueChange={setIntentBudgetMode}
                      columns={2}
                      compact
                      options={[
                        { value: "soft", title: "soft", description: "提醒一次，任务继续" },
                        { value: "hard", title: "hard", description: "强制收尾" },
                      ]}
                    />
                  </ValidatedField>
                  <div>
                    <SaveButton action={intentBudgetAction} label="保存" loadingLabel="保存中…" disabled={!loaded} />
                  </div>
                  <Note>
                    <p>默认 300 万 token：任务 5 实测单意图均值约 300 万，超出的意图通常是空转。</p>
                    <p>
                      重复调用拦截：同一工具 + 完全相同入参连续 3 次会被拦下并回喂纠正提示；同一串最多拦 2
                      次，之后放行兜底。
                    </p>
                  </Note>
                </CardContent>
              </Card>
            )}
            <ResourceCard className="lg:col-span-2" />
          </SettingsSection>

          <SettingsSection id="model" title={t("settings.section.model")}>
            {showAdvanced && (
              <Card className="lg:col-span-2">
                <CardHeader>
                  <CardTitleWithIcon icon={CpuIcon}>上下文压缩参数</CardTitleWithIcon>
                  <CardDescription>
                    冷节点压缩（已完成探索结论压成摘要）在后台运行。三项填 0 使用默认值（65536 token / 1200 秒 / 单块 6
                    节点），对之后启动的任务生效。
                  </CardDescription>
                </CardHeader>
                <CardContent className="flex flex-1 flex-col gap-4">
                  <div className="grid gap-3 sm:grid-cols-3">
                    <ValidatedField
                      label="输出预算 (token)"
                      htmlFor="compaction-tokens"
                      error={compactionErrors.tokens}
                    >
                      <Input
                        id="compaction-tokens"
                        type="number"
                        min={0}
                        step={1024}
                        className="font-mono text-sm"
                        placeholder="0 = 默认 65536"
                        value={compactionTokens}
                        aria-invalid={!!compactionErrors.tokens || undefined}
                        disabled={!loaded}
                        onChange={(e) => setCompactionTokens(e.target.value)}
                      />
                    </ValidatedField>
                    <ValidatedField label="单次超时 (秒)" htmlFor="compaction-timeout" error={compactionErrors.timeout}>
                      <Input
                        id="compaction-timeout"
                        type="number"
                        min={0}
                        step={60}
                        className="font-mono text-sm"
                        placeholder="0 = 默认 1200"
                        value={compactionTimeout}
                        aria-invalid={!!compactionErrors.timeout || undefined}
                        disabled={!loaded}
                        onChange={(e) => setCompactionTimeout(e.target.value)}
                      />
                    </ValidatedField>
                    <ValidatedField
                      label="单块节点数上限"
                      htmlFor="compaction-members"
                      error={compactionErrors.members}
                    >
                      <Input
                        id="compaction-members"
                        type="number"
                        min={0}
                        className="font-mono text-sm"
                        placeholder="0 = 默认 6"
                        value={compactionMembers}
                        aria-invalid={!!compactionErrors.members || undefined}
                        disabled={!loaded}
                        onChange={(e) => setCompactionMembers(e.target.value)}
                      />
                    </ValidatedField>
                  </div>
                  {/* B10:压缩器模型。规划器跑贵模型时，把机械的冷节点压缩钉在便宜模型上省钱。 */}
                  <ValidatedField label="压缩器模型" hint="冷节点压缩是一次性后台调用，适合钉在低价模型上。">
                    <Combobox
                      items={compactorIDs}
                      itemToStringValue={compactorLabel}
                      value={compactorProfile}
                      onValueChange={(v) => saveCompactorProfile(v ?? "0")}
                    >
                      <ComboboxTrigger
                        className={!loaded || compactorIDs.length === 0 ? "pointer-events-none opacity-50" : undefined}
                      >
                        <span className="flex min-w-0 items-center gap-2 truncate text-sm">
                          <span
                            aria-hidden="true"
                            className="flex size-5 shrink-0 items-center justify-center rounded-sm bg-primary/10 font-mono text-[11px] text-primary"
                          >
                            {compactorProfile === "0"
                              ? "P"
                              : (compactorLabel(compactorProfile)[0] ?? "?").toUpperCase()}
                          </span>
                          <span className="truncate">{compactorLabel(compactorProfile)}</span>
                        </span>
                      </ComboboxTrigger>
                      <ComboboxContent className="w-72">
                        <ComboboxInput placeholder="搜索 LLM 配置" showTrigger={false} />
                        <ComboboxEmpty>没有匹配的配置</ComboboxEmpty>
                        <ComboboxList>
                          {(id: string) => (
                            <ComboboxItem key={id} value={id}>
                              <span
                                aria-hidden="true"
                                className="flex size-5 shrink-0 items-center justify-center rounded-sm bg-primary/10 font-mono text-[11px] text-primary"
                              >
                                {id === "0" ? "P" : (compactorLabel(id)[0] ?? "?").toUpperCase()}
                              </span>
                              <span className="truncate">{id === "0" ? "跟随规划器（默认）" : compactorLabel(id)}</span>
                            </ComboboxItem>
                          )}
                        </ComboboxList>
                      </ComboboxContent>
                    </Combobox>
                  </ValidatedField>
                  <div>
                    <SaveButton action={compactionAction} label="保存" loadingLabel="保存中…" disabled={!loaded} />
                  </div>
                  <Note>
                    <p>
                      输出预算是「思考 +
                      正文」共用额度：思考型模型的思考长度随额度线性膨胀，给太小会一直想、正文为空（实测 1500–8192
                      均复现），默认 65536。
                    </p>
                    <p>单块节点上限决定一次请求塞多少节点：9 节点仍有块失败，6 节点稳定收尾，超大连通块必须切分。</p>
                    <p>
                      钉住的配置被删 / 无 Key
                      时自动落回跟随规划器；额度耗尽按绑定语义直接失败（换配置或改回跟随规划器）。
                    </p>
                  </Note>
                </CardContent>
              </Card>
            )}
            {showAdvanced && (
              <Card className="lg:col-span-2">
                <CardHeader>
                  <CardTitleWithIcon icon={FlaskConicalIcon}>实验功能</CardTitleWithIcon>
                  <CardDescription>尚在验证中的机制，默认关闭，可能改变 Agent 行为或影响稳定性。</CardDescription>
                </CardHeader>
                <CardContent className="flex items-center justify-between gap-4">
                  <Label htmlFor="noa-compaction" className="font-normal text-muted-foreground text-sm">
                    noa 上下文压缩{noaCompaction ? " · 已开启" : " · 已关闭"}
                  </Label>
                  <Switch
                    id="noa-compaction"
                    checked={noaCompaction}
                    disabled={!loaded}
                    onCheckedChange={toggleNoaCompaction}
                  />
                </CardContent>
                <CardContent className="pt-0">
                  <Note>
                    <p>
                      开启后四类 Agent（规划者 / 执行者 / 主 Agent / 对话）改用 noa
                      主动压缩长对话历史，取代内置压缩；压缩原文归档到任务工作目录。
                    </p>
                    <p>切换即时生效（对之后启动的运行生效），无需重建 Agent；关闭后立即恢复内置压缩。</p>
                  </Note>
                </CardContent>
              </Card>
            )}
          </SettingsSection>

          <SettingsSection id="prefs" title={t("settings.section.prefs")}>
            <Card className="lg:col-span-2">
              <CardHeader>
                <CardTitleWithIcon icon={SearchIcon}>网络搜索</CardTitleWithIcon>
                <CardDescription>
                  总开关 + 来源配置。开启后才能在各 Agent 配置里单独启用 web_search（仅返回标题 / 链接 / 摘要，正文由
                  WebFetch 抓取）。不走记录代理，独立于流量捕获。
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-1 flex-col gap-4">
                <StepperNav
                  steps={SEARCH_STEPS}
                  index={searchStepper.index}
                  maxVisited={searchStepper.maxVisited}
                  onStepClick={searchStepper.goTo}
                />
                <StepPanel dir={searchStepper.dir} stepKey={searchStepper.index}>
                  {searchStepper.index === 0 && (
                    <div className="flex flex-col gap-4">
                      <div className="flex items-center justify-between gap-4">
                        <Label htmlFor="web-search" className="font-normal text-muted-foreground text-sm">
                          {webSearch ? "已开启 · 可在各 Agent 配置里单独启用" : "已关闭 · 各 Agent 无法启用网络搜索"}
                        </Label>
                        <Switch
                          id="web-search"
                          checked={webSearch}
                          disabled={!loaded || saving}
                          onCheckedChange={(v) => {
                            setWebSearch(v); // optimistic
                            saveWebSearch({ web_search_enabled: v });
                          }}
                        />
                      </div>
                      <ValidatedField label="搜索来源">
                        <OptionCards
                          value={backend}
                          onValueChange={(v) => {
                            setBackend(v); // optimistic
                            saveWebSearch({ web_search_backend: v });
                          }}
                          disabled={!loaded || saving}
                          columns={2}
                          options={[
                            {
                              value: "ddgs",
                              icon: GlobeIcon,
                              title: "DuckDuckGo (ddgs)",
                              description: "免费，无需 Key",
                            },
                            {
                              value: "brave-free",
                              icon: SearchIcon,
                              title: "Brave 免费版",
                              description: "需 API Key · 约 2,000 次/月",
                            },
                            { value: "tavily", icon: ZapIcon, title: "Tavily", description: "需 API Key" },
                            {
                              value: "deepseek",
                              icon: SparklesIcon,
                              title: "DeepSeek 官方",
                              description: "原生搜索接口 · 按成功请求计费",
                            },
                          ]}
                        />
                      </ValidatedField>
                    </div>
                  )}
                  {searchStepper.index === 1 && (
                    <div className="flex flex-col gap-4">
                      {!webSearch ? (
                        <p className="text-muted-foreground text-sm">先在「启用与来源」开启总开关。</p>
                      ) : (
                        <>
                          <Reveal open={backend === "ddgs"}>
                            <p className="text-muted-foreground text-sm">DuckDuckGo 无需凭据。</p>
                          </Reveal>
                          <Reveal open={backend === "brave-free"}>
                            <div className="flex flex-col gap-2">
                              <ValidatedField
                                label="Brave Search API Key"
                                htmlFor="brave-key"
                                hint={braveKeySet ? undefined : "前往 brave.com/search/api 获取 Key"}
                              >
                                <div className="flex items-center gap-2">
                                  <Input
                                    id="brave-key"
                                    type="password"
                                    autoComplete="off"
                                    placeholder={braveKeySet ? "已配置（留空则不变）" : "输入 Brave API Key"}
                                    value={braveKeyInput}
                                    disabled={!loaded}
                                    onChange={(e) => setBraveKeyInput(e.target.value)}
                                  />
                                  <SaveButton
                                    action={braveKeyAction}
                                    label="保存 Key"
                                    loadingLabel="保存中…"
                                    disabled={!loaded || braveKeyInput.trim() === ""}
                                  />
                                </div>
                              </ValidatedField>
                              {braveKeySet && (
                                <p className="inline-flex items-center gap-1 text-success text-xs">
                                  <KeyRoundIcon className="size-3.5" aria-hidden="true" />
                                  已配置
                                </p>
                              )}
                              {braveNeedsKey && (
                                <p className="text-warning text-xs">
                                  已选择 Brave 但尚未配置 Key，保存 Key 前搜索工具不会启用。
                                </p>
                              )}
                            </div>
                          </Reveal>
                          <Reveal open={backend === "tavily"}>
                            <div className="flex flex-col gap-2">
                              <ValidatedField
                                label="Tavily Search API Key"
                                htmlFor="tavily-key"
                                hint={tavilyKeySet ? undefined : "前往 tavily.com 注册并获取 API Key（tvly-…）"}
                              >
                                <div className="flex items-center gap-2">
                                  <Input
                                    id="tavily-key"
                                    type="password"
                                    autoComplete="off"
                                    placeholder={tavilyKeySet ? "已配置（留空则不变）" : "输入 Tavily API Key"}
                                    value={tavilyKeyInput}
                                    disabled={!loaded}
                                    onChange={(e) => setTavilyKeyInput(e.target.value)}
                                  />
                                  <SaveButton
                                    action={tavilyKeyAction}
                                    label="保存 Key"
                                    loadingLabel="保存中…"
                                    disabled={!loaded || tavilyKeyInput.trim() === ""}
                                  />
                                </div>
                              </ValidatedField>
                              {tavilyKeySet && (
                                <p className="inline-flex items-center gap-1 text-success text-xs">
                                  <KeyRoundIcon className="size-3.5" aria-hidden="true" />
                                  已配置
                                </p>
                              )}
                              {webSearch && backend === "tavily" && !tavilyKeySet && (
                                <p className="text-warning text-xs">
                                  已选择 Tavily 但尚未配置 Key，保存 Key 前搜索工具不会启用。
                                </p>
                              )}
                            </div>
                          </Reveal>
                          <Reveal open={backend === "deepseek"}>
                            <div className="flex flex-col gap-3 rounded-md bg-surface-2/50 p-3">
                              <p className="text-muted-foreground text-xs leading-relaxed">
                                走 DeepSeek 原生搜索接口（<code className="font-mono">POST /v1/tools/search</code>
                                ），按成功请求计费（每 1000 次 5 元），
                                不消耗模型调用；官方搜索语法可用，摘要为节选，正文仍由 WebFetch 抓取。未配置独立 Key
                                时回退激活的 LLM 配置（仅限官方 https 端点）。
                              </p>
                              <ValidatedField
                                label="Base URL"
                                htmlFor="ds-base-url"
                                error={dsBaseUrlError}
                                hint="留空 = https://api.deepseek.com；根地址 / /v1 / 完整端点均可"
                              >
                                <Input
                                  id="ds-base-url"
                                  autoComplete="off"
                                  className="font-mono text-sm"
                                  placeholder="https://api.deepseek.com"
                                  value={dsBaseUrl}
                                  aria-invalid={!!dsBaseUrlError || undefined}
                                  disabled={!loaded}
                                  onChange={(e) => setDsBaseUrl(e.target.value)}
                                />
                              </ValidatedField>
                              <p className="text-muted-foreground text-xs">
                                实际请求：<code className="font-mono">{dsEndpointPreview}</code>
                              </p>
                              <ValidatedField label="Search API Key" htmlFor="ds-api-key">
                                <div className="flex items-center gap-2">
                                  <Input
                                    id="ds-api-key"
                                    type="password"
                                    autoComplete="off"
                                    placeholder={dsKeySet ? "已配置（留空则不变）" : "输入 DeepSeek Search API Key"}
                                    value={dsKeyInput}
                                    disabled={!loaded}
                                    onChange={(e) => setDsKeyInput(e.target.value)}
                                  />
                                  <SaveButton
                                    action={dsCredsAction}
                                    label="保存"
                                    loadingLabel="保存中…"
                                    disabled={!loaded}
                                  />
                                </div>
                              </ValidatedField>
                              {dsKeySet && (
                                <p className="inline-flex items-center gap-1 text-success text-xs">
                                  <KeyRoundIcon className="size-3.5" aria-hidden="true" />
                                  已配置
                                </p>
                              )}
                              <p className="text-muted-foreground text-xs">
                                未配置 Key 且激活的 LLM 配置不是 DeepSeek 官方 https 端点时，web_search 工具不会注入。
                              </p>
                            </div>
                          </Reveal>
                        </>
                      )}
                    </div>
                  )}
                  {searchStepper.index === 2 && (
                    <div className="flex flex-col gap-4">
                      {!webSearch ? (
                        <p className="text-muted-foreground text-sm">先在「启用与来源」开启总开关。</p>
                      ) : (
                        <>
                          <ValidatedField
                            label="出口代理（可选）"
                            htmlFor="ws-proxy"
                            error={searchProxyError}
                            hint="仅用于访问搜索端点，与记录流量的 MITM 代理无关。"
                          >
                            <div className="flex items-center gap-2">
                              <Input
                                id="ws-proxy"
                                autoComplete="off"
                                className="font-mono text-sm"
                                placeholder="http://host:port 或 socks5://host:port"
                                value={proxyInput}
                                aria-invalid={!!searchProxyError || undefined}
                                disabled={!loaded}
                                onChange={(e) => setProxyInput(e.target.value)}
                              />
                              <SaveButton
                                action={searchProxyAction}
                                label="保存"
                                loadingLabel="保存中…"
                                disabled={!loaded}
                              />
                            </div>
                          </ValidatedField>
                          <div className="flex items-center justify-between gap-4 border-hairline border-t pt-4">
                            <p className="text-muted-foreground text-xs">
                              用当前配置（来源 + 代理 + Key）实际搜索一次「test」验证连通性。
                            </p>
                            <Button
                              type="button"
                              variant="outline"
                              onClick={runTest}
                              disabled={!loaded || testing}
                              className="shrink-0"
                            >
                              {testing ? "测试中…" : "测试搜索"}
                            </Button>
                          </div>
                        </>
                      )}
                    </div>
                  )}
                </StepPanel>
                <div className="flex items-center justify-between gap-2 border-hairline border-t pt-3">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={searchStepper.back}
                    disabled={searchStepper.isFirst}
                  >
                    上一步
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => searchStepper.next()}
                    disabled={searchStepper.isLast}
                  >
                    下一步
                  </Button>
                </div>
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitleWithIcon icon={KeyboardIcon}>会话输入框发送键位</CardTitleWithIcon>
                <CardDescription>
                  对话页与任务详情的主 Agent 会话输入框共用此设置，切换即时生效。仅存本浏览器，不随账号同步。
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-1 flex-col justify-center gap-3">
                <OptionCards
                  value={sendMode}
                  onValueChange={(v) => setChatSendMode(v as ChatSendMode)}
                  columns={1}
                  compact
                  options={CHAT_SEND_MODE_OPTIONS.map((o) => ({ value: o.value, title: o.label }))}
                />
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitleWithIcon icon={DatabaseIcon}>证据附件限额</CardTitleWithIcon>
                <CardDescription>
                  每个任务的证据附件件数与总量上限。留空 / 0 = 恢复默认（300 件 / 500 MB）。
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-1 flex-col gap-3">
                <div className="grid gap-3 sm:grid-cols-2">
                  <ValidatedField label="件数" error={artifactErrors.count}>
                    <Input
                      inputMode="numeric"
                      className="font-mono text-sm"
                      placeholder="默认 300"
                      value={artMaxCount}
                      aria-invalid={!!artifactErrors.count || undefined}
                      disabled={!loaded}
                      onChange={(e) => setArtMaxCount(e.target.value.replace(/[^0-9]/g, ""))}
                    />
                  </ValidatedField>
                  <ValidatedField label="总量 (MB)" error={artifactErrors.mb}>
                    <Input
                      inputMode="numeric"
                      className="font-mono text-sm"
                      placeholder="默认 500"
                      value={artMaxBytes}
                      aria-invalid={!!artifactErrors.mb || undefined}
                      disabled={!loaded}
                      onChange={(e) => setArtMaxBytes(e.target.value.replace(/[^0-9]/g, ""))}
                    />
                  </ValidatedField>
                </div>
                <div>
                  <SaveButton action={artifactQuotaAction} label="保存" loadingLabel="保存中…" disabled={!loaded} />
                </div>
                <Note>
                  <p>长任务触顶后 save_evidence 会失败；可在任务页删除旧附件释放配额，或在此调高。</p>
                </Note>
              </CardContent>
            </Card>
            {showAdvanced && (
              <Card>
                <CardHeader>
                  <CardTitleWithIcon icon={CpuIcon}>自定义脚本 · Python 解释器</CardTitleWithIcon>
                  <CardDescription>
                    自定义 script 类型工具用它跑 Python。留空则运行时自动检测（python3 优先）。
                  </CardDescription>
                </CardHeader>
                <CardContent className="flex flex-1 flex-col justify-center gap-3">
                  <ValidatedField label="解释器路径" hint="可填 venv / 特定版本的绝对路径。">
                    <Input
                      className="font-mono text-sm"
                      placeholder="/usr/bin/python3"
                      value={pyInterp}
                      disabled={!loaded}
                      onChange={(e) => setPyInterp(e.target.value)}
                    />
                  </ValidatedField>
                  <div className="flex items-center gap-2">
                    <Button variant="outline" onClick={detectPython} disabled={!loaded || saving}>
                      重新检测
                    </Button>
                    <SaveButton
                      action={pythonAction}
                      label="保存"
                      loadingLabel="保存中…"
                      disabled={!loaded || saving}
                    />
                  </div>
                </CardContent>
              </Card>
            )}
          </SettingsSection>

          <SettingsSection id="maintenance" title={t("settings.section.maintenance")}>
            <Card className="lg:col-span-2">
              <CardHeader>
                <CardTitleWithIcon icon={SearchIcon}>诊断与排障</CardTitleWithIcon>
                <CardDescription>
                  导出诊断包（zip）：设置、运行指标、任务 / 目标 / 意图、执行轨迹、漏洞 /
                  事实、事件时间线、分层日志与数据完整性自检。不含 LLM / 代理凭据、流量与证据正文。
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-1 flex-col justify-center gap-4">
                <div className="flex items-center justify-between gap-3 rounded-md bg-surface-2/50 px-3 py-2">
                  <div className="min-w-0">
                    <div className="text-sm">包含详细执行轨迹</div>
                    <div className="text-muted-foreground text-xs">
                      带 worker 逐步工具轨迹（参数只保留形状摘要）与更大日志窗口，体积可达 50 MB。
                    </div>
                  </div>
                  <Switch checked={diagDetail} onCheckedChange={setDiagDetail} />
                </div>
                <div>
                  <SaveButton
                    action={diagnosticsAction}
                    label="导出诊断包（zip）"
                    loadingLabel="导出中…"
                    successLabel="已导出"
                    disabled={!loaded}
                  />
                </div>
              </CardContent>
            </Card>
          </SettingsSection>
        </div>
      </div>
    </AttemptProvider>
  );
}
