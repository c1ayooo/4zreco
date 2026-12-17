package resource

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Usage 是顶部状态栏用的实时资源快照（与 Capacity 不同：Capacity 是「这台机器
// 有多大」，Usage 是「此刻用掉多少」）。刻意独立于 Detect：
//   - Detect 会探测 cgroup/磁盘，代价高、且被计划推导缓存，不适合每几秒轮询；
//   - Usage 只读 /proc/stat、/proc/meminfo、/proc/uptime 与一次 statfs，微秒级。
//
// 非 Linux 平台（开发机 Windows/macOS）没有 /proc，Available=false，前端显示
// 「—」而不是假的 0%，避免把「测不到」误读成「很闲」。
type Usage struct {
	CPUPercent    float64   `json:"cpu_percent"`
	MemUsed       uint64    `json:"mem_used"`
	MemTotal      uint64    `json:"mem_total"`
	DiskUsedPct   float64   `json:"disk_used_pct"`
	UptimeSeconds int64     `json:"uptime_seconds"`
	SampledAt     time.Time `json:"sampled_at"`
	Available     bool      `json:"available"`
}

// usageState 保存上一次 CPU 采样，用于算「两次采样之间的使用率」。
// 用包级状态而不是全局原子：SampleUsage 本身已串行化，且需要同时更新三个字段。
var usageState struct {
	mu        sync.Mutex
	lastTotal uint64
	lastIdle  uint64
	lastPct   float64
}

// sampleFn 是平台采样的注入点：生产环境恒为 samplePlatform，测试用它喂固定
// 计数（否则 CPU% 的增量逻辑只能在 Linux 上测）。
var sampleFn = samplePlatform

// usageSample 是平台层返回的原始采样。
type usageSample struct {
	cpuTotal uint64
	cpuIdle  uint64
	memUsed  uint64
	memTotal uint64
	uptime   int64
	diskPct  float64
	ok       bool
}

// SampleUsage 返回当前资源使用率。dataDir 用于算数据盘使用率（空则跳过磁盘）。
//
// CPU% 是「距上次采样」的增量比；首次调用没有基线，返回自开机以来的平均值
// （/proc/stat 的累计值天然可算），不会出现 0% 的空窗。
func SampleUsage(dataDir string) Usage {
	s := sampleFn(dataDir)
	u := Usage{
		MemUsed:       s.memUsed,
		MemTotal:      s.memTotal,
		DiskUsedPct:   s.diskPct,
		UptimeSeconds: s.uptime,
		SampledAt:     time.Now(),
		Available:     s.ok,
	}
	if !s.ok {
		return u
	}

	usageState.mu.Lock()
	defer usageState.mu.Unlock()
	if usageState.lastTotal != 0 && s.cpuTotal > usageState.lastTotal {
		dt := s.cpuTotal - usageState.lastTotal
		di := uint64(0)
		if s.cpuIdle > usageState.lastIdle {
			di = s.cpuIdle - usageState.lastIdle
		}
		if dt > 0 {
			pct := float64(dt-di) * 100 / float64(dt)
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			usageState.lastPct = pct
		}
	} else if s.cpuTotal > 0 && s.cpuIdle <= s.cpuTotal {
		// 首次采样（或计数回绕）：用累计值算开机以来的平均使用率。
		usageState.lastPct = float64(s.cpuTotal-s.cpuIdle) * 100 / float64(s.cpuTotal)
	}
	usageState.lastTotal = s.cpuTotal
	usageState.lastIdle = s.cpuIdle
	u.CPUPercent = usageState.lastPct
	return u
}

// ResetUsageForTest 清掉 CPU 采样基线（仅测试用）。
func ResetUsageForTest() {
	usageState.mu.Lock()
	usageState.lastTotal, usageState.lastIdle = 0, 0
	usageState.lastPct = 0
	usageState.mu.Unlock()
}

// readProcStat 取 /proc/stat 第一行（整机 CPU 累计 jiffies）。
// total 是所有字段之和，idle 只算 idle+iowait（iowait 期间 CPU 并未执行任务，
// 计入 idle 才符合 top 的「空闲」口径）。放在公共文件里是为了能在非 Linux
// 开发机上用夹具文件单测解析逻辑。
func readProcStat(path string) (total, idle uint64) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		for i, v := range strings.Fields(line)[1:] {
			n, err := strconv.ParseUint(v, 10, 64)
			if err != nil {
				return 0, 0
			}
			total += n
			if i == 3 || i == 4 { // idle, iowait
				idle += n
			}
		}
		return total, idle
	}
	return 0, 0
}
