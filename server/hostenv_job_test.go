package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/c1ayooo/4zreco/hosttools"
)

// TestHostdJobTerminal 锁住终态判定：hostd 安装任务只有 done/failed/cancelled
// 是终态（hostd/server.go State 常量），queued/running 与未知值都不是。
func TestHostdJobTerminal(t *testing.T) {
	for state, want := range map[string]bool{
		"done": true, "failed": true, "cancelled": true,
		"queued": false, "running": false, "": false, "bogus": false,
	} {
		if got := hostdJobTerminal(state); got != want {
			t.Fatalf("hostdJobTerminal(%q)=%v, want %v", state, got, want)
		}
	}
	if state, ok := hostdJobState([]byte(`{"id":"j","state":"done"}`)); !ok || state != "done" {
		t.Fatalf("hostdJobState 提取失败: %q %v", state, ok)
	}
	for _, body := range []string{`{"id":"j"}`, `not-json`, `{"state":""}`} {
		if _, ok := hostdJobState([]byte(body)); ok {
			t.Fatalf("响应 %q 缺 state，应返回 ok=false", body)
		}
	}
}

// fakeBinTool 挑一个 catalog 里缺失的纯 LookPath 工具：往 PATH 前置一个带同名
// 可执行文件的临时目录，就能确定性观测「缓存失效 → 重探 → 变可用」。
// 排除两类不适合做观测点的：python 类探测有独立的 60s 进程缓存
// （pythonProbeCache）；带 Detect 的工具探测固定路径/模块，LookPath 不参与
// （AvailableInPath 的 Detect 分支），前置 PATH 对它们无效。
func fakeBinTool(t *testing.T) hosttools.Tool {
	t.Helper()
	for _, tool := range hosttools.Inventory() {
		if !tool.Available && tool.Bin != "" && tool.Detect == "" && tool.Kind != hosttools.KindPip {
			return tool
		}
	}
	t.Skip("宿主已装齐全部纯 LookPath 工具，无法构造安装观测点")
	return hosttools.Tool{}
}

// assertInstallFlipsAvailable 验证一条 hostd 安装回执链：终态回执到达前体检
// 缓存命中（工具仍缺失）；回执触发 InvalidateInventory 后重探，工具变可用。
func assertInstallFlipsAvailable(t *testing.T, run func()) {
	t.Helper()
	tool := fakeBinTool(t)
	before := hosttools.Inventory()
	idx := -1
	for i, item := range before {
		if item.ID == tool.ID {
			idx = i
			break
		}
	}
	if idx < 0 || before[idx].Available {
		t.Fatalf("%s 应处于缺失态", tool.ID)
	}
	// 前置临时 bin 目录，藏一个与工具同名的可执行文件；其余 PATH 原样保留，
	// 其他工具的可用性不变，断言聚焦单点。
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, tool.Bin), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	// 收尾清缓存：PATH 复原后缓存里留的是「假二进制可用」的探测结果，不清会漏给
	// 同进程里 60s 内的后续测试。
	t.Cleanup(hosttools.InvalidateInventory)

	// 回执前：TTL 内命中缓存，工具仍缺失
	if cached := hosttools.Inventory(); cached[idx].Available {
		t.Fatalf("终态回执前 %s 应仍缺失（体检缓存命中）", tool.ID)
	}

	run()

	after := hosttools.Inventory()
	if !after[idx].Available {
		t.Fatalf("终态回执后 %s 应变可用：InvalidateInventory 应触发重探", tool.ID)
	}
}

// 前端轮询链：hostenvJob 收到终态回执 → 体检缓存失效。
func TestHostenvJobTerminalInvalidatesInventory(t *testing.T) {
	t.Setenv("ZRECO_HOSTD_SOCKET", startFakeHostd(t))
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/hostenv/jobs/job-9", nil)
	req.SetPathValue("id", "job-9")
	assertInstallFlipsAvailable(t, func() {
		w := httptest.NewRecorder()
		s.hostenvJob(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("hostenvJob 状态码=%d body=%s", w.Code, w.Body.String())
		}
	})
}

// agent 确认链：hostfix 会话的 hostenv_job 工具确认到终态 → 体检缓存失效。
func TestHostEnvJobCallbackInvalidatesInventory(t *testing.T) {
	t.Setenv("ZRECO_HOSTD_SOCKET", startFakeHostd(t))
	s := &Server{}
	assertInstallFlipsAvailable(t, func() {
		out, err := s.hostEnvCallbacks().Job(context.Background(), "job-9")
		if err != nil {
			t.Fatalf("Job 回调失败: %v", err)
		}
		m, ok := out.(map[string]any)
		if !ok || m["state"] != "done" {
			t.Fatalf("Job 回调应透传终态 job: %#v", out)
		}
	})
}
