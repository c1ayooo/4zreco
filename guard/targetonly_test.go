package guard

import (
	"context"
	"testing"

	"github.com/Autumn-27/norma/hook"
	"github.com/c1ayooo/4zreco/db"
	"github.com/c1ayooo/4zreco/intercept"
)

// targetOnlyRules 一条内置 deny、一条用户自定义 deny——精简 guard 只应执行前者
// （ARTEX 对照下放计划 P1）。
func targetOnlyRules() []db.InterceptRule {
	return []db.InterceptRule{
		{ID: 1, Name: "[内置] 递归强制删除 rm -rf", Enabled: true, Priority: 100,
			MatchTarget: "tool_input", MatchType: "regex", Pattern: `rm\s+-[a-z]*r[a-z]*f`,
			Action: "deny", Message: "禁止递归强制删除"},
		{ID: 2, Name: "自定义规则·用户命令", Enabled: true, Priority: 90,
			MatchTarget: "tool_input", MatchType: "regex", Pattern: `user-blocked-cmd`,
			Action: "deny", Message: "用户自定义拦截"},
	}
}

func TestTargetOnlyBlocksBuiltinDenyIgnoresUserRules(t *testing.T) {
	ic := intercept.New(nil)
	ic.SetRulesInMemory(targetOnlyRules())
	g := NewTargetOnly(ic)
	ctx := context.Background()

	res := g.preToolUse(ctx, hook.Event{ToolName: "Bash", Input: []byte(`{"command":"rm -rf /tmp/x"}`)})
	if res.Decision != "block" {
		t.Fatalf("内置 deny 应拦截 planner/主 Agent 的 rm -rf，got %q", res.Decision)
	}
	res = g.preToolUse(ctx, hook.Event{ToolName: "Bash", Input: []byte(`{"command":"user-blocked-cmd"}`)})
	if res.Decision == "block" {
		t.Fatalf("用户自定义规则不应作用于 target-only guard")
	}
}

func TestFullGuardStillAppliesUserRules(t *testing.T) {
	ic := intercept.New(nil)
	ic.SetRulesInMemory(targetOnlyRules())
	g := NewWithInterceptor(ic)
	ctx := context.Background()

	for _, cmd := range []string{`{"command":"rm -rf /tmp/x"}`, `{"command":"user-blocked-cmd"}`} {
		res := g.preToolUse(ctx, hook.Event{ToolName: "Bash", Input: []byte(cmd)})
		if res.Decision != "block" {
			t.Fatalf("完整 guard 应拦截 %q，got %q", cmd, res.Decision)
		}
	}
}
