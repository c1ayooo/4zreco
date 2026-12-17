package server

// 管理面加固配置（issue #34）。
//
// 配置放 settings 表，四项独立开关；未配置 = 与 v0.12.5 完全一致。
// 运行期由 adminGuard 每请求读取 atomic 快照，保存后 reload 即生效，不重建路由。
// 设置键刻意不加入 settingsPayload()：诊断包会原样复制它，Host 清单属于部署拓扑。

import (
	"fmt"
	"log"
	"strings"
)

const (
	adminPrefixEnabledKey = "admin.path_prefix_enabled"
	adminPrefixKey        = "admin.path_prefix"
	adminHostsEnabledKey  = "admin.host_allow_enabled"
	adminHostsKey         = "admin.host_allowlist"
)

// adminPolicy 是一次加载得到的不可变快照。零值 = 全部关闭。
type adminPolicy struct {
	HostsEnabled  bool
	Hosts         []hostRule
	RawHosts      string
	PrefixEnabled bool
	Prefix        string
	RawPrefix     string
}

// loadAdminPolicy 从数据库读取并解析配置。只有数据库错误才返回 error；
// 条目非法时按“启用但无规则”处理（失败关闭），并记录原因。
func (s *Server) loadAdminPolicy() (adminPolicy, error) {
	var p adminPolicy
	if s.m == nil || s.m.pg == nil {
		return p, nil
	}
	pg := s.m.pg
	enabledRaw, _, err := pg.GetSetting(adminHostsEnabledKey)
	if err != nil {
		return p, fmt.Errorf("读取 %s: %w", adminHostsEnabledKey, err)
	}
	listRaw, _, err := pg.GetSetting(adminHostsKey)
	if err != nil {
		return p, fmt.Errorf("读取 %s: %w", adminHostsKey, err)
	}
	p.HostsEnabled = enabledRaw == "1" || strings.EqualFold(enabledRaw, "true")
	p.RawHosts = strings.TrimSpace(listRaw)

	prefixEnabledRaw, _, err := pg.GetSetting(adminPrefixEnabledKey)
	if err != nil {
		return p, fmt.Errorf("读取 %s: %w", adminPrefixEnabledKey, err)
	}
	prefixRaw, _, err := pg.GetSetting(adminPrefixKey)
	if err != nil {
		return p, fmt.Errorf("读取 %s: %w", adminPrefixKey, err)
	}
	p.PrefixEnabled = prefixEnabledRaw == "1" || strings.EqualFold(prefixEnabledRaw, "true")
	p.RawPrefix = strings.TrimSpace(prefixRaw)
	if p.RawPrefix != "" {
		if validated, validateErr := validateAdminPrefix(p.RawPrefix); validateErr != nil {
			// 启用但非法：失败关闭（除回环健康探活外全部 404），日志点名。
			log.Printf("[admin] 路径前缀配置非法（将拒绝全部路径）：%v", validateErr)
			p.Prefix = ""
		} else {
			p.Prefix = validated
		}
	}
	rules, parseErr := parseHostAllowlist(p.RawHosts)
	if parseErr != nil {
		log.Printf("[admin] Host 白名单配置非法（将拒绝全部 Host）：%v", parseErr)
		p.Hosts = nil
		return p, nil
	}
	p.Hosts = rules
	return p, nil
}

// reloadAdminGuard 重建快照。读取失败保留旧快照（服务已在运行，不能因为一次
// 数据库抖动把已启用的 Host 校验静默关掉）。
func (s *Server) reloadAdminGuard() {
	p, err := s.loadAdminPolicy()
	if err != nil {
		log.Printf("[admin] 重新加载加固配置失败，保留旧快照：%v", err)
		return
	}
	s.adminCfg.Store(p)
}

// currentAdminPolicy 返回当前快照；测试用 &Server{} 或从未加载时按全关处理。
func (s *Server) currentAdminPolicy() adminPolicy {
	if v, ok := s.adminCfg.Load().(adminPolicy); ok {
		return v
	}
	return adminPolicy{}
}

// webuiPrefixFor 给 webuiHandler 的每请求前缀读取器（issue #34）。
func (s *Server) webuiPrefixFor() string {
	p := s.currentAdminPolicy()
	if p.PrefixEnabled {
		return p.Prefix
	}
	return ""
}
