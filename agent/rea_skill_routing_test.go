package agent

import (
	"strings"
	"testing"
)

// rea 技能线（issue #119）的路由尾巴守门：skillRoutingGuidance 是 worker 的
// 「动手前先加载对口方法论」硬尾巴（prompt_chain.go 注册为 skill_routing 段），
// 新增 skill 必须在这里有场景引导，否则弱模型命中二进制/App 场景时不会想到
// 去加载技能——skill_index 只列名字，场景关键词才触发「点开」。
func TestSkillRoutingGuidesReaSkills(t *testing.T) {
	for _, want := range []string{
		`Skill("rea-binary-reversing")`,
		`Skill("rea-app-behavior-analysis")`,
		`Skill("rea-vuln-verification")`,
	} {
		if !strings.Contains(skillRoutingGuidance, want) {
			t.Errorf("skillRoutingGuidance 缺少路由条目 %s——命中场景时不会引导加载", want)
		}
	}
	// 场景触发线索也要在（二进制/固件、动态行为、逆向后验证）。
	for _, kw := range []string{"ELF", "固件", "Hook", "最小 PoC", "签名复算"} {
		if !strings.Contains(skillRoutingGuidance, kw) {
			t.Errorf("skillRoutingGuidance 缺少场景线索 %q", kw)
		}
	}
}

// rea 路由条目与 apk-reverse/binary-mobile-reversing 的边界：
// 移动端 Java/资源层走既有技能，原生二进制走 rea-binary-reversing——
// 尾巴里必须保留既有条目且 rea 条目标明「非 APK」，避免场景重叠后弱模型二选一。
func TestReaRoutingCoexistsWithMobileRouting(t *testing.T) {
	for _, want := range []string{
		`Skill("binary-mobile-reversing")`,
		`Skill("apk-reverse")`,
		"非 APK",
	} {
		if !strings.Contains(skillRoutingGuidance, want) {
			t.Errorf("skillRoutingGuidance 缺少 %q（rea 与移动端技能的边界被破坏）", want)
		}
	}
}
