package server

// TOTP 的 HTTP 面：登录第二阶段与管理端点（issue #34）。
//
// /api/auth/mfa/verify 在 requireAuth 的 /api/auth/* 豁免内，只认挑战 Cookie；
// /api/mfa/* 不在豁免内，自动受 requireAuth 保护，且 must-change（pcr）期间
// 被 passwordChangeAllowed 拒绝——首登必须先改密再绑定。

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const mfaCookieName = "4zreco_mfa"

// requestIsHTTPS 判定本次请求是否走 HTTPS：直连 TLS 或可信反代透传的
// X-Forwarded-Proto（语义与 securityHeaders 的 HSTS 判定一致）。
func requestIsHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) mfaCookiePath() string {
	p := s.currentAdminPolicy()
	if p.PrefixEnabled && p.Prefix != "" {
		return p.Prefix + "/api/auth/mfa"
	}
	return "/api/auth/mfa"
}

func (s *Server) setMFACookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     mfaCookieName,
		Value:    token,
		Path:     s.mfaCookiePath(),
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(mfaChallengeTTL / time.Second),
	})
}

func (s *Server) clearMFACookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     mfaCookieName,
		Value:    "",
		Path:     s.mfaCookiePath(),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

func (s *Server) mfaStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.totp.snapshot()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "第二因子状态不可用")
		return
	}
	out := map[string]any{
		"enabled":                  st.Enabled,
		"recovery_codes_remaining": st.RecoveryRemaining,
	}
	if st.BoundAt != "" {
		out["bound_at"] = st.BoundAt
	}
	writeJSON(w, http.StatusOK, out)
}

// verifyMFACredential 校验当前因子（TOTP 码或恢复码）。失败时自行写响应。
// 成功时不 recordSuccess：调用方在整项操作完成后清计数。
func (s *Server) verifyMFACredential(w http.ResponseWriter, r *http.Request, code, recoveryCode string) bool {
	code = strings.TrimSpace(code)
	recoveryCode = strings.TrimSpace(recoveryCode)
	if code == "" && recoveryCode == "" {
		writeErr(w, http.StatusBadRequest, "请输入验证码或恢复码")
		return false
	}
	var ok bool
	var err error
	if recoveryCode != "" {
		_, ok, err = s.totp.verifyRecovery(recoveryCode)
	} else {
		_, ok, err = s.totp.verifyCode(code, time.Now())
	}
	if err != nil {
		log.Printf("[mfa] 校验状态不可用: %v", err)
		writeErr(w, http.StatusServiceUnavailable, "第二因子暂时不可用")
		return false
	}
	if !ok {
		ip := s.limitClientIP(r)
		loginLimit.recordFail(ip)
		globalLocked, _ := loginLimit.globallyLocked()
		logMFAAudit("verify_failed", ip, "")
		time.Sleep(loginFailureMinDelay)
		if globalLocked {
			writeErr(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
			return false
		}
		writeErr(w, http.StatusUnauthorized, "验证码或恢复码错误")
		return false
	}
	return true
}

func (s *Server) mfaSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		Code            string `json:"code"`
		RecoveryCode    string `json:"recovery_code"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !s.reauthAdminPassword(w, r, req.CurrentPassword) {
		return
	}
	st, err := s.totp.snapshot()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "第二因子状态不可用")
		return
	}
	if st.Enabled {
		// 重新绑定必须先通过当前因子，防止被盗会话静默换绑。
		if !s.verifyMFACredential(w, r, req.Code, req.RecoveryCode) {
			return
		}
	}
	secret, err := generateTOTPSecret()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成密钥失败")
		return
	}
	if err := s.totp.setPending(secret, time.Now()); err != nil {
		log.Printf("[mfa] 保存待确认密钥失败: %v", err)
		writeErr(w, http.StatusInternalServerError, "保存绑定状态失败")
		return
	}
	uri := otpauthURI(secret)
	qr, err := qrPNGDataURL(uri)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成二维码失败")
		return
	}
	loginLimit.recordSuccess(s.limitClientIP(r))
	logMFAAudit("setup", s.limitClientIP(r), "")
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":          secret,
		"otpauth_uri":     uri,
		"qr_png_data_url": qr,
	})
}

func (s *Server) mfaEnable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		Code            string `json:"code"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !s.reauthAdminPassword(w, r, req.CurrentPassword) {
		return
	}
	codes, err := s.totp.enable(strings.TrimSpace(req.Code), time.Now())
	if err != nil {
		switch {
		case errors.Is(err, errTOTPNoPending), errors.Is(err, errTOTPPendingExpired):
			writeErr(w, http.StatusConflict, err.Error())
		case errors.Is(err, errTOTPCode):
			ip := s.limitClientIP(r)
			loginLimit.recordFail(ip)
			logMFAAudit("enable_failed", ip, "")
			time.Sleep(loginFailureMinDelay)
			// 403 而非 401（ARTEX 对照下放计划 P4）：会话有效的管理操作验证码
			// 错误，不该被前端当成会话失效登出。
			writeErr(w, http.StatusForbidden, "验证码错误")
		default:
			log.Printf("[mfa] 启用失败: %v", err)
			writeErr(w, http.StatusServiceUnavailable, "保存第二因子状态失败")
		}
		return
	}
	if err := s.rotateJWTKey(); err != nil {
		log.Printf("[mfa] 启用后轮换 JWT key 失败: %v（旧会话仍然有效，请重启服务）", err)
	}
	tok, err := signJWT(s.currentJWTKey())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token 生成失败")
		return
	}
	loginLimit.recordSuccess(s.limitClientIP(r))
	logMFAAudit("enabled", s.limitClientIP(r), "")
	s.clearMFACookie(w)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"recovery_codes": codes,
		"token":          tok,
	})
}

