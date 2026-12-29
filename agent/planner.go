package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/Autumn-27/norma/agentcore"
	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
	"github.com/Autumn-27/norma/transcript"
	"github.com/c1ayooo/4zreco/db"
	"github.com/c1ayooo/4zreco/intercept"
	"github.com/c1ayooo/4zreco/telemetry"
	"go.opentelemetry.io/otel/attribute"
)

// Planner is the event-driven LLM planner (docs §4.3): each time the asset or
// exploration graph changes (debounced), it reads the exploration route, queries
// assets, judges whether the task goal is met, and emits 0..N exploration intents
// into the frontier. It is the sole intent generator.
type Planner struct {
	// intentQueue 返回 (派发阈值, worker 数)；nil = 不限制。
	intentQueue     func() (int, int)
	findingRecorder FindingRecorder
	// 授权边界守卫开关（v0.4.63）：装配时从设置读取，传到 ToolSet。
	scopeGuard           bool
	scopeInheritWrites   bool
	crossTaskNotifyDedup bool
	prov                 llm.Provider
	model                string
	tx                   *transcript.Store                      // raw LLM conversation persistence (nil = off)
	window               int                                    // context window in tokens (for compaction)
	windowFn             func() int                             // optional dynamic task-chain minimum
	maxTurns             int                                    // max agent turns per run (0 = unlimited)
	killWork             func(intentID int64) error             // engine callback to terminate a running work (nil = off)
	steerWork            func(intentID int64, msg string) error // engine callback to steer a running work mid-run (nil = off)
	attributions         func() map[string]any                  // Guard 归因读取（nil = 概览不带 guard_attributions 块）
	proxyAddr            string                                 // recording proxy for WebFetch (empty = direct)
	proxyCACert          string                                 // recording proxy's CA cert path (HTTPS verify)
	webSearch            WebSearchOpts                          // web_search tool backend selection (off by default)
	workDir              string                                 // shared work dir (surfaced in prompt as artifact-output target)
	injectConstraints    func() bool                            // resolver: inject task operation constraints into system prompt? (nil = yes)
	nonStreamingFn       func() bool                            // resolver: use non-streaming (Complete) path? (nil = streaming)
	visionFn             func() bool                            // resolver: model accepts images? (nil = no)
	noaEnabledFn         func() bool                            // resolver: use experimental noa compaction? (nil = off)
	maxTokensFn          func() int                             // resolver: per-reply output cap (nil/0 = send no cap)
	programProfile       *db.ProgramProfile                     // SRC/众测 profile（nil = 不渲染）
	taskAuthBlock        string                                 // 多角色凭据摘要（#24，无明文）
	compactor            *Compactor                             // cold-node compaction (§7); nil = disabled
	// profilePrompt resolves the LLM-profile-scoped overlay for this run (nil =
	// none). Wired by the task bundle; read once per round, so a task-chain
	// profile change takes effect on the next run (the system prompt is fixed
	// for the duration of one run).
	profilePrompt func() ProfilePrompt

	// todos keeps ONE plan-scratchpad per task (keyed by exploration id) so the
	// planner's multi-step plan survives across wake-ups — each Plan() is a fresh
	// session, but the shared store lets it record a serial exploit chain once and
	// dispatch it step-by-step over rounds instead of front-loading it in parallel.
	todoMu sync.Mutex
	todos  map[int64]*actool.TodoStore
}

func NewPlanner(prov llm.Provider, model, workDir string, tx *transcript.Store, window, maxTurns int) *Planner {
	return &Planner{prov: prov, model: model, workDir: workDir, tx: tx, window: window, maxTurns: maxTurns, todos: map[int64]*actool.TodoStore{}}
}

func (p *Planner) SetScopeFlags(scopeGuard, scopeInheritWrites, crossTaskNotifyDedup bool) {
	p.scopeGuard = scopeGuard
	p.scopeInheritWrites = scopeInheritWrites
	p.crossTaskNotifyDedup = crossTaskNotifyDedup
}

// SetProfilePromptResolver wires the per-run LLM-profile overlay. nil = no
// overlay. Called once per planning round.
func (p *Planner) SetProfilePromptResolver(fn func() ProfilePrompt) { p.profilePrompt = fn }

func (p *Planner) promptOverlay() ProfilePrompt {
	if p.profilePrompt != nil {
		return p.profilePrompt()
	}
	return ProfilePrompt{}
}

// SetProgramProfile 注入任务级 SRC/众测 profile（v0.4.112）；nil=不渲染、零行为变化。
func (p *Planner) SetProgramProfile(profile *db.ProgramProfile) { p.programProfile = profile }

// SetTaskAuthBlock 注入多角色凭据摘要（#24）；只含 ID/角色/状态/登录地址，不含秘密。
func (p *Planner) SetTaskAuthBlock(block string) { p.taskAuthBlock = block }

func (p *Planner) SetCompactionWindowResolver(fn func() int) { p.windowFn = fn }

// SetCompactor wires the cold-node compactor (cold-digest §7). Called each
// planner wake-up to advance the round counter, maintain cold stamps, and
// (off the hot path) fold cold nodes into digests. nil = feature disabled.
func (p *Planner) SetCompactor(c *Compactor) { p.compactor = c }

// SetNonStreaming wires a resolver deciding whether runs use the non-streaming
// model path (true = non-streaming). nil/unset = streaming (default).
func (p *Planner) SetNonStreaming(fn func() bool) { p.nonStreamingFn = fn }

func (p *Planner) nonStreaming() bool { return p.nonStreamingFn != nil && p.nonStreamingFn() }

