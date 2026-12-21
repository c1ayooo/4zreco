package db

import (
	"database/sql"
	"time"
)

// 用户会话（审计 A6 会话表化）：管理面板签发的每个 JWT 落一行 user_sessions，
// 吊销状态从 settings 两行 + 内存缓存（见 server/auth_revoke.go 的历史口径）迁移
// 到持久行。server/auth.go 签发时 CreateSession，requireAuth 按 jti 回读，
// 吊销端点与改密走 RevokeSessionByJTI / RevokeAllSessions。表结构见 schema.sql
// 的 user_sessions 段。

// CreateSession 落一条会话行，并顺带清理已过期的行。登录/初始化/MFA 签发是
// 会话行唯一的常规写入入口，把过期 GC 挂在这里免去独立定时任务；清理失败不
// 阻断签发（过期行不影响校验正确性，只是占存储，下次登录再试）。
func (d *DB) CreateSession(jti, username string, expiresAt time.Time) error {
	// GC 失败忽略：不影响本会话行的写入与后续校验。
	_, _ = d.Exec(`DELETE FROM user_sessions WHERE expires_at < now()`)
	_, err := d.Exec(`INSERT INTO user_sessions(jti, username, expires_at) VALUES ($1, $2, $3)`,
		jti, username, expiresAt)
	return err
}

// ActiveSessionByJTI 报告该 jti 是否存在未撤销且未过期的会话行。
// requireAuth 用它判定「带 jti 的 token 登录态是否有效」。
func (d *DB) ActiveSessionByJTI(jti string) (bool, error) {
	var one int
	err := d.QueryRow(
		`SELECT 1 FROM user_sessions WHERE jti = $1 AND revoked_at IS NULL AND expires_at > now()`,
		jti).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// RevokeSessionByJTI 按 jti 吊销单个会话，返回是否真的吊销了一行。
// 0 行 = 该 jti 无会话行（升级窗口内签发的历史 token）或已吊销，调用方
// 按需回落 settings 兼容路径。
func (d *DB) RevokeSessionByJTI(jti string) (bool, error) {
	res, err := d.Exec(`UPDATE user_sessions SET revoked_at = now() WHERE jti = $1 AND revoked_at IS NULL`, jti)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// RevokeAllSessions 吊销全部未撤销会话（「吊销所有会话」端点与改密码用），
// 返回吊销行数。调用方通常还配合 settings 哨兵/JWT key 轮换覆盖无会话行的
// 历史 token（server/auth_revoke.go）。
func (d *DB) RevokeAllSessions() (int64, error) {
	res, err := d.Exec(`UPDATE user_sessions SET revoked_at = now() WHERE revoked_at IS NULL`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// TouchLastSeen 更新会话最近活跃时间。刻意没有挂进 requireAuth（每请求一次
// 写放大）；留给后续「会话列表/最后活跃」UI 以节流方式调用。
func (d *DB) TouchLastSeen(jti string) error {
	_, err := d.Exec(`UPDATE user_sessions SET last_seen = now() WHERE jti = $1`, jti)
	return err
}
