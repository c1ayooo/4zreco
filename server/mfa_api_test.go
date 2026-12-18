package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestMFALoginFlow(t *testing.T) {
	m, err := NewManager(tempDir(t), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()
	td := tempDir(t)
	s := New(context.Background(), m, td, td, td)
	defer s.Close()

	const ip = "198.51.100.77"
	const password = "test-pass-456"
	oldHash, hadHash, _ := m.pg.GetSetting(authPassKey)
	defer func() {
		if hadHash {
			_ = m.pg.SetSetting(authPassKey, oldHash)
		} else {
			_ = m.pg.DeleteSetting(authPassKey)
		}
		_ = os.Remove(filepath.Join(td, "mfa", "totp.json"))
		loginLimit.recordSuccess(ip)
		loginLimit.recordSuccess("198.51.100.88")
	}()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.pg.SetSetting(authPassKey, string(hash)); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(td, "mfa", "totp.json"))
	loginLimit.recordSuccess(ip)

	callWith := func(handler http.HandlerFunc, target, body, remote, challenge string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
		req.RemoteAddr = remote
		req.Host = "panel.example.com"
		req.Header.Set("User-Agent", "4zreco-test")
		if challenge != "" {
			req.AddCookie(&http.Cookie{Name: mfaCookieName, Value: challenge})
		}
		w := httptest.NewRecorder()
		handler(w, req)
		return w
	}
	call := func(handler http.HandlerFunc, target, body, remote string) *httptest.ResponseRecorder {
		return callWith(handler, target, body, remote, "")
	}

	// setup：密码换取二维码。
	w := call(s.mfaSetup, "/api/mfa/setup", fmt.Sprintf(`{"current_password":%q}`, password), ip+":1000")
	if w.Code != http.StatusOK {
		t.Fatalf("setup 应 200，得到 %d: %s", w.Code, w.Body.String())
	}
	var setup struct {
		Secret string `json:"secret"`
		URI    string `json:"otpauth_uri"`
		QR     string `json:"qr_png_data_url"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &setup); err != nil {
		t.Fatal(err)
	}
	if setup.Secret == "" || !strings.HasPrefix(setup.QR, "data:image/png;base64,") {
		t.Fatalf("setup 响应不完整：%+v", setup)
	}

	// enable：用当前码确认绑定，拿到恢复码。
	code, err := totpCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	w = call(s.mfaEnable, "/api/mfa/enable", fmt.Sprintf(`{"current_password":%q,"code":%q}`, password, code), ip+":1000")
	if w.Code != http.StatusOK {
		t.Fatalf("enable 应 200，得到 %d: %s", w.Code, w.Body.String())
	}
	var enabled struct {
		OK    bool     `json:"ok"`
		Codes []string `json:"recovery_codes"`
		Token string   `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &enabled); err != nil {
		t.Fatal(err)
	}
	if !enabled.OK || len(enabled.Codes) != totpRecoveryCount || enabled.Token == "" {
		t.Fatalf("enable 响应不完整：codes=%d token=%v", len(enabled.Codes), enabled.Token != "")
	}

	// 状态：已启用、恢复码 10 个。
	w = call(s.mfaStatus, "/api/mfa/status", "", ip+":1000")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"enabled":true`) {
		t.Fatalf("status 异常：%d %s", w.Code, w.Body.String())
	}

	// 密码正确但 TOTP 开启：只返回挑战，不签发 token/cookie。
	loginBody := fmt.Sprintf(`{"username":"4ZRECO","password":%q}`, password)
	w = call(s.authLogin, "/api/auth/login", loginBody, ip+":1000")
	if w.Code != http.StatusOK {
		t.Fatalf("登录第一阶段应 200，得到 %d: %s", w.Code, w.Body.String())
	}
	var loginResp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &loginResp)
	if loginResp["mfa_required"] != true {
		t.Fatalf("应要求第二因子：%v", loginResp)
	}
	if _, ok := loginResp["token"]; ok {
		t.Fatal("第一阶段不得返回 token")
	}
	var challenge string
	for _, c := range w.Result().Cookies() {
		// 公开版登录不签发 4zreco_token Cookie（token 走 JSON body）；
		// 这里只关心第二因子挑战 Cookie。
		if c.Name == mfaCookieName {
			challenge = c.Value
		}
	}
	if challenge == "" {
		t.Fatal("缺少 4zreco_mfa 挑战 Cookie")
	}

	// 错误码：401 且不消耗挑战。
	w = callWith(s.authMFAVerify, "/api/auth/mfa/verify", `{"code":"12"}`, ip+":1000", challenge)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("错误验证码应 401，得到 %d: %s", w.Code, w.Body.String())
	}

	// 正确码：用下一步的码（enable 已占用当前步）。
	nextCode, _ := totpCode(setup.Secret, time.Now().Add(30*time.Second))
	w = callWith(s.authMFAVerify, "/api/auth/mfa/verify", fmt.Sprintf(`{"code":%q}`, nextCode), ip+":1000", challenge)
	if w.Code != http.StatusOK {
		t.Fatalf("正确验证码应 200，得到 %d: %s", w.Code, w.Body.String())
	}
	var verified map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &verified)
	if verified["token"] == "" || verified["token"] == nil {
		t.Fatalf("第二阶段应返回 token：%v", verified)
	}

	// 同一码重放：新挑战 + 同一码必须 401。
	w = call(s.authLogin, "/api/auth/login", loginBody, ip+":1000")
	var replayChallenge string
	for _, c := range w.Result().Cookies() {
		if c.Name == mfaCookieName {
			replayChallenge = c.Value
		}
	}
	if replayChallenge == "" {
		t.Fatal("重放用例缺少挑战")
	}
	w = callWith(s.authMFAVerify, "/api/auth/mfa/verify", fmt.Sprintf(`{"code":%q}`, nextCode), ip+":1000", replayChallenge)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("同码重放应 401，得到 %d", w.Code)
	}

	// 挑战 5 次失败后删除，要求重新登录（换 IP，避免与上面计数混在一起）。
	const ip2 = "198.51.100.88"
	loginLimit.recordSuccess(ip2)
	w = call(s.authLogin, "/api/auth/login", loginBody, ip2+":1000")
	if w.Code != http.StatusOK {
		t.Fatalf("第二 IP 登录失败：%d", w.Code)
	}
	var lockChallenge string
	for _, c := range w.Result().Cookies() {
		if c.Name == mfaCookieName {
			lockChallenge = c.Value
		}
	}
	if lockChallenge == "" {
		t.Fatal("第二 IP 缺少挑战 Cookie")
	}
	for i := 0; i < 4; i++ {
		w = callWith(s.authMFAVerify, "/api/auth/mfa/verify", `{"code":"12"}`, ip2+":1000", lockChallenge)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("第 %d 次错误码应 401，得到 %d", i+1, w.Code)
		}
	}
	w = callWith(s.authMFAVerify, "/api/auth/mfa/verify", `{"code":"12"}`, ip2+":1000", lockChallenge)
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "重新登录") {
		t.Fatalf("第 5 次失败应删除挑战，得到 %d: %s", w.Code, w.Body.String())
	}

	// 禁用：密码 + 未使用恢复码。恢复码单次消费。
	w = call(s.mfaDisable, "/api/mfa/disable",
		fmt.Sprintf(`{"current_password":%q,"recovery_code":%q}`, password, enabled.Codes[0]), ip+":1000")
	if w.Code != http.StatusOK {
		t.Fatalf("disable 应 200，得到 %d: %s", w.Code, w.Body.String())
	}
	// 关闭后仅密码即可登录。
	loginLimit.recordSuccess(ip)
	w = call(s.authLogin, "/api/auth/login", loginBody, ip+":1000")
	if w.Code != http.StatusOK {
		t.Fatalf("关闭后登录应 200，得到 %d: %s", w.Code, w.Body.String())
	}
	var plain map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &plain)
	if plain["token"] == nil || plain["mfa_required"] == true {
		t.Fatalf("关闭后应直接签发 token：%v", plain)
	}

	// 状态文件损坏 + 启用：登录必须 503（fail closed），不能静默放行。
	mfaDir := filepath.Join(td, "mfa")
	if err := os.MkdirAll(mfaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mfaDir, "totp.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	loginLimit.recordSuccess(ip)
	w = call(s.authLogin, "/api/auth/login", loginBody, ip+":1000")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("状态损坏时登录必须 503，得到 %d: %s", w.Code, w.Body.String())
	}
}
