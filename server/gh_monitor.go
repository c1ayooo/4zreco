// GitHub 情报的巡检引擎：定时循环、单轮巡检（单飞+可取消）、通知与文件审计门。
//
// 语义忠实移植自 4zrcin internal/ghmonitor/service.go / audit.go，仅把持久化
// 从数据目录文件换成 PG（gh_queries / gh_rules / gh_tokens / gh_findings /
// gh_query_state）；quarantine / audit 证据文件仍落盘在 <dataDir>/ghintel/ 下。
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/c1ayooo/4zreco/agent"
	pgdb "github.com/c1ayooo/4zreco/db"
	"github.com/c1ayooo/4zreco/ghintel"
	"github.com/c1ayooo/4zreco/ghintel/audit"
	"github.com/c1ayooo/4zreco/ghintel/quarantine"
	"github.com/c1ayooo/4zreco/notify"
)

// GitHub 情报的 settings 键。gh_audit_bin / gh_audit_args 属半敏感配置，
// 只以 *_set 布尔进 settings 载荷，明文永不回显。
const (
	settingGhMonitorEnabled  = "gh_monitor_enabled"
	settingGhMonitorInterval = "gh_monitor_interval"
	settingGhProxy           = "gh_proxy"
	settingGhAuditBin        = "gh_audit_bin"
	settingGhAuditArgs       = "gh_audit_args"
	settingGhAuditTimeout    = "gh_audit_timeout"
)

const (
	defaultGhIntervalMin  = 60
	minGhIntervalMin      = 5
	maxGhIntervalMin      = 1440
	defaultGhAuditTimeout = 180 * time.Second
	ghAuditCacheTTL       = 7 * 24 * time.Hour
	ghSnippetCap          = 500
	ghTick                = 30 * time.Second
)

// GhIntervalMinutes 读巡检间隔并钳制到 5..1440（分钟）。越界/非法一律回默认，
// 不让一个坏设置把巡检节奏变成秒级风暴。
func GhIntervalMinutes(pg *pgdb.DB) int {
	n := intSetting(pg, settingGhMonitorInterval, defaultGhIntervalMin)
	if n < minGhIntervalMin {
		n = defaultGhIntervalMin
	}
	if n > maxGhIntervalMin {
		n = maxGhIntervalMin
	}
	return n
}

// ClampGhIntervalMin 把 UI 保存的间隔钳制到合法区间（保存入口）。
func ClampGhIntervalMin(n int) int {
	if n < minGhIntervalMin {
		return minGhIntervalMin
	}
	if n > maxGhIntervalMin {
		return maxGhIntervalMin
	}
	return n
}

// ghMonitor 是 Server 持有的实例级巡检器。它的状态是实例状态，不是任务状态：
// 一条线索在运营者判定之前只是线索。
type ghMonitor struct {
	s *Server

	mu        sync.Mutex
	running   bool
	cancel    context.CancelFunc
	done      chan struct{}
	lastRun   time.Time
	lastError string
	// baseURL 供测试指向本地 httptest 服务器（空 = GitHub 公网 API）。
	baseURL string
}

func newGhMonitor(s *Server) *ghMonitor { return &ghMonitor{s: s} }

// ghEnabled 读总开关（默认关）。
func (m *ghMonitor) ghEnabled() bool {
	return m.s.m.pg.GetBool(settingGhMonitorEnabled, false)
}

// ghDue 报告距上轮是否已到间隔。lastRun 零值 = 从未跑过。
func ghDue(last time.Time, interval time.Duration, now time.Time) bool {
	if interval <= 0 {
		return false
	}
	return last.IsZero() || !now.Before(last.Add(interval))
}

// loop 每 30s 检查一次开关与间隔，到点跑一轮。单飞：与手动触发共用 RunNow。
func (m *ghMonitor) loop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(ghTick):
		}
		if m.ghEnabled() {
			m.RunNow(ctx)
		}
	}
}

// RunNow 启动一轮巡检；已有一轮在跑时返回 false（HTTP 侧转 409）。
func (m *ghMonitor) RunNow(ctx context.Context) bool {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	m.running = true
	m.cancel = cancel
	m.done = make(chan struct{})
	done := m.done
	m.mu.Unlock()

	go func() {
		defer close(done)
		defer func() {
			cancel()
			m.mu.Lock()
			m.running = false
			m.cancel = nil
			m.mu.Unlock()
		}()
		started := time.Now()
		err := m.runPass(runCtx)
		m.mu.Lock()
		m.lastRun = started
		if err != nil {
			m.lastError = err.Error()
		} else {
			m.lastError = ""
		}
		m.mu.Unlock()
		if err != nil {
			log.Printf("[ghintel] 本轮巡检未完整完成: %v", err)
		}
	}()
	return true
}

