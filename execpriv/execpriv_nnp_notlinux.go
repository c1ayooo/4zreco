//go:build unix && !linux

package execpriv

import "errors"

// PR_SET_NO_NEW_PRIVS 是 Linux 专属。非 Linux unix（macOS/BSD）上降权仍可
// best-effort 进行（dropTo 会先记日志再继续），这里只保证可编译、fail-safe。
// （对应 ARTEX server/execpriv_nonlinux.go 的桩。）

var errNoNewPrivsUnsupported = errors.New("no_new_privs: PR_SET_NO_NEW_PRIVS 在本平台不可用")

func setNoNewPrivs() error { return errNoNewPrivsUnsupported }
