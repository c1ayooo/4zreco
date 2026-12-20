package server

import (
	"net/http"
	"net/netip"
	"testing"
)

func TestParseTrustedProxiesSkipsInvalidEntries(t *testing.T) {
	got := parseTrustedProxies(" 10.0.0.0/8,  not-a-cidr ,fd00::/8,")
	if len(got) != 2 || got[0] != netip.MustParsePrefix("10.0.0.0/8") || got[1] != netip.MustParsePrefix("fd00::/8") {
		t.Fatalf("非法条目应被跳过，got %v", got)
	}
	if p := parseTrustedProxies(""); len(p) != 0 {
		t.Fatalf("空配置应得空表，got %v", p)
	}
}

func trustedLoopback() []netip.Prefix {
	return []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
}

func reqWith(peer string, xff string) *http.Request {
	r, _ := http.NewRequest(http.MethodPost, "http://panel/api/auth/login", nil)
	r.RemoteAddr = peer
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	return r
}

func TestLimitClientIPIgnoresXFFWithoutTrustedProxies(t *testing.T) {
	// 默认（未配置可信网段）：完全不信 XFF，取 TCP 对端——伪造头换桶与
	// 「伪造管理员来源 IP 锁死管理员」两条路都被堵死（计划 P5）。
	got := limitClientIPAddr(reqWith("203.0.113.9:5555", "1.2.3.4"), nil)
	if got != "203.0.113.9" {
		t.Fatalf("未配置可信网段时应取 TCP 对端，got %q", got)
	}
}

func TestLimitClientIPTakesFirstUntrustedHopFromRight(t *testing.T) {
	trusted := trustedLoopback()
	// 反代（127.0.0.1）把客户端地址追加到 XFF 右侧；左侧是客户端自填的伪造值。
	got := limitClientIPAddr(reqWith("127.0.0.1:8181", "6.6.6.6, 198.51.100.7"), trusted)
	if got != "198.51.100.7" {
		t.Fatalf("应从右往左取第一个非可信跳，got %q", got)
	}
	// 对端不在可信网段：无视 XFF。
	got = limitClientIPAddr(reqWith("192.0.2.1:9999", "198.51.100.7"), trusted)
	if got != "192.0.2.1" {
		t.Fatalf("非可信对端应取对端本身，got %q", got)
	}
}
