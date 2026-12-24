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
// 工具语义全部在 4zdroid 的 agenttools 包——本文件只做 CoreTool 适配，
// 与 cmd/4zdroid-mcp（MCP stdio 入口）共用同一份实现，行为一致。
// 三个工具都是只读：环境体检、APK 静态解析、设备清单；抓包/Hook/界面
// 自动化等会改设备状态的能力进 4zdroid 后再以 writeTool 形态接入。
// 注册点：WorkerTools()（执行者分析 APK/选设备）+ BuiltinToolSeeds 的
// pentest 行（工具页可见、可按 agent 绑定）。

func (t *ToolSet) zdroidEnv() actool.CoreTool {
	return readTool(
		"zdroid_env",
		"体检本机移动端工具链（4zdroid）：adb/java/frida/apktool/jadx/apkanalyzer/apksigner/dexdump "+
			"是否在 PATH、adb devices 输出、模块版本。只读，无需设备。规划 Android 相关任务前先调它，"+
			"环境缺工具时如实记录 blocked，不要虚构设备能力。",
		obj(map[string]any{}),
		func(ctx context.Context, _ json.RawMessage) (actool.Result, error) {
			text, isErr := zdtools.EnvText(ctx, map[string]any{})
			if isErr {
				return actool.Errorf(text), nil
			}
			return actool.Text(text), nil
		},
	)
}

func (t *ToolSet) zdroidAPKInfo() actool.CoreTool {
	return readTool(
		"zdroid_apk_info",
		"解析 APK 静态身份（4zdroid）：包名/版本名/版本号/minSdk/targetSdk/权限数/导出组件计数/"+
			"application 类。只需本机文件路径，无需设备或网络。拿到目标 APK 后先调它出画像，"+
			"再决定静态/动态方向；结果可直接写进 record_fact。",
		obj(map[string]any{
			"path": str("APK 文件的绝对路径"),
		}, "path"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Path string `json:"path"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("参数解析失败: " + err.Error()), nil
			}
			text, isErr := zdtools.APKInfoText(ctx, map[string]any{"path": strings.TrimSpace(a.Path)})
			if isErr {
				return actool.Errorf(text), nil
			}
			return actool.Text(text), nil
		},
	)
}

func (t *ToolSet) zdroidDevices() actool.CoreTool {
	return readTool(
		"zdroid_devices",
		"列出 adb 可用性与已连接设备清单（4zdroid）：真机/模拟器序列号、型号、状态。"+
			"adb 未安装或服务不可用时如实返回错误。动态任务（抓包/Hook/界面自动化）派发前先调它确认有可用设备。",
		obj(map[string]any{}),
		func(ctx context.Context, _ json.RawMessage) (actool.Result, error) {
			text, isErr := zdtools.DevicesText(ctx, map[string]any{})
			if isErr {
				return actool.Errorf(text), nil
			}
			return actool.Text(text), nil
		},
	)
}
