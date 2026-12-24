package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// feishuChannel 实现飞书（含 Lark）自定义机器人，走交互式卡片。
//
// 平台特性：
//   - 加签算法与钉钉**不同**，且极易写错，见 feishuSign 注释。
//   - 与钉钉一样把业务错误塞在 HTTP 200 的 body 里（code != 0）。
//   - 卡片 header 支持颜色模板，用级别映射配色，让人在消息列表里一眼看出严重程度。
//
// 两种发法（配置二选一，webhook 优先）：
//   - **群自定义机器人**：webhook（+ 可选 secret 加签）。历史形态，见 sendWebhook。
//   - **应用机器人**：app_id + app_secret + receive_id（+ 可选 receive_id_type、
//     base_url）。走开放平台 IM API：tenant_access_token 换取（2h 有效，带缓存）
//     → POST /im/v1/messages。适合没有群机器人、或要在应用侧统一管控的场景。
type feishuChannel struct{}

func (feishuChannel) Kind() string { return KindFeishu }

// 飞书自定义机器人约 5 次/秒，折合 100 次/分钟。
func (feishuChannel) DefaultRatePerMin() int { return 100 }

// webhook 末段与 app_secret 是凭据；app_id 是标识符，回显可见方便认机器人。
func (feishuChannel) SecretKeys() []string { return []string{"webhook", "secret", "app_secret"} }

// base_url 决定 app_secret 被发往哪个认证端点（自建反代/Lark），改它必须对新凭据
// 重新表态——与 Telegram base_url 同一条安全规则。receive_id 只是收件人，凭据
// 在哪台服务器上仍然有效，不算目的地键（与 Telegram chat_id 同理）。
func (feishuChannel) DestinationKeys() []string { return []string{"webhook", "base_url"} }

