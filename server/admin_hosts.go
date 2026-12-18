package server

// Host 白名单的条目解析、请求 Host 归一化与匹配（issue #34）。
//
// 只复用 tlsmgr 的归一化语义（导出的 NormalizeHost），不复用其 hostAllowed：
// 后者只有精确与 *. 两种，没有 IP/CIDR。这里补齐 IP/CIDR，并明确“不按 Host
// 值放行回环”——nginx 默认把回源 Host 写成 127.0.0.1:8787，按值放行会让白名单
// 整体失效。唯一的回环例外是“回环来源的 /api/health 探活”。

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/c1ayooo/4zreco/tlsmgr"
)

type hostRuleKind int

const (
	hostRuleExact hostRuleKind = iota
	hostRuleWildcard
	hostRuleIP
	hostRuleCIDR
)

type hostRule struct {
	raw    string
	kind   hostRuleKind
	value  string // 精确域名，或通配后缀 ".example.com"
	addr   netip.Addr
	prefix netip.Prefix
}

const (
	maxHostRules     = 64
	maxHostListBytes = 8 << 10
)

func parseHostAllowlist(raw string) ([]hostRule, error) {
	if len(raw) > maxHostListBytes {
		return nil, fmt.Errorf("Host 白名单超过 %d 字节", maxHostListBytes)
	}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	out := make([]hostRule, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(out) >= maxHostRules {
			return nil, fmt.Errorf("Host 白名单最多 %d 条", maxHostRules)
		}
		r, err := parseHostRule(line)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", line, err)
		}
		out = append(out, r)
	}
	return out, nil
}

func parseHostRule(item string) (hostRule, error) {
	if item == "*" {
		return hostRule{}, errors.New("不允许 *；要全放行请关闭开关")
	}
	if len(item) > 253 {
		return hostRule{}, errors.New("条目超过 253 字符")
	}
	for _, r := range item {
		if r > 127 {
			return hostRule{}, errors.New("只接受 ASCII 域名（中文域名请用 punycode）")
		}
	}
	if strings.Contains(item, "/") {
		p, err := netip.ParsePrefix(item)
		if err != nil {
			return hostRule{}, errors.New("CIDR 格式无效")
		}
		return hostRule{raw: item, kind: hostRuleCIDR, prefix: p.Masked()}, nil
	}
	if ip, err := netip.ParseAddr(item); err == nil {
		return hostRule{raw: item, kind: hostRuleIP, addr: ip.Unmap()}, nil
	}
	if strings.Contains(item, ":") {
		return hostRule{}, errors.New("条目不能带端口或冒号")
	}
	host := strings.ToLower(strings.TrimSuffix(item, "."))
	if strings.HasPrefix(host, "*.") {
		rest := strings.TrimSuffix(host[2:], ".")
		if err := validateDomainName(rest); err != nil {
			return hostRule{}, err
		}
		return hostRule{raw: item, kind: hostRuleWildcard, value: "." + rest}, nil
	}
	if strings.Contains(host, "*") {
		return hostRule{}, errors.New("通配符只支持 *.example.com（仅最左标签）")
	}
	if err := validateDomainName(host); err != nil {
		return hostRule{}, err
	}
	return hostRule{raw: item, kind: hostRuleExact, value: host}, nil
}

func validateDomainName(host string) error {
	if host == "" || len(host) > 253 {
		return errors.New("域名长度无效")
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if label == "" || len(label) > 63 {
			return errors.New("域名标签长度无效")
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return errors.New("域名标签不能以 - 开头或结尾")
		}
		for _, r := range label {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				continue
			}
			return errors.New("域名含有非法字符")
		}
	}
	return nil
}

// normalizeRequestHost 把请求里的 Host 归一成可比较形式（去端口、方括号、
// 大小写、尾点；IP 走 netip.Unmap）。裸 IPv6 没有方括号时语法不明确，拒绝。
func normalizeRequestHost(host string) (string, bool) {
	host = strings.TrimSpace(host)
	if host == "" {
		return "", false
	}
	if strings.Count(host, ":") > 1 && !strings.HasPrefix(host, "[") {
		return "", false
	}
	h := tlsmgr.NormalizeHost(host)
	if h == "" || strings.ContainsAny(h, "/\\ \t") {
		return "", false
	}
	if ip, err := netip.ParseAddr(h); err == nil {
		return ip.Unmap().String(), true
	}
	if err := validateDomainName(strings.TrimSuffix(h, ".")); err != nil {
		return "", false
	}
	return h, true
}

// effectiveRequestHost 取本次请求的有效 Host。
// 只有来源命中 trusted_proxies 时才采信 X-Forwarded-Host，并取最后一个非空值
// （与 Rails 一致：最右侧由最近的可信反代写入）。
func (s *Server) effectiveRequestHost(r *http.Request) (string, bool) {
	raw := ""
	if xfh := r.Header.Get("X-Forwarded-Host"); xfh != "" && s.remoteIsTrustedProxy(r) {
		for _, part := range strings.Split(xfh, ",") {
			if v := strings.TrimSpace(part); v != "" {
				raw = v
			}
		}
	}
	if raw == "" {
		raw = r.Host
	}
	return normalizeRequestHost(raw)
}

// remoteIsTrustedProxy 判断是否采信该来源写入的 X-Forwarded-Host。
// 公开版（v0.4.135）没有 trusted_proxies 设置表：只信任回环来源——同机反代
// （nginx/caddy 监听 127.0.0.1）是主流部署形态；远程直连客户端伪造 XFH 会被
// 拒绝。跨机反代需要后续把 trusted_proxies 设置移植过来再放开。
func (s *Server) remoteIsTrustedProxy(r *http.Request) bool {
	addr, err := netip.ParseAddr(remoteHost(r))
	return err == nil && addr.Unmap().IsLoopback()
}

func remoteHost(r *http.Request) string {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.TrimSpace(host)
}

func isLoopbackRequest(r *http.Request) bool {
	addr, err := netip.ParseAddr(remoteHost(r))
	return err == nil && addr.Unmap().IsLoopback()
}

func (p adminPolicy) allowsHost(host string) bool {
	for _, rule := range p.Hosts {
		if rule.matches(host) {
			return true
		}
	}
	return false
}

func (r hostRule) matches(host string) bool {
	switch r.kind {
	case hostRuleExact:
		return host == r.value
	case hostRuleWildcard:
		return len(host) > len(r.value) && strings.HasSuffix(host, r.value)
	case hostRuleIP:
		ip, err := netip.ParseAddr(host)
		return err == nil && ip.Unmap() == r.addr
	case hostRuleCIDR:
		ip, err := netip.ParseAddr(host)
		return err == nil && r.prefix.Contains(ip.Unmap())
	}
	return false
}
