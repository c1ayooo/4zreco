package execpriv

import (
	"testing"
)

// 复核 finding（三期）：新安全包零测试。本文件覆盖 Resolve 的开关/非法值门控
// 与 LandlockDirs 的解析——这两个函数决定「降权/围栏是否生效」，是 fail-open
// 语义所在；进程创建与 Landlock 施加路径需要 root/内核配合，留给连库门禁与
// 部署验证。
func TestResolveGating(t *testing.T) {
	t.Setenv("ZRECO_EXEC_DROP", "")
	if p := Resolve(); p.Enabled {
		t.Fatalf("EXEC_DROP 未显式开启时应保持关闭")
	}
	t.Setenv("ZRECO_EXEC_DROP", "1")
	p := Resolve()
	if !p.Enabled || p.UID != DefaultExecUID || p.GID != DefaultExecGID {
		t.Fatalf("EXEC_DROP=1 应启用默认身份 10001，got %+v", p)
	}
	t.Setenv("ZRECO_EXEC_UID", "not-a-number")
	if p := Resolve(); p.Enabled {
		t.Fatalf("非法 uid 应保持关闭")
	}
	t.Setenv("ZRECO_EXEC_UID", "0")
	if p := Resolve(); p.Enabled {
		t.Fatalf("降权目标 uid=0 应保持关闭")
	}
	t.Setenv("ZRECO_EXEC_UID", "12345")
	t.Setenv("ZRECO_EXEC_GID", "12345")
	if p := Resolve(); !p.Enabled || p.UID != 12345 || p.GID != 12345 {
		t.Fatalf("显式 uid/gid 应生效，got %+v", p)
	}
}

func TestLandlockDirsParsing(t *testing.T) {
	t.Setenv("ZRECO_EXEC_LANDLOCK", "")
	if dirs := LandlockDirs(); dirs != nil {
		t.Fatalf("未设置应返回 nil（不施加围栏），got %v", dirs)
	}
	t.Setenv("ZRECO_EXEC_LANDLOCK", " /tmp/w , /var/tmp/w2 ,")
	dirs := LandlockDirs()
	if len(dirs) != 2 || dirs[0] != "/tmp/w" || dirs[1] != "/var/tmp/w2" {
		t.Fatalf("应按逗号切分并去空白，got %v", dirs)
	}
}
