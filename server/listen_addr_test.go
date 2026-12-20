package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/c1ayooo/4zreco/tlsmgr"
)

func TestTLSResetAddrOff(t *testing.T) {
	m, err := NewManager(tempDir(t), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	td := tempDir(t)
	s := New(context.Background(), m, td, td, td)
	defer s.Close()

	// 先用 off 模式保存一个地址。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	if err := m.pg.SetSetting(settingTLSMode, string(tlsmgr.ModeOff)); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"mode":"off","https_addr":%q}`, addr)
	req := httptest.NewRequest(http.MethodPut, "/api/tls/settings", strings.NewReader(body))
	w := httptest.NewRecorder()
	s.tlsSaveSettings(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("off 模式保存地址应成功，得到 %d: %s", w.Code, w.Body.String())
	}
	if got := s.TLSEffectiveAddr(":8787"); got != addr {
		t.Fatalf("保存后应使用新地址，得到 %q", got)
	}
	if v, ok, _ := m.pg.GetSetting(settingTLSAddr); !ok || v != addr {
		t.Fatalf("设置未落库：%q/%v", v, ok)
	}

	// 真删除：回到 -addr。
	req = httptest.NewRequest(http.MethodPut, "/api/tls/settings", strings.NewReader(`{"mode":"off","reset_https_addr":true}`))
	w = httptest.NewRecorder()
	s.tlsSaveSettings(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("清空地址应成功，得到 %d: %s", w.Code, w.Body.String())
	}
	if _, ok, _ := m.pg.GetSetting(settingTLSAddr); ok {
		t.Fatal("清空后设置键应被删除")
	}
	if s.tlsAddrSaved.Load() {
		t.Fatal("清空后 tlsAddrSaved 应为 false")
	}
	if got := s.TLSEffectiveAddr(":8787"); got != ":8787" {
		t.Fatalf("清空后应回退 -addr，得到 %q", got)
	}

	// 非 off 模式不允许清空。
	_ = m.pg.SetSetting(settingTLSMode, string(tlsmgr.ModeSelfSigned))
	req = httptest.NewRequest(http.MethodPut, "/api/tls/settings", strings.NewReader(`{"mode":"selfsigned","reset_https_addr":true}`))
	w = httptest.NewRecorder()
	s.tlsSaveSettings(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非 off 模式清空地址应 400，得到 %d", w.Code)
	}
}

func TestTLSSaveOffSkipsTrialBindOnRuntimeAddr(t *testing.T) {
	m, err := NewManager(tempDir(t), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	td := tempDir(t)
	s := New(context.Background(), m, td, td, td)
	defer s.Close()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()
	_ = m.pg.SetSetting(settingTLSMode, string(tlsmgr.ModeOff))
	s.SetPlainRuntime(addr)

	body := fmt.Sprintf(`{"mode":"off","https_addr":%q}`, addr)
	req := httptest.NewRequest(http.MethodPut, "/api/tls/settings", strings.NewReader(body))
	w := httptest.NewRecorder()
	s.tlsSaveSettings(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("off 模式保存当前运行地址应跳过试绑，得到 %d: %s", w.Code, w.Body.String())
	}

	ln2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln2.Close()
	before := s.TLSSettings().HTTPSAddr
	body2 := fmt.Sprintf(`{"mode":"off","https_addr":%q}`, ln2.Addr().String())
	req2 := httptest.NewRequest(http.MethodPut, "/api/tls/settings", strings.NewReader(body2))
	w2 := httptest.NewRecorder()
	s.tlsSaveSettings(w2, req2)
	if w2.Code != http.StatusBadRequest {
		t.Fatalf("off 模式保存被占用端口应 400，得到 %d: %s", w2.Code, w2.Body.String())
	}
	if after := s.TLSSettings().HTTPSAddr; after != before {
		t.Fatalf("失败后应回滚地址：before=%s after=%s", before, after)
	}
}

func TestAdminHardeningPutAndGuard(t *testing.T) {
	m, err := NewManager(tempDir(t), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	td := tempDir(t)
	s := New(context.Background(), m, td, td, td)
	defer s.Close()

	// 准备一个已知密码，并在测试结束后恢复原值。
	oldHash, hadHash, _ := m.pg.GetSetting(authPassKey)
	defer func() {
		if hadHash {
			_ = m.pg.SetSetting(authPassKey, oldHash)
		} else {
			_ = m.pg.DeleteSetting(authPassKey)
		}
		_ = m.pg.DeleteSetting(adminHostsEnabledKey)
		_ = m.pg.DeleteSetting(adminHostsKey)
		s.reloadAdminGuard()
	}()
	hash, err := bcrypt.GenerateFromPassword([]byte("test-pass-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.pg.SetSetting(authPassKey, string(hash)); err != nil {
		t.Fatal(err)
	}
	_ = m.pg.DeleteSetting(adminHostsEnabledKey)
	_ = m.pg.DeleteSetting(adminHostsKey)
	s.reloadAdminGuard()
	loginLimit.recordSuccess("192.0.2.1")

	call := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/admin/hardening", strings.NewReader(body))
		req.RemoteAddr = "192.0.2.1:1234"
		req.Host = "panel.example.com"
		w := httptest.NewRecorder()
		s.adminHardeningPut(w, req)
		return w
	}

	// 403 而非 401（ARTEX 对照下放计划 P4）：会话有效前提下的再认证失败，
	// 不能让前端当成登录过期清会话跳转。
	if w := call(`{"current_password":"wrong","host_allow_enabled":true,"host_allowlist":"panel.example.com"}`); w.Code != http.StatusForbidden {
		t.Fatalf("错误密码应 403，得到 %d: %s", w.Code, w.Body.String())
	}
	time.Sleep(10 * time.Millisecond)

	// 当前 Host 不在新列表内：默认拒绝保存（自锁防护）。
	if w := call(`{"current_password":"test-pass-123","host_allow_enabled":true,"host_allowlist":"other.example.com"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("自锁应 400，得到 %d: %s", w.Code, w.Body.String())
	}

	if w := call(`{"current_password":"test-pass-123","host_allow_enabled":true,"host_allowlist":"panel.example.com"}`); w.Code != http.StatusOK {
		t.Fatalf("保存应成功，得到 %d: %s", w.Code, w.Body.String())
	}
	if v, ok, _ := m.pg.GetSetting(adminHostsEnabledKey); !ok || v != "1" {
		t.Fatalf("开关未落库：%q/%v", v, ok)
	}
	p := s.currentAdminPolicy()
	if !p.HostsEnabled || !p.allowsHost("panel.example.com") {
		t.Fatalf("快照未生效：%+v", p)
	}

	// 保存后旧入口被拒、白名单入口放行。
	guard := s.adminGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodGet, "/api/version", nil)
	req.Host = "evil.example"
	req.RemoteAddr = "203.0.113.9:4444"
	w := httptest.NewRecorder()
	guard.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("保存后非白名单 Host 应 400，得到 %d", w.Code)
	}
	req.Host = "panel.example.com"
	w = httptest.NewRecorder()
	guard.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("保存后白名单 Host 应 200，得到 %d", w.Code)
	}

	// 显式确认可排除当前 Host（迁移场景）。
	if w := call(`{"current_password":"test-pass-123","host_allow_enabled":true,"host_allowlist":"other.example.com","confirm_exclude_current":true}`); w.Code != http.StatusOK {
		t.Fatalf("confirm_exclude_current 应允许保存，得到 %d: %s", w.Code, w.Body.String())
	}

	// GET 反映落库值。
	getReq := httptest.NewRequest(http.MethodGet, "/api/admin/hardening", nil)
	getReq.RemoteAddr = "192.0.2.1:1234"
	getReq.Host = "panel.example.com"
	gw := httptest.NewRecorder()
	s.adminHardeningGet(gw, getReq)
	if gw.Code != http.StatusOK {
		t.Fatalf("GET 应 200，得到 %d", gw.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(gw.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["host_allow_enabled"] != true {
		t.Fatalf("GET host_allow_enabled=%v", got["host_allow_enabled"])
	}
	if got["current_host"] != "panel.example.com" {
		t.Fatalf("GET current_host=%v", got["current_host"])
	}
}
