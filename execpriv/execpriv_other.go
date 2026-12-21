//go:build !unix

package execpriv

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// 非 unix（Windows 等）平台：没有 unix 凭据，降权与 Landlock 都不可能。
// 所有闸保持关闭，包装决策（WrapEnabled/WrapShellCommand）恒为否——Windows
// 行为与本改动之前完全一致。RunExecWrap 退化为透传执行，保证 argv 分支即使
// 被手工调到也不改变语义地执行目标命令。

func WrapEnabled() bool { return false }

func PrepareStart(*exec.Cmd) bool { return false }

func Start(c *exec.Cmd) error { return c.Start() }

func RunCombined(c *exec.Cmd) ([]byte, error) { return c.CombinedOutput() }

func WrapShellCommand(string) string { return "" }

// RunExecWrap 透传执行目标命令并以其退出码退出。无 Landlock、无降权。
func RunExecWrap(argv []string) {
	if len(argv) < 2 || argv[0] != "--" {
		fmt.Fprintln(os.Stderr, "4zreco: exec-wrap 用法: 4zreco __exec-wrap -- <cmd> [args...]")
		os.Exit(126)
	}
	c := exec.Command(argv[1], argv[2:]...)
	c.Stdout, c.Stderr, c.Stdin = os.Stdout, os.Stderr, os.Stdin
	c.Env = os.Environ()
	c.Dir, _ = os.Getwd()
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			os.Exit(ee.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "4zreco: agent 子进程未能启动: %v\n", err)
		os.Exit(126)
	}
	os.Exit(0)
}
