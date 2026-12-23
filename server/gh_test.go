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

// ghTestHarness 起一个带假 GitHub API 的测试环境（无 PG 跳过）。
// 假服务器只实现 /search/repositories：payloads 按调用次序逐次返回。
func ghTestHarness(t *testing.T, searchPayloads [][]map[string]any) (*Server, *httptest.Server) {
	t.Helper()
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("database unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { if m != nil { _ = m.Close() } }) // 修复：Manager 池此前不关，server 包 53300 的另一半根因
	if m.pg == nil {
		t.Skip("postgres unavailable — skipping")
	}
	// 清掉上一轮测试残留（共享测试库）；结束后同样清理，保证幂等。
	ghResetTables(t, m)
	t.Cleanup(func() { ghResetTables(t, m) })
	td := t.TempDir()
	s := newTestServer(t, context.Background(), m, td, td, td)

	var call int
	var mu = make(chan struct{}, 1)
	mu <- struct{}{}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/search/"):
			<-mu
			idx := call
			if idx < len(searchPayloads) {
				call++
				mu <- struct{}{}
				w.Header().Set("Content-Type", "application/json")
				items := searchPayloads[idx]
				if items == nil {
					items = []map[string]any{}
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"total_count": len(items), "items": items})
				return
			}
			mu <- struct{}{}
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 0, "items": []map[string]any{}})
		default:
			// contents/commits 等一律 404：审计取文件走 fail-closed 路径。
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fake.Close)
	s.gh.baseURL = fake.URL
	return s, fake
}

type ghDo = func(method, path string, body any) (int, map[string]any)

