import type { Activity, Finding, Task } from "@/lib/types";

/**
 * 4zreco 真实数据 → FORGE 大屏的数据映射（4zrcin web/src/situation/forge-data.ts
 * 的移植版）。视觉模型沿用 FORGE 的「左侧输入、中央核、右侧产出」结构，语义换
 * 成 4zreco：左侧 = 运行/排队的任务槽位，右侧 = 漏洞发现结果，底部 = 事件流、
 * Token、严重度构成、任务遥测。
 *
 * 粒度差异：4zrcin 的账本是「意图」粒度，4zreco 这里映射到「任务」粒度——运行
 * 槽位是任务（in_flight 是它的 worker 数），结果面板是 findings（按任务过滤）。
 * 只做展示映射，不补造状态：没有运行任务的槽位显示「待命」，没有数据的行显示
 * 「—」，时间/ID/标题原样保留。纯函数，DOM 与 WebGL 在 ForgeCore 里。
 */

export interface ForgeAgent {
  id: string
  role: string
  color: string
  status: 'TX' | 'BUSY' | 'IDLE'
  task: string
  load: number
  ctx: number
  queue: number
}

export interface ForgePart {
  name: string
  en: string
  task: string
  agent: string
  color: string
  status: 'FORGING' | 'QUEUED' | 'DONE' | 'BLOCKED'
  progress: number
}

export interface ForgeFinding {
  id: string
  title: string
  kind: string
  t: string
  evidence?: number
}

export interface ForgeTokenRow {
  /** Stable key when two executors share a truncated label. */
  id?: string
  label: string
  value: number | null
  ratio: number
}

export interface ForgeEvent {
  t: string
  agent: string
  verb: string
  text: string
  color: string
}

export interface ForgeDelivery {
  t: string
  id: string
  title: string
  d: string
}

export interface ForgePayload {
  generated_at: string
  job: { id: string; title: string; formName: string; short: string }
  phase: string
  phaseLabel: string
  intents: { running: number; pending: number; done: number; total: number }
  agents: ForgeAgent[]
  parts: ForgePart[]
  findings: ForgeFinding[]
  tokens: ForgeTokenRow[]
  kinds: ForgeTokenRow[]
  telemetry: { abs: number; forged: number; deliv: number; mass: number; tokens: number; vulns: number; facts: number; done: number }
  events: ForgeEvent[]
  deliveries: ForgeDelivery[]
}

export const FORGE_ACTOR_FALLBACK = [
  '#8fe3b9',
  '#8cc8ff',
  '#f2b872',
  '#f0a6c4',
  '#72d4d0',
  '#b9a6ff',
  '#d6df7c',
  '#ff9f8c',
]

function clamp(n: number, lo: number, hi: number): number {
  return n < lo ? lo : n > hi ? hi : n
}

function hhmmss(value: string | undefined): string {
  if (!value) return '--:--:--'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '--:--:--'
  return date.toLocaleTimeString('zh-CN', { hour12: false })
}

/** 运行时从主题 token 取执行者标识色；读不到时用 FORGE 原色。 */
export function readActorColors(): string[] {
  if (typeof document === 'undefined' || typeof getComputedStyle !== 'function') return FORGE_ACTOR_FALLBACK
  const style = getComputedStyle(document.documentElement)
  return FORGE_ACTOR_FALLBACK.map((fallback, index) => {
    const value = style.getPropertyValue(`--actor-${index + 1}`).trim()
    return value || fallback
  })
}

export function taskTotalTokens(t: Task): number | null {
  const tok = t.tokens
  if (!tok) return null
  const total = (tok.input_tokens ?? 0) + (tok.output_tokens ?? 0)
  if (!Number.isFinite(total)) return null
  return total
}

/** 按任务粒度聚合 token：top-4 任务 + 其余合计。没有数据的任务不入列。 */
function taskTokenRows(tasks: Task[]): ForgeTokenRow[] {
  const rows = tasks
    .map((t) => ({ id: t.id, label: (t.name || t.description || `任务 #${t.id}`).slice(0, 10), value: taskTotalTokens(t) }))
    .filter((row): row is { id: string; label: string; value: number } => row.value !== null && row.value > 0)
    .sort((a, b) => b.value - a.value)
  if (rows.length === 0) return []
  const shown = rows.slice(0, 4)
  const rest = rows.slice(4)
  const out: ForgeTokenRow[] = shown.map((row) => ({ id: `task:${row.id}`, label: row.label, value: row.value, ratio: 0 }))
  if (rest.length > 0) {
    out.push({
      id: 'task:rest',
      label: `其余 ${rest.length} 项`,
      value: rest.reduce((sum, row) => sum + row.value, 0),
      ratio: 0,
    })
  }
  const max = Math.max(1, ...out.map((row) => row.value ?? 0))
  return out.map((row) => ({ ...row, ratio: (row.value ?? 0) / max }))
}

