package db

// GitHub 情报（ghintel）的 PG 访问层：保存的检索、检测规则、令牌池、线索台账
// 与巡检状态。PG 是本平台唯一的结构化存储；ghintel 包只做无状态引擎，状态与
// 台账全部落在这里。
//
// 令牌明文只在本文件与 server/gh_monitor.go 内部流转；所有对外响应只回掩码。

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/c1ayooo/4zreco/ghintel"
)

// GhQuery 是一条保存的 GitHub 检索。
type GhQuery struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Syntax     string    `json:"syntax"`
	Kind       string    `json:"kind"`
	MaxResults int       `json:"max_results"`
	Notify     bool      `json:"notify"`
	CreatedAt  time.Time `json:"created_at"`
}

// GhQueryState 是一条检索的巡检状态。Seen 与 ghintel.Monitor 的 seen 键集合
// 一比一对应（键 → 最近一次确认时间）。
type GhQueryState struct {
	Baseline  bool                 `json:"baseline"`
	LastRun   time.Time            `json:"last_run"`
	LastError string               `json:"last_error"`
	Seen      map[string]time.Time `json:"seen"`
}

// GhRule 是一条检测规则（builtin=true 的行来自内嵌 rules.json 的播种）。
type GhRule struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Severity    string  `json:"severity"`
	Pattern     string  `json:"pattern"`
	Entropy     float64 `json:"entropy"`
	Enabled     bool    `json:"enabled"`
	Builtin     bool    `json:"builtin"`
	BuiltinHash string  `json:"builtin_hash"`
}

// GhToken 是一条 GitHub 令牌。Value 只在进程内使用，绝不进响应。
type GhToken struct {
	Label         string `json:"label"`
	Value         string `json:"-"`
	State         string `json:"state"`
	LastUsed      sql.NullTime
	CooldownUntil sql.NullTime
}

// GhFinding 是一条线索（台账行）。
type GhFinding struct {
	ID           string       `json:"id"`
	QueryID      string       `json:"query_id"`
	Kind         string       `json:"kind"`
	Category     string       `json:"category"`
	RuleID       string       `json:"rule_id"`
	RuleName     string       `json:"rule_name"`
	Severity     string       `json:"severity"`
	Repo         string       `json:"repo"`
	Path         string       `json:"path"`
	Ref          string       `json:"ref"`
	SHA          string       `json:"sha"`
	URL          string       `json:"url"`
	Secret       string       `json:"secret"`
	Context      string       `json:"context"`
	Line         int          `json:"line"`
	FirstSeen    time.Time    `json:"first_seen"`
	LastSeen     time.Time    `json:"last_seen"`
	Status       string       `json:"status"`
	AuditLevel   string       `json:"audit_level"`
	AuditSummary string       `json:"audit_summary"`
	AuditReport  string       `json:"audit_report"`
	AuditAt      sql.NullTime `json:"-"`
}

// GhFindingFilter 是 ListGhFindings 的过滤条件。Q 在 repo/path/rule_name 上做
// 大小写不敏感的子串匹配。
type GhFindingFilter struct {
	Category string
	Status   string
	QueryID  string
	Q        string
	Limit    int
}

// ── gh_queries ────────────────────────────────────────────────────────────

const ghQueryCols = `id, name, syntax, kind, max_results, notify, created_at`

func scanGhQuery(row interface{ Scan(...any) error }) (GhQuery, error) {
	var q GhQuery
	if err := row.Scan(&q.ID, &q.Name, &q.Syntax, &q.Kind, &q.MaxResults, &q.Notify, &q.CreatedAt); err != nil {
		return GhQuery{}, err
	}
	return q, nil
}

