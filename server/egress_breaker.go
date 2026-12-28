package server

// 「目标连续不可达」熔断（v0.12.18）。
//
// 背景：真实任务 #73（hlrencai.com）在目标把测试机出口 IP 封禁后，全部请求都在
// TCP 连接阶段失败；引擎仍持续派发/重试，40 分钟烧掉 1850 万 input token 且没有
// 任何新产出。worker 的「运行时纠偏」只能劝，不能止损。
//
// 本熔断是确定性观测：按任务的工具活动统计「带联网语义的工具调用」的失败/成功。
// 近 15 分钟内连接失败 ≥10 次、跨度 ≥5 分钟且没有任何成功请求 → 自动暂停任务
// （保留全部产出，可随时恢复）；失败 ≥5 次先写一条 error 活动提示。
// 只在「连接阶段失败」上计数，目标返回 4xx/5xx 不算——那说明出口是通的。

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/c1ayooo/4zreco/db"
)

const (
	egressFailWindow     = 15 * time.Minute
	egressWarnAt         = 5
	egressPauseAt        = 10
	egressPauseMinSpan   = 5 * time.Minute
	egressWarnThrottle   = 15 * time.Minute
	egressToolInputCap   = 256
	egressTaskStateCap   = 512
	egressInputDetailCap = 4 << 10
)

// egressNetTools 是名字本身即触目标的工具（调用成功=出口可用）。
var egressNetTools = map[string]bool{
	"http_request": true, "http_probe": true, "scan_with_nuclei": true,
	"api_contract": true, "diff_responses": true, "session_login": true,
	"js_audit": true, "api_fuzz": true, "validate_finding": true,
	"validate_oob": true, "authz_matrix": true, "jwt_probe": true,
	"cors_probe": true, "graphql_probe": true, "upload_probe": true,
	"webshell_exec": true, "webshell_deploy": true, "lateral_move": true,
	"oob_poll": true, "oob_register": true,
}

// egressShellTools 的命令文本里出现这些 token 即视为联网尝试。
var egressShellMarkers = []string{
	"curl", "wget", "http://", "https://", "nmap", "masscan", "nuclei", "ffuf",
	"gobuster", "dirsearch", "httpx", "sqlmap", "hydra", "netcat", "nc ",
	"telnet", "ssh ", "dig ", "nslookup", "ping ", "openssl s_client",
}

var connectFailMarkers = []string{
	"connection timed out", "connect: connection refused", "connection refused",
	"dial tcp", "i/o timeout", "no route to host", "network is unreachable",
	"failed to connect", "couldn't connect", "connection reset by peer",
	"tls handshake timeout", "operation timed out", "timeout was reached",
	"curl: (28)", "curl: (7)", "curl: (35)",
}

var (
	reDialHost = regexp.MustCompile(`(?i)dial tcp (\[[^\]]+\]|[a-z0-9._-]+):`)
	reConnHost = regexp.MustCompile(`(?i)connect to ([a-z0-9._-]+)(?::|\s+port)`)
	reURLHost  = regexp.MustCompile(`(?i)https?://([^/:?#\s]+)`)
	reIPv4     = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
)

type egressState struct {
	toolInputs  map[string]string
	fails       []time.Time
	hosts       map[string]int
	firstFail   time.Time
	lastSuccess time.Time
	warnedAt    time.Time
	paused      bool
}

type egressBreaker struct {
	mu    sync.Mutex
	tasks map[string]*egressState
	now   func() time.Time
}

func newEgressBreaker() *egressBreaker {
	return &egressBreaker{tasks: map[string]*egressState{}, now: time.Now}
}

