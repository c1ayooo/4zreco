package server

import "testing"

// 独立 DeepSeek 搜索凭据优先于激活 LLM 配置；原生搜索接口不使用模型。
func TestDeepSeekSearchCredsPrefersIndependentConfig(t *testing.T) {
	m := &Manager{webSearchBaseURL: "https://api.deepseek.com/anthropic", webSearchAPIKey: "sk-test", webSearchModel: "deepseek-flash"}
	base, key, model := m.deepSeekSearchCreds()
	if base != "https://api.deepseek.com/anthropic" || key != "sk-test" || model != "" {
		t.Fatalf("independent creds not used correctly: %q %q %q", base, key, model)
	}
	// 只有 Key 时使用官方根地址，不依赖激活配置。
	m = &Manager{webSearchAPIKey: "sk-test"}
	if base, key, _ := m.deepSeekSearchCreds(); base != deepSeekOfficialBaseURL || key != "sk-test" {
		t.Fatalf("key-only config should use the official root, got %q %q", base, key)
	}
	// base 存在但 key 为空 → 视为未配置，回退激活配置（nil pg → 空）。
	m = &Manager{webSearchBaseURL: "https://api.deepseek.com/anthropic"}
	if base, key, model := m.deepSeekSearchCreds(); base != "" || key != "" || model != "" {
		t.Fatalf("half-configured independent creds must fall back, got %q %q %q", base, key, model)
	}
	// 官方明文端点会以 Bearer 发送 Key，必须拒绝。
	m = &Manager{webSearchBaseURL: "http://api.deepseek.com", webSearchAPIKey: "sk-test"}
	if base, key, _ := m.deepSeekSearchCreds(); base != "" || key != "" {
		t.Fatalf("plaintext official base must not be used, got %q %q", base, key)
	}
}

func TestDeepSeekBaseUsable(t *testing.T) {
	cases := []struct {
		base string
		want bool
	}{
		{"https://api.deepseek.com", true},
		{"https://api.deepseek.com/anthropic", true},
		{"http://api.deepseek.com", false},
		{"ftp://api.deepseek.com", false},
		{"", false},
		{"api.deepseek.com", true}, // 裸域名按 https 归一，与设置页预览一致
		{"https://gw.example.com", true},
		{"http://gw.example.com/ds", true}, // 显式选择的内部网关允许明文
	}
	for _, tc := range cases {
		if got := deepSeekBaseUsable(tc.base); got != tc.want {
			t.Errorf("deepSeekBaseUsable(%q) = %v, want %v", tc.base, got, tc.want)
		}
	}
}

// 没有可用凭据时不要让 SDK 在会话装配阶段失败，直接把工具关掉。
func TestWebSearchOptsDisablesDeepSeekWithoutUsableCreds(t *testing.T) {
	m := &Manager{webSearchOn: true, webSearchBackend: "deepseek"}
	if opts := m.WebSearchOpts(); opts.Enabled {
		t.Fatalf("deepseek without a key should be disabled: %+v", opts)
	}
	m = &Manager{webSearchOn: true, webSearchBackend: "deepseek", webSearchBaseURL: "http://api.deepseek.com", webSearchAPIKey: "sk-test"}
	if opts := m.WebSearchOpts(); opts.Enabled {
		t.Fatalf("deepseek with a plaintext official base should be disabled: %+v", opts)
	}
	m = &Manager{webSearchOn: true, webSearchBackend: "deepseek", webSearchAPIKey: "sk-test"}
	if opts := m.WebSearchOpts(); !opts.Enabled || opts.DeepSeekAPIKey != "sk-test" || opts.DeepSeekBaseURL != deepSeekOfficialBaseURL {
		t.Fatalf("usable independent creds should stay enabled: %+v", opts)
	}
}
