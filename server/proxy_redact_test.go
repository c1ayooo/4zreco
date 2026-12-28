package server

import "testing"

// TestRedactProxyURL 锁住「代理地址进日志前抹掉账号密码」：userinfo 整段抹掉
// （账号也不留——账号名本身常是服务标识），主机端口原样；没有凭据的不动；
// 包在别的文案里的地址走同一套抹法。
func TestRedactProxyURL(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"账号密码都抹", "http://svcnet:hunter2@10.0.0.1:8080", "http://***@10.0.0.1:8080"},
		{"只有账号", "http://svcnet@10.0.0.1:8080", "http://***@10.0.0.1:8080"},
		{"https 与 socks5 同样处理", "socks5://u:p@[::1]:1080", "socks5://***@[::1]:1080"},
		{"密码里的 @ 不截断匹配", "http://u:p%40ss@10.0.0.1:8080", "http://***@10.0.0.1:8080"},
		{"没编码的 @ 也整段抹", "http://u:p@ss@10.0.0.1:8080", "http://***@10.0.0.1:8080"},
		{"没有凭据", "http://127.0.0.1:7890", "http://127.0.0.1:7890"},
		{"空串", "", ""},
		{"包在报错文案里", `解析代理地址 "http://u:secret@10.0.0.1:8080" : 缺少协议`, `解析代理地址 "http://***@10.0.0.1:8080" : 缺少协议`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := redactProxyURL(c.in); got != c.want {
				t.Fatalf("redactProxyURL(%q)\n got %q\nwant %q", c.in, got, c.want)
			}
		})
	}
}