func ghClient(t *testing.T, s *Server) ghDo {
	t.Helper()
	h := s.Handler()
	tok, err := s.issueSessionToken()
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return func(method, path string, body any) (int, map[string]any) {
		var r *http.Request
		if body != nil {
			b, _ := json.Marshal(body)
			r = httptest.NewRequest(method, path, bytes.NewReader(b))
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		r.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
}

func ghResetTables(t *testing.T, m *Manager) {
	t.Helper()
	ctx := context.Background()
	for _, stmt := range []string{
		`DELETE FROM gh_findings`, `DELETE FROM gh_query_state`, `DELETE FROM gh_queries`,
		`DELETE FROM gh_tokens`, `DELETE FROM notification_events`,
		`DELETE FROM settings WHERE key LIKE 'gh\_%'`,
	} {
		if _, err := m.pg.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("gh reset: %v", err)
		}
	}
}

func ghRepoItem(id int64, name string) map[string]any {
	return map[string]any{
		"id":          id,
		"full_name":   name,
		"html_url":    fmt.Sprintf("https://github.com/%s", name),
		"description": "test repo",
	}
}

func ghRunOnce(t *testing.T, s *Server, do ghDo) {
	t.Helper()
	code, out := do("POST", "/api/github/run", nil)
	if code != 202 {
		t.Fatalf("run: %d %v", code, out)
	}
	s.gh.Wait()
}

// 基线轮只记 seen 不产出；下一轮只报新增；同数据重复跑不再重复报。
// 状态持久在 PG（gh_query_state / gh_findings），token 健康状态写回。
func TestGhBaselineThenOnlyNew(t *testing.T) {
	s, _ := ghTestHarness(t, [][]map[string]any{
		{ghRepoItem(101, "owner/one")},
		{ghRepoItem(101, "owner/one"), ghRepoItem(102, "owner/two")},
		{ghRepoItem(101, "owner/one"), ghRepoItem(102, "owner/two")},
	})
	do := ghClient(t, s)
	pg := s.m.pg

	if code, out := do("PUT", "/api/github/tokens", map[string]any{
		"add": []map[string]string{{"label": "ci", "token": "ghp_abcdef1234567890"}},
	}); code != 200 {
		t.Fatalf("add token: %d %v", code, out)
	}
	if code, out := do("POST", "/api/github/queries", map[string]any{
		"name": "新仓库", "syntax": "stars:>100", "kind": "repositories", "limit": 10, "notify": true,
	}); code != 201 {
		t.Fatalf("create query: %d %v", code, out)
	}

	// 第一轮：基线，0 条新线索。
	ghRunOnce(t, s, do)
	findings, total, err := pg.ListGhFindings(context.Background(), ghFindingFilterAll())
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 || len(findings) != 0 {
		t.Fatalf("baseline pass must record nothing, got total=%d", total)
	}
	st, err := pg.GetGhQueryState(context.Background(), ghFirstQueryID(t, pg))
	if err != nil {
		t.Fatal(err)
	}
	if !st.Baseline || len(st.Seen) != 1 {
		t.Fatalf("baseline state: %+v", st)
	}

	// 第二轮：多了一个仓库 → 1 条新线索（notify=true → 推送事件入队）。
	ghRunOnce(t, s, do)
	_, total, _ = pg.ListGhFindings(context.Background(), ghFindingFilterAll())
	if total != 1 {
		t.Fatalf("second pass must add 1 finding, got %d", total)
	}
	n, _, err := pg.FanOutPendingEvents(context.Background(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("github_finding event must be enqueued, fanned=%d", n)
	}

	// 第三轮：同数据 → 不再新增；fold 后台账仍是 1 条。
	ghRunOnce(t, s, do)
	_, total, _ = pg.ListGhFindings(context.Background(), ghFindingFilterAll())
	if total != 1 {
		t.Fatalf("third pass must not duplicate, got %d", total)
	}

	// 令牌健康写回（假服务器不打 401/403 → active）。
	toks, err := pg.ListGhTokens(context.Background())
	if err != nil || len(toks) != 1 || toks[0].State != "active" || !toks[0].LastUsed.Valid {
		t.Fatalf("token writeback: %+v err=%v", toks, err)
	}
}

// 令牌 API 的响应永远只有掩码——原始值不进任何响应体。
func TestGhTokensMaskedEverywhere(t *testing.T) {
	s, _ := ghTestHarness(t, nil)
	do := ghClient(t, s)
	const raw = "ghp_supersecretvalue99"
	code, out := do("PUT", "/api/github/tokens", map[string]any{
		"add": []map[string]string{{"label": "main", "token": raw}},
	})
	if code != 200 {
		t.Fatalf("add: %d %v", code, out)
	}
	blob, _ := json.Marshal(out)
	if strings.Contains(string(blob), raw) {
		t.Fatalf("raw token leaked in response: %s", blob)
	}
	items, _ := out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items: %v", out)
	}
	first, _ := items[0].(map[string]any)
	masked, _ := first["masked"].(string)
	if masked != "ghp_…8999"[:4]+"…"+masked[len(masked)-4:] || !strings.Contains(masked, "…") {
		t.Fatalf("masked shape unexpected: %q", masked)
	}
	// GET 也只回掩码。
	code, out = do("GET", "/api/github/tokens", nil)
	blob, _ = json.Marshal(out)
	if code != 200 || strings.Contains(string(blob), raw) {
		t.Fatalf("GET leaks raw token: %d %s", code, blob)
	}
	// 重复标签 / 空值 / 带换行拒绝。
	if code, _ := do("PUT", "/api/github/tokens", map[string]any{
		"add": []map[string]string{{"label": "main", "token": "x"}},
	}); code != 400 {
		t.Fatalf("dup label must 400, got %d", code)
	}
	if code, _ := do("PUT", "/api/github/tokens", map[string]any{
		"add": []map[string]string{{"label": "e1", "token": ""}},
	}); code != 400 {
		t.Fatalf("empty token must 400, got %d", code)
	}
	if code, _ := do("PUT", "/api/github/tokens", map[string]any{
		"add": []map[string]string{{"label": "e2", "token": "a\nb"}},
	}); code != 400 {
		t.Fatalf("newline token must 400, got %d", code)
	}
}

// 审计 fail-closed：取不到文件/审计程序不可用 → 结论为 dangerous，仍 200，
// 且结论写回台账行。
func TestGhAuditFailClosedWritesDangerous(t *testing.T) {
	s, _ := ghTestHarness(t, nil)
	do := ghClient(t, s)
	pg := s.m.pg
	if err := pg.InsertGhFinding(context.Background(), ghServerFinding()); err != nil {
		t.Fatal(err)
	}
	if err := pg.SetSetting(settingGhAuditBin, "/nonexistent/gh-audit-bin"); err != nil {
		t.Fatal(err)
	}
	id := "auditfail00000001"
	code, out := do("POST", "/api/github/findings/"+id+"/audit", nil)
	if code != 200 {
		t.Fatalf("audit must return 200 even fail-closed: %d %v", code, out)
	}
	if lvl, _ := out["level"].(string); lvl != "dangerous" {
		t.Fatalf("fail-closed level must be dangerous, got %q (%v)", lvl, out)
	}
	f, err := pg.GetGhFinding(context.Background(), id)
	if err != nil || f == nil {
		t.Fatal(err)
	}
	if f.AuditLevel != "dangerous" || f.AuditSummary == "" || !f.AuditAt.Valid {
		t.Fatalf("verdict must be written to the finding row: %+v", f)
	}
	// 未知线索 → 404。
	if code, _ := do("POST", "/api/github/findings/nope/audit", nil); code != 404 {
		t.Fatalf("unknown finding must 404, got %d", code)
	}
}

// AgentSearch 的令牌脱敏：命中片段里混入的令牌原值必须被替换为 [REDACTED]。
func TestGhAgentSearchRedactsTokens(t *testing.T) {
	s, _ := ghTestHarness(t, nil)
	pg := s.m.pg
	const raw = "ghp_leakytoken123456"
	if err := pg.AddGhTokens(context.Background(), []db.GhToken{{Label: "t", Value: raw, State: "active"}}); err != nil {
		t.Fatal(err)
	}
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"total_count": 1,
			"items": []map[string]any{{
				"name": "a.env", "path": "a.env", "sha": "abc",
				"html_url": "https://github.com/o/r/blob/x/a.env",
				"repository": map[string]any{"full_name": "o/r", "id": 7},
				"text_matches": []map[string]string{{"fragment": "token=" + raw}},
			}},
		})
	}))
	defer echo.Close()
	s.gh.baseURL = echo.URL
	hits, err := s.gh.Search(context.Background(), "token", "code", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits: %d", len(hits))
	}
	if strings.Contains(hits[0].Text, raw) {
		t.Fatalf("raw token leaked in hit text: %q", hits[0].Text)
	}
	if !strings.Contains(hits[0].Text, "[REDACTED]") {
		t.Fatalf("hit text should carry [REDACTED]: %q", hits[0].Text)
	}
}

