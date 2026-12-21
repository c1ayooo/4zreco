//go:build unix

package execpriv

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/c1ayooo/4zreco/landlock"
)

// execpriv 的 unix 实现。降权/ shim 机制移植自 ARTEX 仓库
// （github.com/Autumn-27/artex，AGPL-3.0 同许可）的 server/execpriv_unix.go；
// 与上游的差异：不装 PATH bash shim、不迁移 data/ 目录属主（那部分依赖上游的
// run-dir 布局，未随本子集移植，见交付报告），且失败语义按本仓库要求统一为
// 「记日志、按当前身份放行」。

// WrapEnabled 报告 exec-wrap 是否有任一闸开着（降权开关或 Landlock 白名单）。
// Windows 上恒为 false（execpriv_other.go）。
func WrapEnabled() bool {
	return Resolve().Enabled || len(LandlockDirs()) > 0
}

// PrepareStart 给 c 挂上执行者身份（SysProcAttr.Credential），仅当降权开关
// 开启且本进程 euid==0。返回是否真的挂了凭据。c 已有的 SysProcAttr（如作业的
// Setpgid）原样保留，只补 Credential 字段。
// （移植自上游 applyExecCredential，去掉 executor HOME 注入——上游先建
// exec-home 目录再注入，本子集不迁移 data/ 属主，注入只会指到一个不可写目录。）
func PrepareStart(c *exec.Cmd) bool {
	p := Resolve()
	if !p.Enabled {
		return false
	}
	if os.Geteuid() != 0 {
		logOncef("[execpriv] 本进程非 root（euid=%d），无法降权，子进程保持当前身份", os.Geteuid())
		return false
	}
	if c.SysProcAttr == nil {
		c.SysProcAttr = &syscall.SysProcAttr{}
	}
	c.SysProcAttr.Credential = &syscall.Credential{Uid: p.UID, Gid: p.GID, Groups: []uint32{p.GID}}
	return true
}

// Start 启动 c。凭据已挂且 Start 在「进程创建层」失败（不是命令自身的非零退出
// ——那类错误是 ExitError，说明 setuid 已成功、命令已跑过）时，视为降权本身
// 不可用（典型：容器 seccomp 禁 setuid）：记日志、摘掉凭据、按原身份重试一次。
// 满足「降权失败记日志并不降权放行，不 panic」。
func Start(c *exec.Cmd) error {
	dropped := PrepareStart(c)
	err := c.Start()
	if err == nil || !dropped || isExitError(err) {
		return err
	}
	logDropRetry(err)
	return c.Start()
}

// RunCombined 以合并输出运行 c，重试语义同 Start。
func RunCombined(c *exec.Cmd) ([]byte, error) {
	dropped := PrepareStart(c)
	out, err := c.CombinedOutput()
	if err == nil || !dropped || isExitError(err) {
		return out, err
	}
	logDropRetry(err)
	return c.CombinedOutput()
}

func isExitError(err error) bool {
	var ee *exec.ExitError
	return errors.As(err, &ee)
}

func logDropRetry(cause error) {
	log.Printf("[execpriv] 降权启动失败（setuid 可能被容器/内核限制），摘除凭据按当前身份重试: %v", cause)
}

// WrapShellCommand 把一条 shell 命令文本包成经 exec-wrap 的等价命令行：
//
//	'<self>' __exec-wrap -- bash -c '<cmd>'
//
// 返回 "" 表示不包装（闸没开 / 定位自身二进制失败）。只在 unix 上可能返回
// 非空——norma 的非 Windows shell 是 `bash -c`（tool/task.go shellCmd），包装串
// 的引号规则与之匹配。外层 norma bash 仍以服务端身份运行；SDK 没有 shell 路径
// 覆盖点，bash 本体的降权未随本子集落地（见交付报告 deferred）。
func WrapShellCommand(cmd string) string {
	if !WrapEnabled() {
		return ""
	}
	self, err := os.Executable()
	if err != nil {
		log.Printf("[execpriv] 无法定位自身二进制，命令不套 exec-wrap: %v", err)
		return ""
	}
	return shellQuotePOSIX(self) + " " + ExecWrapArg + " -- bash -c " + shellQuotePOSIX(cmd)
}

