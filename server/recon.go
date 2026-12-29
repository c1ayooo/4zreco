// 4zrecon 模板仓接线：同步状态机（4zrecon/source）+ 引擎加载（4zrecon/brief）。
//
// 数据流：settings 配模板仓（默认 c1ayooo/4zrecon-template）→ source.Manager
// 定时/手动按 commit 同步到 <data>/recon/tree → 校验通过整树换入 → 重建
// brief.Engine（指纹/POC/知识 + 宿主注入的 vulnintel/KB/skills）→ 注入 agent
// 工具 fingerprint_match / select_poc / hunt_brief。
package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/c1ayooo/4zreco/agent"
	"github.com/c1ayooo/4zreco/db"
	"github.com/c1ayooo/4zreco/vulnintel"
	"github.com/c1ayooo/4zrecon/brief"
	"github.com/c1ayooo/4zrecon/intel"
	"github.com/c1ayooo/4zrecon/kb"
	"github.com/c1ayooo/4zrecon/source"
	"github.com/c1ayooo/4zrecon/template"
)

const (
	settingReconRepo        = "recon_template_repo"
	settingReconRef         = "recon_template_ref"
	settingReconToken       = "recon_template_token"
	settingReconIntervalMin = "recon_template_interval_minutes"
	settingReconProxy       = "recon_proxy"

	defaultReconRepo        = "c1ayooo/4zrecon-template"
	defaultReconRef         = "main"
	defaultReconIntervalMin = 360
)

// reconManager 持有模板源状态机与当前引擎，挂在 Manager 上。
type reconManager struct {
	m    *Manager
	root string // <data>/recon（tree/ + state.json）
	src  *source.Manager

	mu             sync.RWMutex
	engine         *brief.Engine
	loadedRevision string
	loadErr        string
	skills         brief.SkillIndex
}

// initRecon 在 Manager 启动时初始化模板源并加载已同步的模板树。
// 同步开关/间隔每趟从 settings 重读（改配置无需重启）。
func (m *Manager) initRecon() {
	root := filepath.Join(m.dir, "recon")
	rm := &reconManager{m: m, root: root}
	src, err := source.New(m.lifeCtx, root, validateReconTree, func(action, note string) error {
		log.Printf("[recon] %s: %s", action, note)
		rm.reload()
		return nil
	})
	if err != nil {
		// 清单损坏：管理器仍返回，每趟拒绝执行直到修复/删除 state.json。
		log.Printf("[recon] 模板源初始化告警: %v", err)
	}
	rm.src = src
	m.recon = rm
	rm.reload()
	if src != nil {
		go src.Run(m.lifeCtx, func() source.Config { return rm.sourceConfig() })
	}
}

// validateReconTree 是同步器原子换入前的守门：结构 error 阻断同步。
func validateReconTree(dir string) error {
	rep, err := template.Validate(dir, template.Options{Bindings: true})
	if err != nil {
		return err
	}
	if rep.Blocking() {
		return fmt.Errorf("模板校验失败（%d error）：%s", len(rep.Errors), strings.Join(rep.Errors, "；"))
	}
	return nil
}

// sourceConfig 从 settings 组装同步配置（每趟重读）。
func (rm *reconManager) sourceConfig() source.Config {
	pg := rm.m.pg
	repo := strings.TrimSpace(settingString(pg, settingReconRepo))
	if repo == "" {
		repo = defaultReconRepo
	}
	ref := strings.TrimSpace(settingString(pg, settingReconRef))
	if ref == "" {
		ref = defaultReconRef
	}
	token := strings.TrimSpace(settingString(pg, settingReconToken))
	if token == "" {
		token = strings.TrimSpace(settingString(pg, settingVulnIntelGitHubToken))
	}
	if token == "" {
		token = source.EnvToken()
	}
	proxy := strings.TrimSpace(settingString(pg, settingReconProxy))
	if proxy == "" {
		proxy = rm.m.vulnIntelProxy()
	}
	interval := time.Duration(intSetting(pg, settingReconIntervalMin, defaultReconIntervalMin)) * time.Minute
	if interval < 0 {
		interval = 0
	}
	return source.Config{Repo: repo, Ref: ref, Token: token, Proxy: proxy, Interval: interval}
}