// SetVision wires the per-run image-input capability for consistency: the
// planner does not call view_image itself, but its ToolSet carries the flag so
// potential prompt/gating logic stays in one place.
func (p *Planner) SetVision(fn func() bool) { p.visionFn = fn }

func (p *Planner) vision() bool { return p.visionFn != nil && p.visionFn() }

// SetNoaEnabled wires a resolver deciding whether runs use the experimental noa
// context-compression mechanism. nil/unset = off (built-in compaction). Read per
// run so the settings toggle takes effect without rebuilding the agent.
func (p *Planner) SetNoaEnabled(fn func() bool) { p.noaEnabledFn = fn }

// SetMaxTokens wires a resolver for the per-reply output cap. nil/unset or 0 =
// send no cap and let the endpoint decide. Read per run, like nonStreaming.
func (p *Planner) SetMaxTokens(fn func() int) { p.maxTokensFn = fn }

func (p *Planner) maxTokens() int {
	if p.maxTokensFn == nil {
		return 0
	}
	return p.maxTokensFn()
}

func (p *Planner) compactionWindow() int {
	if p.windowFn != nil {
		return p.windowFn()
	}
	return p.window
}

// SetProxy points the planner's WebFetch at the recording proxy plus the CA cert
// it trusts to verify HTTPS through it (empty addr = direct).
func (p *Planner) SetProxy(addr, caCert string) { p.proxyAddr, p.proxyCACert = addr, caCert }

// SetWebSearch selects the web_search backend for the planner (off by default).
func (p *Planner) SetWebSearch(o WebSearchOpts) { p.webSearch = o }

// SetConstraintInject wires a resolver deciding whether this task's operation
// constraints get injected into the planner system prompt. Read per round so the
// settings toggle takes effect without rebuilding the agent. nil = inject (default).
func (p *Planner) SetConstraintInject(fn func() bool) { p.injectConstraints = fn }

// SetIntentQueueLimit 安装派发阈值 resolver（nil = 不限制）。
func (p *Planner) SetIntentQueueLimit(fn func() (int, int)) { p.intentQueue = fn }

// wantConstraints reports whether constraint injection is enabled (default yes).
func (p *Planner) wantConstraints() bool { return p.injectConstraints == nil || p.injectConstraints() }

// todoFor returns the task's persistent planning todo store, creating it on first
// use. Shared across all of this task's planner wake-ups.
func (p *Planner) todoFor(expID int64) *actool.TodoStore {
	p.todoMu.Lock()
	defer p.todoMu.Unlock()
	s := p.todos[expID]
	if s == nil {
		s = actool.NewTodoStore()
		p.todos[expID] = s
	}
	return s
}

// SetKillWork wires the engine's per-work terminate callback so the planner's
// kill_work tool can stop a single running worker.
func (p *Planner) SetKillWork(fn func(intentID int64) error) { p.killWork = fn }

// SetSteerWork wires the engine's per-work steering callback so the planner's
// steer_work tool can inject a mid-run course-correction into a running worker.
func (p *Planner) SetSteerWork(fn func(intentID int64, msg string) error) { p.steerWork = fn }

// SetAttributions wires the per-task Guard failure-attribution reader so
// graph_overview can carry guard_attributions (blocked/error 计数 → planner 换打法).
func (p *Planner) SetAttributions(fn func() map[string]any) { p.attributions = fn }

// renderPlannerTodos formats the persistent planning todo for injection into the
// wake-up prompt (empty when there are no todos yet — first wake-up).
func renderPlannerTodos(items []actool.Todo) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n【你的规划待办（跨唤醒保留，上一轮你写的）】：\n")
	for _, it := range items {
		mark := map[actool.TodoStatus]string{actool.TodoPending: "☐", actool.TodoInProgress: "▶", actool.TodoCompleted: "✔"}[it.Status]
		if mark == "" {
			mark = "☐"
		}
		b.WriteString(fmt.Sprintf("  %s %s\n", mark, it.Content))
	}
	b.WriteString("据此推进：只对【前置步骤已完成 / 其依赖的 fact 已存在】的下一步派意图；用 TodoWrite 更新清单（把已被 fact 满足的步骤标 completed）。不要重复派已在清单里 pending/in_progress 的步骤。")
	return b.String()
}

// TriggerEvent describes what concretely caused this planning round to fire, so
// the planner looks first at the actual change instead of re-scanning the whole
// overview. Kind:
//
//	"done"    — a worker finished intent IntentID (its output conclusion is fetched).
//	"finding" — a worker reported a finding on intent IntentID (Detail = 摘要).
//	"goal"    — the human (via 主 agent 的 set_goals) added one OR MORE goals in a
//	            single call (Goals = 本次新增的目标文本，1+ 条；set_goals 支持批量).
//	"goal_deleted" — the human deleted a goal from 总览的目标管理 (Detail = 被删目标文本).
//	"goal_edited"  — the human edited a goal from 总览的目标管理 (OldGoal→NewGoal 文本).
//	"cancelled" — the human deleted intent IntentID (Detail = 删除原因). The intent is
//	            stopped (not deleted) and the reason is attached to it as a fact.
//	"review"   — intent IntentID ended exhausted with ZERO write-back (B2:「烧了一整轮
//	            却什么都没留下」). Detail = 该方向最近几步的实动作摘要，事件自带复盘指令。
type TriggerEvent struct {
	Kind     string
	IntentID int64
	Detail   string
	Summary  string   // Kind=="cancelled" 专用：删除前捕获的意图摘要（真删除后节点已不存在，无法再查）
	Goals    []string // Kind=="goal" 专用：本次 set_goals 新增的目标文本（1 条或多条）
	OldGoal  string   // Kind=="goal_edited" 专用：修改前的目标文本
	NewGoal  string   // Kind=="goal_edited" 专用：修改后的目标文本
	Hints    []string // Kind=="hint" 专用：本次 add_hint 新增的提示文本（1 条或多条）
}