// Cancel 中断当前那轮巡检。返回 false = 没有在跑的轮。
func (m *ghMonitor) Cancel() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running || m.cancel == nil {
		return false
	}
	m.cancel()
	return true
}

// GhMonitorState 是 meta 接口的运行态投影。
type GhMonitorState struct {
	Running   bool      `json:"running"`
	LastRun   time.Time `json:"last_run"`
	LastError string    `json:"last_error"`
}

func (m *ghMonitor) State() GhMonitorState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return GhMonitorState{Running: m.running, LastRun: m.lastRun, LastError: m.lastError}
}

// Wait 等当前那轮结束（测试用；控制台轮询 meta）。
func (m *ghMonitor) Wait() {
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()
	if done != nil {
		<-done
	}
}

// runPass 是一轮完整巡检：加载启用的检索与规则、令牌建池、逐条跑 Monitor、
// 新线索落台账并按需推送。任何一步失败都汇进返回错误（下轮照常重试），
// 一条检索失败不挡其余检索。
func (m *ghMonitor) runPass(ctx context.Context) error {
	pg := m.s.m.pg
	queries, err := pg.ListGhQueries(ctx)
	if err != nil {
		return fmt.Errorf("读取检索失败：%w", err)
	}
	tokens, err := pg.ListGhTokens(ctx)
	if err != nil {
		return fmt.Errorf("读取令牌失败：%w", err)
	}
	if len(tokens) == 0 {
		return errors.New("未配置 GitHub 令牌：先在 GitHub 情报页添加至少一个令牌")
	}
	pool := ghintel.NewPool(toGhintelTokens(tokens))
	proxy := strings.TrimSpace(settingString(pg, settingGhProxy))
	client, err := ghintel.New(ghintel.Config{Base: m.baseURL, Proxy: proxy, Pool: pool})
	if err != nil {
		return err
	}
	rules, err := m.enabledRules(ctx)
	if err != nil {
		return err
	}

	mon := &ghintel.Monitor{Client: client, Rules: rules}
	var errs []string
	for _, q := range queries {
		if ctx.Err() != nil {
			errs = append(errs, "巡检已取消")
			break
		}
		st, err := pg.GetGhQueryState(ctx, q.ID)
		if err != nil {
			errs = append(errs, fmt.Sprintf("查询 %s：%v", q.Name, err))
			continue
		}
		res, err := m.runQuery(ctx, mon, q, st)
		if err != nil {
			errs = append(errs, fmt.Sprintf("查询 %s：%v", q.Name, err))
		}
		for _, f := range res.New {
			if err := m.recordFinding(ctx, f, q, pool); err != nil {
				errs = append(errs, fmt.Sprintf("记录线索 %s 失败：%v", f.ID, err))
			}
		}
	}
	m.writeTokenStates(ctx, pool)
	return ghJoinErrs(errs...)
}

// enabledRules 读启用的规则集（行序即 Detect 的匹配顺序）。规则为空时照跑：
// 代码/提交检索不再产出凭据线索，仓储/issue 检索仍产出 keyword/asset 线索。
func (m *ghMonitor) enabledRules(ctx context.Context) ([]ghintel.Rule, error) {
	rows, err := m.s.m.pg.ListGhRules(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取检测规则失败：%w", err)
	}
	out := make([]ghintel.Rule, 0, len(rows))
	for _, r := range rows {
		if !r.Enabled {
			continue
		}
		out = append(out, ghintel.Rule{
			ID: r.ID, Name: r.Name, Category: r.Category, Severity: r.Severity,
			Pattern: r.Pattern, Entropy: r.Entropy,
		})
	}
	return out, nil
}