// reload 从当前 tree 重建引擎；加载失败保留旧引擎可用并记录 loadErr。
func (rm *reconManager) reload() {
	// 模板源初始化失败（root 不可建等）时 src 为 nil：必须停在这里，后续
	// TreeDir/Status 都不是 nil-safe，放过去就是启动期空指针。
	if rm.src == nil {
		rm.mu.Lock()
		rm.engine = nil
		rm.loadedRevision = ""
		rm.loadErr = "模板源初始化失败：无法同步或加载模板树，请检查数据目录权限后重启"
		rm.mu.Unlock()
		agent.SetReconEngine(nil)
		return
	}
	// nuclei 模板树与指纹/POC/知识同仓：先解析 nuclei 目录（新树 nuclei/ 或旧回退）。
	rm.updateNucleiDir()
	tree := rm.src.TreeDir()
	if info, err := os.Stat(tree); err != nil || !info.IsDir() {
		rm.mu.Lock()
		rm.engine = nil
		rm.loadedRevision = ""
		rm.loadErr = "模板树尚未同步（首次启动约 20 秒后自动同步，或在页面点「立即同步」）"
		rm.mu.Unlock()
		// 状态面置空的同时必须清掉 Agent 侧全局引擎，否则三个 recon 工具
		// 还会拿着内存里的旧模板继续出结果。
		agent.SetReconEngine(nil)
		return
	}
	eng, err := brief.Load(tree)
	if err != nil {
		rm.mu.Lock()
		rm.loadErr = "模板加载失败: " + err.Error()
		rm.mu.Unlock()
		log.Printf("[recon] 模板加载失败（保留旧引擎）: %v", err)
		return
	}
	eng.Intel = reconIntelAdapter{store: rm.m.vulnintel}
	eng.HostKB = reconKBAdapter{store: rm.m.pg.KB()}
	eng.Skills = reconSkillAdapter{rm: rm}
	rev := ""
	if rm.src != nil {
		rev = rm.src.Status().State.Revision
	}
	rm.mu.Lock()
	rm.engine = eng
	rm.loadedRevision = rev
	rm.loadErr = ""
	rm.mu.Unlock()
	agent.SetReconEngine(eng)
	log.Printf("[recon] 模板树已加载: 指纹规则 %d · POC %d · 知识 %d",
		len(eng.Fingers.Names()), eng.POCs.Count(), len(eng.LocalKB))
}

// SetReconSkills 注入 CWE→方法论 skill 索引（Server.New 拿到 skillDir 后调用）。
func (m *Manager) SetReconSkills(idx brief.SkillIndex) {
	if m == nil || m.recon == nil {
		return
	}
	m.recon.mu.Lock()
	m.recon.skills = idx
	m.recon.mu.Unlock()
}

// Engine 返回当前引擎（nil = 尚未同步/加载失败，工具会给出可操作提示）。
func (rm *reconManager) Engine() *brief.Engine {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	return rm.engine
}

func (rm *reconManager) snapshot() (engine *brief.Engine, rev, loadErr string) {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	return rm.engine, rm.loadedRevision, rm.loadErr
}

// ---- 宿主依赖适配器 ----

// reconIntelAdapter 把 4zreco 的 vulnintel.Store 适配成 4zrecon 的 brief.Intel。
type reconIntelAdapter struct{ store *vulnintel.Store }

