package agent

import "testing"

// S2 闸 4：请求前范围拦截要记一笔账，供 planner 纠偏。
func TestHTTPScopeBlockRecordsViolation(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("scope-s2-http", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	as := d.Assets()
	if _, err := as.AddAgentScope(task.ID, "root_domain", "in-s2-http.example", "test", "manual"); err != nil {
		t.Fatal(err)
	}
	ts := NewToolSet(nil, "worker")
	ts.SetTaskID(task.ID)
	ts.SetAssetStore(as, d.Companies())
	if msg := ts.targetScopeError("https://outside-s2-http.example/x"); msg == "" {
		t.Fatal("expected out-of-scope block")
	}
	rows, err := as.ListScopeViolations(task.ID, 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("violations=%+v err=%v", rows, err)
	}
	if rows[0].Kind != "http_scope" || rows[0].Target != "outside-s2-http.example" {
		t.Fatalf("unexpected violation: %+v", rows[0])
	}
}