// runQuery 跑一条检索并把状态（baseline/last_run/last_error/seen）写回 PG。
func (m *ghMonitor) runQuery(ctx context.Context, mon *ghintel.Monitor, q pgdb.GhQuery, st pgdb.GhQueryState) (ghintel.RunResult, error) {
	state := &ghintel.State{Version: ghintel.StateVersion, Queries: map[string]ghintel.QueryState{
		q.ID: {Baseline: st.Baseline, LastRun: st.LastRun, LastError: st.LastError, Seen: st.Seen},
	}}
	mon.State = state
	gq := ghintel.Query{ID: q.ID, Name: q.Name, Syntax: q.Syntax, Kind: ghintel.Kind(q.Kind), Limit: q.MaxResults, Notify: q.Notify}
	res, runErr := mon.Run(ctx, gq)
	qs := state.Queries[q.ID]
	if qs.Seen == nil {
		qs.Seen = map[string]time.Time{}
	}
	next := pgdb.GhQueryState{Baseline: qs.Baseline, LastRun: qs.LastRun, LastError: qs.LastError, Seen: qs.Seen}
	if saveErr := m.s.m.pg.SaveGhQueryState(ctx, q.ID, next); saveErr != nil {
		if runErr != nil {
			return res, fmt.Errorf("%v（状态保存失败：%v）", runErr, saveErr)
		}
		return res, saveErr
	}
	return res, runErr
}

// recordFinding 落台账并按检索的 notify 开关推送。推送失败只记日志——
// 通知是便利功能，台账行才是产品本体。
func (m *ghMonitor) recordFinding(ctx context.Context, f ghintel.Finding, q pgdb.GhQuery, pool *ghintel.Pool) error {
	row := pgdb.GhFinding{
		ID: f.ID, QueryID: f.QueryID, Kind: string(f.Kind), Category: f.Category,
		RuleID: f.RuleID, RuleName: f.RuleName, Severity: f.Severity,
		Repo: f.Repo, Path: f.Path, Ref: f.Ref, SHA: f.SHA, URL: f.URL,
		Secret: f.Secret, Context: f.Context, Line: f.Line,
		FirstSeen: f.FirstSeen, LastSeen: f.LastSeen, Status: ghintel.StatusNew,
	}
	if err := m.s.m.pg.InsertGhFinding(ctx, row); err != nil {
		return err
	}
	if !q.Notify || f.Status != ghintel.StatusNew {
		return nil
	}
	snap := ghFindingSnapshot(f, redactTokenList(pool))
	if _, err := m.s.m.pg.AddNotificationEvent(ctx, notify.EventGitHubFinding, 0, snap); err != nil {
		log.Printf("[ghintel] 推送事件入队失败 finding=%s: %v", f.ID, err)
	}
	return nil
}

// ghFindingSnapshot 组装 github_finding 推送快照（镜像 4zrcin findingSnapshot；
// 片段截 500 字节、按 UTF-8 边界）。
func ghFindingSnapshot(f ghintel.Finding, tokens []ghintel.Token) notify.Snapshot {
	line := strconv.Itoa(f.Line)
	if f.Line == 0 {
		line = ""
	}
	summary := f.RuleName
	if line != "" {
		summary += " · 第 " + line + " 行"
	}
	return notify.Snapshot{
		Kind:     notify.EventGitHubFinding,
		Name:     ghClipUTF8(f.Repo+" · "+f.Path, 200),
		Severity: f.Severity,
		Summary:  summary,
		Details: []notify.Detail{
			{Key: "category", Label: "类别", Value: f.Category},
			{Key: "rule", Label: "规则", Value: f.RuleName},
			{Key: "severity", Label: "级别", Value: f.Severity},
			{Key: "repo", Label: "仓库", Value: f.Repo},
			{Key: "path", Label: "路径", Value: f.Path},
			{Key: "commit", Label: "提交", Value: f.SHA},
			{Key: "url", Label: "链接", Value: f.URL},
			{Key: "snippet", Label: "命中片段", Value: ghClipUTF8(f.Context, ghSnippetCap)},
			{Key: "secret", Label: "原值", Value: ghRedactTokens(f.Secret, tokens)},
		},
	}
}

// ghClipUTF8 按 UTF-8 边界截断。
func ghClipUTF8(v string, max int) string {
	if max <= 0 || len(v) <= max {
		if max <= 0 {
			return ""
		}
		return v
	}
	cut := max
	for cut > 0 && v[cut]&0xc0 == 0x80 {
		cut--
	}
	return v[:cut]
}

