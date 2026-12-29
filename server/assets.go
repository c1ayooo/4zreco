package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/c1ayooo/4zreco/db"
	"github.com/c1ayooo/4zreco/honeyguard"
)

// companyScopeInputs accepts both the new [{kind,value}] contract and the
// historical ["example.com","203.0.113.10"] contract.
type companyScopeInputs []db.ScopeInput

const maxCompanyMutationBodyBytes = 2 << 20

func decodeCompanyMutationRequest(w http.ResponseWriter, r *http.Request, value any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxCompanyMutationBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(value); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "请求正文过大")
		} else {
			writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		}
		return false
	}
	return true
}

func (items *companyScopeInputs) UnmarshalJSON(data []byte) error {
	var rawItems []json.RawMessage
	if err := json.Unmarshal(data, &rawItems); err != nil {
		return err
	}
	out := make([]db.ScopeInput, 0, len(rawItems))
	for i, raw := range rawItems {
		var legacy string
		if err := json.Unmarshal(raw, &legacy); err == nil {
			out = append(out, db.ScopeInput{Value: legacy})
			continue
		}
		var structured db.ScopeInput
		if err := json.Unmarshal(raw, &structured); err != nil {
			return fmt.Errorf("scope[%d] must be a string or {kind,value}", i)
		}
		out = append(out, structured)
	}
	*items = out
	return nil
}

// assetStore returns the asset store.
func (s *Server) assetStore() *db.AssetStore {
	if s.m.pg == nil {
		return nil
	}
	return s.m.pg.Assets()
}

// companyStore returns the company store.
func (s *Server) companyStore() *db.CompanyStore {
	if s.m.pg == nil {
		return nil
	}
	return s.m.pg.Companies()
}

// =====================================================================
// GET /api/companies
// =====================================================================

func (s *Server) listCompanies(w http.ResponseWriter, r *http.Request) {
	cs := s.companyStore()
	if cs == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	companies, err := cs.ListCompanies()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, companies)
}

// =====================================================================
// POST /api/companies
// =====================================================================

