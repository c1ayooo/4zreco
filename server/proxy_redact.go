package server

import (
	"net/url"
	"regexp"
	"strings"
)

// credentialInURL 匹配 "://" 到 "@" 之间的 userinfo——账号和密码都在里面。
var credentialInURL = regexp.MustCompile(`://[^/@\s]*@`)

// redactProxyURL 返回可以写进日志的代理地址：抹掉 userinfo 里的账号与密码
// （http://user:pass@host:port → http://***@host:port），主机端口原样。
//
// 账号也一并抹掉：它常是服务标识，同样不该出现在日志里。地址解析不了时退回
// 正则——代理地址偶尔被包在引号或别的文案里（如 traffic.ValidateProxyURL 的
// 报错），那种情况同样不能原样进日志。没有凭据的地址原样返回。
func redactProxyURL(raw string) string {
	if !strings.Contains(raw, "@") {
		return raw
	}
	if u, err := url.Parse(raw); err == nil && u.User != nil {
		// 不用 url.User("***") 回填：序列化会把 * 编成 %2A%2A%2A。
		u.User = nil
		return strings.Replace(u.String(), "://", "://***@", 1)
	}
	return credentialInURL.ReplaceAllString(raw, "://***@")
}
