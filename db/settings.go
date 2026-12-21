package db

import (
	"database/sql"
	"sync"
	"time"
)

// Settings is a tiny key-value store for global app config the UI toggles at
// runtime (e.g. traffic_capture). Missing keys fall back to caller defaults.
//
// 读取走进程内 TTL 缓存（settingsCacheTTL），拦截、峰谷这类读高频写低频的键
// 免掉每次一条 SELECT。语义保证：
//   - 写穿透：SetSetting/InsertSettingIfAbsent/DeleteSetting 成功后同步更新或
//     失效对应缓存条目，所以「读→写→立刻读」一定见到新值（同一实例内）。
//   - 与写重叠的在途读不会缓存旧值：每次写成功提交后先自增**写代数**再落缓存
//     条目，读侧在 SELECT 前记代数、落缓存前校验——失配就放弃（下次读回库），
//     旧读的 put 不可能覆盖写穿透的新值。auth.password_hash 这类改完立刻踢线的
//     键因此不受并发在途登录读拖累。
//   - 只缓存成功查询：DB 报错不产生缓存条目，下次读继续打库。
//   - 缓存按 DB 实例隔离：测试里同一进程多次 Open（共享库 fixture）互不串值；
//     生产只有一个实例。
//   - 绕过本文件的直连 SQL 写（如迁移、tx 内 upsert）最多陈旧一个 TTL 窗口，
//     兜底入口见 FlushSettingsCache。

const settingsCacheTTL = 30 * time.Second

// settingsAlwaysReadThrough 列出「存在绕过 SetSetting/DeleteSetting 的裸 SQL 写
// 路径」的键：缓存无法感知这类写入，一旦缓存就可能在 TTL 窗口内读到陈旧值，
// 所以这些键永远回库读。llm_retry_policy 的「删除 = 全默认」语义由裸 DELETE
// 驱动（db/llmretry_test.go 的 round-trip 用例 Set→裸删→读，同实例）；生产里
// 它只经 SetLLMRetryPolicy→SetSetting 写，读频度低（重试决策时一次），不缓存
// 没有可感知的损耗。新发现同类键时加进这里，或改为改走 SetSetting/DeleteSetting。
var settingsAlwaysReadThrough = map[string]bool{
	"llm_retry_policy": true,
	// 任务 Playbook 种子批次 flag（task_playbook_seed.go/v4 同一族）：生产里每次
	// 启动各读一次，缓存没有可感知的收益；而 task_playbook_seed_test.go 用裸 SQL
	// 删/插这两个 key 后直呼 seed 函数——测试的每个实例在 Open 时都读过/写过这批
	// flag，缓存必命中陈旧值，种子被静默跳过（task_playbooks_v1/v2 独立批次的
	// 迁移语义也就无从验证）。
	"task_playbooks_v1": true,
	"task_playbooks_v2": true,
}

// settingsEntry 缓存一条 GetSetting 结果。ok=false 表示「键不存在」也被缓存
// （这是成功查询的结果），未命中的键不再每次打库。
type settingsEntry struct {
	value  string
	ok     bool
	expiry time.Time
}

// settingsCache 是一个 DB 实例的键缓存。实例缓存挂在全局表 settingsCaches 上
// （DB 结构体在 db.go，不能从本文件加字段）；进程生命周期内随实例个数增长，
// 单条目很小，不做实例回收。gen 是单调写代数：写路径每次成功提交后先自增再落
// 缓存条目，读侧用它识别「SELECT 与落缓存之间发生了写提交」的在途读。
type settingsCache struct {
	mu      sync.RWMutex
	entries map[string]settingsEntry
	gen     uint64
}

var (
	settingsCachesMu sync.Mutex
	settingsCaches   = map[*DB]*settingsCache{}
)

// settingsCacheFor 返回本实例的缓存，没有则惰性建。
func (d *DB) settingsCacheFor() *settingsCache {
	settingsCachesMu.Lock()
	defer settingsCachesMu.Unlock()
	c := settingsCaches[d]
	if c == nil {
		c = &settingsCache{entries: map[string]settingsEntry{}}
		settingsCaches[d] = c
	}
	return c
}

func (c *settingsCache) get(key string) (settingsEntry, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, hit := c.entries[key]
	return e, hit && time.Now().Before(e.expiry)
}

func (c *settingsCache) put(key, value string) {
	c.mu.Lock()
	c.entries[key] = settingsEntry{value: value, ok: true, expiry: time.Now().Add(settingsCacheTTL)}
	c.mu.Unlock()
}

// loadGeneration 读当前写代数（读侧在 SELECT 前取）。
func (c *settingsCache) loadGeneration() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.gen
}

// bumpGeneration 写路径在成功提交后、落缓存条目**前**自增写代数。这保证任何
// 「SELECT 带出旧值、还没来得及 put」的在途读，代数校验必然失配而放弃缓存：
// 否则旧读的 put 会覆盖写穿透的新值，陈旧整整一个 TTL（30s）。
func (c *settingsCache) bumpGeneration() {
	c.mu.Lock()
	c.gen++
	c.mu.Unlock()
}