func (feishuChannel) Validate(cfg map[string]any) error {
	if hook := cfgString(cfg, "webhook"); hook != "" {
		if err := validateHTTPURL(hook); err != nil {
			return fmt.Errorf("Webhook 地址无效: %w", err)
		}
		return nil
	}
	// 应用模式：三件套缺一不可。
	var missing []string
	for _, k := range []struct{ key, label string }{
		{"app_id", "App ID"}, {"app_secret", "App Secret"}, {"receive_id", "接收者 ID"},
	} {
		if cfgString(cfg, k.key) == "" {
			missing = append(missing, k.label)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("Webhook 地址未填，应用机器人凭据不完整，缺少：%s", strings.Join(missing, "、"))
	}
	if t := cfgString(cfg, "receive_id_type"); t != "" && !feishuReceiveIDTypes[t] {
		return fmt.Errorf("接收者类型无效: %q（可选：%s）", t, feishuReceiveIDTypeList)
	}
	return nil
}

// feishuReceiveIDTypes 是 IM API /im/v1/messages 支持的 receive_id_type 集合。
var feishuReceiveIDTypes = map[string]bool{
	"chat_id": true, "open_id": true, "user_id": true, "union_id": true,
}

const feishuReceiveIDTypeList = "chat_id、open_id、user_id、union_id"

// feishuDefaultBaseURL 是飞书开放平台的官方地址；国际版 Lark 换 open.larksuite.com。
const feishuDefaultBaseURL = "https://open.feishu.cn"

func (c feishuChannel) Send(ctx context.Context, cfg map[string]any, m Message) (int, error) {
	if err := c.Validate(cfg); err != nil {
		return 0, Permanent(err)
	}
	card, kept := feishuCard(m)
	if hook := cfgString(cfg, "webhook"); hook != "" {
		return c.sendWebhook(ctx, hook, cfgString(cfg, "secret"), card, kept)
	}
	return c.sendApp(ctx, cfg, card, kept)
}

// sendWebhook 是群自定义机器人路径（历史形态，行为不变）。
func (c feishuChannel) sendWebhook(ctx context.Context, hook, secret string, card map[string]any, kept int) (int, error) {
	payload := map[string]any{
		"msg_type": "interactive",
		"card":     card,
	}
	// 加签参数与消息同层，且只在配置了 secret 时出现。
	if secret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		payload["timestamp"] = ts
		payload["sign"] = feishuSign(ts, secret)
	}
	raw, err := doJSON(ctx, "POST", hook, nil, payload)
	if err != nil {
		return 0, err
	}
	var res struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		// 部分版本的飞书 hook 用这套字段名，一并兼容。
		StatusCode    int    `json:"StatusCode"`
		StatusMessage string `json:"StatusMessage"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return 0, fmt.Errorf("解析飞书响应失败: %w (%s)", err, snippet(raw))
	}
	if res.Code != 0 {
		return 0, Permanent(fmt.Errorf("飞书返回错误 %d: %s", res.Code, res.Msg))
	}
	if res.StatusCode != 0 {
		return 0, Permanent(fmt.Errorf("飞书返回错误 %d: %s", res.StatusCode, res.StatusMessage))
	}
	return kept, nil
}

// sendApp 是应用机器人路径：tenant_access_token → POST /im/v1/messages。
//
// IM API 的 content 字段是「JSON 字符串」而不是嵌套对象——卡片要先序列化再塞进
// 外层 payload，这是飞书 API 的历史包袱（错误形态时返回 code 10002）。
func (c feishuChannel) sendApp(ctx context.Context, cfg map[string]any, card map[string]any, kept int) (int, error) {
	base := strings.TrimRight(cfgString(cfg, "base_url"), "/")
	if base == "" {
		base = feishuDefaultBaseURL
	}
	appID, appSecret := cfgString(cfg, "app_id"), cfgString(cfg, "app_secret")
	ridType := cfgString(cfg, "receive_id_type")
	if ridType == "" {
		ridType = "chat_id"
	}
	token, err := feishuTenantToken(ctx, base, appID, appSecret)
	if err != nil {
		return 0, err
	}
	content, err := json.Marshal(card)
	if err != nil {
		return 0, Permanent(fmt.Errorf("卡片序列化失败: %w", err))
	}
	payload := map[string]any{
		"receive_id": cfgString(cfg, "receive_id"),
		"msg_type":   "interactive",
		"content":    string(content),
	}
	endpoint := base + "/im/v1/messages?receive_id_type=" + ridType
	// 飞书把业务错误塞在 HTTP 200 的 body 里（code != 0），所以「token 失效」
	// 不走 doJSON 的错误路径，必须在解析后的业务码上判断。缓存的 token 被服务端
	// 提前吊销（如后台重置密钥）时：失效缓存、换新 token 重试**一次**；重试后
	// 仍是失效码或别的错误，按各自语义交出去——不让永久错误刷成重试风暴。
	var res struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	for attempt := 0; ; attempt++ {
		raw, err := doJSON(ctx, "POST", endpoint, map[string]string{"Authorization": "Bearer " + token}, payload)
		if err != nil {
			return 0, err
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return 0, fmt.Errorf("解析飞书响应失败: %w (%s)", err, snippet(raw))
		}
		if res.Code == 0 || attempt > 0 || !feishuTokenInvalidCode(res.Code) {
			break
		}
		feishuInvalidateToken(base, appID)
		if token, err = feishuTenantToken(ctx, base, appID, appSecret); err != nil {
			return 0, err
		}
	}
	if res.Code != 0 {
		return 0, Permanent(fmt.Errorf("飞书返回错误 %d: %s", res.Code, res.Msg))
	}
	return kept, nil
}

// feishuTokenInvalidCode 报告业务错误码是否指向「token 失效」。这两个码是飞书
// 文档定义的 token 无效/过期错误；拿不准的码不进这里——乱重试会把永久错误
// （如目标群不存在）刷成重试风暴。
func feishuTokenInvalidCode(code int) bool {
	return code == 99991661 || code == 99991663
}

// feishuTenantToken 获取（优先命中缓存）tenant_access_token。
//
// 缓存按 base_url + app_id 分键：渠道实例是无状态的（同一实例被多份配置并发
// 复用），凭据一律从 cfg 传入，所以缓存放包级变量而不是渠道结构体上。
// 分键里带上 base_url 是刻意的：测试用 httptest 的随机端口做假飞书，共享键会让
// 一个测试的 token 泄进另一个测试的断言里。
func feishuTenantToken(ctx context.Context, base, appID, appSecret string) (string, error) {
	key := base + "\x00" + appID
	feishuTokenCache.mu.Lock()
	e, ok := feishuTokenCache.m[key]
	feishuTokenCache.mu.Unlock()
	if ok && time.Now().Before(e.expire) {
		return e.token, nil
	}
	raw, err := doJSON(ctx, "POST", base+"/auth/v3/tenant_access_token/internal", nil, map[string]any{
		"app_id":     appID,
		"app_secret": appSecret,
	})
	if err != nil {
		return "", fmt.Errorf("获取 tenant_access_token 失败: %w", err)
	}
	var res struct {
		Code              int    `json:"code"`
		Msg               string `json:"msg"`
		TenantAccessToken string `json:"tenant_access_token"`
		Expire            int    `json:"expire"` // 秒，官方 2h
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", fmt.Errorf("解析飞书认证响应失败: %w (%s)", err, snippet(raw))
	}
	if res.Code != 0 {
		// 凭据错误/应用停用是配置问题，重试无意义。
		return "", Permanent(fmt.Errorf("飞书认证失败 %d: %s", res.Code, res.Msg))
	}
	if res.TenantAccessToken == "" {
		return "", fmt.Errorf("飞书认证响应缺少 tenant_access_token (%s)", snippet(raw))
	}
	if ttl := time.Duration(res.Expire)*time.Second - feishuTokenRefreshMargin; ttl > time.Minute {
		feishuTokenCache.mu.Lock()
		feishuTokenCache.m[key] = feishuTokenEntry{token: res.TenantAccessToken, expire: time.Now().Add(ttl)}
		feishuTokenCache.mu.Unlock()
	}
	return res.TenantAccessToken, nil
}

func feishuInvalidateToken(base, appID string) {
	feishuTokenCache.mu.Lock()
	delete(feishuTokenCache.m, base+"\x00"+appID)
	feishuTokenCache.mu.Unlock()
}

// feishuTokenRefreshMargin 提前 5 分钟续期，避开「取到时还没过期、发到对端刚好
// 过期」的边界。
const feishuTokenRefreshMargin = 5 * time.Minute

type feishuTokenEntry struct {
	token  string
	expire time.Time
}

// feishuTokenCache 是包级 token 缓存，见 feishuTenantToken 的键设计说明。
var feishuTokenCache = struct {
	mu sync.Mutex
	m  map[string]feishuTokenEntry
}{m: map[string]feishuTokenEntry{}}

// feishuSign 按飞书官方规则计算签名。
//
// 这里特别容易踩坑：官方样例是
//
//	hmac.new(string_to_sign.encode(), digestmod=sha256)
//
// 也就是 **key = timestamp + "\n" + secret，message 为空**，而不是直觉上的
// 「key=secret, message=stringToSign」——那正是钉钉的算法。两边算法刚好反过来，
// 照着另一家的实现写必然签名校验失败（报 19021）。
func feishuSign(timestamp, secret string) string {
	stringToSign := timestamp + "\n" + secret
	mac := hmac.New(sha256.New, []byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// feishuSeverityTemplate 把漏洞级别映射到卡片 header 配色模板。
// 未知级别用 grey——不用 blue，免得和 low 混淆。
func feishuSeverityTemplate(severity string) string {
	switch severity {
	case "critical":
		return "red"
	case "high":
		return "orange"
	case "medium":
		return "yellow"
	case "low":
		return "blue"
	default:
		return "grey"
	}
}

// feishuMaxCardBytes 是卡片内容的保守上限。飞书对卡片有体积限制，超了整条被拒；
// 取一个明显低于官方上限的值，把 JSON 包装开销也算进来。
const feishuMaxCardBytes = 24000

// feishuCard 构造交互式卡片，返回卡片与**实际写入的条目数**。
// kept 的用途同 markdownBody：只有真正进了卡片的条目才该被标记为已送达。
func feishuCard(m Message) (map[string]any, int) {
	elements := []any{}
	kept := 0
	if m.Batch {
		// 先按整条打包再拼头部：头部要写「其余 N 条将在下一条消息继续」，
		// N 必须来自实际装下的条数。
		kept = packItemCount(m.Items, feishuMaxCardBytes, markdownReservedBytes, "", byteSize, func(it Item, idx int) string {
			return feishuBatchLine(it, idx+1)
		})
		items := m.Items[:kept]
		elements = append(elements, feishuMarkdownDiv(markdownBatchIntro(m, items, len(m.Items))))
		for i, it := range items {
			elements = append(elements, feishuMarkdownDiv(feishuBatchLine(it, i+1)))
		}
		if m.HomeURL != "" {
			elements = append(elements, feishuButton("在平台中查看全部", m.HomeURL))
		}
	} else if len(m.Items) > 0 {
		kept = 1
		it := m.Items[0]
		elements = append(elements, feishuMarkdownDiv(feishuItemLines(it)))
		if it.DetailURL != "" {
			elements = append(elements, feishuButton("查看详情", it.DetailURL))
		}
	}

	card := map[string]any{
		"config":   map[string]any{"wide_screen_mode": true},
		"header":   map[string]any{"title": map[string]any{"tag": "plain_text", "content": markdownTitle(m)}},
		"elements": elements,
	}
	if len(m.Items) > 0 {
		card["header"].(map[string]any)["template"] = feishuSeverityTemplate(m.Items[0].Severity)
	}
	return card, kept
}

func feishuMarkdownDiv(content string) map[string]any {
	return map[string]any{"tag": "div", "text": map[string]any{"tag": "lark_md", "content": content}}
}

func feishuButton(label, url string) map[string]any {
	return map[string]any{
		"tag": "action",
		"actions": []any{map[string]any{
			"tag":  "button",
			"text": map[string]any{"tag": "lark_md", "content": label},
			"url":  url,
			"type": "primary",
		}},
	}
}

// feishuItemLines 渲染单个漏洞的 lark_md 正文。
//
// lark_md 与 markdown 是同族的文本格式，同样会解析链接与强调，所以来自外部
// 的字段一律过 markdownText（单行化 + 转义）——否则一条漏洞标题就能在
// 飞书里变成可点击的外链。
func feishuItemLines(it Item) string {
	out := fmt.Sprintf("**%s · %s**", SeverityLabel(it.Severity), markdownText(it.Title(), 0))
	if it.IsStatusChange() {
		out += fmt.Sprintf("\n**状态变更**：%s → %s",
			markdownText(StatusLabel(it.FromStatus), 0), markdownText(StatusLabel(it.ToStatus), 0))
	}
	if it.VulnClass != "" && it.VulnClass != it.Title() {
		out += fmt.Sprintf("\n**类型**：%s", markdownText(it.VulnClass, 0))
	}
	if a := assetLine(it.Assets, maxAssetsShown); a != "" {
		out += fmt.Sprintf("\n**资产**：%s", markdownText(a, 0))
	}
	if it.Summary != "" {
		if s := markdownText(it.Summary, maxSummaryRunes); s != "" {
			out += fmt.Sprintf("\n**摘要**：%s", s)
		}
	}
	return out
}

// feishuBatchLine 渲染汇总卡片里的一条。
func feishuBatchLine(it Item, index int) string {
	line := fmt.Sprintf("**%d. %s · %s**", index, SeverityLabel(it.Severity), markdownText(it.Title(), 0))
	if a := assetLine(it.Assets, maxAssetsShown); a != "" {
		line += " — " + markdownText(a, 0)
	}
	return line
}
