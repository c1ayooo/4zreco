package landlock

import (
	"fmt"
	pkgpath "path"
	"strings"
)

// exec-wrap 的策略层。整体改编（[adapted]）自 ARTEX 仓库
// （github.com/Autumn-27/artex，AGPL-3.0 同许可）的 landlock/worker_policy.go
// 与 notices.go：上游是 worker 容器的整版 allowlist（/workspace、/home/exec、
// pycache 前缀等），本仓库 exec-wrap 的拦截面是「读全盘 + 可写白名单」——
// 读写清单由运营者经 ZRECO_EXEC_LANDLOCK 提供，命令的工作目录自动并入。

// Markers for the two ways a caller can fail to get the policy it asked for.
// They are printed by the exec-wrap branch (cmd/4zreco + execpriv) so a log
// reader can tell a degradation from a refusal. Keep the wording stable.
// （移植自上游 notices.go，措辞保持不变。）

// DegradedNotice is the marker exec-wrap prints when it could not apply the
// policy and started the command without it.
const DegradedNotice = "landlock policy not applied"

// RefusedNotice marks a policy or grant failure that prevented startup.
const RefusedNotice = "refusing to run the command"

// refusedWritableRoots may never be granted as writable directories. Writing
// under them is never a working directory: kernel trees and the device tree
// take write grants only from the fixed device rules of ExecWrapPolicy, and a
// writable /dev would open device nodes to the wrapped command.
// [adapted] 上游拒绝清单还含 /app /data /keys /root（其容器布局专属），本仓库
// 只保留对任何布局都成立的内核树与设备树。
var refusedWritableRoots = []string{"/proc", "/sys", "/dev"}

// ValidateWritableDir normalizes one operator-provided writable directory:
// absolute, clean, not the filesystem root, and outside the refused roots. The
// same check runs at policy build time (ExecWrapPolicy) and inside
// Policy.Validate, so a whitelist cannot differ between the two.
// （改编自上游 ValidateGrantPath。）
func ValidateWritableDir(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || !strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("landlock: 可写目录 %q 必须是绝对路径", p)
	}
	if strings.ContainsRune(p, 0) || len(p) > 255 {
		return "", fmt.Errorf("landlock: 可写目录非法")
	}
	clean := pkgpath.Clean(p)
	if clean != p {
		return "", fmt.Errorf("landlock: 可写目录 %q 不是干净路径（应为 %q）", p, clean)
	}
	if clean == "/" {
		return "", fmt.Errorf("landlock: 文件系统根不能作为可写目录")
	}
	for _, root := range refusedWritableRoots {
		if clean == root || strings.HasPrefix(clean, root+"/") {
			return "", fmt.Errorf("landlock: %s 不能作为可写目录", clean)
		}
	}
	return clean, nil
}

// ExecWrapPolicy builds the policy the exec-wrap branch applies to a wrapped
// command: read and execute across the whole filesystem (读全盘), write only on
// the given whitelist directories (each also implied writable along its
// ancestors' rights), plus the character devices and pseudo-terminal nodes
// every shell and tool expects to write. Rights accumulate along a path: /tmp
// entries inherit read+execute from the root rule, so the whitelist directories
// end up RWX — that is what a working directory is for, and everything outside
// them stays read-only. [adapted] 改编自上游 WorkerPolicy 的机制（设备规则、
// 权限沿路径累加），白名单来自环境而不是镜像布局。
//
// Every whitelist entry must pass ValidateWritableDir; an invalid entry is an
// error (the caller refuses to start the command rather than running it
// unfenced). Whitelist directories must exist when Restrict installs the
// policy; only the base policy can grant execution; a grant on a path that
// already has a rule merges into it (rights union).
func ExecWrapPolicy(writableDirs []string) (Policy, error) {
	rules := []Rule{
		// 读全盘 + 执行：解释器、工具链、共享库与被包装命令本身都要能读能 exec。
		// 写不在其中：可写面完全由白名单与设备规则决定。
		{Path: "/", Access: Read | Execute},
		// 每个 shell 与工具都期望可写的字符设备。/dev 本体保持只读（读权来自
		// 根规则），因此 /dev/shm 不能用来落一个可写文件。
		{Path: "/dev/null", Access: Write},
		{Path: "/dev/zero", Access: Write},
		{Path: "/dev/full", Access: Write},
		{Path: "/dev/random", Access: Write},
		{Path: "/dev/urandom", Access: Write},
		{Path: "/dev/tty", Access: Write},
		{Path: "/dev/ptmx", Access: Write},
		// 伪终端从端（script、ssh -t）。
		{Path: "/dev/pts", Access: Read | Write},
	}
	for _, d := range writableDirs {
		clean, err := ValidateWritableDir(d)
		if err != nil {
			return Policy{}, err
		}
		rules = append(rules, Rule{Path: clean, Access: Read | Write, directoryOnly: true})
	}
	return Policy{Rules: rules}, nil
}
