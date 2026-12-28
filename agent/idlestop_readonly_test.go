package agent

import (
	"context"
	"strings"
	"testing"
	"time"
)

// prevent 态下只读上下文工具放行（Kali 取证：约 150 次整理性查询被盲拦——
// 「连续无写回」收尾的本意是逼模型写回，不是让它盲收），
// 探测/执行类工具照拦；写回类照旧放行。
func newPreventStateHooks(t *testing.T) *idleStopHooks {
	t.Helper()
	fw := &fakeWrites{}
	inner := &spyHook{}
	h := wrapIdleStop(inner, fw.get, nil, nil, nil)
	ageStopper(h.stop, time.Hour)
	ctx := context.Background()
	// 跑过提示轮与 prevent 阈值：现在 peek() 已处于 prevent 态。
	for i := 0; i < idleStopPreventRounds; i++ {
		h.Stop(ctx, nil)
	}
	return h
}

func TestIdleStopPreventAllowsReadonlyTools(t *testing.T) {
	h := newPreventStateHooks(t)
	for _, name := range []string{
		"list_facts", "node_detail", "get_worker_trace", "list_findings",
		"traffic_get", "list_assets", "graph_overview", "search_tools",
	} {
		innerBefore := h.inner.(*spyHook).preCalls
		block, msg, _ := h.PreToolUse(t.Context(), name, nil)
		if block {
			t.Fatalf("prevent 态不应拦截只读工具 %s: %s", name, msg)
		}
		if h.inner.(*spyHook).preCalls == innerBefore {
			t.Fatalf("只读工具 %s 应继续走 guard 管控链", name)
		}
	}
}

func TestIdleStopPreventStillBlocksProbeTools(t *testing.T) {
	h := newPreventStateHooks(t)
	for _, name := range []string{"Bash", "http_request", "session_login", "scan_with_nuclei", "run_script"} {
		block, msg, _ := h.PreToolUse(t.Context(), name, nil)
		if !block {
			t.Fatalf("prevent 态应继续拦截探测/执行工具 %s", name)
		}
		if !strings.Contains(msg, "写回") {
			t.Fatalf("%s 的拦截提示应引导写回: %q", name, msg)
		}
	}
}

func TestIdleStopPreventAllowsWriteTools(t *testing.T) {
	h := newPreventStateHooks(t)
	for _, name := range []string{"record_fact", "report_finding", "insert_assets", "save_evidence"} {
		if block, _, _ := h.PreToolUse(t.Context(), name, nil); block {
			t.Fatalf("prevent 态不应拦截写回工具 %s", name)
		}
	}
}

// 放行只读不改变空转判据：PostToolUse 照常推进轮次，preventRounds 到点仍强制收场。
func TestIdleStopPreventReadonlyDoesNotStallStop(t *testing.T) {
	fw := &fakeWrites{}
	inner := &spyHook{}
	h := wrapIdleStop(inner, fw.get, nil, nil, nil)
	ageStopper(h.stop, time.Hour)
	ctx := context.Background()
	for i := 0; i < idleStopPreventRounds; i++ {
		h.Stop(ctx, nil)
	}
	// prevent 态下刷只读工具：轮次照常推进（PostToolUse advance）。
	for i := 0; i < 5; i++ {
		if block, _, _ := h.PreToolUse(t.Context(), "list_facts", nil); block {
			t.Fatalf("只读工具不应被拦")
		}
		h.PostToolUse(ctx, "list_facts", nil, nil, false)
	}
	// 最终仍应走到强制收场（cancel 路径由 wrapIdleStop 的 cancel=nil 退化为拦截）。
	block, msg, _ := h.PreToolUse(t.Context(), "Bash", nil)
	if !block {
		t.Fatal("prevent 深化后 Bash 仍应被拦")
	}
	if !strings.Contains(msg, "结束") {
		t.Fatalf("深化提示应说明本轮结束: %q", msg)
	}
}
