package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	jwtKeyFilename = "jwt.key"
	authPassKey    = "auth.password_hash"
	jwtTTL         = 7 * 24 * time.Hour
	keyChars       = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	// 下限与 setup 页的前端校验一致——校验只放在前端等于没放，直接打 API 就能
	// 绕过。上限是 bcrypt 的硬限制：超过 72 字节 GenerateFromPassword 会返回
	// ErrPasswordTooLong，提前挡掉好过让用户收到一句含义不明的「密码加密失败」。
	minPasswordRunes = 8
	maxPasswordBytes = 72

	authCookieName = "4zreco_token"
	// legacyAuthCookieName 是改名前的 Cookie 名：改名前签发的 Cookie 在令牌到期前
	// 继续认，否则升级当天所有浏览器被登出（rename-compat）。
	legacyAuthCookieName = "pojun_token" // rename-compat
)

// loginUsers 是可登录的用户名：当前名 4ZRECO，外加两轮改名前的用户名。老用户的
// 手输习惯、旧文档与脚本里的写法继续有效（v0.4.19 改名时兼容 ARTEX 的先例）。
var loginUsers = map[string]bool{"4ZRECO": true, "POJUN": true, "ARTEX": true} // rename-compat

// errDataSourceUnavailable 是密码相关读操作失败时统一的回复。这些 handler 绝不能
// 把"读不到"当成"没有设置"：authInit 曾因此在数据库报错时放行，让未认证请求覆盖
// 掉已有的管理员密码。
const errDataSourceUnavailable = "数据源暂时不可用，请稍后重试"

// validatePassword 返回空串表示通过，否则返回可直接展示给用户的中文原因。
func validatePassword(pw string) string {
	if utf8.RuneCountInString(pw) < minPasswordRunes {
		return fmt.Sprintf("密码长度至少 %d 位", minPasswordRunes)
	}
	if len(pw) > maxPasswordBytes {
		return fmt.Sprintf("密码长度不能超过 %d 字节", maxPasswordBytes)
	}
	return ""
}

// loadOrCreateJWTKey reads the 32-byte signing key from keyDir/jwt.key. keyDir is
// the project base dir (next to the executable), NOT the browsable workspace root
// (dataDir) — the signing key must never be listable/downloadable via the file
// manager. Legacy installs kept it at dataDir/jwt.key; if present there and not yet
// at the new location, it is migrated (key preserved, so sessions stay valid) and
// the old file removed so it disappears from the workspace. On first run a random
// key is generated and persisted.
func loadOrCreateJWTKey(keyDir, dataDir string) ([]byte, error) {
	path := filepath.Join(keyDir, jwtKeyFilename)
	// one-time migration out of the old in-workspace location.
	if legacy := filepath.Join(dataDir, jwtKeyFilename); legacy != path {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			if data, rerr := os.ReadFile(legacy); rerr == nil {
				if werr := os.WriteFile(path, data, 0o600); werr == nil {
					_ = os.Remove(legacy)
					log.Printf("[auth] JWT key 已从 %s 迁移到 %s（移出可浏览工作区）", legacy, path)
				}
			}
		}
	}
	if data, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(data))) >= 32 {
		return []byte(strings.TrimSpace(string(data))), nil
	}
	buf := make([]byte, 32)
	for i := range buf {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(keyChars))))
		if err != nil {
			return nil, fmt.Errorf("generate jwt key: %w", err)
		}
		buf[i] = keyChars[n.Int64()]
	}
	if err := os.WriteFile(path, buf, 0600); err != nil {
		return nil, fmt.Errorf("write jwt key: %w", err)
	}
	log.Printf("[auth] 新 JWT key 已写入 %s", path)
	return buf, nil
}

// currentJWTKey 原子读取当前签名 key（改密码轮换后立即变化）。
func (s *Server) currentJWTKey() []byte {
	if v, ok := s.jwtKey.Load().([]byte); ok {
		return v
	}
	return nil
}

