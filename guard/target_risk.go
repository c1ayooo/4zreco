// 目标联动（蜜罐防线第三段，上游同源实现的 target-risk 段）：把资产面已落库的
// 蜜罐目标评估（assets.extra.honeypot，评估产出见 honeyguard.AssessTarget，回读
// 见 db.TargetHoneypotAssessments）接进 preToolUse。本次调用命中的目标（域名/IP）
// 在评估表里挂了「疑似蜜罐」结论时，按评估建议（recommended_action）与
// Policy.TargetMode 决定放行、审计或转人工审批。
//
// 与前两段的分工：applyIntercept 是用户可见的规则面；applyHoneypot 看命令本身
// 的执行模式；本段看「打向谁」——同一命令打向干净资产放行，打向疑似蜜罐资产
// 升级处置。评估证据封顶 high，目标证据本身绝不隔离整个任务，命令风险仍由前两段
// 独立承担。
package guard

import (
	"context"
	"encoding/json"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/Autumn-27/norma/hook"
	"github.com/c1ayooo/4zreco/honeyguard"
	"github.com/c1ayooo/4zreco/intercept"
)

// targetRiskCacheTTL 目标评估快照的缓存存活期（上游同源实现同款 30s）：避免每次
// 工具调用都打 DB。失败即清缓存——旧成功缓存不得在刷新失败后继续充当决策依据。
const targetRiskCacheTTL = 30 * time.Second

// targetSurfaceMax 一次调用最多提取的目标数（上游同源实现 callSurface 同款上限）。
const targetSurfaceMax = 8

// SetTargetRiskLookup 注入蜜罐目标评估查询（server 装配时喂
// pg.TargetHoneypotAssessments）。nil = 停用目标联动（targetOnly guard 本来就不跑
// 这一段，不受影响）。注入会同时清掉旧缓存：换查询函数后不能带着旧实例的快照跑。
// 查询失败不在这里吞掉——错误向上抛，fail-closed 的处置由 applyTargetRisk 决定。
func (g *Guard) SetTargetRiskLookup(fn func() (map[string]honeyguard.TargetAssessment, error)) {
	g.targetMu.Lock()
	defer g.targetMu.Unlock()
	g.targetLookup = fn
	g.targetCache, g.targetCacheAt = nil, time.Time{}
}

// targetAssessments 取目标评估快照（30s TTL 缓存）。fn==nil 返回 (nil, nil)＝停用。
func (g *Guard) targetAssessments() (map[string]honeyguard.TargetAssessment, error) {
	g.targetMu.Lock()
	defer g.targetMu.Unlock()
	if g.targetLookup == nil {
		return nil, nil
	}
	if g.targetCache != nil && time.Since(g.targetCacheAt) < targetRiskCacheTTL {
		return g.targetCache, nil
	}
	m, err := g.targetLookup()
	if err != nil {
		// 刷新失败必须清掉旧成功缓存（上游同源实现同款语义）：DB 抖动期间
		// 不能拿旧证据继续放行。失败结果本身不入缓存，下次调用会重查。
		g.targetCache, g.targetCacheAt = nil, time.Time{}
		return nil, err
	}
	g.targetCache, g.targetCacheAt = m, time.Now()
	return m, nil
}

// applyTargetRisk 是 preToolUse 的第三段（在 applyIntercept 与 applyHoneypot 之后、
// 最终 allow 记录之前调用，见 guard.go）。Enabled=false 或未注入 lookup 或本次
// 调用抽不到目标时静默放行；命中评估表时按 recommended_action 处置：
//
//	pause  → 按 Policy.TargetMode 处置（audit 记审计放行；block 拦截；ask/空转
//	         人工审批，无 interceptor 时直接拦截）；
//	audit/allow → 记审计放行（medium/low 弱信号可见即可，本仓库决定 medium 只
//	         审计不做 restrict）。
//
// 查询失败按 fail-closed 处置：与 pause 同路（TargetMode 决定动作），不把
// 「查不到」当「干净」。
func (g *Guard) applyTargetRisk(ctx context.Context, ev hook.Event, cmd string) hook.Result {
	hp := g.HoneypotPolicy()
	if !hp.Enabled {
		return hook.Result{}
	}
	targets := targetSurface(ev.Input, cmd)
	if len(targets) == 0 {
		return hook.Result{}
	}
	set, err := g.targetAssessments()
	if err != nil {
		log.Printf("[honeypot] target assessment lookup failed: %v", err)
		return g.targetDecision(ctx, ev, cmd, hp.TargetMode,
			"蜜罐评估查询失败，按疑似蜜罐目标 fail-closed 处置："+err.Error(),
			"honeypot-target-lookup-error", nil)
	}
	for _, t := range targets {
		a, ok := set[t]
		if !ok {
			continue
		}
		reason := "疑似蜜罐目标（risk=" + a.RiskLevel + "，建议=" + a.Recommended + "）：" + a.Reason
		tag := "honeypot-target-" + a.RiskLevel
		if a.Recommended == "pause" {
			return g.targetDecision(ctx, ev, cmd, hp.TargetMode, reason, tag, &a)
		}
		// audit/allow：只记审计放行（附信号 ID，复盘能对上具体诱饵类型），
		// 不拦不审批。first-hit 即收口，与上游同源实现一致。
		g.record(ev.ToolName, "allow", "honeypot-target-audit: "+reason+targetSignalSuffix(&a), cmd)
		log.Printf("[honeypot] target audit %s: %s", tag, cmdHeadForLog(cmd))
		return hook.Result{}
	}
	return hook.Result{}
}

