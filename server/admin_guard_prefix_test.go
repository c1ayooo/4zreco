package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestValidateAdminPrefix(t *testing.T) {
	good := []string{"/p-abc", "/p-0123456789abcdef", "/A_b-9", "/" + strings.Repeat("a", 64)}
	for _, p := range good {
		if got, err := validateAdminPrefix(p); err != nil || got != p {
			t.Fatalf("%q 应通过：%q %v", p, got, err)
		}
	}
	bad := []string{"", "p-abc", "/p-abc/", "/ab", "/" + strings.Repeat("a", 65), "/p abc", "/p/abc", "/api", "/api/x", "/_next", "/login", "/setup"}
	for _, p := range bad {
		if _, err := validateAdminPrefix(p); err == nil {
			t.Fatalf("%q 应被拒绝", p)
		}
	}
	gen, err := generateAdminPrefix()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := validateAdminPrefix(gen); err != nil || !strings.HasPrefix(gen, "/p-") || len(gen) != 19 {
		t.Fatalf("生成前缀不符合规则：%q %v", gen, err)
	}
}

func TestApplyBasePrefixTwoPass(t *testing.T) {
	in := []byte(`<script src="/__PJ_BASE__/_next/a.js"></script><a href="\/__PJ_BASE__/login">x</a>__PJ_BASE__/bare`)
	out := string(applyBasePrefix(in, "/p-test"))
	for _, want := range []string{`/p-test/_next/a.js`, `\/p-test/login`, `p-test/bare`} {
		if !strings.Contains(out, want) {
			t.Fatalf("替换结果缺少 %q：%s", want, out)
		}
	}
	if strings.Contains(out, webBaseSentinel) {
		t.Fatalf("仍有哨兵残留：%s", out)
	}
	closed := string(applyBasePrefix([]byte(`"/__PJ_BASE__/_next/a.js"`), ""))
	if closed != `"/_next/a.js"` {
		t.Fatalf("关闭时哨兵应替换为空串：%s", closed)
	}
}

func TestAdminGuardPrefix(t *testing.T) {
	s := &Server{}
	s.adminCfg.Store(adminPolicy{PrefixEnabled: true, Prefix: "/p-test"})
	var seenPath, seenQuery string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath, seenQuery = r.URL.Path, r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
	})
	h := s.adminGuard(next)

	serve := func(method, target, remote string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		req.Host = "panel.example.com"
		req.RemoteAddr = remote
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	const remote = "203.0.113.9:4444"

	for _, target := range []string{"/", "/p-wrong/", "/p-testx/", "//p-test/", "/p-test/./x", "/p-test//x", "/p-test/../x", "/p-test/%2f", "/p-test/%5c", "/p-test/%2e%2e", "/p-test/%2E%2E/x", "/p-test/a\\b"} {
		if w := serve(http.MethodGet, target, remote); w.Code != http.StatusNotFound {
			t.Fatalf("%s 应 404，得到 %d", target, w.Code)
		}
	}
	if w := serve(http.MethodGet, "/p-test", remote); w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/p-test/" {
		t.Fatalf("精确前缀应 301 到 /p-test/，得到 %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := serve(http.MethodGet, "/p-test?x=1", remote); w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/p-test/?x=1" {
		t.Fatalf("精确前缀应保留查询串，得到 %d %q", w.Code, w.Header().Get("Location"))
	}

	seenPath, seenQuery = "", ""
	if w := serve(http.MethodGet, "/p-test/api/version?a=b", remote); w.Code != http.StatusOK {
		t.Fatalf("正确前缀应 200，得到 %d", w.Code)
	}
	if seenPath != "/api/version" || seenQuery != "a=b" {
		t.Fatalf("剥离后路径/查询串错误：%q %q", seenPath, seenQuery)
	}
	if w := serve(http.MethodGet, "/p-test/", remote); w.Code != http.StatusOK || seenPath != "/" {
		t.Fatalf("前缀根应映射到 /：%d %q", w.Code, seenPath)
	}
	if w := serve(http.MethodGet, "/p-test/api/health", remote); w.Code != http.StatusOK || seenPath != "/api/health" {
		t.Fatalf("前缀下健康探活：%d %q", w.Code, seenPath)
	}

	// 唯一豁免：回环来源的根 /api/health。
	if w := serve(http.MethodGet, "/api/health", "127.0.0.1:5555"); w.Code != http.StatusOK {
		t.Fatalf("回环根健康探活应放行，得到 %d", w.Code)
	}
	if w := serve(http.MethodGet, "/api/health", remote); w.Code != http.StatusNotFound {
		t.Fatalf("非回环根健康探活应 404，得到 %d", w.Code)
	}
	if w := serve(http.MethodGet, "/api/version", "127.0.0.1:5555"); w.Code != http.StatusNotFound {
		t.Fatalf("回环非健康端点也必须在前缀下，得到 %d", w.Code)
	}
}

func TestPrefixLocationWriterAndFlusher(t *testing.T) {
	s := &Server{}
	s.adminCfg.Store(adminPolicy{PrefixEnabled: true, Prefix: "/p-test"})
	h := s.adminGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := w.(http.Flusher); !ok {
			t.Error("包装后的 Writer 必须实现 http.Flusher")
			return
		}
		w.Header().Set("Location", "/login")
		w.WriteHeader(http.StatusFound)
		w.(http.Flusher).Flush()
	}))
	req := httptest.NewRequest(http.MethodGet, "/p-test/api/x", nil)
	req.Host = "panel.example.com"
	req.RemoteAddr = "203.0.113.9:4444"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if got := w.Header().Get("Location"); got != "/p-test/login" {
		t.Fatalf("Location 应补前缀，得到 %q", got)
	}
	if !w.Flushed {
		t.Fatal("Flush 未透传到下层 Writer")
	}

	// 已带前缀/绝对 URL/协议相对 URL 不重复补。
	cases := map[string]string{
		"/p-test/login": "/p-test/login",
		"https://e/x":   "https://e/x",
		"//e/x":         "//e/x",
		"/p-test-other": "/p-test/p-test-other",
	}
	for in, want := range cases {
		w := httptest.NewRecorder()
		pw := &prefixLocationWriter{ResponseWriter: w, prefix: "/p-test"}
		pw.Header().Set("Location", in)
		pw.WriteHeader(http.StatusFound)
		if got := w.Header().Get("Location"); got != want {
			t.Fatalf("Location %q => %q，期望 %q", in, got, want)
		}
	}
}

