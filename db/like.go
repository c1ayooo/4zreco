package db

import "strings"

// likeEscape 转义 LIKE/ILIKE 通配符（% _ \），SQL 里每个 LIKE/ILIKE 必须配
// ESCAPE '\'' 才生效（PostgreSQL 默认转义符就是 \，但显式声明与 kb.go /
// traffic.go 的既有口径一致）。
//
// 不转义时用户输入里的 % 和 _ 会被当通配符：模糊搜索/过滤越界命中不相关的行
// （上游 #1740 同源——traffic 里按子串删除时 host=a_b 会命中 aXb，db 侧的
// 查询虽然只读，过滤结果错了一样误导 agent）。与 kb.go 的 escapeLike、
// traffic/traffic.go 的 likeEscape 同一映射口径。
func likeEscape(v string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v)
}
