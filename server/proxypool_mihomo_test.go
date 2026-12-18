package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/c1ayooo/4zreco/mihomo"
)

func TestProxyPoolMihomoConfigReturnsRunningConfig(t *testing.T) {
	mgr := mihomo.New(t.TempDir())
	cfgPath := mgr.Status().ConfigPath
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `mixed-port: 7897
proxies:
  - name: n1
    type: http
    server: 1.2.3.4
    port: 8080
proxy-groups:
  - name: G
    type: select
    proxies: [n1]
rules:
  - MATCH,G
`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := &Server{m: &Manager{mihomo: mgr}}
	rec := httptest.NewRecorder()
	srv.proxyPoolMihomoConfig(rec, httptest.NewRequest("GET", "/api/proxypool/mihomo/config", nil))
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var res subscriptionFetchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Format != "clash" || res.ClashYAML == "" {
		t.Fatalf("回退配置解析异常: %+v", res)
	}
	if len(res.Nodes) != 1 || res.Nodes[0].Name != "n1" {
		t.Fatalf("节点=%+v，期望 n1", res.Nodes)
	}
	if len(res.GroupNames) != 1 || res.GroupNames[0] != "G" {
		t.Fatalf("分组=%v，期望 [G]", res.GroupNames)
	}
}

func TestProxyPoolMihomoConfigMissingFile(t *testing.T) {
	srv := &Server{m: &Manager{mihomo: mihomo.New(t.TempDir())}}
	rec := httptest.NewRecorder()
	srv.proxyPoolMihomoConfig(rec, httptest.NewRequest("GET", "/api/proxypool/mihomo/config", nil))
	if rec.Code != 404 {
		t.Fatalf("status=%d，期望 404（没有运行配置）", rec.Code)
	}
}
