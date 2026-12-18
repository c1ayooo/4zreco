package server

// TOTP 第二因子（issue #34）：状态机、密钥/恢复码、二维码。
//
// 状态存 dataDir/mfa/totp.json（目录 0700、文件 0600、临时文件 + rename）。
// 不用 settings 表：GET /api/settings 与诊断包会原样带走；不建表：单实例下
// 与 0600 文件同威胁模型。Docker 的唯一持久卷是 /app/data，因此必须放
// dataDir 而不是 keyDir（keyDir 在容器里是 /app，不持久）。
//
// 校验复用 server/authcheck.go 的 totpCode（HMAC-SHA1/6 位/30 秒），只新增
// 二维码编码依赖 github.com/boombuler/barcode。

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
)

const (
	totpVersion       = 1
	totpSecretBytes   = 20 // 160 bit
	totpPeriodSeconds = 30
	totpPendingTTL    = 10 * time.Minute
	totpRecoveryCount = 10
	totpRecoveryBytes = 16 // 128 bit
	totpIssuer        = "4zreco"
	totpAccount       = "4ZRECO"
)

var (
	errTOTPNoPending      = errors.New("请先生成绑定二维码")
	errTOTPPendingExpired = errors.New("绑定二维码已过期，请重新生成")
	errTOTPCode           = errors.New("验证码错误")
)

type totpRecoveryEntry struct {
	Hash string `json:"hash"`
	Used bool   `json:"used"`
}

type totpState struct {
	Version          int                 `json:"version"`
	Enabled          bool                `json:"enabled"`
	Secret           string              `json:"secret"`
	PendingSecret    string              `json:"pending_secret"`
	PendingCreatedAt int64               `json:"pending_created_at"`
	Recovery         []totpRecoveryEntry `json:"recovery"`
	LastUsedStep     int64               `json:"last_used_step"`
	BoundAt          string              `json:"bound_at"`
	Epoch            int64               `json:"epoch"`
}

type totpSnapshot struct {
	Enabled           bool
	Epoch             int64
	RecoveryRemaining int
	BoundAt           string
}

// totpStore 串行化状态文件的读改写。每次操作都重新读盘：外部删除 totp.json
// 立即生效（破窗/禁用不需要重启）。
type totpStore struct {
	mu  sync.Mutex
	dir string
}

func newTOTPStore(dataDir string) *totpStore {
	if strings.TrimSpace(dataDir) == "" {
		return &totpStore{}
	}
	warnTOTPPerms(dataDir)
	return &totpStore{dir: dataDir}
}

// warnTOTPPerms 是 keyperm 语义的 TOTP 部分（公开版没有独立 keyperm 文件）：
// TOTP 状态含共享种子与恢复码哈希，同机其它用户可读即可复制第二因子。
// 只告警不阻断——权限收紧由部署方负责。
func warnTOTPPerms(dataDir string) {
	mfaDir := filepath.Join(dataDir, "mfa")
	if fi, err := os.Stat(mfaDir); err == nil && fi.IsDir() && fi.Mode().Perm()&0o077 != 0 {
		log.Printf("[security] MFA 状态目录 %s 权限为 %04o，建议 0700", mfaDir, fi.Mode().Perm())
	}
	totpPath := filepath.Join(mfaDir, "totp.json")
	if fi, err := os.Stat(totpPath); err == nil && !fi.IsDir() && fi.Mode().Perm()&0o077 != 0 {
		log.Printf("[security] MFA 状态文件 %s 权限为 %04o，建议 0600（可复制第二因子）", totpPath, fi.Mode().Perm())
	}
}

func (t *totpStore) filePath() string {
	return filepath.Join(t.dir, "mfa", "totp.json")
}

func (t *totpStore) read() (totpState, error) {
	var st totpState
	if t == nil || t.dir == "" {
		return st, nil
	}
	b, err := os.ReadFile(t.filePath())
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, fmt.Errorf("读取 MFA 状态: %w", err)
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return st, fmt.Errorf("解析 MFA 状态: %w", err)
	}
	return st, nil
}