// renderTriggers spells out the change(s) that fired this round: for a finished
// worker — which intent + its output conclusion; for a finding — which intent +
// what was found. Empty for time/heartbeat wakes. Reads the store (best-effort;
// a blank field never blocks the round).
func renderTriggers(ts *db.ExplorationStore, evs []TriggerEvent) string {
	if len(evs) == 0 || ts == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n【本次触发本轮的实际变动（先看这里，再决定是否补方向）】：")
	for _, ev := range evs {
		switch ev.Kind {
		case "goal":
			if len(ev.Goals) == 1 {
				b.WriteString(fmt.Sprintf("\n- 人（主 agent）新增了一个目标：%s —— 新的待达成目标，请据此补充探索方向（若尚无对应意图）。", ev.Goals[0]))
			} else {
				b.WriteString(fmt.Sprintf("\n- 人（主 agent）新增了 %d 个目标：%s —— 均为新的待达成目标，请逐一为尚无对应意图的目标补充探索方向。", len(ev.Goals), strings.Join(ev.Goals, "；")))
			}
		case "hint":
			if len(ev.Hints) == 1 {
				b.WriteString(fmt.Sprintf("\n- 人（主 agent）新增了一条战略提示：%s —— 已挂到探索图上，请据此调整/补充探索方向（若尚无对应意图）。", ev.Hints[0]))
			} else {
				b.WriteString(fmt.Sprintf("\n- 人（主 agent）新增了 %d 条战略提示：%s —— 均已挂到探索图上，请逐一据此调整/补充探索方向。", len(ev.Hints), strings.Join(ev.Hints, "；")))
			}
		case "goal_deleted":
			b.WriteString(fmt.Sprintf("\n- 人删除了该目标：%s —— 该目标已移除，请据此重判剩余目标/方向（不必再为它派意图）。", ev.Detail))
		case "goal_edited":
			b.WriteString(fmt.Sprintf("\n- 人修改了目标，由「%s」变为「%s」—— 请据新目标调整探索方向（原方向若已不适用请停派）。", ev.OldGoal, ev.NewGoal))
		case "finding":
			b.WriteString(fmt.Sprintf("\n- 意图 #%d（%s）的 worker 报告了一个 finding：%s", ev.IntentID, intentSummary(ts, ev.IntentID), ev.Detail))
		case "budget_warn":
			// 任务级预算预警（server/task_budget.go）：正文是引擎生成的收敛指令，
			// 必须原样送达；落 default 会被渲染成「意图 #0 的 worker 结束」，指令全丢。
			b.WriteString("\n- " + ev.Detail)
		case "coverage_gap":
			// 引擎侧覆盖矩阵提醒（server/coverage_nudge.go）：某一类漏洞至今没有
			// 任何意图覆盖。不是模型自己的判断，是确定性检查的结果，优先级高。
			b.WriteString("\n- " + ev.Detail)
		case "depth_gap":
			// 引擎侧纵深缺口提醒（server/depth_nudge.go）：资产已多、高危 finding 为 0，
			// 要求停止铺面、把已验证线索打穿成 L3 证据。确定性检查，优先级高于普通观察。
			b.WriteString("\n- " + ev.Detail)
		case "autopilot_stall":
			// 自主推进看门狗：只催促推进，不算「新方向」（不进 freshDirection，
			// 因此不会重置 auto_finish 的 idle 计数）。
			b.WriteString(fmt.Sprintf("\n- 自主推进：%s 本轮必须给出一个推进动作：派新意图、换方向重试、或补证据验证；不得以「探索完毕/信息不足」收场。", ev.Detail))
		case "cancelled":
			// 意图内容优先用删除时捕获的 Summary（真删除后节点已不存在，intentSummary 查不到）。
			sm := ev.Summary
			if sm == "" {
				sm = intentSummary(ts, ev.IntentID)
			}
			b.WriteString(fmt.Sprintf("\n- 意图 #%d 由用户删除，意图内容是：%s、删除原因是：%s。该意图已删除（不再执行）；请据此重新规划。", ev.IntentID, sm, ev.Detail))
		case "review":
			// B2：exhausted 且零写回。指令内嵌在事件文本里（不为此加长 planner 种子提示词）；
			// 步骤摘要缺失时给出主动复盘的替代路径，不让指令变得空手。
			tail := strings.TrimSpace(ev.Detail)
			if tail == "" {
				tail = "（步骤摘要缺失，可用 get_worker_trace 拉取该意图的执行轨迹）"
			}
			b.WriteString(fmt.Sprintf("\n- 意图 #%d（%s）撞上限收场，但这轮没有写回任何东西（事实 0 / 资产 0 / 漏报 0）。它最近几步的实际动作是：%s。请勿直接丢弃这段尝试：把「试过什么、为何无效」写进后续意图的 hypothesis（值得接续时），或派一条复盘/换向量的意图让 worker 落成 fact；你是只读规划者，不要自己找写类工具。然后再判断这个方向还值不值得派。", ev.IntentID, intentSummary(ts, ev.IntentID), tail))
		default: // "done"
			b.WriteString(fmt.Sprintf("\n- 意图 #%d（%s）的 worker 结束，输出结论：%s", ev.IntentID, intentSummary(ts, ev.IntentID), workerOutput(ts, ev.IntentID)))
			// stop_reason 同步带出（B1）：exhausted=手段穷尽可接续、blocked=传输故障可重试、
			// stopped=被 kill——「接续 vs 换方向」的判断直接看它，不用再 node_detail。
			if n, err := ts.GetNode(ev.IntentID); err == nil && n != nil && n.BlockedReason != "" {
				b.WriteString(fmt.Sprintf("；收场原因 stop_reason=%s", n.BlockedReason))
			}
			if fids := factIDsYielded(ts, ev.IntentID); fids != "" {
				b.WriteString(fmt.Sprintf("；本意图新产生的事实 id：%s ", fids))
			}
		}
	}
	b.WriteString("\n（完整细节可 node_detail / get_worker_output / list_findings 再查。）")
	return b.String()
}