const SEVERITY_KINDS = ['critical', 'high', 'medium', 'low'] as const

/** 严重度构成（事实构成面板）：只统计有数的一档，占比相对最大项。 */
function severityKinds(findings: Finding[]): ForgeTokenRow[] {
  const counts = new Map<string, number>()
  for (const f of findings) {
    const sev = (f.severity || 'unlabelled').toLowerCase()
    counts.set(sev, (counts.get(sev) ?? 0) + 1)
  }
  const entries = [...counts.entries()].sort((a, b) => b[1] - a[1])
  const max = Math.max(1, ...entries.map(([, count]) => count))
  return entries.slice(0, 7).map(([label, value]) => ({ label: label.toUpperCase(), value, ratio: value / max }))
}

export interface ForgeInput {
  tasks: Task[]
  activity: Activity[]
  findings: Finding[]
  /** 全局 token 计量（tokenStats().total；undefined=还没有上报，显示 — 不造 0）。 */
  usage?: { input_tokens: number; output_tokens: number; cache_read_tokens: number }
  /** 当前项目上下文（顶栏切换器选中的项目；0=全部）。 */
  projectName?: string
  projectID?: string
  colors?: string[]
}

export function buildForgePayload(input: ForgeInput): ForgePayload {
  const colors = input.colors?.length ? input.colors : FORGE_ACTOR_FALLBACK
  const scoped =
    input.projectID && input.projectID !== '0'
      ? input.tasks.filter((t) => t.project_id != null && String(t.project_id) === input.projectID)
      : input.tasks
  const scopedFindings =
    input.projectID && input.projectID !== '0'
      ? (() => {
          const ids = new Set(scoped.map((t) => t.id))
          return input.findings.filter((f) => (f.task_id ? ids.has(f.task_id) : false))
        })()
      : input.findings

  const runningTasks = scoped.filter((t) => t.status === 'running' && !t.paused && !t.queued)
  const pendingTasks = scoped.filter((t) => t.status === 'queued' || t.status === 'created')
  const doneTasks = scoped.filter((t) => t.status === 'done')
  const totalRunning = runningTasks.length
  const totalPending = pendingTasks.length
  const phase = totalRunning > 0 ? 'build' : totalPending > 0 ? 'split' : 'ingest'
  const phaseLabel =
    totalRunning > 0 ? '正在执行 · LIVE' : totalPending > 0 ? '待派发 · QUEUED' : '账本吸积 · IDLE'

  // 事件流：按任务找最近一条活动，槽位 role/task 用它说话；找不到就用任务名。
  const latestActivityByTask = new Map<string, Activity>()
  for (const item of input.activity) {
    const key = item.source_task_id ?? (item.intent_id ? undefined : undefined)
    if (!key) continue
    if (!latestActivityByTask.has(key)) latestActivityByTask.set(key, item)
  }

  const workSlots: { task: Task; running: boolean }[] = [
    ...runningTasks.map((task) => ({ task, running: true })),
    ...pendingTasks.map((task) => ({ task, running: false })),
  ]
  const agents: ForgeAgent[] = Array.from({ length: 8 }, (_, index) => {
    const entry = workSlots[index]
    if (!entry) {
      return {
        id: `待命-${index + 1}`,
        role: '待命',
        color: colors[index],
        status: 'IDLE',
        task: '无运行任务',
        load: 0,
        ctx: 0,
        queue: 0,
      }
    }
    const task = entry.task
    const latest = latestActivityByTask.get(task.id)
    const workers = Math.max(task.in_flight ?? 0, entry.running ? 1 : 0)
    return {
      id: String(task.id).slice(0, 16),
      role: entry.running ? (latest?.tool || `worker×${workers}`) : '待派发',
      color: colors[index],
      status: entry.running ? 'TX' : 'IDLE',
      task: entry.running ? (latest?.summary || task.name || task.description) : task.name || task.description,
      load: entry.running ? clamp(0.45 + (Math.min(workers, 4) / 4) * 0.5, 0.1, 0.99) : 0.18,
      ctx: 0,
      queue: task.open_intents ?? 0,
    }
  })

  const recentFindings = scopedFindings.slice(0, 8)
  const findings: ForgeFinding[] = recentFindings.map((f) => ({
    id: f.id,
    title: `${f.name || f.vulnclass}${f.summary ? `：${f.summary.slice(0, 48)}` : ''}`.slice(0, 72),
    kind: (f.severity || 'fact').toLowerCase(),
    t: hhmmss(f.ts),
    evidence: f.traffic_count,
  }))

  const parts: ForgePart[] = findings.slice(0, 7).map((finding, index) => ({
    name: finding.kind.toUpperCase(),
    en: finding.id.slice(0, 10).toUpperCase(),
    task: finding.title,
    agent: recentFindings[index]?.task_id ? String(recentFindings[index].task_id).slice(0, 10) : 'ledger',
    color: colors[index % colors.length],
    status: 'DONE',
    progress: 1,
  }))
  while (parts.length < 7) {
    const index = parts.length
    parts.push({
      name: '待产',
      en: '—',
      task: '暂无结果',
      agent: 'ledger',
      color: colors[index % colors.length],
      status: 'QUEUED',
      progress: 0,
    })
  }

  const events: ForgeEvent[] = (input.activity ?? [])
    .slice(-12)
    .reverse()
    .map((item, index) => ({
      t: hhmmss(item.ts),
      agent: item.worker,
      verb: (item.tool || item.kind).toUpperCase(),
      text: item.summary,
      color: colors[index % colors.length],
    }))

  const deliveries: ForgeDelivery[] = findings.slice(0, 4).map((finding) => ({
    t: finding.t,
    id: finding.id,
    title: finding.title,
    d: finding.kind,
  }))
  if (deliveries.length === 0) {
    for (const task of doneTasks.slice(0, 4)) {
      deliveries.push({
        t: '--:--',
        id: String(task.id),
        title: task.name || task.description || `任务 #${task.id}`,
        d: 'done',
      })
    }
  }

  const usage = input.usage
  const inTokens = usage && Number.isFinite(usage.input_tokens) ? usage.input_tokens : null
  const outTokens = usage && Number.isFinite(usage.output_tokens) ? usage.output_tokens : null
  const cacheTokens = usage && Number.isFinite(usage.cache_read_tokens) ? usage.cache_read_tokens : null
  const tokensTotal =
    inTokens != null && outTokens != null ? inTokens + outTokens : null
  const tokens: ForgeTokenRow[] = [
    { id: 'input', label: '输入', value: inTokens, ratio: 0 },
    { id: 'output', label: '输出', value: outTokens, ratio: 0 },
    { id: 'cache', label: '缓存读', value: cacheTokens, ratio: 0 },
    ...(tokensTotal != null ? [{ id: 'total', label: '合计', value: tokensTotal, ratio: 0 }] : []),
    ...taskTokenRows(scoped),
  ]
  const tokenMax = Math.max(1, ...tokens.map((row) => row.value ?? 0))
  for (const row of tokens) row.ratio = (row.value ?? 0) / tokenMax

  const kinds = severityKinds(scopedFindings)
  const abs = tokensTotal != null && tokensTotal > 0 ? tokensTotal : scopedFindings.length
  const jobID = (input.projectID && input.projectID !== '0' ? `P-${input.projectID}` : '4ZRECO').toUpperCase().slice(0, 14)
  const jobTitle = input.projectName || '运行态势'
  const vulns = scopedFindings.length

  return {
    generated_at: new Date().toISOString(),
    job: { id: jobID, title: jobTitle, formName: '4ZRECO 任务账本', short: '4ZRECO' },
    phase,
    phaseLabel,
    intents: { running: totalRunning, pending: totalPending, done: doneTasks.length, total: scoped.length },
    agents,
    parts,
    findings,
    tokens,
    kinds,
    telemetry: {
      abs: Math.round(abs),
      forged: scopedFindings.length,
      deliv: doneTasks.length,
      mass: clamp(0.78 + (totalRunning / Math.max(1, scoped.length)) * 0.2, 0.78, 0.98),
      tokens: tokensTotal != null ? Math.round(tokensTotal) : 0,
      vulns,
      facts: scopedFindings.length,
      done: doneTasks.length,
    },
    events,
    deliveries,
  }
}
