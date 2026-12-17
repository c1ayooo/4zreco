package db

import "errors"

// ErrRecordNotFound 用于“按 id 删除/读取，但行不存在”的统一哨兵，让 HTTP 层能
// 映射 404 而不是 200（删了个不存在的 id）或 500（把业务缺失当内部错误）。
var ErrRecordNotFound = errors.New("记录不存在")

// ErrMCPNameInvalid 表示 MCP 名称含不允许的字符（会拼进模型工具名）。
var ErrMCPNameInvalid = errors.New("MCP 名称只能包含字母、数字、下划线、短横线和点（会拼进工具名，最多 64 字符）")