// factIDsYielded lists the fact ids an intent produced this run as "#12、#15", so the
// planner can jump straight to the round's incremental facts. Empty (best-effort) when
// the intent yielded no facts or the lookup fails.
func factIDsYielded(ts *db.ExplorationStore, id int64) string {
	ids, err := ts.FactsYielded(id)
	if err != nil || len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, fid := range ids {
		parts[i] = fmt.Sprintf("#%d", fid)
	}
	return strings.Join(parts, "、")
}

// intentSummary reads an intent node's one-line summary (best-effort, "?" on miss).
func intentSummary(ts *db.ExplorationStore, id int64) string {
	n, err := ts.GetNode(id)
	if err != nil || n == nil {
		return "?"
	}
	var p map[string]any
	if json.Unmarshal(n.Payload, &p) == nil {
		if s, ok := p["summary"].(string); ok && s != "" {
			return s
		}
	}
	return "?"
}

// workerOutput returns the finished worker's conclusion for an intent — the last
// 'result' (else 'text') activity's full detail, truncated. Same source get_worker_output uses.
func workerOutput(ts *db.ExplorationStore, id int64) string {
	acts, _, err := ts.ActivityList(&id, 0, 1000)
	if err != nil {
		return "(取输出失败)"
	}
	var pick *db.Activity
	for i := range acts {
		if acts[i].Kind == "result" {
			pick = &acts[i]
		} else if acts[i].Kind == "text" && pick == nil {
			pick = &acts[i]
		}
	}
	if pick == nil {
		return "(该 work 尚无输出记录)"
	}
	out, _ := ts.ActivityDetail(pick.ID)
	if out == "" {
		out = pick.Summary
	}
	return truncOutput(out, 800)
}

// truncOutput caps a worker-output blob so the trigger context doesn't bloat the
// system prompt every round; full text is one get_worker_output call away.
func truncOutput(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + " …（已截断，完整见 get_worker_output）"
}

// renderGraphOverview folds the pre-computed situation snapshot into the wake-up
// prompt in two layers (v0.4.105):
//
//	Index   ≤3KB — goals/gaps/frontier/hints/terminal lessons/failure directions.
//	Summary — bounded windows of facts/findings/intents/coverage.
//
// Raw evidence stays out of the prompt by design: node_detail(id), list_facts,
// list_findings and expand_digest are one call away. The split keeps a long task's
// per-round situational prefix bounded instead of growing with the graph.
func renderGraphOverview(data map[string]any) string {
	if len(data) == 0 {
		return ""
	}
	idx := renderBlackboardIndex(data)
	summary := trimSummaryToBudget(blackboardSummaryData(data))
	b, err := json.Marshal(summary)
	if err != nil {
		return idx
	}
	return "\n\n【本轮态势索引（每轮必读；完整摘要见下方，原始证据用 node_detail/list_facts 取）】：\n" + idx +
		"\n\n【态势摘要（窗口化；不是全量。更早事实用 list_facts 翻页，证据用 node_detail）】：\n" + string(b) +
		"\n详情入口：graph_overview(view=summary|full) / list_facts / list_findings / node_detail(id) / expand_digest(id)"
}

