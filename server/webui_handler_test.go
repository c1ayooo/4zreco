package server

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func testWebuiFS() fstest.MapFS {
	doc := func(title, body string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>` + title + `</title></head><body>` + body + `</body></html>`)}
	}
	return fstest.MapFS{
		"index.html":                     doc("root", "root"),
		"404.html":                       doc("404", "not-found-page"),
		"login/index.html":               doc("login", "login"),
		"system/agents/chain/index.html": doc("chain", "chain"),
		"dashboard/index.txt":            {Data: []byte(`self.__next_f.push([1,"rsc"])`)},
		"robots.txt":                     {Data: []byte("User-agent: *\n")},
		"_next/static/chunks/a.js":       {Data: []byte("console.log(1)\n")},
		"_next/static/css/a.css":         {Data: []byte("body{margin:0}\n")},
		"_next/static/media/f.woff2":     {Data: []byte("FONT")},
	}
}

func serveReq(h http.Handler, method, target string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestClassifyWebuiPath(t *testing.T) {
	cases := []struct {
		p    string
		want webuiClass
	}{
		{"", classDoc},
		{"_4zreco_build.txt", classBuildID},
		{"_pojun_build.txt", classBuildID}, // rename-compat: 改名前的旧前端仍轮询这个路径
		{"system/agents/chain/", classDoc},
		{"system/agents/chain", classDoc},
		{"login/index.html", classDoc},
		{"404.html", classDoc},
		{"_next/static/chunks/a.js", classAsset},
		{"__next._tree.txt", classAsset},
		{"dashboard/index.txt", classAsset},
		{"robots.txt", classAsset},
		{"favicon.ico", classAsset},
		{"x/_next/static/y.js", classAsset},
	}
	for _, c := range cases {
		if got := classifyWebuiPath(c.p); got != c.want {
			t.Errorf("classifyWebuiPath(%q) = %v, want %v", c.p, got, c.want)
		}
	}
}

func TestWebuiDocuments(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())
	buildRe := regexp.MustCompile(`<meta name="app-build" content="([0-9a-f]{16})">`)

	for _, target := range []string{"/", "/login/", "/login", "/system/agents/chain", "/system/agents/chain/", "/login/index.html"} {
		w := serveReq(h, http.MethodGet, target, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", target, w.Code)
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("GET %s Cache-Control = %q, want no-cache", target, cc)
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("GET %s Content-Type = %q", target, ct)
		}
		m := buildRe.FindStringSubmatch(w.Body.String())
		if m == nil {
			t.Fatalf("GET %s body missing app-build meta: %q", target, w.Body.String())
		}
		if m[1] != h.build {
			t.Errorf("GET %s meta build %q != handler build %q", target, m[1], h.build)
		}
		if n := strings.Count(w.Body.String(), `name="app-build"`); n != 1 {
			t.Errorf("GET %s injected %d times, want 1", target, n)
		}
		if !strings.Contains(w.Body.String(), "<meta charset") {
			t.Errorf("GET %s lost the original head content", target)
		}
	}
	if got := BuildWeb; got != h.build {
		t.Errorf("BuildWeb = %q, want handler identity %q", got, h.build)
	}
}

// A stale tab asks for a chunk the new build no longer ships. Before the fix this
// was 200 text/html + one year immutable; it must now be a non-cacheable 404.
func TestWebuiMissingAssetIsStrict(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())
	for _, target := range []string{
		"/_next/static/chunks/gone.js",
		"/_next/static/css/gone.css",
		"/x/_next/static/y.js",
		"/missing.png",
	} {
		w := serveReq(h, http.MethodGet, target, nil)
		if w.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", target, w.Code)
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("GET %s Cache-Control = %q, want no-store", target, cc)
		}
		if strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("GET %s must not be immutable", target)
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
			t.Errorf("GET %s Content-Type = %q, want text/plain", target, ct)
		}
		if strings.Contains(w.Body.String(), "<html") {
			t.Errorf("GET %s returned an HTML document", target)
		}
	}
}

func TestWebuiExistingAssets(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())

	w := serveReq(h, http.MethodGet, "/_next/static/chunks/a.js", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("immutable asset Cache-Control = %q", cc)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("js Content-Type = %q", ct)
	}
	if !strings.HasPrefix(w.Header().Get("ETag"), `"`) {
		t.Errorf("missing ETag: %q", w.Header().Get("ETag"))
	}
	if w.Body.String() != "console.log(1)\n" {
		t.Errorf("body = %q", w.Body.String())
	}

	// Non-_next assets are addressable but not immutable. Next content-addresses
	// everything under _next/static/ (fonts/ images/ included), so those stay
	// immutable even outside chunks/.
	for _, tc := range []struct {
		target, wantCT string
		immutable      bool
	}{
		{"/robots.txt", "text/plain", false},
		{"/dashboard/index.txt", "text/plain", false},
		{"/_next/static/media/f.woff2", "font/woff2", true},
	} {
		w := serveReq(h, http.MethodGet, tc.target, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", tc.target, w.Code)
		}
		gotImmutable := strings.Contains(w.Header().Get("Cache-Control"), "immutable")
		if gotImmutable != tc.immutable {
			t.Errorf("GET %s immutable = %v, want %v (Cache-Control %q)", tc.target, gotImmutable, tc.immutable, w.Header().Get("Cache-Control"))
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, tc.wantCT) {
			t.Errorf("GET %s Content-Type = %q, want %s", tc.target, ct, tc.wantCT)
		}
	}
}