// rotateJWTKey 生成新 key 原子替换并落盘：**所有已签发 token 立即失效**。
// 改密码必须轮换——否则公网上泄露的旧 token 能一直用到 7 天自然过期，
// 「改密码踢掉攻击者」就成了一句空话。
func (s *Server) rotateJWTKey() error {
	buf := make([]byte, 32)
	for i := range buf {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(keyChars))))
		if err != nil {
			return fmt.Errorf("generate jwt key: %w", err)
		}
		buf[i] = keyChars[n.Int64()]
	}
	if err := os.WriteFile(filepath.Join(s.keyDir, jwtKeyFilename), buf, 0o600); err != nil {
		return fmt.Errorf("write jwt key: %w", err)
	}
	s.jwtKey.Store(buf)
	log.Printf("[auth] JWT key 已轮换（改密码），全部旧会话失效")
	return nil
}

// clientIP 已由 (*Server).limitClientIP 取代（ARTEX 对照下放计划 P5）：
// 默认不信 X-Forwarded-For，取 TCP 对端；仅在配置了可信代理网段
// （ZRECO_LOGIN_TRUSTED_PROXIES / settings login_trusted_proxies）时才从右
// 往左解析 XFF。见 server/login_limit_ip.go。

// loginLimiter 是登录/初始化接口的进程级防爆破闸门：
//   - 每 IP：10 分钟窗口内失败 5 次 → 锁 15 分钟；
//   - 全局：1 分钟窗口内失败 30 次 → 全局锁 5 分钟（兜 XFF 伪造与分布式低速）。
//
// 内存态即可：重启清零只影响攻击者的等待时间，不影响正确性。
// 返回 (允许, 剩余锁定时长)。
type loginLimiter struct {
	mu          sync.Mutex
	fails       map[string][]time.Time // ip → 失败时间序列（滑动窗口）
	lockedUntil map[string]time.Time   // ip → 锁定截止
	globalFails []time.Time
	globalUntil time.Time
}

var loginLimit = &loginLimiter{fails: map[string][]time.Time{}, lockedUntil: map[string]time.Time{}}

const (
	loginMaxFailsPerIP   = 5
	loginFailWindow      = 10 * time.Minute
	loginLockoutPerIP    = 15 * time.Minute
	loginGlobalMaxFails  = 30
	loginGlobalWindow    = time.Minute
	loginGlobalLockout   = 5 * time.Minute
	loginFailureMinDelay = 300 * time.Millisecond // 失败响应的人为下限，抹平时序差
)

// perIPLocked 只查 per-IP 锁（不含全局）——authLogin 的「全局锁下正确密码仍尝试
// 一次」路径需要区分这两种锁。
func (l *loginLimiter) perIPLocked(ip string) (bool, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if until, ok := l.lockedUntil[ip]; ok && now.Before(until) {
		return true, until.Sub(now)
	}
	return false, 0
}

func (l *loginLimiter) allow(ip string) (bool, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if until, ok := l.lockedUntil[ip]; ok && now.Before(until) {
		return false, until.Sub(now)
	}
	if now.Before(l.globalUntil) {
		return false, l.globalUntil.Sub(now)
	}
	// 惰性清理过期窗口，防 map 随扫描流量无限增长。
	for k, until := range l.lockedUntil {
		if now.After(until) && len(l.fails[k]) == 0 {
			delete(l.lockedUntil, k)
		}
	}
	return true, 0
}

func (l *loginLimiter) recordFail(ip string) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	// per-IP 滑动窗口。
	f := append(l.fails[ip], now)
	cut := now.Add(-loginFailWindow)
	i := 0
	for i < len(f) && f[i].Before(cut) {
		i++
	}
	f = f[i:]
	l.fails[ip] = f
	if len(f) >= loginMaxFailsPerIP {
		l.lockedUntil[ip] = now.Add(loginLockoutPerIP)
		l.fails[ip] = nil
	}
	// 全局滑动窗口。
	l.globalFails = append(l.globalFails, now)
	gcut := now.Add(-loginGlobalWindow)
	j := 0
	for j < len(l.globalFails) && l.globalFails[j].Before(gcut) {
		j++
	}
	l.globalFails = l.globalFails[j:]
	if len(l.globalFails) >= loginGlobalMaxFails {
		l.globalUntil = now.Add(loginGlobalLockout)
		l.globalFails = nil
	}
}

