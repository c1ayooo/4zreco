package agent

// reporterMinMaxTokens 是报告撰写会话的单轮输出下限。报告全文要作为
// update_finding_report 的 JSON 工具参数一次性输出，默认 8192 在思考型模型上
// 容易被 thinking + 正文一起撞满：SSE 在参数中途截断后 SDK 只拿到空入参 {},
// 报告 Agent 反复收到 missing required property 却写不进报告（内部版任务 #117 实测，
// v0.12.68 取长）。仅对 reporter 抬下限，不动其他 agent 的 profile 上限设置。
const reporterMinMaxTokens = 16384

func effectiveMaxTokens(agentKey string, configured int) int {
	if agentKey == "reporter" && configured > 0 && configured < reporterMinMaxTokens {
		return reporterMinMaxTokens
	}
	return configured
}
