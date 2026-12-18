// Package spacemap 把常用空间测绘引擎（FOFA / Hunter / Quake / Shodan / ZoomEye）
// 收敛成一套统一的检索接口：每个引擎实现 Engine，把各自的查询语法与响应结构
// 归一成 Host 记录。引擎密钥由调用方注入（本仓存 PG settings），本包不读配置、
// 不落库；出站代理由调用方通过 Options.Proxy 指定。
//
// 结果语义：这是公网测绘数据的镜像，只作侦察线索，不是任务范围内资产的事实。
package spacemap

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Host 是五个引擎结果的最小公约数。空字段不填充。
type Host struct {
	IP        string `json:"ip,omitempty"`
	Port      string `json:"port,omitempty"`
	Domain    string `json:"domain,omitempty"`
	Host_     string `json:"host,omitempty"`
	Protocol  string `json:"protocol,omitempty"`
	Title     string `json:"title,omitempty"`
	Org       string `json:"org,omitempty"`
	Country   string `json:"country,omitempty"`
	City      string `json:"city,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// Engine 是单个测绘引擎的检索面。
type Engine interface {
	// ID 返回稳定标识（wire 名，settings 键与 API 用它）。
	ID() string
	// Label 是中文界面名。
	Label() string
	// QueryDoc 是给操作员与 agent 的语法提示（一段话）。
	QueryDoc() string
	// Search 执行一次检索，limit 为期望条数（引擎各自截断）。
	Search(ctx context.Context, query string, limit int) ([]Host, error)
}

// Options 是引擎构造参数；Key 为空时 Search 返回未配置错误。
type Options struct {
	Key     string
	Email   string // 仅 FOFA 需要
	BaseURL string // 可选中转/镜像；空 = 官方地址
	Proxy   string // http/https/socks5；空 = 直连
	Timeout time.Duration
}

func client(o Options) (*http.Client, error) {
	if o.Timeout <= 0 {
		o.Timeout = 60 * time.Second
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if strings.TrimSpace(o.Proxy) != "" {
		u, err := url.Parse(o.Proxy)
		if err != nil {
			return nil, fmt.Errorf("代理地址无效：%w", err)
		}
		tr.Proxy = http.ProxyURL(u)
	}
	return &http.Client{Timeout: o.Timeout, Transport: tr}, nil
}

// ErrNotConfigured 表示该引擎没有可用密钥。
type ErrNotConfigured struct{ Engine string }

func (e *ErrNotConfigured) Error() string { return e.Engine + " 未配置密钥" }

func getJSON(ctx context.Context, c *http.Client, req *http.Request, out any) error {
	req.Header.Set("User-Agent", "4zreco-spacemap")
	resp, err := c.Do(req.WithContext(ctx))
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return fmt.Errorf("HTTP %d：%s", resp.StatusCode, msg)
	}
	return json.Unmarshal(body, out)
}

// ---------------------------------------------------------------- FOFA

type Fofa struct{ O Options }

func (f *Fofa) ID() string    { return "fofa" }
func (f *Fofa) Label() string { return "FOFA" }
func (f *Fofa) QueryDoc() string {
	return `FOFA 查询语法，如 domain="example.com"、port="6379" && protocol="redis"、title="后台管理"。支持 && / || / !=。`
}

func (f *Fofa) Search(ctx context.Context, query string, limit int) ([]Host, error) {
	if strings.TrimSpace(f.O.Key) == "" {
		return nil, &ErrNotConfigured{Engine: f.Label()}
	}
	if limit <= 0 {
		limit = 20
	}
	base := strings.TrimRight(f.O.BaseURL, "/")
	if base == "" {
		base = "https://fofa.info"
	}
	base = strings.TrimSuffix(base, "/api/v1/search/all")
	base = strings.TrimSuffix(base, "/api/v1")
	endpoint := base + "/api/v1/search/all"
	fields := "host,ip,port,domain,protocol,title,org,country,city,lastupdatetime"
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("qbase64", base64.StdEncoding.EncodeToString([]byte(query)))
	q.Set("fields", fields)
	q.Set("size", fmt.Sprint(limit))
	u.RawQuery = q.Encode()
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(f.O.Email, f.O.Key)
	c, err := client(f.O)
	if err != nil {
		return nil, err
	}
	var out struct {
		Error   bool    `json:"error"`
		ErrMsg  string  `json:"errmsg"`
		Results [][]any `json:"results"`
		Size    int     `json:"size"`
		Message string  `json:"message"`
	}
	if err := getJSON(ctx, c, req, &out); err != nil {
		return nil, err
	}
	if out.Error {
		msg := out.ErrMsg
		if msg == "" {
			msg = out.Message
		}
		return nil, fmt.Errorf("FOFA：%s", msg)
	}
	hosts := make([]Host, 0, len(out.Results))
	for _, row := range out.Results {
		get := func(i int) string {
			if i < len(row) {
				return strings.TrimSpace(toStr(row[i]))
			}
			return ""
		}
		hosts = append(hosts, Host{
			Host_:     get(0),
			IP:        get(1),
			Port:      get(2),
			Domain:    get(3),
			Protocol:  get(4),
			Title:     get(5),
			Org:       get(6),
			Country:   get(7),
			City:      get(8),
			UpdatedAt: get(9),
		})
	}
	return hosts, nil
}

func toStr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprint(int64(t))
		}
		return fmt.Sprint(t)
	case bool:
		return fmt.Sprint(t)
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

// ---------------------------------------------------------------- Hunter（奇安信鹰图）

type Hunter struct{ O Options }

func (h *Hunter) ID() string    { return "hunter" }
func (h *Hunter) Label() string { return "Hunter 鹰图" }
func (h *Hunter) QueryDoc() string {
	return `Hunter 查询语法，如 domain.suffix="example.com"、web.protocol="redis"、ip="1.2.3.0/24"。`
}

func (h *Hunter) Search(ctx context.Context, query string, limit int) ([]Host, error) {
	if strings.TrimSpace(h.O.Key) == "" {
		return nil, &ErrNotConfigured{Engine: h.Label()}
	}
	if limit <= 0 {
		limit = 20
	}
	base := strings.TrimRight(h.O.BaseURL, "/")
	if base == "" {
		base = "https://hunter.qianxin.com"
	}
	u, err := url.Parse(base + "/openApi/search")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("api-key", h.O.Key)
	q.Set("search", base64.StdEncoding.EncodeToString([]byte(query)))
	q.Set("page", "1")
	q.Set("page_size", fmt.Sprint(min(limit, 100)))
	q.Set("is_web", "3")
	u.RawQuery = q.Encode()
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	c, err := client(h.O)
	if err != nil {
		return nil, err
	}
	var out struct {
		Code int `json:"code"`
		Data struct {
			Arr []struct {
				IP         string `json:"ip"`
				Port       int    `json:"port"`
				Domain     string `json:"domain"`
				URL        string `json:"url"`
				WebTag     []any  `json:"web_tag"`
				StatusCode int    `json:"status_code"`
				UpdatedAt  string `json:"updated_at"`
			} `json:"arr"`
			Total int `json:"total"`
		} `json:"data"`
		Message string `json:"message"`
	}
	if err := getJSON(ctx, c, req, &out); err != nil {
		return nil, err
	}
	if out.Code != 0 {
		return nil, fmt.Errorf("Hunter：%s", out.Message)
	}
	hosts := make([]Host, 0, len(out.Data.Arr))
	for _, r := range out.Data.Arr {
		hosts = append(hosts, Host{
			IP:        r.IP,
			Port:      fmt.Sprint(r.Port),
			Domain:    r.Domain,
			Host_:     r.URL,
			Protocol:  http0xIfZero(r.StatusCode),
			UpdatedAt: r.UpdatedAt,
		})
	}
	return hosts, nil
}

func http0xIfZero(code int) string {
	if code > 0 {
		return "http"
	}
	return ""
}

// ---------------------------------------------------------------- Quake（360）

type Quake struct{ O Options }

func (q *Quake) ID() string    { return "quake" }
func (q *Quake) Label() string { return "Quake 360" }
func (q *Quake) QueryDoc() string {
	return `Quake 查询语法，如 domain:"example.com"、service:"redis"、response:"k8s"。`
}

func (q *Quake) Search(ctx context.Context, query string, limit int) ([]Host, error) {
	if strings.TrimSpace(q.O.Key) == "" {
		return nil, &ErrNotConfigured{Engine: q.Label()}
	}
	if limit <= 0 {
		limit = 20
	}
	base := strings.TrimRight(q.O.BaseURL, "/")
	if base == "" {
		base = "https://quake.360.net"
	}
	payload := map[string]any{"query": query, "start": 0, "size": min(limit, 100)}
	buf, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, base+"/api/v3/search/quake_service", strings.NewReader(string(buf)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-QuakeToken", q.O.Key)
	c, err := client(q.O)
	if err != nil {
		return nil, err
	}
	var out struct {
		Code int `json:"code"`
		Data []struct {
			IP      string `json:"ip"`
			Port    int    `json:"port"`
			Service struct {
				Name string `json:"name"`
				HTTP struct {
					Host  string `json:"host"`
					Title string `json:"title"`
				} `json:"http"`
			} `json:"service"`
			Location struct {
				CountryCN string `json:"country_cn"`
				CityCN    string `json:"city_cn"`
			} `json:"location"`
			Organization string `json:"organization"`
			Time         string `json:"time"`
		} `json:"data"`
		Message string `json:"message"`
	}
	if err := getJSON(ctx, c, req, &out); err != nil {
		return nil, err
	}
	if out.Code != 0 {
		return nil, fmt.Errorf("Quake：%s", out.Message)
	}
	hosts := make([]Host, 0, len(out.Data))
	for _, r := range out.Data {
		hosts = append(hosts, Host{
			IP:        r.IP,
			Port:      fmt.Sprint(r.Port),
			Host_:     r.Service.HTTP.Host,
			Protocol:  r.Service.Name,
			Title:     r.Service.HTTP.Title,
			Org:       r.Organization,
			Country:   r.Location.CountryCN,
			City:      r.Location.CityCN,
			UpdatedAt: r.Time,
		})
	}
	return hosts, nil
}

// ---------------------------------------------------------------- Shodan

type Shodan struct{ O Options }

func (s *Shodan) ID() string    { return "shodan" }
func (s *Shodan) Label() string { return "Shodan" }
func (s *Shodan) QueryDoc() string {
	return `Shodan 查询语法，如 hostname:example.com、product:redis、org:"China Telecom"、port:6379。`
}

func (s *Shodan) Search(ctx context.Context, query string, limit int) ([]Host, error) {
	if strings.TrimSpace(s.O.Key) == "" {
		return nil, &ErrNotConfigured{Engine: s.Label()}
	}
	if limit <= 0 {
		limit = 20
	}
	base := strings.TrimRight(s.O.BaseURL, "/")
	if base == "" {
		base = "https://api.shodan.io"
	}
	u, err := url.Parse(base + "/shodan/host/search")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("key", s.O.Key)
	q.Set("query", query)
	q.Set("min", "1")
	u.RawQuery = q.Encode()
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	c, err := client(s.O)
	if err != nil {
		return nil, err
	}
	var out struct {
		Matches []struct {
			IP        string   `json:"ip_str"`
			Port      int      `json:"port"`
			Hostnames []string `json:"hostnames"`
			Product   string   `json:"product"`
			Org       string   `json:"org"`
			Location  struct {
				CountryName string `json:"country_name"`
				City        string `json:"city"`
			} `json:"location"`
			Timestamp string `json:"timestamp"`
			Data      string `json:"data"`
		} `json:"matches"`
		Error string `json:"error"`
	}
	if err := getJSON(ctx, c, req, &out); err != nil {
		return nil, err
	}
	if out.Error != "" {
		return nil, fmt.Errorf("Shodan：%s", out.Error)
	}
	hosts := make([]Host, 0, len(out.Matches))
	for _, r := range out.Matches {
		host := Host{
			IP:        r.IP,
			Port:      fmt.Sprint(r.Port),
			Protocol:  r.Product,
			Org:       r.Org,
			Country:   r.Location.CountryName,
			City:      r.Location.City,
			UpdatedAt: r.Timestamp,
		}
		if len(r.Hostnames) > 0 {
			host.Domain = r.Hostnames[0]
		}
		hosts = append(hosts, host)
	}
	return hosts, nil
}

// ---------------------------------------------------------------- ZoomEye

type ZoomEye struct{ O Options }

func (z *ZoomEye) ID() string    { return "zoomeye" }
func (z *ZoomEye) Label() string { return "ZoomEye" }
func (z *ZoomEye) QueryDoc() string {
	return `ZoomEye 查询语法，如 site:"example.com"、service:"redis"、cidr:"1.2.3.0/24"。`
}

func (z *ZoomEye) Search(ctx context.Context, query string, limit int) ([]Host, error) {
	if strings.TrimSpace(z.O.Key) == "" {
		return nil, &ErrNotConfigured{Engine: z.Label()}
	}
	if limit <= 0 {
		limit = 20
	}
	base := strings.TrimRight(z.O.BaseURL, "/")
	if base == "" {
		base = "https://api.zoomeye.org"
	}
	// v1 GET /host/search 已下线（HTTP 410 endpoint_retired），现行接口是
	// POST /v2/search：查询式放 qbase64，成功码 60000，结果在 data。
	payload := map[string]any{
		"qbase64":  base64.StdEncoding.EncodeToString([]byte(query)),
		"page":     1,
		"pagesize": min(limit, 100),
		"sub_type": "all",
		"fields":   "ip,port,domain,service,title,organization.name,country.name,city.name,update_time",
	}
	buf, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, base+"/v2/search", strings.NewReader(string(buf)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("API-KEY", z.O.Key)
	c, err := client(z.O)
	if err != nil {
		return nil, err
	}
	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    []struct {
			IP         string   `json:"ip"`
			Port       int      `json:"port"`
			Domain     string   `json:"domain"`
			Service    string   `json:"service"`
			Title      []string `json:"title"`
			Org        string   `json:"organization.name"`
			Country    string   `json:"country.name"`
			City       string   `json:"city.name"`
			UpdateTime string   `json:"update_time"`
		} `json:"data"`
	}
	if err := getJSON(ctx, c, req, &out); err != nil {
		return nil, err
	}
	if out.Code != 60000 {
		return nil, fmt.Errorf("ZoomEye：%s（code %d）", out.Message, out.Code)
	}
	hosts := make([]Host, 0, len(out.Data))
	for _, r := range out.Data {
		title := ""
		if len(r.Title) > 0 {
			title = html.UnescapeString(r.Title[0])
		}
		hosts = append(hosts, Host{
			IP:        r.IP,
			Port:      fmt.Sprint(r.Port),
			Protocol:  r.Service,
			Domain:    r.Domain,
			Title:     title,
			Org:       r.Org,
			Country:   r.Country,
			City:      r.City,
			UpdatedAt: r.UpdateTime,
		})
	}
	return hosts, nil
}

// ---------------------------------------------------------------- 注册表

// Engines 返回全部支持引擎的构造器；key/baseURL/proxy 为空时按默认官方地址直连。
func Engines(keyOf func(engineID string) (key, email, baseURL, proxy string)) []Engine {
	mk := func(id string, new func(Options) Engine) Engine {
		o := Options{}
		if keyOf != nil {
			o.Key, o.Email, o.BaseURL, o.Proxy = keyOf(id)
		}
		return new(o)
	}
	return []Engine{
		mk("fofa", func(o Options) Engine { return &Fofa{O: o} }),
		mk("hunter", func(o Options) Engine { return &Hunter{O: o} }),
		mk("quake", func(o Options) Engine { return &Quake{O: o} }),
		mk("shodan", func(o Options) Engine { return &Shodan{O: o} }),
		mk("zoomeye", func(o Options) Engine { return &ZoomEye{O: o} }),
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