// 设置的间隔钳制：保存入口钳到 5..1440。
func TestGhSettingsIntervalClamp(t *testing.T) {
	s, _ := ghTestHarness(t, nil)
	do := ghClient(t, s)
	for _, tc := range []struct{ in, want int }{{1, 5}, {9999, 1440}, {90, 90}} {
		if code, out := do("PUT", "/api/github/settings", map[string]any{"interval_minutes": tc.in, "enabled": true}); code != 200 {
			t.Fatalf("settings: %d %v", code, out)
		}
		code, out := do("GET", "/api/github/meta", nil)
		if code != 200 {
			t.Fatalf("meta: %d", code)
		}
		got, _ := out["interval_minutes"].(float64)
		if int(got) != tc.want {
			t.Fatalf("interval %d → %d, want %d", tc.in, int(got), tc.want)
		}
		enabled, _ := out["enabled"].(bool)
		if !enabled {
			t.Fatal("enabled must roundtrip")
		}
	}
}

// ── 测试辅助（台账行与过滤） ─────────────────────────────────────────────

func ghFindingFilterAll() db.GhFindingFilter { return db.GhFindingFilter{Limit: 100} }

func ghServerFinding() db.GhFinding {
	now := time.Now().UTC()
	return db.GhFinding{
		ID: "auditfail00000001", QueryID: "q-a", Kind: "code", Category: "credential",
		RuleID: "r", RuleName: "规则", Severity: "high",
		Repo: "owner/repo", Path: "x.env", SHA: "abc",
		Secret: "AKIAEXAMPLE", Context: "k=v", Line: 1,
		FirstSeen: now, LastSeen: now, Status: "new",
	}
}

func ghFirstQueryID(t *testing.T, pg *db.DB) string {
	t.Helper()
	qs, err := pg.ListGhQueries(context.Background())
	if err != nil || len(qs) != 1 {
		t.Fatalf("queries: %v", err)
	}
	return qs[0].ID
}
