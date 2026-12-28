package agent

import (
	"context"
	"fmt"
	"math"
	"time"
)

// TaskClock carries a task's absolute deadline into a worker/planner run so the run
// can clamp its own wall-clock budget to the task's remaining time and pick the
// right wrap-up words (per-run vs task-timeout). Attached to the run ctx by the
// engine. Zero value = no task-level timeout (behaves exactly as before).
type TaskClock struct {
	DeadlineUnix int64  // absolute deadline (unix seconds); 0 = no task timeout
	Final        bool   // coordinator-driven FINAL planner round (task ending now)
	FinalReason  string // "timeout" | "auto_idle" | "auto_coverage" | "auto_rounds"
	// TotalSeconds is the task's configured wall-clock budget (tasks.timeout_seconds).
	// Used to size the last-quarter nudge window (2–15 min); 0 = unknown → no nudge.
	TotalSeconds int
}

type taskClockKey struct{}

// WithTaskClock attaches a TaskClock to ctx for the run.
func WithTaskClock(ctx context.Context, tc TaskClock) context.Context {
	return context.WithValue(ctx, taskClockKey{}, tc)
}

// taskClockFrom reads the TaskClock (zero value if none attached).
func taskClockFrom(ctx context.Context) TaskClock {
	if v, ok := ctx.Value(taskClockKey{}).(TaskClock); ok {
		return v
	}
	return TaskClock{}
}

// clampMaxDuration folds a task deadline into a run's own wall-clock budget.
//   - ownBudget = the agent's own run_seconds (0 = unlimited).
//   - Returns eff = the MaxDuration to use (floored at 1s so we never pass ≤0, which
//     harness reads as "unlimited"), and clamped = whether the TASK deadline is the
//     binding constraint (remaining ≤ ownBudget, or ownBudget unlimited). When there
//     is no deadline, returns (ownBudget, false) unchanged.
func clampMaxDuration(deadlineUnix int64, ownBudget time.Duration) (eff time.Duration, clamped bool) {
	if deadlineUnix <= 0 {
		return ownBudget, false
	}
	remaining := time.Until(time.Unix(deadlineUnix, 0))
	if remaining < time.Second {
		remaining = time.Second // max(1, …): never pass ≤0 (harness treats 0 as unlimited)
	}
	// clamped when the task deadline binds this run's time: remaining ≤ own budget,
	// or the agent has no own time budget (then remaining always binds).
	clamped = ownBudget <= 0 || remaining <= ownBudget
	eff = remaining
	if ownBudget > 0 && ownBudget < remaining {
		eff = ownBudget
	}
	return eff, clamped
}

// ---------- 预算临期提示（内部版 v0.12.58 取长：last-quarter 确定性 nudge） ----------
//
// 任务进入最后 1/4 墙钟（窗口夹逼 2–15 分钟）时，给 planner/worker 注入角色化
// 收尾提示。与 planner.go 的「临期扫尾」互补：last-quarter 介入更早、覆盖 worker
// 侧；DVWA 实验里「跑满预算仍漏已知模块」的失败模式直接对应这条确定性提示。

// taskDeadlineNudge reads the nudge at time.Now(). Returns "" when the deadline
// is absent, TotalSeconds is unknown (unit tests/old callers), or remaining time
// is still outside the last-quarter window.
func taskDeadlineNudge(tc TaskClock, role string) string {
	return taskDeadlineNudgeAt(tc, role, time.Now())
}

func taskDeadlineNudgeAt(tc TaskClock, role string, now time.Time) string {
	if tc.DeadlineUnix <= 0 || tc.TotalSeconds <= 0 {
		return ""
	}
	remaining := time.Until(time.Unix(tc.DeadlineUnix, 0))
	if !now.IsZero() {
		remaining = time.Unix(tc.DeadlineUnix, 0).Sub(now)
	}
	if remaining <= 0 {
		return ""
	}
	total := time.Duration(tc.TotalSeconds) * time.Second
	window := total / 4
	if window < 2*time.Minute {
		window = 2 * time.Minute
	}
	if window > 15*time.Minute {
		window = 15 * time.Minute
	}
	if remaining > window {
		return ""
	}
	mins := int(math.Ceil(remaining.Minutes()))
	if mins < 1 {
		mins = 1
	}
	switch role {
	case "planner":
		return fmt.Sprintf("\n\n【预算临期提示（系统，剩余约 %d 分钟，已进入任务最后 1/4）】不要再开新的长链/大字典/全量慢扫。本轮对照任务目标与覆盖矩阵，逐条列出尚未覆盖的模块/漏洞类（如盲注、弱会话/会话重放、CSRF、SSRF、上传、权限矩阵等），每个未覆盖模块派 1 条快速验证意图（写清 endpoint、最小 payload、成功判据）；已有 finding 缺证据/报告的补一条最小补证意图。若所有目标都已覆盖，则优先 prove_goal。", mins)
	case "worker":
		return fmt.Sprintf("\n\n【预算临期提示（系统，剩余约 %d 分钟）】优先把当前意图的最小可验证证明做完并写回；不要再开新的长扫描。若任务目标里尚有本意图能快速验证的未覆盖模块（如盲注、弱会话、CSRF、越权矩阵等），先做最小验证并 report_finding；证据不足就准确记录 fact 与阻塞原因。", mins)
	default:
		return fmt.Sprintf("\n\n【预算临期提示（系统，剩余约 %d 分钟）】优先完成并写回已验证结果，不要开新长任务。", mins)
	}
}
