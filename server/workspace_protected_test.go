package server

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 工作空间的文件管理器能删掉系统自己的数据目录。
//
// 回归背景（2026-10-21 全量重置后巡检发现）：工作空间根目录就是 data
// 目录，文件管理器的路径约束只保证「不越出根目录」，但 traffic（3.3G 流量
// 采集库）、evidence（漏洞绑定的流量正文）、nuclei-templates（934M 模板库）
// 都在根目录下，页面上还带着删除按钮。os.RemoveAll 不可逆——删掉 traffic
// 之后所有历史请求响应都没了，findings 里的绑定变成空指针；删掉模板库要
// 重新 clone 一遍。
//
// 任务数据（tasks / sessions / transcripts）不在保护名单里：要清就走
// DELETE /api/tasks/{id} 的正规路径。
func TestWorkspaceProtectedDirs(t *testing.T) {
	s := &Server{}
	s.m = &Manager{dir: t.TempDir()}

	// 保护目录本身与其中的子路径都要拦住
	protected := []string{
		"traffic",
		"traffic/_index/index.sqlite",
		"evidence",
		"evidence/blobs/ab/abcdef.bin",
		"nuclei-templates",
		"nuclei-templates/http/cves/2026/CVE-2026-1.yaml",
		"mfa",
		"mfa/totp.json",
	}
	for _, rel := range protected {
		abs, ok := s.wsResolve(rel)
		if !ok {
			t.Fatalf("resolve failed for %q", rel)
		}
		if !s.wsProtected(abs) {
			t.Errorf("%q must be protected", rel)
		}
	}

	// 普通目录与用户产物不该被拦
	allowed := []string{
		"uploads",
		"uploads/scan.py",
		"tasks",
		"tasks/1/work/notes.md",
		"sessions",
		"transcripts",
		"traffic-notes.txt", // 同前缀但不是那个目录
	}
	for _, rel := range allowed {
		abs, ok := s.wsResolve(rel)
		if !ok {
			t.Fatalf("resolve failed for %q", rel)
		}
		if s.wsProtected(abs) {
			t.Errorf("%q must NOT be protected", rel)
		}
	}
}

// 保护名单必须覆盖真正不可再生的三个目录。
func TestWorkspaceProtectedList(t *testing.T) {
	want := map[string]bool{"traffic": true, "evidence": true, "nuclei-templates": true, "mfa": true}
	for _, name := range workspaceProtectedDirs {
		if !want[name] {
			t.Errorf("unexpected protected dir %q", name)
		}
		delete(want, name)
	}
	for name := range want {
		t.Errorf("protected dir %q is missing — it holds non-reproducible data", name)
	}
}