func (l *loginLimiter) recordSuccess(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, ip)
	delete(l.lockedUntil, ip)
	// v0.4.96（内部版 v0.9.56）：登录成功同时清全局计数——正确密码证明身份，
	// 撞库造成的全局锁不应继续挡住已证明的管理员。
	l.globalFails = nil
	l.globalUntil = time.Time{}
}

// globallyLocked 报告全局锁是否存活及剩余时长（authLogin 的「全局锁下正确密码
// 仍尝试一次」路径用）。
func (l *loginLimiter) globallyLocked() (bool, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Before(l.globalUntil) {
		return true, l.globalUntil.Sub(now)
	}
	return false, 0
}

// loginGuard 统一包住 login/init 的防爆破语义：超限直接 429，失败记一笔并
// 人为拖慢响应。返回 false 表示已写响应、调用方直接 return。
// trusted 由调用方从 (*Server).loginTrustedProxies() 取；本函数刻意无接收者。
func loginGuard(w http.ResponseWriter, r *http.Request, action string, trusted []netip.Prefix) bool {
	ip := limitClientIPAddr(r, trusted)
	if ok, wait := loginLimit.allow(ip); !ok {
		log.Printf("[auth] %s 限流触发 ip=%s 剩余=%s", action, ip, wait.Truncate(time.Second))
		writeErr(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
		return false
	}
	if action == "login-fail" {
		loginLimit.recordFail(ip)
		log.Printf("[auth] 登录失败 ip=%s", ip)
		time.Sleep(loginFailureMinDelay)
	}
	return true
}

// signJWT issues a 7-day HS256 token for user 4ZRECO. jti（审计 B1）是会话标识：
// 「吊销当前会话」按它精确失效，不牵连其他设备的登录。
// 生产签发路径一律走 (*Server).issueSessionToken（签发同时落会话行，审计 A6）；
// 本函数保留给无 DB 上下文的调用方与测试。
func signJWT(key []byte) (string, error) {
	tok, _, err := signJWTWithJTI(key)
	return tok, err
}

// signJWTWithJTI 同 signJWT，额外返回 jti 供落会话行。
func signJWTWithJTI(key []byte) (token, jti string, err error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate jti: %w", err)
	}
	jti = hex.EncodeToString(buf)
	token, err = jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   "4ZRECO",
		ID:        jti,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(jwtTTL)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}).SignedString(key)
	return token, jti, err
}

// issueSessionToken 签发 7 天 token 并落一条会话行（审计 A6 会话表化）。
// 所有签发路径（login / authInit / MFA verify / MFA 启停）必须走这里，维持
// 「带 jti 的 token 一定有会话行」——requireAuth 按行判登录态，无行的 jti 一律
// 401。会话行写入失败只记日志不回滚签发：该 token 随后会被 requireAuth 以
// 「登录状态已失效」拒绝，用户重新登录即可自愈（登录本身依赖 PG 读，PG 不可用
// 时本就到不了签发这一步，窗口极窄）。
func (s *Server) issueSessionToken() (string, error) {
	tok, jti, err := signJWTWithJTI(s.currentJWTKey())
	if err != nil {
		return "", err
	}
	if s.m != nil && s.m.pg != nil && jti != "" {
		if cerr := s.m.pg.CreateSession(jti, "4ZRECO", time.Now().Add(jwtTTL)); cerr != nil {
			log.Printf("[auth] 会话行写入失败 jti=%s: %v（该次登录的 token 无法通过会话校验，需重新登录）", jti, cerr)
		}
		// 行是权威：落行后失效该 jti 的校验缓存（含此前查无行的负缓存），
		// 与吊销端点的主动失效对称。否则「先查无行、后落行」的 jti 会在
		// 缓存 TTL 内持续 401。
		s.invalidateSessionLookup(jti)
	}
	return tok, nil
}

