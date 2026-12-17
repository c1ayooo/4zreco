//go:build !linux

package resource

// samplePlatform 在非 Linux 平台返回不可用：开发机（Windows/macOS）没有
// /proc/stat，硬编一个 0% 会被误读成「机器很闲」。前端据 Available=false
// 显示「—」。
func samplePlatform(string) usageSample { return usageSample{} }