func (s *Server) mfaDisable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		Code            string `json:"code"`
		RecoveryCode    string `json:"recovery_code"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !s.reauthAdminPassword(w, r, req.CurrentPassword) {
		return
	}
	st, err := s.totp.snapshot()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "第二因子状态不可用")
		return
	}
	if !st.Enabled {
		writeErr(w, http.StatusConflict, "TOTP 未启用")
		return
	}
	if !s.verifyMFACredential(w, r, req.Code, req.RecoveryCode) {
		return
	}
	if err := s.totp.disable(); err != nil {
		log.Printf("[mfa] 删除状态失败: %v", err)
		writeErr(w, http.StatusInternalServerError, "关闭第二因子失败")
		return
	}
	if err := s.rotateJWTKey(); err != nil {
		log.Printf("[mfa] 关闭后轮换 JWT key 失败: %v（旧会话仍然有效，请重启服务）", err)
	}
	tok, err := signJWT(s.currentJWTKey())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token 生成失败")
		return
	}
	loginLimit.recordSuccess(s.limitClientIP(r))
	logMFAAudit("disabled", s.limitClientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "token": tok})
}

func (s *Server) mfaRegenerateRecovery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		Code            string `json:"code"`
		RecoveryCode    string `json:"recovery_code"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !s.reauthAdminPassword(w, r, req.CurrentPassword) {
		return
	}
	st, err := s.totp.snapshot()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "第二因子状态不可用")
		return
	}
	if !st.Enabled {
		writeErr(w, http.StatusConflict, "TOTP 未启用")
		return
	}
	if !s.verifyMFACredential(w, r, req.Code, req.RecoveryCode) {
		return
	}
	codes, err := s.totp.regenerateRecovery(time.Now())
	if err != nil {
		log.Printf("[mfa] 重新生成恢复码失败: %v", err)
		writeErr(w, http.StatusInternalServerError, "重新生成恢复码失败")
		return
	}
	loginLimit.recordSuccess(s.limitClientIP(r))
	logMFAAudit("recovery_regenerated", s.limitClientIP(r), "")
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "recovery_codes": codes})
}

// authMFAVerify 是登录第二阶段。只认 4zreco_mfa 挑战 Cookie，不接受
// Authorization/4zreco_token；成功后才签发正式 JWT。
func (s *Server) authMFAVerify(w http.ResponseWriter, r *http.Request) {
	ip := s.limitClientIP(r)
	if ok, wait := loginLimit.allow(ip); !ok {
		log.Printf("[auth] MFA 验证限流 ip=%s 剩余=%s", ip, wait.Truncate(time.Second))
		writeErr(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
		return
	}
	var req struct {
		Code         string `json:"code"`
		RecoveryCode string `json:"recovery_code"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	code := strings.TrimSpace(req.Code)
	recoveryCode := strings.TrimSpace(req.RecoveryCode)
	if code == "" && recoveryCode == "" {
		writeErr(w, http.StatusBadRequest, "请输入验证码或恢复码")
		return
	}
	cookie, err := r.Cookie(mfaCookieName)
	if err != nil || cookie.Value == "" {
		writeErr(w, http.StatusUnauthorized, "请重新登录")
		return
	}
	ch, ok := s.mfaChallenges.get(cookie.Value, time.Now())
	if !ok {
		s.clearMFACookie(w)
		writeErr(w, http.StatusUnauthorized, "登录验证已过期，请重新登录")
		return
	}
	if ch.ip != ip || ch.uaHash != hashMFAUA(r.UserAgent()) {
		s.mfaChallenges.delete(cookie.Value)
		s.clearMFACookie(w)
		writeErr(w, http.StatusUnauthorized, "请重新登录")
		return
	}
	st, err := s.totp.snapshot()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "第二因子状态不可用")
		return
	}
	if !st.Enabled || st.Epoch != ch.epoch {
		s.mfaChallenges.delete(cookie.Value)
		s.clearMFACookie(w)
		writeErr(w, http.StatusUnauthorized, "登录验证已失效，请重新登录")
		return
	}
	var remaining int
	if recoveryCode != "" {
		remaining, ok, err = s.totp.verifyRecovery(recoveryCode)
	} else {
		remaining, ok, err = s.totp.verifyCode(code, time.Now())
	}
	if err != nil {
		log.Printf("[mfa] 登录校验状态不可用: %v", err)
		writeErr(w, http.StatusServiceUnavailable, "第二因子暂时不可用")
		return
	}
	if !ok {
		attempts, deleted := s.mfaChallenges.fail(cookie.Value)
		loginLimit.recordFail(ip)
		globalLocked, _ := loginLimit.globallyLocked()
		logMFAAudit("verify_failed", ip, "")
		time.Sleep(loginFailureMinDelay)
		if deleted {
			s.clearMFACookie(w)
		}
		if globalLocked {
			writeErr(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
			return
		}
		msg := "验证码或恢复码错误"
		if deleted {
			msg = "验证失败次数过多，请重新登录"
		} else {
			msg = msg + "（剩余 " + strconv.Itoa(mfaChallengeMaxTries-attempts) + " 次）"
		}
		writeErr(w, http.StatusUnauthorized, msg)
		return
	}
	s.mfaChallenges.delete(cookie.Value)
	s.clearMFACookie(w)
	loginLimit.recordSuccess(ip)
	tok, err := signJWT(s.currentJWTKey())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token 生成失败")
		return
	}
	out := map[string]any{
		"token": tok,
	}
	if recoveryCode != "" {
		out["recovery_codes_remaining"] = remaining
	}
	writeJSON(w, http.StatusOK, out)
}
