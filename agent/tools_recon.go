package agent

// 4zrecon 工具：fingerprint_match / select_poc / hunt_brief。
//
// 引擎由 server 在模板仓同步/重载后经包级注入（SetReconEngine）——
// 与 vulnintel 工具同一形态：nil = 模板尚未同步，返回可操作提示而不是 panic。
// 模板内容（POC/KB/指纹 evidence）属于外部数据，输出按常规不可信边界包裹。

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/c1ayooo/4zrecon/brief"
	"github.com/c1ayooo/4zrecon/finger"
	"github.com/c1ayooo/4zrecon/poc"
)

var (
	reconEngineMu sync.RWMutex
	reconEngine   *brief.Engine
)

// SetReconEngine 注入当前 4zrecon 引擎（nil 表示模板尚未同步/加载失败）。
func SetReconEngine(e *brief.Engine) {
	reconEngineMu.Lock()
	reconEngine = e
	reconEngineMu.Unlock()
}

func currentReconEngine() *brief.Engine {
	reconEngineMu.RLock()
	defer reconEngineMu.RUnlock()
	return reconEngine
}

const reconUnavailable = "4zrecon 模板尚未同步或加载失败：请等待后台同步（或到 系统→漏洞情报 点「立即同步」），" +
	"确认模板仓 c1ayooo/4zrecon-template 可访问后再试。"

// reconObsArgs 是观测类工具共用入参。
type reconObsArgs struct {
	URL        string `json:"url"`
	Headers    string `json:"headers"`
	HeaderText string `json:"header_text"`
	Body       string `json:"body"`
	Server     string `json:"server"`
	Title      string `json:"title"`
	Banner     string `json:"banner"`
	Cookie     string `json:"cookie"`
	Cert       string `json:"cert"`
	IconMD5    string `json:"icon_md5"`
	IconHash   string `json:"icon_hash"`
	Status     int    `json:"status"`
	Port       int    `json:"port"`
	Finger     string `json:"finger"`
	Version    string `json:"version"`
	Product    string `json:"product"`
	Vendor     string `json:"vendor"`
	Mode       string `json:"mode"`
	Limit      int    `json:"limit"`
}

// observation 从入参构造观测；没有任何可匹配字段时返回 nil。
func (a *reconObsArgs) observation() *finger.Observation {
	headers := strings.TrimSpace(a.HeaderText)
	if headers == "" {
		headers = strings.TrimSpace(a.Headers)
	}
	if a.URL == "" && headers == "" && a.Body == "" && a.Server == "" && a.Title == "" &&
		a.Banner == "" && a.Cookie == "" && a.Cert == "" && a.IconMD5 == "" && a.IconHash == "" && a.Status == 0 {
		return nil
	}
	obs := &finger.Observation{
		URL: a.URL, HeaderText: headers, Body: a.Body, Server: a.Server,
		Title: a.Title, Banner: a.Banner, Cookie: a.Cookie, Cert: a.Cert,
		IconMD5: a.IconMD5, IconHash: a.IconHash, Status: a.Status, Port: a.Port,
	}
	if obs.Banner == "" && obs.HeaderText != "" && obs.Status != 0 {
		obs.Banner = fmt.Sprintf("%d OK\r\n%s", obs.Status, obs.HeaderText)
	}
	if obs.Server == "" && obs.HeaderText != "" {
		// 从响应头原文里补 Server（DSL 的 server= 字段需要）。
		for _, line := range strings.Split(obs.HeaderText, "\n") {
			kv := strings.SplitN(strings.TrimSpace(line), ":", 2)
			if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "server") {
				obs.Server = strings.TrimSpace(kv[1])
				break
			}
		}
	}
	return obs
}

func obsSchemaProps() map[string]any {
	return map[string]any{
		"url":         str("目标 URL（可选，信息记录用）"),
		"headers":     str("HTTP 响应头原文（可选；与 header_text 同义）"),
		"header_text": str("HTTP 响应头原文（可选，\\r\\n 分隔）"),
		"body":        str("HTTP 响应体片段（可选；给关键片段即可，不必全文）"),
		"server":      str("Server 头值（可选）"),
		"title":       str("页面标题（可选）"),
		"banner":      str("TCP banner 或状态行+响应头（可选，socket 指纹用）"),
		"cookie":      str("Set-Cookie 拼接（可选）"),
		"cert":        str("TLS 证书文本（可选）"),
		"icon_md5":    str("favicon md5 hex（可选）"),
		"icon_hash":   str("favicon mmh3 带符号十进制（可选）"),
		"status":      intp("HTTP 状态码（可选）"),
		"port":        intp("端口（可选）"),
	}
}

