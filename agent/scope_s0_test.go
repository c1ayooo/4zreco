package agent

import (
	"encoding/json"
	"testing"

	"github.com/c1ayooo/4zreco/db"
)

// S0：HTTP 请求在发送前判范围；越界主机直接拒绝（不再事后警告）。
func TestTargetScopeErrorBlocksBeforeSend(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("scope-s0-http", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	if _, err := d.Assets().AddAgentScope(task.ID, "root_domain", "example.com", "test", "manual"); err != nil {
		t.Fatal(err)
	}

	ts := NewToolSet(nil, "worker")
	ts.SetTaskID(task.ID)
	ts.SetAssetStore(d.Assets(), d.Companies())

	if msg := ts.targetScopeError("https://api.example.com/x"); msg != "" {
		t.Fatalf("范围内目标不应被拒绝: %s", msg)
	}
	if msg := ts.targetScopeError("https://other.com/x"); msg == "" {
		t.Fatal("范围外目标必须在发送前被拒绝")
	}

	// 没有 scope 行 = 未配置，不等于越界。
	task2, err := d.CreateTask("scope-s0-empty", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task2.ID) })
	ts2 := NewToolSet(nil, "worker")
	ts2.SetTaskID(task2.ID)
	ts2.SetAssetStore(d.Assets(), d.Companies())
	if msg := ts2.targetScopeError("https://other.com/x"); msg != "" {
		t.Fatalf("未配置范围的任务不应被硬拦: %s", msg)
	}
}

// S0：写回锚点只能落在本任务自有资产上；其他任务的资产必须拒绝。
func TestScopeGuardErrorRejectsForeignAsset(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	own, err := d.CreateTask("scope-s0-own", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	other, err := d.CreateTask("scope-s0-other", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(own.ID); _ = d.DeleteTask(other.ID) })

	as := d.Assets()
	ownAsset, err := as.UpsertRootDomain(db.UpsertRootDomainReq{Domain: "own-scope-s0.example", TaskID: own.ID})
	if err != nil {
		t.Fatal(err)
	}
	foreignAsset, err := as.UpsertRootDomain(db.UpsertRootDomainReq{Domain: "foreign-scope-s0.example", TaskID: other.ID})
	if err != nil {
		t.Fatal(err)
	}

	ts := NewToolSet(nil, "worker")
	ts.SetTaskID(own.ID)
	ts.SetAssetStore(as, d.Companies())
	if msg := ts.scopeGuardError([]int64{ownAsset}); msg != "" {
		t.Fatalf("自有资产应放行: %s", msg)
	}
	if msg := ts.scopeGuardError([]int64{foreignAsset}); msg == "" {
		t.Fatal("其他任务的资产必须拒绝写回")
	}
}

// goals 拆解直接来自用户任务描述：scopeSource=manual 时范围直接 approved，
// 不能像普通 Agent 申请一样卡在 pending。
func TestAddTaskScopeManualSourceIsApproved(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("scope-goals-manual", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })

	ts := NewToolSet(nil, "goals")
	ts.SetTaskID(task.ID)
	ts.SetAssetStore(d.Assets(), d.Companies())
	ts.scopeSource = "manual"

	res, err := ts.addTaskScope().Call(t.Context(), json.RawMessage(`{"kind":"root_domain","value":"goals-manual.example","reason":"task description"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("addTaskScope: %v %s", err, res.Flatten())
	}
	rows, err := d.Assets().ListTaskScope(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rows {
		if r.Domain == "goals-manual.example" {
			found = true
			if r.State != db.StateScopeApproved {
				t.Fatalf("goals scope state=%q, want approved", r.State)
			}
		}
	}
	if !found {
		t.Fatal("goals scope row missing")
	}
}

// S0：insert_assets 在写入前过拦截闸门，命中规则的坐标不落库。
func TestInsertAssetsBlockedByInterceptBeforeWrite(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("scope-s0-insert", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })

	const pattern = ".s0-insert-block.example"
	if _, err := d.Exec(`INSERT INTO asset_intercept_rules(enabled, kind, pattern, note, builtin)
VALUES (true, 'fuzzy_domain', $1, 'scope s0 test', false)`, pattern); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM asset_intercept_rules WHERE pattern=$1 AND builtin=false`, pattern)
		_, _ = d.Exec(`DELETE FROM assets WHERE domain LIKE $1`, "%"+pattern)
	})

	ts := NewToolSet(nil, "worker")
	ts.SetTaskID(task.ID)
	ts.SetAssetStore(d.Assets(), d.Companies())

	out := callInsertAssets(t, ts, map[string]any{
		"assets": []any{map[string]any{"type": "root_domain", "domain": "portal" + pattern}},
	})
	errs, _ := out["errors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("命中拦截规则应返回一条错误，got %v", out)
	}
	var cnt int
	if err := d.QueryRow(`SELECT COUNT(*) FROM assets WHERE domain=$1`, "portal"+pattern).Scan(&cnt); err != nil {
		t.Fatal(err)
	}
	if cnt != 0 {
		t.Fatal("被拦截的资产不应落库")
	}
}
