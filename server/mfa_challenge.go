package server

// 登录第二因子的不透明挑战票据（issue #34）。
//
// 不用“半认证 JWT”：parseJWTClaims 只验 HMAC 与过期，authChangePassword 等
// 路径直接 verifyJWT，pending token 等价完整会话。票据只存服务端内存的
// SHA-256，5 分钟、单次、最多 5 次尝试，并绑定 IP/UA/状态 epoch。
// 与 loginLimit 同为进程内状态：重启只丢失进行中的登录（单实例部署）。

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"sync"
	"time"
)

const (
	mfaChallengeTTL      = 5 * time.Minute
	mfaChallengeMaxTries = 5
	mfaChallengeMaxItems = 1024
	mfaChallengeTokenLen = 32
)

type mfaChallenge struct {
	expires  time.Time
	attempts int
	ip       string
	uaHash   string
	epoch    int64
}

type mfaChallengeStore struct {
	mu sync.Mutex
	m  map[string]*mfaChallenge
}

func newMFAChallengeStore() *mfaChallengeStore {
	return &mfaChallengeStore{m: map[string]*mfaChallenge{}}
}

func hashMFAToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func hashMFAUA(ua string) string {
	sum := sha256.Sum256([]byte(ua))
	return hex.EncodeToString(sum[:])
}

func (c *mfaChallengeStore) create(ip, ua string, epoch int64, now time.Time) (string, bool) {
	if c == nil {
		return "", false
	}
	buf := make([]byte, mfaChallengeTokenLen)
	if _, err := rand.Read(buf); err != nil {
		return "", false
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	key := hashMFAToken(token)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purgeLocked(now)
	if len(c.m) >= mfaChallengeMaxItems {
		// 极限情况下淘汰最早到期的一项，避免 map 无界增长。
		var oldestKey string
		var oldest time.Time
		for k, v := range c.m {
			if oldestKey == "" || v.expires.Before(oldest) {
				oldestKey, oldest = k, v.expires
			}
		}
		delete(c.m, oldestKey)
	}
	c.m[key] = &mfaChallenge{
		expires: now.Add(mfaChallengeTTL),
		ip:      ip,
		uaHash:  hashMFAUA(ua),
		epoch:   epoch,
	}
	return token, true
}

func (c *mfaChallengeStore) get(token string, now time.Time) (mfaChallenge, bool) {
	if c == nil {
		return mfaChallenge{}, false
	}
	key := hashMFAToken(token)
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.m[key]
	if !ok {
		return mfaChallenge{}, false
	}
	if now.After(ch.expires) {
		delete(c.m, key)
		return mfaChallenge{}, false
	}
	return *ch, true
}

func (c *mfaChallengeStore) fail(token string) (attempts int, deleted bool) {
	if c == nil {
		return mfaChallengeMaxTries, true
	}
	key := hashMFAToken(token)
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.m[key]
	if !ok {
		return mfaChallengeMaxTries, true
	}
	ch.attempts++
	if ch.attempts >= mfaChallengeMaxTries {
		delete(c.m, key)
		return ch.attempts, true
	}
	return ch.attempts, false
}

func (c *mfaChallengeStore) delete(token string) {
	if c == nil {
		return
	}
	key := hashMFAToken(token)
	c.mu.Lock()
	delete(c.m, key)
	c.mu.Unlock()
}

func (c *mfaChallengeStore) purgeLocked(now time.Time) {
	for k, v := range c.m {
		if now.After(v.expires) {
			delete(c.m, k)
		}
	}
}
