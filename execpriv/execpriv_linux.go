//go:build linux

package execpriv

import (
	"fmt"
	"syscall"
)

// prSetNoNewPrivs 是 linux/prctl.h 的 PR_SET_NO_NEW_PRIVS。打上后 execve 无法
// 带来特权（setuid 位、file capabilities），降权到执行者身份的进程不能经
// setuid 二进制重回 root。
// （移植自 ARTEX server/execpriv_linux.go。）
const prSetNoNewPrivs = 38

// setNoNewPrivs 在调用线程上设置 PR_SET_NO_NEW_PRIVS。该标志是 per-thread 的，
// 由该线程 fork/exec 的一切继承它。
func setNoNewPrivs() error {
	if _, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0, 0, 0, 0); errno != 0 {
		return fmt.Errorf("no_new_privs: prctl(PR_SET_NO_NEW_PRIVS): %w", errno)
	}
	return nil
}
