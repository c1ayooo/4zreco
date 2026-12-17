package server

// adminGuard 是管理面加固的最外层外壳：Host 校验先于路径处理，随后校验并
// 剥离路径前缀。快照全关时直接透传，不 Clean、不包装 Writer，保证默认部署
// 与 v0.12.5 逐字段一致。

import (
	"log"
	"net/http"
)

func (s *Server) adminGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := s.currentAdminPolicy()
		if !p.HostsEnabled && !p.PrefixEnabled {
			next.ServeHTTP(w, r)
			return
		}
		if p.HostsEnabled && !s.adminHostAllowed(p, r) {
			w.Header().Set("Cache-Control", "no-store")
			writeErr(w, http.StatusBadRequest, "invalid host")
			return
		}
		if p.PrefixEnabled {
			// 回环来源的根健康探活是唯一豁免（安装器/Docker healthcheck/监控）。
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
				r.URL.Path == "/api/health" && isLoopbackRequest(r) {
				next.ServeHTTP(w, r)
				return
			}
			r2, w2, stop := s.prepareAdminPrefix(p, w, r)
			if stop {
				return
			}
			r, w = r2, w2
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) adminHostAllowed(p adminPolicy, r *http.Request) bool {
	// 唯一豁免：回环来源的探活。安装器、Docker healthcheck 与监控都固定探测
	// 根 /api/health，且来源是回环；不按 Host 值放行（反代回源 Host 常是
	// 127.0.0.1:8787，按值放行等于白名单失效）。
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		r.URL.Path == "/api/health" && isLoopbackRequest(r) {
		return true
	}
	host, ok := s.effectiveRequestHost(r)
	if !ok {
		log.Printf("[admin] Host 无法解析 remote=%s path=%s", remoteHost(r), r.URL.Path)
		return false
	}
	if p.allowsHost(host) {
		return true
	}
	log.Printf("[admin] Host 被拒绝 remote=%s host=%q path=%s", remoteHost(r), host, r.URL.Path)
	return false
}
