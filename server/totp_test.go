package server

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTOTPSecretAndURI(t *testing.T) {
	secret, err := generateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	if len(secret) != 32 { // 20 字节 Base32 无填充 = 32 字符
		t.Fatalf("secret 长度 = %d，期望 32", len(secret))
	}
	for _, r := range secret {
		if !(r >= 'A' && r <= 'Z') && !(r >= '2' && r <= '7') {
			t.Fatalf("secret 含非 Base32 字符 %q", r)
		}
	}
	other, _ := generateTOTPSecret()
	if secret == other {
		t.Fatal("两次生成的 secret 不应相同")
	}
	uri := otpauthURI(secret)
	for _, want := range []string{"otpauth://totp/4zreco:4ZRECO?", "secret=" + secret, "issuer=4zreco", "digits=6", "period=30", "algorithm=SHA1"} {
		if !strings.Contains(uri, want) {
			t.Fatalf("otpauth URI 缺少 %q：%s", want, uri)
		}
	}
	qr, err := qrPNGDataURL(uri)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(qr, "data:image/png;base64,") || len(qr) < 200 {
		t.Fatalf("二维码 data URL 异常：%q", qr[:min(40, len(qr))])
	}
}

func TestMatchTOTPStepWindow(t *testing.T) {
	const secret = "JBSWY3DPEHPK3PXP"
	now := time.Unix(1_700_000_000, 0)
	base := now.Unix() / totpPeriodSeconds

	for _, offset := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
		code, err := totpCode(secret, now.Add(offset))
		if err != nil {
			t.Fatal(err)
		}
		step, ok, err := matchTOTPStep(secret, code, now)
		if err != nil || !ok {
			t.Fatalf("±1 窗口内 offset=%s 应通过：ok=%v err=%v", offset, ok, err)
		}
		if want := base + int64(offset/time.Second)/totpPeriodSeconds; step != want {
			t.Fatalf("offset=%s 命中步 = %d，期望 %d", offset, step, want)
		}
	}
	code, _ := totpCode(secret, now.Add(2*totpPeriodSeconds*time.Second))
	if _, ok, _ := matchTOTPStep(secret, code, now); ok {
		t.Fatal("±2 步必须拒绝")
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef"} {
		if _, ok, _ := matchTOTPStep(secret, bad, now); ok {
			t.Fatalf("%q 应拒绝", bad)
		}
	}
}

func TestTOTPReplayAndEnableAdvancesStep(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	secret, _ := generateTOTPSecret()
	st := &totpStore{dir: tempDir(t)}
	if err := st.write(totpState{Enabled: true, Secret: secret}); err != nil {
		t.Fatal(err)
	}
	code, _ := totpCode(secret, now)
	if _, ok, err := st.verifyCode(code, now); err != nil || !ok {
		t.Fatalf("首次校验应通过：ok=%v err=%v", ok, err)
	}
	if _, ok, _ := st.verifyCode(code, now); ok {
		t.Fatal("同一步的第二次提交必须拒绝（重放）")
	}

	// 绑定确认也要推进 last_used_step：同一码不能立刻用于首次登录。
	st2 := &totpStore{dir: tempDir(t)}
	pending, _ := generateTOTPSecret()
	if err := st2.setPending(pending, now); err != nil {
		t.Fatal(err)
	}
	enableCode, _ := totpCode(pending, now)
	codes, err := st2.enable(enableCode, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != totpRecoveryCount {
		t.Fatalf("恢复码数量 = %d", len(codes))
	}
	if _, ok, _ := st2.verifyCode(enableCode, now); ok {
		t.Fatal("绑定确认使用过的码必须视为已用")
	}
}

func TestTOTPRecoverySingleUse(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	st := &totpStore{dir: tempDir(t)}
	secret, _ := generateTOTPSecret()
	_ = st.setPending(secret, now)
	code, _ := totpCode(secret, now)
	codes, err := st.enable(code, now)
	if err != nil {
		t.Fatal(err)
	}
	remaining, ok, err := st.verifyRecovery(codes[0])
	if err != nil || !ok {
		t.Fatalf("恢复码应通过：ok=%v err=%v", ok, err)
	}
	if remaining != totpRecoveryCount-1 {
		t.Fatalf("剩余恢复码 = %d，期望 %d", remaining, totpRecoveryCount-1)
	}
	if _, ok, _ := st.verifyRecovery(codes[0]); ok {
		t.Fatal("恢复码必须单次有效")
	}
	if _, ok, _ := st.verifyRecovery("not-a-code"); ok {
		t.Fatal("非法恢复码必须拒绝")
	}
}

func TestTOTPPendingExpiryAndDisable(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	st := &totpStore{dir: tempDir(t)}
	secret, _ := generateTOTPSecret()
	if err := st.setPending(secret, now.Add(-totpPendingTTL-time.Minute)); err != nil {
		t.Fatal(err)
	}
	code, _ := totpCode(secret, now)
	if _, err := st.enable(code, now); !errors.Is(err, errTOTPPendingExpired) {
		t.Fatalf("过期 pending 应拒绝，得到 %v", err)
	}
	if _, err := st.enable(code, now); err == nil {
		t.Fatal("没有 pending 时应拒绝")
	}

	st2 := &totpStore{dir: tempDir(t)}
	if err := st2.setPending(secret, now); err != nil {
		t.Fatal(err)
	}
	if _, err := st2.enable(code, now); err != nil {
		t.Fatal(err)
	}
	if err := st2.disable(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(st2.filePath()); !os.IsNotExist(err) {
		t.Fatalf("disable 后状态文件应删除：%v", err)
	}
	if st2.snapshotMust(t).Enabled {
		t.Fatal("disable 后应为未启用")
	}
}

func (t *totpStore) snapshotMust(tb testing.TB) totpSnapshot {
	tb.Helper()
	snap, err := t.snapshot()
	if err != nil {
		tb.Fatal(err)
	}
	return snap
}

func TestTOTPStateFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 无 POSIX 权限位")
	}
	st := &totpStore{dir: tempDir(t)}
	if err := st.write(totpState{Enabled: true, Secret: "JBSWY3DPEHPK3PXP"}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(st.filePath())
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("状态文件权限 = %04o，期望 0600", perm)
	}
	di, err := os.Stat(filepath.Dir(st.filePath()))
	if err != nil {
		t.Fatal(err)
	}
	if perm := di.Mode().Perm(); perm != 0o700 {
		t.Fatalf("MFA 目录权限 = %04o，期望 0700", perm)
	}
}