func (s *Server) createCompany(w http.ResponseWriter, r *http.Request) {
	cs := s.companyStore()
	if cs == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	var req struct {
		Name  string             `json:"name"`
		Logo  string             `json:"logo"`
		Scope companyScopeInputs `json:"scope"`
	}
	if !decodeCompanyMutationRequest(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeErr(w, 400, "name required")
		return
	}
	if err := db.ValidateCompanyScopeInputBounds(req.Scope); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	id, added, skipped, invalid, scopeErrs, err := cs.CreateCompanyWithScope(req.Name, req.Logo, req.Scope, "api")
	if err != nil {
		if errors.Is(err, db.ErrCompanyNameConflict) {
			writeErr(w, http.StatusConflict, "企业名称已存在")
			return
		}
		var validationErr *db.CompanyScopeValidationError
		if errors.As(err, &validationErr) {
			writeErr(w, http.StatusBadRequest, validationErr.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := map[string]any{
		"id":            id,
		"created":       true,
		"scope_added":   added,
		"scope_skipped": skipped,
		"scope_invalid": invalid,
	}
	if len(scopeErrs) > 0 {
		out["scope_errors"] = scopeErrs
	}
	writeJSON(w, 201, out)
}

// =====================================================================
// GET /api/companies/{id}
// =====================================================================

func (s *Server) getCompany(w http.ResponseWriter, r *http.Request) {
	cs := s.companyStore()
	if cs == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid id")
		return
	}
	c, err := cs.GetCompany(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if c == nil {
		writeErr(w, 404, "company not found")
		return
	}
	scope, err := cs.GetScope(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"company": c, "scope": scope})
}

// =====================================================================
// POST /api/companies/{id}/scope
// =====================================================================

func (s *Server) addCompanyScope(w http.ResponseWriter, r *http.Request) {
	cs := s.companyStore()
	if cs == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid company id")
		return
	}
	var req struct {
		Scope  companyScopeInputs `json:"scope"`
		Reason string             `json:"reason"`
		Reset  bool               `json:"reset"` // if true, replace existing scope
	}
	if !decodeCompanyMutationRequest(w, r, &req) {
		return
	}
	if err := db.ValidateCompanyScopeInputBounds(req.Scope); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var added, skipped, invalid int
	var errs []string
	var mutationErr error
	if req.Reset {
		added, invalid, errs, mutationErr = cs.UpdateScopeInputsChecked(id, req.Scope, req.Reason)
	} else {
		added, skipped, invalid, errs, mutationErr = cs.AddScopeInputsChecked(id, req.Scope, req.Reason)
	}
	if mutationErr != nil {
		if errors.Is(mutationErr, db.ErrCompanyNotFound) {
			writeErr(w, http.StatusNotFound, "company not found")
			return
		}
		var validationErr *db.CompanyScopeValidationError
		if errors.As(mutationErr, &validationErr) {
			writeErr(w, http.StatusBadRequest, validationErr.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, mutationErr.Error())
		return
	}
	out := map[string]any{
		"added":   added,
		"skipped": skipped,
		"invalid": invalid,
	}
	if len(errs) > 0 {
		out["errors"] = errs
	}
	// Reported separately from errors: this is pre-existing bad data, not a fault
	// in the submitted rules, but the operator still has to see it or those assets
	// look like the IP/CIDR rules simply never match. A failure to build the
	// warning must not fail the scope write that already committed.
	if warning, err := cs.MalformedIPAssetWarning(); err == nil && warning != "" {
		out["warnings"] = []string{warning}
	}
	writeJSON(w, 200, out)
}

// S1b：企业范围审批（仅 pending 可流转）。批准后重算资产归属。
func (s *Server) companyScopeApprove(w http.ResponseWriter, r *http.Request) {
	s.companyScopeSetState(w, r, db.StateScopeApproved)
}

func (s *Server) companyScopeReject(w http.ResponseWriter, r *http.Request) {
	s.companyScopeSetState(w, r, db.StateScopeRejected)
}

func (s *Server) companyScopeSetState(w http.ResponseWriter, r *http.Request, state string) {
	if rejectMalformedActionBody(w, r) {
		return
	}
	cs := s.companyStore()
	if cs == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	companyID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid company id")
		return
	}
	scopeID, err := strconv.ParseInt(r.PathValue("sid"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid scope id")
		return
	}
	rule, err := cs.SetScopeState(companyID, scopeID, state, "operator")
	if errors.Is(err, db.ErrRecordNotFound) {
		writeErr(w, http.StatusNotFound, "company scope not found")
		return
	}
	if errors.Is(err, db.ErrCompanyScopeNotPending) {
		writeErr(w, http.StatusConflict, "该企业范围不在待审批状态（可能已批准或已拒绝）")
		return
	}
	if errors.Is(err, db.ErrCompanyNotFound) {
		writeErr(w, http.StatusNotFound, "company not found")
		return
	}
	if err != nil {
		writeInternalError(w, "api", err)
		return
	}
	writeJSON(w, 200, rule)
}

// =====================================================================
// DELETE /api/companies/{id}
// =====================================================================

func (s *Server) deleteCompany(w http.ResponseWriter, r *http.Request) {
	cs := s.companyStore()
	if cs == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid id")
		return
	}
	var req struct {
		DeleteAssets bool `json:"delete_assets"`
	}
	// The body is optional. Only an actual empty body is ignored; malformed or
	// trailing JSON is a client error.
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&req); err != nil {
		if !errors.Is(err, io.EOF) {
			writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
	} else {
		var trailing any
		if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
			if err == nil {
				writeErr(w, http.StatusBadRequest, "invalid JSON: multiple values")
			} else {
				writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			}
			return
		}
	}

	assetsDeleted, err := s.m.DeleteCompanyWithAssets(id, req.DeleteAssets)
	if err != nil {
		if errors.Is(err, db.ErrCompanyNotFound) {
			writeErr(w, http.StatusNotFound, "company not found")
			return
		}
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": 1, "assets_deleted": assetsDeleted})
}

// =====================================================================
// POST /api/companies/reattribute
// =====================================================================

func (s *Server) reattribute(w http.ResponseWriter, r *http.Request) {
	cs := s.companyStore()
	if cs == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	if err := cs.RecomputeAttribution(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// =====================================================================
// GET /api/assets
// =====================================================================

const (
	defaultAssetPageSize = 50
	maxAssetPageSize     = 200
)

func (s *Server) listAssets(w http.ResponseWriter, r *http.Request) {
	as := s.assetStore()
	if as == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	q := r.URL.Query()
	typ := q.Get("type")
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	if limit <= 0 {
		limit = defaultAssetPageSize
	} else if limit > maxAssetPageSize {
		limit = maxAssetPageSize
	}
	if offset < 0 {
		offset = 0
	}

	assets := []*db.Asset{}
	var err error
	// total is the full match count ignoring limit/offset. Count first so an offset
	// beyond the last row can return an empty page without an expensive scan.
	total := 0

	if dsl := q.Get("dsl"); dsl != "" {
		if err := db.ValidateDSL(dsl); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		// task_id scopes the DSL search to a task's assets (the task detail
		// "测试资产" search); project_id scopes it to the project's assets
		// (assets linked to at least one task of the project).
		taskID, _ := strconv.ParseInt(q.Get("task_id"), 10, 64)
		projectID, _ := strconv.ParseInt(q.Get("project_id"), 10, 64)
		total, err = as.CountDSL(dsl, typ, taskID, projectID)
		if err == nil && offset < total {
			assets, err = as.QueryDSL(dsl, typ, taskID, projectID, limit, offset)
		}
	} else {
		companyID, _ := strconv.ParseInt(q.Get("company_id"), 10, 64)
		taskID, _ := strconv.ParseInt(q.Get("task_id"), 10, 64)
		projectID, _ := strconv.ParseInt(q.Get("project_id"), 10, 64)
		switch {
		case companyID > 0:
			total, err = as.CountByCompany(companyID, typ)
			if err == nil && offset < total {
				assets, err = as.QueryByCompany(companyID, typ, limit, offset)
			}
		case taskID > 0:
			total, err = as.CountByTask(taskID, typ)
			if err == nil && offset < total {
				assets, err = as.QueryByTask(taskID, typ, limit, offset)
			}
		case projectID > 0:
			if typ == "" {
				typ = "root_domain"
			}
			total, err = as.CountByProject(projectID, typ)
			if err == nil && offset < total {
				assets, err = as.QueryByProject(projectID, typ, limit, offset)
			}
		default:
			if typ == "" {
				typ = "root_domain"
			}
			total, err = as.CountByType(typ)
			if err == nil && offset < total {
				assets, err = as.QueryByType(typ, limit, offset)
			}
		}
	}

	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"count":  len(assets),
		"total":  total,
		"assets": assets,
	})
}

// =====================================================================
// GET /api/assets/counts
// =====================================================================

func (s *Server) assetCounts(w http.ResponseWriter, r *http.Request) {
	as := s.assetStore()
	if as == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	var counts map[string]int
	var err error
	query := r.URL.Query()
	taskID, _ := strconv.ParseInt(query.Get("task_id"), 10, 64)
	projectID, _ := strconv.ParseInt(query.Get("project_id"), 10, 64)
	switch {
	case taskID > 0:
		counts, err = as.CountsByTypeForTask(taskID)
	case projectID > 0:
		counts, err = as.CountsByTypeForProject(projectID)
	default:
		counts, err = as.CountsByType()
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, counts)
}

// =====================================================================
// DELETE /api/assets
// =====================================================================

func (s *Server) deleteAssets(w http.ResponseWriter, r *http.Request) {
	as := s.assetStore()
	if as == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid JSON: "+err.Error())
		return
	}
	if len(req.IDs) == 0 {
		writeErr(w, 400, "ids required")
		return
	}
	deleted, err := as.DeleteByIDs(req.IDs)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": deleted})
}

