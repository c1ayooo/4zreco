package agent

import (
	"strings"

	"github.com/c1ayooo/4zreco/db"
)

// goalModule describes one vuln class explicitly named in a task goal, with the
// keywords that signal both "the goal asks for it" and "some intent/finding
// already covers it". The task goal is the operator's acceptance list; planner
// rounds must not silently slim it down to the classes the model happens to
// remember. This is a deterministic check over the goal text + graph payloads.
type goalModule struct {
	Label   string
	Aliases []string
}

var goalModules = []goalModule{
	{Label: "盲注/Booleans/时间盲注", Aliases: []string{"盲注", "blind sqli", "blind sql", "boolean-based", "boolean blind", "time-based", "time blind", "时间盲注", "布尔盲注", "sleep("}},
	{Label: "SQL 注入", Aliases: []string{"sql注入", "sql 注入", "sqli", "sql-injection", "union select", "union注入"}},
	{Label: "文件包含/LFI", Aliases: []string{"文件包含", "lfi", "local file inclusion", "远程文件包含", "rfi", "任意文件读取", "任意文件读", "路径穿越", "directory traversal", "path traversal"}},
	{Label: "文件上传", Aliases: []string{"文件上传", "upload", "uploads", "上传漏洞", "上传绕过"}},
	{Label: "XSS", Aliases: []string{"xss", "跨站脚本", "跨站脚本攻击", "反射型", "存储型", "stored xss", "reflected xss"}},
	{Label: "命令注入/RCE", Aliases: []string{"命令注入", "命令执行", "rce", "代码执行", "os命令", "command injection", "远程代码执行"}},
	{Label: "CSRF", Aliases: []string{"csrf", "跨站请求伪造", "xsrf", "anti-csrf"}},
	{Label: "弱会话 ID/会话安全", Aliases: []string{"弱会话", "会话 id", "会话id", "session id", "session_id", "会话固定", "session fixation", "会话令牌", "session cookie", "weak session", "predictable session", "session prediction"}},
	{Label: "CSP 绕过", Aliases: []string{"csp", "content-security-policy", "内容安全策略", "csp 绕过", "csp绕过"}},
	{Label: "SSRF", Aliases: []string{"ssrf", "服务端请求伪造", "server-side request forgery"}},
	{Label: "越权/IDOR", Aliases: []string{"越权", "idor", "未授权访问", "未授权", "权限绕过", "权限提升", "privilege escalation"}},
	{Label: "弱口令/认证口令", Aliases: []string{"弱口令", "默认口令", "弱密码", "口令爆破", "password spraying", "默认密码"}},
	{Label: "敏感信息泄露", Aliases: []string{"信息泄露", "敏感信息", "源码泄露", "源码泄露", "备份文件", "git 泄露", "git泄露", ".env"}},
}

func isASCIIWord(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' {
			continue
		}
		return false
	}
	return true
}

// aliasMatch avoids false positives from short ASCII keywords embedded inside
// unrelated words (rce in "resource"/"source", lfi in ...). ASCII-word aliases
// require non-alphanumeric boundaries; CJK/punctuation aliases use substring.
func aliasMatch(lowText, alias string) bool {
	a := strings.ToLower(strings.TrimSpace(alias))
	if a == "" {
		return false
	}
	if !isASCIIWord(a) {
		return strings.Contains(lowText, a)
	}
	isAlnum := func(c byte) bool {
		return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
	}
	for from := 0; ; {
		i := strings.Index(lowText[from:], a)
		if i < 0 {
			return false
		}
		i += from
		var prev, next byte
		if i > 0 {
			prev = lowText[i-1]
		}
		if j := i + len(a); j < len(lowText) {
			next = lowText[j]
		}
		// Only ASCII letters/digits count as word chars; Chinese UTF-8 bytes and
		// punctuation are boundaries ("是rce漏洞" must match, "resource" must not).
		if !isAlnum(prev) && !isAlnum(next) {
			return true
		}
		from = i + 1
	}
}
func containsAnyFold(text string, aliases []string) bool {
	for _, a := range aliases {
		if aliasMatch(text, a) {
			return true
		}
	}
	return false
}

// GoalModuleCoverage reports which modules the goal explicitly mentions and
// which of them are not referenced by any covered text (intent or finding).
func GoalModuleCoverage(goal string, covered []string) (mentioned, missing []string) {
	lowGoal := strings.ToLower(goal)
	if strings.TrimSpace(lowGoal) == "" {
		return nil, nil
	}
	lowCovered := strings.ToLower(strings.Join(covered, "\n"))
	for _, m := range goalModules {
		if !containsAnyFold(lowGoal, m.Aliases) {
			continue
		}
		mentioned = append(mentioned, m.Label)
		if !containsAnyFold(lowCovered, m.Aliases) {
			missing = append(missing, m.Label)
		}
	}
	return mentioned, missing
}

// GoalCoverageHint builds the planner-facing reminder for goal modules that no
// intent or finding has touched yet. Empty when the goal names no known module
// or all are already covered.
func GoalCoverageHint(goal string, covered []string) string {
	mentioned, missing := GoalModuleCoverage(goal, covered)
	if len(missing) == 0 {
		return ""
	}
	return "【任务目标模块覆盖核对（系统按目标文本自动提取，勿忽略）】目标提到的模块：" +
		strings.Join(mentioned, "、") + "。当前尚无意向/发现覆盖：" + strings.Join(missing, "、") +
		"。请本轮优先为其中 1–2 项派可执行的最小验证意图（写清目标 endpoint、最小 payload/命令、成功/失败判据），并覆盖未补齐前不要先做深度复核/串行 verify_finding；若确认某类客观不适用，派一条极小确认意图或让 worker 写 fact 说明依据，不要静默跳过。"
}

// goalCoverageHintForTask gathers intent + finding payloads and returns the hint.
func goalCoverageHintForTask(ts *db.ExplorationStore, goal string) string {
	if ts == nil || strings.TrimSpace(goal) == "" {
		return ""
	}
	var covered []string
	if intents, err := ts.ListByKind(db.KindIntent, 500); err == nil {
		for _, n := range intents {
			covered = append(covered, string(n.Payload))
		}
	}
	if findings, err := ts.ListByKind(db.KindFinding, 500); err == nil {
		for _, n := range findings {
			covered = append(covered, string(n.Payload))
		}
	}
	return GoalCoverageHint(goal, covered)
}
