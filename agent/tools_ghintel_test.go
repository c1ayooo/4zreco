package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/c1ayooo/4zreco/ghintel"
)

type fakeGhIntel struct {
	searchHits []ghintel.Hit
	searchErr  error
	fetched    GhFile
	lastQuery  string
	lastKind   string
}

func (f *fakeGhIntel) Search(_ context.Context, query, kind string, limit int) ([]ghintel.Hit, error) {
	f.lastQuery, f.lastKind = query, kind
	return f.searchHits, f.searchErr
}

func (f *fakeGhIntel) Fetch(_ context.Context, repo, path, ref string) GhFile { return f.fetched }

func withFakeGhIntel(t *testing.T, f GhIntel) {
	t.Helper()
	old := ghIntelStore
	SetGhIntel(f)
	t.Cleanup(func() { SetGhIntel(old) })
}

func callTool(t *testing.T, tool actool.CoreTool, in string) string {
	t.Helper()
	res, err := tool.Call(context.Background(), json.RawMessage(in), nil)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		b.WriteString(c.Text)
	}
	out := b.String()
	if res.IsError {
		out = "ERR:" + out
	}
	return out
}

// nil 后端：显式返回「未启用」说明，绝不编造数据。
func TestGhToolsWithoutHandleReturnDisabledNote(t *testing.T) {
	old := ghIntelStore
	SetGhIntel(nil)
	t.Cleanup(func() { SetGhIntel(old) })

	ts := NewToolSet(nil, "worker")
	out := callTool(t, ts.githubSearch(), `{"query":"x","kind":"code"}`)
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("expected JSON note, got: %s", out)
	}
	if v, _ := payload["enabled"].(bool); v {
		t.Fatalf("enabled must be false: %v", payload)
	}
	if n, _ := payload["count"].(float64); n != 0 {
		t.Fatalf("count must be 0: %v", payload)
	}
	note, _ := payload["note"].(string)
	if !strings.Contains(note, "未启用") {
		t.Fatalf("note must say 未启用: %q", note)
	}
	out = callTool(t, ts.githubFile(), `{"repo":"a/b","path":"x"}`)
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("expected JSON note, got: %s", out)
	}
	if v, _ := payload["enabled"].(bool); v {
		t.Fatalf("file: enabled must be false")
	}
}

// 检索输出第一行是固定不可信数据警告；令牌脱敏在后端（server/gh_monitor.go
// Search），agent 侧不掌握令牌，这里只断言警告行与透传。
func TestGhSearchWarnsUntrusted(t *testing.T) {
	fake := &fakeGhIntel{searchHits: []ghintel.Hit{
		{Repo: "owner/repo", Path: "a.env", SHA: "abc", URL: "https://github.com/owner/repo",
			Text: "token=x"},
	}}
	withFakeGhIntel(t, fake)
	ts := NewToolSet(nil, "worker")
	out := callTool(t, ts.githubSearch(), `{"query":"token","kind":"code","limit":5}`)
	lines := strings.Split(out, "\n")
	if !strings.HasPrefix(lines[0], "[untrusted]") {
		t.Fatalf("first line must be the untrusted warning, got %q", lines[0])
	}
	if !strings.Contains(out, "owner/repo") {
		t.Fatalf("hit missing: %s", out)
	}
	if fake.lastQuery != "token" || fake.lastKind != "code" {
		t.Fatalf("query passthrough: %q %q", fake.lastQuery, fake.lastKind)
	}
}

// 文件工具：dangerous 扣留正文；suspicious/safe 放行并带原因。
func TestGhFileGateLevels(t *testing.T) {
	withFakeGhIntel(t, &fakeGhIntel{fetched: GhFile{Level: "dangerous", Summary: "审计进程失败", Report: "/tmp/r"}})
	ts := NewToolSet(nil, "worker")
	out := callTool(t, ts.githubFile(), `{"repo":"a/b","path":"x.sh"}`)
	if !strings.Contains(out, "[audit=dangerous]") || !strings.Contains(out, "正文已扣留") {
		t.Fatalf("dangerous must withhold body: %s", out)
	}
	if strings.Contains(out, "SECRET-BODY") {
		t.Fatal("body must not appear")
	}

	withFakeGhIntel(t, &fakeGhIntel{fetched: GhFile{Level: "suspicious", Summary: "可疑", Reasons: []string{"长 base64"}, Body: []byte("SECRET-BODY")}})
	out = callTool(t, ts.githubFile(), `{"repo":"a/b","path":"x.sh"}`)
	if !strings.Contains(out, "[audit=suspicious]") || !strings.Contains(out, "SECRET-BODY") || !strings.Contains(out, "长 base64") {
		t.Fatalf("suspicious must include body and reasons: %s", out)
	}

	// 参数校验：kind 非法 / limit 越界 / repo 空。
	withFakeGhIntel(t, &fakeGhIntel{})
	out = callTool(t, ts.githubSearch(), `{"query":"x","kind":"wiki"}`)
	if !strings.HasPrefix(out, "ERR:") || !strings.Contains(out, "kind") {
		t.Fatalf("bad kind must error: %s", out)
	}
	out = callTool(t, ts.githubSearch(), `{"query":"x","kind":"code","limit":500}`)
	if !strings.HasPrefix(out, "ERR:") || !strings.Contains(out, "limit") {
		t.Fatalf("bad limit must error: %s", out)
	}
	out = callTool(t, ts.githubFile(), `{"repo":"","path":"x"}`)
	if !strings.HasPrefix(out, "ERR:") || !strings.Contains(out, "repo") {
		t.Fatalf("empty repo must error: %s", out)
	}
}