// =====================================================================
// POST /api/assets
// =====================================================================

// apiAssetItem 是 POST /api/assets 的单条资产输入。字段与 Agent 端
// assetInputItem 对齐，便于两侧走同一套拦截/范围闸门。
type apiAssetItem struct {
	Type string `json:"type"`
	// root_domain / subdomain
	Domain      string   `json:"domain"`
	ICP         string   `json:"icp"`
	RecordType  string   `json:"record_type"`
	RecordValue []string `json:"record_value"`
	// ip
	IP           string           `json:"ip"`
	BoundDomains []string         `json:"bound_domains"`
	OpenPorts    []db.PortService `json:"open_ports"`
	// app
	AppName     string `json:"app_name"`
	BundleID    string `json:"bundle_id"`
	Category    string `json:"category"`
	Description string `json:"description"`
	AppICP      string `json:"app_icp"`
	// service http
	URL           string           `json:"url"`
	Technologies  []string         `json:"technologies"`
	StatusCode    *int             `json:"status_code"`
	ContentLength *int64           `json:"content_length"`
	PageTitle     string           `json:"page_title"`
	FaviconMMH3   string           `json:"favicon_mmh3"`
	Auth          []map[string]any `json:"auth"`
	ServiceIP     string           `json:"service_ip"`
	// service other
	Port        int    `json:"port"`
	ServiceName string `json:"service_name"`
	// endpoint
	Method string           `json:"method"`
	Params []map[string]any `json:"params"`
}