func ghJoinErrs(msgs ...string) error {
	var parts []string
	for _, msg := range msgs {
		if strings.TrimSpace(msg) != "" {
			parts = append(parts, msg)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return errors.New(strings.Join(parts, "；"))
}

func toGhintelTokens(tokens []pgdb.GhToken) []ghintel.Token {
	out := make([]ghintel.Token, 0, len(tokens))
	for _, t := range tokens {
		out = append(out, ghintel.Token{Label: t.Label, Value: t.Value})
	}
	return out
}

// writeTokenStates 把池学到的健康状态写回（active/cooling/invalid + last_used）。
func (m *ghMonitor) writeTokenStates(ctx context.Context, pool *ghintel.Pool) {
	for _, st := range pool.Status() {
		state := "active"
		switch st.State {
		case ghintel.TokenCooldown:
			state = "cooling"
		case ghintel.TokenInvalid:
			state = "invalid"
		}
		if err := m.s.m.pg.SaveGhTokenState(ctx, st.Label, state, st.LastUsed, st.CooldownUntil); err != nil {
			log.Printf("[ghintel] 令牌状态写回失败 label=%s: %v", st.Label, err)
		}
	}
}

// ── 审计门 ────────────────────────────────────────────────────────────────

type ghAuditCacheFile struct {
	CreatedAt time.Time     `json:"created_at"`
	Verdict   audit.Verdict `json:"verdict"`
}

// auditConfig 读审计程序的运行配置。
func (m *ghMonitor) auditConfig() (bin string, args []string, timeout time.Duration, err error) {
	pg := m.s.m.pg
	bin = strings.TrimSpace(settingString(pg, settingGhAuditBin))
	if raw := strings.TrimSpace(settingString(pg, settingGhAuditArgs)); raw != "" {
		if e := json.Unmarshal([]byte(raw), &args); e != nil {
			return "", nil, 0, fmt.Errorf("gh_audit_args 不是 JSON 数组：%w", e)
		}
	}
	timeout = defaultGhAuditTimeout
	if raw := strings.TrimSpace(settingString(pg, settingGhAuditTimeout)); raw != "" {
		if n, e := strconv.Atoi(raw); e == nil && n > 0 {
			timeout = time.Duration(n) * time.Second
		}
	}
	return bin, args, timeout, nil
}

// AuditFinding 审计一条线索的来源文件并把结论写回台账。任何失败（取文件失败、
// 隔离失败、审计进程失败、超时、报告缺失）都是 dangerous 结论，绝不静默。
// found=false 表示线索不存在（HTTP 层 404）；err 只在「结论写回台账」失败时非 nil。
func (m *ghMonitor) AuditFinding(ctx context.Context, id string) (verdict audit.Verdict, found bool, err error) {
	pg := m.s.m.pg
	f, err := pg.GetGhFinding(ctx, id)
	if err != nil {
		return ghFailClosed("读取线索失败：" + err.Error()), false, nil
	}
	if f == nil {
		return audit.Verdict{}, false, nil
	}
	verdict = m.auditContent(ctx, f.Repo, f.Path, f.Ref, f.SHA, f.URL)
	if err := pg.SetGhFindingAudit(ctx, id, string(verdict.Level), verdict.Summary, verdict.ReportDir); err != nil {
		return verdict, true, fmt.Errorf("审计结论写入线索失败：%w", err)
	}
	return verdict, true, nil
}

// auditContent 是文件审计的核心：取文件 → 隔离 → 缓存/外审。同 4zrcin auditLead。
func (m *ghMonitor) auditContent(ctx context.Context, repo, path, ref, sha, url string) audit.Verdict {
	tokens, err := m.s.m.pg.ListGhTokens(ctx)
	if err != nil {
		return ghFailClosed(err.Error())
	}
	if len(tokens) == 0 {
		return ghFailClosed("未配置 GitHub 令牌，无法取回审计文件")
	}
	client, err := ghintel.New(ghintel.Config{
		Base:  m.baseURL,
		Proxy: strings.TrimSpace(settingString(m.s.m.pg, settingGhProxy)),
		Pool:  ghintel.NewPool(toGhintelTokens(tokens)),
	})
	if err != nil {
		return ghFailClosed(ghRedactTokens(err.Error(), toGhintelTokens(tokens)))
	}
	body, usedRef, err := ghFetchAuditFile(ctx, client, repo, path, ref, sha)
	if err != nil {
		if ctx.Err() != nil {
			return ghFailClosed("审计超时或被取消，按 fail closed 处理")
		}
		return ghFailClosed("GitHub 文件读取失败：" + ghRedactTokens(err.Error(), toGhintelTokens(tokens)))
	}
	dataDir := m.s.dataDir
	store := quarantine.New(filepath.Join(dataDir, "ghintel", "quarantine"))
	entry, err := store.Put(body, quarantine.Meta{Repo: repo, Path: path, Ref: usedRef, SHA: sha, URL: url})
	if err != nil {
		return ghFailClosed("第三方文件隔离失败：" + ghRedactTokens(err.Error(), toGhintelTokens(tokens)))
	}

	auditDir := filepath.Join(dataDir, "ghintel", "audit")
	cachePath := filepath.Join(auditDir, entry.SHA+".json")
	if verdict, cached := ghLoadAuditCache(cachePath, time.Now()); cached {
		return verdict
	}
	bin, args, timeout, cfgErr := m.auditConfig()
	if cfgErr != nil {
		return ghFailClosed("审计配置无效：" + cfgErr.Error())
	}
	runner := audit.Runner{Bin: bin, Args: args, Timeout: timeout, Dir: auditDir}
	verdict, _ := runner.Audit(ctx, entry.Dir, entry.Meta)
	if ghAuditCacheable(verdict) {
		_ = ghSaveAuditCache(cachePath, verdict)
	}
	return verdict
}

// ghFetchAuditFile 先试记录的 ref（空则用 blob SHA），再退回默认分支。
// 代码检索条目携带的是 blob SHA，GitHub 不接受它当 ref；没有退路的话
// 每条代码线索都会在到达审计器之前 fail closed。
func ghFetchAuditFile(ctx context.Context, client *ghintel.Client, repo, path, ref, sha string) ([]byte, string, error) {
	tryRef := strings.TrimSpace(ref)
	if tryRef == "" {
		tryRef = strings.TrimSpace(sha)
	}
	if tryRef != "" {
		body, err := client.File(ctx, repo, path, tryRef)
		if err == nil {
			return body, tryRef, nil
		}
		if ctx.Err() != nil {
			return nil, "", err
		}
	}
	body, err := client.File(ctx, repo, path, "")
	return body, "", err
}

func ghFailClosed(reason string) audit.Verdict {
	return audit.Verdict{Level: audit.LevelDangerous, Summary: reason}
}

func ghLoadAuditCache(path string, now time.Time) (audit.Verdict, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return audit.Verdict{}, false
	}
	var cached ghAuditCacheFile
	if err := json.Unmarshal(raw, &cached); err != nil {
		return audit.Verdict{}, false
	}
	if cached.CreatedAt.IsZero() || cached.Verdict.Level == "" {
		return audit.Verdict{}, false
	}
	age := now.Sub(cached.CreatedAt)
	if age < -time.Minute || age > ghAuditCacheTTL {
		return audit.Verdict{}, false
	}
	if cached.Verdict.ReportDir != "" {
		info, err := os.Stat(filepath.Join(cached.Verdict.ReportDir, "findings.json"))
		if err != nil || info.IsDir() {
			return audit.Verdict{}, false
		}
	}
	return cached.Verdict, true
}

func ghSaveAuditCache(path string, verdict audit.Verdict) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(ghAuditCacheFile{CreatedAt: time.Now().UTC(), Verdict: verdict}, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ghAuditCacheable 只缓存有真实报告支撑的结论：审计程序没配/挂掉这类
// 瞬态失败不进 7 天缓存。
func ghAuditCacheable(verdict audit.Verdict) bool {
	if verdict.ReportDir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(verdict.ReportDir, "findings.json"))
	return err == nil && !info.IsDir()
}

func ghRedactTokens(text string, tokens []ghintel.Token) string {
	for _, tok := range tokens {
		if v := strings.TrimSpace(tok.Value); v != "" {
			text = strings.ReplaceAll(text, v, "[REDACTED]")
		}
	}
	return text
}

// redactTokenList 是推送侧的令牌脱敏列表：池的 Status 不含令牌原值，
// 线索行的 secret 本来就与令牌无关，替换是纵深防御而非必需路径。
func redactTokenList(pool *ghintel.Pool) []ghintel.Token {
	if pool == nil {
		return nil
	}
	var out []ghintel.Token
	for _, st := range pool.Status() {
		out = append(out, ghintel.Token{Label: st.Label})
	}
	return out
}

// ── Agent 工具的后端（agent.SetGhIntel 注入） ─────────────────────────────

// Search 实现 agent.GhIntel 的检索侧。命中与错误里的令牌值都被替换成
// [REDACTED]；令牌每次调用重读，轮换即刻生效。
func (m *ghMonitor) Search(ctx context.Context, query, kind string, limit int) ([]ghintel.Hit, error) {
	tokens, err := m.s.m.pg.ListGhTokens(ctx)
	if err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return nil, errors.New("未配置 GitHub 令牌：在 GitHub 情报页添加后重试")
	}
	raw := toGhintelTokens(tokens)
	client, err := ghintel.New(ghintel.Config{
		Base:  m.baseURL,
		Proxy: strings.TrimSpace(settingString(m.s.m.pg, settingGhProxy)),
		Pool:  ghintel.NewPool(raw),
	})
	if err != nil {
		return nil, errors.New(ghRedactTokens(err.Error(), raw))
	}
	hits, err := client.Search(ctx, ghintel.Query{Syntax: query, Kind: ghintel.Kind(kind), Limit: limit})
	if err != nil {
		return nil, errors.New(ghRedactTokens(err.Error(), raw))
	}
	for i := range hits {
		hits[i].Text = ghRedactTokens(hits[i].Text, raw)
		hits[i].Title = ghRedactTokens(hits[i].Title, raw)
		hits[i].URL = ghRedactTokens(hits[i].URL, raw)
	}
	return hits, nil
}

