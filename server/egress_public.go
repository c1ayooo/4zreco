package server

import (
	"math"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/c1ayooo/4zreco/resource"
)

// 顶部状态栏（v0.12.14 下放 v0.4.136）：CPU / 内存 / 磁盘 / 运行时长。
//
// 为什么单独开一个端点而不是复用 /api/resource：那个接口每次都跑一次
// resource.Detect（cgroup + statfs + 内存探测）并回整份容量与计划，页面轮询
// 它属于浪费；状态栏只需要四个数。这里走 resource.SampleUsage（纯 /proc 读取），
// 再加 3 秒进程内缓存，多个标签页同时轮询也只算一次。

const statusBarCacheTTL = 3 * time.Second

var statusBarCache struct {
	mu    sync.Mutex
	at    time.Time
	usage resource.Usage
	dir   string
}

// statusBarUsage 返回带缓存的采样。dataDir 变化（理论上不会）时缓存失效。
func statusBarUsage(dataDir string) resource.Usage {
	statusBarCache.mu.Lock()
	defer statusBarCache.mu.Unlock()
	now := time.Now()
	if statusBarCache.dir == dataDir && now.Sub(statusBarCache.at) < statusBarCacheTTL {
		return statusBarCache.usage
	}
	u := resource.SampleUsage(dataDir)
	statusBarCache.usage = u
	statusBarCache.at = now
	statusBarCache.dir = dataDir
	return u
}

// resetStatusBarCacheForTest 清掉缓存（仅测试用）。
func resetStatusBarCacheForTest() {
	statusBarCache.mu.Lock()
	statusBarCache.at = time.Time{}
	statusBarCache.dir = ""
	statusBarCache.mu.Unlock()
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func (s *Server) systemStatusBar(w http.ResponseWriter, r *http.Request) {
	dir := ""
	if s.m != nil {
		dir = s.m.dir
	}
	u := statusBarUsage(dir)
	writeJSON(w, http.StatusOK, map[string]any{
		"available":         u.Available,
		"cpu_percent":       round1(u.CPUPercent),
		"mem_used":          u.MemUsed,
		"mem_total":         u.MemTotal,
		"disk_used_percent": round1(u.DiskUsedPct),
		"uptime_seconds":    u.UptimeSeconds,
		"sampled_at":        u.SampledAt,
	})
}

// EgressStatus 是只读出口状态快照（v0.4.136 下放）：前端常驻横幅每 15s 轮询，
// 只在「被阻断（红）」或「会直连泄漏（琥珀）」时出现。Peek 语义：不推进
// 代理池轮换、不占任务租约。
type EgressStatus struct {
	Capture       bool   `json:"capture"`
	Strict        bool   `json:"strict"`
	Source        string `json:"source"`
	Proxy         string `json:"proxy,omitempty"`
	Ready         bool   `json:"ready"`
	Blocked       bool   `json:"blocked"`
	Reason        string `json:"reason,omitempty"`
	CAReady       bool   `json:"ca_ready"`
	PoolAvailable int    `json:"pool_available"`
	Direct        *bool  `json:"direct,omitempty"`
	Leaking       *bool  `json:"leaking,omitempty"`
}

// egressStatusPublic 把公开版的出口解析语义汇成一份只读快照。
// 判定顺序与 Manager.ProxyAddr / traffic 上游回调一致（见 server/manager.go）：
//   - 录制开启：录制代理就是出口；其上游 = 池 → 全局 → （直连或阻断）
//   - 录制关闭：池 → 全局 → 直连；池已配置但全部熔断 = pool-block 失败关闭
func (m *Manager) egressStatusSnapshot() EgressStatus {
	if m == nil {
		return EgressStatus{Source: "direct", Ready: true}
	}
	st := EgressStatus{Strict: m.traffic != nil && m.traffic.StrictEgress()}
	if m.traffic != nil {
		st.PoolAvailable = m.traffic.ProxyPoolAvailable()
	}
	global := strings.TrimSpace(m.GlobalProxy())
	poolConfigured := m.traffic != nil && m.traffic.ProxyPoolConfigured()

	if m.traffic != nil && m.TrafficEnabled() {
		st.Capture = true
		ca := m.ProxyCACert()
		if ca != "" {
			if _, err := os.Stat(ca); err == nil {
				st.CAReady = true
			}
		}
		if m.RecorderReady() {
			st.Source = "recording"
			st.Ready = true
			// 录制可用时 MITM 的上游：池 → 全局 → 直连（无上游=直连目标）。
			hasUpstream := st.PoolAvailable > 0 || global != ""
			direct := !hasUpstream
			leaking := direct && (poolConfigured || global != "")
			st.Direct, st.Leaking = &direct, &leaking
			if direct {
				st.Reason = "录制代理无任何上游出口：目标流量将从真实 IP 直连（透明隧道部分不录制）"
			}
			return st
		}
		// 录制挂了：回退池/全局；池已配置或严格出口时失败关闭（P0）。
		if st.PoolAvailable > 0 {
			st.Source = "pool"
			st.Ready = true
			st.Reason = "录制代理未就绪，出口走代理池"
			return st
		}
		if global != "" {
			st.Source = "global"
			st.Ready = true
			st.Proxy = proxyDisplayAddr(global)
			st.Reason = "录制代理未就绪，出口走全局代理"
			return st
		}
		st.Source = "recording-unavailable"
		if poolConfigured || st.Strict {
			st.Blocked = true
			st.Reason = "录制代理未启动且无可用出口：请求将快速失败（不回退直连）"
		} else {
			st.Ready = true
			st.Direct = ptrBool(true)
			st.Reason = "录制代理未启动：目标流量直连（真实 IP 暴露）"
		}
		return st
	}

	// 捕获关闭：池 → 全局 → 直连；池已配置但全部熔断 = pool-block（P0 失败关闭）。
	if st.PoolAvailable > 0 {
		st.Source = "pool"
		st.Ready = true
		st.Proxy = "<运行时按代理池选择>"
		return st
	}
	if global != "" {
		st.Source = "global"
		st.Ready = true
		st.Proxy = proxyDisplayAddr(global)
		return st
	}
	if poolConfigured {
		st.Source = "strict-block"
		st.Blocked = true
		st.Reason = "代理池已配置但全部线路不可用：拒绝直连（真实 IP 不暴露）；恢复线路或清空代理池后恢复"
		return st
	}
	st.Source = "direct"
	st.Ready = true
	st.Direct = ptrBool(true)
	return st
}

func ptrBool(v bool) *bool { return &v }

func (s *Server) egressStatusPublic(w http.ResponseWriter, r *http.Request) {
	if s.m == nil {
		writeErr(w, http.StatusServiceUnavailable, "出口状态未就绪")
		return
	}
	writeJSON(w, http.StatusOK, s.m.egressStatusSnapshot())
}
