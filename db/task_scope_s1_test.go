package db

import "testing"

// S1：agent 新申请先落 pending，批准前不放行；批准后才进入授权白名单。
func TestAgentScopePendingUntilApproved(t *testing.T) {
	d := openTestDB(t)
	task, err := d.CreateTask("scope-s1-approval", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	as := d.Assets()

	pending, err := as.AddAgentScope(task.ID, "root_domain", "s1-pending.example", "discovered via CNAME", "agent")
	if err != nil {
		t.Fatal(err)
	}
	if pending.State != StateScopePending || pending.ID == 0 {
		t.Fatalf("agent scope must be pending with an id, got %+v", pending)
	}
	if allowed, has, err := as.ScopeAllowsHost(task.ID, "s1-pending.example"); err != nil || !has || allowed {
		t.Fatalf("pending scope must not authorize: allowed=%v has=%v err=%v", allowed, has, err)
	}

	approved, err := as.SetTaskScopeState(task.ID, pending.ID, StateScopeApproved, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if approved.State != StateScopeApproved {
		t.Fatalf("approve state=%q", approved.State)
	}
	if allowed, _, err := as.ScopeAllowsHost(task.ID, "s1-pending.example"); err != nil || !allowed {
		t.Fatalf("approved scope must authorize: allowed=%v err=%v", allowed, err)
	}

	// 已批准行再次审批是冲突，不能重复流转。
	if _, err := as.SetTaskScopeState(task.ID, pending.ID, StateScopeRejected, "tester"); err == nil {
		t.Fatal("non-pending row must reject state transitions")
	}

	// rejected 后同一值再次申请必须明确报错，不能悄悄回到 pending。
	rejected, err := as.AddAgentScope(task.ID, "root_domain", "s1-reject.example", "reason", "agent")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := as.SetTaskScopeState(task.ID, rejected.ID, StateScopeRejected, "tester"); err != nil {
		t.Fatal(err)
	}
	if _, err := as.AddAgentScope(task.ID, "root_domain", "s1-reject.example", "retry", "agent"); err == nil {
		t.Fatal("re-applying a rejected scope must return an error")
	}
}

// 自动发现只算 coverage，不进入授权白名单。
func TestAutoScopeIsCoverageNotAuthorization(t *testing.T) {
	d := openTestDB(t)
	task, err := d.CreateTask("scope-s1-auto", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	as := d.Assets()
	if _, err := as.RegisterTaskAssetScopes(task.ID, []ScopeInput{{Kind: "domain", Value: "s1-auto.example"}}); err != nil {
		t.Fatal(err)
	}
	// 基线（manual/approved）存在时，自动发现同根域会被写成 coverage。
	if err := as.AddAutoScope(task.ID, "subdomain", "api.s1-auto.example", "", ""); err != nil {
		t.Fatal(err)
	}
	rows, err := as.ListTaskScope(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	var autoState string
	for _, r := range rows {
		if r.Source == "auto" && r.Domain == "api.s1-auto.example" {
			autoState = r.State
		}
	}
	if autoState != StateScopeCoverage {
		t.Fatalf("auto scope state=%q, want coverage", autoState)
	}
	// agent 显式申请同一条自动范围时，必须升级为 pending 进入审批队列。
	up, err := as.AddAgentScope(task.ID, "subdomain", "api.s1-auto.example", "please approve", "agent")
	if err != nil {
		t.Fatal(err)
	}
	if up.State != StateScopePending {
		t.Fatalf("coverage→pending upgrade failed: %+v", up)
	}
}

// openTestDB 是内部版测试的别名：公开版统一走 testSetup。
func openTestDB(t *testing.T) *DB {
	d, _, _ := testSetup(t)
	return d
}

// 升级兼容口径：只有 coverage/auto 行（从未有过显式授权或申请）的任务按未配置
// 放行，升级不能把在途任务的原始目标全部拦死；一旦出现 pending/rejected 行，
// 任务进入显式授权流程，强制模式生效（pending 不授权）。
func TestScopeAllowsHostLegacyCompat(t *testing.T) {
	d := openTestDB(t)
	task, err := d.CreateTask("scope-legacy-compat", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	as := d.Assets()

	// 只有 auto/coverage 行：兼容放行。
	if err := as.AddAutoScope(task.ID, "subdomain", "api.legacy-compat.example", "", ""); err != nil {
		t.Fatal(err)
	}
	if allowed, has, err := as.ScopeAllowsHost(task.ID, "api.legacy-compat.example"); err != nil || !allowed || has {
		t.Fatalf("legacy coverage-only must compat-allow: allowed=%v has=%v err=%v", allowed, has, err)
	}

	// agent 申请进入 pending：进入强制模式，pending 不授权。
	pending, err := as.AddAgentScope(task.ID, "root_domain", "pending-compat.example", "discovered", "agent")
	if err != nil {
		t.Fatal(err)
	}
	if allowed, has, err := as.ScopeAllowsHost(task.ID, "pending-compat.example"); err != nil || allowed || !has {
		t.Fatalf("pending must not authorize: allowed=%v has=%v err=%v", allowed, has, err)
	}
	if allowed, has, err := as.ScopeAllowsHost(task.ID, "api.legacy-compat.example"); err != nil || allowed {
		t.Fatalf("explicit flow must enforce: allowed=%v has=%v err=%v", allowed, has, err)
	}

	// 运营者批准后放行。
	if _, err := as.SetTaskScopeState(task.ID, pending.ID, StateScopeApproved, "tester"); err != nil {
		t.Fatal(err)
	}
	if allowed, _, err := as.ScopeAllowsHost(task.ID, "pending-compat.example"); err != nil || !allowed {
		t.Fatalf("approved must authorize: allowed=%v err=%v", allowed, err)
	}
}