// fingerprintMatch 对响应观测做被动指纹匹配。
func (t *ToolSet) fingerprintMatch() actool.CoreTool {
	props := obsSchemaProps()
	return readTool(
		"fingerprint_match",
		"对一次 HTTP 响应/TCP banner 观测做【被动指纹匹配】：返回命中的组件/框架/设备指纹及版本号"+
			"（规则来自模板仓的 fingers/：regexps 规则 + dddd/seed DSL）。"+
			"把 http_probe / curl / 流量里已拿到的 headers/body/banner 片段传进来即可（不会自己发请求）。"+
			"命中后下一步：用 select_poc 或 hunt_brief 找对应验证模板与打法；把确认的指纹记进资产/事实。",
		obj(props),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			eng := currentReconEngine()
			if eng == nil {
				return actool.Errorf(reconUnavailable), nil
			}
			var a reconObsArgs
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("参数解析失败: " + err.Error()), nil
			}
			obs := a.observation()
			if obs == nil {
				return actool.Errorf("至少提供 headers/body/banner/server/title/url/icon 等观测字段之一"), nil
			}
			matches := eng.Fingerprint(obs)
			if len(matches) == 0 {
				return jsonResult(map[string]any{
					"count": 0,
					"note":  "未命中任何指纹：可能供的观测片段不足，或该组件指纹规则缺失（可补充 headers/body 片段重试）；不代表组件无已知漏洞",
				})
			}
			if len(matches) > 40 {
				matches = matches[:40]
			}
			type mOut struct {
				Name     string   `json:"name"`
				Version  string   `json:"version,omitempty"`
				Category string   `json:"category,omitempty"`
				Protocol string   `json:"protocol,omitempty"`
				Focus    bool     `json:"focus,omitempty"`
				Tags     []string `json:"tags,omitempty"`
				Vuln     string   `json:"vuln,omitempty"`
				Evidence string   `json:"evidence,omitempty"`
				Source   string   `json:"source,omitempty"`
			}
			out := make([]mOut, 0, len(matches))
			for _, m := range matches {
				out = append(out, mOut{m.Name, m.Version, m.Category, m.Protocol, m.Focus, m.Tags, m.Vuln, m.Evidence, m.Source})
			}
			return jsonResult(map[string]any{
				"count":   len(out),
				"matches": out,
				"note":    "命中指纹带 version 时可直接传给 select_poc/hunt_brief 做版本过滤与 CVE 排序",
			})
		},
	)
}

