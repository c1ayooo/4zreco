package agent

import (
	"context"
	"encoding/json"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
	zdtools "github.com/c1ayooo/4zdroid/agenttools"
)

// 4zdroid 原生工具（Android 设备实验室）：依赖 github.com/c1ayooo/4zdroid，
// 构建期自动并入（独立仓库，go.mod 版本钉死；本地开发用 go.work 直用源码）。
//
// 工具语义与元数据全部来自 4zdroid 的 agenttools.Specs()——本文件只做
// CoreTool 适配（命名前缀、参数快照、错误形态），与 cmd/4zdroid-mcp
// （MCP stdio 入口）共用同一份定义，新增/修改工具不会在两侧漂移。
// 三个工具都是只读：环境体检、APK 静态解析、设备清单；抓包/Hook/界面
// 自动化等会改设备状态的能力进 4zdroid 后再以 writeTool 形态接入。
// 注册点：WorkerTools()（执行者分析 APK/选设备）+ BuiltinToolSeeds 的
// pentest 行（工具页可见、可按 agent 绑定）。

// zdroidToolName 把 agenttools 的传输无关工具名映射为本模块的原生工具名。
func zdroidToolName(name string) string { return "zdroid_" + name }

// zdroidArgsFromInput 把模型入参折成 agenttools.Run 需要的 map 形态。
// path 做 TrimSpace，与历史行为一致；其余键原样透传。
func zdroidArgsFromInput(in json.RawMessage) map[string]any {
	args := map[string]any{}
	if len(in) > 0 {
		_ = json.Unmarshal(in, &args)
	}
	if p, ok := args["path"].(string); ok {
		args["path"] = strings.TrimSpace(p)
	}
	return args
}

// zdroidTool 按 agenttools 的 Spec 生成一个只读 CoreTool。
// Specs() 固定包含三个工具；缺项返回可操作错误而不是让注册面崩溃。
func (t *ToolSet) zdroidTool(name string) actool.CoreTool {
	full := zdroidToolName(name)
	for _, spec := range zdtools.Specs() {
		if spec.Name != name {
			continue
		}
		spec := spec
		return readTool(
			full,
			spec.Description,
			spec.Schema,
			func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
				text, isErr := spec.Run(ctx, zdroidArgsFromInput(in))
				if isErr {
					return actool.Errorf(text), nil
				}
				return actool.Text(text), nil
			},
		)
	}
	return readTool(
		full,
		"4zdroid 工具元数据缺失：模块版本可能不一致，请升级 github.com/c1ayooo/4zdroid",
		obj(map[string]any{}),
		func(_ context.Context, _ json.RawMessage) (actool.Result, error) {
			return actool.Errorf("4zdroid 工具 " + full + " 不存在于当前模块版本"), nil
		},
	)
}

func (t *ToolSet) zdroidEnv() actool.CoreTool     { return t.zdroidTool("env") }
func (t *ToolSet) zdroidAPKInfo() actool.CoreTool { return t.zdroidTool("apk_info") }
func (t *ToolSet) zdroidDevices() actool.CoreTool { return t.zdroidTool("devices") }
