// Package execpriv 是 agent 侧子进程降权 + Landlock 围栏的显式开关层
// （ARTEX 对照下放计划：能安全落地的子集）。
//
// 设计约束：
//   - 默认全关。只有环境变量 ZRECO_EXEC_DROP=1（envcompat.Get("EXEC_DROP")，
//     兼容回读旧前缀）显式开启降权；ZRECO_EXEC_LANDLOCK 给出逗号分隔的可写
//     目录白名单时才施加 Landlock。容器里 data/ 属主未知，默认关闭防止降权后
//     写权限炸裂。
//   - 降权目标身份经 ZRECO_EXEC_UID / ZRECO_EXEC_GID 配置，默认 10001，且不能
//     是 0（root）。
//   - 只在进程 euid==0 时降权；降权失败（如容器 seccomp 禁 setuid、非 root
//     启动）记日志并按当前身份放行，不 panic、不阻断工具调用。
//   - Windows / 非 Linux 平台全部 no-op（见 execpriv_other.go）。
//
// 两条路径：
//   - 本仓库自己 exec 的点（server/customtool.go 的 script 执行器、
//     agent/tools_jobs.go 的 job_start）直接用 Start / RunCombined：
//     SysProcAttr.Credential 降权。
//   - 经 norma SDK bash 运行的命令工具走 WrapShellCommand + main.go 的
//     __exec-wrap 分支（RunExecWrap）：Landlock 白名单 + 降权后 exec 真正的
//     命令。机制移植自 ARTEX（github.com/Autumn-27/artex，AGPL-3.0 同许可）
//     的 server/execpriv*.go 与 landlock 包。
package execpriv

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"

	"github.com/c1ayooo/4zreco/envcompat"
)

// DefaultExecUID / DefaultExecGID 是降权目标的默认身份。它是数字 id，不是
// 系统账户：内核接受任意 uid。
const (
	DefaultExecUID = 10001
	DefaultExecGID = 10001
)

// ExecWrapArg 是 exec-wrap 自包装调用的 argv 标记：
// [4zreco __exec-wrap -- <cmd> <args...>]（cmd/4zreco/main.go 分派）。
const ExecWrapArg = "__exec-wrap"

// Privilege 是 agent 子进程的目标身份。零值 = 关闭：子进程保持服务端身份，
// 即本改动之前的行为。
type Privilege struct {
	Enabled bool
	UID     uint32
	GID     uint32
}

// Resolve 把 ZRECO_EXEC_DROP / ZRECO_EXEC_UID / ZRECO_EXEC_GID 解析成目标身份。
// 开关没开、目标非法（解析失败或为 0）时返回零值并记一行日志——显式开闸但配错
// 不静默。
func Resolve() Privilege {
	if strings.TrimSpace(envcompat.Get("EXEC_DROP")) != "1" {
		return Privilege{}
	}
	p := Privilege{Enabled: true, UID: DefaultExecUID, GID: DefaultExecGID}
	if v := strings.TrimSpace(envcompat.Get("EXEC_UID")); v != "" {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			logOncef("[execpriv] ZRECO_EXEC_UID=%q 不是合法 uid，降权保持关闭", v)
			return Privilege{}
		}
		p.UID = uint32(n)
	}
	if v := strings.TrimSpace(envcompat.Get("EXEC_GID")); v != "" {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			logOncef("[execpriv] ZRECO_EXEC_GID=%q 不是合法 gid，降权保持关闭", v)
			return Privilege{}
		}
		p.GID = uint32(n)
	}
	if p.UID == 0 || p.GID == 0 {
		logOncef("[execpriv] 降权目标不能是 root（uid=%d gid=%d），EXEC_DROP 保持关闭", p.UID, p.GID)
		return Privilege{}
	}
	return p
}

// LandlockDirs 解析 ZRECO_EXEC_LANDLOCK（逗号分隔的可写目录白名单）。
// 未设置或为空返回 nil = 不施加 Landlock。合法性（绝对路径/干净/不在拒绝清单）
// 由 landlock.ValidateWritableDir 在构建策略时校验。
func LandlockDirs() []string {
	raw := envcompat.Get("EXEC_LANDLOCK")
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var execLogOnce sync.Map

// logOncef 每条不同文案在进程生命周期内只记一次日志。
func logOncef(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if _, loaded := execLogOnce.LoadOrStore(msg, true); !loaded {
		log.Print(msg)
	}
}
