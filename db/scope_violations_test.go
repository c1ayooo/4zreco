package db

import (
	"context"
	"testing"
	"time"
)

// S2 闸 4：越界记账只做记录，按任务隔离，可按窗口计数。
func TestScopeViolationLedger(t *testing.T) {
	d := openTestDB(t)
	task, err := d.CreateTask("scope-violation-ledger", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	owner, err := d.CreateTask("scope-violation-owner", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(owner.ID) })
	as := d.Assets()
	ctx := context.Background()
	if err := as.RecordScopeViolation(ctx, task.ID, ScopeViolationEgress, "other.example", owner.ID, "属于任务#77"); err != nil {
		t.Fatal(err)
	}
	if err := as.RecordScopeViolation(ctx, task.ID, ScopeViolationHTTP, "outside.example", 0, "不在 scope"); err != nil {
		t.Fatal(err)
	}
	n, err := as.CountScopeViolationsSince(task.ID, time.Now().Add(-time.Hour))
	if err != nil || n != 2 {
		t.Fatalf("count=%d err=%v", n, err)
	}
	rows, err := as.ListScopeViolations(task.ID, 10)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	if rows[0].Kind != ScopeViolationHTTP || rows[1].OwnerTaskID != owner.ID {
		t.Fatalf("order/owner: %+v", rows)
	}
}

// S2 闸 3：锚点只是观察，不能把范围外资产带进覆盖度/未测资产/主机候选。
func TestAnchorDoesNotBypassScope(t *testing.T) {
	d := openTestDB(t)
	task, err := d.CreateTask("scope-anchor-gate", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	as := d.Assets()
	inDomain := "in-anchor-gate.example"
	outDomain := "outside-anchor-gate.example"
	inID, err := as.UpsertRootDomain(UpsertRootDomainReq{Domain: inDomain, TaskID: task.ID})
	if err != nil {
		t.Fatal(err)
	}
	outID, err := as.UpsertRootDomain(UpsertRootDomainReq{Domain: outDomain, TaskID: 0})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = as.DeleteByIDs([]int64{inID, outID}) })
	if _, err := as.AddAgentScope(task.ID, "root_domain", inDomain, "test", "manual"); err != nil {
		t.Fatal(err)
	}
	exp := d.Exploration(task.ExplorationID)
	if _, err := exp.AddNode(KindFact, map[string]any{"summary": "in-scope tested"}, 0, "confirmed", "worker", []int64{inID}); err != nil {
		t.Fatal(err)
	}
	if _, err := exp.AddNode(KindFact, map[string]any{"summary": "outside observed"}, 0, "confirmed", "worker", []int64{outID}); err != nil {
		t.Fatal(err)
	}

	cov, err := as.TaskCoverageWithSources(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cov.Denominator != 1 || cov.Tested != 1 {
		t.Fatalf("coverage must ignore out-of-scope anchor: %+v", cov)
	}
	untested, total, err := as.ListUntestedAssetsWithSources(task.ID, "", 10, 0)
	if err != nil || total != 0 || len(untested) != 0 {
		t.Fatalf("untested=%d %+v err=%v", total, untested, err)
	}
	hosts, err := as.HostsByTaskWithSources(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hosts {
		if h == outDomain {
			t.Fatalf("out-of-scope anchor leaked into hosts: %v", hosts)
		}
	}
}
