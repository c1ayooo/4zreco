package server

// 路径前缀（issue #34）：校验、匹配、剥离与构建产物哨兵替换。
//
// Next 的 basePath 在构建期内联、不能运行时改；静态导出也没有 Node 运行时。
// 因此构建期把 basePath 固定成哨兵 /__PJ_BASE__，Go 在服务期把文本资源里的
// 哨兵替换成当前前缀（关闭时替换为空串），请求期再由 adminGuard 校验并剥离
// 前缀，仍按根路径服务同一份 out/。

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path"
	"strings"
)

// webBaseSentinel 必须与 web/next.config.mjs 的 PJ_BASE_SENTINEL、以及
// web/src/lib/base-path.ts 里的字符串保持一致；CI 会断言三处一致。
const webBaseSentinel = "__PJ_BASE__"

const webBaseSentinelPath = "/" + webBaseSentinel

var adminPrefixReserved = map[string]bool{
	"api": true, "_next": true, "login": true, "setup": true,
}

// validateAdminPrefix 只接受 /[A-Za-z0-9_-]{3,64}，并拒绝会与现有路由冲突的
// 首段。前缀是“不可发现性”而不是认证边界，但仍要避免明显的自伤配置。
func validateAdminPrefix(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", errors.New("前缀不能为空")
	}
	if !strings.HasPrefix(p, "/") {
		return "", errors.New("前缀必须以 / 开头")
	}
	if strings.HasSuffix(p, "/") {
		return "", errors.New("前缀不能以 / 结尾")
	}
	if len(p) < 4 || len(p) > 65 {
		return "", errors.New("前缀长度必须为 3–64 个字符（不含前导 /）")
	}
	for _, r := range p[1:] {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return "", errors.New("前缀只允许字母、数字、_ 与 -")
	}
	first := strings.ToLower(strings.SplitN(strings.TrimPrefix(p, "/"), "/", 2)[0])
	if adminPrefixReserved[first] {
		return "", fmt.Errorf("前缀首段 %q 与现有路由冲突，请换一个", first)
	}
	return p, nil
}

func generateAdminPrefix() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "/p-" + hex.EncodeToString(buf), nil
}

// cleanAdminRequestPath 只接受已经是规范形式的路径：/a 或 /a/。
// 其它形式（//、/./、/../）一律拒绝，避免规范化差异绕过前缀匹配。
func cleanAdminRequestPath(p string) (string, bool) {
	if p == "" || !strings.HasPrefix(p, "/") || strings.ContainsRune(p, '\\') {
		return "", false
	}
	cp := path.Clean(p)
	if p != cp && p != cp+"/" {
		return "", false
	}
	return cp, true
}

func hasEncodedPathSeparator(r *http.Request) bool {
	escaped := strings.ToLower(r.URL.EscapedPath())
	return strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c")
}

// matchAdminPrefix 返回剥离前缀后的路径（以 / 开头）。
func matchAdminPrefix(p, prefix string) (string, bool) {
	if prefix == "" {
		return "", false
	}
	if p == prefix+"/" {
		return "/", true
	}
	if strings.HasPrefix(p, prefix+"/") {
		return p[len(prefix):], true
	}
	return "", false
}

// applyBasePrefix 两趟替换：先替换带前导斜杠的完整哨兵，再替换裸 token。
// 关闭前缀时还要先删掉转义形态（\\/、\/、\u002f + 哨兵）：这些前缀斜杠
// 本身属于 basePath，Next 在不设 basePath 时不会保留，留下会形成孤立反斜杠
// 或协议相对路径（//）。非空前缀由通用两趟替换得到正确形态。
func applyBasePrefix(data []byte, prefix string) []byte {
	if !bytes.Contains(data, []byte(webBaseSentinel)) {
		return data
	}
	if prefix == "" {
		for _, esc := range []string{`\\/`, `\/`, `\u002f`, `\u002F`} {
			data = bytes.ReplaceAll(data, []byte(esc+webBaseSentinel), nil)
		}
	}
	out := bytes.ReplaceAll(data, []byte(webBaseSentinelPath), []byte(prefix))
	bare := strings.TrimPrefix(prefix, "/")
	out = bytes.ReplaceAll(out, []byte(webBaseSentinel), []byte(bare))
	return out
}

// prefixLocationWriter 在前缀开启时给根相对 Location 补前缀。
// 必须透传 Flush/Unwrap/Hijack：SSE、http.ResponseController 与连接劫持都靠它们。
type prefixLocationWriter struct {
	http.ResponseWriter
	prefix string
}

func (w *prefixLocationWriter) rewriteLocation() {
	loc := w.Header().Get("Location")
	if loc == "" || !strings.HasPrefix(loc, "/") || strings.HasPrefix(loc, "//") {
		return
	}
	if loc == w.prefix || strings.HasPrefix(loc, w.prefix+"/") {
		return
	}
	w.Header().Set("Location", w.prefix+loc)
}

func (w *prefixLocationWriter) WriteHeader(code int) {
	w.rewriteLocation()
	w.ResponseWriter.WriteHeader(code)
}

func (w *prefixLocationWriter) Write(b []byte) (int, error) {
	w.rewriteLocation()
	return w.ResponseWriter.Write(b)
}

func (w *prefixLocationWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *prefixLocationWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *prefixLocationWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("当前 ResponseWriter 不支持 Hijack")
	}
	return h.Hijack()
}

// prepareAdminPrefix 执行校验/剥离。返回 stop=true 表示已经写完响应。
func (s *Server) prepareAdminPrefix(p adminPolicy, w http.ResponseWriter, r *http.Request) (r2 *http.Request, w2 http.ResponseWriter, stop bool) {
	prefix := p.Prefix
	if prefix == "" {
		adminNotFound(w)
		return nil, nil, true
	}
	if hasEncodedPathSeparator(r) {
		adminNotFound(w)
		return nil, nil, true
	}
	cp, ok := cleanAdminRequestPath(r.URL.Path)
	if !ok {
		adminNotFound(w)
		return nil, nil, true
	}
	if r.URL.Path == prefix {
		target := prefix + "/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusMovedPermanently)
		return nil, nil, true
	}
	var rest string
	if cp == prefix {
		rest = "/" // 原路径是 prefix + "/"
	} else {
		var matched bool
		rest, matched = matchAdminPrefix(cp, prefix)
		if !matched {
			adminNotFound(w)
			return nil, nil, true
		}
	}
	r2 = r.Clone(r.Context())
	r2.URL.Path = rest
	if raw := r.URL.RawPath; raw != "" {
		if strings.HasPrefix(raw, prefix+"/") {
			r2.URL.RawPath = raw[len(prefix):]
		} else {
			r2.URL.RawPath = ""
		}
	}
	return r2, &prefixLocationWriter{ResponseWriter: w, prefix: prefix}, false
}

func adminNotFound(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "404 page not found", http.StatusNotFound)
}
