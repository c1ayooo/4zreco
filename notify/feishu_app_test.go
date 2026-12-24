package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// resetFeishuTokenCache 清空包级 token 缓存。缓存键含 base_url（httptest 端口随机），
// 跨用例本就不会串，但同一用例内要先清干净才能精确断言 token 请求次数。
func resetFeishuTokenCache(t *testing.T) {
	t.Helper()
	feishuTokenCache.mu.Lock()
	feishuTokenCache.m = map[string]feishuTokenEntry{}
	feishuTokenCache.mu.Unlock()
}

// fakeFeishu 起一个假飞书：/auth/v3/tenant_access_token/internal 签发 TOK-<n>，
// /im/v1/messages 记录请求并按 handlers 顺序吐响应（耗尽后吐最后一个）。
func fakeFeishu(t *testing.T, msgBodies []string) (srv *httptest.Server, tokens, msgs *atomic.Int32, lastMsg, lastAuth *atomic.Value) {
	t.Helper()
	tokens, msgs = &atomic.Int32{}, &atomic.Int32{}
	lastMsg, lastAuth = &atomic.Value{}, &atomic.Value{}
	idx := atomic.Int32{}
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/v3/tenant_access_token/internal", func(w http.ResponseWriter, r *http.Request) {
		tokens.Add(1)
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b["app_id"] != "cli_test" || b["app_secret"] != "secret_test" {
			t.Errorf("认证请求体不符: %v", b)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"tenant_access_token":"TOK-` +
			strconv.Itoa(int(tokens.Load())) + `","expire":7200}`))
	})
	mux.HandleFunc("/im/v1/messages", func(w http.ResponseWriter, r *http.Request) {
		msgs.Add(1)
		lastAuth.Store(r.Header.Get("Authorization"))
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		var b map[string]any
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &b)
		}
		lastMsg.Store(b)
		i := int(idx.Add(1)) - 1
		if i >= len(msgBodies) {
			i = len(msgBodies) - 1
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(msgBodies[i]))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, tokens, msgs, lastMsg, lastAuth
}

func TestFeishuValidateAppMode(t *testing.T) {
	ch := feishuChannel{}
	// Webhook 模式仍然成立。
	if err := ch.Validate(map[string]any{"webhook": "https://open.feishu.cn/open-apis/bot/v2/hook/x"}); err != nil {
		t.Fatalf("webhook 模式不应报错: %v", err)
	}
	// 两种模式都没配。
	err := ch.Validate(map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "缺少") {
		t.Fatalf("全空应报缺少配置，得到: %v", err)
	}
	// 应用模式缺 receive_id。
	err = ch.Validate(map[string]any{"app_id": "cli_x", "app_secret": "s"})
	if err == nil || !strings.Contains(err.Error(), "接收者 ID") {
		t.Fatalf("缺接收者 ID 应被点名，得到: %v", err)
	}
	// receive_id_type 非法值。
	err = ch.Validate(map[string]any{"app_id": "cli_x", "app_secret": "s", "receive_id": "oc_1", "receive_id_type": "email"})
	if err == nil || !strings.Contains(err.Error(), "接收者类型无效") {
		t.Fatalf("非法 receive_id_type 应报错，得到: %v", err)
	}
	// 应用模式齐备，合法。
	if err := ch.Validate(map[string]any{"app_id": "cli_x", "app_secret": "s", "receive_id": "oc_1"}); err != nil {
		t.Fatalf("应用模式齐备不应报错: %v", err)
	}
}

