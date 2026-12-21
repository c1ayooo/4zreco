package vulnintel

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestOverviewAndPageSmoke 用真实库验证聚合 SQL（无 ZRECO_PG_DSN 时跳过）。
// 门禁每轮 DROP/CREATE 全新 zreco_ci，不能假设共享库有历史存量——自种一条
// 命中全部分支的记录（近发布 / KEV / EPSS / CWE / CPE），收尾清理。
func TestOverviewAndPageSmoke(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	seedID := fmt.Sprintf("CVE-2021-%d", time.Now().UnixNano()) // Q 过滤按 lower(cve_id) LIKE '%cve-2021%'
	seed := cve(seedID, "apache", "http_server", "2.4.49", 9.8)
	seed.Published = time.Now() // Trend 只看近 30 天
	seed.Modified = time.Now()
	seed.Cwes = []string{"CWE-79"} // TopCWE 分支
	if err := st.UpsertCVE(ctx, seed); err != nil {
		t.Fatalf("seed upsert: %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.db.Exec(`DELETE FROM vuln_cpe_products WHERE cve_id=$1`, seedID)
		_, _ = st.db.Exec(`DELETE FROM vuln_cves WHERE cve_id=$1`, seedID)
	})
	// EPSS 由独立同步写列（epss.go 的 SET epss=...）；smoke 直接置值满足 Scatter 分支。
	if _, err := st.db.Exec(`UPDATE vuln_cves SET epss=$1 WHERE cve_id=$2`, 0.42, seedID); err != nil {
		t.Fatalf("seed epss: %v", err)
	}
	if err := st.MarkKEV(ctx, seedID, time.Now()); err != nil {
		t.Fatalf("seed kev: %v", err)
	}
	o, err := st.Overview(ctx)
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if o.Total == 0 {
		t.Fatal("Overview.Total = 0（测试库应有数据）")
	}
	if len(o.Severity) == 0 || len(o.EPSSBuckets) == 0 || len(o.Sources) == 0 {
		t.Fatalf("聚合分组缺失: sev=%d epss=%d src=%d", len(o.Severity), len(o.EPSSBuckets), len(o.Sources))
	}
	if len(o.Trend) == 0 || len(o.TopProducts) == 0 || len(o.TopCWE) == 0 || len(o.Scatter) == 0 {
		t.Fatalf("图表数据缺失: trend=%d prod=%d cwe=%d scatter=%d",
			len(o.Trend), len(o.TopProducts), len(o.TopCWE), len(o.Scatter))
	}
	items, total, err := st.PageVulns(ctx, PageQuery{Q: "CVE-2021", Severities: []string{"CRITICAL", "HIGH"}, Page: 1, Limit: 5})
	if err != nil {
		t.Fatalf("PageVulns: %v", err)
	}
	if total == 0 || len(items) == 0 || len(items) > 5 {
		t.Fatalf("PageVulns total=%d len=%d", total, len(items))
	}
	for _, it := range items {
		if it.Severity != "CRITICAL" && it.Severity != "HIGH" {
			t.Fatalf("severity filter leaked: %s", it.Severity)
		}
	}
	// KEV 过滤 + 详情
	kitems, ktotal, err := st.PageVulns(ctx, PageQuery{Kev: true, Page: 1, Limit: 3})
	if err != nil || ktotal == 0 || len(kitems) == 0 {
		t.Fatalf("kev page: total=%d err=%v", ktotal, err)
	}
	for _, k := range kitems {
		if !k.KEV {
			t.Fatalf("kev filter leaked: %s", k.CVEID)
		}
	}
}
