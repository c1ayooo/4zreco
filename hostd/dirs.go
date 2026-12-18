package hostd

import "os"

// hostd 的可写目录：state 放防火墙租约并充当安装脚本的 HOME，cache 放 pip 等
// 缓存。systemd 单元文件的 ReadWritePaths 放行的就是这两处。
const (
	hostdStateDir  = "/var/lib/4zreco-hostd"
	hostdCacheDir  = "/var/cache/4zreco-hostd"
	legacyStateDir = "/var/lib/pojun-hostd"   // rename-compat
	legacyCacheDir = "/var/cache/pojun-hostd" // rename-compat
)

// writableDirs 返回 hostd 当前该用的 (state, cache)。改名前装的实例只有旧目录，
// 旧单元文件也只放行旧目录：新目录还不存在而旧目录在，就继续用旧的——换了目录
// 等于忘了哪些防火墙口子是本进程开的；等 install.sh 迁移后再切过去
// （rename-compat）。
func writableDirs() (state, cache string) {
	if !isDir(hostdStateDir) && isDir(legacyStateDir) {
		return legacyStateDir, legacyCacheDir
	}
	return hostdStateDir, hostdCacheDir
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