// ListGhQueries 按创建顺序返回全部保存的检索。
func (d *DB) ListGhQueries(ctx context.Context) ([]GhQuery, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+ghQueryCols+` FROM gh_queries ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GhQuery
	for rows.Next() {
		q, err := scanGhQuery(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// GetGhQuery 取一条检索；不存在返回 nil（调用方自行 404）。
func (d *DB) GetGhQuery(ctx context.Context, id string) (*GhQuery, error) {
	q, err := scanGhQuery(d.QueryRowContext(ctx,
		`SELECT `+ghQueryCols+` FROM gh_queries WHERE id=$1`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &q, nil
}

// CreateGhQuery 插入一条检索；ID 冲突按唯一键报错。
func (d *DB) CreateGhQuery(ctx context.Context, q GhQuery) error {
	_, err := d.ExecContext(ctx, `
INSERT INTO gh_queries(id, name, syntax, kind, max_results, notify)
VALUES ($1, $2, $3, $4, $5, $6)`,
		q.ID, q.Name, q.Syntax, q.Kind, q.MaxResults, q.Notify)
	return err
}

// UpdateGhQuery 覆盖一条检索的字段（id 由 URL 固定）。
func (d *DB) UpdateGhQuery(ctx context.Context, q GhQuery) error {
	res, err := d.ExecContext(ctx, `
UPDATE gh_queries SET name=$2, syntax=$3, kind=$4, max_results=$5, notify=$6 WHERE id=$1`,
		q.ID, q.Name, q.Syntax, q.Kind, q.MaxResults, q.Notify)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("查询 %s 不存在", q.ID)
	}
	return nil
}

// DeleteGhQuery 删除检索；gh_query_state 靠外键级联清掉。
func (d *DB) DeleteGhQuery(ctx context.Context, id string) error {
	_, err := d.ExecContext(ctx, `DELETE FROM gh_queries WHERE id=$1`, id)
	return err
}

// ── gh_query_state ────────────────────────────────────────────────────────

// GetGhQueryState 读一条检索的巡检状态；缺行 = 从未跑过（零值）。
// JSON 损坏按错误上抛，绝不静默重置 seen——那是把基线整个丢掉。
func (d *DB) GetGhQueryState(ctx context.Context, queryID string) (GhQueryState, error) {
	var st GhQueryState
	var lastRun sql.NullTime
	var seen []byte
	err := d.QueryRowContext(ctx,
		`SELECT baseline, last_run, last_error, seen FROM gh_query_state WHERE query_id=$1`, queryID).
		Scan(&st.Baseline, &lastRun, &st.LastError, &seen)
	if err == sql.ErrNoRows {
		return GhQueryState{Seen: map[string]time.Time{}}, nil
	}
	if err != nil {
		return GhQueryState{}, err
	}
	if lastRun.Valid {
		st.LastRun = lastRun.Time
	}
	st.Seen = map[string]time.Time{}
	if len(seen) > 0 {
		if err := json.Unmarshal(seen, &st.Seen); err != nil {
			return GhQueryState{}, fmt.Errorf("检索 %s 的 seen 集合损坏：%w", queryID, err)
		}
	}
	return st, nil
}

// SaveGhQueryState 原样 upsert 巡检状态（baseline/last_run/last_error/seen）。
func (d *DB) SaveGhQueryState(ctx context.Context, queryID string, st GhQueryState) error {
	if st.Seen == nil {
		st.Seen = map[string]time.Time{}
	}
	raw, err := json.Marshal(st.Seen)
	if err != nil {
		return fmt.Errorf("序列化 seen 集合失败：%w", err)
	}
	_, err = d.ExecContext(ctx, `
INSERT INTO gh_query_state(query_id, baseline, last_run, last_error, seen)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (query_id) DO UPDATE SET
  baseline=EXCLUDED.baseline, last_run=EXCLUDED.last_run,
  last_error=EXCLUDED.last_error, seen=EXCLUDED.seen`,
		queryID, st.Baseline, nullableTime(st.LastRun), st.LastError, string(raw))
	return err
}

// ResetGhBaseline 清基线标记（queryID 为空 = 全部）。已见键刻意保留：
// 下轮基线轮会重新确认它们而不产出任何新线索。
func (d *DB) ResetGhBaseline(ctx context.Context, queryID string) error {
	if queryID != "" {
		_, err := d.ExecContext(ctx,
			`UPDATE gh_query_state SET baseline=false, last_error='' WHERE query_id=$1`, queryID)
		return err
	}
	_, err := d.ExecContext(ctx, `UPDATE gh_query_state SET baseline=false, last_error=''`)
	return err
}

// ── gh_findings ───────────────────────────────────────────────────────────

// InsertGhFinding 插入线索；同 id 已存在时只刷新 last_seen —— first_seen 与
// 运营者设置过的 status/audit 结论都保留（fold 语义）。
func (d *DB) InsertGhFinding(ctx context.Context, f GhFinding) error {
	_, err := d.ExecContext(ctx, `
INSERT INTO gh_findings(id, query_id, kind, category, rule_id, rule_name, severity,
  repo, path, ref, sha, url, secret, context, line, first_seen, last_seen)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
ON CONFLICT (id) DO UPDATE SET last_seen = EXCLUDED.last_seen`,
		f.ID, f.QueryID, f.Kind, f.Category, f.RuleID, f.RuleName, f.Severity,
		f.Repo, f.Path, f.Ref, f.SHA, f.URL, f.Secret, f.Context, f.Line,
		f.FirstSeen, f.LastSeen)
	return err
}

const ghFindingCols = `id, query_id, kind, category, rule_id, rule_name, severity,
  repo, path, ref, sha, url, secret, context, line, first_seen, last_seen, status,
  audit_level, audit_summary, audit_report, audit_at`

func scanGhFinding(row interface{ Scan(...any) error }) (GhFinding, error) {
	var f GhFinding
	if err := row.Scan(&f.ID, &f.QueryID, &f.Kind, &f.Category, &f.RuleID, &f.RuleName,
		&f.Severity, &f.Repo, &f.Path, &f.Ref, &f.SHA, &f.URL, &f.Secret, &f.Context,
		&f.Line, &f.FirstSeen, &f.LastSeen, &f.Status,
		&f.AuditLevel, &f.AuditSummary, &f.AuditReport, &f.AuditAt); err != nil {
		return GhFinding{}, err
	}
	return f, nil
}

// ListGhFindings 按过滤条件返回线索（first_seen 倒序）与总数。
func (d *DB) ListGhFindings(ctx context.Context, flt GhFindingFilter) ([]GhFinding, int, error) {
	where, args := ghFindingWhere(flt)
	limit := flt.Limit
	if limit <= 0 {
		limit = 100
	}
	var total int
	if err := d.QueryRowContext(ctx,
		`SELECT count(*) FROM gh_findings`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT ` + ghFindingCols + ` FROM gh_findings` + where +
		` ORDER BY first_seen DESC, id LIMIT ` + itoaLimit(limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []GhFinding
	for rows.Next() {
		f, err := scanGhFinding(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, f)
	}
	return out, total, rows.Err()
}

func ghFindingWhere(flt GhFindingFilter) (string, []any) {
	var conds []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, fmt.Sprintf("%s $%d", cond, len(args)))
	}
	if flt.Category != "" {
		add("category =", flt.Category)
	}
	if flt.Status != "" {
		add("status =", flt.Status)
	}
	if flt.QueryID != "" {
		add("query_id =", flt.QueryID)
	}
	if q := strings.TrimSpace(flt.Q); q != "" {
		like := "%" + likeEscape(q) + "%"
		args = append(args, like, like, like)
		conds = append(conds, fmt.Sprintf(
			"(repo ILIKE $%d ESCAPE '\\' OR path ILIKE $%d ESCAPE '\\' OR rule_name ILIKE $%d ESCAPE '\\')", len(args)-2, len(args)-1, len(args)))
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// itoaLimit 把已钳制的 limit 拼进 SQL（只用于内部 int，不接外部字符串）。
func itoaLimit(n int) string { return fmt.Sprintf("%d", n) }

// SetGhFindingStatus 设置线索状态（new|accepted|false_positive），返回更新后的行。
func (d *DB) SetGhFindingStatus(ctx context.Context, id, status string) (*GhFinding, error) {
	f, err := scanGhFinding(d.QueryRowContext(ctx, `
UPDATE gh_findings SET status=$2 WHERE id=$1 RETURNING `+ghFindingCols, id, status))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// SetGhFindingAudit 把审计结论写回线索行。
func (d *DB) SetGhFindingAudit(ctx context.Context, id, level, summary, report string) error {
	res, err := d.ExecContext(ctx, `
UPDATE gh_findings SET audit_level=$2, audit_summary=$3, audit_report=$4, audit_at=now()
WHERE id=$1`, id, level, summary, report)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("线索 %s 不存在", id)
	}
	return nil
}

// GhStats 是 meta 接口的台账统计。
type GhStats struct {
	Findings      int `json:"findings"`
	New           int `json:"new"`
	Accepted      int `json:"accepted"`
	FalsePositive int `json:"false_positive"`
	Queries       int `json:"queries"`
}

// GhStats 读台账统计。
func (d *DB) GhStats(ctx context.Context) (GhStats, error) {
	var st GhStats
	err := d.QueryRowContext(ctx, `
SELECT
  (SELECT count(*) FROM gh_findings),
  (SELECT count(*) FROM gh_findings WHERE status='new'),
  (SELECT count(*) FROM gh_findings WHERE status='accepted'),
  (SELECT count(*) FROM gh_findings WHERE status='false_positive'),
  (SELECT count(*) FROM gh_queries)`).Scan(&st.Findings, &st.New, &st.Accepted, &st.FalsePositive, &st.Queries)
	return st, err
}

// ── gh_rules ──────────────────────────────────────────────────────────────

const ghRuleCols = `id, name, category, severity, pattern, entropy, enabled, builtin, builtin_hash`

func scanGhRule(row interface{ Scan(...any) error }) (GhRule, error) {
	var r GhRule
	if err := row.Scan(&r.ID, &r.Name, &r.Category, &r.Severity, &r.Pattern, &r.Entropy,
		&r.Enabled, &r.Builtin, &r.BuiltinHash); err != nil {
		return GhRule{}, err
	}
	return r, nil
}

// ListGhRules 按行序返回全部规则。
func (d *DB) ListGhRules(ctx context.Context) ([]GhRule, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+ghRuleCols+` FROM gh_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GhRule
	for rows.Next() {
		r, err := scanGhRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateGhRule 插入一条规则；ID 冲突按唯一键报错。
func (d *DB) CreateGhRule(ctx context.Context, r GhRule) error {
	_, err := d.ExecContext(ctx, `
INSERT INTO gh_rules(id, name, category, severity, pattern, entropy, enabled, builtin, builtin_hash)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		r.ID, r.Name, r.Category, r.Severity, r.Pattern, r.Entropy, r.Enabled, r.Builtin, r.BuiltinHash)
	return err
}

