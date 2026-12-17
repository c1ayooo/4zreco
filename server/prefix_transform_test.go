package server

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

// 公开版 webui 架构（webuiHandler + withPrefix）下的哨兵替换回归：
// 文档与资产两条服务路径都要做替换，无哨兵内容原样返回。
func TestWebuiHandlerPrefix(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":        {Data: []byte(`<script src="/__PJ_BASE__/_next/app.js"></script>`)},
		"plain.html":        {Data: []byte(`<p>no sentinel</p>`)},
		"_next/app.js":      {Data: []byte(`fetch("/__PJ_BASE__/api/x")`)},
		"_next/static/x.js": {Data: []byte(`const base="/__PJ_BASE__";`)},
		"blob.bin":          {Data: []byte{0x00, 0x01, 0x02}},
	}
	h := newWebuiHandler(fsys)
	h.prefixFn = func() string { return "/p-test" }

	// 文档路径：哨兵替换为当前前缀。
	b := h.withPrefix(h.docs["index.html"])
	got := string(b)
	if strings.Contains(got, webBaseSentinel) || !strings.Contains(got, "/p-test/_next/app.js") {
		t.Fatalf("HTML 哨兵替换失败：%s", got)
	}

	// 无哨兵文档：原样返回。
	if got := string(h.withPrefix([]byte(`<p>no sentinel</p>`))); got != `<p>no sentinel</p>` {
		t.Fatalf("无哨兵文本应原样返回：%s", got)
	}

	// 资产路径：JS 里的哨兵同样替换（serveAsset 读取后走同一 withPrefix）。
	asset, err := fs.ReadFile(fsys, "_next/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(h.withPrefix(asset)); strings.Contains(got, webBaseSentinel) || !strings.Contains(got, `fetch("/p-test/api/x")`) {
		t.Fatalf("JS 哨兵替换失败：%s", got)
	}

	// 二进制内容不被误改（无哨兵时原样）。
	bin := []byte{0x00, 0x01, 0x02}
	if got := h.withPrefix(bin); string(got) != string(bin) {
		t.Fatalf("二进制内容被破坏：%v", got)
	}

	// 前缀关闭：替换为空串，资源回到根路径。
	h.prefixFn = func() string { return "" }
	if got := string(h.withPrefix([]byte(`const base="/__PJ_BASE__";`))); strings.Contains(got, webBaseSentinel) || got != `const base="";` {
		t.Fatalf("关闭前缀替换错误：%q", got)
	}
}

func TestApplyBasePrefixMissingSentinel(t *testing.T) {
	// 无哨兵时 applyBasePrefix 必须原样返回同一内容（含二进制）。
	in := []byte{0x00, 0x01, 0x02, 0xff}
	if got := applyBasePrefix(in, "/p"); string(got) != string(in) {
		t.Fatalf("无哨兵内容被改动：%v", got)
	}
}

// 关闭前缀时，转义形态里的前缀斜杠属于 basePath，必须整段删除；
// 否则会留下孤立反斜杠或协议相对路径。非空前缀仍走通用两趟替换。
func TestApplyBasePrefixEscapedForms(t *testing.T) {
	bs := `\`
	escapedU := bs + "u002f"
	sent := "__PJ_BASE__"
	cases := []struct{ name, in, want string }{
		{"double-backslash", `regexp:"^` + bs + bs + `/` + sent + `(?:\` + bs + `/(_next`, `regexp:"^(?:\` + bs + `/(_next`},
		{"single-backslash", `"` + bs + `/` + sent + `/_next"`, `"/_next"`},
		{"unicode-escape", `"` + escapedU + sent + `/_next"`, `"/_next"`},
	}
	for _, tc := range cases {
		if got := string(applyBasePrefix([]byte(tc.in), "")); got != tc.want {
			t.Fatalf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
	in := `regexp:"^` + bs + bs + `/` + sent + `(?:\` + bs + `/(_next`
	want := `regexp:"^` + bs + bs + `/p-x(?:\` + bs + `/(_next`
	if got := string(applyBasePrefix([]byte(in), "/p-x")); got != want {
		t.Fatalf("prefix: got %q want %q", got, want)
	}
}
