package resource

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadProcStatCountsIOWaitAsIdle(t *testing.T) {
	// 第一行整机：user nice system idle iowait irq softirq steal
	// total = 10+0+5+80+5+0+0+0 = 100；idle 口径 = idle + iowait = 85
	dir := t.TempDir()
	p := filepath.Join(dir, "stat")
	content := "cpu  10 0 5 80 5 0 0 0 0 0\ncpu0 5 0 2 40 3 0 0 0 0 0\nintr 123\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	total, idle := readProcStat(p)
	if total != 100 || idle != 85 {
		t.Fatalf("readProcStat=(%d,%d)，期望 (100,85)", total, idle)
	}
}

func TestReadProcStatMissingFileIsZero(t *testing.T) {
	if total, idle := readProcStat(filepath.Join(t.TempDir(), "nope")); total != 0 || idle != 0 {
		t.Fatalf("缺文件应返回 (0,0)，实际 (%d,%d)", total, idle)
	}
}

// CPU% 取两次采样的增量；首次调用用累计值算开机以来平均值。
func TestSampleUsageCPUPercentDelta(t *testing.T) {
	ResetUsageForTest()
	orig := sampleFn
	t.Cleanup(func() { sampleFn = orig; ResetUsageForTest() })

	samples := []usageSample{
		{cpuTotal: 1000, cpuIdle: 500, memUsed: 100, memTotal: 800, uptime: 60, diskPct: 25, ok: true},
		{cpuTotal: 1100, cpuIdle: 510, memUsed: 120, memTotal: 800, uptime: 120, diskPct: 26, ok: true},
	}
	idx := 0
	sampleFn = func(string) usageSample {
		s := samples[idx]
		if idx < len(samples)-1 {
			idx++
		}
		return s
	}

	first := SampleUsage("/data")
	if !first.Available || first.CPUPercent != 50 {
		t.Fatalf("首次采样应为开机平均 50%%，实际 available=%v cpu=%v", first.Available, first.CPUPercent)
	}
	if first.MemUsed != 100 || first.MemTotal != 800 || first.UptimeSeconds != 60 || first.DiskUsedPct != 25 {
		t.Fatalf("字段透传错误: %+v", first)
	}
	second := SampleUsage("/data")
	// dt=100，di=10 → (100-10)/100 = 90%
	if second.CPUPercent != 90 {
		t.Fatalf("第二次采样应为 90%%，实际 %v", second.CPUPercent)
	}
}

func TestSampleUsageUnavailableOnNonLinux(t *testing.T) {
	ResetUsageForTest()
	orig := sampleFn
	t.Cleanup(func() { sampleFn = orig; ResetUsageForTest() })
	sampleFn = func(string) usageSample { return usageSample{} }

	u := SampleUsage("/data")
	if u.Available {
		t.Fatal("平台不可用时应 Available=false")
	}
	if u.CPUPercent != 0 || u.MemTotal != 0 {
		t.Fatalf("不可用平台不应编造数值: %+v", u)
	}
}
