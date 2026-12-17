package db

import (
	"context"
	"strings"
	"time"
)

// ScopeViolation 是一次被范围闸门拦下的尝试（S2 闸 4：越界记账）。
// 只用于展示/纠偏，不参与授权判定；拦截本身由各个闸门自己完成。
type ScopeViolation struct {
	ID          int64     `json:"id"`
	TaskID      int64     `json:"task_id"`
	Kind        string    `json:"kind"`
	Target      string    `json:"target"`
	OwnerTaskID int64     `json:"owner_task_id,omitempty"`
	Detail      string    `json:"detail"`
	CreatedAt   time.Time `json:"created_at"`
}

const (
	ScopeViolationEgress     = "egress_gate"
	ScopeViolationHTTP       = "http_scope"
	ScopeViolationQuarantine = "asset_quarantine"
	ScopeViolationAnchor     = "intent_anchor"
)

func clipRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// RecordScopeViolation 写入一条越界记录。失败只影响记账，不影响已经发生的拦截，
// 因此调用方可以忽略错误（本方法本身返回 error 供测试断言）。
func (s *AssetStore) RecordScopeViolation(ctx context.Context, taskID int64, kind, target string, ownerTaskID int64, detail string) error {
	if s == nil || s.db == nil || taskID <= 0 {
		return nil
	}
	kind = clipRunes(kind, 32)
	target = clipRunes(target, 512)
	if kind == "" || target == "" {
		return nil
	}
	var owner any
	if ownerTaskID > 0 {
		owner = ownerTaskID
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO scope_violations(task_id, kind, target, owner_task_id, detail)
VALUES ($1,$2,$3,$4,$5)`, taskID, kind, target, owner, clipRunes(detail, 1000))
	return err
}

// RecordScopeViolationBestEffort 是给拦截热路径用的版本：最多等 2 秒，失败丢弃。
func (s *AssetStore) RecordScopeViolationBestEffort(taskID int64, kind, target string, ownerTaskID int64, detail string) {
	if s == nil || s.db == nil || taskID <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.RecordScopeViolation(ctx, taskID, kind, target, ownerTaskID, detail)
}

// CountScopeViolationsSince 返回窗口内的越界次数，planner 每轮据此纠偏。
func (s *AssetStore) CountScopeViolationsSince(taskID int64, since time.Time) (int, error) {
	if s == nil || s.db == nil || taskID <= 0 {
		return 0, nil
	}
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM scope_violations WHERE task_id=$1 AND created_at >= $2`, taskID, since).Scan(&n)
	return n, err
}

// ListScopeViolations 返回最近的越界记录（最新在前）。
func (s *AssetStore) ListScopeViolations(taskID int64, limit int) ([]ScopeViolation, error) {
	if s == nil || s.db == nil || taskID <= 0 {
		return []ScopeViolation{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(`
SELECT id, task_id, kind, target, COALESCE(owner_task_id,0), detail, created_at
FROM scope_violations WHERE task_id=$1 ORDER BY id DESC LIMIT $2`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScopeViolation{}
	for rows.Next() {
		var v ScopeViolation
		if err := rows.Scan(&v.ID, &v.TaskID, &v.Kind, &v.Target, &v.OwnerTaskID, &v.Detail, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