// UpdateGhRule 覆盖一条规则（id 由 URL 固定）。
func (d *DB) UpdateGhRule(ctx context.Context, r GhRule) error {
	res, err := d.ExecContext(ctx, `
UPDATE gh_rules SET name=$2, category=$3, severity=$4, pattern=$5, entropy=$6, enabled=$7
WHERE id=$1`, r.ID, r.Name, r.Category, r.Severity, r.Pattern, r.Entropy, r.Enabled)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("规则 %s 不存在", r.ID)
	}
	return nil
}

// SetGhRuleEnabled 只切启用开关，不动其它字段。
func (d *DB) SetGhRuleEnabled(ctx context.Context, id string, enabled bool) error {
	res, err := d.ExecContext(ctx, `UPDATE gh_rules SET enabled=$2 WHERE id=$1`, id, enabled)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("规则 %s 不存在", id)
	}
	return nil
}

// DeleteGhRule 删除一条规则。
func (d *DB) DeleteGhRule(ctx context.Context, id string) error {
	_, err := d.ExecContext(ctx, `DELETE FROM gh_rules WHERE id=$1`, id)
	return err
}

// ── 内置规则播种 ──────────────────────────────────────────────────────────

// settingGhRulesSeedFlag 是内置规则播种批次的 settings flag。
const settingGhRulesSeedFlag = "gh_rules_seed_v1"