// parseJWT validates signature/expiry and returns the parsed token (iat/jti
// claim accessors live in auth_revoke.go).
func parseJWT(tokenStr string, key []byte) (*jwt.Token, error) {
	return jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return key, nil
	})
}

// verifyJWT returns true when tokenStr is a valid, non-expired HS256 token.
func verifyJWT(tokenStr string, key []byte) bool {
	_, err := parseJWT(tokenStr, key)
	return err == nil
}

// sseQueryTokenPaths 是唯一接受 ?token= 查询参数的端点白名单：浏览器 EventSource
// 无法带 Authorization 头,这些 URL 直连的 SSE 流端点历史上靠 query token 认证。
// 其余任何路径不再从 query 取 token（N1 收敛）——token 会进访问日志/X-Forwarded 头/
// Referer,能走 cookie（前端已配好）的路径不该把这个风险留着。EventSource 同源默认带
// cookie,query 只是 cookie 不可用时的后备。side-questions 的 events 端点带请求 id,
// 由 queryTokenAllowed 里的前缀+后缀判断覆盖。
var sseQueryTokenPaths = map[string]bool{
	"/api/exploration/activity/stream": true,
	"/api/logs/stream":                 true,
	"/api/update/stream":               true,
}

// queryTokenAllowed reports whether ?token= may be trusted for this request:
// only the four URL-direct SSE stream endpoints (see sseQueryTokenPaths).
func queryTokenAllowed(r *http.Request) bool {
	if sseQueryTokenPaths[r.URL.Path] {
		return true
	}
	// side-questions events 按请求 id 动态:/api/side-questions/<id>/events
	return strings.HasPrefix(r.URL.Path, "/api/side-questions/") && strings.HasSuffix(r.URL.Path, "/events")
}

// extractToken reads the JWT from Authorization: Bearer header, or the
// 4zreco_token cookie. ?token= query is only honored on the SSE stream endpoints
// (queryTokenAllowed) — elsewhere the token would leak into access logs and
// Referer headers without giving up anything the cookie doesn't already do.
func extractToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	if c, err := r.Cookie(authCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	if c, err := r.Cookie(legacyAuthCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	if queryTokenAllowed(r) {
		return r.URL.Query().Get("token")
	}
	return ""
}

// requireAuth wraps h with JWT validation.
// /api/auth/* and /api/health are exempt.
func (s *Server) requireAuth(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/auth/") || p == "/api/health" {
			h.ServeHTTP(w, r)
			return
		}
		tok := extractToken(r)
		if tok == "" {
			writeErr(w, 401, "未授权")
			return
		}
		key := s.currentJWTKey()
		if !verifyJWT(tok, key) {
			writeErr(w, 401, "token 无效或已过期")
			return
		}
		// 审计 B1：签名/过期之外再查会话吊销（哨兵 iat / jti 集合，内存缓存）。
		iat, jti, _ := parseTokenClaims(tok, key)
		// 回读持久化吊销状态（ARTEX 对照下放计划二期）：此前缓存只由写端点填充、
		// 重启即空，吊销记录在重启后失效。refreshIfStale 30s TTL 读 settings，
		// 读失败沿用旧值（fail-open 语义不变）。
		if s.m != nil && s.m.pg != nil {
			s.revocations().refreshIfStale(s.m.pg)
		}
		if s.revocations().revoked(jti, iat) {
			writeErr(w, 401, "会话已被吊销，请重新登录")
			return
		}
		// 审计 A6 会话表化：带 jti 的 token 必须能对上一条未撤销且未过期的
		// user_sessions 行——会话行是升级后的登录态权威存储（签发即落行，见
		// issueSessionToken）。查无行的情形：升级窗口内签发的历史 token（无行，
		// 7 天 TTL 内自然淘汰，重新登录即换新）与持 key 直签的伪造 token（正是
		// 这道闸的价值：只有签名 key 而无签发入口的 token 过不去）。无 jti 的
		// 历史 token 没有会话可言，走上面的哨兵逻辑兼容。查询失败 fail-open
		// （口径同吊销缓存：DB 抖动不能把签名合法的正常请求锁死在面板外）。
		// 查询结果走短 TTL 缓存（复核 A6 热路径）：健康裁决 30s、吊销端点按
		// jti 主动失效；DB 错误只缓存 500ms 吞抖动，日志限频不逐请求刷屏。
		if jti != "" && s.m != nil && s.m.pg != nil {
			if e, ok := s.cachedSessionLookup(jti); ok {
				if !e.isErr && !e.active {
					writeErr(w, 401, "登录状态已失效，请重新登录")
					return
				}
				// isErr 负缓存（沿用 fail-open）或 active 命中：直接放行。
			} else {
				active, err := s.m.pg.ActiveSessionByJTI(jti)
				if err != nil {
					s.logSessionLookupErrThrottled(err)
					s.storeSessionLookup(jti, sessionLookupEntry{isErr: true, expires: time.Now().Add(sessionLookupErrTTL)})
					// fail-open：不拦，继续处理请求。
				} else {
					s.storeSessionLookup(jti, sessionLookupEntry{active: active, expires: time.Now().Add(sessionActiveCacheTTL)})
					if !active {
						writeErr(w, 401, "登录状态已失效，请重新登录")
						return
					}
				}
			}
		}
		h.ServeHTTP(w, r)
	})
}