// observe 消费一条活动。kind=tool_use 只记录入参（供 tool_result 关联命令）；
// kind=tool_result 才做成功/失败判定。返回需要额外写入的活动与是否应暂停任务。
func (b *egressBreaker) observe(taskID string, a db.Activity) (warn *db.Activity, pause bool) {
	if b == nil || taskID == "" {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.now == nil {
		b.now = time.Now
	}
	st := b.tasks[taskID]
	if st == nil {
		if len(b.tasks) >= egressTaskStateCap {
			for k := range b.tasks {
				delete(b.tasks, k)
				break
			}
		}
		st = &egressState{toolInputs: map[string]string{}, hosts: map[string]int{}}
		b.tasks[taskID] = st
	}
	switch a.Kind {
	case "tool_use":
		if a.ToolUseID == "" {
			return nil, false
		}
		in := a.Detail
		if len(in) > egressInputDetailCap {
			in = in[:egressInputDetailCap]
		}
		if len(st.toolInputs) >= egressToolInputCap {
			for k := range st.toolInputs {
				delete(st.toolInputs, k)
				break
			}
		}
		st.toolInputs[a.ToolUseID] = in
		return nil, false
	case "tool_result":
	default:
		return nil, false
	}
	input := st.toolInputs[a.ToolUseID]
	delete(st.toolInputs, a.ToolUseID)
	if !isEgressTool(a.Tool, input) {
		return nil, false
	}
	now := b.now()
	if !a.IsError {
		st.lastSuccess = now
		st.fails = st.fails[:0]
		st.hosts = map[string]int{}
		st.firstFail = time.Time{}
		st.paused = false // 成功请求解除熔断暂停（内部版 v0.12.69 取长，批六 A10）：不清则本进程内该任务再也不会被熔断
		return nil, false
	}
	if !looksLikeConnectFailure(a.Detail) {
		return nil, false
	}
	// 失败：只保留窗口内的样本。一次工具结果里可能有一整段循环/作业日志，
	// 按行统计连接失败次数（否则「一个 Bash 里循环 curl 15 次」只会算 1 次）。
	units := connectFailureUnits(a.Detail)
	cut := now.Add(-egressFailWindow)
	kept := st.fails[:0]
	for _, ts := range st.fails {
		if ts.After(cut) {
			kept = append(kept, ts)
		}
	}
	st.fails = kept
	for i := 0; i < units; i++ {
		st.fails = append(st.fails, now)
	}
	if st.firstFail.IsZero() {
		st.firstFail = now
	}
	if host := extractHost(a.Detail, input); host != "" {
		st.hosts[host]++
	} else {
		st.hosts["未知主机"]++
	}
	n := len(st.fails)
	if n >= egressWarnAt && (st.warnedAt.IsZero() || now.Sub(st.warnedAt) >= egressWarnThrottle) {
		st.warnedAt = now
		w := db.Activity{Worker: "system", Kind: "error", IsError: true,
			Summary: fmt.Sprintf("目标连续不可达：近 %d 分钟连接失败 %d 次（%s），没有任何成功请求。可先处理范围内其它资产；若持续无成功请求，达到 %d 次将暂停任务，并按 5/15/30/60/120 分钟退避自动重试。",
				int(egressFailWindow.Minutes()), n, topHosts(st.hosts, 3), egressPauseAt)}
		warn = &w
	}
	span := now.Sub(st.firstFail)
	noRecentSuccess := st.lastSuccess.IsZero() || now.Sub(st.lastSuccess) >= egressFailWindow
	// 单次结果里就含 ≥阈值 条连接失败（典型：一个 Bash 循环 curl 15 次全超时）
	// 时不再等跨度——这已经不是偶发抖动。
	bulk := units >= egressPauseAt
	if !st.paused && n >= egressPauseAt && (span >= egressPauseMinSpan || bulk) && noRecentSuccess {
		st.paused = true
		pause = true
	}
	return warn, pause
}

// isEgressTool 判断这次调用是否在打目标：名字属于联网工具，或 shell 命令文本带联网语义。
func isEgressTool(tool, input string) bool {
	if egressNetTools[strings.TrimSpace(tool)] {
		return true
	}
	switch tool {
	case "Bash", "job_start", "shell_send", "shell_open":
		s := strings.ToLower(input)
		for _, m := range egressShellMarkers {
			if strings.Contains(s, m) {
				return true
			}
		}
	}
	return false
}

func looksLikeConnectFailure(detail string) bool {
	s := strings.ToLower(detail)
	for _, m := range connectFailMarkers {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

// connectFailureUnits 统计一段工具输出里出现连接失败的行数（上限 32）。
// 工具结果可能是脚本/作业的整段日志，一次调用里可能包含多次失败尝试。
func connectFailureUnits(detail string) int {
	n := 0
	for _, line := range strings.Split(detail, "\n") {
		if looksLikeConnectFailure(line) {
			n++
			if n >= 32 {
				return n
			}
		}
	}
	if n == 0 {
		return 1
	}
	return n
}

func extractHost(detail, input string) string {
	for _, re := range []*regexp.Regexp{reDialHost, reConnHost, reURLHost} {
		if m := re.FindStringSubmatch(detail); len(m) > 1 {
			return strings.Trim(m[1], "[]")
		}
	}
	for _, re := range []*regexp.Regexp{reURLHost, reDialHost, reConnHost} {
		if m := re.FindStringSubmatch(input); len(m) > 1 {
			return strings.Trim(m[1], "[]")
		}
	}
	if m := reIPv4.FindString(input); m != "" {
		return m
	}
	return ""
}

func topHosts(hosts map[string]int, n int) string {
	type kv struct {
		h string
		c int
	}
	all := make([]kv, 0, len(hosts))
	for h, c := range hosts {
		all = append(all, kv{h, c})
	}
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			if all[j].c > all[i].c {
				all[i], all[j] = all[j], all[i]
			}
		}
	}
	if len(all) > n {
		all = all[:n]
	}
	parts := make([]string, 0, len(all))
	for _, x := range all {
		parts = append(parts, fmt.Sprintf("%s×%d", x.h, x.c))
	}
	return strings.Join(parts, "、")
}

// forget 在任务终止/删除时清掉内存状态。
func (b *egressBreaker) forget(taskID string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	delete(b.tasks, taskID)
	b.mu.Unlock()
}
