package guard

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/c1ayooo/4zreco/honeyguard"
)

// fakeLookup 把固定快照包成 lookup 函数。
func fakeLookup(m map[string]honeyguard.TargetAssessment) func() (map[string]honeyguard.TargetAssessment, error) {
	return func() (map[string]honeyguard.TargetAssessment, error) { return m, nil }
}

// countingLookup 包一层命中计数，用来断言「没抽到目标不查」「缓存复用」「失败不缓存」。
func countingLookup(calls *int, m map[string]honeyguard.TargetAssessment) func() (map[string]honeyguard.TargetAssessment, error) {
	return func() (map[string]honeyguard.TargetAssessment, error) {
		*calls++
		return m, nil
	}
}

// highTargetAssessment 用真实评估管线产出 high/pause 结论（Cowrie 产品指纹，
// 权重 0.8 → score 0.8 → high → pause），不手搓结构体避免与 finalize 漂移。
func highTargetAssessment(t *testing.T) honeyguard.TargetAssessment {
	t.Helper()
	a := honeyguard.AssessTarget(honeyguard.TargetObservation{Technologies: []string{"Cowrie"}})
	if a.RiskLevel != "high" || a.Recommended != "pause" {
		t.Fatalf("Cowrie 指纹应得 high/pause，got %s/%s", a.RiskLevel, a.Recommended)
	}
	return a
}

// mediumTargetAssessment 备份诱饵路径（权重 0.4 → medium → audit）。
func mediumTargetAssessment(t *testing.T) honeyguard.TargetAssessment {
	t.Helper()
	a := honeyguard.AssessTarget(honeyguard.TargetObservation{Paths: []string{"/backup/site.tar.gz"}})
	if a.RiskLevel != "medium" || a.Recommended != "audit" {
		t.Fatalf("备份路径应得 medium/audit，got %s/%s", a.RiskLevel, a.Recommended)
	}
	return a
}