// sessionLookupEntry 是一条会话行校验（ActiveSessionByJTI）的缓存项。
// isErr 标记「查库失败」的负缓存：窗口内后续请求直接沿用 fail-open，
// 不再打库、不再逐请求刷日志。
type sessionLookupEntry struct {
	active  bool
	isErr   bool
	expires time.Time
}

const (
	// sessionActiveCacheTTL 是健康裁决（有效/无效）的缓存时长。吊销端点
	// （sessionRevokeCurrent / revokeAll / 改密码）会按 jti 或整体主动失效，
	// 健康路径下吊销即时生效；该 TTL 只影响不涉吊销的重复校验。
	sessionActiveCacheTTL = 30 * time.Second
	// sessionLookupErrTTL 是查库失败负缓存的时长：只吞抖动瞬间的并发请求，
	// 几百毫秒后恢复打库自愈。
	sessionLookupErrTTL = 500 * time.Millisecond
	// sessionLookupErrLogEvery 是查库失败日志的限频间隔（原先每请求一行，
	// PG 宕机期间会被逐请求刷屏——复核意见）。
	sessionLookupErrLogEvery = 10 * time.Second
)

func (s *Server) cachedSessionLookup(jti string) (sessionLookupEntry, bool) {
	s.sessionCacheMu.Lock()
	defer s.sessionCacheMu.Unlock()
	e, ok := s.sessionLookups[jti]
	if !ok {
		return sessionLookupEntry{}, false
	}
	if time.Now().After(e.expires) {
		delete(s.sessionLookups, jti)
		return sessionLookupEntry{}, false
	}
	return e, true
}

func (s *Server) storeSessionLookup(jti string, e sessionLookupEntry) {
	s.sessionCacheMu.Lock()
	defer s.sessionCacheMu.Unlock()
	if s.sessionLookups == nil {
		s.sessionLookups = make(map[string]sessionLookupEntry)
	}
	s.sessionLookups[jti] = e
}

func (s *Server) invalidateSessionLookup(jti string) {
	s.sessionCacheMu.Lock()
	defer s.sessionCacheMu.Unlock()
	delete(s.sessionLookups, jti)
}

func (s *Server) clearSessionLookups() {
	s.sessionCacheMu.Lock()
	defer s.sessionCacheMu.Unlock()
	s.sessionLookups = nil
}