func TestWebuiMissingDataFileIs404(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())
	w := serveReq(h, http.MethodGet, "/other/index.txt", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
	if strings.Contains(w.Header().Get("Content-Type"), "html") {
		t.Errorf("data file miss must not be HTML: %q", w.Header().Get("Content-Type"))
	}
}

func TestWebuiUnknownDocumentServes404Page(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())
	for _, target := range []string{"/no-such-route/", "/no-such-route", "/deep/link/"} {
		w := serveReq(h, http.MethodGet, target, nil)
		if w.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", target, w.Code)
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("GET %s Cache-Control = %q", target, cc)
		}
		if !strings.Contains(w.Body.String(), "not-found-page") {
			t.Errorf("GET %s did not serve 404.html: %q", target, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `name="app-build"`) {
			t.Errorf("GET %s 404 page missing build meta", target)
		}
	}
}

func TestWebuiMethodsAndHeaders(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())

	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		w := serveReq(h, m, "/", nil)
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s / = %d, want 405", m, w.Code)
		}
		if allow := w.Header().Get("Allow"); allow != "GET, HEAD" {
			t.Errorf("%s / Allow = %q", m, allow)
		}
	}

	w := serveReq(h, http.MethodGet, "/", nil)
	for _, k := range []string{"X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
		if w.Header().Get(k) == "" {
			t.Errorf("missing security header %s", k)
		}
	}
}

func TestWebuiHeadAndRange(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())

	w := serveReq(h, http.MethodHead, "/_next/static/chunks/a.js", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("HEAD status = %d", w.Code)
	}
	if w.Body.Len() != 0 {
		t.Errorf("HEAD body = %q, want empty", w.Body.String())
	}

	w = serveReq(h, http.MethodGet, "/_next/static/chunks/a.js", map[string]string{"Range": "bytes=0-3"})
	if w.Code != http.StatusPartialContent {
		t.Fatalf("Range status = %d, want 206", w.Code)
	}
	if w.Body.String() != "cons" {
		t.Errorf("Range body = %q", w.Body.String())
	}
}

func TestWebuiConditionalRequests(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())

	w := serveReq(h, http.MethodGet, "/", nil)
	docETag := w.Header().Get("ETag")
	if docETag == "" {
		t.Fatal("document has no ETag")
	}
	if w := serveReq(h, http.MethodGet, "/", map[string]string{"If-None-Match": docETag}); w.Code != http.StatusNotModified {
		t.Errorf("document If-None-Match = %d, want 304", w.Code)
	}

	w = serveReq(h, http.MethodGet, "/_next/static/chunks/a.js", nil)
	if w := serveReq(h, http.MethodGet, "/_next/static/chunks/a.js", map[string]string{"If-None-Match": w.Header().Get("ETag")}); w.Code != http.StatusNotModified {
		t.Errorf("asset If-None-Match = %d, want 304", w.Code)
	}
}

