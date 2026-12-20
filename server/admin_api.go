package server

// 管理面加固 API：GET / PUT /api/admin/hardening。
//
// 不复用 PUT /api/settings：边界变更要求当前密码（防被盗会话关闭 Host/前缀），
// 且避免改动 700+ 行的 putSettings 结构体。保存成功后立即重建快照。

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func (s *Server) adminHardeningGet(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "管理后台数据源(PostgreSQL)未连接")
		return
	}
	p, err := s.loadAdminPolicy()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, errDataSourceUnavailable)
		return
	}
	host, _ := s.effectiveRequestHost(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"path_prefix_enabled": p.PrefixEnabled,
		"path_prefix":         p.RawPrefix,
		"host_allow_enabled":  p.HostsEnabled,
		"host_allowlist":      p.RawHosts,
		"current_host":        host,
		"prefix_effective":    p.PrefixEnabled && p.Prefix != "",
	})
}

type adminHardeningRequest struct {
	CurrentPassword string `json:"current_password"`
	// 指针用于区分“未提交”与“显式清空”。
	PathPrefixEnabled     *bool   `json:"path_prefix_enabled"`
	PathPrefix            *string `json:"path_prefix"`
	HostAllowEnabled      *bool   `json:"host_allow_enabled"`
	HostAllowlist         *string `json:"host_allowlist"`
	ConfirmExcludeCurrent bool    `json:"confirm_exclude_current"`
}

func (s *Server) adminHardeningPut(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "管理后台数据源(PostgreSQL)未连接")
		return
	}
	var req adminHardeningRequest
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !s.reauthAdminPassword(w, r, req.CurrentPassword) {
		return
	}
	pg := s.m.pg
	cur, err := s.loadAdminPolicy()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, errDataSourceUnavailable)
		return
	}
	next := cur
	if req.PathPrefix != nil {
		next.RawPrefix = strings.TrimSpace(*req.PathPrefix)
	}
	if req.PathPrefixEnabled != nil {
		next.PrefixEnabled = *req.PathPrefixEnabled
	}
	if next.RawPrefix == "" {
		next.Prefix = ""
	} else {
		validated, validateErr := validateAdminPrefix(next.RawPrefix)
		if validateErr != nil {
			writeErr(w, http.StatusBadRequest, "路径前缀无效："+validateErr.Error())
			return
		}
		next.Prefix = validated
	}
	if next.PrefixEnabled && next.Prefix == "" {
		writeErr(w, http.StatusBadRequest, "启用路径前缀时必须提供合法前缀")
		return
	}
	if req.HostAllowlist != nil {
		next.RawHosts = strings.TrimSpace(*req.HostAllowlist)
		rules, parseErr := parseHostAllowlist(next.RawHosts)
		if parseErr != nil {
			writeErr(w, http.StatusBadRequest, "Host 白名单无效："+parseErr.Error())
			return
		}
		next.Hosts = rules
	}
	if req.HostAllowEnabled != nil {
		next.HostsEnabled = *req.HostAllowEnabled
	}
	if next.HostsEnabled {
		if len(next.Hosts) == 0 {
			writeErr(w, http.StatusBadRequest, "启用 Host 白名单时至少需要一条规则")
			return
		}
		host, ok := s.effectiveRequestHost(r)
		if !ok || !next.allowsHost(host) {
			if !req.ConfirmExcludeCurrent {
				shown := host
				if shown == "" {
					shown = "无法解析"
				}
				writeErr(w, http.StatusBadRequest,
					fmt.Sprintf("当前访问的 Host（%s）不在新列表内，保存后你将无法访问；请先加入或传 confirm_exclude_current=true", shown))
				return
			}
		}
	}
	// 四个键必须同源：任一写入失败都回滚到保存前的快照并重载，
	// 避免“接口报错但库里半套新配置、重启后才生效”的割裂状态。
	rollback := func() {
		_ = pg.SetSetting(adminPrefixEnabledKey, boolStr(cur.PrefixEnabled))
		_ = pg.SetSetting(adminPrefixKey, cur.RawPrefix)
		_ = pg.SetSetting(adminHostsEnabledKey, boolStr(cur.HostsEnabled))
		_ = pg.SetSetting(adminHostsKey, cur.RawHosts)
		s.reloadAdminGuard()
	}
	if err := pg.SetSetting(adminPrefixEnabledKey, boolStr(next.PrefixEnabled)); err != nil {
		rollback()
		writeInternalError(w, "admin.hardening.prefix_enabled", err)
		return
	}
	if err := pg.SetSetting(adminPrefixKey, next.RawPrefix); err != nil {
		rollback()
		writeInternalError(w, "admin.hardening.prefix", err)
		return
	}
	if err := pg.SetSetting(adminHostsEnabledKey, boolStr(next.HostsEnabled)); err != nil {
		rollback()
		writeInternalError(w, "admin.hardening.hosts_enabled", err)
		return
	}
	if err := pg.SetSetting(adminHostsKey, next.RawHosts); err != nil {
		rollback()
		writeInternalError(w, "admin.hardening.hosts_list", err)
		return
	}
	s.reloadAdminGuard()
	loginLimit.recordSuccess(s.limitClientIP(r))
	host, _ := s.effectiveRequestHost(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		"settings": map[string]any{
			"path_prefix_enabled": next.PrefixEnabled,
			"path_prefix":         next.RawPrefix,
			"host_allow_enabled":  next.HostsEnabled,
			"host_allowlist":      next.RawHosts,
		},
		"current_host":     host,
		"prefix_effective": next.PrefixEnabled && next.Prefix != "",
		"needs_restart":    false,
	})
}

// reauthAdminPassword 校验当前管理员密码，失败时自行写响应并返回 false。
// 成功时不 recordSuccess：调用方在整项操作成功后再清计数，避免“密码对但
// 第二因子错”被当成成功登录。
func (s *Server) reauthAdminPassword(w http.ResponseWriter, r *http.Request, password string) bool {
	if strings.TrimSpace(password) == "" {
		writeErr(w, http.StatusBadRequest, "必须输入当前管理员密码")
		return false
	}
	if s.m == nil || s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "管理后台数据源(PostgreSQL)未连接")
		return false
	}
	ip := s.limitClientIP(r)
	if ok, wait := loginLimit.allow(ip); !ok {
		log.Printf("[admin] 密码再认证限流 ip=%s 剩余=%s", ip, wait.Truncate(time.Second))
		writeErr(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
		return false
	}
	hash, ok, err := s.m.pg.GetSetting(authPassKey)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, errDataSourceUnavailable)
		return false
	}
	if !ok || hash == "" {
		writeErr(w, http.StatusForbidden, "密码未初始化，请先设置密码")
		return false
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		loginLimit.recordFail(ip)
		log.Printf("[admin] 密码再认证失败 ip=%s", ip)
		time.Sleep(loginFailureMinDelay)
		// 403 而非 401（ARTEX 对照下放计划 P4）：再认证失败不清会话，
		// 否则前端会把管理操作的密码输错当成登录过期直接登出。
		writeErr(w, http.StatusForbidden, "当前密码错误")
		return false
	}
	return true
}
