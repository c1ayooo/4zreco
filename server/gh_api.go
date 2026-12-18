// GitHub 情报的 HTTP API：meta、设置、检索 CRUD、手动巡检、线索台账、
// 令牌池与检测规则管理。契约与前端固定对齐（web 侧另行构建）。
//
// 令牌明文只进 GH，不进任何响应——所有响应只回 first4…last4 掩码。
package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	pgdb "github.com/c1ayooo/4zreco/db"
	"github.com/c1ayooo/4zreco/ghintel"
)

// compileGhPattern 编译校验规则正则（与 ghintel.Detect 同用一块编译缓存）。
var compileGhPattern = ghintel.ValidatePattern

var (
	reGhQueryID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	reGhRuleID  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

const (
	maxGhQueries       = 20
	maxGhSyntaxBytes   = 256
	maxGhRules         = 500
	maxGhRuleNameBytes = 120
	maxGhPatternBytes  = 4096
)

// ── DTO ───────────────────────────────────────────────────────────────────

type ghQueryDTO struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Syntax    string  `json:"syntax"`
	Kind      string  `json:"kind"`
	Limit     int     `json:"limit"`
	Notify    bool    `json:"notify"`
	Baseline  bool    `json:"baseline"`
	LastRun   *string `json:"last_run"`
	LastError string  `json:"last_error"`
	Hits      int     `json:"hits"`
}

type ghFindingDTO struct {
	ID           string  `json:"id"`
	QueryID      string  `json:"query_id"`
	Kind         string  `json:"kind"`
	Category     string  `json:"category"`
	RuleID       string  `json:"rule_id"`
	RuleName     string  `json:"rule_name"`
	Severity     string  `json:"severity"`
	Repo         string  `json:"repo"`
	Path         string  `json:"path"`
	Ref          string  `json:"ref"`
	SHA          string  `json:"sha"`
	URL          string  `json:"url"`
	Secret       string  `json:"secret"`
	Context      string  `json:"context"`
	Line         int     `json:"line"`
	FirstSeen    string  `json:"first_seen"`
	LastSeen     string  `json:"last_seen"`
	Status       string  `json:"status"`
	AuditLevel   string  `json:"audit_level"`
	AuditSummary string  `json:"audit_summary"`
	AuditReport  string  `json:"audit_report"`
	AuditAt      *string `json:"audit_at"`
}

type ghRuleDTO struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	Severity string  `json:"severity"`
	Pattern  string  `json:"pattern"`
	Entropy  float64 `json:"entropy"`
	Enabled  bool    `json:"enabled"`
	Builtin  bool    `json:"builtin"`
}

type ghTokenDTO struct {
	Label    string  `json:"label"`
	Masked   string  `json:"masked"`
	State    string  `json:"state"`
	LastUsed *string `json:"last_used"`
}