// settingGhRulesBuiltinHash 存储当前已播种/同步的内置规则集指纹。
const settingGhRulesBuiltinHash = "gh_rules_builtin_hash"

// SeedGhBuiltinRules 播种内嵌规则集（seedGhBuiltinInterceptRulesBatch 的 v4 先例）：
//   - flag 未置 done：按 ON CONFLICT DO NOTHING 全量插入（老库/全新库都幂等）；
//   - flag 已置 done：仍逐条按 id 补种——新二进制带来的内置规则必须落到已有实例，
//     而用户对已有规则的任何编辑（禁用/改阈值）不会被复活。
//
// 播种/补种后把 builtin_hash 更新为本次内嵌集的指纹。
func (d *DB) SeedGhBuiltinRules(ctx context.Context, builtin []GhRule, hash string) error {
	flagDone := false
	if v, ok, err := d.GetSetting(settingGhRulesSeedFlag); err != nil {
		return err
	} else {
		flagDone = ok && v == "done"
	}
	if !flagDone {
		for _, r := range builtin {
			if err := d.seedOneGhBuiltinRule(ctx, r, hash); err != nil {
				return err
			}
		}
		if err := d.SetSetting(settingGhRulesSeedFlag, "done"); err != nil {
			return err
		}
	}
	// flag 早退也可能吞掉新规则（v4 的教训）：无论 flag 状态都按 id 补种。
	for _, r := range builtin {
		if err := d.seedOneGhBuiltinRule(ctx, r, hash); err != nil {
			return err
		}
	}
	return d.SetSetting(settingGhRulesBuiltinHash, hash)
}