// logSessionLookupErrThrottled 把会话行查询失败日志限频：间隔内只打一条，
// 不再每个请求刷一行（复核意见：PG 抖动/宕机期间原实现逐请求 log.Printf）。
func (s *Server) logSessionLookupErrThrottled(err error) {
	s.sessionCacheMu.Lock()
	defer s.sessionCacheMu.Unlock()
	if !s.sessionErrLogged.IsZero() && time.Since(s.sessionErrLogged) < sessionLookupErrLogEvery {
		return
	}
	s.sessionErrLogged = time.Now()
	log.Printf("[auth] 会话行查询失败，fail-open 放行（日志限频 %s）: %v", sessionLookupErrLogEvery, err)
}

// setupTokenFilename 是首次初始化令牌文件名（dataDir 下，0600）。
// 审计 B2：公网部署后、管理员完成 /setup 之前存在抢占窗口——未认证者可抢先
// POST /api/auth/init 设置自己的密码接管实例。初始化改为必须携带该 token。
const setupTokenFilename = "setup-token"

// ensureSetupToken 确保「密码未初始化」的实例持有一次性 setup token：
// 文件缺失则生成（32 字节 hex，0600），存在则复用。密码已设置的实例不生成。
// 返回 (token, 文件路径, err)。
func ensureSetupToken(dataDir string) (string, string, error) {
	if strings.TrimSpace(dataDir) == "" {
		return "", "", errors.New("dataDir 为空，无法生成 setup token")
	}
	path := filepath.Join(dataDir, setupTokenFilename)
	if b, err := os.ReadFile(path); err == nil {
		if tok := strings.TrimSpace(string(b)); tok != "" {
			return tok, path, nil
		}
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", "", err
	}
	tok := hex.EncodeToString(key)
	if err := os.WriteFile(path, []byte(tok), 0o600); err != nil {
		return "", "", err
	}
	return tok, path, nil
}

// GET /api/auth/status — reports whether the admin password has been initialised.
// 读失败必须回 503 而不是 initialized:false：前端在 initialized:false 时会把用户
// 送到 /setup 去设置密码（login/page.tsx），把数据库故障包装成 200 等于把用户往
// 覆盖已有密码的路上推。
func (s *Server) authStatus(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	hash, _, err := pg.GetSetting(authPassKey)
	if err != nil {
		writeErr(w, 503, errDataSourceUnavailable)
		return
	}
	writeJSON(w, 200, map[string]any{"initialized": hash != ""})
}

// POST /api/auth/init — sets the password for the first time; rejected if already set.
func (s *Server) authInit(w http.ResponseWriter, r *http.Request) {
	if !loginGuard(w, r, "init", s.loginTrustedProxies()) {
		return
	}
	pg := s.pg(w)
	if pg == nil {
		return
	}
	existing, _, err := pg.GetSetting(authPassKey)
	if err != nil {
		writeErr(w, 503, errDataSourceUnavailable)
		return
	}
	if existing != "" {
		writeErr(w, 403, "密码已设置")
		return
	}
	// 审计 B2：未初始化实例必须携带 setup token（data/setup-token，0600），
	// 否则公网上任何先到的请求都能设置密码接管实例。成功后删除文件。
	token, tokenPath, terr := ensureSetupToken(s.dataDir)
	if terr != nil {
		writeErr(w, 503, "生成 setup token 失败: "+terr.Error())
		return
	}
	if r.Header.Get("X-Setup-Token") != token {
		w.Header().Set("X-Setup-Token-Path", tokenPath)
		writeErr(w, 403, "首次初始化需要 setup token：读取服务器上的 "+tokenPath+
			"，放在请求头 X-Setup-Token 中重试（本地部署见启动日志）")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil || req.Password == "" {
		writeErr(w, 400, "密码不能为空")
		return
	}
	if msg := validatePassword(req.Password); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, 500, "密码加密失败")
		return
	}
	// 用 INSERT ... ON CONFLICT DO NOTHING 而不是 upsert：上面那次 GetSetting 只是
	// 快速失败路径，真正"仅首次可设"的保证落在主键约束上。bcrypt 要跑几十毫秒，
	// 这期间别的请求完全可能先把密码设好，而读检查本身也可能因故障而失效。
	inserted, err := pg.InsertSettingIfAbsent(authPassKey, string(hash))
	if err != nil {
		writeErr(w, 500, "保存失败: "+err.Error())
		return
	}
	if !inserted {
		writeErr(w, 403, "密码已设置")
		return
	}
	_ = os.Remove(filepath.Join(s.dataDir, setupTokenFilename))
	tok, err := s.issueSessionToken()
	if err != nil {
		writeErr(w, 500, "token 生成失败")
		return
	}
	writeJSON(w, 200, map[string]any{"token": tok})
}

