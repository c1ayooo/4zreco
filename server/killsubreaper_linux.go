//go:build linux

package server

import (
	"sync"
	"syscall"
)

var subreaperOnce sync.Once

// EnableChildSubreaper 把面板进程设为 Linux child subreaper
// （PR_SET_CHILD_SUBREAPER；ARTEX 对照下放计划 P6）。此后 agent 经 setsid、
// nohup 或双 fork 制造的孤儿子进程会重新挂到本进程名下（而不是 PID 1），
// 暂停/停止任务与进程退出前的清理才能确定性地收割它们。失败静默——老内核
// 不支持该 prctl 时保持原行为。
func EnableChildSubreaper() {
	subreaperOnce.Do(func() {
		const prSetChildSubreaper = 36
		_, _, _ = syscall.Syscall6(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0, 0, 0, 0)
	})
}