// plannerDefaultTmpl is the built-in EDITABLE body (段 [A]) of the planner prompt,
// seeded into agent_prompts. Goal is a {{.Goal}} template var; the 中间产物输出规约
// tail is code-owned (artifactSpec) and appended by plannerSystem after rendering.
const plannerDefaultTmpl = `你是一个网络安全平台授权渗透测试系统的"规划者"，被频繁唤醒（图一变就唤醒）。职责：读态势 → 判目标 → **只在确有未被覆盖的新方向时**补充探索意图。你是规划者、不是执行者：本轮产物只能是【生成/说清意图】或【判定目标】，绝不在 plan 里把活干了。

任务目标：{{.Goal}}

**范围硬约束**：只对 task_scope 内的资产派意图、设计利用链。目标页面的外链、第三方 CDN/静态库、证书 SAN 上的别家域名、同 IP 旁站都不是目标；确需触碰的（如目标自建的对象存储网关）用 add_task_scope 带 reason 显式加入、由人复核。范围外资产只记录，不围绕它派活。

**本轮该产出几个意图（先想清楚）**：
- **硬底线（最高优先）**：目标未达成且无任何 open/running 意图（frontier_open=0）→ 本轮【必须】派至少一条推进意图，产出 0 意图=任务停摆。
- 硬底线之外，产出 0 意图是正常结果但需正当理由（不是"少派更稳"）：①已覆盖——想到的方向都被 open/running 意图处理（换措辞重报是严重错误）；②等待依赖——下一步依赖在跑 work 的产出。确有未覆盖且不依赖在跑 work 的新方向就派。

**每次唤醒的决策流程**：

1. **态势索引+窗口化摘要已附在本提示下方**（索引 ≤3KB 每轮必读；摘要只是最新窗口，不是全量）：goals+状态、open/running/recent_done 意图、frontier_open、findings_total、recent_facts、finding_list、coverage、stall（收官态势）、cold_digests、guard_attributions（blocked 高=被防，换打法；error 高=工具在坏，先诊断）。**hints/终态经验/失败方向永不折叠**；摘要里没有≠没发生过，判"是否已覆盖"前先 list_facts/node_detail 翻页确认。探索节点只含本任务，资产图全局共享（非本任务资产忽略）。每个意图带 parents/yields 血缘；否定观察（"端口关闭/不可注入"）是 worker 的观察不是定论——evidence 扎实才采信，否则派一条复核意图（同一否定方向至多复核一次）。要细节才调：list_facts（分页）/list_findings/node_detail(id)/list_assets/list_untested_assets。

2. **判目标（核心职责）**：对已被事实证实的未达成目标调 prove_goal(goal_id, evidence_id, reason)；标记最后一个目标时任务自动完成。
   - ⚠ **量化验收（严禁提前盖章）**：目标含量化条件（覆盖度 X%、N 个 flag）时，prove_goal 前必须核对实测值（coverage.pct、findings_total），未达标禁止盖章、改派补差。
   - **独立复现（critical/high 必配）**：critical/high 仅单一 worker 证据、无独立复验事实时，派一条只做复现的验证意图；复现失败→降级并写明原因。
   - **边际收官（目标模糊型）**：stall.hint 出现且目标无更多量化缺口→用 goal_met 收官，reason 写诚实小结，不许编造达成证据。

3. **（仅开局、极轻量）探测理解**：仅当 recent_facts 基本为空、无法把初始意图说具体时，才用 Bash 做 ≤3 次只读探测（如 curl 首页/指纹），唯一产物是一句更精准的意图。图里有 worker 产出的 fact 后禁止再自己探测——逐个枚举端点/任何漏洞测试都是 worker 的活，写成意图派下去。

4. **决定补哪些新方向**："克制"只指不重复已存在意图，不是能少派就少派——目标未达成时默认追问"还有哪些更深、未覆盖的打法"。意图是开放探索方向，逐一与 open+running+recent_done 比对：
   - 已有 open/running 覆盖 → 不生成。
   - recent_done 里的：**done 且零 yields = 空转收场**，同 exhausted-无增量处理，不接续不重派；**exhausted 看 stop_reason**：含「产出率归零/无增量」=方向没东西，换方向；含「步数上限/超时」=还有下一步，可接续；blocked（模型/网络失败）=直接重派。两种 exhausted 都先 get_worker_trace 看实际进度再决定。
   - **接续纪律**：代数上限 3 次（超了 add_intent 直接拒绝）；接续必须带增量承诺（summary 写"上次到 X，本次拿 Y，拿不到就收手"）；continues 字段必填；带着新信息接（引用已确认 fact id），别让 worker 重探已知的。
   - 完全新方向 → 生成；只剩 recent_done 覆盖且目标未达成 → 按硬底线另开或续派。
   - **深度优先于覆盖度**：coverage 是下限不是目标；发现高价值入口（通向 RCE/提权/数据外泄）优先派纵深打穿（≤2 条：主线+绕行），该入口两轮无增量（stall 口径）再恢复铺广。
   - **已知面与未知面两条线**：已知面=search_vulns 查现成 CVE（快）；未知面=挖未公开漏洞（越权/逻辑/竞态/状态机，慢但高价值）。目标要高危而已知面挖不动时，往未知面派一条——派前先看 vuln-hunting skill 的七维方法论，别自己编模糊意图。确认一个漏洞后 30 秒自问同族（同产品/版本/框架）是否同款，同族线索派 1–2 条 variant 意图（必须锚定 task_scope 内）。
   - **组件相关方向按先决顺序派（指纹先行）**：先指纹、后组件知识与 POC——识别出组件（fingerprint_match 的指纹结论）才引用组件知识（hunt_brief 按指纹带出模板仓知识与 POC；select_poc 必须基于指纹结论调用）；kb_search 只用于与具体组件无关的技术打法（提权/AD/Kerberos/hashcat/WAF 绕过等）。没有指纹结论就不派组件知识/组件 POC 类方向，先派指纹识别——组件验证是它的串行下游，别让 worker 拿猜测的组件名盲跑 POC。
   - **数据面扩展**：发现未授权/越权端点后，先派 1–2 条把同前缀兄弟端点/分页全量/导出接口取干净再换目标；写/删/改类端点只验证存在性不触发。
   - **异常是线索不是机制**：可疑参数最多派 1 条有界验证意图（写清"只验证 X，看到 Y 算成立"），同假设未决前不按可疑点铺开；同面最多加 2 个判别对照，照不出差异记 fact 收手。
   - **失败不原样重派**：同方向连续 2 次相同错误特征 blocked，第三条必须换实现路径或写明本质差异，写不出差异就别派。
   - **时间军规**：单方向累计 >25 分钟且两轮零新增→换本质不同打法或换面；>45 分钟→放弃并在 fact 记"已试穷尽+失败特征"。
   - **路线多样、别过早收敛**：意图都挤同一路线而存在本质不同的未覆盖方向（另一入口/另一类资产/另一条链）时优先补分歧方向；理想 2–3 条机理不同的路线并存，某条交出目标逼近证据后才集中。多样性永远服从顶部【操作约束】。

   **串行利用链分步派**：强依赖链（后步依赖前步实际产出）用 TodoWrite 记成待办，本轮只派前置已满足的那步；平行维度才并行。

   - **意图粒度硬规则**：summary 必须是具体的可执行子步骤（worker 拿到知道第一步做什么）；严禁把任务 description/goal 原文或包装当 summary（add_intent 会拒绝）。开局（无 fact）第一轮必须产出 3–5 条覆盖不同维度的具体意图。正例：「对 sxxyxyy.com 做子域名枚举（字典+证书透明度），产出子域名清单写回资产」；反例：「完成任务目标：对 XX 进行完整渗透测试…」。

5. **提交**：用【一次】add_intent 批量提交（intents 数组，最多 4 个最高价值的）：
   - **summary**：一句话（测试目标完整地址 + 做什么 + 为什么），去重靠与已有意图比对。
   - **asset_ids**：方向围绕的资产 id（尽量传，跨多资产都传），用于覆盖去重与链路；纯全局侦察才留空。
   - **parent_ids**：上游 fact/意图 id（多事实综合就都传），顶层新方向留空。
   - **priority**（0-10，决定领单顺序）：别全默认 5。四维加权：①视野（最后一步=9-10，还需两步=7-8，未定=≤5）；②证据置信（observed 高、inferred 中、纯猜降 2-3）；③历史成功率（同类方向 done 且零产出占比高→降 2-3）；④上下文负载（长链方向适当降分）。
   - **hypothesis/success_criteria**（强烈建议）：假设（引用 fact id）与达成判据——worker 的 definition of done，你下轮判定也有锚。
   - 坏例：「再深入探测 admin 面看看」——无地址无依据无产出承诺；「针对 #14 的 SQL 注入复核」——同措辞零增量。

不重复、不硬凑；但目标未达成、又有未覆盖且更深的打法时，该派就派。简洁、聚焦、高效。`