func targetInput(t *testing.T, kv map[string]string) []byte {
	t.Helper()
	b, err := json.Marshal(kv)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// high 命中（默认 ask 策略）无 interceptor 时必须直接拦截，消息带平台管控前缀
// （避免模型误当目标 WAF 去绕）并附评估 Reason。
func TestTargetRiskHighBlockedWithoutInterceptor(t *testing.T) {
	g := New()
	a := highTargetAssessment(t)
	g.SetTargetRiskLookup(fakeLookup(map[string]honeyguard.TargetAssessment{"honey.internal": a}))

	blocked, msg, _ := g.Hooks().PreToolUse(context.Background(), "Bash",
		targetInput(t, map[string]string{"command": `curl -s https://honey.internal/admin`}))
	if !blocked {
		t.Fatalf("high 疑似蜜罐目标默认应拦截，got msg=%q", msg)
	}
	if !strings.Contains(msg, "【4ZRECO 平台管控·非目标防御】") {
		t.Fatalf("拦截消息必须带平台管控前缀：%q", msg)
	}
	if !strings.Contains(msg, "possible honeypot") {
		t.Fatalf("拦截消息必须附评估 Reason：%q", msg)
	}
	if a := g.Audit(); len(a) == 0 || a[len(a)-1].Action != "block" {
		t.Fatalf("拦截必须记审计 block：%+v", a)
	}

	// url 字段面（http_request）同样命中同一目标表。
	blocked, msg, _ = g.Hooks().PreToolUse(context.Background(), "http_request",
		targetInput(t, map[string]string{"url": "https://honey.internal/login"}))
	if !blocked {
		t.Fatalf("url 字段命中的目标也应拦截，got msg=%q", msg)
	}
}

// TargetMode=audit：命中只记审计放行，不拦截。
func TestTargetRiskAuditModeAllowsAndRecords(t *testing.T) {
	g := New()
	g.SetHoneypotPolicy(honeyguard.Policy{Enabled: true, Mode: honeyguard.ActionAudit,
		QuarantineMode: honeyguard.ActionBlock, TargetMode: honeyguard.ActionAudit})
	a := highTargetAssessment(t)
	g.SetTargetRiskLookup(fakeLookup(map[string]honeyguard.TargetAssessment{"honey.internal": a}))

	if blocked, msg := preBash(t, g, `curl -s https://honey.internal/admin`); blocked {
		t.Fatalf("TargetMode=audit 应放行：%q", msg)
	}
	found := false
	for _, e := range g.Audit() {
		if e.Action == "allow" && strings.Contains(e.Reason, "honeypot-target-audit") &&
			strings.Contains(e.Reason, "honeypot_product") {
			found = true
		}
	}
	if !found {
		t.Fatalf("audit 放行必须记审计且附信号 ID：%+v", g.Audit())
	}
}

// TargetMode=ask 显式声明时（默认即 ask）无 interceptor 按拒绝收口。
func TestTargetRiskAskModeWithoutInterceptorBlocks(t *testing.T) {
	g := New()
	g.SetHoneypotPolicy(honeyguard.Policy{Enabled: true, Mode: honeyguard.ActionAudit,
		QuarantineMode: honeyguard.ActionBlock, TargetMode: honeyguard.ActionAsk})
	a := highTargetAssessment(t)
	g.SetTargetRiskLookup(fakeLookup(map[string]honeyguard.TargetAssessment{"honey.internal": a}))

	if blocked, _ := preBash(t, g, `nmap -sV honey.internal`); !blocked {
		t.Fatal("TargetMode=ask 无 interceptor 必须直接拦截")
	}
}

// 查询失败 fail-closed：默认 ask 模式下拦截，reason 写明查询失败；失败结果
// 不入缓存（两次调用各查一次）。
func TestTargetRiskLookupFailureFailClosed(t *testing.T) {
	g := New()
	calls := 0
	g.SetTargetRiskLookup(func() (map[string]honeyguard.TargetAssessment, error) {
		calls++
		return nil, errors.New("db down")
	})
	for i := 0; i < 2; i++ {
		blocked, msg, _ := g.Hooks().PreToolUse(context.Background(), "Bash",
			targetInput(t, map[string]string{"command": `curl -s https://honey.internal/admin`}))
		if !blocked {
			t.Fatalf("查询失败必须 fail-closed 拦截（第 %d 次）：%q", i+1, msg)
		}
		if !strings.Contains(msg, "蜜罐评估查询失败") {
			t.Fatalf("拦截消息必须写明查询失败：%q", msg)
		}
	}
	if calls != 2 {
		t.Fatalf("失败结果不得入缓存（每次调用重查），calls=%d", calls)
	}
}

// targetOnly guard 完全不跑第三段：lookup 注入了 high 结论也不得拦截，
// 且 lookup 一次都不该被咨询。
func TestTargetOnlyGuardSkipsTargetRisk(t *testing.T) {
	g := NewTargetOnly(nil)
	a := highTargetAssessment(t)
	calls := 0
	g.SetTargetRiskLookup(countingLookup(&calls, map[string]honeyguard.TargetAssessment{"honey.internal": a}))

	if blocked, msg := preBash(t, g, `curl -s https://honey.internal/admin`); blocked {
		t.Fatalf("targetOnly guard 不得跑目标联动：%q", msg)
	}
	if calls != 0 {
		t.Fatalf("targetOnly guard 不应咨询 lookup，calls=%d", calls)
	}
}

// 无目标面（无 url 字段、命令无域名/IP）不触发：lookup 一次都不查，放行。
func TestTargetRiskNoSurfaceNoLookup(t *testing.T) {
	g := New()
	a := highTargetAssessment(t)
	calls := 0
	g.SetTargetRiskLookup(countingLookup(&calls, map[string]honeyguard.TargetAssessment{"honey.internal": a}))

	if blocked, msg := preBash(t, g, `ls -la /tmp`); blocked {
		t.Fatalf("无目标不得拦截：%q", msg)
	}
	if calls != 0 {
		t.Fatalf("无目标不应查询 lookup，calls=%d", calls)
	}

	// 有目标但未命中评估表：查一次，放行。
	if blocked, msg := preBash(t, g, `curl -s https://clean.example/`); blocked {
		t.Fatalf("未命中评估表的目标应放行：%q", msg)
	}
	if calls != 1 {
		t.Fatalf("有目标应恰好查询一次，calls=%d", calls)
	}
}

// medium 命中（recommended=audit）在默认 ask 策略下也只审计放行：
// 本仓库决定 medium 只审计不做 restrict，处置走 recommended 而非风险级别。
func TestTargetRiskMediumAuditOnly(t *testing.T) {
	g := New()
	a := mediumTargetAssessment(t)
	g.SetTargetRiskLookup(fakeLookup(map[string]honeyguard.TargetAssessment{"demo.internal": a}))

	if blocked, msg := preBash(t, g, `curl -s https://demo.internal/backups/site.tar.gz -o /tmp/x`); blocked {
		t.Fatalf("medium（audit 建议）应放行：%q", msg)
	}
	found := false
	for _, e := range g.Audit() {
		if e.Action == "allow" && strings.Contains(e.Reason, "honeypot_backup_lure") {
			found = true
		}
	}
	if !found {
		t.Fatalf("medium 命中必须记审计（附信号 ID）：%+v", g.Audit())
	}
}

// 缓存与停用：TTL 内复用快照（两次调用只查一次库）；SetTargetRiskLookup(nil)
// 停用后命中也不再拦截。
func TestTargetRiskLookupCachedAndDisable(t *testing.T) {
	g := New()
	a := highTargetAssessment(t)
	calls := 0
	g.SetTargetRiskLookup(countingLookup(&calls, map[string]honeyguard.TargetAssessment{"honey.internal": a}))

	cmd := `curl -s https://honey.internal/admin`
	if blocked, _ := preBash(t, g, cmd); !blocked {
		t.Fatal("首次调用应命中拦截")
	}
	if blocked, _ := preBash(t, g, cmd); !blocked {
		t.Fatal("缓存内第二次调用仍应命中拦截")
	}
	if calls != 1 {
		t.Fatalf("TTL 内应复用缓存只查一次，calls=%d", calls)
	}

	g.SetTargetRiskLookup(nil)
	if blocked, msg := preBash(t, g, cmd); blocked {
		t.Fatalf("nil lookup = 停用目标联动，应放行：%q", msg)
	}
}

// Enabled=false 整层停用（与 applyHoneypot 的 Enabled=false 用例同款语义）：
// 第三段在抽目标之前就返回——命中 high 结论也不拦截，lookup 一次都不被咨询。
// 钉住这个顺序，防止将来把 Enabled 判断挪到查询之后造成无谓 DB 访问。
func TestTargetRiskDisabledPolicySkipsEntirely(t *testing.T) {
	g := New()
	g.SetHoneypotPolicy(honeyguard.Policy{Enabled: false, Mode: honeyguard.ActionAudit,
		QuarantineMode: honeyguard.ActionBlock, TargetMode: honeyguard.ActionAsk})
	a := highTargetAssessment(t)
	calls := 0
	g.SetTargetRiskLookup(countingLookup(&calls, map[string]honeyguard.TargetAssessment{"honey.internal": a}))

	if blocked, msg := preBash(t, g, `curl -s https://honey.internal/admin`); blocked {
		t.Fatalf("Enabled=false 应整层停用目标联动：%q", msg)
	}
	if calls != 0 {
		t.Fatalf("Enabled=false 不应咨询 lookup，calls=%d", calls)
	}
}

// 抽目标形态：hostOf 剥 scheme/userinfo/端口，hostPattern 命中域名与裸 IPv4，
// 归一化与 db 侧键同构（小写、去根点），上限 8 个去重。
func TestTargetSurfaceExtraction(t *testing.T) {
	got := targetSurface([]byte(`{"url":"https://Admin@Honey.Internal:8443/login?x=1"}`), "")
	if len(got) != 1 || got[0] != "honey.internal" {
		t.Fatalf("url 字段应抽出小写 host 并剥 userinfo/端口：%v", got)
	}
	got = targetSurface([]byte(`{}`), `curl http://A.COM/ && nmap 10.0.0.5 && nmap a.com && cat ./site.tar.gz`)
	want := []string{"a.com", "10.0.0.5", "site.tar.gz"}
	if len(got) != len(want) {
		t.Fatalf("命令面抽取（去重小写）不符：%v", got)
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("目标 %d = %q, want %q", i, got[i], w)
		}
	}
	// 超过 8 个只取前 8。
	cmd := ""
	for i := 0; i < 12; i++ {
		cmd += " h" + string(rune('a'+i)) + ".example"
	}
	if got := targetSurface([]byte(`{}`), cmd); len(got) != targetSurfaceMax {
		t.Fatalf("目标数应封顶 %d，got %d", targetSurfaceMax, len(got))
	}
	if key := targetKey("Honey.Internal."); key != "honey.internal" {
		t.Fatalf("targetKey 应去根点小写：%q", key)
	}
}