// seedOneGhBuiltinRule 按 id 插入单条内置规则；已存在则不动（ON CONFLICT DO NOTHING）。
func (d *DB) seedOneGhBuiltinRule(ctx context.Context, r GhRule, hash string) error {
	if _, err := d.ExecContext(ctx, `
INSERT INTO gh_rules(id, name, category, severity, pattern, entropy, enabled, builtin, builtin_hash)
VALUES ($1,$2,$3,$4,$5,$6,true,true,$7)
ON CONFLICT (id) DO NOTHING`,
		r.ID, r.Name, r.Category, r.Severity, r.Pattern, r.Entropy, hash); err != nil {
		return fmt.Errorf("gh builtin rule %s: %w", r.ID, err)
	}
	return nil
}

// GetGhBuiltinHash 读已存储的内置规则集指纹（空 = 从未播种）。
func (d *DB) GetGhBuiltinHash() (string, error) {
	v, ok, err := d.GetSetting(settingGhRulesBuiltinHash)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", nil
	}
	return v, nil
}

// RestoreGhBuiltinRules 用内嵌集覆盖全部规则（运营者在 UI 确认后调用）。
// 返回写入的条数。
func (d *DB) RestoreGhBuiltinRules(ctx context.Context, builtin []GhRule, hash string) (int, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck // 提交成功后是 no-op
	if _, err := tx.ExecContext(ctx, `DELETE FROM gh_rules`); err != nil {
		return 0, err
	}
	for _, r := range builtin {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO gh_rules(id, name, category, severity, pattern, entropy, enabled, builtin, builtin_hash)
VALUES ($1,$2,$3,$4,$5,$6,true,true,$7)`,
			r.ID, r.Name, r.Category, r.Severity, r.Pattern, r.Entropy, hash); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if err := d.SetSetting(settingGhRulesBuiltinHash, hash); err != nil {
		return 0, err
	}
	return len(builtin), nil
}

// ── gh_tokens ─────────────────────────────────────────────────────────────

// AddGhTokens 插入令牌；重复标签按主键报错（调用方先查重给出友好错误）。
func (d *DB) AddGhTokens(ctx context.Context, toks []GhToken) error {
	for _, t := range toks {
		if _, err := d.ExecContext(ctx,
			`INSERT INTO gh_tokens(label, token) VALUES ($1, $2)`, t.Label, t.Value); err != nil {
			return fmt.Errorf("令牌 %s: %w", t.Label, err)
		}
	}
	return nil
}

// RemoveGhTokens 删除指定标签的令牌；未知标签忽略。
func (d *DB) RemoveGhTokens(ctx context.Context, labels []string) error {
	for _, label := range labels {
		if _, err := d.ExecContext(ctx, `DELETE FROM gh_tokens WHERE label=$1`, label); err != nil {
			return fmt.Errorf("令牌 %s: %w", label, err)
		}
	}
	return nil
}

// HasGhTokenLabel 报告标签是否已存在。
func (d *DB) HasGhTokenLabel(ctx context.Context, label string) (bool, error) {
	var exists bool
	err := d.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM gh_tokens WHERE label=$1)`, label).Scan(&exists)
	return exists, err
}

