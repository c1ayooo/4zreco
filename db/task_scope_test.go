package db

import (
	"fmt"
	"strings"
	"testing"
)

// TestStripHostPort covers the ip:port / [ipv6]:port stripping used by the
// ip/cidr scope path so a target like "10.0.188.136:3000" no longer 404s.
func TestStripHostPort(t *testing.T) {
	cases := []struct{ in, want string }{
		{"10.0.188.136:3000", "10.0.188.136"},       // the reported IP case
		{"10.0.188.136", "10.0.188.136"},            // bare IPv4 unchanged
		{"[2001:db8::1]:8080", "2001:db8::1"},       // bracketed IPv6 + port
		{"2001:db8::1", "2001:db8::1"},              // bare IPv6 unchanged (has colons)
		{" 1.2.3.4:80 ", "1.2.3.4"},                 // trims surrounding space
		{"example.com:443", "example.com"},          // domain + port → bare host
		{"api.example.com:8080", "api.example.com"}, // subdomain + port
		{"example.com", "example.com"},              // bare domain unchanged
	}
	for _, c := range cases {
		if got := stripHostPort(c.in); got != c.want {
			t.Errorf("stripHostPort(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// v0.4.40 自动归属公司：分布统计 + 写入 company scope + 资产快照。
func TestScopeCompanyAttribution(t *testing.T) {
	d, as, cs := testSetup(t)
	defer d.Close()
	tk, err := d.CreateTask("自动归属测试", "目标", nil, 0, 0)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	t.Cleanup(func() { _, _ = d.DeleteTaskCascade(tk.ID, true, true) })

	// 建一家公司并把资产挂上去
	comp, _, err := cs.UpsertCompany("归属测试公司", "")
	if err != nil {
		t.Fatalf("create company: %v", err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM companies WHERE id=$1`, comp) })
	for i := 0; i < 3; i++ {
		dom := fmt.Sprintf("attr-%d.example.com", i)
		if _, err := as.UpsertSubdomain(UpsertSubdomainReq{TaskID: tk.ID, Domain: dom}); err != nil {
			t.Fatalf("upsert sub: %v", err)
		}
		if _, err := d.Exec(`UPDATE assets SET company_id=$1 WHERE domain=$2`, comp, dom); err != nil {
			t.Fatalf("attach company: %v", err)
		}
	}
	// 加 subdomain scope，让范围内资产可归到公司
	if _, err := d.Exec(`INSERT INTO task_scope(task_id, kind, domain, source, reason)
VALUES ($1, 'root_domain', 'example.com', 'auto', '测试用') ON CONFLICT DO NOTHING`, tk.ID); err != nil {
		t.Fatalf("add scope: %v", err)
	}

	dist, total, err := d.ScopeCompanyDistribution(tk.ID)
	if err != nil || total < 3 {
		t.Fatalf("dist=%v total=%d err=%v", dist, total, err)
	}
	// 宽松断言：公司资产至少 3 个（泛解析/IP 类无归属资产的噪音可容忍）。
	if dist[comp] < 3 {
		t.Fatalf("归属公司资产不足: dist=%v total=%d", dist, total)
	}
	if has, _ := d.HasCompanyScope(tk.ID); has {
		t.Fatal("初始不应有 company scope")
	}
	if n, _ := d.CompanyScopeAssetCount(comp); n < 3 {
		t.Fatalf("company assets=%d want>=3", n)
	}
	if err := d.AddCompanyScopeAuto(tk.ID, comp, "测试自动归属"); err != nil {
		t.Fatalf("add auto scope: %v", err)
	}
	if has, _ := d.HasCompanyScope(tk.ID); !has {
		t.Fatal("auto scope 未写入")
	}
	// 快照：公司资产应进任务
	var linked int
	if err := d.QueryRow(`SELECT count(*) FROM task_asset_links WHERE task_id=$1 AND source='auto'`, tk.ID).Scan(&linked); err != nil || linked < 3 {
		t.Fatalf("task_asset_links=%d err=%v", linked, err)
	}
}

// 自动入范围必须归属基线（同根域 / 基线网段内），公共基础设施永不自动扩。
func TestAutoScopeAttribution(t *testing.T) {
	d, as, _ := testSetup(t)
	t.Cleanup(func() { _ = d.Close() })
	tk, err := d.CreateTask("归属校验", "目标 example.com", nil, 0, 0)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	t.Cleanup(func() { _, _ = d.DeleteTaskCascade(tk.ID, true, true) })

	// 基线：根域 example.com + 网段 10.0.0.0/24（source=manual）
	if _, err := d.Exec(`INSERT INTO task_scope(task_id, kind, domain, source) VALUES ($1,'root_domain','example.com','manual')`, tk.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO task_scope(task_id, kind, net, source) VALUES ($1,'cidr','10.0.0.0/24','manual')`, tk.ID); err != nil {
		t.Fatal(err)
	}
	count := func() int {
		var n int
		_ = d.QueryRow(`SELECT count(*) FROM task_scope WHERE task_id=$1 AND source='auto'`, tk.ID).Scan(&n)
		return n
	}
	cases := []struct {
		name      string
		assetType string
		domain    string
		ip        string
		want      bool
	}{
		{"same root", "subdomain", "api.example.com", "", true},
		{"other domain", "subdomain", "evil.org", "", false},
		{"infra minio", "subdomain", "play.min.io", "", false},
		{"infra github", "service", "api.github.com", "", false},
		{"ip in baseline", "ip", "", "10.0.0.5", true},
		{"ip outside", "ip", "", "8.8.8.8", false},
	}
	for i, c := range cases {
		before := count()
		if err := as.AddAutoScope(tk.ID, c.assetType, c.domain, "", c.ip); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got := count() > before
		if got != c.want {
			t.Fatalf("%s: allowed=%v want %v (case %d)", c.name, got, c.want, i)
		}
	}

	// S0：没有基线（运营者未批准范围）时不再自动收范围。
	tk2, err := d.CreateTask("无基线", "目标", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteTaskCascade(tk2.ID, true, true) })
	if err := as.AddAutoScope(tk2.ID, "subdomain", "whatever.example.net", "", ""); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = d.QueryRow(`SELECT count(*) FROM task_scope WHERE task_id=$1 AND source='auto'`, tk2.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("empty baseline must not auto-expand scope, got %d", n)
	}
}

// 存量越界范围审计：只回放规则、不删数据；坏行必须标出原因。
func TestAuditAutoScopeReportsLegacyRows(t *testing.T) {
	d, as, _ := testSetup(t)
	t.Cleanup(func() { _ = d.Close() })
	tk, err := d.CreateTask("审计任务", "目标", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteTaskCascade(tk.ID, true, true) })
	if _, err := d.Exec(`INSERT INTO task_scope(task_id, kind, domain, source) VALUES ($1,'root_domain','example.com','manual')`, tk.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO task_scope(task_id, kind, net, source) VALUES ($1,'cidr','10.0.0.0/24','manual')`, tk.ID); err != nil {
		t.Fatal(err)
	}
	// 模拟 v0.9.14 之前自动扩进来的越界行（新代码不会再写入，但存量存在）。
	legacy := []struct {
		kind, domain, net, reason string
	}{
		{"subdomain", "api.example.com", "", "ok"},
		{"subdomain", "evil.org", "", "outside-baseline"},
		{"subdomain", "play.min.io", "", "infra-blacklist"},
		{"ip", "", "8.8.8.8", "outside-baseline"},
	}
	for _, l := range legacy {
		if _, err := d.Exec(`INSERT INTO task_scope(task_id, kind, domain, net, source) VALUES ($1,$2,NULLIF($3,''),NULLIF($4,'')::inet,'auto')`,
			tk.ID, l.kind, l.domain, l.net); err != nil {
			t.Fatalf("insert %s %s: %v", l.kind, l.domain+l.net, err)
		}
	}
	// 无基线的老任务：审计按兼容语义放行。
	tk2, err := d.CreateTask("无基线", "目标", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteTaskCascade(tk2.ID, true, true) })
	if _, err := d.Exec(`INSERT INTO task_scope(task_id, kind, domain, source) VALUES ($1,'subdomain','whatever.example.net','auto')`, tk2.ID); err != nil {
		t.Fatal(err)
	}

	items, err := as.AuditAutoScope()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]AutoScopeAudit{}
	for _, it := range items {
		if it.TaskID != tk.ID {
			continue
		}
		key := it.Domain
		if key == "" {
			key = strings.TrimSuffix(it.Net, "/32")
		}
		got[key] = it
	}
	for _, l := range legacy {
		key := l.domain
		if key == "" {
			key = l.net
		}
		it, ok := got[key]
		if !ok {
			t.Fatalf("审计缺少 %s", key)
		}
		if it.Reason != l.reason {
			t.Fatalf("%s reason=%s want %s", key, it.Reason, l.reason)
		}
		if l.reason == "ok" && !it.Allowed {
			t.Fatalf("%s 应保留", key)
		}
		if l.reason != "ok" && it.Allowed {
			t.Fatalf("%s 不应保留", key)
		}
	}
}

func TestScopeAllowsHost(t *testing.T) {
	d, as, _ := testSetup(t)
	t.Cleanup(func() { _ = d.Close() })
	tk, err := d.CreateTask("scope host 匹配", "目标", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteTaskCascade(tk.ID, true, true) })

	// 空白任务：hasScope=false，不产生越界告警。
	if allowed, has, err := as.ScopeAllowsHost(tk.ID, "anything.example.net"); err != nil || !allowed || has {
		t.Fatalf("empty scope: allowed=%v has=%v err=%v", allowed, has, err)
	}
	for _, stmt := range []string{
		`INSERT INTO task_scope(task_id, kind, domain, source, reason) VALUES ($1,'root_domain','example.com','manual','t')`,
		`INSERT INTO task_scope(task_id, kind, net, source, reason) VALUES ($1,'cidr','10.0.0.0/8','manual','t')`,
		`INSERT INTO task_scope(task_id, kind, value, source, reason) VALUES ($1,'ip','192.0.2.5','manual','t')`,
		`INSERT INTO task_scope(task_id, kind, net, source, reason) VALUES ($1,'ip','198.51.100.7','manual','t')`,
	} {
		if _, err := d.Exec(stmt, tk.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		host string
		want bool
	}{
		{"api.example.com", true},
		{"example.com", true},
		{"evil-example.com", false},
		{"other.example.net", false},
		{"10.1.2.3", true},
		{"192.0.2.5", true},
		{"192.0.2.6", false},
		{"198.51.100.7", true}, // ip 行的地址落在 net 列也要命中（A5）
		{"203.0.113.9", false},
	} {
		allowed, has, err := as.ScopeAllowsHost(tk.ID, c.host)
		if err != nil {
			t.Fatalf("%s: %v", c.host, err)
		}
		if !has {
			t.Fatalf("%s: hasScope=false", c.host)
		}
		if allowed != c.want {
			t.Fatalf("%s: allowed=%v want %v", c.host, allowed, c.want)
		}
	}
}

// 只声明了 IP/CIDR 的任务，自动发现的域名不在授权范围内（不能借“无域名基线”
// 把任意第三方域名扩进 scope）。
func TestAutoScopeDomainDeniedForIPOnlyBaseline(t *testing.T) {
	d, as, _ := testSetup(t)
	t.Cleanup(func() { _ = d.Close() })
	tk, err := d.CreateTask("仅 IP 范围", "目标", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteTaskCascade(tk.ID, true, true) })
	if _, err := d.Exec(`INSERT INTO task_scope(task_id, kind, net, source) VALUES ($1,'cidr','10.0.0.0/24','manual')`, tk.ID); err != nil {
		t.Fatal(err)
	}
	if err := as.AddAutoScope(tk.ID, "subdomain", "evil.org", "", ""); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = d.QueryRow(`SELECT count(*) FROM task_scope WHERE task_id=$1 AND source='auto'`, tk.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("IP-only 基线不应自动扩域名，got %d 条", n)
	}
}

// TestRegisterTaskScopesAcceptsHostMaskIP 显式目标清单与重跑还原都会把
// 单 IP 转成 /32（IPv6 /128）再交给注册入口；这里锁住「主机掩码按 ip 接受」
// 的契约，避免整批原子注册因一条 IP 失败。
func TestRegisterTaskScopesAcceptsHostMaskIP(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	tk, err := d.CreateTask("IP 范围注册", "https://ip-scope.example", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteTaskCascade(tk.ID, true, true) })
	if _, err := d.Assets().RegisterTaskAssetScopes(tk.ID, []ScopeInput{
		{Kind: "ip", Value: "192.0.2.77/32"},
		{Kind: "domain", Value: "ip-scope.example"},
	}); err != nil {
		t.Fatalf("register host-mask ip: %v", err)
	}
	var kind, net string
	if err := d.QueryRow(`SELECT kind, net::text FROM task_scope WHERE task_id=$1 AND kind='ip'`, tk.ID).Scan(&kind, &net); err != nil {
		t.Fatal(err)
	}
	if kind != "ip" || net != "192.0.2.77/32" {
		t.Fatalf("scope = kind %q net %q, want ip 192.0.2.77/32", kind, net)
	}
}