// apiAssetCandidates 提取一条 API 资产输入的域名/IP/URL 候选串，语义与
// agent/tools_insert.go 的 assetInterceptCandidates 一致：URL host 会拆出
// 归类，保证「只带 URL」的资产也能被域名/IP 规则命中。
func apiAssetCandidates(a apiAssetItem) (domains, ips, urls []string) {
	add := func(dst *[]string, s string) {
		if s = strings.TrimSpace(s); s != "" {
			*dst = append(*dst, s)
		}
	}
	add(&domains, a.Domain)
	for _, d := range a.BoundDomains {
		add(&domains, d)
	}
	add(&ips, a.IP)
	add(&ips, a.ServiceIP)
	add(&urls, a.URL)
	if a.URL != "" {
		if u, err := url.Parse(a.URL); err == nil {
			if h := u.Hostname(); h != "" {
				if net.ParseIP(h) != nil {
					add(&ips, h)
				} else {
					add(&domains, h)
				}
			}
		}
	}
	return domains, ips, urls
}

// firstNonEmptyStr 返回第一个非空字符串（全空返回空串）。
func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// assetIdentityHint 把候选串压成给操作者看的一行身份提示（最多 3 个）。
func assetIdentityHint(domains, ips, urls []string) string {
	parts := make([]string, 0, 3)
	for _, group := range [][]string{domains, urls, ips} {
		for _, v := range group {
			if len(parts) >= 3 {
				return strings.Join(parts, " ")
			}
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		return "(无身份字段)"
	}
	return strings.Join(parts, " ")
}

func (s *Server) insertAssets(w http.ResponseWriter, r *http.Request) {
	as := s.assetStore()
	if as == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	var req struct {
		TaskID int64          `json:"task_id"`
		Assets []apiAssetItem `json:"assets"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid JSON: "+err.Error())
		return
	}

	type result struct {
		Index    int                          `json:"index"`
		ID       int64                        `json:"id"`
		Type     string                       `json:"type"`
		Honeypot *honeyguard.TargetAssessment `json:"honeypot,omitempty"`
	}
	type errEntry struct {
		Index int    `json:"index"`
		ID    int64  `json:"id,omitempty"` // 蜜罐评估保存失败时也带 ID：资产本身已登记成功
		Error string `json:"error"`
	}
	var results []result
	var errs []errEntry
	var warnings []string

	for i, a := range req.Assets {
		domains, ips, urls := apiAssetCandidates(a)

		// 资产闸门 1/3：全局 ∪ 任务级拦截规则（.gov/.edu 等），与 Agent
		// insert_assets 同规则；判定失败按拒绝处理，不能解释成允许入库。
		if ok, reason, gerr := as.CheckAssetCandidatesIntercept(req.TaskID, domains, ips, urls); gerr != nil {
			errs = append(errs, errEntry{Index: i, Error: "资产拦截校验失败，未登记: " + gerr.Error()})
			continue
		} else if !ok {
			errs = append(errs, errEntry{Index: i, Error: "资产 " + assetIdentityHint(domains, ips, urls) + " " + reason + "，已禁止插入"})
			continue
		}

		// 资产闸门 2/3：跨任务认领预检查——已存在且归属其他任务、又不在本任务
		// 自有范围的资产禁止登记，防止 API 通道绕过 Agent 侧的同款防线。
		if req.TaskID > 0 {
			fid, owners, ferr := as.FindForeignAssetForTask(req.TaskID, domains, ips, urls)
			if ferr != nil {
				errs = append(errs, errEntry{Index: i, Error: "跨任务资产预检查失败，未登记: " + ferr.Error()})
				continue
			}
			if fid > 0 {
				errs = append(errs, errEntry{Index: i, Error: fmt.Sprintf(
					"资产已归属其他任务(任务 %s)且不在本任务自有范围，已跳过登记——如确属本任务授权，请先在范围页纳入后重试", owners)})
				continue
			}
		}

		// 资产闸门 3/3：S1b 范围/隔离——越界资产登记为全局资产（TaskID=0）并
		// 进隔离区，不挂当前任务；校验故障按范围外处理，不解释成允许。
		effectiveTaskID := req.TaskID
		quarantineReason := ""
		if req.TaskID > 0 {
			allowed, hasScope, why, err := as.CandidatesInApprovedScope(req.TaskID, domains, ips, urls, 0)
			if err != nil {
				effectiveTaskID = 0
				quarantineReason = "范围校验失败: " + err.Error()
			} else if hasScope && !allowed {
				effectiveTaskID = 0
				if why == "" {
					why = "不在本任务已批准范围"
				}
				quarantineReason = why
			}
		}

		var id int64
		var err error
		switch a.Type {
		case "root_domain":
			id, err = as.UpsertRootDomain(db.UpsertRootDomainReq{Domain: a.Domain, ICP: a.ICP, TaskID: effectiveTaskID})
		case "ip":
			id, err = as.UpsertIP(db.UpsertIPReq{IP: a.IP, BoundDomains: a.BoundDomains, OpenPorts: a.OpenPorts, TaskID: effectiveTaskID})
		case "subdomain":
			id, err = as.UpsertSubdomain(db.UpsertSubdomainReq{Domain: a.Domain, RecordType: a.RecordType, RecordValue: a.RecordValue, ICP: a.ICP, TaskID: effectiveTaskID})
		case "app":
			id, err = as.UpsertApp(db.UpsertAppReq{Name: a.AppName, BundleID: a.BundleID, Category: a.Category, Description: a.Description, ICP: a.AppICP, TaskID: effectiveTaskID})
		case "service":
			if a.URL != "" {
				svcIP := a.ServiceIP
				if svcIP == "" {
					svcIP = a.IP
				}
				id, err = as.UpsertHTTPService(db.UpsertHTTPServiceReq{URL: a.URL, Technologies: a.Technologies, StatusCode: a.StatusCode, ContentLength: a.ContentLength, PageTitle: a.PageTitle, FaviconMMH3: a.FaviconMMH3, Auth: a.Auth, IP: svcIP, TaskID: effectiveTaskID})
			} else {
				id, err = as.UpsertOtherService(db.UpsertOtherServiceReq{Domain: a.Domain, IP: a.IP, Port: a.Port, ServiceName: a.ServiceName, Auth: a.Auth, TaskID: effectiveTaskID})
			}
		case "endpoint":
			svcIP := a.ServiceIP
			if svcIP == "" {
				svcIP = a.IP
			}
			id, err = as.UpsertEndpoint(db.UpsertEndpointReq{URL: a.URL, Method: a.Method, Params: a.Params, IP: svcIP, TaskID: effectiveTaskID})
		default:
			errs = append(errs, errEntry{Index: i, Error: "unknown type: " + a.Type})
			continue
		}
		if err != nil {
			errs = append(errs, errEntry{Index: i, Error: err.Error()})
			continue
		}
		if effectiveTaskID > 0 {
			_ = as.SetTaskAssetSource(effectiveTaskID, id, "api", "通过资产 API 登记", nil)
			_ = as.AddAutoScope(effectiveTaskID, a.Type, a.Domain, a.URL, firstNonEmptyStr(a.IP, a.ServiceIP))
		} else if quarantineReason != "" && id > 0 {
			// 越界资产：全局登记 + 隔离区，不挂任务；记账 best-effort 不改变拦截。
			_ = as.AddAssetQuarantine(req.TaskID, id, "api", quarantineReason)
			as.RecordScopeViolationBestEffort(req.TaskID, db.ScopeViolationQuarantine, fmt.Sprintf("asset:%d", id), 0, quarantineReason)
			warnings = append(warnings, fmt.Sprintf("资产 #%d 已按全局资产登记并进入隔离区（%s）", id, quarantineReason))
		}
		// 蜜罐目标评估：按资产类型构造观测（上游同源实现同款接线）。域名/app
		// 没有评估面，零观测必然无信号，AssessAndRecordAssetHoneypot 对此不落库。
		var observation honeyguard.TargetObservation
		switch a.Type {
		case "service":
			if a.URL != "" {
				observation = honeyguard.TargetObservation{URL: a.URL, Technologies: a.Technologies, ServiceName: a.ServiceName}
			} else {
				observation = honeyguard.TargetObservation{ServiceName: a.ServiceName}
			}
		case "ip":
			observation = honeyguard.TargetObservation{Services: openPortServiceNames(a.OpenPorts)}
		case "endpoint":
			observation = honeyguard.TargetObservation{URL: a.URL, Params: targetParameters(a.Params)}
		}
		hp, err := as.AssessAndRecordAssetHoneypot(id, observation)
		if err != nil {
			// 资产已登记成功、只是评估没保存：错误带 ID，调用方仍能定位资产，
			// 不回退登记本身。
			errs = append(errs, errEntry{Index: i, ID: id, Error: fmt.Sprintf("资产 #%d 已登记但蜜罐评估未保存: %v", id, err)})
			continue
		}
		if hp != nil && hp.Recommended == "pause" {
			warnings = append(warnings, fmt.Sprintf("资产 #%d 疑似蜜罐（%s），后续命中该目标的调用将请求人工审批: %s", id, hp.RiskLevel, hp.Reason))
		}
		results = append(results, result{Index: i, ID: id, Type: a.Type, Honeypot: hp})
	}
	out := map[string]any{"results": results, "errors": errs}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	writeJSON(w, 200, out)
}

// =====================================================================
// DELETE /api/assets/{id}/honeypot
// =====================================================================

// clearAssetHoneypot 摘掉资产的蜜罐评估标记（extra.honeypot 键，其余 extra 不
// 动）：误报或处置完毕后由运营者手动清除，清除后目标联动不再命中该资产。
// 命中返回 {ok:true}，资产本来就没有评估标记时 404。
func (s *Server) clearAssetHoneypot(w http.ResponseWriter, r *http.Request) {
	if s.m.pg == nil {
		writeErr(w, 503, "database unavailable")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, 400, "invalid id")
		return
	}
	cleared, err := s.m.pg.ClearAssetHoneypot(id)
	if err != nil {
		writeInternalError(w, "api", err)
		return
	}
	if !cleared {
		writeErr(w, 404, "asset honeypot assessment not found")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// targetParameters 把资产参数的无类型元数据转成蜜罐评估的形态参数（上游同源
// 实现的 NewHoneypotParameter 同款转换）：只取 name/location/type/hidden，
// 参数值一律不读——形态足以构成信号，敏感字段内容不进评估。
func targetParameters(params []map[string]any) []honeyguard.TargetParameter {
	out := make([]honeyguard.TargetParameter, 0, len(params))
	for _, p := range params {
		name, _ := p["name"].(string)
		location, _ := p["location"].(string)
		typ, _ := p["type"].(string)
		hidden, _ := p["hidden"].(bool)
		out = append(out, honeyguard.TargetParameter{Name: name, Location: location, Type: typ, Hidden: hidden})
	}
	return out
}

// openPortServiceNames 取 IP 资产 open_ports 的服务名列表（空名跳过），供蜜罐
// 评估做产品指纹匹配。
func openPortServiceNames(ports []db.PortService) []string {
	out := make([]string, 0, len(ports))
	for _, p := range ports {
		if name := strings.TrimSpace(p.Service); name != "" {
			out = append(out, name)
		}
	}
	return out
}
