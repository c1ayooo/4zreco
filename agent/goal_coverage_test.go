package agent

import "testing"

func TestGoalCoverageHintFindsMissingModules(t *testing.T) {
	goal := "对 http://example.test 做授权渗透测试，目标：找出 SQL注入/盲注、文件包含、文件上传、XSS、命令注入、CSRF、弱会话 ID、CSP 绕过，每个漏洞给出可复现利用证据。"
	covered := []string{
		`{"summary":"对登录接口做 SQL 注入测试（sqlmap 布尔盲测）","dimension":"injection"}`,
		`{"summary":"测试上传入口绕过","dimension":"upload"}`,
	}
	_, missing := GoalModuleCoverage(goal, covered)
	joined := ""
	for _, m := range missing {
		joined += m + "|"
	}
	for _, want := range []string{"文件包含/LFI", "XSS", "命令注入/RCE", "CSRF", "弱会话 ID", "CSP 绕过"} {
		if !containsSub(joined, want) {
			t.Fatalf("missing list %q should include %s", joined, want)
		}
	}
	hint := GoalCoverageHint(goal, covered)
	if hint == "" || !containsSub(hint, "尚无意向/发现覆盖") || !containsSub(hint, "1–2 项") {
		t.Fatalf("hint missing: %q", hint)
	}
}

func TestGoalCoverageHintEmptyWhenCoveredOrUnrelatedGoal(t *testing.T) {
	if got := GoalCoverageHint("把站点所有可访问页面列出来", nil); got != "" {
		t.Fatalf("unrelated goal should not trigger module hint: %q", got)
	}
	goal := "找 SQL注入 和 XSS"
	covered := []string{`{"summary":"SQLi 与反射型 XSS 已验证"}`, `{"finding":"blind sqli time-based"}`}
	if got := GoalCoverageHint(goal, covered); got != "" {
		t.Fatalf("covered goal should not hint: %q", got)
	}
}

func containsSub(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestGoalCoverageASCIIBoundariesAvoidSubstringNoise(t *testing.T) {
	goal := "找命令执行 RCE 和 CSP 绕过"
	// "resource/source" must NOT count as RCE coverage.
	covered := []string{`{"summary":"enumerate resource and source maps"}`}
	_, missing := GoalModuleCoverage(goal, covered)
	if len(missing) != 2 {
		t.Fatalf("false coverage from substrings: missing=%v", missing)
	}
	covered = append(covered, `{"summary":"确认 RCE：id 回显 uid=0"}`, `{"summary":"CSP 绕过：内联脚本执行"}`)
	if _, missing = GoalModuleCoverage(goal, covered); len(missing) != 0 {
		t.Fatalf("covered modules still missing: %v", missing)
	}
}
