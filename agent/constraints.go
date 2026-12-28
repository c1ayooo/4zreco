package agent

import (
	"strings"

	"github.com/c1ayooo/4zreco/db"
)

// constraintBlock renders this task's operation constraints (task_constraints) as a
// high-priority block appended to the planner/worker system prompt. allow/deny are
// grouped; empty string when there are no constraints (or ts is nil). The framing
// deliberately puts these ABOVE the exploration/expansion heuristics so a declared
// boundary wins the tug-of-war against "chase another entry surface".
func constraintBlock(ts *db.ExplorationStore) string {
	if ts == nil {
		return ""
	}
	rows, err := ts.ListConstraints()
	if err != nil || len(rows) == 0 {
		return ""
	}
	var allow, deny []string
	for _, c := range rows {
		text := strings.TrimSpace(c.Text)
		if text == "" {
			continue
		}
		if c.Kind == "allow" {
			allow = append(allow, "- "+text)
		} else {
			deny = append(deny, "- "+text)
		}
	}
	if len(allow) == 0 && len(deny) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n【操作约束（最高优先级，凌驾于下方一切探索/拓面启发式；每生成一条意图、每执行一个动作前都必须先自检是否违反，违反即不得进行）】：")
	if len(allow) > 0 {
		b.WriteString("\n允许的操作：\n")
		b.WriteString(strings.Join(allow, "\n"))
	}
	if len(deny) > 0 {
		b.WriteString("\n禁止的操作：\n")
		b.WriteString(strings.Join(deny, "\n"))
	}
	b.WriteString("\n（发现约束之外的新目标/新端口/新主机，不等于获得授权：除非它落在上述允许范围内，否则记为 out-of-scope 事实并跳过，不得为其派生意图或执行动作。）")
	return b.String()
}

// ConstraintUpdateMessage 是任务约束变更后 steer 给运行中 worker 的即时纠偏消息：
// 携带最新完整约束块（或清空说明），让当前会话无需重启即可按新边界继续。
// 在 worker 的下一次非写回工具调用前作为拒绝原因送达（写回工具不被拦截）。
// （内部版 v0.12.63 取长：约束变更运行时同步，批四 A4。）
func ConstraintUpdateMessage(ts *db.ExplorationStore) string {
	block := constraintBlock(ts)
	if block == "" {
		return "【操作约束已更新（最高优先级，立即生效；覆盖此前所有约束说明）】本任务当前没有生效的操作约束（已清空或全部删除）；此前对话/提示中提到的旧约束不再生效，按任务目标与授权范围继续。"
	}
	return "【操作约束已更新（最高优先级，立即生效；覆盖此前所有约束说明）】" + block +
		"\n立即按以上最新约束自检：此后每一步都不得违反；若当前方向/下一步违反约束，停止该动作，改走合规路径或写回受阻事实结束。"
}