func ghTimePtr(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func (s *Server) ghQueryDTO(ctx context.Context, q pgdb.GhQuery) (ghQueryDTO, error) {
	st, err := s.m.pg.GetGhQueryState(ctx, q.ID)
	if err != nil {
		return ghQueryDTO{}, err
	}
	return ghQueryDTO{
		ID: q.ID, Name: q.Name, Syntax: q.Syntax, Kind: q.Kind, Limit: q.MaxResults,
		Notify: q.Notify, Baseline: st.Baseline,
		LastRun: ghTimePtr(st.LastRun), LastError: st.LastError, Hits: len(st.Seen),
	}, nil
}

func toGhFindingDTO(f pgdb.GhFinding) ghFindingDTO {
	return ghFindingDTO{
		ID: f.ID, QueryID: f.QueryID, Kind: f.Kind, Category: f.Category,
		RuleID: f.RuleID, RuleName: f.RuleName, Severity: f.Severity,
		Repo: f.Repo, Path: f.Path, Ref: f.Ref, SHA: f.SHA, URL: f.URL,
		Secret: f.Secret, Context: f.Context, Line: f.Line,
		FirstSeen: f.FirstSeen.UTC().Format(time.RFC3339),
		LastSeen:  f.LastSeen.UTC().Format(time.RFC3339),
		Status:    f.Status, AuditLevel: f.AuditLevel, AuditSummary: f.AuditSummary,
		AuditReport: f.AuditReport, AuditAt: ghTimePtr(f.AuditAt.Time),
	}
}

func toGhRuleDTO(r pgdb.GhRule) ghRuleDTO {
	return ghRuleDTO{ID: r.ID, Name: r.Name, Category: r.Category, Severity: r.Severity,
		Pattern: r.Pattern, Entropy: r.Entropy, Enabled: r.Enabled, Builtin: r.Builtin}
}

// ghTokenDTOs 把台账令牌渲染成掩码视图。状态对齐控制台词表：active/cooling/invalid。
func ghTokenDTOs(tokens []pgdb.GhToken) []ghTokenDTO {
	out := make([]ghTokenDTO, 0, len(tokens))
	for _, t := range tokens {
		out = append(out, ghTokenDTO{
			Label: t.Label, Masked: ghintel.MaskToken(t.Value), State: t.State,
			LastUsed: ghTimePtr(t.LastUsed.Time),
		})
	}
	return out
}

// ── meta / settings ───────────────────────────────────────────────────────

// ghMeta GET /api/github/meta
func (s *Server) ghMeta(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	ctx := r.Context()
	queries, err := pg.ListGhQueries(ctx)
	if err != nil {
		writeInternalError(w, "gh meta", err)
		return
	}
	qDTOs := make([]ghQueryDTO, 0, len(queries))
	for _, q := range queries {
		dto, err := s.ghQueryDTO(ctx, q)
		if err != nil {
			writeInternalError(w, "gh meta", err)
			return
		}
		qDTOs = append(qDTOs, dto)
	}
	stats, err := pg.GhStats(ctx)
	if err != nil {
		writeInternalError(w, "gh meta", err)
		return
	}
	tokens, err := pg.ListGhTokens(ctx)
	if err != nil {
		writeInternalError(w, "gh meta", err)
		return
	}
	storedHash, _ := pg.GetGhBuiltinHash()
	st := s.gh.State()
	writeJSON(w, 200, map[string]any{
		"enabled":          pg.GetBool(settingGhMonitorEnabled, false),
		"interval_minutes": GhIntervalMinutes(pg),
		"running":          st.Running,
		"last_run":         ghTimePtr(st.LastRun),
		"last_error":       st.LastError,
		"stats":            stats,
		"categories":       ghCategoryList(),
		"states":           ghStateList(),
		"queries":          qDTOs,
		"tokens":           map[string]any{"count": len(tokens), "items": ghTokenDTOs(tokens)},
		"builtin_changed":  storedHash != pgdb.GhBuiltinHash(),
		"audit_bin_set":    strings.TrimSpace(settingString(pg, settingGhAuditBin)) != "",
	})
}

func ghCategoryList() []map[string]string {
	return []map[string]string{
		{"id": ghintel.CategoryCredential, "label": "凭据"},
		{"id": ghintel.CategoryAsset, "label": "资产"},
		{"id": ghintel.CategoryKeyword, "label": "关键词"},
	}
}

func ghStateList() []map[string]string {
	return []map[string]string{
		{"id": "new", "label": "未处理"},
		{"id": "accepted", "label": "已确认"},
		{"id": "false_positive", "label": "误报"},
	}
}

// ghSettings PUT /api/github/settings body {enabled?, interval_minutes?}
func (s *Server) ghSettings(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req struct {
		Enabled         *bool `json:"enabled"`
		IntervalMinutes *int  `json:"interval_minutes"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if req.Enabled != nil {
		if err := pg.SetBool(settingGhMonitorEnabled, *req.Enabled); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	if req.IntervalMinutes != nil {
		n := ClampGhIntervalMin(*req.IntervalMinutes)
		if err := pg.SetSetting(settingGhMonitorInterval, fmt.Sprintf("%d", n)); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ── queries ───────────────────────────────────────────────────────────────

// ghListQueries GET /api/github/queries
func (s *Server) ghListQueries(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	queries, err := pg.ListGhQueries(r.Context())
	if err != nil {
		writeInternalError(w, "gh queries", err)
		return
	}
	out := make([]ghQueryDTO, 0, len(queries))
	for _, q := range queries {
		dto, err := s.ghQueryDTO(r.Context(), q)
		if err != nil {
			writeInternalError(w, "gh queries", err)
			return
		}
		out = append(out, dto)
	}
	writeJSON(w, 200, map[string]any{"queries": out})
}

// validateGhQuery 校验检索字段（语义移植自 4zrcin validateQuery）。
func validateGhQuery(q pgdb.GhQuery) error {
	if strings.TrimSpace(q.Name) == "" {
		return fmt.Errorf("查询名称不能为空")
	}
	if strings.TrimSpace(q.Syntax) == "" || len(q.Syntax) > maxGhSyntaxBytes {
		return fmt.Errorf("查询语法不能为空且不能超过 %d 字节", maxGhSyntaxBytes)
	}
	if strings.ContainsAny(q.Syntax, "\n\r\x00") {
		return fmt.Errorf("查询语法不能有换行或 NUL")
	}
	switch ghintel.Kind(q.Kind) {
	case ghintel.KindCode, ghintel.KindRepos, ghintel.KindCommits, ghintel.KindIssues, ghintel.KindUsers:
	default:
		return fmt.Errorf("未知的查询类型 %q", q.Kind)
	}
	if q.MaxResults < 1 || q.MaxResults > 100 {
		return fmt.Errorf("结果上限必须在 1..100 之间")
	}
	return nil
}

func newGhQueryID() string {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return "q-" + hex.EncodeToString(raw[:])
	}
	return fmt.Sprintf("q-%d", time.Now().UnixNano())
}

// ghCreateQuery POST /api/github/queries
func (s *Server) ghCreateQuery(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	q, err := decodeGhQuery(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if q.ID == "" {
		q.ID = newGhQueryID()
	}
	if !reGhQueryID.MatchString(q.ID) {
		writeErr(w, 400, fmt.Sprintf("查询 ID 无效：%q（小写字母或数字开头，只含小写字母、数字和短横线，最长 64）", q.ID))
		return
	}
	if existing, err := pg.GetGhQuery(r.Context(), q.ID); err != nil {
		writeInternalError(w, "gh query create", err)
		return
	} else if existing != nil {
		writeErr(w, 400, fmt.Sprintf("查询 ID %s 已存在", q.ID))
		return
	}
	if err := pg.CreateGhQuery(r.Context(), q); err != nil {
		writeErr(w, 400, err.Error()) // 主键冲突等直接回给运营者
		return
	}
	dto, err := s.ghQueryDTO(r.Context(), q)
	if err != nil {
		writeInternalError(w, "gh query create", err)
		return
	}
	writeJSON(w, 201, map[string]any{"query": dto})
}

func decodeGhQuery(r *http.Request) (pgdb.GhQuery, error) {
	var req struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Syntax string `json:"syntax"`
		Kind   string `json:"kind"`
		Limit  *int   `json:"limit"`
		Notify bool   `json:"notify"`
	}
	if err := decode(r, &req); err != nil {
		return pgdb.GhQuery{}, err
	}
	limit := 20
	if req.Limit != nil {
		limit = *req.Limit
	}
	q := pgdb.GhQuery{
		ID: strings.TrimSpace(req.ID), Name: strings.TrimSpace(req.Name),
		Syntax: strings.TrimSpace(req.Syntax), Kind: strings.ToLower(strings.TrimSpace(req.Kind)),
		MaxResults: limit, Notify: req.Notify,
	}
	if err := validateGhQuery(q); err != nil {
		return pgdb.GhQuery{}, err
	}
	return q, nil
}

// ghUpdateQuery PUT /api/github/queries/{id}
func (s *Server) ghUpdateQuery(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id := r.PathValue("id")
	q, err := decodeGhQuery(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	q.ID = id
	if err := pg.UpdateGhQuery(r.Context(), q); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	dto, err := s.ghQueryDTO(r.Context(), q)
	if err != nil {
		writeInternalError(w, "gh query update", err)
		return
	}
	writeJSON(w, 200, map[string]any{"query": dto})
}

// ghDeleteQuery DELETE /api/github/queries/{id}
func (s *Server) ghDeleteQuery(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id := r.PathValue("id")
	if existing, err := pg.GetGhQuery(r.Context(), id); err != nil {
		writeInternalError(w, "gh query delete", err)
		return
	} else if existing == nil {
		writeErr(w, 404, "查询不存在")
		return
	}
	if err := pg.DeleteGhQuery(r.Context(), id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ── run / cancel ──────────────────────────────────────────────────────────

// ghRun POST /api/github/run → 202 或 409
func (s *Server) ghRun(w http.ResponseWriter, r *http.Request) {
	if s.pg(w) == nil {
		return
	}
	if !s.gh.RunNow(r.Context()) {
		writeErr(w, 409, "已有一轮巡检在进行中（可点「中断」后再发起）")
		return
	}
	writeJSON(w, 202, map[string]any{"running": true})
}

// ghRunCancel POST /api/github/run/cancel
func (s *Server) ghRunCancel(w http.ResponseWriter, r *http.Request) {
	if s.pg(w) == nil {
		return
	}
	s.gh.Cancel()
	writeJSON(w, 200, map[string]any{"running": s.gh.State().Running})
}

// ── findings ──────────────────────────────────────────────────────────────

// ghListFindings GET /api/github/findings?category=&state=&query=&q=&limit=
func (s *Server) ghListFindings(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	limit := atoiDefault(r.URL.Query().Get("limit"), 100)
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	flt := pgdb.GhFindingFilter{
		Category: r.URL.Query().Get("category"),
		Status:   r.URL.Query().Get("state"),
		QueryID:  r.URL.Query().Get("query"),
		Q:        r.URL.Query().Get("q"),
		Limit:    limit,
	}
	findings, total, err := pg.ListGhFindings(r.Context(), flt)
	if err != nil {
		writeInternalError(w, "gh findings", err)
		return
	}
	out := make([]ghFindingDTO, 0, len(findings))
	for _, f := range findings {
		out = append(out, toGhFindingDTO(f))
	}
	writeJSON(w, 200, map[string]any{"findings": out, "total": total})
}

// ghSetFindingStatus POST /api/github/findings/{id} body {status}
func (s *Server) ghSetFindingStatus(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	switch req.Status {
	case ghintel.StatusNew, ghintel.StatusAccepted, ghintel.StatusFalsePositive:
	default:
		writeErr(w, 400, fmt.Sprintf("状态 %q 无效，可选：new / accepted / false_positive", req.Status))
		return
	}
	f, err := pg.SetGhFindingStatus(r.Context(), r.PathValue("id"), req.Status)
	if err != nil {
		writeInternalError(w, "gh finding status", err)
		return
	}
	if f == nil {
		writeErr(w, 404, "线索不存在")
		return
	}
	writeJSON(w, 200, map[string]any{"finding": toGhFindingDTO(*f)})
}

// ghAuditFinding POST /api/github/findings/{id}/audit → 200 即使 fail-closed。
func (s *Server) ghAuditFinding(w http.ResponseWriter, r *http.Request) {
	if s.pg(w) == nil {
		return
	}
	verdict, found, err := s.gh.AuditFinding(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if !found {
		writeErr(w, 404, "线索不存在")
		return
	}
	writeJSON(w, 200, map[string]any{
		"level":   string(verdict.Level),
		"summary": verdict.Summary,
		"report":  verdict.ReportDir,
	})
}

// ghBaselineReset POST /api/github/baseline/reset body {query_id?}
func (s *Server) ghBaselineReset(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	if s.gh.State().Running {
		writeErr(w, 400, "巡检进行中，稍后再重置基线")
		return
	}
	var req struct {
		QueryID string `json:"query_id"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if req.QueryID != "" {
		q, err := pg.GetGhQuery(r.Context(), req.QueryID)
		if err != nil {
			writeInternalError(w, "gh baseline reset", err)
			return
		}
		if q == nil {
			writeErr(w, 404, "查询不存在")
			return
		}
	}
	if err := pg.ResetGhBaseline(r.Context(), req.QueryID); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ── tokens ────────────────────────────────────────────────────────────────

// ghListTokens GET /api/github/tokens
func (s *Server) ghListTokens(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	tokens, err := pg.ListGhTokens(r.Context())
	if err != nil {
		writeInternalError(w, "gh tokens", err)
		return
	}
	writeJSON(w, 200, map[string]any{"count": len(tokens), "items": ghTokenDTOs(tokens)})
}

// ghPutTokens PUT /api/github/tokens body {add:[{label,token}], remove:[label]}
// 先删后加；重复标签/空值/带换行的值拒绝；响应永远只有掩码。
func (s *Server) ghPutTokens(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req struct {
		// ghintel.Token 无 json 标签（值不入响应），这里用带标签的本地形态。
		Add []struct {
			Label string `json:"label"`
			Token string `json:"token"`
		} `json:"add"`
		Remove []string `json:"remove"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	ctx := r.Context()
	// remove first then add（契约约定）。
	if err := pg.RemoveGhTokens(ctx, req.Remove); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	for _, tok := range req.Add {
		label := strings.TrimSpace(tok.Label)
		value := strings.TrimSpace(tok.Token)
		if label == "" || strings.ContainsAny(label, "\n\r\x00") {
			writeErr(w, 400, "令牌标签不能为空或含换行")
			return
		}
		if value == "" || strings.ContainsAny(value, "\n\r\x00") {
			writeErr(w, 400, fmt.Sprintf("令牌 %s 的值不能为空或含换行", label))
			return
		}
		exists, err := pg.HasGhTokenLabel(ctx, label)
		if err != nil {
			writeInternalError(w, "gh tokens", err)
			return
		}
		if exists {
			writeErr(w, 400, fmt.Sprintf("令牌标签 %s 已存在", label))
			return
		}
	}
	if len(req.Add) > 0 {
		toks := make([]pgdb.GhToken, 0, len(req.Add))
		for _, tok := range req.Add {
			toks = append(toks, pgdb.GhToken{
				Label: strings.TrimSpace(tok.Label), Value: strings.TrimSpace(tok.Token),
				State: "active",
			})
		}
		if err := pg.AddGhTokens(ctx, toks); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	tokens, err := pg.ListGhTokens(ctx)
	if err != nil {
		writeInternalError(w, "gh tokens", err)
		return
	}
	writeJSON(w, 200, map[string]any{"count": len(tokens), "items": ghTokenDTOs(tokens)})
}

// ── rules ─────────────────────────────────────────────────────────────────

// ghListRules GET /api/github/rules
func (s *Server) ghListRules(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	rules, err := pg.ListGhRules(r.Context())
	if err != nil {
		writeInternalError(w, "gh rules", err)
		return
	}
	out := make([]ghRuleDTO, 0, len(rules))
	for _, rule := range rules {
		out = append(out, toGhRuleDTO(rule))
	}
	storedHash, _ := pg.GetGhBuiltinHash()
	writeJSON(w, 200, map[string]any{"rules": out, "builtin_changed": storedHash != pgdb.GhBuiltinHash()})
}

// validateGhRule 校验单条规则（语义移植自 4zrcin RuleEntry.Validate）。
func validateGhRule(r ghRuleDTO) error {
	name := strings.TrimSpace(r.Name)
	if name == "" || len(name) > maxGhRuleNameBytes {
		return fmt.Errorf("规则名称不能为空且不能超过 %d 字节", maxGhRuleNameBytes)
	}
	switch r.Category {
	case ghintel.CategoryCredential, ghintel.CategoryAsset, ghintel.CategoryKeyword:
	default:
		return fmt.Errorf("规则类别 %q 无效", r.Category)
	}
	switch r.Severity {
	case "critical", "high", "medium", "low":
	default:
		return fmt.Errorf("规则级别 %q 无效", r.Severity)
	}
	if strings.TrimSpace(r.Pattern) == "" || len(r.Pattern) > maxGhPatternBytes {
		return fmt.Errorf("规则正则不能为空且不能超过 %d 字节", maxGhPatternBytes)
	}
	if strings.ContainsRune(r.Pattern, 0) {
		return fmt.Errorf("规则正则不能含 NUL")
	}
	if err := compileGhPattern(r.Pattern); err != nil {
		return fmt.Errorf("规则正则无效：%w", err)
	}
	if r.Entropy < 0 || r.Entropy > 8 {
		return fmt.Errorf("熵阈值必须在 0..8 之间")
	}
	return nil
}

func ghRuleFromDTO(dto ghRuleDTO, enabled bool) pgdb.GhRule {
	return pgdb.GhRule{
		ID: dto.ID, Name: strings.TrimSpace(dto.Name), Category: dto.Category,
		Severity: dto.Severity, Pattern: dto.Pattern, Entropy: dto.Entropy,
		Enabled: enabled, Builtin: dto.Builtin,
	}
}

func newGhRuleID() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return "r-" + hex.EncodeToString(raw[:])
	}
	return fmt.Sprintf("r-%d", time.Now().UnixNano())
}

func (s *Server) decodeGhRule(r *http.Request) (ghRuleDTO, error) {
	var dto ghRuleDTO
	if err := decode(r, &dto); err != nil {
		return ghRuleDTO{}, err
	}
	dto.Name = strings.TrimSpace(dto.Name)
	dto.Category = strings.TrimSpace(dto.Category)
	dto.Severity = strings.TrimSpace(dto.Severity)
	if err := validateGhRule(dto); err != nil {
		return ghRuleDTO{}, err
	}
	return dto, nil
}

// ghCreateRule POST /api/github/rules → 201
func (s *Server) ghCreateRule(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	dto, err := s.decodeGhRule(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	dto.ID = newGhRuleID()
	row := ghRuleFromDTO(dto, true)
	if err := pg.CreateGhRule(r.Context(), row); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"rule": toGhRuleDTO(row)})
}

// ghUpdateRule PUT /api/github/rules/{id}
func (s *Server) ghUpdateRule(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id := r.PathValue("id")
	dto, err := s.decodeGhRule(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	old, err := pg.GetGhRule(r.Context(), id)
	if err != nil {
		writeInternalError(w, "gh rule update", err)
		return
	}
	if old == nil {
		writeErr(w, 404, "规则不存在")
		return
	}
	// enabled 缺省保持存储值；builtin 标记不因覆盖而改变。
	dto.ID = id
	dto.Builtin = old.Builtin
	row := ghRuleFromDTO(dto, old.Enabled)
	if err := pg.UpdateGhRule(r.Context(), row); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	updated, _ := pg.GetGhRule(r.Context(), id)
	if updated == nil {
		updated = &row
	}
	writeJSON(w, 200, map[string]any{"rule": toGhRuleDTO(*updated)})
}

// ghDeleteRule DELETE /api/github/rules/{id}
func (s *Server) ghDeleteRule(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id := r.PathValue("id")
	if existing, err := pg.GetGhRule(r.Context(), id); err != nil {
		writeInternalError(w, "gh rule delete", err)
		return
	} else if existing == nil {
		writeErr(w, 404, "规则不存在")
		return
	}
	if err := pg.DeleteGhRule(r.Context(), id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ghSetRuleEnabled PUT /api/github/rules/{id}/enabled
func (s *Server) ghSetRuleEnabled(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if req.Enabled == nil {
		writeErr(w, 400, "enabled 不能为空")
		return
	}
	id := r.PathValue("id")
	if err := pg.SetGhRuleEnabled(r.Context(), id, *req.Enabled); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	rule, err := pg.GetGhRule(r.Context(), id)
	if err != nil || rule == nil {
		writeInternalError(w, "gh rule enabled", err)
		return
	}
	writeJSON(w, 200, map[string]any{"rule": toGhRuleDTO(*rule)})
}

// ghTestRule POST /api/github/rules/test body {pattern,entropy?,text}
func (s *Server) ghTestRule(w http.ResponseWriter, r *http.Request) {
	if s.pg(w) == nil {
		return
	}
	var req struct {
		Pattern string  `json:"pattern"`
		Entropy float64 `json:"entropy"`
		Text    string  `json:"text"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	dto := ghRuleDTO{Name: "草稿", Category: ghintel.CategoryCredential, Severity: "medium",
		Pattern: req.Pattern, Entropy: req.Entropy}
	if err := validateGhRule(dto); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	rule := ghintel.Rule{ID: "draft", Name: "草稿", Category: dto.Category,
		Severity: dto.Severity, Pattern: req.Pattern, Entropy: req.Entropy}
	hits := ghintel.Detect([]ghintel.Rule{rule}, req.Text)
	if hits == nil {
		hits = []ghintel.Secret{}
	}
	writeJSON(w, 200, map[string]any{"hits": hits})
}

// ghRestoreRules POST /api/github/rules/restore — 覆盖全部规则为内嵌集。
func (s *Server) ghRestoreRules(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	n, err := pg.RestoreGhBuiltinRules(r.Context(), pgdb.GhBuiltinRuleRows(), pgdb.GhBuiltinHash())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "count": n})
}

// ghSyncRules POST /api/github/rules/sync — 只补缺失 id，保留编辑与顺序。
func (s *Server) ghSyncRules(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	added, err := pg.SyncGhBuiltinRules(r.Context(), pgdb.GhBuiltinRuleRows(), pgdb.GhBuiltinHash())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"added": added})
}