// POST /api/auth/change-password — changes the admin password. Requires a valid
// token (this route is under /api/auth/* which requireAuth exempts, so the token
// is validated here) AND the current password.
func (s *Server) authChangePassword(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	tok := extractToken(r)
	if !verifyJWT(tok, s.currentJWTKey()) {
		writeErr(w, 401, "未授权")
		return
	}
	// 吊销缓存检查（内部版 v0.12.69 取长，批六 A4）：已吊销 token 不能改密码。
	iat, jti, _ := parseTokenClaims(tok, s.currentJWTKey())
	if s.revocations().revoked(jti, iat) {
		writeErr(w, 401, "会话已被吊销，请重新登录")
		return
	}
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, "请求格式错误")
		return
	}
	if req.NewPassword == "" {
		writeErr(w, 400, "新密码不能为空")
		return
	}
	if msg := validatePassword(req.NewPassword); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	// 审计 A6 残留：旧密码比对是一次「持有效令牌的再认证」，同样可被用来爆破
	// 旧密码——记账口径与 reauthAdminPassword（admin_api.go）一致：allow 先查
	// per-IP 锁与全局锁，失败记 recordFail 并人为拖慢响应。成功路径不在这里
	// 清计数：整项改密操作成功后再 recordSuccess（同 admin 硬化保存的先例）。
	ip := s.limitClientIP(r)
	if ok, wait := loginLimit.allow(ip); !ok {
		log.Printf("[auth] 改密码限流触发 ip=%s 剩余=%s", ip, wait.Truncate(time.Second))
		writeErr(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
		return
	}
	hash, ok, err := pg.GetSetting(authPassKey)
	if err != nil {
		writeErr(w, 503, errDataSourceUnavailable)
		return
	}
	if !ok || hash == "" {
		writeErr(w, 403, "密码未初始化，请先设置密码")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.OldPassword)); err != nil {
		loginLimit.recordFail(ip)
		log.Printf("[auth] 改密码旧密码错误 ip=%s", ip)
		time.Sleep(loginFailureMinDelay)
		// 403 而非 401（ARTEX 对照下放计划 P4）：前端把一切 401 当会话失效
		// 清令牌跳登录页。「会话有效但旧密码错了」是失败再确认，不是过期。
		writeErr(w, 403, "当前密码错误")
		return
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, 500, "密码加密失败")
		return
	}
	if err := pg.SetSetting(authPassKey, string(newHash)); err != nil {
		writeErr(w, 500, "保存失败: "+err.Error())
		return
	}
	// 轮换签名 key：旧密码可能已经泄露（改密码本身往往就是怀疑泄露的动作），
	// 不轮换的话用旧 token 的会话全部存活到自然过期。
	if err := s.rotateJWTKey(); err != nil {
		// 密码已改成功、轮换失败：不回滚（密码改了比没改安全），但要显式告警。
		log.Printf("[auth] 改密码后 JWT key 轮换失败: %v（旧 token 仍然有效，请重启服务强制轮换）", err)
	}
	// 审计 A6：吊销全部会话行（持久化留痕 + 覆盖 key 轮换失败时旧 token 仍
	// 验签通过的场景）。key 轮换仍是主踢线，行吊销失败只记日志不回滚改密。
	if n, rerr := pg.RevokeAllSessions(); rerr != nil {
		log.Printf("[auth] 改密码后吊销会话行失败: %v", rerr)
	} else {
		log.Printf("[auth] 改密码后已吊销全部会话（%d 行）", n)
		// 会话行校验缓存整体失效：健康路径下改密踢线即时生效，不等 TTL。
		s.clearSessionLookups()
	}
	// 整项改密成功才清限速计数（reauth 同款：密码正确证明身份，与登录成功同义）。
	loginLimit.recordSuccess(ip)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// POST /api/auth/login — validates username/password and returns a JWT.
