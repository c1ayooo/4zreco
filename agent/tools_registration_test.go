package agent

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// 每个领域工具都必须在 BuiltinToolSeeds（工具页可枚举、可绑定）或固定的
// PlanReviewTools 里（unseededTools 的能力型工具豁免——它们按运行配置动态装配）。
// 历史上 listener/list_worker_traces 都栽过「实现了没注册」：代码能跑，但
// 工具页/Agent 绑定里看不到，模型永远调不到。
func TestEveryDomainToolIsSeeded(t *testing.T) {
	files, _ := filepath.Glob("tools_*.go")
	re := regexp.MustCompile(`(?:writeTool|readTool|readExpTool|writeExpTool|untrustedTool|guardedTool|writeToolRaw|writeExpToolRaw)\(\s*"([a-z0-9_]+)"`)
	defined := map[string]string{}
	for _, f := range files {
		if len(f) > 9 && f[len(f)-9:] == "_test.go" {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			defined[m[1]] = f
		}
	}
	seeds := map[string]bool{}
	for _, s := range BuiltinToolSeeds() {
		seeds[s.Key] = true
	}
	// planreview 是固定只读/控制专家，工具不对外开放绑定，因此不入目录。
	for _, tl := range NewToolSet(nil, "").PlanReviewTools() {
		seeds[tl.Name()] = true
	}
	// unseededTools 豁免：能力型工具（view_image 等）由代码按运行配置决定装配、
	// 有意不进 tools 表（见 unseededTools 注释），不算「没注册」。
	for n := range unseededTools {
		seeds[n] = true
	}
	var miss []string
	for n, f := range defined {
		if !seeds[n] {
			miss = append(miss, n+" ("+f+")")
		}
	}
	if len(miss) > 0 {
		t.Fatalf("未进 BuiltinToolSeeds: %v", miss)
	}
}