func (a reconIntelAdapter) SearchVulns(ctx context.Context, vendor, product, version string, limit int) ([]intel.VulnHit, error) {
	if a.store == nil {
		return nil, fmt.Errorf("漏洞情报库未初始化")
	}
	hits, err := a.store.SearchVulns(ctx, vendor, product, version, limit)
	if err != nil {
		return nil, err
	}
	out := make([]intel.VulnHit, 0, len(hits))
	for _, h := range hits {
		out = append(out, intel.VulnHit{
			CVEID:          h.CVEID,
			Severity:       h.Severity,
			Score:          h.Score,
			EPSS:           h.EPSS,
			EPSSPercentile: h.EPSSPercentile,
			EPSSDate:       h.EPSSDate,
			KEV:            h.KEV,
			Published:      h.Published,
			Title:          h.Title,
			Matched:        h.Matched,
			VersionSeen:    h.VersionSeen,
			VersionInRange: h.VersionInRange,
			Source:         h.Source,
			Cwes:           h.Cwes,
		})
	}
	return out, nil
}

// reconKBAdapter 把 4zreco 的 PostgreSQL KB 适配成 4zrecon 的 brief.KBSearch。
type reconKBAdapter struct{ store *db.KBStore }

func (a reconKBAdapter) Search(_ context.Context, q kb.Query) ([]kb.Hit, error) {
	if a.store == nil {
		return nil, nil
	}
	hits, err := a.store.Search(db.KBSearchQuery{
		Query:    q.Q,
		Tags:     q.Tags,
		Products: q.Products,
		CVEIDs:   q.CVEIDs,
		Limit:    q.Limit,
		Actor:    "recon",
		TaskID:   0,
	})
	if err != nil {
		return nil, err
	}
	out := make([]kb.Hit, 0, len(hits))
	for _, h := range hits {
		if h.KBEntry == nil {
			continue
		}
		out = append(out, kb.Hit{
			Entry: &kb.Entry{
				ID:          fmt.Sprintf("%d", h.ID),
				Title:       h.Title,
				Description: h.Description,
				Detail:      h.Detail,
				Commands:    h.Commands,
				Tags:        h.Tags,
				Products:    h.Products,
				CVEIDs:      h.CVEIDs,
				VulnClasses: h.VulnClasses,
				Platforms:   h.Platforms,
				Source:      h.Source,
			},
			Score: h.Score,
		})
	}
	return out, nil
}

// reconSkillAdapter 把宿主技能索引适配成 brief.SkillIndex（支持运行期注入）。
type reconSkillAdapter struct{ rm *reconManager }

func (a reconSkillAdapter) ByCWE(cwes []string) []string {
	a.rm.mu.RLock()
	idx := a.rm.skills
	a.rm.mu.RUnlock()
	if idx == nil {
		return nil
	}
	return idx.ByCWE(cwes)
}

// reconCweSkillAdapter 把 server.BuildCweSkillIndex 的 map 包成 SkillIndex。
type cweSkillAdapter map[string][]string

func (a cweSkillAdapter) ByCWE(cwes []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range cwes {
		for _, s := range a[strings.ToUpper(strings.TrimSpace(c))] {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

// ---- 对外操作（供 API 与 agent 注入） ----

// ReconSyncNow 触发一趟模板仓同步（手动）。已有趟在跑返回 ErrRunning。
func (m *Manager) ReconSyncNow() error {
	if m == nil || m.recon == nil || m.recon.src == nil {
		return errors.New("4zrecon 模板源未初始化")
	}
	return m.recon.src.Sync(m.recon.sourceConfig(), "")
}

// ReconCancelSync 取消当前同步趟。
func (m *Manager) ReconCancelSync() bool {
	if m == nil || m.recon == nil || m.recon.src == nil {
		return false
	}
	return m.recon.src.Cancel()
}

// ReconRollback 回退到上一次成功同步的提交。
func (m *Manager) ReconRollback() (string, error) {
	if m == nil || m.recon == nil || m.recon.src == nil {
		return "", errors.New("4zrecon 模板源未初始化")
	}
	return m.recon.src.Rollback(m.recon.sourceConfig())
}