// GhFileResult 是 github_file 工具的单次结果（即 agent.GhFile）。
type GhFileResult = agent.GhFile

// Fetch 实现 agent.GhIntel 的文件侧：隔离 → 静态守卫 → 审计门。
// 静态 dangerous 或审计 dangerous/不可用都扣留正文；suspicious 附原因放行。
func (m *ghMonitor) Fetch(ctx context.Context, repo, path, ref string) GhFileResult {
	tokens, err := m.s.m.pg.ListGhTokens(ctx)
	if err != nil {
		return GhFileResult{Level: "dangerous", Summary: err.Error()}
	}
	if len(tokens) == 0 {
		return GhFileResult{Level: "dangerous", Summary: "未配置 GitHub 令牌，无法取回文件"}
	}
	raw := toGhintelTokens(tokens)
	client, err := ghintel.New(ghintel.Config{
		Base:  m.baseURL,
		Proxy: strings.TrimSpace(settingString(m.s.m.pg, settingGhProxy)),
		Pool:  ghintel.NewPool(raw),
	})
	if err != nil {
		return GhFileResult{Level: "dangerous", Summary: ghRedactTokens(err.Error(), raw)}
	}
	body, err := client.File(ctx, repo, path, ref)
	if err != nil {
		if ctx.Err() != nil {
			return GhFileResult{Level: "dangerous", Summary: "读取超时或被取消"}
		}
		return GhFileResult{Level: "dangerous", Summary: "GitHub 文件读取失败：" + ghRedactTokens(err.Error(), raw)}
	}
	risk := ghintel.Inspect(string(body))
	dataDir := m.s.dataDir
	entry, err := quarantine.New(filepath.Join(dataDir, "ghintel", "quarantine")).Put(body, quarantine.Meta{
		Repo: repo, Path: path, Ref: ref,
		URL: fmt.Sprintf("https://github.com/%s/blob/%s/%s", repo, ref, path),
	})
	if err != nil {
		return GhFileResult{Level: "dangerous", Summary: "第三方文件隔离失败：" + ghRedactTokens(err.Error(), raw), Reasons: risk.Reasons}
	}
	auditDir := filepath.Join(dataDir, "ghintel", "audit")
	cachePath := filepath.Join(auditDir, entry.SHA+".json")
	var verdict audit.Verdict
	if v, cached := ghLoadAuditCache(cachePath, time.Now()); cached {
		verdict = v
	} else {
		bin, args, timeout, cfgErr := m.auditConfig()
		if cfgErr != nil {
			verdict = ghFailClosed("审计配置无效：" + cfgErr.Error())
		} else {
			runner := audit.Runner{Bin: bin, Args: args, Timeout: timeout, Dir: auditDir}
			verdict, _ = runner.Audit(ctx, entry.Dir, entry.Meta)
			if ghAuditCacheable(verdict) {
				_ = ghSaveAuditCache(cachePath, verdict)
			}
		}
	}
	level := ghCombineLevel(risk.Level, string(verdict.Level))
	out := GhFileResult{Level: level, Summary: verdict.Summary, Report: verdict.ReportDir, Reasons: risk.Reasons}
	if level == "dangerous" {
		return out // 正文扣留
	}
	out.Body = body
	return out
}

func ghCombineLevel(static, auditLevel string) string {
	if static == ghintel.RiskDangerous || auditLevel == "dangerous" {
		return "dangerous"
	}
	if static == ghintel.RiskSuspicious || auditLevel == "suspicious" {
		return "suspicious"
	}
	return "safe"
}
