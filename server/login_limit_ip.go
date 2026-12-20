package server

import (
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/c1ayooo/4zreco/envcompat"
)

// 登录限速/MFA 计数的客户端地址（ARTEX 对照下放计划 P5，docs/ARTEX对照下放计划-2026-12-20.md）。
//
// 旧实现取 X-Forwarded-For 首段：该段由客户端控制，攻击者每个请求换一个值即可
// 绕开按 IP 锁，还能伪造管理员的来源 IP 把管理员锁在门外（部署手册建议的
// $proxy_add_x_forwarded_for 是追加语义，首段不变）。现默认完全不信 XFF，取
// TCP 对端；仅当「可信代理网段」配置覆盖了对端时，才从右往左取第一个非可信跳
// （BaaRai/ARTEX server/login_limit.go 同口径——右侧条目是最近的代理报告的，
// 左侧来自客户端本身，永不采信）。
//
// 可信网段来源：环境变量 ZRECO_LOGIN_TRUSTED_PROXIES 优先（envcompat 回读旧前缀），
// 否则读 settings 键 login_trusted_proxies；两者都是 CIDR 逗号分隔。默认为空
// = 直连形态，XFF 一律忽略；反代部署必须配置，否则限速按反代 IP 计数
// （更严格、不会放开）。
const settingLoginTrustedProxies = "login_trusted_proxies"

// parseTrustedProxies 解析 CIDR 列表；非法条目跳过（配置错误不能把限速整个弄坏）。
func parseTrustedProxies(raw string) []netip.Prefix {
	out := []netip.Prefix{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			out = append(out, p.Masked())
		}
	}
	return out
}

func trustedPeer(addr netip.Addr, trusted []netip.Prefix) bool {
	if !addr.IsValid() {
		return false
	}
	a := addr.Unmap()
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// loginTrustedProxies 返回当前生效的可信代理网段；未配置时为 nil。
func (s *Server) loginTrustedProxies() []netip.Prefix {
	if v := strings.TrimSpace(envcompat.Get("LOGIN_TRUSTED_PROXIES")); v != "" {
		return parseTrustedProxies(v)
	}
	if s.m == nil || s.m.pg == nil {
		return nil
	}
	raw, _, err := s.m.pg.GetSetting(settingLoginTrustedProxies)
	if err != nil {
		return nil
	}
	return parseTrustedProxies(raw)
}

// limitClientIPAddr 是登录限速的计数地址（取代旧 clientIP 的 XFF 首段语义）。
func limitClientIPAddr(r *http.Request, trusted []netip.Prefix) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	peerAddr, perr := netip.ParseAddr(peer)
	if perr != nil || !trustedPeer(peerAddr, trusted) {
		return peer
	}
	addr := peerAddr
	for _, raw := range slices.Backward(strings.Split(r.Header.Get("X-Forwarded-For"), ",")) {
		hop, herr := netip.ParseAddr(strings.TrimSpace(raw))
		if herr != nil {
			break // 保留最后一个可信代理报告的地址
		}
		addr = hop
		if !trustedPeer(hop, trusted) {
			break
		}
	}
	return addr.Unmap().WithZone("").String()
}

// limitClientIP 是带接收者的便捷形式；无接收者的调用方（loginGuard）直接用
// limitClientIPAddr 加 s.loginTrustedProxies()。
func (s *Server) limitClientIP(r *http.Request) string {
	return limitClientIPAddr(r, s.loginTrustedProxies())
}
