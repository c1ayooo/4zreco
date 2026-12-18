package server

import (
	"fmt"
	"strings"
	"time"

	pgdb "github.com/c1ayooo/4zreco/db"
)

// oastFindingDraft 是 port_oast 的回调命中钩子：回调落库后自动生成一条 4zreco
// 发现草稿（findings 表，status=pending），让「带外命中」直接进入漏洞台账与
// 报告链路，而不是只躺在 oast_interactions 里等 agent 想起来上报。
//
// 设计要点：
//   - 同一 token 只建一条草稿（首个回调），后续回调经 OASTFirstFindingID 挂到
//     同一条，避免扫描器/多次回连刷屏。每次回调本身仍完整记录在
//     oast_interactions（证据链 append-only）。
//   - 草稿只陈述事实（token、时间、来源 IP、UA、命中规则），漏洞类别用「其他」、
//     定级 low——带外回调证明「请求发生了」，但类别（SSRF/XXE/RCE）需要 agent
//     与注入点关联后才定论，所以留在草稿态（pending）交给 planner/人处置。
//   - task_id<=0（无任务归属的系统测试）只记 interaction，不建草稿。
func (m *Manager) oastFindingDraft(it pgdb.OASTInteraction) (int64, error) {
	// 已有草稿 → 复用（幂等）。
	if existing, err := m.pg.OASTFirstFindingID(it.Token); err != nil {
		return 0, err
	} else if existing > 0 {
		return existing, nil
	}
	if it.TaskID <= 0 {
		return 0, nil
	}

	// 命中规则：路径回调 /t/<token> 或主机名回调 <token>.zone。
	rule := "路径回调 /t/" + it.Token
	if it.Host != "" && strings.HasPrefix(it.Host, it.Token+".") {
		rule = "主机名回调 " + it.Host
	}
	received := it.Received
	if received.IsZero() {
		received = time.Now()
	}
	summary := fmt.Sprintf("带外回调命中：token %s 于 %s 收到来自 %s 的 %s 请求",
		it.Token, received.Format(time.RFC3339), it.Peer, it.Method)
	evidence := fmt.Sprintf("token: %s\n"+
		"回调时间: %s\n"+
		"来源 IP: %s\n"+
		"命中规则: %s\n"+
		"方法: %s\n"+
		"Host: %s\n"+
		"Path: %s\n"+
		"User-Agent: %s\n"+
		"Body(截断预览):\n%s",
		it.Token, received.Format(time.RFC3339), it.Peer, rule,
		it.Method, it.Host, it.Path, it.UserAgent, truncateFindingBody(it.Body))
	return m.pg.AddFinding(it.TaskID, 0, "其他", "OAST 带外回调命中", "low",
		summary, evidence, "oast", nil)
}

// truncateFindingBody 控制草稿 evidence 里正文预览的长度（完整正文在
// oast_interactions，可用 token 反查）。
func truncateFindingBody(s string) string {
	const max = 2048
	if len(s) <= max {
		return s
	}
	return s[:max] + "\n…(截断，完整正文见 oast_interactions)"
}