func TestWebuiBuildIDFile(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())
	w := serveReq(h, http.MethodGet, "/_4zreco_build.txt", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("Content-Type = %q", ct)
	}
	body := strings.TrimSpace(w.Body.String())
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(body) {
		t.Fatalf("build id = %q, want 16 hex chars", body)
	}
	if body != h.build {
		t.Errorf("build file %q != handler %q", body, h.build)
	}
	if strings.Contains(body, "4zreco") {
		t.Errorf("build id leaks product name: %q", body)
	}
	if w := serveReq(h, http.MethodGet, "/_4zreco_build.txt", map[string]string{"If-None-Match": w.Header().Get("ETag")}); w.Code != http.StatusNotModified {
		t.Errorf("If-None-Match = %d, want 304", w.Code)
	}
	// 旧路径必须给出同一个代次：改名前打开的标签页靠它发现自己已过期。
	if w := serveReq(h, http.MethodGet, "/_pojun_build.txt", nil); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != body { // rename-compat
		t.Errorf("legacy build file = %d %q, want 200 %q", w.Code, w.Body.String(), body)
	}
}

// 未鉴权可达的文档不得出现产品名，新旧名都算指纹（README「认证面无产品名」）。
// 服务端往页面里注入的东西都在这条断言范围内：代次 meta、语言 cookie 的下发。
func TestWebuiDocsCarryNoProductName(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())
	h.localeFn = func() string { return "en" }
	names := []string{"4zreco", "pojun"} // rename-compat: 改名前的名字同样是指纹
	for _, target := range []string{"/", "/login", "/no-such-route/"} {
		w := serveReq(h, http.MethodGet, target, nil)
		body := strings.ToLower(w.Body.String())
		for _, name := range names {
			if strings.Contains(body, name) {
				t.Errorf("GET %s 在未鉴权页面里带出产品名 %q", target, name)
			}
		}
		if sc := strings.ToLower(w.Header().Get("Set-Cookie")); strings.Contains(sc, names[0]) || strings.Contains(sc, names[1]) {
			t.Errorf("GET %s Set-Cookie 带产品名: %q", target, sc)
		}
	}
}

// The identity must describe the served bytes, not the process or the clock.
func TestWebuiBuildIDTracksContent(t *testing.T) {
	base := testWebuiFS()
	a := newWebuiHandler(base)
	b := newWebuiHandler(base)
	if a.build != b.build {
		t.Fatalf("same content produced different identities: %q vs %q", a.build, b.build)
	}

	changed := fstest.MapFS{}
	for k, v := range base {
		changed[k] = v
	}
	changed["_next/static/chunks/a.js"] = &fstest.MapFile{Data: []byte("console.log(2)\n")}
	c := newWebuiHandler(changed)
	if c.build == a.build {
		t.Fatalf("changed asset kept identity %q", a.build)
	}
}

// ZRECO_WEBUI_SHELL_FALLBACK=1 is a one-release escape hatch: it may bring back
// the app shell for unknown documents, but never for assets — that would restore
// exactly the defect being fixed.
func TestWebuiShellFallbackOnlyCoversDocuments(t *testing.T) {
	t.Setenv("ZRECO_WEBUI_SHELL_FALLBACK", "1")
	h := newWebuiHandler(testWebuiFS())
	if !h.shellFallback {
		t.Fatal("fallback flag not picked up at construction")
	}

	w := serveReq(h, http.MethodGet, "/no-such-route/", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("document fallback status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), ">root<") {
		t.Errorf("document fallback did not serve the shell: %q", w.Body.String())
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("document fallback Cache-Control = %q", cc)
	}

	w = serveReq(h, http.MethodGet, "/_next/static/chunks/gone.js", nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("asset under fallback = %d, want 404", w.Code)
	}
	if strings.Contains(w.Body.String(), "<html") {
		t.Error("asset miss fell back to HTML")
	}
}

func TestWebuiPathTraversalIsCleaned(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())
	for _, target := range []string{"/../etc/passwd", "/_next/static/../../etc/passwd", "/%2e%2e/etc/passwd"} {
		w := serveReq(h, http.MethodGet, target, nil)
		if w.Code == http.StatusOK && strings.Contains(w.Body.String(), "root:") {
			t.Fatalf("GET %s escaped the dist root", target)
		}
	}
}