func (s *Server) authLogin(w http.ResponseWriter, r *http.Request) {
	// v0.4.96（内部版 v0.9.56）：per-IP 锁前置硬挡；全局锁存活时仍执行一次密码
	// 校验——正确密码证明身份并清全局锁放行，错误密码才 429。否则撞库流量可以在
	// 全局锁窗口内把管理员永久挡在门外（DoS 管理员）。
	globalLocked, globalWait := loginLimit.globallyLocked()
	if ipLocked, ipWait := loginLimit.perIPLocked(s.limitClientIP(r)); ipLocked {
		writeErr(w, 429, fmt.Sprintf("尝试过于频繁（IP 锁定 %s），请稍后再试", ipWait.Truncate(time.Second)))
		return
	}
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, "请求格式错误")
		return
	}
	if !loginUsers[req.Username] {
		// 未知用户名不读库也不做 bcrypt（登录名固定三选一），耗时远短于密码
		// 比对；补同等延迟抹平时序差（ARTEX 对照下放计划 P5）。
		time.Sleep(loginFailureMinDelay)
		writeErr(w, 401, "用户名或密码错误")
		return
	}
	hash, ok, err := pg.GetSetting(authPassKey)
	if err != nil {
		writeErr(w, 503, errDataSourceUnavailable)
		return
	}
	if !ok || hash == "" {
		writeErr(w, 403, "密码未初始化，请先设置密码")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)); err != nil {
		if globalLocked {
			// 全局锁存活：错误密码只记 per-IP 失败并 429（不延长全局锁，防攻击者
			// 用垃圾请求永久续锁）；正确的密码已在上方路径被放行。
			loginLimit.recordFail(s.limitClientIP(r))
			time.Sleep(loginFailureMinDelay)
			writeErr(w, 429, fmt.Sprintf("尝试过于频繁（全局锁定 %s）——正确的密码会在下一次尝试时放行", globalWait.Truncate(time.Second)))
			return
		}
		loginGuard(w, r, "login-fail", s.loginTrustedProxies())
		writeErr(w, 401, "用户名或密码错误")
		return
	}
	// 第二因子：密码正确不等于登录成功。TOTP 开启时不签发 JWT、不清登录
	// 失败计数，只发一张 5 分钟的不透明挑战票据（4zreco_mfa Cookie）。
	ip := s.limitClientIP(r)
	state, stateErr := s.totp.snapshot()
	if stateErr != nil {
		log.Printf("[auth] 读取 TOTP 状态失败: %v", stateErr)
		writeErr(w, http.StatusServiceUnavailable, "第二因子状态不可用，请稍后重试")
		return
	}
	if state.Enabled {
		token, ok := s.mfaChallenges.create(ip, r.UserAgent(), state.Epoch, time.Now())
		if !ok {
			writeErr(w, http.StatusServiceUnavailable, "登录挑战创建失败，请稍后重试")
			return
		}
		s.setMFACookie(w, r, token)
		logMFAAudit("challenge_created", ip, "")
		writeJSON(w, 200, map[string]any{
			"mfa_required": true,
			"methods":      []string{"totp", "recovery"},
			"expires_in":   int(mfaChallengeTTL / time.Second),
		})
		return
	}
	loginLimit.recordSuccess(ip)
	tok, err := s.issueSessionToken()
	if err != nil {
		writeErr(w, 500, "token 生成失败")
		return
	}
	writeJSON(w, 200, map[string]any{"token": tok})
}
