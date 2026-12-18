package vulnintel

import (
	"context"
	"testing"
)

// TestOverviewAndPageSmoke 用真实库验证聚合 SQL（无 ZRECO_PG_DSN 时跳过）。
func TestOverviewAndPageSmoke(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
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
