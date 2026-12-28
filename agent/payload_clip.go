package agent

import (
	"encoding/json"
	"strconv"
	"unicode/utf8"
)

// payloadClipMaxBytes 是 node_detail 等详情类工具里单个字符串字段的截断阈值。
// 对照实验（docs/能力对照实验-DVWA-2026-12-16.md）实测 worker 输入 token 的 45%
// 来自工具结果，其中 >8KB 的大块全部是图谱元工具（node_detail/list_findings/
// list_artifacts）的全量 payload——单条证据原文动辄数万字符被整包回灌。阈值
// 取 6KB：足够容纳一条完整证据链的要点，砍掉的是"把整页响应原文塞进 payload"
// 的极端情况；完整原文仍在 DB/流量索引里，按需可取。
const payloadClipMaxBytes = 6 * 1024

// clipPayloadStrings walks a decoded JSON value and truncates any string longer
// than max bytes (rune-safe), appending a marker so the model knows the field
// was cut: "…[截断，完整原文共 N 字节，用对应查询工具分页取回]". Returns the
// re-encoded payload and whether anything was clipped. Non-string scalars,
// arrays and nested objects are walked recursively; keys are never modified.
func clipPayloadStrings(raw json.RawMessage, max int) (json.RawMessage, bool) {
	if len(raw) == 0 {
		return raw, false
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return raw, false // 非 JSON（理论不可能）原样返回
	}
	changed := false
	var walk func(x any) any
	walk = func(x any) any {
		switch t := x.(type) {
		case string:
			if len(t) <= max {
				return t
			}
			changed = true
			cut := runeSafeCut(t, max)
			return cut + "…[已截断：完整原文 " + strconv.Itoa(len(t)) + " 字节，按需用 node_detail/list_facts 分页或流量索引取回]"
		case []any:
			for i, e := range t {
				t[i] = walk(e)
			}
			return t
		case map[string]any:
			for k, e := range t {
				t[k] = walk(e)
			}
			return t
		default:
			return x
		}
	}
	out := walk(v)
	if !changed {
		return raw, false
	}
	b, err := json.Marshal(out)
	if err != nil {
		return raw, false
	}
	return b, true
}

// runeSafeCut cuts s to at most max bytes without splitting a UTF-8 rune.
func runeSafeCut(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
