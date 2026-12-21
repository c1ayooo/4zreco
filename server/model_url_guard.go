package server

// 模型端点守卫（审查 B3）。移植自上游 ARTEX 的 modelURLGuard（AGPL-3.0 同许可，
// 来源：上游快照 server/server_mgmt.go 的 modelURLGuard/validateModelURL/blockDial
// 与 internal/managementnet 包；4zreco 的 intercept 包没有上游的
// NormalizeTarget/IsNonPublicAddr/ValidateExemptionHost，地址分类在本文件内按上游
// 口径实现并注明）。
//
// 覆盖面：/api/llm/models 与 /api/llm/check 的请求路径（decodeModelsReq）、
// fetchProviderModels 的拨号点、profile 保存的 base_url/proxy 写入点。只许
// http/https、IP 字面量过黑名单、域名解析后每个解析地址都过黑名单（回环/私网/
// 链路本地/云元数据）；本机 Ollama/vLLM 等自托管端点经环境变量
// ZRECO_LLM_PRIVATE_ENDPOINTS（envcompat.Get("LLM_PRIVATE_ENDPOINTS")，逗号分隔
// 的 host:port，没设时回读旧前缀）显式白名单。错误信息只描述拒绝类别，不包含
// 解析出的 IP。

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"

	"github.com/c1ayooo/4zreco/envcompat"
)

// modelURLRefusalError 是守卫的拒绝错误：消息只含角色与类别，绝不含解析出的 IP。
type modelURLRefusalError struct {
	msg string
}

func (e *modelURLRefusalError) Error() string { return e.msg }

// normalizeModelHost 归一端点主机名：IP 字面量返回归一化地址串（去 zone/去映射）；
// 域名小写、去尾点，只接受合法 hostname 字符（字母/数字/连字符/点），拒绝空串与
// 注入形状（空段、连字符开头/结尾）。
func normalizeModelHost(host string) (isIP bool, norm string, ok bool) {
	host = strings.TrimSpace(host)
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return false, "", false
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return true, addr.Unmap().WithZone("").String(), true
	}
	h := strings.ToLower(host)
	if len(h) > 253 {
		return false, "", false
	}
	for _, r := range h {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.' {
			continue
		}
		return false, "", false
	}
	if strings.Contains(h, "..") || strings.HasPrefix(h, "-") || strings.HasSuffix(h, "-") {
		return false, "", false
	}
	return false, h, true
}

// modelURLEffectivePort 返回 URL 的有效端口：显式端口（1-65535）或 scheme 默认
// （http=80、https=443）。
func modelURLEffectivePort(u *url.URL) (int, bool) {
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return 0, false
		}
		return n, true
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		return 80, true
	case "https":
		return 443, true
	default:
		return 0, false
	}
}

// parseModelPrivateEndpoints 解析白名单环境变量：逗号分隔的精确 host:port（例如
// "127.0.0.1:11434,host.docker.internal:11434"）。非法条目静默跳过；未设置或为空
// = 严格公网策略。
func parseModelPrivateEndpoints(raw string) map[string]bool {
	out := map[string]bool{}
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		host, portStr, err := net.SplitHostPort(entry)
		if err != nil {
			continue
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			continue
		}
		_, normHost, ok := normalizeModelHost(host)
		if !ok {
			continue
		}
		out[net.JoinHostPort(normHost, strconv.Itoa(port))] = true
	}
	return out
}

// modelMetadataAddrs 是链路本地段之外的实例元数据地址（上游集合与 4zreco 自己的
// neverEgressCIDRs（agent/tools_http.go）取并集：AWS IMDS v6、阿里云 v4/v6、
// Azure IMDS）。
var modelMetadataAddrs = []netip.Addr{
	netip.MustParseAddr("fd00:ec2::254"),   // AWS IMDS over IPv6
	netip.MustParseAddr("100.100.100.200"), // Alibaba Cloud IMDS
	netip.MustParseAddr("fd20:ce::254"),    // Alibaba Cloud IMDS v6
	netip.MustParseAddr("168.63.129.16"),   // Azure IMDS
}

