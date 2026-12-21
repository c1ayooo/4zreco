package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
	"github.com/c1ayooo/4zreco/agent"
	"github.com/c1ayooo/4zreco/db"
	"github.com/c1ayooo/4zreco/execpriv"
)

// 本文件实现自定义工具执行器(docs/自定义工具设计.md)。system=false 的 tools 行按
// kind 分派:command(渲染命令→复用 Bash 底层 run)、script(仅 Python;写临时文件、
// stdin=参数 JSON + env TOOL_*、用配置的解释器)、http(原生请求+可设代理)。这些工具
// 像流量/编排工具一样 seed 不需要(它们本就在 tools 表),经 hostTools 注入、按绑定过滤。

// ---------- 自定义工具 CRUD ----------

type customToolReq struct {
	Key         string          `json:"key"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
	Agents      []string        `json:"agents"`
	Enabled     bool            `json:"enabled"`
	Kind        string          `json:"kind"` // command | script | http
	Exec        json.RawMessage `json:"exec"`
	Deferred    bool            `json:"deferred"`
}

var reToolKey = reAgentKey // 同 agent key 规则:小写字母开头 + 小写字母/数字/下划线

func (s *Server) pgCreateCustomTool(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req customToolReq
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	req.Key = strings.TrimSpace(req.Key)
	if !reToolKey.MatchString(req.Key) {
		writeErr(w, 400, "key 需小写字母开头，仅含小写字母/数字/下划线")
		return
	}
	if req.Kind != "command" && req.Kind != "script" && req.Kind != "http" && req.Kind != "shell" {
		writeErr(w, 400, "kind 需为 command / script / http / shell")
		return
	}
	if req.Kind == "http" && !hasSchemaProps(req.Schema) {
		writeErr(w, 400, "http 工具必须提供参数 JSON Schema(不能留空)")
		return
	}
	if exist, _ := pg.GetTool(req.Key); exist != nil {
		writeErr(w, 409, "该 key 已存在(内置或自定义工具)")
		return
	}
	if err := pg.CreateCustomTool(&db.Tool{
		Key: req.Key, Description: req.Description, Schema: req.Schema, Agents: req.Agents,
		Enabled: req.Enabled, Kind: req.Kind, Exec: req.Exec, Deferred: req.Deferred,
	}); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"key": req.Key})
}

func (s *Server) pgUpdateCustomTool(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	key := r.PathValue("key")
	existing, err := pg.GetTool(key)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if existing == nil || existing.System {
		writeErr(w, 400, "只能编辑自定义工具")
		return
	}
	var req customToolReq
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if req.Kind != "command" && req.Kind != "script" && req.Kind != "http" && req.Kind != "shell" {
		writeErr(w, 400, "kind 需为 command / script / http / shell")
		return
	}
	if req.Kind == "http" && !hasSchemaProps(req.Schema) {
		writeErr(w, 400, "http 工具必须提供参数 JSON Schema(不能留空)")
		return
	}
	if err := pg.UpdateCustomTool(&db.Tool{
		Key: key, Description: req.Description, Schema: req.Schema, Agents: req.Agents,
		Enabled: req.Enabled, Kind: req.Kind, Exec: req.Exec, Deferred: req.Deferred,
	}); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) pgDeleteCustomTool(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	key := r.PathValue("key")
	if err := pg.DeleteCustomTool(key); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": key})
}

// testToolReq is a dry-run request from the editor: run the given (possibly unsaved)
// exec spec with sample params, without persisting the tool. Same executor path as a
// real tool call — it runs arbitrary command/script/http on the server, which the
// custom-tool feature already allows, so no new capability is granted.
type testToolReq struct {
	Kind   string          `json:"kind"` // command | script | http
	Exec   json.RawMessage `json:"exec"`
	Params map[string]any  `json:"params"`
}

// pgTestCustomTool executes an exec spec once and returns its raw output + error
// flag, so the editor can debug a tool before saving it. Per-kind timeouts still
// apply from the exec spec (with defaults); the outer ceiling is a hard backstop.
func (s *Server) pgTestCustomTool(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req testToolReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "无效的请求体")
		return
	}
	params := req.Params
	if params == nil {
		params = map[string]any{}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	tc := &actool.ToolContext{WorkingDir: s.m.dir} // run in the project dir, like a real call
	var res actool.Result
	switch req.Kind {
	case "command":
		res, _ = s.runCommandTool(ctx, req.Exec, params, tc)
	case "script":
		res, _ = s.runScriptTool(ctx, "test", req.Exec, params, tc)
	case "http":
		res, _ = s.runHTTPTool(ctx, req.Exec, params, tc)
	case "shell":
		writeErr(w, 400, "shell 类型工具是 bash 环境声明，无可执行内容")
		return
	default:
		writeErr(w, 400, "未知工具类型: "+req.Kind)
		return
	}
	writeJSON(w, 200, map[string]any{"output": res.Flatten(), "is_error": res.IsError})
}

// ---------- Python 解释器(检测 + 入库 + 覆盖) ----------

const settingPythonInterp = "python_interpreter"

// detectPython finds a python interpreter absolute path (python3 preferred).
func detectPython() string {
	for _, c := range []string{"python3", "python"} {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

// pythonInterpreter resolves the interpreter: user-set > stored auto-detect > live
// detect. "" only when truly none found.
func (s *Server) pythonInterpreter() string {
	if v, ok, _ := s.m.pg.GetSetting(settingPythonInterp); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return detectPython()
}

// seedPythonInterpreter stores the auto-detected interpreter on startup if unset
// (never clobbers a user-set value).
func (s *Server) seedPythonInterpreter() {
	if v, ok, _ := s.m.pg.GetSetting(settingPythonInterp); ok && strings.TrimSpace(v) != "" {
		return
	}
	if p := detectPython(); p != "" {
		_ = s.m.pg.SetSetting(settingPythonInterp, p)
		log.Printf("[custom-tool] 自动检测到 python 解释器: %s", p)
	}
}

// ---------- exec 规格 ----------

type commandExec struct {
	Command   string `json:"command"`
	TimeoutMs int    `json:"timeout_ms"`
}
type scriptExec struct {
	Code      string `json:"code"`
	TimeoutMs int    `json:"timeout_ms"`
}
type httpExec struct {
	Method            string            `json:"method"`
	URL               string            `json:"url"`
	Headers           map[string]string `json:"headers"`
	Body              string            `json:"body"`
	TimeoutMs         int               `json:"timeout_ms"`
	Proxy             string            `json:"proxy"`
	UseRecordingProxy bool              `json:"use_recording_proxy"`
}

func timeoutOr(ms, def int) time.Duration {
	if ms <= 0 {
		return time.Duration(def) * time.Millisecond
	}
	return time.Duration(ms) * time.Millisecond
}

// ---------- 通用工具构造 ----------

// customTools builds CoreTools for every user-defined (system=false) tool row.
// shell-kind tools are environment hints only — they surface in the Bash tool
// description via ToolResolve and do NOT create callable tool entries here.
func (s *Server) customTools() ([]actool.CoreTool, error) {
	rows, err := s.m.pg.ListCustomTools()
	if err != nil {
		return nil, err
	}
	out := make([]actool.CoreTool, 0, len(rows))
	for _, t := range rows {
		if t.Kind == "shell" {
			continue // shell hints are handled by ToolResolve → Bash description
		}
		out = append(out, s.buildCustomTool(t))
	}
	return out, nil
}

// buildCustomTool turns one custom-tool row into a CoreTool. Empty schema → a thin
// {args:string} (薄壳工具), so command/http templates can use {args}.
func (s *Server) buildCustomTool(t *db.Tool) actool.CoreTool {
	schema := ensureSchema(t.Schema)
	key, kind, execRaw := t.Key, t.Kind, t.Exec
	run := func(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
		var params map[string]any
		if len(in) > 0 {
			_ = json.Unmarshal(in, &params)
		}
		if params == nil {
			params = map[string]any{}
		}
		switch kind {
		case "command":
			return s.runCommandTool(ctx, execRaw, params, tc)
		case "script":
			return s.runScriptTool(ctx, key, execRaw, params, tc)
		case "http":
			return s.runHTTPTool(ctx, execRaw, params, tc)
		default:
			return actool.Errorf("未知自定义工具类型: " + kind), nil
		}
	}
	return actool.Build(actool.Spec{
		Name: key, Description: t.Description, Schema: schema,
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: run,
	})
}

// hasSchemaProps reports whether raw is a JSON-Schema object with ≥1 property.
// http tools require an explicit schema (the auto {args} shell can't name the
// {param} placeholders in URL/headers/body), so an empty schema is rejected.
func hasSchemaProps(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return false
	}
	props, _ := m["properties"].(map[string]any)
	return len(props) > 0
}

// ensureSchema returns the tool's schema, or a thin {args:string} when none given.
func ensureSchema(raw json.RawMessage) map[string]any {
	var m map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &m)
	}
	props, _ := m["properties"].(map[string]any)
	if len(props) > 0 {
		return m
	}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"args": map[string]any{"type": "string", "description": "命令/参数(自由文本)"},
		},
	}
}

// ---------- command:渲染命令 → 复用 Bash 底层 run ----------

func (s *Server) runCommandTool(ctx context.Context, execRaw json.RawMessage, params map[string]any, tc *actool.ToolContext) (actool.Result, error) {
	var spec commandExec
	_ = json.Unmarshal(execRaw, &spec)
	if strings.TrimSpace(spec.Command) == "" {
		return actool.Errorf("command 为空"), nil
	}
	cmd := renderTemplate(spec.Command, params, shellQuote)
	// 子进程闸(ARTEX 对照下放计划,默认关闭):ZRECO_EXEC_DROP=1 或设置了
	// ZRECO_EXEC_LANDLOCK 时,把渲染后的命令包成
	//   '<self>' __exec-wrap -- bash -c '<cmd>'
	// 由 main.go 的 exec-wrap 分支施加 Landlock 白名单(含工作目录继承)与降权后
	// 再 exec 真正的命令。命令工具经 norma Bash 运行,外层 norma bash 仍以服务端
	// 身份运行(SDK 无 shell 路径覆盖点,bash 本体的降权未随本子集落地)。
	if wrapped := execpriv.WrapShellCommand(cmd); wrapped != "" {
		cmd = wrapped
	}
	// 复用 Bash 也在用的底层 run(经 Bash CoreTool.Call):自动继承安全 floor/超时/
	// 代理 env/输出溢出。工具与 Bash 平级、共用底层,不经过 Bash 这个工具让模型调。
	// 安全 floor 正则作用于包装后的整条命令文本,内层命令原样嵌入,仍然命中。
	bashIn, _ := json.Marshal(map[string]any{"command": cmd})
	if spec.TimeoutMs > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeoutOr(spec.TimeoutMs, 120000))
		defer cancel()
	}
	return actool.NewBash().Call(ctx, bashIn, tc)
}

// ---------- script(仅 Python):临时文件 + stdin JSON + env ----------

func (s *Server) runScriptTool(ctx context.Context, key string, execRaw json.RawMessage, params map[string]any, tc *actool.ToolContext) (actool.Result, error) {
	var spec scriptExec
	_ = json.Unmarshal(execRaw, &spec)
	if strings.TrimSpace(spec.Code) == "" {
		return actool.Errorf("script code 为空"), nil
	}
	interp := s.pythonInterpreter()
	if interp == "" {
		return actool.Errorf("未配置且未检测到 python 解释器(在系统配置里设置)"), nil
	}
	workDir := s.m.dir
	var sessionEnv []string
	if tc != nil {
		if tc.WorkingDir != "" {
			workDir = tc.WorkingDir
		}
		sessionEnv = tc.Env
	}
	body, err := execPython(ctx, interp, key, spec.Code, params, workDir, sessionEnv, timeoutOr(spec.TimeoutMs, 120000))
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	return actool.Text(actool.Capture(tc, body)), nil
}

// execPython writes the code to a temp .py under workDir/.tools, runs it via interp
// with the params JSON on stdin + scalar params mirrored to TOOL_<NAME> env, and
// returns combined stdout+stderr (with a timeout/exit note). Standalone + testable.
func execPython(ctx context.Context, interp, key, code string, params map[string]any, workDir string, sessionEnv []string, timeout time.Duration) (string, error) {
	toolsDir := filepath.Join(workDir, ".tools")
	if err := os.MkdirAll(toolsDir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(toolsDir, key+"-*.py")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.WriteString(code); err != nil {
		f.Close()
		return "", err
	}
	f.Close()

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c := exec.CommandContext(runCtx, interp, tmp)
	c.Dir = workDir
	c.Env = append(os.Environ(), sessionEnv...) // 会话代理 env
	for k, v := range params {                  // 标量参数镜像成 TOOL_<NAME>
		if sv, ok := scalarStr(v); ok {
			c.Env = append(c.Env, "TOOL_"+strings.ToUpper(k)+"="+sv)
		}
	}
	pj, _ := json.Marshal(params)
	c.Stdin = bytes.NewReader(pj) // 参数 JSON 走 stdin
	// script 执行器是本仓库自己 exec 的点:降权开关开启且服务端为 root 时给子进程
	// 挂 SysProcAttr.Credential;降权在进程创建层失败(setuid 被容器限制等)时记
	// 日志并按当前身份重试一次,不阻断工具调用(execpriv.RunCombined)。
	out, err := execpriv.RunCombined(c)
	body := string(out)
	if runCtx.Err() == context.DeadlineExceeded {
		body += "\n... [超时终止] ..."
	} else if err != nil {
		body += "\n[exit: " + err.Error() + "]"
	}
	return body, nil
}

// ---------- http:原生请求 + 代理 ----------

func (s *Server) runHTTPTool(ctx context.Context, execRaw json.RawMessage, params map[string]any, tc *actool.ToolContext) (actool.Result, error) {
	var spec httpExec
	_ = json.Unmarshal(execRaw, &spec)
	method := strings.ToUpper(strings.TrimSpace(spec.Method))
	if method == "" {
		method = "GET"
	}
	rawURL := renderTemplate(spec.URL, params, identity)
	if strings.TrimSpace(rawURL) == "" {
		return actool.Errorf("http url 为空"), nil
	}
	// 出站闸（审查 medium）：发送前过硬禁达名单（IP 字面量）与任务范围。task
	// 上下文来自 run ctx 的 RunInfo（worker/planner 的 run 都带）；运营者编辑器
	// dry-run 与 chat 会话没有 taskID，只过硬禁达名单。域名的解析级判定由下方
	// 直连拨号闸承担（与 agent/tools_http.go 同一口径）。
	if msg := s.customHTTPEgressError(ctx, rawURL); msg != "" {
		return actool.Errorf(msg), nil
	}
	var bodyReader io.Reader
	if spec.Body != "" {
		bodyReader = strings.NewReader(renderTemplate(spec.Body, params, identity))
	}
	runCtx, cancel := context.WithTimeout(ctx, timeoutOr(spec.TimeoutMs, 30000))
	defer cancel()
	req, err := http.NewRequestWithContext(runCtx, method, rawURL, bodyReader)
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	for k, v := range spec.Headers {
		req.Header.Set(k, renderTemplate(v, params, identity))
	}
	client := &http.Client{Timeout: timeoutOr(spec.TimeoutMs, 30000)}
	// 每一跳重定向都重新过出站闸并跟随新目标（同 agent/tools_http.go：一个 302
	// 不能把请求带出硬禁达名单或授权边界）。
	var dialMu sync.Mutex
	dialTarget := rawURL
	setDialTarget := func(u string) {
		dialMu.Lock()
		dialTarget = u
		dialMu.Unlock()
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if msg := s.customHTTPEgressError(req.Context(), req.URL.String()); msg != "" {
			return fmt.Errorf("%s", msg)
		}
		setDialTarget(req.URL.String())
		return nil
	}
	tr := s.httpProxyTransport(spec)
	if tr == nil {
		// 没有显式代理配置时走平台出口，而不是从平台真实 IP 直连目标。
		tr = s.platformProxyTransport()
	}
	// 直连拨号闸（口径同 agent/tools_http.go scopedDialContext）：逐 IP 过硬禁
	// 达名单与任务范围，只拨「判定时比对过的地址」（防 DNS rebinding）。走任何
	// 代理（显式代理/平台代理/环境变量代理）时不装——那时 DialContext 收到的是
	// 代理地址而非目标，目标侧判定由代理链承担。
	if (tr == nil || tr.Proxy == nil) && !customToolEnvProxyPresent() {
		if tr == nil {
			if base, ok := http.DefaultTransport.(*http.Transport); ok {
				tr = base.Clone()
			} else {
				tr = &http.Transport{}
			}
		}
		dialHostAllowed := func(dctx context.Context) bool {
			dialMu.Lock()
			cur := dialTarget
			dialMu.Unlock()
			host := ""
			if u, perr := url.Parse(strings.TrimSpace(cur)); perr == nil {
				host = u.Hostname()
			}
			return host != "" && s.customToolScopeHostError(dctx, host) == ""
		}
		tr.DialContext = func(dctx context.Context, network, addr string) (net.Conn, error) {
			return s.customToolScopedDialContext(dctx, network, addr, dialHostAllowed)
		}
	}
	if tr != nil {
		client.Transport = tr
	}
	resp, err := client.Do(req)
	if err != nil {
		return actool.Errorf("请求失败: " + err.Error()), nil
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	out := map[string]any{"status": resp.StatusCode, "body": string(respBody)}
	b, _ := json.Marshal(out)
	return actool.Text(actool.Capture(tc, string(b))), nil
}

// ---------- http 出站闸（审查 medium，自定义 http 工具）----------

// customToolNeverEgressIP 硬禁达地址——同源复制自 agent/tools_http.go 的
// neverEgressIP（ARTEX 对照下放计划二期，参照 ARTEX sandbox/never.go；agent 包
// 未导出，server 侧复制并注明，口径保持一致）：未指定/链路本地（含云元数据
// 169.254.169.254）/组播一律拒绝，任何 scope 都打不开——它们只可能是本机或宿主
// 基础设施，不会是授权测试目标。回环不进硬名单：内网测试里「127.0.0.1 上的目标
// 应用」是合法目标，走普通范围判定。
func customToolNeverEgressIP(a netip.Addr) bool {
	if !a.IsValid() {
		return true
	}
	a = a.Unmap()
	if a.IsUnspecified() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() || a.IsMulticast() {
		return true
	}
	for _, p := range customToolNeverEgressCIDRs {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// customToolNeverEgressCIDRs 是链路本地段之外的云元数据别名地址（同源同上）。
var customToolNeverEgressCIDRs = []netip.Prefix{
	netip.MustParsePrefix("168.63.129.16/32"),   // Azure IMDS
	netip.MustParsePrefix("100.100.100.200/32"), // Alibaba Cloud IMDS
	netip.MustParsePrefix("fd00:ec2::254/128"),  // AWS IMDS v6
	netip.MustParsePrefix("fd20:ce::254/128"),   // Alibaba Cloud IMDS v6
}

// customHTTPEgressError 在请求发出前对目标做出站判定，返回空串=放行。覆盖面：
//   - IP 字面量目标：过硬禁达名单（无 DNS，直接判）；
//   - 有 task 上下文（agent.RunInfoFrom(ctx).TaskID>0）：对主机名做 targetScopeError
//     等价的范围硬检查（查询失败 fail-closed）；
//   - 无 task 上下文（运营者 dry-run、chat 会话）：只有硬禁达名单，不判范围。
//
// 域名目标的解析级判定在直连场景由 customToolScopedDialContext 在拨号时承担；
// 走代理时目标侧判定由代理链承担（与 agent 工具的既有口径一致）。
func (s *Server) customHTTPEgressError(ctx context.Context, rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return ""
	}
	host := u.Hostname()
	if ip, perr := netip.ParseAddr(host); perr == nil {
		if customToolNeverEgressIP(ip) {
			s.noteCustomToolViolation(ctx, db.ScopeViolationEgress, host, "自定义 http 工具目标为保留地址，请求未发出")
			return fmt.Sprintf("[egress_blocked] 目标地址 %s 是本机/基础设施保留地址（元数据、链路本地等），不允许作为出站目标", host)
		}
	}
	return s.customToolScopeHostError(ctx, host)
}

// customToolScopeHostError 对目标主机名做任务范围硬检查（targetScopeError 等价
// 口径，参照 agent/tools_http.go）：查询失败 fail-closed；无范围基线的存量任务
// （hasScope=false）按未配置放行。
func (s *Server) customToolScopeHostError(ctx context.Context, hostname string) string {
	taskID := agent.RunInfoFrom(ctx).TaskID
	if taskID <= 0 || s.m == nil || s.m.pg == nil || hostname == "" {
		return ""
	}
	allowed, hasScope, err := s.m.pg.Assets().ScopeAllowsHost(taskID, hostname)
	if err != nil {
		s.noteCustomToolViolation(ctx, db.ScopeViolationHTTP, hostname, "自定义 http 工具目标 scope 读取失败，请求未发出")
		return fmt.Sprintf("[scope_blocked] 无法校验目标 %s 是否在授权范围内：请求未发出。范围读取失败按范围外处理，请稍后重试，不要绕过。", hostname)
	}
	if !hasScope || allowed {
		return ""
	}
	s.noteCustomToolViolation(ctx, db.ScopeViolationHTTP, hostname, "自定义 http 工具目标不在本任务已批准范围，请求未发出")
	return fmt.Sprintf("[scope_blocked] 目标 %s 不在本任务 scope 内：请求未发出。若确属目标，请先由运营者把该主机加入本任务范围，再重试。", hostname)
}

// customToolScopeIPError 对解析出的单个 IP 做任务范围判定（scopeBlockedIPMsg
// 等价口径）：无范围基线（hasScope=false）保持兼容放行；查询失败 fail-closed。
func (s *Server) customToolScopeIPError(ctx context.Context, ip netip.Addr) string {
	taskID := agent.RunInfoFrom(ctx).TaskID
	if taskID <= 0 || s.m == nil || s.m.pg == nil || !ip.IsValid() {
		return ""
	}
	allowed, hasScope, err := s.m.pg.Assets().ScopeAllowsHost(taskID, ip.String())
	if err != nil {
		s.noteCustomToolViolation(ctx, db.ScopeViolationHTTP, ip.String(), "自定义 http 工具目标 scope 读取失败，连接未建立")
		return fmt.Sprintf("[scope_blocked] 无法校验解析地址 %s 是否在授权范围内：连接未建立。", ip)
	}
	if !hasScope || allowed {
		return ""
	}
	s.noteCustomToolViolation(ctx, db.ScopeViolationHTTP, ip.String(), "自定义 http 工具解析地址不在本任务已批准范围，连接未建立")
	return fmt.Sprintf("[scope_blocked] 目标域名解析到 %s，不在本任务 scope 内：连接未建立。若确属目标，请先把该地址/网段加入范围再重试。", ip)
}

// noteCustomToolViolation 越界记账（best-effort，不阻断拦截本身；无 task 上下文
// 时无处记账，直接跳过）。
func (s *Server) noteCustomToolViolation(ctx context.Context, kind, target, detail string) {
	taskID := agent.RunInfoFrom(ctx).TaskID
	if taskID <= 0 || s.m == nil || s.m.pg == nil || target == "" {
		return
	}
	s.m.pg.Assets().RecordScopeViolationBestEffort(taskID, kind, target, 0, detail)
}

// customToolScopedDialContext 直连拨号闸——同源复制自 agent/tools_http.go 的
// scopedDialContext（server 侧复制并注明，口径保持一致）：先解析、逐 IP 过硬禁
// 达名单与任务范围判定，只拨「判定时比对过的地址」——校验的主机名与实际连接 IP
// 之间的缝隙（DNS rebinding）就此关上。IP 不在范围时若「当前校验中的主机名」
// 本身在范围内（dialHostAllowed），按覆盖语义放行该 IP（授权覆盖名字，连接钉在
// 比对过的地址）。
func (s *Server) customToolScopedDialContext(ctx context.Context, network, addr string, dialHostAllowed func(context.Context) bool) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if ip, perr := netip.ParseAddr(host); perr == nil {
		// IP 字面量：无需解析，直接判定。
		if customToolNeverEgressIP(ip) {
			s.noteCustomToolViolation(ctx, db.ScopeViolationEgress, ip.String(), "自定义 http 工具直连目标为保留地址，连接未建立")
			return nil, fmt.Errorf("[egress_blocked] 目标地址 %s 是本机/基础设施保留地址（元数据、链路本地等），不允许作为出站目标", ip)
		}
		if msg := s.customToolScopeIPError(ctx, ip); msg != "" && !dialHostAllowed(ctx) {
			return nil, fmt.Errorf("%s", msg)
		}
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	ips, rerr := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if rerr != nil {
		return nil, fmt.Errorf("DNS 解析失败 %s: %w", host, rerr)
	}
	var allowed []netip.Addr
	for _, ip := range ips {
		if customToolNeverEgressIP(ip) {
			s.noteCustomToolViolation(ctx, db.ScopeViolationEgress, host, "自定义 http 工具直连域名解析到保留地址，连接未建立")
			return nil, fmt.Errorf("[egress_blocked] %s 解析到保留地址（元数据、链路本地等），不允许作为出站目标", host)
		}
		if msg := s.customToolScopeIPError(ctx, ip); msg != "" && !dialHostAllowed(ctx) {
			return nil, fmt.Errorf("%s", msg)
		}
		allowed = append(allowed, ip)
	}
	if len(allowed) == 0 {
		return nil, fmt.Errorf("DNS 解析 %s 没有可用地址", host)
	}
	var lastErr error
	for _, ip := range allowed {
		conn, derr := (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	return nil, lastErr
}

// customToolEnvProxyPresent 报告环境里是否配置了 HTTP(S)_PROXY（标准变量，非项目
// 前缀；同源复制自 agent/tools_http.go envProxyConfigured）。NO_PROXY 的逐主机
// 语义无法静态判定，所以只要配置了任一代理变量就不装拨号闸。
func customToolEnvProxyPresent() bool {
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy"} {
		if strings.TrimSpace(os.Getenv(k)) != "" {
			return true
		}
	}
	return false
}

// platformProxyTransport returns the platform's default egress path: the
// recording proxy while traffic capture is on, else the proxy pool or a
// configured global proxy. Nil means no egress proxy is configured (direct) —
// or the Server carries no manager (tests).
func (s *Server) platformProxyTransport() *http.Transport {
	if s.m == nil {
		return nil
	}
	return proxyTransport(s.m.ProxyAddr(), s.m.ProxyCACert())
}

// httpProxyTransport builds a Transport for the http tool's explicit proxy
// config, or nil when the tool sets none. use_recording_proxy forces the
// recording proxy (and trusts its CA); an explicit proxy URL is used as given.
func (s *Server) httpProxyTransport(spec httpExec) *http.Transport {
	if spec.UseRecordingProxy && s.m != nil {
		if addr := s.m.ProxyAddr(); addr != "" {
			return proxyTransport(addr, s.m.ProxyCACert())
		}
	}
	if p := strings.TrimSpace(spec.Proxy); p != "" {
		return proxyTransport(p, "")
	}
	return nil
}

// proxyTransport routes requests through addr, accepting both "host:port" and
// "scheme://host:port" spellings. caFile is trusted when the proxy re-signs TLS
// (recording MITM). Nil when addr is empty or unusable.
func proxyTransport(addr, caFile string) *http.Transport {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil
	}
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	pu, err := url.Parse(addr)
	if err != nil || pu.Host == "" {
		return nil
	}
	tr := &http.Transport{Proxy: http.ProxyURL(pu)}
	if caFile != "" {
		if pem, err := os.ReadFile(caFile); err == nil {
			pool := x509.NewCertPool()
			if pool.AppendCertsFromPEM(pem) {
				tr.TLSClientConfig = &tls.Config{RootCAs: pool}
			}
		}
	}
	return tr
}

// ---------- helpers ----------

func identity(s string) string { return s }

// shellQuote single-quotes a value for safe shell interpolation.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// renderTemplate replaces {name} placeholders with each param's rendered value.
func renderTemplate(tmpl string, params map[string]any, quote func(string) string) string {
	out := tmpl
	for k, v := range params {
		out = strings.ReplaceAll(out, "{"+k+"}", quote(valToStr(v)))
	}
	return out
}

// valToStr renders a param value: scalars as-is, arrays/objects as compact JSON.
func valToStr(v any) string {
	if sv, ok := scalarStr(v); ok {
		return sv
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// scalarStr returns (string, true) for scalar values, ("", false) for arrays/objects.
func scalarStr(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case bool:
		return fmt.Sprintf("%t", x), true
	case float64:
		if x == float64(int64(x)) {
			return fmt.Sprintf("%d", int64(x)), true
		}
		return fmt.Sprintf("%g", x), true
	case nil:
		return "", true
	default:
		return "", false
	}
}
