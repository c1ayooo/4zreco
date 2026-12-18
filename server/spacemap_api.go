package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/c1ayooo/4zreco/spacemap"
)

// 空间测绘（spacemap）的设置键与 HTTP 面。
//
// 存储走 settings KV 表（db.GetSetting/SetSetting），密钥只写不读——所有响应只带
// `*_set` 布尔；保存时空字符串 = 保持现有值（与 vulnintel 的 setSecret 同一约定）。
// 检索是出站第三方调用，结果只作侦察线索；本文件不做范围校验（不触目标、不落资产），
// 与 web_search 的先例一致。

const (
	settingSpacemapProxy = "spacemap_proxy"

	spacemapKeyPrefix = "spacemap_key_"
	spacemapEmailFofa = "spacemap_fofa_email"
	spacemapBasePfx   = "spacemap_base_"
)

// spacemapKeySetting maps an engine id to its settings keys.
func spacemapKeySetting(engine string) (key, email, base string) {
	switch engine {
	case "fofa":
		return spacemapKeyPrefix + "fofa", spacemapEmailFofa, spacemapBasePfx + "fofa"
	default:
		return spacemapKeyPrefix + engine, "", spacemapBasePfx + engine
	}
}

// spacemapGetSecret 读 settings KV；Server 没接 DB（纯单测构造）时返回空。
func (s *Server) spacemapGetSecret(key string) string {
	if s.m == nil || s.m.pg == nil {
		return ""
	}
	v, _, _ := s.m.pg.GetSetting(key)
	return v
}

// spacemapSetSecret 写 settings KV；空值清除——引擎没配 key 是合法状态
// （检索时报未配置），不是错误。
func (s *Server) spacemapSetSecret(key, value string) error {
	if s.m == nil || s.m.pg == nil {
		return nil
	}
	if strings.TrimSpace(value) == "" {
		return s.m.pg.DeleteSetting(key)
	}
	return s.m.pg.SetSetting(key, value)
}

type spacemapEngineView struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	KeySet     bool   `json:"key_set"`
	EmailSet   bool   `json:"email_set,omitempty"`
	BaseURLSet bool   `json:"base_url_set,omitempty"`
	NeedsEmail bool   `json:"needs_email,omitempty"`
	QueryDoc   string `json:"query_doc"`
}

type spacemapConfigResp struct {
	Engines  []spacemapEngineView `json:"engines"`
	ProxySet bool                 `json:"proxy_set"`
}

func (s *Server) spacemapEngines() []spacemap.Engine {
	return spacemap.Engines(func(engine string) (key, email, baseURL, proxy string) {
		k, e, b := spacemapKeySetting(engine)
		key = s.spacemapGetSecret(k)
		if e != "" {
			email = s.spacemapGetSecret(e)
		}
		baseURL = s.spacemapGetSecret(b)
		proxy = s.spacemapGetSecret(settingSpacemapProxy)
		return key, email, baseURL, proxy
	})
}

func (s *Server) getSpacemapConfig(w http.ResponseWriter, _ *http.Request) {
	resp := spacemapConfigResp{Engines: []spacemapEngineView{}}
	for _, e := range s.spacemapEngines() {
		k, em, b := spacemapKeySetting(e.ID())
		view := spacemapEngineView{
			ID:         e.ID(),
			Label:      e.Label(),
			KeySet:     s.spacemapGetSecret(k) != "",
			BaseURLSet: s.spacemapGetSecret(b) != "",
			QueryDoc:   e.QueryDoc(),
		}
		if em != "" {
			view.NeedsEmail = true
			view.EmailSet = s.spacemapGetSecret(em) != ""
		}
		resp.Engines = append(resp.Engines, view)
	}
	resp.ProxySet = s.spacemapGetSecret(settingSpacemapProxy) != ""
	writeJSON(w, 200, resp)
}

type spacemapEngineSaveReq struct {
	Engine     string `json:"engine"`
	Key        string `json:"key,omitempty"`
	Email      string `json:"email,omitempty"`
	BaseURL    string `json:"base_url,omitempty"`
	ClearKey   bool   `json:"clear_key,omitempty"`
	ClearEmail bool   `json:"clear_email,omitempty"`
	ClearBase  bool   `json:"clear_base_url,omitempty"`
}

