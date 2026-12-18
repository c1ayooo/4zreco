package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/c1ayooo/4zreco/tlsmgr"
)

func TestNormalizeRequestHost(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"example.com", "example.com", true},
		{"Example.COM.:8787", "example.com", true},
		{"example.com.", "example.com", true},
		{"127.0.0.1:8787", "127.0.0.1", true},
		{"[::1]:8787", "::1", true},
		{"[::ffff:127.0.0.1]:8787", "127.0.0.1", true},
		{"::1", "", false},
		{"fe80::1%eth0", "", false},
		{"", "", false},
		{"bad host", "", false},
		{"example.com/path", "", false},
	}
	for _, tc := range cases {
		got, ok := normalizeRequestHost(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("normalizeRequestHost(%q) = (%q,%v)，期望 (%q,%v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestParseHostAllowlist(t *testing.T) {
	rules, err := parseHostAllowlist("example.com\n*.example.org\n127.0.0.1\n10.0.0.0/8\n::1\nfd00::/8\n")
	if err != nil {
		t.Fatalf("合法列表解析失败：%v", err)
	}
	if len(rules) != 6 {
		t.Fatalf("应解析 6 条，得到 %d", len(rules))
	}
	p := adminPolicy{Hosts: rules}
	for _, host := range []string{"example.com", "a.example.org", "127.0.0.1", "10.1.2.3", "::1", "fd00::1"} {
		if !p.allowsHost(host) {
			t.Fatalf("%s 应命中白名单", host)
		}
	}
	for _, host := range []string{"example.org", "example.com.evil", "11.0.0.1", "127.0.0.2"} {
		if p.allowsHost(host) {
			t.Fatalf("%s 不应命中白名单", host)
		}
	}
	for _, bad := range []string{"*", "example.com:8787", "bad host", "中文.example", "*.", "a..b", "10.0.0.0/99"} {
		if _, err := parseHostAllowlist(bad); err == nil {
			t.Fatalf("%q 应被拒绝", bad)
		}
	}
}

// 上限按“非空条目”计算：空行与末尾换行不能把 64 条合法规则挤成超限。
func TestParseHostAllowlistRuleLimit(t *testing.T) {
	var b strings.Builder
	for i := 0; i < maxHostRules; i++ {
		fmt.Fprintf(&b, "h%d.example.com\n\n", i)
	}
	rules, err := parseHostAllowlist(b.String())
	if err != nil || len(rules) != maxHostRules {
		t.Fatalf("%d 条（含空行与末尾换行）应通过：n=%d err=%v", maxHostRules, len(rules), err)
	}
	b.WriteString("overflow.example.com\n")
	if _, err := parseHostAllowlist(b.String()); err == nil {
		t.Fatal("第 65 条应被拒绝")
	}
}

func TestAdminGuardHost(t *testing.T) {
	rules, err := parseHostAllowlist("panel.example.com\n*.apps.example.com\n10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	s.adminCfg.Store(adminPolicy{HostsEnabled: true, Hosts: rules})
	okHandler := s.adminGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	serve := func(method, path, host, remote string, xfh string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Host = host
		req.RemoteAddr = remote
		if xfh != "" {
			req.Header.Set("X-Forwarded-Host", xfh)
		}
		w := httptest.NewRecorder()
		okHandler.ServeHTTP(w, req)
		return w
	}

	good := []string{"panel.example.com", "Panel.Example.COM.:8787", "a.apps.example.com", "10.1.2.3"}
	for _, h := range good {
		if w := serve(http.MethodGet, "/api/version", h, "203.0.113.9:4444", ""); w.Code != http.StatusOK {
			t.Fatalf("Host %q 应放行，得到 %d: %s", h, w.Code, w.Body.String())
		}
	}
	// 关键回归：回环 Host 值不能成为远程请求的通行证（不按值隐式放行）。
	for _, h := range []string{"127.0.0.1", "localhost", "[::ffff:127.0.0.1]"} {
		w := serve(http.MethodGet, "/api/version", h, "203.0.113.9:4444", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("远程来源的 Host %q 必须 400，得到 %d", h, w.Code)
		}
		if strings.Contains(w.Body.String(), h) {
			t.Fatalf("400 响应不得回显 Host：%s", w.Body.String())
		}
	}

	// 回环来源的健康探活是唯一豁免；其它路径仍需白名单。
	if w := serve(http.MethodGet, "/api/health", "evil.example", "127.0.0.1:5555", ""); w.Code != http.StatusOK {
		t.Fatalf("回环健康探活应豁免，得到 %d", w.Code)
	}
	if w := serve(http.MethodGet, "/api/health", "evil.example", "203.0.113.9:4444", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非回环健康探活仍需 Host 白名单，得到 %d", w.Code)
	}
	if w := serve(http.MethodGet, "/api/version", "evil.example", "127.0.0.1:5555", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("回环来源访问非健康端点仍需白名单，得到 %d", w.Code)
	}

	// 公开版信任口径：仅回环来源（同机反代）采信 XFH，取最后一个非空值；
	// 远程直连来源的 XFH 一律忽略，Host 落回 r.Host。
	s.adminCfg.Store(adminPolicy{HostsEnabled: true, Hosts: rules})
	if w := serve(http.MethodGet, "/api/version", "127.0.0.1:8787", "127.0.0.1:5555", "evil.example, panel.example.com"); w.Code != http.StatusOK {
		t.Fatalf("回环来源的 XFH 最后一个值应生效，得到 %d", w.Code)
	}
	if w := serve(http.MethodGet, "/api/version", "127.0.0.1:8787", "203.0.113.9:4444", "panel.example.com"); w.Code != http.StatusBadRequest {
		t.Fatalf("非回环来源的 XFH 必须忽略，得到 %d", w.Code)
	}

	// 管理员显式把回环 Host 值写进白名单时才放行；隐式放行才是缺陷。
	loopRules, err := parseHostAllowlist("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	s.adminCfg.Store(adminPolicy{HostsEnabled: true, Hosts: loopRules})
	if w := serve(http.MethodGet, "/api/version", "127.0.0.1:8787", "203.0.113.9:4444", ""); w.Code != http.StatusOK {
		t.Fatalf("显式白名单中的 127.0.0.1 应放行，得到 %d", w.Code)
	}

	// 全关时完全透传（含任意 Host）。
	s2 := &Server{}
	off := s2.adminGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "anything.example"
	req.RemoteAddr = "203.0.113.9:4444"
	w := httptest.NewRecorder()
	off.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("全关时应透传，得到 %d", w.Code)
	}
}

func TestTLSEffectiveAddrModeOffUsesSaved(t *testing.T) {
	tm, err := tlsmgr.New(t.TempDir())
	if err != nil {
		t.Fatalf("tlsmgr.New: %v", err)
	}
	s := &Server{tlsMgr: tm}
	if err := tm.ApplySettings(tlsmgr.Settings{Mode: tlsmgr.ModeOff, HTTPSAddr: ":9123"}); err != nil {
		t.Fatal(err)
	}
	if got := s.TLSEffectiveAddr(":8787"); got != ":8787" {
		t.Fatalf("未保存地址时应回退 -addr，得到 %q", got)
	}
	s.tlsAddrSaved.Store(true)
	if got := s.TLSEffectiveAddr(":8787"); got != ":9123" {
		t.Fatalf("off 模式也应使用已保存地址，得到 %q", got)
	}
}
