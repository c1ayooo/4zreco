package agent

import (
	"context"

	"github.com/Autumn-27/norma/harness"
)

type hookRunnerKey struct{}

// WithHookRunner 把一段 PreToolUse 钩子链放进 ctx，供 planner / 主 Agent 装配
// agentcore.Options 时读取（ARTEX 对照下放计划 P1）。走 ctx 而不是给 Plan/Chat
// 加参数：不改动导出签名，旧调用方（含测试）零感知。worker 仍走显式参数。
func WithHookRunner(ctx context.Context, hooks harness.HookRunner) context.Context {
	if hooks == nil {
		return ctx
	}
	return context.WithValue(ctx, hookRunnerKey{}, hooks)
}

// HookRunnerFromContext 返回 WithHookRunner 注入的钩子链；没有则返回 nil。
func HookRunnerFromContext(ctx context.Context) harness.HookRunner {
	if v, ok := ctx.Value(hookRunnerKey{}).(harness.HookRunner); ok {
		return v
	}
	return nil
}
