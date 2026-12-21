// Package landlock applies a kernel-enforced filesystem allowlist to the
// calling thread and to everything it starts afterwards.
//
// 本包移植自 ARTEX 仓库（github.com/Autumn-27/artex，AGPL-3.0 同许可）的
// landlock 包（policy.go / landlock_linux.go / landlock_other.go / notices.go），
// 仅做 4zreco 适配：worker 容器整版策略（WorkerPolicy）换成 exec-wrap 的
// 「读全盘 + 可写白名单」策略（见 execwrap_policy.go）。移植代码的语义注释保留
// 上游原意，标 [adapted] 的地方是本仓库的改动。
//
// Landlock（Linux 5.13+）让非特权进程限制自己：没有通过路径规则授予的权限，
// 对施加限制的线程及其之后启动的一切都被拒绝——包括 setsid、双 fork、脱离
// 进程组或活得比父进程久的子进程。限制不可解除，之后施加的策略只能进一步收窄。
// 限制属于线程本身，直到 exec 使其成为新程序的一部分——这也是为什么
// 继续 exec 的调用方必须先锁 OS 线程（见 Restrict）。
//
// Linux 5.13（ABI 1）足以强制执行策略。ABI 2（5.19）增加了跨目录改名/链接用的
// REFER；ABI 3（6.2）增加了 TRUNCATE。即便在强制模式下，ABI 1/2 也不拦截
// truncate。需要截断控制的部署要求 ABI 3+。网络规则（ABI 4）、设备 ioctl
// （ABI 5）与信号/抽象套接字 scope 不在本包拦截面内。
package landlock

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

// ErrUnsupported reports that the running kernel cannot enforce a policy.
var ErrUnsupported = errors.New("landlock: not supported by this kernel (need Linux 5.13+ with CONFIG_SECURITY_LANDLOCK)")

// Access is a bit set of the filesystem rights a rule grants.
type Access uint8

const (
	// Read allows opening files for reading and listing directories.
	Read Access = 1 << iota
	// Write allows creating, modifying, truncating, renaming and removing
	// entries, and writing files, beneath the rule path.
	Write
	// Execute allows executing a file beneath the rule path.
	Execute
)

func (a Access) String() string {
	var parts []string
	if a&Read != 0 {
		parts = append(parts, "read")
	}
	if a&Write != 0 {
		parts = append(parts, "write")
	}
	if a&Execute != 0 {
		parts = append(parts, "execute")
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, "+")
}

// Valid reports whether a is a non-empty combination of known rights.
func (a Access) Valid() bool {
	return a != 0 && a&^(Read|Write|Execute) == 0
}

// Rule grants Access to Path and everything beneath it. A rule can only grant
// rights; anything not granted anywhere in the policy stays denied.
type Rule struct {
	Path   string
	Access Access
	// directoryOnly marks extra directory grants, including ones merged
	// into a base rule. Base rules alone may also refer to files.
	// [adapted] 上游叫 WorkerPolicyWith 内的 directoryOnly，含义不变：施加时用
	// openat2(RESOLVE_NO_SYMLINKS) 解析、并要求确实是一个目录。
	directoryOnly bool
}

// Policy is an allowlist. Rights may come from a path or its ancestors.
type Policy struct {
	Rules []Rule
}

// Validate rejects rules that cannot describe an absolute path or a known set
// of rights. Duplicate paths are allowed: the kernel merges them.
func (p Policy) Validate() error {
	for i, r := range p.Rules {
		if !strings.HasPrefix(r.Path, "/") {
			return fmt.Errorf("landlock: rule %d has a relative path %q", i, r.Path)
		}
		if clean := path.Clean(r.Path); clean != r.Path {
			return fmt.Errorf("landlock: rule %d path %q is not clean (want %q)", i, r.Path, clean)
		}
		// A caller may have edited the rule since ExecWrapPolicy built it. [adapted]
		if r.directoryOnly {
			if _, err := ValidateWritableDir(r.Path); err != nil {
				return err
			}
		}
		if !r.Access.Valid() {
			return fmt.Errorf("landlock: rule %d (%s) has invalid access %d", i, r.Path, r.Access)
		}
	}
	return nil
}

// ManifestEntry is one path of a policy: the rights its own rule grants
// explicitly, and the rights it ends up with once the rules on its ancestors are
// unioned in (Landlock checks a right against the path and every rule above it).
type ManifestEntry struct {
	Path      string
	Explicit  Access
	Effective Access
}

// Manifest lists each rule path once, sorted by path. It combines grants on
// the same path and includes ancestor grants in Effective. This describes
// the policy alone. It cannot confirm enforcement or actual file access.
func (p Policy) Manifest() []ManifestEntry {
	out := make([]ManifestEntry, 0, len(p.Rules))
	seen := make(map[string]bool, len(p.Rules))
	for _, r := range p.Rules {
		if seen[r.Path] {
			continue
		}
		seen[r.Path] = true
		entry := ManifestEntry{Path: r.Path}
		for _, other := range p.Rules {
			if r.Path == other.Path || strings.HasPrefix(r.Path, strings.TrimSuffix(other.Path, "/")+"/") {
				entry.Effective |= other.Access
				if r.Path == other.Path {
					entry.Explicit |= other.Access
				}
			}
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// Effective returns the policy rights granted on path and its ancestors.
func (p Policy) Effective(path string) Access {
	var got Access
	for _, r := range p.Rules {
		if path == r.Path || strings.HasPrefix(path, strings.TrimSuffix(r.Path, "/")+"/") {
			got |= r.Access
		}
	}
	return got
}

// Paths returns the rule paths that grant every right in want, sorted, without
// duplicates.
func (p Policy) Paths(want Access) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range p.Rules {
		if r.Access&want != want || seen[r.Path] {
			continue
		}
		seen[r.Path] = true
		out = append(out, r.Path)
	}
	sort.Strings(out)
	return out
}