// putIfGeneration 代数未变时落缓存条目（读侧专用）；写穿透路径用无条件 put。
func (c *settingsCache) putIfGeneration(key, value string, gen uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen {
		return
	}
	c.entries[key] = settingsEntry{value: value, ok: true, expiry: time.Now().Add(settingsCacheTTL)}
}

// putMissingIfGeneration 同 putIfGeneration，缓存「键不存在」的负条目。
func (c *settingsCache) putMissingIfGeneration(key string, gen uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen {
		return
	}
	c.entries[key] = settingsEntry{ok: false, expiry: time.Now().Add(settingsCacheTTL)}
}

// invalidate 丢掉一个键的缓存条目（写路径无法确定库中现值时用，下次读回库）。
func (c *settingsCache) invalidate(key string) {
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
}

// GetSetting returns the stored value and ok=false when the key is unset.
// 缓存命中（含「键不存在」的负缓存）在 TTL 内直接返回，不产生查询。
func (d *DB) GetSetting(key string) (value string, ok bool, err error) {
	if settingsAlwaysReadThrough[key] {
		return d.getSettingDB(key)
	}
	c := d.settingsCacheFor()
	if e, hit := c.get(key); hit {
		return e.value, e.ok, nil
	}
	// SELECT 前记下写代数：期间有写提交（写路径先自增代数）则本读带出的可能是
	// 旧值，落缓存前校验失配即放弃，下次读回库。
	gen := c.loadGeneration()
	err = d.getSettingScan(key, &value)
	if err == sql.ErrNoRows {
		c.putMissingIfGeneration(key, gen)
		return "", false, nil
	}
	if err != nil {
		return "", false, err // 失败查询不进缓存
	}
	c.putIfGeneration(key, value, gen)
	return value, true, nil
}

// getSettingDB 直查数据库，不经过缓存（settingsAlwaysReadThrough 的键用）。
func (d *DB) getSettingDB(key string) (value string, ok bool, err error) {
	err = d.getSettingScan(key, &value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (d *DB) getSettingScan(key string, value *string) error {
	return d.QueryRow(`SELECT value FROM settings WHERE key=$1`, key).Scan(value)
}

// SetSetting upserts a setting value. 成功后写穿透更新缓存条目。
func (d *DB) SetSetting(key, value string) error {
	_, err := d.Exec(`
INSERT INTO settings(key, value) VALUES ($1, $2)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, key, value)
	if err != nil {
		return err
	}
	if !settingsAlwaysReadThrough[key] {
		c := d.settingsCacheFor()
		c.bumpGeneration()
		c.put(key, value)
	}
	return nil
}

// InsertSettingIfAbsent 只在 key 尚未存在时写入，已存在则原样保留并返回 inserted=false。
// 给 auth.password_hash 这类"只允许首次设置"的键用：判定落在数据库的主键约束上，
// 调用方先 GetSetting 再写的那种检查就只是快速失败路径——读出错或并发撞车时，
// 已有的值也不会被 ON CONFLICT DO UPDATE 顺手覆盖掉。
// 缓存侧：inserted=true 写穿透新值；inserted=false 说明库里已有别的值（本实例缓存
// 可能陈旧），失效条目让下次读回库取真值。
func (d *DB) InsertSettingIfAbsent(key, value string) (inserted bool, err error) {
	res, err := d.Exec(`
INSERT INTO settings(key, value) VALUES ($1, $2)
ON CONFLICT (key) DO NOTHING`, key, value)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n > 0 {
		if !settingsAlwaysReadThrough[key] {
			c := d.settingsCacheFor()
			c.bumpGeneration()
			c.put(key, value)
		}
	} else if !settingsAlwaysReadThrough[key] {
		c := d.settingsCacheFor()
		c.bumpGeneration()
		c.invalidate(key)
	}
	return n > 0, nil
}

// DeleteSetting removes a setting. Clearing tls_https_addr must be a real DELETE:
// ApplySettings("") normalizes an empty address back to ":8787", so writing ""
// would not restore the -addr fallback. 成功后失效缓存条目。
func (d *DB) DeleteSetting(key string) error {
	_, err := d.Exec(`DELETE FROM settings WHERE key=$1`, key)
	if err != nil {
		return err
	}
	if !settingsAlwaysReadThrough[key] {
		c := d.settingsCacheFor()
		c.bumpGeneration()
		c.invalidate(key)
	}
	return nil
}

// FlushSettingsCache 清空本实例的设置读取缓存，异常兜底用：绕过 SetSetting/
// DeleteSetting 的直连 SQL 改了 settings 表、又等不了最多一个 TTL 窗口的陈旧
// 读时调用。同步自增写代数，让在途读的旧值也不会回填。
func (d *DB) FlushSettingsCache() {
	c := d.settingsCacheFor()
	c.mu.Lock()
	c.entries = map[string]settingsEntry{}
	c.gen++
	c.mu.Unlock()
}

// GetBool returns the boolean setting, or def when unset/unparseable.
func (d *DB) GetBool(key string, def bool) bool {
	v, ok, err := d.GetSetting(key)
	if err != nil || !ok {
		return def
	}
	return v == "true" || v == "1"
}

// SetBool stores a boolean setting as "true"/"false".
func (d *DB) SetBool(key string, val bool) error {
	if val {
		return d.SetSetting(key, "true")
	}
	return d.SetSetting(key, "false")
}