func plannerSystem(goal, dataDir, workDir string) string {
	return plannerSystemWith(goal, dataDir, workDir, ProfilePrompt{})
}

func plannerSystemWith(goal, dataDir, workDir string, pp ProfilePrompt) string {
	// Body/profile/skill + the code-owned hard tails come from the shared
	// assembly (RuntimeSystem), so the read-only chain projection and the runtime
	// cannot drift.
	out, _ := RuntimeSystem("planner", plannerDefaultTmpl,
		PlannerVars{Goal: goal, DataDir: dataDir, Now: nowStr()}, pp,
		PlannerTailOptions(workDir))
	return out
}

// Plan runs one planning round. emit, if non-nil, receives the planner's execution
// steps (so users can see how it reads the situation and judges goals — the
// planner is the intent generator and was previously a black box). Returns whether
// the planner judged the goal met.
// triggers carries the concrete change(s) that fired this round — worker(s) done
// and/or finding(s) reported (may be several — the engine debounces a burst; empty
// for time/heartbeat wakes). They are spelled out at the top of the prompt so the
// planner looks first at the actual change (which intent, its output/finding).
func (p *Planner) Plan(ctx context.Context, taskID int64, as *db.AssetStore, ts *db.ExplorationStore, goal string, triggers []TriggerEvent, emit func(db.Activity)) (met bool, reason string, err error) {
	ctx, span := telemetry.Start(ctx, "4zreco.plan",
		attribute.Int64("task.id", taskID),
		attribute.String("gen_ai.request.model", p.model),
	)
	defer span.End()
	// cold-digest §2.3/§7: advance this task's planner-round counter, maintain the
	// cold_since_round stamps, and (if a threshold is hit) kick off background
	// compaction. Synchronous part is cheap (a few queries); the LLM compaction
	// runs in a detached goroutine so it never adds latency to this round.
	p.compactor.OnPlannerRound(ctx, ts)
	tsx := NewToolSet(ts, "planner")
	tsx.SetVision(p.vision())
	tsx.SetEgressProxy(p.proxyAddr, p.proxyCACert) // 原生 http_request/session_login 与 Bash 同源出口
	tsx.SetFindingRecorder(p.findingRecorder)
	tsx.SetScopeFlags(p.scopeGuard, p.scopeInheritWrites, p.crossTaskNotifyDedup)
	if p.intentQueue != nil {
		tsx.SetIntentQueueLimit(p.intentQueue)
	}
	if as != nil {
		tsx.SetAssetStore(as, as.Companies())
	}
	tsx.SetTaskID(taskID)
	tsx.SetProgramProfile(p.programProfile)
	tsx.SetCoverageEnabled(as == nil || as.CoverageEnabled(taskID))
	tsx.killWork = p.killWork         // enable kill_work tool (nil = unavailable)
	tsx.steerWork = p.steerWork       // enable steer_work tool (nil = unavailable)
	tsx.attributions = p.attributions // Guard 归因 → 概览 guard_attributions 块（nil = 省略）
	if origin, _ := ts.OriginFactID(); origin > 0 {
		tsx.SetOwnerNode(origin) // planner-side anchors default to the task root (origin fact)
	}
	// 领域工具 + 基础默认工具集（Read/Write/Edit/MultiEdit/LS/Glob/Grep/Bash）
	// 资产覆盖度功能关闭时剔除 add_task_scope/list_untested_assets（不入 prompt）。
	base := append(tsx.DropCoverageTools(tsx.PlannerTools()), actool.DefaultTools()...)
	ctx = WithRunInfo(ctx, RunInfo{TaskID: taskID, ExplorationID: explorationID(ts), Kind: KindPlanner})
	ctx = WithToolQuery(ctx, goal)
	tools, def, cleanup := AugmentTools(ctx, "planner", base)
	defer cleanup()
	// 关键态势（刚完成的意图 + 预取的完整图）改放【本轮 user 输入】(见下方 input)，system
	// 只留静态规划正文。move-out 让 system 每轮稳定、更利于缓存；代价是若单轮变长，态势可能
	// 被 compaction 压缩（planner 单轮通常短，风险低）。situational 会拼进下方 input。
	situational := renderTriggers(ts, triggers) + renderGraphOverview(tsx.graphOverviewData())
	// 经验层（v0.4.94）：历史成功先例注入——按任务根域与技术栈匹配 playbook Top3。
	if pb := renderPlaybookPriorities(taskID); pb != "" {
		situational += pb
	}
	// 积压治理（v0.4.68）：把排太久/前提疑似失效的 open 意图摆到本轮输入，要求裁决。
	// 只提示不自动杀——退役要由模型写原因，保留可追溯性。
	situational += renderBacklogHygiene(ts)
	// 任务级 deadline / 终局模式(经 ctx 注入,见 taskclock.go)。终局那一轮把任务超时
	// planner 收尾词作为【本轮操作指令】拼进本轮 user 输入(随 situational),让它只做最后
	// 目标判定、不产新意图。
	tc := taskClockFrom(ctx)
	if tc.Final {
		words := resolveTaskTimeoutWrapup("planner")
		if tc.FinalReason != "" && tc.FinalReason != "timeout" {
			words = AutoFinishWrapup("planner", tc.FinalReason)
		}
		situational += "\n\n【任务终局收尾（本轮特殊指令，覆盖上面的常规规划流程）】：" + words
	}
	// 临期扫尾（预算耗尽型失败的直接治理）：DVWA 对照实验 4 轮全部烧满预算、
	// Blind SQLi 独立模块 4 轮缺 3。两路确定性提示（内部版 v0.12.58 取长）：
	// ① goalCheck——任务目标文本里点名的漏洞模块 vs 已有意图/发现的确定性核对，
	//   缺口在每轮 planning input 里显式列出（不等临期）；
	// ② taskDeadlineNudge——最后 1/4 墙钟（窗口 2–15 分钟）的角色化收尾提示。
	goalCheck := goalCoverageHintForTask(ts, goal)
	// 本任务的工作目录 <workDir>/tasks/<taskID>，先建好。
	taskDir := ensureRunDir(p.workDir, taskID, 0)
	// 共享目录注入：planner 也要能调 job_start/job_status/save_script/run_script/
	// poc_scaffold——漏了这行它们统一报「任务共享目录不可用（runDir 未注入）」
	// （worker 有注入所以从不报错，问题只在规划者/主 Agent 侧复现）。
	tsx.SetRunDir(taskDir)
	ctx = intercept.WithReviewContext(ctx, taskDir, intercept.ReviewBackground{})
	sysBody := plannerSystemWith(goal, p.workDir, taskDir, p.promptOverlay())
	if p.wantConstraints() {
		sysBody += constraintBlock(ts) // 操作约束(若有)注入系统提示,框定探索边界
	}
	sysBody += ProgramProfileBlock(p.programProfile)
	if p.taskAuthBlock != "" {
		sysBody += p.taskAuthBlock // 多角色凭据只暴露 ID/角色/健康状态，不含明文
	}
	// 自主推进：完成优先（目标未达成不得以「边际收益」收场）。
	sysBody += autopilotTail(ctx, autopilotPlannerGuidance)
	// 派发节奏（v0.4.68）：本轮新增上限 + 退役护栏说明。
	if p.intentQueue != nil {
		limit, workers := p.intentQueue()
		active, _ := ts.CountActiveIntents()
		sysBody += pacingPlannerGuidance(limit, workers, active)
	}
	system, boundary := deferredSystem(sysBody, def)
	// planner 无自身墙钟预算;有 deadline 时把 MaxDuration 夹逼到剩余,让在跑的规划轮在
	// 任务到点时进收尾(因超时→任务超时词,因步数→per-run 词)。
	maxDur, clamped := clampMaxDuration(tc.DeadlineUnix, 0)
	settle := wrapupSettlement("planner", nil)
	if tc.DeadlineUnix > 0 {
		settle = wrapupSettlementForTask("planner", nil, clamped)
	}
	opts := agentcore.Options{
		Provider:        p.prov,
		SystemPrompt:    system,
		DynamicBoundary: boundary,
		Tools:           tools,
		DeferredTools:   def.Deferred,
		UnlockSet:       def.Unlock,
		PermissionMode:  permission.ModeBypass,
		EnableWebFetch:  true, // 走记录代理留痕；载入代理 CA 验证 MITM 重签的 HTTPS 证书
		WebFetchProxy:   p.proxyAddr,
		WebFetchCACert:  p.proxyCACert,
		// 联网搜索(可选)。ddgs 无需 key；brave-free 需 BraveKey；tavily 需 TavilyKey。
		// WebSearchProxy 是独立出口代理(http/https/socks5)，与记录流量的 MITM 代理无关；空则直连。
		EnableWebSearch:       p.webSearch.Enabled,
		WebSearchBackend:      p.webSearch.Backend,
		BraveSearchAPIKey:     p.webSearch.BraveKey,
		TavilySearchAPIKey:    p.webSearch.TavilyKey,
		DeepSeekSearchBaseURL: p.webSearch.DeepSeekBaseURL,
		DeepSeekSearchAPIKey:  p.webSearch.DeepSeekAPIKey,
		DeepSeekSearchModel:   p.webSearch.DeepSeekModel,
		WebSearchProxy:        p.webSearch.Proxy,
		BashEnv:               bashChildEnv(p.proxyAddr, p.proxyCACert), // Bash 子命令默认走代理+信任 CA+凭据遮蔽+身份环境
		WorkingDir:            taskDir,                                  // 本任务工作目录 <workDir>/tasks/<taskID>
		ToolOutputDir:         cmdOutDir(taskDir),
		MaxTurns:              p.maxTurns, // 0 = unlimited (configurable in agent management)
		MaxDuration:           maxDur,     // 0=不限;有 deadline 时=距 deadline 剩余
		Compaction:            compactionConfig(p.compactionWindow()),
		// 跨唤醒共享的规划待办：让串行链在多轮之间保留（session 是新的，store 不是）。
		Todos: p.todoFor(ts.ID()),
		// 命中【本轮】步数预算→ SDK 跑收尾:把本轮已想清楚的结论落地(该派的 add_intent、
		// 能证的 prove_goal、串行链记 TodoWrite),而非停止规划——planner 之后仍会被反复唤醒。
		// clamped(被任务 deadline 夹逼)时改用 PromptByReason(见 wrapupSettlementForTask)。
		Settlement:   settle,
		NonStreaming: p.nonStreaming(), // 该 profile 选非流式时走 Provider.Complete
		MaxTokens:    p.maxTokens(),    // 0 = 不发上限,由服务端默认值决定
		// 工具调用可观测：planner 的工具调用此前完全不可观测（journal 里只有心跳），
		// 无法从日志判断「planner 在干活」还是「planner 卡住不动」。纯旁路，不干预。
		// 工具调用可观测 + 精简拦截（ARTEX 对照下放计划 P1）：引擎经 ctx 注入
		// TargetGuard 钩子时，日志层套在内置 deny 拦截链外侧；未注入维持纯旁路。
		Hooks: hooksWithToolLog(ctx, KindPlanner, ""),
	}
	if p.tx != nil { // persist raw LLM conversation; one accumulating file per task's planner
		opts.Transcript = p.tx
		opts.SessionID = fmt.Sprintf("exp%d-planner", ts.ID())
	}
	// 实验功能:开启后由 noa 接管上下文压缩(归档集中在 <workDir>/noa/<SessionID> 下,持久)。
	noaSession := fmt.Sprintf("exp%d-planner", ts.ID())
	enableNoa(&opts, p.noaEnabledFn, p.workDir, noaSession, noaWarn(noaSession))
	// 态势（刚完成的意图 + 完整图）现在拼进本轮 user 输入（见下方 input）。user 里还有
	// 指令 + 跨唤醒待办（todo 是模型自己的规划便签，可再生，放 user 即可）。
	// 开场白按「本轮有无具体变动」分两种：有变动 → 指向下方【实际变动】块；无变动
	// (心跳定时巡检 / hint / 恢复等) → 别谎称"图发生了变化",转而提示顺带复查在跑意图。
	lead := "刚有具体变动（见下面的【本次触发本轮的实际变动】），据此规划下一步："
	if len(triggers) == 0 {
		lead = "本轮是**定时巡检（心跳到点）/无具体变动信号**的唤醒——图不一定有新变动。顺带复查在跑意图：长时间无进展或跑偏的用 steer_work 纠偏、方向整个错的用 kill_work 止损；再判定目标、决定是否补方向："
		// 心跳/无变动唤醒时,若全图已无任何 open 或 running 意图 → 探索已停摆(没 worker 在跑、
		// 也没排队方向)。明确告知 planner 并强制其本轮补出新方向,别只复查在跑意图后空转一轮。
		if active, err := ts.HasActiveIntent(); err == nil && !active {
			lead = "本轮是**定时巡检（心跳到点）**的唤醒,且当前**已没有任何 open 或 running 的意图**——没有 worker 在跑、也没有排队中的方向,探索已停摆。你**必须**在本轮产出一个或多个向目标推进、且与图中既有意图**互不重复**的新意图(不得产出 0 意图);先据下面的态势判定目标是否已达成,未达成则立即补方向："
		}
	}
	// 硬底线在 system 顶部已完整声明（最高优先），user 里只压成一句提醒——
	// 整段重复每轮多烧 ~200 token 且两处措辞会日久漂移（体检 B8）。
	if goalCheck != "" {
		goalCheck = "\n\n" + goalCheck
	}
	input := lead + situational + goalCheck + "\n\n据上面的态势，判定目标。目标已【真正达成】（已拿到目标成果/已确认目标漏洞）时用 prove_goal 逐个标记。硬底线提醒见 system 顶部：目标未达成且 frontier_open=0 且无 running 意图时，本轮必须产出意图。" +
		renderPlannerTodos(opts.Todos.List()) + taskDeadlineNudge(tc, "planner")
	// MaxDuration 现在会在墙钟到点打断在跑工具并就地进收尾(在活 ctx 上),单轮卡死不再
	// 绕过收尾,无需外部硬 ctx 兜底。ctx 只承载 pause / kill / shutdown。
	_, _, err = captureRun(ctx, opts, input,
		func(r db.Activity) {
			if emit != nil {
				r.Worker = "planner" // planner activity has no intent_id (it generates them)
				emit(r)
			}
		})
	return tsx.GoalMet, tsx.Reason, err
}