// 共享段（私网上真实在用，白名单端点可能落在其中）与保留段（绝不是模型端点）。
var (
	modelSharedPrefixes = []netip.Prefix{
		netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT（RFC 6598）
		netip.MustParsePrefix("198.18.0.0/15"), // benchmarking（RFC 2544）
	}
	modelReservedPrefixes = []netip.Prefix{
		netip.MustParsePrefix("192.0.0.0/24"), // IETF protocol assignments（RFC 6890）
		netip.MustParsePrefix("240.0.0.0/4"),  // 保留段与受限广播地址
	}
	// 内嵌 IPv4 的 IPv6 段：DNS64 解析器会对每个 IPv4-only 域名回答 NAT64 地址，
	// 所以不整段封禁，而是解出内嵌地址按 IPv4 判（上游同口径）。
	modelNAT64Prefix = netip.MustParsePrefix("64:ff9b::/96") // 低 32 位即 IPv4 地址
	model6to4Prefix  = netip.MustParsePrefix("2002::/16")    // 第 16-47 位即 IPv4 地址
)

// modelEmbeddedIPv4 解出 NAT64/6to4 地址内嵌的 IPv4 地址。
func modelEmbeddedIPv4(addr netip.Addr) (netip.Addr, bool) {
	b := addr.As16()
	switch {
	case modelNAT64Prefix.Contains(addr):
		return netip.AddrFrom4([4]byte(b[12:16])), true
	case model6to4Prefix.Contains(addr):
		return netip.AddrFrom4([4]byte(b[2:6])), true
	}
	return netip.Addr{}, false
}

func modelPrefixesContain(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// modelAddrNeverAllowed 永不放行类：白名单也打不开——链路本地（含云元数据段
// 169.254.169.254、fe80::/10）、未指定、组播、"this network"（0.0.0.0/8，部分
// 协议栈会连到本机）与段外的实例元数据地址。
func modelAddrNeverAllowed(addr netip.Addr) bool {
	if addr.IsUnspecified() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() {
		return true
	}
	if addr.Is4() && addr.As4()[0] == 0 {
		return true
	}
	for _, m := range modelMetadataAddrs {
		if addr == m {
			return true
		}
	}
	return false
}

// isBlockedModelAddr 判定地址能否作为模型端点（fail-closed）。黑名单：回环、
// RFC1918/ULA 私网、链路本地、未指定、组播、保留段、共享段、实例元数据，以及
// NAT64/6to4 内嵌的 IPv4 形态。allowPrivate 只放宽回环/私网/共享段——白名单
// 命中的 self-hosted 端点（本机 Ollama/vLLM）；链路本地与元数据等永不放行。
func isBlockedModelAddr(addr netip.Addr, allowPrivate bool) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap().WithZone("")
	if v4, ok := modelEmbeddedIPv4(addr); ok {
		addr = v4
	}
	loopback := addr.IsLoopback()
	private := addr.IsPrivate()
	shared := modelPrefixesContain(modelSharedPrefixes, addr)
	forbidden := modelAddrNeverAllowed(addr)
	if !loopback && !private && !shared && !forbidden && !modelPrefixesContain(modelReservedPrefixes, addr) {
		return false // 公网地址
	}
	if allowPrivate {
		if loopback {
			return false
		}
		if (private || shared) && !forbidden {
			return false
		}
	}
	return true
}

// modelURLGuard 按 base_url 的精确 host:port 持有白名单。白名单每次构造时从
// 环境读取（不缓存进包级变量）：配置即时生效，测试也能用 t.Setenv 注入。
type modelURLGuard struct {
	privateEndpoints map[string]bool
}

func newModelURLGuard() *modelURLGuard {
	return &modelURLGuard{
		privateEndpoints: parseModelPrivateEndpoints(envcompat.Get("LLM_PRIVATE_ENDPOINTS")),
	}
}

// allowsEndpoint 报告白名单是否命中该 base_url 的精确 host:port。
func (g *modelURLGuard) allowsEndpoint(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" || u.Opaque != "" {
		return false
	}
	port, ok := modelURLEffectivePort(u)
	if !ok {
		return false
	}
	_, normHost, ok := normalizeModelHost(u.Hostname())
	if !ok {
		return false
	}
	return g.privateEndpoints[net.JoinHostPort(normHost, strconv.Itoa(port))]
}

