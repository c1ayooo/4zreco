//go:build !embedui

package server

import (
	"net/http"
	"os"

	"github.com/c1ayooo/4zreco/envcompat"
)

// webuiHandler is the no-embed stub (default build). The frontend is NOT bundled
// into this binary — run it separately with `cd web && npm run dev` during
// development. Build the bundled single-binary with:
//
//	cd web && npm run build:static     # produces web/out
//	rm -rf server/webui/dist && cp -r web/out server/webui/dist    # (or use the build script)
//	go build -tags embedui ./cmd/4zreco
//
// Dev-only escape hatch: ZRECO_WEBUI_DIST_DIR + ZRECO_DEV=1 serves an exported
// dist directory with the same handler semantics, so E2E tests can swap builds
// without re-embedding. Both gates are required; never set them in production.
func (s *Server) webuiHandler() http.Handler {
	if dir := envcompat.Get("WEBUI_DIST_DIR"); dir != "" && envcompat.Get("DEV") == "1" {
		h := newWebuiHandler(os.DirFS(dir))
		h.localeFn = s.uiLocale
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "前端未内嵌到此二进制（开发用 next dev；发布用 -tags embedui 构建）", http.StatusNotFound)
	})
}
