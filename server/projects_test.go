package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/c1ayooo/4zreco/db"
)

// newProjectTestServer 起一个带真 PG 的 Server 并返回带鉴权的 HTTP 助手。
// 与 TestMgmtAPI 同一套脚手架。
func newProjectTestServer(t *testing.T) (*Server, func(method, path string, body any) (int, map[string]any)) {
	t.Helper()
	m, err := NewManager(testDir(t), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	if m.pg == nil {
		t.Skip("postgres unavailable — skipping")
	}
	s := newTestServer(t, context.Background(), m, testDir(t), testDir(t), testDir(t))
	h := s.Handler()
	token, err := s.issueSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path string, body any) (int, map[string]any) {
		var r *http.Request
		if body != nil {
			b, _ := json.Marshal(body)
			r = httptest.NewRequest(method, path, bytes.NewReader(b))
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		r.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	return s, do
}

// doRetry retries on 5xx (transient DB conflicts from parallel test packages).
func doProjectRetry(do func(method, path string, body any) (int, map[string]any), method, path string, body any) (int, map[string]any) {
	var code int
	var out map[string]any
	for i := 0; i < 5; i++ {
		code, out = do(method, path, body)
		if code < 500 {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	return code, out
}

// GET /api/tasks?project_id=N 只返回挂该项目的任务；挂项目走 POST /api/tasks 的
// project_id（创建时定），未挂项目的任务必须被过滤掉。
func TestListTasksFiltersByProject(t *testing.T) {
	_, do := newProjectTestServer(t)

	code, out := doProjectRetry(do, "POST", "/api/projects", map[string]string{"name": "过滤测试项目"})
	if code != http.StatusCreated {
		t.Fatalf("create project: %d (%v)", code, out)
	}
	projectID := int64(out["id"].(float64))
	defer func() { _ = newProjectTestServerPG(t).Projects().DeleteProject(projectID) }()

	code, out = doProjectRetry(do, "POST", "/api/tasks", map[string]any{"description": "挂项目", "goal": "g", "project_id": projectID})
	if code != http.StatusCreated {
		t.Fatalf("create attached task: %d (%v)", code, out)
	}
	idAttached, _ := out["id"].(string)
	// 新契约：部署里已有项目后，不挂项目的直建请求必须被 400 拒绝（关掉绕过口子）。
	code, out = doProjectRetry(do, "POST", "/api/tasks", map[string]string{"description": "不挂项目", "goal": "g"})
	if code != http.StatusBadRequest {
		t.Fatalf("create bare task with projects present: %d (%v), want 400", code, out)
	}
	defer func() {
		if n, err := strconv.ParseInt(idAttached, 10, 64); err == nil {
			_ = newProjectTestServerPG(t).DeleteTask(n)
		}
	}()

	code, out = doProjectRetry(do, "GET", "/api/tasks?project_id="+strconv.FormatInt(projectID, 10), nil)
	if code != http.StatusOK {
		t.Fatalf("list filtered: %d (%v)", code, out)
	}
	taskIDs := func(body map[string]any) map[string]float64 {
		ids := map[string]float64{}
		rows, _ := body["tasks"].([]any)
		for _, raw := range rows {
			task, _ := raw.(map[string]any)
			id, _ := task["id"].(string)
			pid, _ := task["project_id"].(float64)
			ids[id] = pid
		}
		return ids
	}
	filtered := taskIDs(out)
	if len(filtered) != 1 {
		t.Fatalf("expected exactly the attached task, got %v (project=%d)", filtered, projectID)
	}
	if _, ok := filtered[idAttached]; !ok {
		t.Fatalf("attached task %s missing from filtered list: %v", idAttached, filtered)
	}
	if pid := filtered[idAttached]; pid != float64(projectID) {
		t.Fatalf("attached task project_id=%v, want %d", pid, projectID)
	}

	code, out = doProjectRetry(do, "GET", "/api/tasks", nil)
	if code != http.StatusOK {
		t.Fatalf("list unfiltered: %d (%v)", code, out)
	}
	unfiltered := taskIDs(out)
	if _, ok := unfiltered[idAttached]; !ok {
		t.Fatalf("attached task missing from unfiltered list")
	}
}

// newProjectTestServerPG gives the deferred cleanups direct PG access without
// spinning up another Server.
func newProjectTestServerPG(t *testing.T) *db.DB {
	t.Helper()
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skip("test postgres not configured")
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() }) // 修复：测试池此前只开不关，server 包连接耗尽（53300）的根因
	t.Cleanup(func() { _ = pg.Close() })
	return pg
}

// createBareTaskDirectly 用 DB 层直建一个未挂项目的任务（绕过 HTTP 闸门）：
// 新契约下 API 已拒绝 bare 创建，但「未挂项目任务」的过滤/级联语义仍要有
// 存量样本才能验证——这正是老部署兼容路径的形态。
func createBareTaskDirectly(t *testing.T, pg *db.DB, description string) string {
	t.Helper()
	task, err := pg.CreateTaskWithOptions(description, "g", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return strconv.FormatInt(task.ID, 10)
}

// PATCH /api/conversations/{id} 的归属口径：对话只绑任务，项目经任务传递——绑定
// 任务自动对齐到任务所属项目；解绑任务（task_id=0）且未显式给项目时，项目归属
// 一并解除，不留孤儿归属。
func TestConversationTaskBindingAlignsAndClearsProject(t *testing.T) {
	s, do := newProjectTestServer(t)
	pg := s.m.pg
	conv, err := pg.CreateConversation("auto", "task binding project test", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pg.Exec(`DELETE FROM conversations WHERE id=$1`, conv.ID) })

	code, out := doProjectRetry(do, "POST", "/api/projects", map[string]string{"name": "绑定对齐测试项目"})
	if code != http.StatusCreated {
		t.Fatalf("create project: %d (%v)", code, out)
	}
	projectID := int64(out["id"].(float64))
	code, out = doProjectRetry(do, "POST", "/api/tasks", map[string]any{"description": "绑定对齐测试任务", "goal": "g", "project_id": projectID})
	if code != http.StatusCreated {
		t.Fatalf("create task: %d (%v)", code, out)
	}
	taskID, _ := out["id"].(string)
	t.Cleanup(func() {
		if n, err := strconv.ParseInt(taskID, 10, 64); err == nil {
			_ = pg.DeleteTask(n)
		}
		_ = pg.Projects().DeleteProject(projectID)
	})

	patch := func(t *testing.T, body string) map[string]any {
		t.Helper()
		r := httptest.NewRequest(http.MethodPatch, "/api/conversations/"+strconv.FormatInt(conv.ID, 10), bytes.NewReader([]byte(body)))
		r.SetPathValue("id", strconv.FormatInt(conv.ID, 10))
		w := httptest.NewRecorder()
		s.pgRenameConversation(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("patch %s: status=%d body=%s", body, w.Code, w.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	projectIDOf := func(t *testing.T) float64 {
		t.Helper()
		got, err := pg.GetConversation(conv.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.ProjectID == nil {
			return 0
		}
		return float64(*got.ProjectID)
	}

	// 绑定任务（只发 task_id）→ 项目自动对齐到任务所属项目。
	out = patch(t, `{"task_id": `+taskID+`}`)
	if id, _ := out["task_id"].(float64); id != float64(mustParseInt(t, taskID)) {
		t.Fatalf("task_id=%v, want %s", out["task_id"], taskID)
	}
	if got := projectIDOf(t); got != float64(projectID) {
		t.Fatalf("after bind project_id=%v, want %d", got, projectID)
	}

	// 解绑任务（只发 task_id=0）→ 项目归属一并解除。
	patch(t, `{"task_id": 0}`)
	if got := projectIDOf(t); got != 0 {
		t.Fatalf("after unbind project_id=%v, want 0", got)
	}
}

func mustParseInt(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// DELETE /api/projects/{id} 随项目一并删除挂载的任务与对话。未挂项目的任务必须
// 存活；归档冷任务不在级联范围（ProjectLiveTaskIDs 已排除）。
func TestDeleteProjectDeletesAttachedTasksAndConversations(t *testing.T) {
	_, do := newProjectTestServer(t)

	code, out := doProjectRetry(do, "POST", "/api/projects", map[string]string{"name": "级联删除测试项目"})
	if code != http.StatusCreated {
		t.Fatalf("create project: %d (%v)", code, out)
	}
	projectID := int64(out["id"].(float64))

	code, out = doProjectRetry(do, "POST", "/api/tasks", map[string]any{"description": "挂项目任务", "goal": "g", "project_id": projectID})
	if code != http.StatusCreated {
		t.Fatalf("create attached task: %d (%v)", code, out)
	}
	idAttached, _ := out["id"].(string)
	// bare（未挂项目）样本走 DB 直建：API 闸门已在「有项目部署」下拒绝 bare 创建，
	// 但老部署兼容路径仍可能存在这种行——项目删除必须放过它们。
	pgDirect := newProjectTestServerPG(t)
	idBare := createBareTaskDirectly(t, pgDirect, "不挂项目任务（DB 直建）")
	// 兜底清理：项目删除失败时任务仍在，别把测试库留脏。
	defer func() {
		for _, id := range []string{idAttached, idBare} {
			if n, err := strconv.ParseInt(id, 10, 64); err == nil {
				_ = newProjectTestServerPG(t).DeleteTask(n)
			}
		}
		_ = newProjectTestServerPG(t).Projects().DeleteProject(projectID)
	}()

	code, out = doProjectRetry(do, "POST", "/api/conversations", map[string]string{"agent_key": "auto", "title": "挂项目对话"})
	if code != http.StatusOK {
		t.Fatalf("create conversation: %d (%v)", code, out)
	}
	convID := int64(out["id"].(float64))
	code, out = doProjectRetry(do, "PATCH", "/api/conversations/"+strconv.FormatInt(convID, 10), map[string]any{"project_id": projectID})
	if code != http.StatusOK {
		t.Fatalf("attach conversation: %d (%v)", code, out)
	}

	code, out = doProjectRetry(do, "DELETE", "/api/projects/"+strconv.FormatInt(projectID, 10), nil)
	if code != http.StatusOK {
		t.Fatalf("delete project: %d (%v)", code, out)
	}
	if n := out["tasks_deleted"].(float64); n != 1 {
		t.Fatalf("tasks_deleted=%v, want 1", out["tasks_deleted"])
	}
	if n := out["conversations_deleted"].(float64); n != 1 {
		t.Fatalf("conversations_deleted=%v, want 1", out["conversations_deleted"])
	}

	code, out = doProjectRetry(do, "GET", "/api/tasks", nil)
	if code != http.StatusOK {
		t.Fatalf("list tasks after delete: %d (%v)", code, out)
	}
	ids := map[string]bool{}
	tasks, _ := out["tasks"].([]any)
	for _, raw := range tasks {
		task, _ := raw.(map[string]any)
		id, _ := task["id"].(string)
		ids[id] = true
	}
	if ids[idAttached] {
		t.Fatalf("attached task %s survived project deletion", idAttached)
	}
	// bare 任务的存活改在 DB 层断言：它不注册进 Manager 内存，/api/tasks 本来
	// 就不会返回它（listTasks 走 s.m.List()）。
	var bareExists int
	if err := pgDirect.QueryRow(`SELECT count(*) FROM tasks WHERE id=$1`, idBare).Scan(&bareExists); err != nil {
		t.Fatal(err)
	}
	if bareExists != 1 {
		t.Fatalf("bare task %s must survive project deletion (DB row gone)", idBare)
	}

	code, out = doProjectRetry(do, "GET", "/api/conversations", nil)
	if code != http.StatusOK {
		t.Fatalf("list conversations after delete: %d (%v)", code, out)
	}
	convs, _ := out["conversations"].([]any)
	for _, raw := range convs {
		conv, _ := raw.(map[string]any)
		if id := conv["id"].(float64); int64(id) == convID {
			t.Fatalf("attached conversation %d survived project deletion", convID)
		}
	}
}
