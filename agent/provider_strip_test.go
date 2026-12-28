package agent

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStripThinkingFromAnthropicBody(t *testing.T) {
	raw := `{"model":"deepseek-v4.1-flash","max_tokens":8192,"system":[{"type":"text","text":"sys"}],` +
		`"messages":[` +
		`{"role":"user","content":[{"type":"text","text":"scan the target"}]},` +
		`{"role":"assistant","content":[{"type":"thinking","thinking":"plan the scan"},{"type":"tool_use","id":"t1","name":"bash","input":{"cmd":"nmap"}}]},` +
		`{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":[{"type":"text","text":"22/open"}]}]},` +
		`{"role":"assistant","content":[{"type":"thinking","thinking":"thinking only turn"}]},` +
		`{"role":"assistant","content":[{"type":"text","text":"found ssh"}]}]}`

	out, changed, err := stripThinkingFromAnthropicBody([]byte(raw))
	if err != nil {
		t.Fatalf("strip: %v", err)
	}
	if !changed {
		t.Fatal("expected changed=true")
	}
	var body struct {
		Model    string `json:"model"`
		MaxTok   int    `json:"max_tokens"`
		System   []any  `json:"system"`
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
				ID   string `json:"id"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(out, &body); err != nil {
		t.Fatalf("out json: %v", err)
	}
	// 非消息字段保真
	if body.Model != "deepseek-v4.1-flash" || body.MaxTok != 8192 || len(body.System) != 1 {
		t.Fatalf("non-message fields lost: %+v", body)
	}
	// thinking 全部消失；tool_use / tool_result 保真；thinking-only turn 被删除
	var texts []string
	for _, m := range body.Messages {
		if len(m.Content) == 0 {
			t.Fatalf("message %s has empty content after strip", m.Role)
		}
		for _, b := range m.Content {
			if b.Type == "thinking" {
				t.Fatal("thinking block survived")
			}
			if b.Type == "text" {
				texts = append(texts, b.Text)
			}
		}
	}
	if len(body.Messages) != 4 {
		t.Fatalf("want 4 messages (thinking-only turn dropped), got %d", len(body.Messages))
	}
	if strings.Join(texts, "|") != "scan the target|found ssh" {
		t.Fatalf("text blocks damaged: %q", texts)
	}
}

func TestStripThinkingNoopKeepsBodyUntouched(t *testing.T) {
	raw := `{"model":"m","messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`
	out, changed, err := stripThinkingFromAnthropicBody([]byte(raw))
	if err != nil {
		t.Fatalf("strip: %v", err)
	}
	if changed {
		t.Fatal("expected changed=false when no thinking blocks")
	}
	if out != nil {
		t.Fatalf("expected nil output on no-op, got %s", out)
	}
}

func TestStripHistoryThinkingTransport(t *testing.T) {
	var gotLen int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotLen = int64(len(b))
		if strings.Contains(string(b), `"type":"thinking"`) {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"thinking replayed"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	mkReq := func() *http.Request {
		body := `{"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"x"},{"type":"text","text":"y"}]}]}`
		req, _ := http.NewRequest(http.MethodPost, upstream.URL, bytes.NewReader([]byte(body)))
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader([]byte(body))), nil }
		return req
	}

	// 开关关闭：thinking 原样发出
	rt := quotaAwareTransport{base: upstream.Client().Transport}
	resp, err := rt.RoundTrip(mkReq())
	if err != nil {
		t.Fatalf("strip-off roundtrip: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("strip-off: want upstream 400 (thinking present), got %d", resp.StatusCode)
	}

	// 开关开启：thinking 被剥离，Content-Length 同步收缩
	rt2 := quotaAwareTransport{base: upstream.Client().Transport, stripHistoryThinking: true}
	resp2, err := rt2.RoundTrip(mkReq())
	if err != nil {
		t.Fatalf("strip-on roundtrip: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != 200 {
		t.Fatalf("strip-on: want 200 (thinking stripped), got %d", resp2.StatusCode)
	}
	if gotLen == 0 {
		t.Fatal("upstream saw empty body")
	}
}

func TestStripHistoryThinkingTransportRetriesUseStrippedBody(t *testing.T) {
	var bodies []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	body := `{"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"x"},{"type":"text","text":"y"}]}]}`
	req, _ := http.NewRequest(http.MethodPost, upstream.URL, bytes.NewReader([]byte(body)))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader([]byte(body))), nil }

	rt := quotaAwareTransport{base: upstream.Client().Transport, stripHistoryThinking: true}
	if _, err := rt.RoundTrip(req); err != nil {
		t.Fatalf("roundtrip: %v", err)
	}
	// 模拟 SDK 重试路径：经 GetBody 重建请求再发一次
	req2, _ := http.NewRequest(http.MethodPost, upstream.URL, nil)
	req2.GetBody = req.GetBody
	rb, _ := req2.GetBody()
	b2, _ := io.ReadAll(rb)
	if strings.Contains(string(b2), "thinking") {
		t.Fatal("GetBody replay still carries thinking")
	}
	if len(bodies) == 0 || strings.Contains(bodies[0], "thinking") {
		t.Fatalf("upstream bodies wrong: %v", bodies)
	}
}
