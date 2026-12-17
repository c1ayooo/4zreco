package db

import (
	"context"
	"testing"
	"time"
)

// ghTestDB 打开测试库（无 PG 时跳过）。
func ghTestDB(t *testing.T) *DB {
	t.Helper()
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	return d
}

func ghCleanup(t *testing.T, d *DB) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = d.ExecContext(ctx, `DELETE FROM gh_findings`)
		_, _ = d.ExecContext(ctx, `DELETE FROM gh_query_state`)
		_, _ = d.ExecContext(ctx, `DELETE FROM gh_queries`)
		_, _ = d.ExecContext(ctx, `DELETE FROM gh_tokens`)
		_, _ = d.Exec(`DELETE FROM settings WHERE key=$1`, settingGhRulesSeedFlag)
		_ = d.Close()
	})
}

func ghFindingRow(id string) GhFinding {
	now := time.Now().UTC()
	return GhFinding{
		ID: id, QueryID: "q-test", Kind: "code", Category: "credential",
		RuleID: "r1", RuleName: "规则一", Severity: "high",
		Repo: "owner/repo", Path: "a/b.env", SHA: "abc123",
		Secret: "AKIA123", Context: "line", Line: 3,
		FirstSeen: now, LastSeen: now, Status: "new",
	}
}

// 播种：全新 flag 下内置规则全部落库，且 flag 置 done 后**仍按 id 补种**
// （v4 教训：flag 早退不能吞掉新二进制带来的规则）。
func TestGhBuiltinRulesSeedAndBackfill(t *testing.T) {
	d := ghTestDB(t)
	ghCleanup(t, d)
	ctx := context.Background()
	builtin := GhBuiltinRuleRows()
	if len(builtin) == 0 {
		t.Fatal("embedded builtin rules empty")
	}

	// 1) 清 flag 重建：全部内置规则落库，builtin=true。
	if err := d.SeedGhBuiltinRules(ctx, builtin, GhBuiltinHash()); err != nil {
		t.Fatal(err)
	}
	rows, err := d.ListGhRules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(builtin) {
		t.Fatalf("seeded %d rules, want %d", len(rows), len(builtin))
	}
	for _, r := range rows {
		if !r.Builtin || !r.Enabled {
			t.Fatalf("rule %s must be builtin+enabled", r.ID)
		}
	}
	if hash, _ := d.GetGhBuiltinHash(); hash != GhBuiltinHash() {
		t.Fatalf("stored hash %q != %q", hash, GhBuiltinHash())
	}

	// 2) 用户删掉一条内置规则 + flag 已 done：再播种必须把该条补回来（按 id），
	//    但不能覆盖/复活用户对其它规则的编辑（把另一条禁用后应保持禁用）。
	victim := builtin[0].ID
	if err := d.DeleteGhRule(ctx, victim); err != nil {
		t.Fatal(err)
	}
	keep := builtin[1].ID
	if err := d.SetGhRuleEnabled(ctx, keep, false); err != nil {
		t.Fatal(err)
	}
	if err := d.SeedGhBuiltinRules(ctx, builtin, GhBuiltinHash()); err != nil {
		t.Fatal(err)
	}
	back, err := d.GetGhRule(ctx, victim)
	if err != nil || back == nil {
		t.Fatalf("flag-done backfill failed for %s: %v", victim, err)
	}
	if !back.Builtin || !back.Enabled {
		t.Fatalf("backfilled rule must be builtin+enabled")
	}
	kept, _ := d.GetGhRule(ctx, keep)
	if kept == nil || kept.Enabled {
		t.Fatalf("user edit (disabled) must survive reseed")
	}
}

// fold 语义：同 id 重复插入只刷新 last_seen，first_seen 与状态/审计结论保留。
func TestGhFindingFoldKeepsFirstSeen(t *testing.T) {
	d := ghTestDB(t)
	ghCleanup(t, d)
	ctx := context.Background()
	first := ghFindingRow("foldid0000000001")
	first.FirstSeen = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	first.Status = "accepted"
	if err := d.InsertGhFinding(ctx, first); err != nil {
		t.Fatal(err)
	}
	// 运营者判级走状态接口（与线上路径一致）。
	if _, err := d.SetGhFindingStatus(ctx, first.ID, "accepted"); err != nil {
		t.Fatal(err)
	}

	second := ghFindingRow("foldid0000000001")
	second.LastSeen = first.FirstSeen.Add(48 * time.Hour)
	second.FirstSeen = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) // 试图改写 first_seen
	second.Status = "new"                                          // 试图改写状态
	if err := d.InsertGhFinding(ctx, second); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetGhFinding(ctx, "foldid0000000001")
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if !got.FirstSeen.Equal(first.FirstSeen) {
		t.Fatalf("first_seen must be kept: got %v", got.FirstSeen)
	}
	if want := first.FirstSeen.Add(48 * time.Hour); !got.LastSeen.Equal(want) {
		t.Fatalf("last_seen must be refreshed: got %v want %v", got.LastSeen, want)
	}
	if got.Status != "accepted" {
		t.Fatalf("operator status must be kept, got %q", got.Status)
	}
}