func TestFeishuSendAppModeEndToEnd(t *testing.T) {
	resetFeishuTokenCache(t)
	srv, tokens, msgs, lastMsg, lastAuth := fakeFeishu(t, []string{`{"code":0,"msg":"success"}`})
	ch := feishuChannel{}
	cfg := map[string]any{
		"app_id": "cli_test", "app_secret": "secret_test",
		"receive_id": "oc_chat1", "base_url": srv.URL,
	}
	m := Message{Items: []Item{{Name: "测试漏洞", VulnClass: "XSS", Severity: "high", Summary: "反射型跨站脚本", Assets: []string{"t.example.com"}}}}
	kept, err := ch.Send(context.Background(), cfg, m)
	if err != nil {
		t.Fatalf("投递失败: %v", err)
	}
	if kept != 1 {
		t.Fatalf("kept=%d, want 1", kept)
	}
	if tokens.Load() != 1 || msgs.Load() != 1 {
		t.Fatalf("token/消息请求数 = %d/%d, want 1/1", tokens.Load(), msgs.Load())
	}
	if got := lastAuth.Load(); got != "Bearer TOK-1" {
		t.Fatalf("Authorization = %q, want Bearer TOK-1", got)
	}
	p := lastMsg.Load().(map[string]any)
	if p["receive_id"] != "oc_chat1" || p["msg_type"] != "interactive" {
		t.Fatalf("消息外层不符: %v", p)
	}
	// IM API 的 content 是 JSON 字符串，内层才是卡片。
	content, ok := p["content"].(string)
	if !ok {
		t.Fatalf("content 应为字符串，得到 %T", p["content"])
	}
	var card map[string]any
	if err := json.Unmarshal([]byte(content), &card); err != nil {
		t.Fatalf("content 不是合法卡片 JSON: %v", err)
	}
	header := card["header"].(map[string]any)
	if header["template"] != "orange" { // high → orange
		t.Fatalf("严重级别配色不符: %v", header["template"])
	}
	// 第二次发送命中 token 缓存：token 请求不再发，消息请求 +1。
	if _, err := ch.Send(context.Background(), cfg, m); err != nil {
		t.Fatalf("第二次投递失败: %v", err)
	}
	if tokens.Load() != 1 {
		t.Fatalf("token 缓存未生效，请求数 = %d, want 1", tokens.Load())
	}
	if msgs.Load() != 2 {
		t.Fatalf("消息请求数 = %d, want 2", msgs.Load())
	}
}

func TestFeishuSendAppModeRetriesAfterTokenRevoked(t *testing.T) {
	resetFeishuTokenCache(t)
	srv, tokens, msgs, _, _ := fakeFeishu(t, []string{
		`{"code":99991663,"msg":"token expired"}`, // 第一次：服务端吊销缓存的 token
		`{"code":0,"msg":"success"}`,              // 重试成功
	})
	ch := feishuChannel{}
	cfg := map[string]any{
		"app_id": "cli_test", "app_secret": "secret_test",
		"receive_id": "oc_chat1", "base_url": srv.URL,
	}
	m := Message{Items: []Item{{Name: "重试场景", Severity: "low"}}}
	if _, err := ch.Send(context.Background(), cfg, m); err != nil {
		t.Fatalf("token 被吊销后应自动重试成功，得到: %v", err)
	}
	if tokens.Load() != 2 {
		t.Fatalf("应重新取一次 token，请求数 = %d, want 2", tokens.Load())
	}
	if msgs.Load() != 2 {
		t.Fatalf("消息请求数 = %d, want 2", msgs.Load())
	}
}

func TestFeishuSendAppModePermanentOnBadChat(t *testing.T) {
	resetFeishuTokenCache(t)
	srv, _, _, _, _ := fakeFeishu(t, []string{`{"code":230001,"msg":"chat not found"}`})
	ch := feishuChannel{}
	cfg := map[string]any{
		"app_id": "cli_test", "app_secret": "secret_test",
		"receive_id": "oc_missing", "base_url": srv.URL,
	}
	_, err := ch.Send(context.Background(), cfg, Message{Items: []Item{{Name: "x", Severity: "low"}}})
	if !IsPermanent(err) {
		t.Fatalf("目标群不存在是永久失败，得到: %v", err)
	}
}

func TestFeishuMaskConfigKeepsAppIDVisible(t *testing.T) {
	masked := MaskConfig("feishu", map[string]any{
		"app_id": "cli_test", "app_secret": "supersecret-value", "receive_id": "oc_1",
	})
	if masked["app_id"] != "cli_test" {
		t.Fatalf("app_id 是标识符不应掩码，得到 %v", masked["app_id"])
	}
	s, ok := masked["app_secret"].(string)
	if !ok || !IsMasked(s) || strings.Contains(s, "supersecret") {
		t.Fatalf("app_secret 应被掩码，得到 %v", masked["app_secret"])
	}
}