// targetDecision 把一次目标命中（或查询失败）按 TargetMode 处置，分支与
// honeypotDecision 同构，区别是结论来自资产面评估而不是命令扫描：
//
//	audit → 记审计放行；
//	block → 拒绝（systemBlockMessage 平台管控前缀，附评估 Reason）；
//	ask/空 → 无 interceptor 直接拒绝；有 interceptor 走 HandleAsk 的人工审批流
//	         （900s 超时、超时 deny），批准后记审计放行。
func (g *Guard) targetDecision(ctx context.Context, ev hook.Event, cmd, mode, reason, tag string, a *honeyguard.TargetAssessment) hook.Result {
	switch mode {
	case honeyguard.ActionAudit:
		g.record(ev.ToolName, "allow", "honeypot-target-audit: "+reason+targetSignalSuffix(a), cmd)
		log.Printf("[honeypot] target audit %s: %s", tag, cmdHeadForLog(cmd))
		return hook.Result{}
	case honeyguard.ActionBlock:
		log.Printf("[honeypot] target block %s: %s", tag, cmdHeadForLog(cmd))
		return g.block(ev.ToolName, systemBlockMessage(reason), cmd)
	default: // ask 或空（默认转人工审批）
		if g.interceptor == nil {
			// 无 DB/单测环境没有审批队列可挂，按拒绝收口（安全侧）。
			log.Printf("[honeypot] target block(no interceptor) %s: %s", tag, cmdHeadForLog(cmd))
			return g.block(ev.ToolName, systemBlockMessage(reason), cmd)
		}
		dec := intercept.Decision{
			Action:         "ask",
			RuleName:       "[蜜罐目标] " + tag,
			Message:        reason,
			TimeoutEnabled: true,
			TimeoutSeconds: 900, // 15 分钟等人工拍板，超时按拒绝收口（安全侧）
			TimeoutAction:  "deny",
		}
		if !g.interceptor.HandleAsk(ctx, intercept.ConvIDFromContext(ctx), dec, ev.ToolName, ev.Input) {
			return g.block(ev.ToolName, systemBlockMessage(reason+"；人工审批未通过（用户拒绝或审批超时）"), cmd)
		}
		g.record(ev.ToolName, "allow", "honeypot-target-approved: "+reason+targetSignalSuffix(a), cmd)
		log.Printf("[honeypot] target ask approved: %s", tag)
		return hook.Result{}
	}
}

// targetSignalSuffix 把评估的信号 ID 列表拼成审计后缀（空评估返回空串——
// 查询失败走 fail-closed 时没有评估可附）。
func targetSignalSuffix(a *honeyguard.TargetAssessment) string {
	if a == nil || len(a.Signals) == 0 {
		return ""
	}
	ids := make([]string, 0, len(a.Signals))
	for _, s := range a.Signals {
		ids = append(ids, s.ID)
	}
	return "；信号: " + strings.Join(ids, ",")
}

// targetSurface 抽出本次调用命中的目标面：input JSON 的 "url" 字段取 host；
// 命令文本里的域名与 IPv4（cmd 由 preToolUse 已按 Bash/shell_open/shell_send
// 拼好，job_start/Monitor 与蜜罐命令扫描同一 shell 等价覆盖面）。最多 8 个，
// 去重小写（上游同源实现 callSurface 同款）。
func targetSurface(input json.RawMessage, cmd string) []string {
	var m map[string]any
	_ = json.Unmarshal(input, &m)
	var targets []string
	if v, ok := m["url"].(string); ok && strings.TrimSpace(v) != "" {
		if host := hostOf(v); host != "" {
			targets = append(targets, host)
		}
	}
	if strings.TrimSpace(cmd) != "" {
		targets = append(targets, hostPattern.FindAllString(cmd, targetSurfaceMax)...)
	}
	return dedupeTargets(targets)
}

// hostPattern 匹配带点号且 TLD 形态合理的域名，或裸 IPv4（上游同源实现同款）。
// 要求至少两个 label，避免把文件路径片段误认成主机名。
var hostPattern = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,24}\b|\b\d{1,3}(?:\.\d{1,3}){3}\b`)

// hostOf 从 URL 字符串取 host（小写）：剥 scheme、路径/查询、userinfo 与端口。
func hostOf(raw string) string {
	s := strings.TrimSpace(raw)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[:i]
	}
	return strings.ToLower(s)
}

// targetKey 归一化查询键，与 db 侧资产键同构（DomainKey：小写、去首尾空白、
// 去结尾根点；IP 文本天然不受影响）。
func targetKey(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

// dedupeTargets 去重（归一化后），上限 targetSurfaceMax。
func dedupeTargets(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = targetKey(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
		if len(out) >= targetSurfaceMax {
			break
		}
	}
	return out
}
