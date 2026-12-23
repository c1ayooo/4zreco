package db

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/c1ayooo/4zreco/honeyguard"
)

// 蜜罐目标评估闭环（extra.honeypot）：登记 → 评估落库 → 回读 → 清除 → 回读无。
// 登记 service + ip 两类资产，验证 TargetHoneypotAssessments 的三类查询键
// （DomainKey(domain) / ip / normalizeURL(url)）都能命中；脏数据（signals 为空）
// 必须显式报错而不是静默降级。
func TestAssetHoneypotLifecycle(t *testing.T) {
	d, as, _ := testSetup(t)
	defer d.Close()

	// 唯一后缀：共享测试库跑多轮不撞唯一键（AGENTS.md §1）。
	suffix := fmt.Sprint(time.Now().UnixNano())
	domain := fmt.Sprintf("hpt-%s.example.com", suffix)
	ipStr := fmt.Sprintf("192.0.2.%d", 100+time.Now().UnixNano()%50)
	svcURL := "https://" + domain + "/"

	cleanup := func() {
		// 先按前缀清，能把上一轮崩溃残留的 hpt-* 脏评估一并带走。
		_, _ = d.Exec(`DELETE FROM assets WHERE domain LIKE 'hpt-%' OR root_domain LIKE 'hpt-%'`)
		_, _ = d.Exec(`DELETE FROM assets WHERE ip = $1`, ipStr)
	}
	cleanup()
	t.Cleanup(cleanup)

	svcID, err := as.UpsertHTTPService(UpsertHTTPServiceReq{URL: svcURL, Technologies: []string{"Nginx"}})
	if err != nil {
		t.Fatalf("upsert service: %v", err)
	}
	ipID, err := as.UpsertIP(UpsertIPReq{IP: ipStr, OpenPorts: []PortService{{Port: 22, Service: "ssh"}}})
	if err != nil {
		t.Fatalf("upsert ip: %v", err)
	}

	// 无信号（info/allow）不落库：返回 nil,nil，extra 不动。
	got, err := as.AssessAndRecordAssetHoneypot(svcID, honeyguard.TargetObservation{URL: svcURL})
	if err != nil || got != nil {
		t.Fatalf("no-signal observation: got=%v err=%v want nil,nil", got, err)
	}

	// 评估落库：产品指纹（Cowrie）→ high / pause，带 honeypot_product 信号与观测时间。
	got, err = as.AssessAndRecordAssetHoneypot(svcID, honeyguard.TargetObservation{
		URL:          svcURL,
		Technologies: []string{"cowrie"},
	})
	if err != nil {
		t.Fatalf("record service assessment: %v", err)
	}
	if got == nil {
		t.Fatal("cowrie observation must record, got nil")
	}
	if got.RiskLevel != "high" || got.Recommended != "pause" {
		t.Fatalf("risk=%s recommended=%s want high/pause", got.RiskLevel, got.Recommended)
	}
	if _, err := time.Parse(time.RFC3339, got.ObservedAt); err != nil {
		t.Fatalf("observed_at %q not RFC3339: %v", got.ObservedAt, err)
	}
	if !hasHoneypotSignal(got, "honeypot_product") {
		t.Fatalf("signals=%+v want honeypot_product", got.Signals)
	}

	// ip 资产也落库（Services 指纹），验证 ip 查询键。
	if _, err := as.AssessAndRecordAssetHoneypot(ipID, honeyguard.TargetObservation{Services: []string{"cowrie"}}); err != nil {
		t.Fatalf("record ip assessment: %v", err)
	}

	// 回读：domain、ip、url 三个键全部命中同一份可解释结论。
	m, err := d.TargetHoneypotAssessments()
	if err != nil {
		t.Fatalf("read assessments: %v", err)
	}
	da, hit := m[domain]
	if !hit {
		t.Fatalf("domain key %q missing: keys=%d", domain, len(m))
	}
	ua, hit := m[normalizeURL(svcURL)]
	if !hit {
		t.Fatalf("url key %q missing", normalizeURL(svcURL))
	}
	ia, hit := m[ipStr]
	if !hit {
		t.Fatalf("ip key %q missing", ipStr)
	}
	if !hasHoneypotSignal(&da, "honeypot_product") || !hasHoneypotSignal(&ua, "honeypot_product") {
		t.Fatalf("service keys lost signals: domain=%+v url=%+v", da.Signals, ua.Signals)
	}
	if !hasHoneypotSignal(&ia, "honeypot_product") {
		t.Fatalf("ip key lost signals: %+v", ia.Signals)
	}
	if !strings.HasPrefix(da.Reason, "possible honeypot: ") {
		t.Fatalf("reason=%q want prefix %q", da.Reason, "possible honeypot: ")
	}

	// 清除：命中 true；再清同一资产 false（未命中，行未被改写）。
	cleared, err := d.ClearAssetHoneypot(svcID)
	if err != nil || !cleared {
		t.Fatalf("clear service: cleared=%v err=%v want true,nil", cleared, err)
	}
	cleared, err = d.ClearAssetHoneypot(svcID)
	if err != nil || cleared {
		t.Fatalf("clear service again: cleared=%v err=%v want false,nil", cleared, err)
	}

	// 回读无：service 的 domain/url 键消失，ip 资产不受牵连。
	m, err = d.TargetHoneypotAssessments()
	if err != nil {
		t.Fatalf("read assessments after clear: %v", err)
	}
	if _, hit := m[domain]; hit {
		t.Fatal("domain key still present after clear")
	}
	if _, hit := m[normalizeURL(svcURL)]; hit {
		t.Fatal("url key still present after clear")
	}
	if _, hit := m[ipStr]; !hit {
		t.Fatal("ip key must survive clearing a different asset")
	}

	// 脏数据显式暴露：手工写入空 signals 的评估，回读必须报错。
	dirty := `{"risk_level":"high","confidence":1,"signals":[],"recommended_action":"pause","reason":"dirty","policy_version":"honeypot-target-v1","observed_at":"2026-01-01T00:00:00Z"}`
	if _, err := d.Exec(`
UPDATE assets SET extra = jsonb_set(COALESCE(extra,'{}'::jsonb), '{honeypot}', $1::jsonb, true)
WHERE id = $2`, dirty, svcID); err != nil {
		t.Fatalf("seed dirty extra: %v", err)
	}
	if _, err := d.TargetHoneypotAssessments(); err == nil {
		t.Fatal("empty-signals row must surface as an error")
	}

	// 不存在的资产：Record 报错（affected!=1），Clear 未命中。
	if err := as.RecordAssetHoneypot(-1, honeyguard.TargetAssessment{RiskLevel: "high", Signals: []honeyguard.TargetSignal{{ID: "x"}}}); err == nil {
		t.Fatal("record on missing asset must error")
	}
}

// hasHoneypotSignal 判断评估里是否带某条信号。
func hasHoneypotSignal(a *honeyguard.TargetAssessment, id string) bool {
	if a == nil {
		return false
	}
	for _, s := range a.Signals {
		if s.ID == id {
			return true
		}
	}
	return false
}
