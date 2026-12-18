package server

// writeErrT 是用户可见错误的多语言边界（v0.4.138）：
// 按 Server.uiLocale 从 i18n 目录取文案，未命中键回退中文→键名。
// 首批覆盖高频路径（认证/任务控制/设置校验/common 409），其余 writeErr
// 保持中文逐步迁移。r 保留在签名里供未来 per-user locale 扩展。

import (
	"net/http"

	"github.com/c1ayooo/4zreco/i18n"
)

// writeErrT 按 key 从目录取当前实例语言的文案并 writeErr（默认 400）。
// args 为 i18n.T 的插值参数（偶数个 "name,value" 或顺序 {}）。
func (s *Server) writeErrT(w http.ResponseWriter, r *http.Request, key string, args ...any) {
	writeErr(w, http.StatusBadRequest, i18n.T(s.uiLocale(), key, args...))
}

// writeErrTStatus 同 writeErrT 但显式指定 HTTP 状态码（401/403/404/409/503…）。
func (s *Server) writeErrTStatus(w http.ResponseWriter, r *http.Request, code int, key string, args ...any) {
	writeErr(w, code, i18n.T(s.uiLocale(), key, args...))
}