// ListGhTokens 返回全部令牌（含明文 Value，仅供进程内构造客户端使用）。
func (d *DB) ListGhTokens(ctx context.Context) ([]GhToken, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT label, token, state, last_used, cooldown_until FROM gh_tokens ORDER BY label`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GhToken
	for rows.Next() {
		var t GhToken
		if err := rows.Scan(&t.Label, &t.Value, &t.State, &t.LastUsed, &t.CooldownUntil); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SaveGhTokenState 把一轮巡检学到的令牌健康状态写回（active|cooling|invalid）。
func (d *DB) SaveGhTokenState(ctx context.Context, label, state string, lastUsed, cooldownUntil time.Time) error {
	_, err := d.ExecContext(ctx, `
UPDATE gh_tokens SET state=$2, last_used=$3, cooldown_until=$4 WHERE label=$1`,
		label, state, nullableTime(lastUsed), nullableTime(cooldownUntil))
	return err
}

func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// ── 内嵌规则集的桥接 ──────────────────────────────────────────────────────

// GhBuiltinHash 与 4zrcin internal/ghmonitor/rules.go 同配方：对内嵌规则集的
// json.Marshal 结果取 sha256 前 8 个 hex 字符。只回答「二进制的内置规则集相对
// 这份已存储的拷贝有没有移动」。
func GhBuiltinHash() string {
	data, err := json.Marshal(ghintel.BuiltinRules())
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// ghBuiltinRuleRows 把内嵌规则集转成台账行（enabled 恒 true，builtin 恒 true）。
func ghBuiltinRuleRows() []GhRule {
	rules := ghintel.BuiltinRules()
	out := make([]GhRule, 0, len(rules))
	for _, r := range rules {
		out = append(out, GhRule{
			ID: r.ID, Name: r.Name, Category: r.Category, Severity: r.Severity,
			Pattern: r.Pattern, Entropy: r.Entropy, Enabled: true, Builtin: true,
		})
	}
	return out
}

// GetGhRule 取单条规则；不存在返回 nil。
func (d *DB) GetGhRule(ctx context.Context, id string) (*GhRule, error) {
	r, err := scanGhRule(d.QueryRowContext(ctx,
		`SELECT `+ghRuleCols+` FROM gh_rules WHERE id=$1`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// SyncGhBuiltinRules 只补缺失 id 的内置规则（保留运营者的编辑与行序），
// 并把 builtin_hash 更新为本次内嵌集指纹。返回补种的条数。
func (d *DB) SyncGhBuiltinRules(ctx context.Context, builtin []GhRule, hash string) (int, error) {
	existing, err := d.ListGhRules(ctx)
	if err != nil {
		return 0, err
	}
	have := make(map[string]struct{}, len(existing))
	for _, r := range existing {
		have[r.ID] = struct{}{}
	}
	added := 0
	for _, r := range builtin {
		if _, ok := have[r.ID]; ok {
			continue
		}
		if err := d.seedOneGhBuiltinRule(ctx, r, hash); err != nil {
			return added, err
		}
		added++
	}
	return added, d.SetSetting(settingGhRulesBuiltinHash, hash)
}

// GhBuiltinRuleRows 导出内嵌规则集的台账行（server 层 restore/sync 用）。
func GhBuiltinRuleRows() []GhRule { return ghBuiltinRuleRows() }

// GetGhFinding 取单条线索；不存在返回 nil。
func (d *DB) GetGhFinding(ctx context.Context, id string) (*GhFinding, error) {
	f, err := scanGhFinding(d.QueryRowContext(ctx,
		`SELECT `+ghFindingCols+` FROM gh_findings WHERE id=$1`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}
