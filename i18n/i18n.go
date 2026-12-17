// Package i18n 提供用户可见消息的多语言目录（v0.4.138）。
//
// 单一事实源是本目录下的 locales/*.json；前端字典由 scripts/sync-i18n.mjs
// 从这里同步到 web/src/lib/i18n/dictionaries/。键为「域.页面.元素」扁平
// 命名；取值支持 {name} 插值占位。
//
// 回退链：请求的 locale → en → zh-CN → 键名本身。缺键永不报错——这是
// 「更新不重置、翻译同步不断档」的机制保障。
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed locales/*.json
var dictFS embed.FS

var (
	dicts   map[string]map[string]string
	loaded  bool
	loadMu  chan struct{} = make(chan struct{}, 1)
)

// NormalizeLocale 把任意语言标识归一到支持的 locale（zh-CN/en/ru/ja/ko）。
// 未知语言返回空串。
func NormalizeLocale(v string) string {
	v = strings.TrimSpace(strings.ToLower(strings.ReplaceAll(v, "_", "-")))
	switch {
	case v == "", v == "zh", strings.HasPrefix(v, "zh"):
		return "zh-CN"
	case strings.HasPrefix(v, "en"):
		return "en"
	case strings.HasPrefix(v, "ru"):
		return "ru"
	case strings.HasPrefix(v, "ja"):
		return "ja"
	case strings.HasPrefix(v, "ko"):
		return "ko"
	}
	return ""
}

// Supported 列出支持的 locale（稳定顺序，zh-CN 在首）。
func Supported() []string {
	return []string{"zh-CN", "en", "ru", "ja", "ko"}
}

func load() error {
	loadMu <- struct{}{}
	defer func() { <-loadMu }()
	if loaded {
		return nil
	}
	dicts = map[string]map[string]string{}
	for _, loc := range Supported() {
		raw, err := dictFS.ReadFile("locales/" + loc + ".json")
		if err != nil {
			continue
		}
		m := map[string]string{}
		if err := json.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("i18n: 解析 %s 失败: %w", loc, err)
		}
		dicts[loc] = m
	}
	loaded = true
	return nil
}

// T 按 locale 取文案（{name} 插值）。回退链：locale → en → zh-CN → key。
func T(locale, key string, args ...any) string {
	if err := load(); err != nil {
		return fallback(key, args)
	}
	loc := NormalizeLocale(locale)
	if loc == "" {
		loc = "zh-CN"
	}
	msg := lookup(loc, key)
	if msg == "" {
		msg = lookup("en", key)
	}
	if msg == "" {
		msg = lookup("zh-CN", key)
	}
	if msg == "" {
		return fallback(key, args)
	}
	return interpolate(msg, args)
}

func lookup(locale, key string) string {
	if m, ok := dicts[locale]; ok {
		return m[key]
	}
	return ""
}

func fallback(key string, args []any) string {
	if len(args) == 0 {
		return key
	}
	return interpolate(key, args)
}

// interpolate 支持 {name} 与顺序 {} 两种占位。args 为偶数个 "name,value" 键值对
// 或按顺序的裸值（与 fmt 风格兼容的使用方式由调用方保证）。
func interpolate(msg string, args []any) string {
	if len(args) == 0 {
		return msg
	}
	// 偶数个参数按 键值对 处理：{name} 占位。
	if len(args)%2 == 0 {
		pairs := true
		for i := 0; i < len(args); i += 2 {
			if _, ok := args[i].(string); !ok {
				pairs = false
				break
			}
		}
		if pairs {
			for i := 0; i < len(args); i += 2 {
				msg = strings.ReplaceAll(msg, "{"+args[i].(string)+"}", fmt.Sprint(args[i+1]))
			}
			return msg
		}
	}
	// 顺序占位 {}：按出现顺序替换。
	for _, a := range args {
		msg = strings.Replace(msg, "{}", fmt.Sprint(a), 1)
	}
	return msg
}