// Next 15 静态导出的 RSC payload 扁名解析（issue：控制台 404 噪音）。
// 导出物是镜像目录 `__next.<hash>/<路由路径>/__PAGE__.txt`，客户端请求点号扁名。
func TestWebuiNextFlatPayloadResolved(t *testing.T) {
	h := newWebuiHandler(fstest.MapFS{
		"function/tasks/__next.!KG1haW4p/function/tasks/__PAGE__.txt": &fstest.MapFile{Data: []byte("rsc-payload")},
		"function/tasks/__next._tree.txt":                             &fstest.MapFile{Data: []byte("tree")},
	})
	w := serveReq(h, http.MethodGet,
		"/function/tasks/__next.!KG1haW4p.function.tasks.__PAGE__.txt?_rsc=abc", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("flat payload = %d, want 200", w.Code)
	}
	if got := w.Body.String(); got != "rsc-payload" {
		t.Fatalf("body = %q, want rsc-payload", got)
	}
	// 非扁名/坏 hash 不受影响
	w2 := serveReq(h, http.MethodGet, "/function/tasks/__next._tree.txt", nil)
	if w2.Code != http.StatusOK {
		t.Fatalf("regular txt = %d, want 200", w2.Code)
	}
	w3 := serveReq(h, http.MethodGet, "/function/tasks/__next..txt", nil)
	if w3.Code != http.StatusNotFound {
		t.Fatalf("malformed flat = %d, want 404", w3.Code)
	}
}

// 首装语言 → 未登录首屏（Kali 全新安装实测）：config.ui.locale 注入与 settings
// 播种都对，但 /setup、/login 的首屏没有 ui_locale cookie，永远按默认语言渲染。
// 文档响应由服务端补发该 cookie（pre-paint 生效）；已有 cookie（用户手动切换）
// 永不覆盖；资产响应永不注入。
func TestWebuiDocSetsLocaleCookie(t *testing.T) {
	h := newWebuiHandler(testWebuiFS())
	h.localeFn = func() string { return "en" }

	w := serveReq(h, http.MethodGet, "/login", nil)
	if sc := w.Header().Get("Set-Cookie"); !strings.Contains(sc, "ui_locale=en") {
		t.Fatalf("login doc Set-Cookie = %q, want ui_locale=en", sc)
	}

	r := httptest.NewRequest(http.MethodGet, "/login", nil)
	r.AddCookie(&http.Cookie{Name: "ui_locale", Value: "ja"})
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, r)
	if sc := w2.Header().Get("Set-Cookie"); strings.Contains(sc, "ui_locale") {
		t.Fatalf("existing cookie must not be overwritten, got %q", sc)
	}

	// 改名前写入的语言选择同样是用户的选择：原值迁到新名，不拿服务端默认覆盖。
	r3 := httptest.NewRequest(http.MethodGet, "/login", nil)
	r3.AddCookie(&http.Cookie{Name: "pojun_locale", Value: "ko"}) // rename-compat
	w4 := httptest.NewRecorder()
	h.ServeHTTP(w4, r3)
	if sc := w4.Header().Get("Set-Cookie"); !strings.Contains(sc, "ui_locale=ko") {
		t.Fatalf("legacy locale not carried over, Set-Cookie = %q", sc)
	}

	w3 := serveReq(h, http.MethodGet, "/_next/static/chunks/a.js", nil)
	if sc := w3.Header().Get("Set-Cookie"); sc != "" {
		t.Fatalf("asset response must not set cookie, got %q", sc)
	}
}
