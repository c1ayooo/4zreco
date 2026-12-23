package db

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/c1ayooo/4zreco/honeyguard"
)

// =====================================================================
// 资产蜜罐目标评估（extra.honeypot 的落库 / 回读 / 清除）
// =====================================================================

// RecordAssetHoneypot 把一次目标评估写进资产 extra.honeypot：jsonb_set 覆盖写，
// 不碰 extra 里其余键。meta 由 honeyguard.AssessTarget 产出、经
// honeyguard.NewTargetAssessment 填过 observed_at 等元数据；JSON 键结构见
// TargetAssessment（risk_level/confidence/signals/recommended_action/...），
// db 侧回读按同一契约，改键即破坏 guard 查询。资产不存在（affected!=1）报错。
func (s *AssetStore) RecordAssetHoneypot(id int64, meta honeyguard.TargetAssessment) error {
	b, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("资产 %d 蜜罐评估序列化失败: %w", id, err)
	}
	res, err := s.db.Exec(`
UPDATE assets
SET extra = jsonb_set(COALESCE(extra,'{}'::jsonb), '{honeypot}', $2::jsonb, true)
WHERE id = $1`, id, string(b))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("资产 %d 不存在，蜜罐评估未落库", id)
	}
	return nil
}

// AssessAndRecordAssetHoneypot 先评估再落库：无信号（info/allow）不落库，
// 返回 nil,nil；有信号才写 extra.honeypot 并返回写入的评估（observed_at 取
// 当前 UTC 时间，RFC3339，与仓库其他时间戳格式一致）。
func (s *AssetStore) AssessAndRecordAssetHoneypot(id int64, obs honeyguard.TargetObservation) (*honeyguard.TargetAssessment, error) {
	a := honeyguard.AssessTarget(obs)
	if len(a.Signals) == 0 {
		return nil, nil
	}
	meta := honeyguard.NewTargetAssessment(a, time.Now().UTC().Format(time.RFC3339))
	if err := s.RecordAssetHoneypot(id, meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// TargetHoneypotAssessments 回读全部带蜜罐评估的资产，按 guard 的查询键展开：
// 每行产出小写域名（DomainKey）、IP、normalizeURL(url) 三个键（有的为空则跳过），
// 同一评估值共享。signals 为空的行是脏数据——显式报错暴露，不静默降级：guard
// 拿这份 map 做放行前的目标判定，空 signals 意味着结论不可信。
func (d *DB) TargetHoneypotAssessments() (map[string]honeyguard.TargetAssessment, error) {
	rows, err := d.Query(`
SELECT id, COALESCE(domain,''), COALESCE(ip,''), COALESCE(url,''), extra->'honeypot'
FROM assets WHERE extra ? 'honeypot'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]honeyguard.TargetAssessment)
	add := func(key string, a honeyguard.TargetAssessment) {
		key = strings.ToLower(strings.TrimSpace(key))
		if key != "" {
			out[key] = a
		}
	}
	for rows.Next() {
		var id int64
		var domain, ip, rawURL string
		var raw []byte
		if err := rows.Scan(&id, &domain, &ip, &rawURL, &raw); err != nil {
			return nil, err
		}
		var a honeyguard.TargetAssessment
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, fmt.Errorf("资产 %d 的蜜罐评估 JSON 无法解析（脏数据）: %w", id, err)
		}
		if len(a.Signals) == 0 {
			return nil, fmt.Errorf("资产 %d 的蜜罐评估 signals 为空（脏数据）: 请清除该资产的 extra.honeypot 后重新评估", id)
		}
		add(DomainKey(domain), a)
		add(ip, a)
		add(normalizeURL(rawURL), a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// ClearAssetHoneypot 摘掉资产 extra.honeypot 键（其余 extra 不动）。WHERE 带
// `extra ? 'honeypot'` 谓词：没挂评估的行不该被改写（Postgres 对值未变的行也
// 计 affected），否则「未命中」会被误报成「已清除」。返回是否有行被更新。
func (d *DB) ClearAssetHoneypot(id int64) (bool, error) {
	res, err := d.Exec(`
UPDATE assets SET extra = extra - 'honeypot'
WHERE id = $1 AND extra ? 'honeypot'`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
