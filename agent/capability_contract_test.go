package agent

import (
	"strings"
	"testing"
)

// 能力契约：这些提示词硬尾巴是「找得到、打得穿、写回得去」的最后一道保险。
// 改动提示词时先跑这里，避免升级后静默退化（对齐内部版 v0.12.47 的契约测试，
// 按公开版变量与文案适配；opsec governor 三档速率断言不移植——该层未下放）。
func TestCapabilityContractPromptTails(t *testing.T) {
	worker := scannerFirstGuidance + skillRoutingGuidance + execFaceWorkerGuidance
	for _, want := range []string{
		"90 秒", "job_start", "job_status", "job_output", "扫描器优先",
		"ffuf -u", "/opt/SecLists", "nuclei -u", "sqlmap -u",
		"复验后 report_finding", "高价值路径优先手测",
		"swagger", "openapi.json", "/actuator",
		"session_login", "poc_scaffold",
	} {
		if !strings.Contains(worker, want) {
			t.Errorf("worker 能力尾巴缺少 %q", want)
		}
	}
	for _, want := range []string{
		"SQL 注入", "XSS", "SSRF", "文件上传", "命令执行", "弱口令", "已知 CVE", "业务逻辑",
		"纵深优先", "扫描无命中",
	} {
		if !strings.Contains(coverageMatrixPlannerGuidance, want) {
			t.Errorf("planner 覆盖矩阵缺少 %q", want)
		}
	}
}
