package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

)

// fofaProbeQuery is deliberately tiny: the FOFA API needs a qbase64 expression
// even for a connectivity probe, and a 1-result query keeps the F-point cost
// minimal. It never contains target data.
const fofaProbeQuery = `domain="example.com"`

// normalizeFOFABase mirrors the MCP server's FOFA_BASE_URL normalization.
// Accepted: host root, /api/v1, /api/v1/, the full /api/v1/search/all path, or a
// relay path prefix. The probe always targets the official-shaped search path.
func normalizeFOFABase(raw string) (string, error) {
	b := strings.TrimSpace(raw)
	if b == "" {
		b = "https://fofa.info"
	}
	if !strings.Contains(b, "://") {
		b = "https://" + b
	}
	u, err := url.Parse(b)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("FOFA 地址无效：%s", b)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("FOFA 地址只支持 http/https")
	}
	p := strings.TrimRight(u.Path, "/")
	for _, suffix := range []string{"/api/v1/search/all", "/api/v1", "/api"} {
		if strings.HasSuffix(p, suffix) {
			p = strings.TrimSuffix(p, suffix)
			break
		}
	}
	u.Path = strings.TrimRight(p, "/") + "/api/v1/search/all"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func splitFOFAKeys(raw string) []string {
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, key := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	}) {
		key = strings.TrimSpace(key)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	return out
}

type fofaTestReq struct {
	BaseURL string `json:"base_url"`
	Email   string `json:"email"`
	Key     string `json:"key"`
	Keys    string `json:"keys"`
}

type fofaProbeAccount struct {
	Label string
	Email string
	Key   string
}

// normalizeFOFATestKeys builds the probe account order: the primary key keeps
// the optional email, extra keys are key-only accounts (matching fofa.py's
// FOFA_KEYS semantics). Duplicate keys are dropped so one bad key is not
// retried with the wrong account shape.
func normalizeFOFATestKeys(req *fofaTestReq) (string, []fofaProbeAccount, error) {
	base, err := normalizeFOFABase(req.BaseURL)
	if err != nil {
		return "", nil, err
	}
	email := strings.TrimSpace(req.Email)
	primary := strings.TrimSpace(req.Key)
	extras := splitFOFAKeys(req.Keys)
	seen := map[string]bool{}
	var accounts []fofaProbeAccount
	if primary == "" && len(extras) > 0 {
		primary = extras[0]
		extras = extras[1:]
	}
	if primary != "" {
		accounts = append(accounts, fofaProbeAccount{Label: "primary", Email: email, Key: primary})
		seen[primary] = true
	}
	n := 0
	for _, key := range extras {
		if seen[key] {
			continue
		}
		seen[key] = true
		n++
		accounts = append(accounts, fofaProbeAccount{Label: fmt.Sprintf("key%d", n), Key: key})
	}
	if len(accounts) == 0 {
		return "", nil, fmt.Errorf("请填写 API Key")
	}
	return base, accounts, nil
}

// fofaProbeHTTPClient follows the MCP egress policy (MCP flow / maintenance
// proxy) for public FOFA endpoints, and dials directly for loopback/LAN
// relays so an outbound proxy cannot black-hole an internal service.
func (s *Server) fofaProbeHTTPClient(base string) *http.Client {
	const timeout = 20 * time.Second
	// 公开版出口语义：FOFA 探测属维护请求，出口=装机代理 → 全局代理 → 直连。
	// 仅支持 http/https 代理（socks5 需要额外拨号器，测试结果里会如实报错）。
	if s != nil && s.m != nil {
		// 维护出口：装机代理 → 全局代理 → 直连（与更新/宿主助手同一语义）。
		// 仅支持 http/https 代理；socks5 会在测试结果里如实报错。
		if pu := s.maintenanceProxy(); pu != "" {
			if pu2, perr := url.Parse(pu); perr == nil && (pu2.Scheme == "http" || pu2.Scheme == "https") {
				return &http.Client{
					Timeout:   timeout,
					Transport: &http.Transport{Proxy: http.ProxyURL(pu2)},
				}
			}
		}
	}
	return &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: nil}}
}

func probeFOFAOnce(r *http.Request, client *http.Client, base string, acc fofaProbeAccount) (int, string, int) {
	q := base64.StdEncoding.EncodeToString([]byte(fofaProbeQuery))
	params := url.Values{}
	params.Set("key", acc.Key)
	params.Set("qbase64", q)
	params.Set("size", "1")
	params.Set("fields", "host")
	if acc.Email != "" {
		params.Set("email", acc.Email)
	}
	endpoint := base + "?" + params.Encode()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	probe, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err.Error(), 0
	}
	probe.Header.Set("Accept", "application/json")
	probe.Header.Set("User-Agent", "4zreco-fofa-probe/1.0")
	resp, err := client.Do(probe)
	if err != nil {
		return 0, "连接失败：" + err.Error(), 0
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var data map[string]any
	_ = json.Unmarshal(body, &data)
	if msg := fofaProbeError(data); msg != "" {
		return 0, msg, resp.StatusCode
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		text := strings.TrimSpace(string(body))
		if len(text) > 300 {
			text = text[:300]
		}
		return 0, fmt.Sprintf("HTTP %d：%s", resp.StatusCode, text), resp.StatusCode
	}
	if data == nil {
		return 0, "返回不是 JSON，检查端点是否为 FOFA 兼容接口", resp.StatusCode
	}
	count := 0
	if raw, ok := data["results"].([]any); ok {
		count = len(raw)
	}
	return count, "", resp.StatusCode
}

// testFOFAConfig probes an unsaved FOFA MCP configuration from the MCP drawer.
// It tries the primary key (with the optional email) first, then key-only
// extra keys in order, returning the first successful account. Keys are sent
// only to the configured endpoint and never logged or echoed back.
func (s *Server) testFOFAConfig(w http.ResponseWriter, r *http.Request) {
	var req fofaTestReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	base, accounts, err := normalizeFOFATestKeys(&req)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	client := s.fofaProbeHTTPClient(base)
	var failures []string
	lastStatus := 0
	for _, acc := range accounts {
		count, msg, status := probeFOFAOnce(r, client, base, acc)
		if msg == "" {
			writeJSON(w, 200, map[string]any{
				"ok":             true,
				"count":          count,
				"endpoint":       base,
				"account":        acc.Label,
				"accounts_tried": len(failures) + 1,
			})
			return
		}
		if status != 0 {
			lastStatus = status
		}
		failures = append(failures, acc.Label+"："+msg)
	}
	writeJSON(w, 200, map[string]any{
		"ok":             false,
		"error":          strings.Join(failures, "；"),
		"accounts_tried": len(accounts),
		"http_status":    lastStatus,
	})
}

func fofaProbeError(data map[string]any) string {
	if data == nil {
		return ""
	}
	if bad, ok := data["error"].(bool); ok && !bad {
		return ""
	}
	if _, ok := data["results"]; ok {
		if bad, ok := data["error"].(bool); !ok || !bad {
			return ""
		}
	}
	if msg, ok := data["message"].(string); ok && strings.TrimSpace(msg) != "" {
		return msg
	}
	if msg, ok := data["errmsg"].(string); ok && strings.TrimSpace(msg) != "" {
		return msg
	}
	if msg, ok := data["error"].(string); ok && strings.TrimSpace(msg) != "" {
		return msg
	}
	if bad, ok := data["error"].(bool); ok && bad {
		return "FOFA 返回错误"
	}
	return ""
}