func (t *totpStore) write(st totpState) error {
	if t == nil || t.dir == "" {
		return errors.New("MFA 状态目录未配置")
	}
	dir := filepath.Join(t.dir, "mfa")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建 MFA 目录: %w", err)
	}
	_ = os.Chmod(dir, 0o700)
	st.Version = totpVersion
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".totp-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return renameRetry(tmpName, t.filePath())
}

// renameRetry 处理 Windows 上杀毒/索引短暂占用导致的 rename 失败。
func renameRetry(from, to string) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return fmt.Errorf("写入 MFA 状态: %w", err)
}

func (t *totpStore) snapshot() (totpSnapshot, error) {
	if t == nil {
		return totpSnapshot{}, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	st, err := t.read()
	if err != nil {
		return totpSnapshot{}, err
	}
	return totpSnapshot{
		Enabled:           st.Enabled,
		Epoch:             st.Epoch,
		RecoveryRemaining: recoveryRemaining(st),
		BoundAt:           st.BoundAt,
	}, nil
}

// verifyCode 校验 6 位码；命中后在同一把锁内推进 last_used_step 并落盘。
// step <= last_used_step 视为重放/并发重复使用，拒绝。落盘失败 fail closed。
func (t *totpStore) verifyCode(code string, now time.Time) (remaining int, ok bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	st, err := t.read()
	if err != nil {
		return 0, false, err
	}
	if !st.Enabled || st.Secret == "" {
		return recoveryRemaining(st), false, nil
	}
	step, matched, err := matchTOTPStep(st.Secret, code, now)
	if err != nil {
		return 0, false, err
	}
	if !matched || step <= st.LastUsedStep {
		return recoveryRemaining(st), false, nil
	}
	st.LastUsedStep = step
	st.Epoch++
	if err := t.write(st); err != nil {
		return 0, false, err
	}
	return recoveryRemaining(st), true, nil
}

// verifyRecovery 单次消费恢复码；对全部未使用条目做常数时间比较，不提前返回。
func (t *totpStore) verifyRecovery(code string) (remaining int, ok bool, err error) {
	canonical := canonicalRecoveryCode(code)
	if canonical == "" {
		return 0, false, nil
	}
	sum := sha256.Sum256([]byte(canonical))
	t.mu.Lock()
	defer t.mu.Unlock()
	st, err := t.read()
	if err != nil {
		return 0, false, err
	}
	if !st.Enabled {
		return recoveryRemaining(st), false, nil
	}
	found := -1
	for i := range st.Recovery {
		if st.Recovery[i].Used {
			continue
		}
		hash, decErr := hex.DecodeString(st.Recovery[i].Hash)
		if decErr != nil {
			continue
		}
		if subtle.ConstantTimeCompare(hash, sum[:]) == 1 && found < 0 {
			found = i
		}
	}
	if found < 0 {
		return recoveryRemaining(st), false, nil
	}
	st.Recovery[found].Used = true
	st.Epoch++
	if err := t.write(st); err != nil {
		return 0, false, err
	}
	return recoveryRemaining(st), true, nil
}

func (t *totpStore) setPending(secret string, now time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	st, err := t.read()
	if err != nil {
		return err
	}
	st.PendingSecret = secret
	st.PendingCreatedAt = now.Unix()
	st.Epoch++
	return t.write(st)
}

// enable 把待确认密钥转正，并返回只展示一次的恢复码明文。
// 绑定确认与登录使用同一 ±1 窗口，且命中步写入 last_used_step：否则同一码
// 在 90 秒窗口内可被旁观后直接用于首次登录。
func (t *totpStore) enable(code string, now time.Time) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	st, err := t.read()
	if err != nil {
		return nil, err
	}
	if st.PendingSecret == "" || st.PendingCreatedAt <= 0 {
		return nil, errTOTPNoPending
	}
	if now.Sub(time.Unix(st.PendingCreatedAt, 0)) > totpPendingTTL {
		return nil, errTOTPPendingExpired
	}
	step, matched, err := matchTOTPStep(st.PendingSecret, code, now)
	if err != nil {
		return nil, err
	}
	if !matched {
		return nil, errTOTPCode
	}
	codes, entries, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	st.Enabled = true
	st.Secret = st.PendingSecret
	st.PendingSecret = ""
	st.PendingCreatedAt = 0
	st.Recovery = entries
	st.LastUsedStep = step
	st.BoundAt = now.Format(time.RFC3339)
	st.Epoch++
	if err := t.write(st); err != nil {
		return nil, err
	}
	return codes, nil
}

