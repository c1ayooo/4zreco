package intercept

import (
	"testing"

	"github.com/c1ayooo/4zreco/db"
)

func matchBuiltinRules() []db.InterceptRule {
	return []db.InterceptRule{
		{ID: 1, Name: "[内置] 递归强制删除 rm -rf", Enabled: true, Priority: 100,
			MatchTarget: "tool_input", MatchType: "regex", Pattern: `rm\s+-[a-z]*r[a-z]*f`,
			Action: "deny", Message: "禁止递归强制删除"},
		{ID: 2, Name: "自定义规则·研判", Enabled: true, Priority: 90,
			MatchTarget: "tool_input", MatchType: "string", Pattern: `user-blocked-cmd`,
			Action: "deny", Message: "用户自定义拦截"},
		// 内置但非 deny（judge/ask 类）：不进 MatchBuiltin 的判定子集。
		{ID: 3, Name: "[内置] 启停回连接收器", Enabled: true, Priority: 80,
			MatchTarget: "tool_name", MatchType: "string", Pattern: "listener_start",
			Action: "ask", Message: "转人工"},
	}
}

func TestMatchBuiltinOnlyDenyBuiltinSubset(t *testing.T) {
	i := New(nil)
	i.SetRulesInMemory(matchBuiltinRules())

	dec, ok := i.MatchBuiltin("Bash", []byte(`{"command":"rm -rf /x"}`))
	if !ok || dec.Action != "deny" || dec.RuleID != 1 {
		t.Fatalf("内置 deny 应命中，got ok=%v dec=%+v", ok, dec)
	}

	// 用户规则与内置 ask 规则都不在子集内。
	if _, ok := i.MatchBuiltin("Bash", []byte(`user-blocked-cmd`)); ok {
		t.Fatalf("用户自定义规则不应被 MatchBuiltin 命中")
	}
	if _, ok := i.MatchBuiltin("listener_start", []byte(`{}`)); ok {
		t.Fatalf("内置 ask 规则不应被 MatchBuiltin 命中")
	}
}
