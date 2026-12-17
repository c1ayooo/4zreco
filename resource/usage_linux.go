//go:build linux

package resource

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// samplePlatform 读 /proc/stat、/proc/meminfo、/proc/uptime 与数据盘 statfs。
// 全部是纯文件读取，微秒级；cgroup 限额复用 readCapacity（容器内内存总量/已用
// 以 cgroup 为准，避免把宿主的 64G 当成自己的）。
func samplePlatform(dataDir string) usageSample {
	procRoot := envPath("POJUN_RESOURCE_PROC", "/proc")
	sysRoot := envPath("POJUN_RESOURCE_SYSFS", "/sys/fs/cgroup")

	var s usageSample
	s.cpuTotal, s.cpuIdle = readProcStat(filepath.Join(procRoot, "stat"))
	if s.cpuTotal == 0 {
		return s // 没有 /proc/stat 不可能是 Linux 生产环境
	}

	c := readCapacity(procRoot, sysRoot, float64(runtime.NumCPU()))
	s.memTotal = c.MemTotal
	if c.MemCurrent > 0 {
		s.memUsed = c.MemCurrent
	} else if c.MemTotal > c.MemAvailable {
		s.memUsed = c.MemTotal - c.MemAvailable
	}

	if dataDir != "" {
		if st, err := statfs(dataDir); err == nil && st.Total > 0 {
			used := st.Total - st.Free
			s.diskPct = float64(used) * 100 / float64(st.Total)
		}
	}

	if raw, err := os.ReadFile(filepath.Join(procRoot, "uptime")); err == nil {
		if f := strings.Fields(string(raw)); len(f) > 0 {
			if sec, err := strconv.ParseFloat(f[0], 64); err == nil {
				s.uptime = int64(sec)
			}
		}
	}
	s.ok = true
	return s
}
