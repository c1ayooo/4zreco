package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/c1ayooo/4zreco/db"
)

// Agent 自主管理范围（scope_auto_approve 下放）：能列出自己添加的行、撤回它们；
// 运营者/系统行不可删。
func TestListAndRemoveTaskScopeTools(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("scope-tools", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	as := d.Assets()
	as.SetScopeAutoApprove(func() string { return db.ScopeAutoApproveOff })
	if _, err := as.AddAgentScope(task.ID, "root_domain", "agent-owned.example", "agent", "agent"); err != nil {
		t.Fatal(err)
	}
	if _, err := as.AddAgentScope(task.ID, "root_domain", "operator-owned.example", "manual", "manual"); err != nil {
		t.Fatal(err)
	}

	ts := NewToolSet(nil, "planner")
	ts.SetTaskID(task.ID)
	ts.SetAssetStore(as, d.Companies())

	res, err := ts.listTaskScope().Call(t.Context(), json.RawMessage(`{}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("list: %v %s", err, res.Flatten())
	}
	var listed struct {
		Scopes []struct {
			Value     string `json:"value"`
			Source    string `json:"source"`
			Removable bool   `json:"removable"`
		} `json:"scopes"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &listed); err != nil {
		t.Fatalf("list json: %v %s", err, res.Flatten())
	}
	rem := map[string]bool{}
	for _, s := range listed.Scopes {
		rem[s.Value] = s.Removable
	}
	if !rem["agent-owned.example"] || rem["operator-owned.example"] {
		t.Fatalf("removable flags wrong: %+v", rem)
	}

	// 运营者行必须拒绝。
	res, err = ts.removeTaskScope().Call(t.Context(), json.RawMessage(`{"kind":"root_domain","value":"operator-owned.example","reason":"test"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("remove manual: %v %s", err, res.Flatten())
	}
	if !strings.Contains(res.Flatten(), "refused") {
		t.Fatalf("manual scope must be refused: %s", res.Flatten())
	}

	// Agent 行可以删除。
	res, err = ts.removeTaskScope().Call(t.Context(), json.RawMessage(`{"kind":"root_domain","value":"agent-owned.example","reason":"over-broad"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("remove agent: %v %s", err, res.Flatten())
	}
	if !strings.Contains(res.Flatten(), `"removed_count":1`) {
		t.Fatalf("agent scope should be removed: %s", res.Flatten())
	}
	rows, err := as.ListTaskScope(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Domain == "agent-owned.example" {
			t.Fatalf("scope still present: %+v", rows)
		}
	}
}

// scope_auto_approve=all（公开版默认，与内部版一致）：Agent 通过 add_task_scope
// 申请后立即 approved，不再需要人工逐条批准。
func TestAddTaskScopeAutoApprovedUnderAllPolicy(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("scope-all", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	as := d.Assets()
	as.SetScopeAutoApprove(func() string { return db.ScopeAutoApproveAll })

	ts := NewToolSet(nil, "planner")
	ts.SetTaskID(task.ID)
	ts.SetAssetStore(as, d.Companies())
	res, err := ts.addTaskScope().Call(t.Context(),
		json.RawMessage(`{"kind":"root_domain","value":"auto-allowed.example","reason":"authorized demo"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("add: %v %s", err, res.Flatten())
	}
	if !strings.Contains(res.Flatten(), `"state":"approved"`) {
		t.Fatalf("all 策略应直接批准: %s", res.Flatten())
	}
	if strings.Contains(res.Flatten(), "approval_pending") {
		t.Fatalf("all 策略不应再返回待批: %s", res.Flatten())
	}
}
