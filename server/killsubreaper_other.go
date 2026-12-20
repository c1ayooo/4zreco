//go:build !linux

package server

// EnableChildSubreaper 在非 Linux 平台是 no-op（child subreaper 依赖 prctl）。
func EnableChildSubreaper() {}