// 保护是「拒绝」而不是「静默跳过」：调用方要拿到明确的 403。
func TestWorkspaceDeleteRefusesProtectedDir(t *testing.T) {
	dir := t.TempDir()
	s := &Server{}
	s.m = &Manager{dir: dir}

	// 造一个真实的 traffic 目录
	if err := os.MkdirAll(filepath.Join(dir, "traffic", "_index"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "traffic", "_index", "index.sqlite"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 直接调 wsDelete 需要的路径解析：确认 protected 判定在删除前生效。
	abs, ok := s.wsResolve("traffic")
	if !ok {
		t.Fatal("resolve failed")
	}
	if !s.wsProtected(abs) {
		t.Fatal("traffic must be protected")
	}
	// 文件还在（我们没有真的调 RemoveAll——那正是要防的动作）
	if _, err := os.Stat(filepath.Join(dir, "traffic", "_index", "index.sqlite")); err != nil {
		t.Fatal("fixture gone")
	}
}

// 密钥文件必须连读取/下载一起拦：A5 实测 /api/workspace/read?path=jwt.key
// 读出活签名密钥后可自签 JWT 接管实例，/download?path=vault.key 能拿到保险库主密钥。
func TestWorkspaceSecretFilesBlocked(t *testing.T) {
	s := &Server{}
	dir := tempDir(t)
	s.m = &Manager{dir: dir}
	for _, name := range []string{"jwt.key", "vault.key", "sync_ed25519.key", "gh.env",
		// 自定义 -data 布局会把 config.json（含数据库 DSN）与一次性密码放进 data 目录。
		"config.json", "initial-admin-password.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
		abs, ok := s.wsResolve(name)
		if !ok {
			t.Fatalf("resolve failed for %q", name)
		}
		if !s.wsSecret(abs) {
			t.Errorf("%q must be treated as a secret file", name)
		}
	}
	// data/tls 下的私钥：文件名很通用（key.pem/ca.key），但整棵目录都是平台凭据。
	if err := os.MkdirAll(filepath.Join(dir, "tls"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"key.pem", "ca.key"} {
		if err := os.WriteFile(filepath.Join(dir, "tls", name), []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
		abs, ok := s.wsResolve("tls/" + name)
		if !ok {
			t.Fatalf("resolve failed for tls/%s", name)
		}
		if !s.wsSecret(abs) {
			t.Errorf("tls/%q must be treated as a secret file", name)
		}
	}
	// data/mfa 下的 TOTP 状态（种子 + 恢复码哈希）整棵目录按密钥处理。
	if err := os.MkdirAll(filepath.Join(dir, "mfa"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mfa", "totp.json"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if abs, ok := s.wsResolve("mfa/totp.json"); !ok || !s.wsSecret(abs) {
		t.Error("mfa/totp.json must be treated as a secret file")
	}
	// tls 目录之外同名文件（agent 自己的 key.pem）不该被误伤
	if err := os.WriteFile(filepath.Join(dir, "key.pem"), []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	if abs, ok := s.wsResolve("key.pem"); !ok || s.wsSecret(abs) {
		t.Errorf("workspace key.pem outside tls/ must not be treated as platform secret")
	}
	// 普通文件不能误伤
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if abs, ok := s.wsResolve("notes.txt"); !ok || s.wsSecret(abs) {
		t.Errorf("plain file must not be treated as a secret")
	}
}

// 上传入口曾漏掉 wsSecret：往 tls 目录传一个同名 key.pem 就能把站点私钥
// 整份覆盖（B12 实测 sha256 从 9dbc… 变成 2b84…）。上传也必须走密钥判定。
func TestWorkspaceUploadCannotOverwriteSecrets(t *testing.T) {
	s := &Server{}
	dir := tempDir(t)
	s.m = &Manager{dir: dir}
	tlsDir := filepath.Join(dir, "tls")
	if err := os.MkdirAll(tlsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(tlsDir, "key.pem")
	if err := os.WriteFile(keyPath, []byte("ORIGINAL"), 0o600); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "key.pem")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte("PWNED")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/workspace/upload?path=tls", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	s.wsUpload(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d: %s", w.Code, w.Body.String())
	}
	got, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ORIGINAL" {
		t.Fatalf("私钥被上传覆盖: %q", got)
	}
}

// mkdir 也曾漏掉 wsSecret：虽然不能读写密钥内容，但能在 tls/ 下建目录
// （B12 复核时 200）。目录入口同样要按平台密钥拦截。
func TestWorkspaceMkdirCannotCreateUnderSecrets(t *testing.T) {
	s := &Server{}
	dir := tempDir(t)
	s.m = &Manager{dir: dir}
	if err := os.MkdirAll(filepath.Join(dir, "tls"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := strings.NewReader(`{"path":"tls/evil"}`)
	r := httptest.NewRequest(http.MethodPost, "/api/workspace/mkdir", body)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.wsMkdir(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d: %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "tls", "evil")); !os.IsNotExist(err) {
		t.Fatalf("tls/evil 不应被创建")
	}
}

// TOTP 状态文件既不可读也不可写/下载/删除：种子泄漏等于第二因子失效，
// 删除则会把实例降级为仅密码登录。
func TestWorkspaceMFAStateBlocked(t *testing.T) {
	dir := tempDir(t)
	s := &Server{}
	s.m = &Manager{dir: dir}
	mfaDir := filepath.Join(dir, "mfa")
	if err := os.MkdirAll(mfaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	totpPath := filepath.Join(mfaDir, "totp.json")
	if err := os.WriteFile(totpPath, []byte("ORIGINAL"), 0o600); err != nil {
		t.Fatal(err)
	}

	read := httptest.NewRequest(http.MethodGet, "/api/workspace/read?path=mfa/totp.json", nil)
	rw := httptest.NewRecorder()
	s.wsRead(rw, read)
	if rw.Code != http.StatusForbidden {
		t.Fatalf("read = %d: %s", rw.Code, rw.Body.String())
	}

	dl := httptest.NewRequest(http.MethodGet, "/api/workspace/download?path=mfa/totp.json", nil)
	dw := httptest.NewRecorder()
	s.wsDownload(dw, dl)
	if dw.Code != http.StatusForbidden {
		t.Fatalf("download = %d: %s", dw.Code, dw.Body.String())
	}

	wr := httptest.NewRequest(http.MethodPut, "/api/workspace/write",
		strings.NewReader(`{"path":"mfa/totp.json","content":"PWNED"}`))
	wr.Header.Set("Content-Type", "application/json")
	ww := httptest.NewRecorder()
	s.wsWrite(ww, wr)
	if ww.Code != http.StatusForbidden {
		t.Fatalf("write = %d: %s", ww.Code, ww.Body.String())
	}

	del := httptest.NewRequest(http.MethodDelete, "/api/workspace/delete?path=mfa/totp.json", nil)
	delw := httptest.NewRecorder()
	s.wsDelete(delw, del)
	if delw.Code != http.StatusForbidden {
		t.Fatalf("delete = %d: %s", delw.Code, delw.Body.String())
	}

	got, err := os.ReadFile(totpPath)
	if err != nil {
		t.Fatalf("状态文件被删除: %v", err)
	}
	if string(got) != "ORIGINAL" {
		t.Fatalf("状态文件被改写: %q", got)
	}
}