// shellQuotePOSIX 单引号包裹一个值，用于安全 shell 插值（与 server.shellQuote
// 同规则；独立实现避免引 server 包进 execpriv）。
func shellQuotePOSIX(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// RunExecWrap 实现 exec-wrap 分支：argv 形如 ["--", <cmd>, <args>...]。
// 顺序：锁 OS 线程 → 施加 Landlock（ZRECO_EXEC_LANDLOCK 白名单，空=跳过）→
// 按 ZRECO_EXEC_DROP 降权 → exec 剩余 argv。本函数不返回：exec 成功则进程被
// 替换；失败则 exit 126。
func RunExecWrap(argv []string) {
	// Landlock 与 PR_SET_NO_NEW_PRIVS 都是 per-thread 属性，exec 必须发生在
	// 施加限制的同一线程上。锁住后本 goroutine 不再迁移，exec 后整个进程被替换，
	// 锁无需释放。
	runtime.LockOSThread()
	if len(argv) < 2 || argv[0] != "--" {
		wrapFail(errors.New("exec-wrap 用法: 4zreco __exec-wrap -- <cmd> [args...]"))
	}
	if dirs := LandlockDirs(); len(dirs) > 0 {
		applyWrapLandlock(dirs)
	}
	if p := Resolve(); p.Enabled {
		if err := dropTo(p); err != nil {
			// 降权不可用：记标记行，按当前身份继续（容器 root 场景保持现状）。
			fmt.Fprintf(os.Stderr, "4zreco: execpriv 降权未生效，按当前身份继续: %v\n", err)
		}
	}
	target := argv[1]
	if !strings.Contains(target, "/") {
		resolved, err := exec.LookPath(target)
		if err != nil {
			wrapFail(fmt.Errorf("%q: %w", target, err))
		}
		target = resolved
	}
	if err := syscall.Exec(target, argv[1:], os.Environ()); err != nil {
		// exec 失败绝不能回退成「继续跑服务端」：那会让包装器变成一个假 4zreco
		// 实例。按上游 shimFail 语义停在这里。
		wrapFail(fmt.Errorf("exec %s: %w", target, err))
	}
}

// applyWrapLandlock 构建并施加 exec-wrap 策略。白名单条目非法（非绝对/不干净/
// 命中拒绝清单）是「拒绝启动」——宁可让这条工具调用失败也不放行一个无围栏命令；
// 内核施加失败（内核 <5.13、seccomp 挡 syscall 等）是「降级」——打 DegradedNotice
// 标记后无围栏继续。与上游 exec-wrap 的两级语义一致。
func applyWrapLandlock(dirs []string) {
	// 工作目录继承：命令的 cwd 并入可写白名单（EvalSymlinks 得到真实路径，避免
	// openat2(RESOLVE_NO_SYMLINKS) 拒绝符号链接组件；解析失败就只用白名单）。
	// 根路径除外：面板 cwd=/ （容器 WORKDIR / 常见）时并入 "/" 会让策略校验
	// 拒绝整条命令（wrapFail 126）；命令对 / 本身没有可写需求，跳过即可。
	if cwd, err := os.Getwd(); err == nil {
		if real, err := filepath.EvalSymlinks(cwd); err == nil && real != "/" {
			dirs = append(append([]string(nil), dirs...), real)
		}
	}
	policy, err := landlock.ExecWrapPolicy(dirs)
	if err != nil {
		wrapFail(fmt.Errorf("%s: %w", landlock.RefusedNotice, err))
	}
	if err := landlock.Restrict(policy); err != nil {
		fmt.Fprintf(os.Stderr, "4zreco: %s: %v\n", landlock.DegradedNotice, err)
	}
}

// dropTo 把当前进程切到 uid/gid：NNP → setgroups → setgid → setuid → 校验。
// 移植自上游 enterExecutor/dropTo（执行顺序保持：NNP 必须在身份切换前打上，
// 否则降权后的进程仍能经 setuid 位/file capabilities 重获特权）。
func dropTo(p Privilege) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("本进程非 root（euid=%d），无法切到 uid %d", os.Geteuid(), p.UID)
	}
	if os.Getuid() == int(p.UID) && os.Getgid() == int(p.GID) {
		return nil // 已是目标身份（嵌套包装），直接通过
	}
	if err := setNoNewPrivs(); err != nil {
		// NNP 在非 Linux unix 上不可用：记日志继续降权（降权本身仍有意义），
		// 只有 Linux 才对 Landlock 有硬性要求，而那条路径里 Restrict 自带 NNP。
		fmt.Fprintf(os.Stderr, "4zreco: execpriv no_new_privs 未生效: %v\n", err)
	}
	if err := syscall.Setgroups([]int{int(p.GID)}); err != nil {
		return fmt.Errorf("setgroups: %w", err)
	}
	if err := syscall.Setgid(int(p.GID)); err != nil {
		return fmt.Errorf("setgid %d: %w", p.GID, err)
	}
	if err := syscall.Setuid(int(p.UID)); err != nil {
		return fmt.Errorf("setuid %d: %w", p.UID, err)
	}
	if os.Getuid() != int(p.UID) || os.Geteuid() != int(p.UID) || os.Getgid() != int(p.GID) {
		return fmt.Errorf("降权到 %d:%d 未生效", p.UID, p.GID)
	}
	return nil
}

// wrapFail 让包装器带着原因退出：绝不能落回服务端主流程。
// （移植自上游 shimFail，exit 126 = 命令因权限/找不到而无法执行。）[adapted]
func wrapFail(err error) {
	fmt.Fprintf(os.Stderr, "4zreco: agent 子进程未能启动: %v\n", err)
	os.Exit(126)
}
