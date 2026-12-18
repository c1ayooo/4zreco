package server

// 界面语言的实例级持久化与缓存（v0.4.138）：
//   - settings 表 ui_locale 行是事实源（升级/更新从不触碰）；
//   - Server.uiLocaleLoc 原子缓存，putSettings 保存后即时刷新；
//   - install.sh 写 config.json ui.locale，server 启动时若表无值则播种一次。
//
// 未配置时默认 zh-CN（现有 UI 全中文，中文用户零回归）。

import (
	"strings"
	"sync/atomic"

	"github.com/c1ayooo/4zreco/i18n"
)

var uiLocaleLoc atomic.Value // string

func (s *Server) uiLocale() string {
	if v, ok := uiLocaleLoc.Load().(string); ok && v != "" {
		return v
	}
	return i18n.NormalizeLocale("") // zh-CN
}

func (s *Server) setUILocale(v string) {
	if v = i18n.NormalizeLocale(v); v != "" {
		uiLocaleLoc.Store(v)
	}
}

// seedUILocaleFromConfig 启动时若 settings 表无 ui_locale 且 config.json 带
// ui.locale，则播种一次（首装语言选择的落地路径）。之后以 settings 表为准。
func (s *Server) seedUILocaleFromConfig(cfgLocale string) {
	if strings.TrimSpace(cfgLocale) == "" {
		return
	}
	if _, ok, _ := s.m.pg.GetSetting("ui_locale"); !ok {
		if loc := i18n.NormalizeLocale(cfgLocale); loc != "" {
			_ = s.m.pg.SetSetting("ui_locale", loc)
			s.setUILocale(loc)
		}
	}
}
