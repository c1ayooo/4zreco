package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// rejectMalformedActionBody 用于「本来不读 body 的动作端点」：空 body 和任意合法
// JSON 都放行，但非空且解析不了的 JSON 一律 400。否则脚本/代理把 `{bad` 送进来时，
// 端点会当成正常请求直接执行。
func rejectMalformedActionBody(w http.ResponseWriter, r *http.Request) bool {
	if r.Body == nil {
		return false
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	var v any
	if err := dec.Decode(&v); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON")
		return true
	}
	return false
}