func (t *totpStore) disable() error {
	if t == nil || t.dir == "" {
		return errors.New("MFA 状态目录未配置")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	err := os.Remove(t.filePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (t *totpStore) regenerateRecovery(now time.Time) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	st, err := t.read()
	if err != nil {
		return nil, err
	}
	if !st.Enabled {
		return nil, errors.New("TOTP 未启用")
	}
	codes, entries, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	st.Recovery = entries
	st.Epoch++
	if err := t.write(st); err != nil {
		return nil, err
	}
	return codes, nil
}

func recoveryRemaining(st totpState) int {
	n := 0
	for _, entry := range st.Recovery {
		if !entry.Used {
			n++
		}
	}
	return n
}

func newRecoveryCodes() ([]string, []totpRecoveryEntry, error) {
	plain := make([]string, 0, totpRecoveryCount)
	entries := make([]totpRecoveryEntry, 0, totpRecoveryCount)
	for i := 0; i < totpRecoveryCount; i++ {
		buf := make([]byte, totpRecoveryBytes)
		if _, err := rand.Read(buf); err != nil {
			return nil, nil, err
		}
		code := strings.ToUpper(hex.EncodeToString(buf))
		sum := sha256.Sum256([]byte(code))
		plain = append(plain, formatRecoveryCode(code))
		entries = append(entries, totpRecoveryEntry{Hash: hex.EncodeToString(sum[:])})
	}
	return plain, entries, nil
}

func formatRecoveryCode(code string) string {
	parts := make([]string, 0, len(code)/4)
	for i := 0; i < len(code); i += 4 {
		end := i + 4
		if end > len(code) {
			end = len(code)
		}
		parts = append(parts, code[i:end])
	}
	return strings.Join(parts, "-")
}

func canonicalRecoveryCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(code)) {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'F') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func generateTOTPSecret() (string, error) {
	buf := make([]byte, totpSecretBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

func otpauthURI(secret string) string {
	label := totpIssuer + ":" + totpAccount
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", totpIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	u := url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + label, RawQuery: q.Encode()}
	return u.String()
}

func qrPNGDataURL(text string) (string, error) {
	code, err := qr.Encode(text, qr.M, qr.Auto)
	if err != nil {
		return "", err
	}
	code, err = barcode.Scale(code, 256, 256)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, code); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// matchTOTPStep 返回命中的时间步。必须比较全部候选步（当前、前一步、后一步），
// 避免通过响应时间泄露命中的是哪一个。
func matchTOTPStep(secret, submitted string, now time.Time) (int64, bool, error) {
	if len(submitted) != 6 || !allDigits(submitted) {
		return 0, false, nil
	}
	base := now.Unix() / totpPeriodSeconds
	found := int64(-1)
	for _, d := range []int64{0, -1, 1} {
		step := base + d
		code, err := totpCode(secret, time.Unix(step*totpPeriodSeconds, 0))
		if err != nil {
			return 0, false, err
		}
		if subtle.ConstantTimeCompare([]byte(code), []byte(submitted)) == 1 && found < 0 {
			found = step
		}
	}
	return found, found >= 0, nil
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// logMFAAudit 只记录事件/结果/IP/剩余次数，绝不记录 secret、otpauth URI、
// 二维码或用户提交的码。
func logMFAAudit(event, ip, detail string) {
	if detail == "" {
		log.Printf("[mfa] %s ip=%s", event, ip)
		return
	}
	log.Printf("[mfa] %s ip=%s %s", event, ip, detail)
}