func TestGhQueriesCRUDAndState(t *testing.T) {
	d := ghTestDB(t)
	ghCleanup(t, d)
	ctx := context.Background()
	q := GhQuery{ID: "q-x", Name: "测试", Syntax: "filename:.env", Kind: "code", MaxResults: 10, Notify: true}
	if err := d.CreateGhQuery(ctx, q); err != nil {
		t.Fatal(err)
	}
	// 状态：首次读 = 零值；写入后回读；删除 query 级联清状态。
	st, err := d.GetGhQueryState(ctx, "q-x")
	if err != nil {
		t.Fatal(err)
	}
	if st.Baseline || len(st.Seen) != 0 {
		t.Fatalf("fresh state must be empty: %+v", st)
	}
	st.Baseline = true
	st.LastError = "x"
	st.Seen = map[string]time.Time{"k1": time.Now().UTC(), "k2": time.Now().UTC()}
	if err := d.SaveGhQueryState(ctx, "q-x", st); err != nil {
		t.Fatal(err)
	}
	back, _ := d.GetGhQueryState(ctx, "q-x")
	if !back.Baseline || len(back.Seen) != 2 || back.LastError != "x" {
		t.Fatalf("state roundtrip failed: %+v", back)
	}
	if err := d.ResetGhBaseline(ctx, "q-x"); err != nil {
		t.Fatal(err)
	}
	back, _ = d.GetGhQueryState(ctx, "q-x")
	if back.Baseline {
		t.Fatal("baseline must be cleared")
	}
	if len(back.Seen) != 2 {
		t.Fatalf("seen keys must survive baseline reset, got %d", len(back.Seen))
	}
	if err := d.DeleteGhQuery(ctx, "q-x"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.GetGhQueryState(ctx, "q-x"); err != nil {
		t.Fatalf("state must be cascade-deleted: %v", err)
	}
}

func TestGhFindingsListAndStatus(t *testing.T) {
	d := ghTestDB(t)
	ghCleanup(t, d)
	ctx := context.Background()
	for _, id := range []string{"l1", "l2"} {
		if err := d.InsertGhFinding(ctx, ghFindingRow(id)); err != nil {
			t.Fatal(err)
		}
	}
	f2, _ := d.GetGhFinding(ctx, "l2")
	if f2 == nil {
		t.Fatal("l2 missing")
	}
	if _, err := d.SetGhFindingStatus(ctx, "l2", "false_positive"); err != nil {
		t.Fatal(err)
	}
	got, total, err := d.ListGhFindings(ctx, GhFindingFilter{Status: "new", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(got) != 1 || got[0].ID != "l1" {
		t.Fatalf("filter status=new: total=%d rows=%v", total, got)
	}
	got, total, err = d.ListGhFindings(ctx, GhFindingFilter{Q: "b.env", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 {
		t.Fatalf("substring q=b.env: total=%d", total)
	}
	if err := d.SetGhFindingAudit(ctx, "l1", "dangerous", "fail", "report"); err != nil {
		t.Fatal(err)
	}
	f1, _ := d.GetGhFinding(ctx, "l1")
	if f1.AuditLevel != "dangerous" || !f1.AuditAt.Valid {
		t.Fatalf("audit writeback failed: %+v", f1)
	}
}

func TestGhTokensAndSyncRestore(t *testing.T) {
	d := ghTestDB(t)
	ghCleanup(t, d)
	ctx := context.Background()
	if err := d.AddGhTokens(ctx, []GhToken{{Label: "ci", Value: "ghp_tokenvalue1234", State: "active"}}); err != nil {
		t.Fatal(err)
	}
	if err := d.AddGhTokens(ctx, []GhToken{{Label: "ci", Value: "dup"}}); err == nil {
		t.Fatal("duplicate label must fail (PK)")
	}
	toks, err := d.ListGhTokens(ctx)
	if err != nil || len(toks) != 1 || toks[0].Value != "ghp_tokenvalue1234" {
		t.Fatalf("tokens: %v %v", toks, err)
	}
	if err := d.SaveGhTokenState(ctx, "ci", "cooling", time.Now().UTC(), time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	toks, _ = d.ListGhTokens(ctx)
	if toks[0].State != "cooling" || !toks[0].CooldownUntil.Valid {
		t.Fatalf("token state writeback failed: %+v", toks[0])
	}
	if err := d.RemoveGhTokens(ctx, []string{"ci", "ghost"}); err != nil {
		t.Fatal(err)
	}

	// sync：删一条内置规则后 sync 补回 1 条；restore 覆盖全部。
	builtin := GhBuiltinRuleRows()
	if err := d.SeedGhBuiltinRules(ctx, builtin, GhBuiltinHash()); err != nil {
		t.Fatal(err)
	}
	victim := builtin[0].ID
	if err := d.DeleteGhRule(ctx, victim); err != nil {
		t.Fatal(err)
	}
	if err := d.CreateGhRule(ctx, GhRule{ID: "custom-x", Name: "自定", Category: "keyword", Severity: "low", Pattern: "x", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	added, err := d.SyncGhBuiltinRules(ctx, builtin, GhBuiltinHash())
	if err != nil || added != 1 {
		t.Fatalf("sync added=%d err=%v, want 1", added, err)
	}
	if _, _ = d.GetGhRule(ctx, "custom-x"); true {
		r, _ := d.GetGhRule(ctx, "custom-x")
		if r == nil {
			t.Fatal("sync must keep custom rules")
		}
	}
	n, err := d.RestoreGhBuiltinRules(ctx, builtin, GhBuiltinHash())
	if err != nil || n != len(builtin) {
		t.Fatalf("restore n=%d err=%v", n, err)
	}
	if r, _ := d.GetGhRule(ctx, "custom-x"); r != nil {
		t.Fatal("restore must drop custom rules")
	}
}
