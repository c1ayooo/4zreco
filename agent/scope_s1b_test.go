package agent

import (
	"testing"

	"github.com/c1ayooo/4zreco/db"
)

// S1b：insert_assets 只把已批准范围内的资产挂到任务；越界资产登记为全局资产并隔离。
func TestInsertAssetsQuarantinesOutOfScope(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("scope-s1b-insert", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	as := d.Assets()
	if _, err := as.RegisterTaskAssetScopes(task.ID, []db.ScopeInput{{Kind: "domain", Value: "insert-s1b.example"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM assets WHERE domain IN ('api.insert-s1b.example','insert-s1b.example','outside-s1b.example')`)
	})

	ts := NewToolSet(nil, "worker")
	ts.SetTaskID(task.ID)
	ts.SetAssetStore(as, d.Companies())
	out := callInsertAssets(t, ts, map[string]any{
		"assets": []any{
			map[string]any{"type": "subdomain", "domain": "api.insert-s1b.example", "record_type": "A", "record_value": []string{"10.91.0.5"}},
			map[string]any{"type": "root_domain", "domain": "outside-s1b.example"},
		},
	})
	if q, _ := out["quarantined"].(float64); q != 1 {
		t.Fatalf("quarantined=%v out=%v", out["quarantined"], out)
	}

	var inLink, outLink bool
	if err := d.QueryRow(`SELECT $1 = ANY(task_ids) FROM assets WHERE domain='api.insert-s1b.example'`, task.ID).Scan(&inLink); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(`SELECT $1 = ANY(task_ids) FROM assets WHERE domain='outside-s1b.example'`, task.ID).Scan(&outLink); err != nil {
		t.Fatal(err)
	}
	if !inLink || outLink {
		t.Fatalf("task link in=%v out=%v", inLink, outLink)
	}
	rows, err := as.ListAssetQuarantine(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rows {
		if r.AssetLabel == "outside-s1b.example" {
			found = true
		}
	}
	if !found {
		t.Fatalf("quarantine missing: %+v", rows)
	}
	vs, err := as.ListScopeViolations(task.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	recorded := false
	for _, v := range vs {
		if v.Kind == db.ScopeViolationQuarantine {
			recorded = true
		}
	}
	if !recorded {
		t.Fatalf("quarantine violation not recorded: %+v", vs)
	}
}