// 前缀配置的落库、即时生效、关闭后保留与即时回退（API + guard 全链路）。
func TestAdminHardeningPrefixPersistAndGuard(t *testing.T) {
	m, err := NewManager(tempDir(t), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	td := tempDir(t)
	s := New(context.Background(), m, td, td, td)
	defer s.Close()

	oldHash, hadHash, _ := m.pg.GetSetting(authPassKey)
	defer func() {
		if hadHash {
			_ = m.pg.SetSetting(authPassKey, oldHash)
		} else {
			_ = m.pg.DeleteSetting(authPassKey)
		}
		for _, k := range []string{adminPrefixEnabledKey, adminPrefixKey, adminHostsEnabledKey, adminHostsKey} {
			_ = m.pg.DeleteSetting(k)
		}
		s.reloadAdminGuard()
	}()
	hash, err := bcrypt.GenerateFromPassword([]byte("test-pass-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.pg.SetSetting(authPassKey, string(hash)); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{adminPrefixEnabledKey, adminPrefixKey, adminHostsEnabledKey, adminHostsKey} {
		_ = m.pg.DeleteSetting(k)
	}
	s.reloadAdminGuard()
	loginLimit.recordSuccess("192.0.2.2")

	call := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/admin/hardening", strings.NewReader(body))
		req.RemoteAddr = "192.0.2.2:1234"
		req.Host = "panel.example.com"
		w := httptest.NewRecorder()
		s.adminHardeningPut(w, req)
		return w
	}

	if w := call(`{"current_password":"test-pass-123","path_prefix_enabled":true,"path_prefix":"/api"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("保留段应 400，得到 %d: %s", w.Code, w.Body.String())
	}
	if w := call(`{"current_password":"test-pass-123","path_prefix_enabled":true,"path_prefix":"/p-testpersist"}`); w.Code != http.StatusOK {
		t.Fatalf("保存前缀应 200，得到 %d: %s", w.Code, w.Body.String())
	}
	if v, ok, _ := m.pg.GetSetting(adminPrefixEnabledKey); !ok || v != "1" {
		t.Fatalf("前缀开关未落库：%q/%v", v, ok)
	}
	if v, ok, _ := m.pg.GetSetting(adminPrefixKey); !ok || v != "/p-testpersist" {
		t.Fatalf("前缀未落库：%q/%v", v, ok)
	}
	p := s.currentAdminPolicy()
	if !p.PrefixEnabled || p.Prefix != "/p-testpersist" {
		t.Fatalf("快照未生效：%+v", p)
	}

	guard := s.adminGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen-Path", r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	serve := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Host = "panel.example.com"
		req.RemoteAddr = "203.0.113.9:4444"
		w := httptest.NewRecorder()
		guard.ServeHTTP(w, req)
		return w
	}
	if w := serve("/"); w.Code != http.StatusNotFound {
		t.Fatalf("根路径应 404，得到 %d", w.Code)
	}
	if w := serve("/p-testpersist/"); w.Code != http.StatusOK || w.Header().Get("X-Seen-Path") != "/" {
		t.Fatalf("前缀根应 200 且剥离为 /：%d %q", w.Code, w.Header().Get("X-Seen-Path"))
	}
	if w := serve("/p-testpersist/api/version"); w.Code != http.StatusOK || w.Header().Get("X-Seen-Path") != "/api/version" {
		t.Fatalf("前缀 API 未正确剥离：%d %q", w.Code, w.Header().Get("X-Seen-Path"))
	}

	// 关闭前缀：值保留，guard 立即回到根路径服务。
	if w := call(`{"current_password":"test-pass-123","path_prefix_enabled":false}`); w.Code != http.StatusOK {
		t.Fatalf("关闭前缀应 200，得到 %d: %s", w.Code, w.Body.String())
	}
	if v, ok, _ := m.pg.GetSetting(adminPrefixKey); !ok || v != "/p-testpersist" {
		t.Fatalf("关闭后前缀值应保留：%q/%v", v, ok)
	}
	if w := serve("/"); w.Code != http.StatusOK {
		t.Fatalf("关闭前缀后根路径应 200，得到 %d", w.Code)
	}
}
