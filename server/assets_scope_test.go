package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/c1ayooo/4zreco/db"
)

func TestCompanyScopeInputsAcceptStructuredAndLegacyRules(t *testing.T) {
	var inputs companyScopeInputs
	if err := json.Unmarshal([]byte(`[
		"example.com",
		{"kind":"icp","value":"京 ICP备 123号"},
		{"kind":"keyword","value":"Acme Security"}
	]`), &inputs); err != nil {
		t.Fatal(err)
	}
	if len(inputs) != 3 {
		t.Fatalf("input count=%d want 3", len(inputs))
	}
	if inputs[0].Kind != "" || inputs[0].Value != "example.com" {
		t.Fatalf("legacy rule changed: %+v", inputs[0])
	}
	if inputs[1].Kind != "icp" || inputs[2].Kind != "keyword" {
		t.Fatalf("structured rules changed: %+v", inputs)
	}
}

func TestCreateCompanyRejectsNormalizedDuplicateWithoutChangingScope(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	t.Cleanup(func() { if m != nil { _ = m.Close() } }) // 修复：Manager 池此前不关，server 包 53300 的另一半根因
	defer m.Close()

	stamp := time.Now().UnixNano()
	name := fmt.Sprintf("HTTP Strict Company %d", stamp)
	companyID, _, _, _, _, err := m.pg.Companies().CreateCompanyWithScope(name, "", []db.ScopeInput{
		{Kind: "domain", Value: fmt.Sprintf("existing-%d.example", stamp)},
	}, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.pg.Companies().DeleteCompany(companyID) }()

	s := &Server{m: m}
	body, err := json.Marshal(map[string]any{
		"name":  "  " + name + "  ",
		"scope": []map[string]string{{"kind": "domain", "value": fmt.Sprintf("new-%d.example", stamp)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/companies", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	s.createCompany(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate create status=%d body=%s", rec.Code, rec.Body.String())
	}
	scope, err := m.pg.Companies().GetScope(companyID)
	if err != nil {
		t.Fatal(err)
	}
	if len(scope) != 1 || scope[0].Domain != fmt.Sprintf("existing-%d.example", stamp) {
		t.Fatalf("duplicate HTTP create changed existing scope: %+v", scope)
	}
}

func TestDeleteCompanyRefreshesLiveTaskCompanyIDs(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	t.Cleanup(func() { if m != nil { _ = m.Close() } }) // 修复：Manager 池此前不关，server 包 53300 的另一半根因
	defer m.Close()

	companyID, _, err := m.pg.Companies().UpsertCompany(
		fmt.Sprintf("Delete Company DTO %d", time.Now().UnixNano()), "",
	)
	if err != nil {
		t.Fatal(err)
	}
	task, err := m.CreateTaskWithOptions("company deletion dto", "goal", db.TaskCreateOptions{
		CompanyIDs: []int64{companyID},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) }()

	s := &Server{m: m}
	req := httptest.NewRequest(http.MethodDelete, "/api/companies/1", bytes.NewBufferString(`{}`))
	req.SetPathValue("id", i64s(companyID))
	rec := httptest.NewRecorder()
	s.deleteCompany(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete company status=%d body=%s", rec.Code, rec.Body.String())
	}
	if dto := taskDTO(task, "created"); len(dto.CompanyIDs) != 0 {
		t.Fatalf("live task DTO retained deleted company: %+v", dto.CompanyIDs)
	}
	persisted, err := m.pg.GetTask(mustTaskID(t, task.ID))
	if err != nil {
		t.Fatal(err)
	}
	if persisted == nil || len(persisted.CompanyIDs) != 0 {
		t.Fatalf("persisted task retained deleted company: %+v", persisted)
	}
}

func TestCompanyScopeHTTPErrorClassificationAndBounds(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	t.Cleanup(func() { if m != nil { _ = m.Close() } }) // 修复：Manager 池此前不关，server 包 53300 的另一半根因
	defer m.Close()
	s := &Server{m: m}

	t.Run("missing company is 404", func(t *testing.T) {
		body := bytes.NewBufferString(`{"scope":[]}`)
		req := httptest.NewRequest(http.MethodPost, "/api/companies/999999999/scope", body)
		req.SetPathValue("id", "999999999")
		rec := httptest.NewRecorder()
		s.addCompanyScope(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("oversized Unicode scope is 400", func(t *testing.T) {
		body, err := json.Marshal(map[string]any{
			"name": "Oversized Scope",
			"scope": []map[string]string{{
				"kind": "keyword", "value": strings.Repeat("界", db.MaxCompanyScopeRawRunes+1),
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/companies", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		s.createCompany(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("scope rule count is unbounded", func(t *testing.T) {
		scope := make([]map[string]string, 300)
		for i := range scope {
			scope[i] = map[string]string{"kind": "keyword", "value": fmt.Sprintf("unbounded-%d-%d", time.Now().UnixNano(), i)}
		}
		body, err := json.Marshal(map[string]any{"name": fmt.Sprintf("Unbounded Scope %d", time.Now().UnixNano()), "scope": scope})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/companies", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		s.createCompany(rec, req)
		var created struct {
			ID    int64 `json:"id"`
			Added int   `json:"scope_added"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &created)
		defer func() { _ = m.pg.Companies().DeleteCompany(created.ID) }()
		if rec.Code != http.StatusCreated {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if created.Added != len(scope) {
			t.Fatalf("scope_added=%d want=%d", created.Added, len(scope))
		}
	})

	t.Run("oversized request body is 413", func(t *testing.T) {
		body := `{"name":"` + strings.Repeat("x", maxCompanyMutationBodyBytes+1) + `"}`
		req := httptest.NewRequest(http.MethodPost, "/api/companies", strings.NewReader(body))
		rec := httptest.NewRecorder()
		s.createCompany(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestListAssetsClassifiesValidationAndDatabaseErrors(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	t.Cleanup(func() { if m != nil { _ = m.Close() } }) // 修复：Manager 池此前不关，server 包 53300 的另一半根因
	defer m.Close()
	s := &Server{m: m}

	req := httptest.NewRequest(http.MethodGet, "/api/assets?dsl=(", nil)
	rec := httptest.NewRecorder()
	s.listAssets(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid DSL status=%d body=%s", rec.Code, rec.Body.String())
	}

	if err := m.pg.Close(); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/assets?type=root_domain", nil)
	rec = httptest.NewRecorder()
	s.listAssets(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("database failure status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeleteCompanyRejectsBadJSONAndReportsMissing(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	t.Cleanup(func() { if m != nil { _ = m.Close() } }) // 修复：Manager 池此前不关，server 包 53300 的另一半根因
	defer m.Close()
	s := &Server{m: m}

	companyID, _, err := m.pg.Companies().UpsertCompany(
		fmt.Sprintf("Delete JSON Company %d", time.Now().UnixNano()), "",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.pg.Companies().DeleteCompany(companyID) }()

	for _, body := range []string{`{"delete_assets":`, `{}` + `{}`} {
		req := httptest.NewRequest(http.MethodDelete, "/api/companies/1", strings.NewReader(body))
		req.SetPathValue("id", i64s(companyID))
		rec := httptest.NewRecorder()
		s.deleteCompany(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body=%q status=%d response=%s", body, rec.Code, rec.Body.String())
		}
		company, err := m.pg.Companies().GetCompany(companyID)
		if err != nil || company == nil {
			t.Fatalf("bad JSON deleted company: company=%v err=%v", company, err)
		}
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/companies/999999999", nil)
	req.SetPathValue("id", "999999999")
	rec := httptest.NewRecorder()
	s.deleteCompany(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing delete status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCompanyScopeSystemFailureIsHTTP500(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	t.Cleanup(func() { if m != nil { _ = m.Close() } }) // 修复：Manager 池此前不关，server 包 53300 的另一半根因
	defer m.Close()
	s := &Server{m: m}
	if err := m.pg.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/companies/1/scope", bytes.NewBufferString(`{"scope":[]}`))
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()
	s.addCompanyScope(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// S1：任务范围审批端点只允许 pending 行流转，并把 404/409 区分开。
func TestTaskScopeApprovalHTTP(t *testing.T) {
	m, err := NewManager(tempDir(t), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()

	stamp := time.Now().UnixNano()
	task, err := m.CreateTaskWithOptions("scope approval http", "goal", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) }()
	taskID := mustTaskID(t, task.ID)
	as := m.Assets()

	pending, err := as.AddAgentScope(taskID, "root_domain", fmt.Sprintf("approve-%d.example", stamp), "test", "agent")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{m: m}
	call := func(action string, sid int64) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/tasks/x/scope/y/"+action, nil)
		req.SetPathValue("id", i64s(taskID))
		req.SetPathValue("sid", i64s(sid))
		rec := httptest.NewRecorder()
		if action == "approve" {
			s.taskScopeApprove(rec, req)
		} else {
			s.taskScopeReject(rec, req)
		}
		return rec
	}

	if rec := call("approve", pending.ID); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"approved"`) {
		t.Fatalf("approve status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 已批准再次审批 → 409
	if rec := call("reject", pending.ID); rec.Code != http.StatusConflict {
		t.Fatalf("repeat review status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 不存在的 id → 404
	if rec := call("approve", 999999999); rec.Code != http.StatusNotFound {
		t.Fatalf("missing scope status=%d body=%s", rec.Code, rec.Body.String())
	}

	rejectable, err := as.AddAgentScope(taskID, "root_domain", fmt.Sprintf("reject-%d.example", stamp), "test", "agent")
	if err != nil {
		t.Fatal(err)
	}
	if rec := call("reject", rejectable.ID); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"rejected"`) {
		t.Fatalf("reject status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// S1b：企业范围审批端点，404/409 与任务范围审批同口径。
func TestCompanyScopeApprovalHTTP(t *testing.T) {
	m, err := NewManager(tempDir(t), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()

	cs := m.pg.Companies()
	companyID, _, err := cs.UpsertCompany(fmt.Sprintf("审批企业-%d", time.Now().UnixNano()), "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.DeleteCompany(companyID) }()
	added, _, invalid, errs, err := cs.AddScopeInputsPending(companyID, []db.ScopeInput{
		{Kind: "domain", Value: fmt.Sprintf("company-approve-%d.example", time.Now().UnixNano())},
	}, "test")
	if err != nil || added != 1 || invalid != 0 {
		t.Fatalf("pending add: added=%d invalid=%d errs=%v err=%v", added, invalid, errs, err)
	}
	rules, err := cs.GetScope(companyID)
	if err != nil || len(rules) != 1 {
		t.Fatalf("scope: %+v err=%v", rules, err)
	}
	s := &Server{m: m}
	call := func(action string, sid int64) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/companies/x/scope/y/"+action, nil)
		req.SetPathValue("id", i64s(companyID))
		req.SetPathValue("sid", i64s(sid))
		rec := httptest.NewRecorder()
		if action == "approve" {
			s.companyScopeApprove(rec, req)
		} else {
			s.companyScopeReject(rec, req)
		}
		return rec
	}
	if rec := call("approve", rules[0].ID); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"approved"`) {
		t.Fatalf("approve status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := call("reject", rules[0].ID); rec.Code != http.StatusConflict {
		t.Fatalf("repeat review status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := call("approve", 999999999); rec.Code != http.StatusNotFound {
		t.Fatalf("missing scope status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// S2 闸 4：越界记账列表端点。
func TestTaskScopeViolationsHTTP(t *testing.T) {
	m, err := NewManager(tempDir(t), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	task, err := m.CreateTaskWithOptions("scope violations http", "goal", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) }()
	taskID := mustTaskID(t, task.ID)
	if err := m.Assets().RecordScopeViolation(context.Background(), taskID, db.ScopeViolationHTTP, "outside.example", 0, "not in scope"); err != nil {
		t.Fatal(err)
	}
	s := &Server{m: m}
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/x/scope-violations", nil)
	req.SetPathValue("id", i64s(taskID))
	rec := httptest.NewRecorder()
	s.taskScopeViolations(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"count_24h":1`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// S1b：隔离区列表/丢弃端点。
func TestTaskQuarantineHTTP(t *testing.T) {
	m, err := NewManager(tempDir(t), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	task, err := m.CreateTaskWithOptions("quarantine http", "goal", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) }()
	taskID := mustTaskID(t, task.ID)
	as := m.Assets()
	assetID, err := as.UpsertRootDomain(db.UpsertRootDomainReq{Domain: fmt.Sprintf("quarantine-%d.example", time.Now().UnixNano())})
	if err != nil {
		t.Fatal(err)
	}
	if err := as.AddAssetQuarantine(taskID, assetID, "insert_assets", "outside"); err != nil {
		t.Fatal(err)
	}
	s := &Server{m: m}
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/x/quarantine", nil)
	req.SetPathValue("id", i64s(taskID))
	rec := httptest.NewRecorder()
	s.taskQuarantineList(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"asset_label"`) {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Quarantine []db.TaskAssetQuarantine `json:"quarantine"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Quarantine) != 1 {
		t.Fatalf("list body=%s err=%v", rec.Body.String(), err)
	}
	req = httptest.NewRequest(http.MethodDelete, "/api/tasks/x/quarantine/y", nil)
	req.SetPathValue("id", i64s(taskID))
	req.SetPathValue("qid", i64s(body.Quarantine[0].ID))
	rec = httptest.NewRecorder()
	s.taskQuarantineDelete(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 再删同一条 → 404
	req = httptest.NewRequest(http.MethodDelete, "/api/tasks/x/quarantine/y", nil)
	req.SetPathValue("id", i64s(taskID))
	req.SetPathValue("qid", i64s(body.Quarantine[0].ID))
	rec = httptest.NewRecorder()
	s.taskQuarantineDelete(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("repeat delete status=%d", rec.Code)
	}
}