// selectPoc 按指纹/组件/CVE 选 POC 模板（三层绑定：显式 finger > CPE > CVE）。
func (t *ToolSet) selectPoc() actool.CoreTool {
	return readTool(
		"select_poc",
		"从模板仓的 POC 库选出【最值得先跑的验证模板】：支持按指纹名（finger）、组件"+
			"（product/vendor，可带 version）或 CVE 号查询；排序权重 显式 finger > CPE 绑定 > CVE 命中，"+
			"同层内 版本区间命中 > KEV > EPSS > CVSS > 已人工验证。mode=detect（默认）优先低风险识别模板"+
			"（识别版本/面板/暴露面），确认组件后再用 mode=exploit 取利用型模板。"+
			"返回模板 id/路径/标签/CVE/匹配依据；执行仍用 scan_with_nuclei 组命令交 Bash（模板仓内路径是相对路径）。",
		obj(map[string]any{
			"finger":  str("指纹名（fingerprint_match 返回的 name；推荐传）"),
			"version": str("组件版本（可选，如 7.0.79；用于版本区间排序）"),
			"product": str("组件/product 名（可选，如 tomcat / nginx）"),
			"vendor":  str("厂商名（可选，如 apache）"),
			"cve_id":  str("CVE 编号（可选，可逗号分隔多个）"),
			"mode":    str("detect（默认，低风险识别优先）/ exploit（利用型优先）/ all"),
			"limit":   intp("返回条数上限（默认 10，最大 30）"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Finger  string `json:"finger"`
				Version string `json:"version"`
				Product string `json:"product"`
				Vendor  string `json:"vendor"`
				CVEID   string `json:"cve_id"`
				Mode    string `json:"mode"`
				Limit   int    `json:"limit"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("参数解析失败: " + err.Error()), nil
			}
			// 软闸（指纹→知识→POC 先决顺序）：三参全空说明还没识别组件就想要 POC，
			// 与其让空查询跑一遍返回无从下手的空结果，不如先把模型引回
			// fingerprint_match。任一非空照常放行——product 直查是合理路径。
			// mode/limit 不参与判断。
			finger := strings.TrimSpace(a.Finger)
			product := strings.TrimSpace(a.Product)
			cveID := strings.TrimSpace(a.CVEID)
			if finger == "" && product == "" && cveID == "" {
				return actool.Errorf("缺少查询上下文：select_poc 至少需要 finger / product / cve_id 之一。" +
					"先用 fingerprint_match 识别组件，拿指纹名/版本后再来选 POC；" +
					"已知组件可按 product/vendor 直查，已知漏洞编号可按 cve_id 直查。"), nil
			}
			eng := currentReconEngine()
			if eng == nil {
				return actool.Errorf(reconUnavailable), nil
			}
			q := poc.Query{Mode: strings.TrimSpace(a.Mode), Limit: a.Limit}
			if q.Mode == "" {
				q.Mode = "detect"
			}
			if q.Limit <= 0 {
				q.Limit = 10
			}
			if q.Limit > 30 {
				q.Limit = 30
			}
			if finger != "" {
				q.Fingers = append(q.Fingers, poc.FingerHit{Name: finger, Version: strings.TrimSpace(a.Version)})
				// 指纹→组件映射：SelectWithIntel 只对 q.Products 查询宿主漏洞情报
				// （KEV/EPSS/CVSS 富化），finger-only 查询若不映射就永远拿不到这些
				// 元数据。别名表与 hunt_brief 用的是同一份映射。
				for _, cpe := range eng.Aliases.CPEs(finger) {
					if cpe.Product == "" {
						continue
					}
					q.Products = append(q.Products, poc.ProductHit{
						Vendor: cpe.Vendor, Product: cpe.Product, Version: strings.TrimSpace(a.Version),
					})
				}
			}
			if product != "" {
				q.Products = append(q.Products, poc.ProductHit{
					Vendor: strings.TrimSpace(a.Vendor), Product: product, Version: strings.TrimSpace(a.Version),
				})
			}
			if cveID != "" {
				for _, id := range strings.Split(cveID, ",") {
					if id = strings.TrimSpace(id); id != "" {
						q.CVEIDs = append(q.CVEIDs, id)
					}
				}
			}
			// 兜底守卫：cve_id 全是空白/逗号时软闸会被 trimmed 非空放过去，
			// 但拼出来的查询仍为空——别把空查询丢给引擎。
			if len(q.Fingers) == 0 && len(q.Products) == 0 && len(q.CVEIDs) == 0 {
				return actool.Errorf("至少提供 finger / product / cve_id 之一"), nil
			}
			sel, err := eng.SelectWithIntel(ctx, q)
			if err != nil {
				return actool.Errorf("选择 POC 失败: " + err.Error()), nil
			}
			if len(sel) == 0 {
				return jsonResult(map[string]any{
					"count": 0,
					"note":  "没有候选模板：该指纹/组件暂无绑定 POC，或 CVE 未收录模板；可用 search_vulns 查情报再用 scan_with_nuclei(cve_id) 或手工验证",
				})
			}
			type sOut struct {
				ID         string   `json:"id"`
				Name       string   `json:"name,omitempty"`
				Severity   string   `json:"severity"`
				Tags       []string `json:"tags,omitempty"`
				CVEs       []string `json:"cves,omitempty"`
				Fingers    []string `json:"fingers,omitempty"`
				Path       string   `json:"path"`
				MatchedBy  string   `json:"matched_by"`
				Confidence string   `json:"confidence"`
				Score      float64  `json:"score"`
				Reason     string   `json:"reason,omitempty"`
				RunHint    string   `json:"run_hint"`
			}
			out := make([]sOut, 0, len(sel))
			for _, s := range sel {
				tp := s.Template
				out = append(out, sOut{
					ID: tp.ID, Name: tp.Name, Severity: tp.Severity, Tags: tp.Tags,
					CVEs: tp.CVEs, Fingers: tp.Fingers, Path: tp.Path,
					MatchedBy: s.MatchedBy, Confidence: s.Confidence, Score: s.Score, Reason: s.Reason,
					RunHint: tp.RunHint("<target>"),
				})
			}
			return jsonResult(map[string]any{
				"count": len(out),
				"mode":  q.Mode,
				"pocs":  out,
				"note":  "模板 Path 相对模板仓根；mode=detect 先跑低风险识别，确认后再 mode=exploit；模板执行经 scan_with_nuclei/Bash（审批与录制照常）",
			})
		},
	)
}

// huntBrief 一次调用出完整狩猎简报：指纹 → 组件 → CVE → POC → 知识 → skills。
func (t *ToolSet) huntBrief() actool.CoreTool {
	props := obsSchemaProps()
	props["finger"] = str("指纹名（可选；已有 fingerprint_match 结果时直接传，跳过观测匹配）")
	props["version"] = str("组件版本（可选）")
	props["product"] = str("组件/product 名（可选）")
	props["vendor"] = str("厂商名（可选）")
	props["mode"] = str("detect（默认）/ exploit / all")
	props["limit"] = intp("POC 候选上限（默认 10，最大 30）")
	return readTool(
		"hunt_brief",
		"【一次调用出狩猎简报】把「指纹识别 → 相关 CVE → 推荐 POC 模板 → 知识库打法 → 方法论 skill」串起来："+
			"传响应观测片段（headers/body/banner）或已识别的指纹/组件，返回 命中指纹、相关漏洞（KEV/EPSS/版本区间排序）、"+
			"推荐模板（带 path 与匹配依据）、知识条目与 skills。适合扫到组件后决定「先验证什么」时用；"+
			"需要单条漏洞详情仍用 get_vuln，现成 PoC 仓库用 get_poc，方法论正文用 kb_get。",
		obj(props),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			eng := currentReconEngine()
			if eng == nil {
				return actool.Errorf(reconUnavailable), nil
			}
			var a reconObsArgs
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("参数解析失败: " + err.Error()), nil
			}
			mode := strings.TrimSpace(a.Mode)
			if mode == "" {
				mode = "detect"
			}
			limit := a.Limit
			if limit <= 0 {
				limit = 10
			}
			if limit > 30 {
				limit = 30
			}
			input := brief.Input{Observation: a.observation(), Mode: mode, Limit: limit}
			if f := strings.TrimSpace(a.Finger); f != "" {
				input.Fingers = append(input.Fingers, poc.FingerHit{Name: f, Version: strings.TrimSpace(a.Version)})
			}
			if p := strings.TrimSpace(a.Product); p != "" {
				input.Products = append(input.Products, poc.ProductHit{
					Vendor: strings.TrimSpace(a.Vendor), Product: p, Version: strings.TrimSpace(a.Version),
				})
			}
			if input.Observation == nil && len(input.Fingers) == 0 && len(input.Products) == 0 {
				return actool.Errorf("至少提供观测字段（headers/body/banner 等）或 finger/product 之一"), nil
			}
			res, err := eng.Brief(ctx, input)
			if err != nil {
				return actool.Errorf("生成简报失败: " + err.Error()), nil
			}
			type matchOut struct {
				Name    string `json:"name"`
				Version string `json:"version,omitempty"`
				Focus   bool   `json:"focus,omitempty"`
				Vuln    string `json:"vuln,omitempty"`
				Source  string `json:"source,omitempty"`
			}
			matches := make([]matchOut, 0, len(res.FingerMatches))
			for i, m := range res.FingerMatches {
				if i >= 10 {
					break
				}
				matches = append(matches, matchOut{m.Name, m.Version, m.Focus, m.Vuln, m.Source})
			}
			type vulnOut struct {
				CVEID    string   `json:"cve_id"`
				Severity string   `json:"severity"`
				CVSS     *float64 `json:"cvss_score,omitempty"`
				KEV      bool     `json:"kev,omitempty"`
				EPSS     *float64 `json:"epss,omitempty"`
				InRange  *bool    `json:"version_in_range,omitempty"`
				Title    string   `json:"title,omitempty"`
				CWEs     []string `json:"cwes,omitempty"`
			}
			vulns := make([]vulnOut, 0, len(res.Vulns))
			for i, v := range res.Vulns {
				if i >= 10 {
					break
				}
				vulns = append(vulns, vulnOut{v.CVEID, v.Severity, v.Score, v.KEV, v.EPSS, v.VersionInRange, v.Title, v.Cwes})
			}
			type pocOut struct {
				ID         string  `json:"id"`
				Severity   string  `json:"severity"`
				Path       string  `json:"path"`
				MatchedBy  string  `json:"matched_by"`
				Confidence string  `json:"confidence"`
				Score      float64 `json:"score"`
				Reason     string  `json:"reason,omitempty"`
			}
			pocs := make([]pocOut, 0, len(res.POCs))
			for _, s := range res.POCs {
				pocs = append(pocs, pocOut{s.Template.ID, s.Template.Severity, s.Template.Path, s.MatchedBy, s.Confidence, s.Score, s.Reason})
			}
			type kbOut struct {
				ID          string   `json:"id"`
				Title       string   `json:"title"`
				Description string   `json:"description,omitempty"`
				Tags        []string `json:"tags,omitempty"`
				Snippet     string   `json:"snippet,omitempty"`
				Score       float64  `json:"score"`
			}
			kbs := make([]kbOut, 0, len(res.KB))
			for i, h := range res.KB {
				if i >= 5 {
					break
				}
				kbs = append(kbs, kbOut{h.Entry.ID, h.Entry.Title, h.Entry.Description, h.Entry.Tags, h.Entry.Detail, h.Score})
			}
			return jsonResult(map[string]any{
				"finger_matches": matches,
				"finger_hits":    res.FingerHits,
				"products":       res.Products,
				"vulns":          vulns,
				"pocs":           pocs,
				"kb":             kbs,
				"skills":         res.Skills,
				"notes":          res.Notes,
				"note":           "POC 的 path 相对模板仓根；先跑 detect 模板确认组件/版本，再切 exploit；漏洞详情用 get_vuln、知识正文用 kb_get",
			})
		},
	)
}
