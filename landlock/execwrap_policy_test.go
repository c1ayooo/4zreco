package landlock

import (
	"strings"
	"testing"
)

// 复核 finding（三期）：ExecWrapPolicy 的拒绝清单校验与 ValidateWritableDir
// 是「拒绝启动」语义所在，必须有回归覆盖。
func TestValidateWritableDir(t *testing.T) {
	if _, err := ValidateWritableDir("/tmp/w"); err != nil {
		t.Fatalf("合法可写目录不应报错: %v", err)
	}
	for _, bad := range []string{
		"tmp/w",            // 非绝对
		"/tmp//w",          // 不干净
		"/",                // 文件系统根
		"/proc",            // 拒绝清单
		"/dev/shm/x",       // 拒绝清单子路径
		"/etc/passwd/../x", // 点段
		"",                 // 空
	} {
		if _, err := ValidateWritableDir(bad); err == nil {
			t.Fatalf("%q 应被拒绝", bad)
		}
	}
}

func TestExecWrapPolicyRejectsInvalidDirs(t *testing.T) {
	if _, err := ExecWrapPolicy([]string{"/"}); err == nil {
		t.Fatalf("根目录白名单应被拒绝（防无围栏误配）")
	}
	p, err := ExecWrapPolicy(nil)
	if err != nil {
		t.Fatalf("空白名单应得到基线策略: %v", err)
	}
	if len(p.Rules) == 0 {
		t.Fatalf("基线策略应含 /dev 等固定条目")
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("内置策略应通过校验: %v", err)
	}
	for _, r := range p.Rules {
		if !strings.HasPrefix(r.Path, "/") {
			t.Fatalf("规则路径应为绝对路径: %+v", r)
		}
	}
}