// validateModelURL 校验一个即将被服务端发起请求的模型端点/代理 URL：只许
// http/https；主机名必须是合法 host；IP 字面量与「域名解析出的每个地址」都要
// 过公网黑名单；白名单（精确 host:port）命中时放宽到回环/私网。返回解析后的
// *url.URL 与 nil 错误；拒绝时错误信息不含解析出的 IP。
func (g *modelURLGuard) validateModelURL(ctx context.Context, rawURL, role string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Opaque != "" {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("无效的%s URL", role)}
	}
	if scheme := strings.ToLower(u.Scheme); scheme != "http" && scheme != "https" {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("%s URL 必须使用 http 或 https", role)}
	}
	port, ok := modelURLEffectivePort(u)
	if !ok || u.Hostname() == "" {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("无效的%s URL", role)}
	}
	isIP, normHost, ok := normalizeModelHost(u.Hostname())
	if !ok {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("无效的%s URL host", role)}
	}
	allowPrivate := g.privateEndpoints[net.JoinHostPort(normHost, strconv.Itoa(port))]
	// 明确点名回环主机名（localhost / *.localhost）：不在白名单里一律拒绝，
	// 不给它走解析的机会。
	if !isIP && !allowPrivate && (normHost == "localhost" || strings.HasSuffix(normHost, ".localhost")) {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("%s URL host 不被允许（模型端点只许公网地址；本机/内网自托管端点请配置 ZRECO_LLM_PRIVATE_ENDPOINTS 白名单）", role)}
	}
	if isIP {
		addr, perr := netip.ParseAddr(normHost)
		if perr != nil || isBlockedModelAddr(addr, allowPrivate) {
			return nil, &modelURLRefusalError{msg: fmt.Sprintf("%s URL host 不被允许（模型端点只许公网地址；本机/内网自托管端点请配置 ZRECO_LLM_PRIVATE_ENDPOINTS 白名单）", role)}
		}
		return u, nil
	}
	addrs, lerr := net.DefaultResolver.LookupNetIP(ctx, "ip", normHost)
	if lerr != nil || len(addrs) == 0 {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("无法解析%s host", role)}
	}
	for _, addr := range addrs {
		if isBlockedModelAddr(addr, allowPrivate) {
			return nil, &modelURLRefusalError{msg: fmt.Sprintf("%s URL host 不被允许（模型端点只许公网地址；本机/内网自托管端点请配置 ZRECO_LLM_PRIVATE_ENDPOINTS 白名单）", role)}
		}
	}
	return u, nil
}

// validateModelProxyURL 校验模型请求的代理地址。http/https 代理是服务端直接拨号
// 的地址（真实的 SSRF 面），过与端点同一套黑名单；socks5/socks5h 是 profile
// 文档化的既有支持格式、常见部署就在本机/内网（本机 Clash 等），本闸不覆盖——
// 作为残余面如实披露。返回 (nil, nil) 表示无需校验。
func validateModelProxyURL(ctx context.Context, raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, &modelURLRefusalError{msg: "无效的代理 URL"}
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		g := newModelURLGuard()
		if _, verr := g.validateModelURL(ctx, raw, "代理"); verr != nil {
			return nil, verr
		}
		return u, nil
	case "socks5", "socks5h":
		return nil, nil // 既有支持的代理格式，不在本闸口径内
	default:
		return nil, &modelURLRefusalError{msg: "代理 URL 必须使用 http、https 或 socks5"}
	}
}

// modelDialControl 返回装进 net.Dialer.Control 的地址闸（参照上游 blockDial）：
// 每次真实连接（直连目标或连代理）都在拨号点按黑名单复判，关掉「校验时解析、
// 连接时再解析」的 DNS rebinding 缝隙。allowPrivate 放宽到回环/私网/共享段
// （白名单命中的请求）；走代理的请求对代理地址按同一放宽口径（本机/内网代理是
// 既有支持形态），永不放行类两种模式都拒绝。
func modelDialControl(allowPrivate bool) func(network, address string, c syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return &modelURLRefusalError{msg: "目标地址不被允许"}
		}
		addr, perr := netip.ParseAddr(host)
		if perr != nil {
			return &modelURLRefusalError{msg: "目标地址不被允许"}
		}
		if isBlockedModelAddr(addr, allowPrivate) {
			return &modelURLRefusalError{msg: "目标地址不被允许"}
		}
		return nil
	}
}
