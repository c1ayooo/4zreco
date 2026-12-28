package agent

import "runtime"

// shellEnvironmentGuidance tells the model which shell the Bash tool actually
// runs on this host. On Windows the SDK executes Bash via PowerShell (-Command),
// while the prompt/examples are POSIX-oriented; without this workers burn steps
// on parser errors such as `cd /e/... 2>/dev/null || ...`（内部版 v0.12.68 取长，
// 实测任务 #115）。Non-Windows hosts return ""（零成本）。
func shellEnvironmentGuidance() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	return `
【本机 shell（代码内置）】
- 本平台 Windows 上 Bash 工具实际由 PowerShell 执行，不是 bash：请直接写 PowerShell 语法（Set-Location、Get-ChildItem、Get-Content、Invoke-WebRequest/curl.exe；多条命令用换行或分号分隔），不要写 POSIX 的 2>/dev/null、||、&& 或 $(...) 作为命令分隔。
- 必须用 Linux 工具/bash 时显式调用 Git Bash：& 'C:\Program Files\Git\usr\bin\bash.exe' -lc "..."（并注意 PowerShell 引号转义）；不要把 bash 语法直接当 Bash 工具参数。
- 不要为了找扫描器/字典/工具而递归搜索宿主 C:/E: 盘：先用现有工具/discovery_plan；缺少字典时改用少量高价值路径手测，找不到就如实写 fact。
`
}