func (s *Server) putSpacemapConfig(w http.ResponseWriter, r *http.Request) {
	var req spacemapEngineSaveReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeErr(w, 400, "请求体无效："+err.Error())
		return
	}
	keySetting, emailSetting, baseSetting := spacemapKeySetting(req.Engine)
	if keySetting == spacemapKeyPrefix {
		writeErr(w, 400, "未知引擎："+req.Engine)
		return
	}
	if req.ClearKey {
		if err := s.spacemapSetSecret(keySetting, ""); err != nil {
			writeInternalError(w, "spacemap 配置保存失败", err)
			return
		}
	} else if strings.TrimSpace(req.Key) != "" {
		if err := s.spacemapSetSecret(keySetting, strings.TrimSpace(req.Key)); err != nil {
			writeInternalError(w, "spacemap 配置保存失败", err)
			return
		}
	}
	if req.ClearEmail {
		if err := s.spacemapSetSecret(emailSetting, ""); err != nil {
			writeInternalError(w, "spacemap 配置保存失败", err)
			return
		}
	} else if strings.TrimSpace(req.Email) != "" {
		if err := s.spacemapSetSecret(emailSetting, strings.TrimSpace(req.Email)); err != nil {
			writeInternalError(w, "spacemap 配置保存失败", err)
			return
		}
	}
	if req.ClearBase {
		if err := s.spacemapSetSecret(baseSetting, ""); err != nil {
			writeInternalError(w, "spacemap 配置保存失败", err)
			return
		}
	} else if strings.TrimSpace(req.BaseURL) != "" {
		if err := s.spacemapSetSecret(baseSetting, strings.TrimSpace(req.BaseURL)); err != nil {
			writeInternalError(w, "spacemap 配置保存失败", err)
			return
		}
	}
	s.getSpacemapConfig(w, r)
}

type spacemapProxyReq struct {
	Proxy      string `json:"proxy,omitempty"`
	ClearProxy bool   `json:"clear_proxy,omitempty"`
}

func (s *Server) putSpacemapProxy(w http.ResponseWriter, r *http.Request) {
	var req spacemapProxyReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeErr(w, 400, "请求体无效："+err.Error())
		return
	}
	proxy := strings.TrimSpace(req.Proxy)
	if !req.ClearProxy && proxy != "" {
		if !strings.HasPrefix(proxy, "http://") && !strings.HasPrefix(proxy, "https://") && !strings.HasPrefix(proxy, "socks5://") {
			writeErr(w, 400, "代理地址只支持 http/https/socks5")
			return
		}
	}
	value := proxy
	if req.ClearProxy {
		value = ""
	}
	if err := s.spacemapSetSecret(settingSpacemapProxy, value); err != nil {
		writeInternalError(w, "spacemap 配置保存失败", err)
		return
	}
	writeJSON(w, 200, map[string]any{"proxy_set": s.spacemapGetSecret(settingSpacemapProxy) != ""})
}

type spacemapTestReq struct {
	Engine string `json:"engine"`
}

func (s *Server) postSpacemapTest(w http.ResponseWriter, r *http.Request) {
	var req spacemapTestReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeErr(w, 400, "请求体无效："+err.Error())
		return
	}
	start := time.Now()
	var message string
	ok := true
	for _, e := range s.spacemapEngines() {
		if e.ID() != req.Engine {
			continue
		}
		_, err := e.Search(r.Context(), `domain="example.com"`, 1)
		if err != nil {
			ok = false
			message = err.Error()
		} else {
			message = "连通正常"
		}
		writeJSON(w, 200, map[string]any{"ok": ok, "message": message, "elapsed_ms": time.Since(start).Milliseconds()})
		return
	}
	writeErr(w, 400, "未知引擎："+req.Engine)
}

type spacemapSearchReq struct {
	Engine string `json:"engine"`
	Query  string `json:"query"`
	Limit  int    `json:"limit,omitempty"`
}

func (s *Server) postSpacemapSearch(w http.ResponseWriter, r *http.Request) {
	var req spacemapSearchReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeErr(w, 400, "请求体无效："+err.Error())
		return
	}
	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		writeErr(w, 400, "检索式为空")
		return
	}
	if len(req.Query) > 512 {
		writeErr(w, 400, "检索式过长（上限 512 字符）")
		return
	}
	limit := req.Limit
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	start := time.Now()
	for _, e := range s.spacemapEngines() {
		if e.ID() != req.Engine {
			continue
		}
		hosts, err := e.Search(r.Context(), req.Query, limit)
		if err != nil {
			writeErr(w, 502, e.Label()+"："+err.Error())
			return
		}
		if hosts == nil {
			hosts = []spacemap.Host{}
		}
		writeJSON(w, 200, map[string]any{
			"engine":     e.ID(),
			"query":      req.Query,
			"total_hint": "",
			"hosts":      hosts,
			"elapsed_ms": time.Since(start).Milliseconds(),
		})
		return
	}
	writeErr(w, 400, "未知引擎："+req.Engine)
}
