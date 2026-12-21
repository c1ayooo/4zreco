package db

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// ErrTaskScopeNotPending 表示审批动作作用在非 pending 行（已批准/已拒绝/不存在）。
var ErrTaskScopeNotPending = errors.New("scope row is not pending")

// TaskScope is one row of a task's test scope — the coverage denominator and the
// per-task authorization edge. Rows come either from insertAssets (source='auto',
// conservative, one per explicitly-inserted asset) or from the add_task_scope tool
// (source='agent', for company / domain / network / ICP / keyword scope).
const (
	StateScopeApproved = "approved"
	StateScopePending  = "pending"
	StateScopeCoverage = "coverage"
	StateScopeRejected = "rejected"
)

// scope_auto_approve 策略（内部版 v0.12.50 下放）：agent 新增范围时的自动批准口径。
//   - off     ：一律 pending（S1 人工审批语义；公开版历史行为）
//   - covered ：候选已被「已批准的任务范围 / 已批准的企业范围」覆盖时自动批准
//   - all     ：全部自动批准（危险范围校验仍然保留：公共后缀/过宽网段照拒）
const (
	ScopeAutoApproveOff     = "off"
	ScopeAutoApproveCovered = "covered"
	ScopeAutoApproveAll     = "all"
)

// NormalizeScopeAutoApprove 把设置值归一成三种策略，未知值按 covered 处理
// （强归属覆盖自动批准是期望的保守默认，而不是全量放行）。公开版缺省由
// server 层给 all（与内部版一致），运营者可在设置页显式改回 off/covered。
func NormalizeScopeAutoApprove(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case ScopeAutoApproveOff, "none", "false":
		return ScopeAutoApproveOff
	case ScopeAutoApproveAll, "always", "true", "on":
		return ScopeAutoApproveAll
	default:
		return ScopeAutoApproveCovered
	}
}

// scopeAutoApproveMode 读取装配时注入的策略；未注入（测试/库层直用）按 off。
func (s *AssetStore) scopeAutoApproveMode() string {
	if s.scopeAutoApprove == nil {
		return ScopeAutoApproveOff
	}
	return NormalizeScopeAutoApprove(s.scopeAutoApprove())
}

// autoApproveDecision 按当前策略判断一条 agent 申请是否应自动批准，并返回
// 写进 reason 的审计说明。手动（operator）申请不走这里——它本身就是批准动作。
func (s *AssetStore) autoApproveDecision(taskID int64, cand TaskScope, source string) (bool, string) {
	if source != "agent" {
		return false, ""
	}
	switch s.scopeAutoApproveMode() {
	case ScopeAutoApproveAll:
		return true, "[自动批准] scope_auto_approve=all（全量放行，危险范围校验仍生效）"
	case ScopeAutoApproveCovered:
		if covered, evidence := s.scopeCandidateCovered(s.loadScopeCoverage(taskID), cand); covered {
			return true, "[自动批准] 命中已批准归属：" + evidence
		}
	}
	return false, ""
}

// appendScopeNote 在 reason 末尾追加审计说明，保留运营者/模型的原始依据。
func appendScopeNote(reason, note string) string {
	reason = strings.TrimSpace(reason)
	if note == "" {
		return reason
	}
	if reason == "" {
		return note
	}
	return reason + "\n" + note
}

// scopeCoverage 是一次性加载的「已批准归属」快照，供候选范围覆盖判定复用，
// 避免逐条候选重复查库（Reconcile 一次评估几十条 pending 行）。
type scopeCoverage struct {
	domains        []string
	nets           []*net.IPNet
	companyDomains []string
	companyNets    []*net.IPNet
	// companyIDs 是任务关联企业，用于查「企业资产已登记」的强归属证据
	// （自有 APK 域名、app 资产显式 company_id 等，不必先进 company_scope）。
	companyIDs []int64
}

// loadScopeCoverage 读取任务已批准范围 + 任务关联企业的已批准范围。
// 任务关联企业 = 已批准的 kind=company 范围行 ∪ 已挂到任务上的资产 company_id。
func (s *AssetStore) loadScopeCoverage(taskID int64) scopeCoverage {
	var cov scopeCoverage
	rows, err := s.db.Query(`SELECT kind, COALESCE(domain,''), COALESCE(net::text,'')
FROM task_scope
WHERE task_id=$1 AND state='approved' AND source <> 'auto'`, taskID)
	if err == nil {
		for rows.Next() {
			var kind, domain, netText string
			if rows.Scan(&kind, &domain, &netText) != nil {
				continue
			}
			switch kind {
			case "ip", "cidr":
				if _, n, e := net.ParseCIDR(netText); e == nil {
					cov.nets = append(cov.nets, n)
				}
			default:
				if d := DomainKey(domain); d != "" {
					cov.domains = append(cov.domains, d)
				}
			}
		}
		if err := rows.Err(); err != nil {
			// 迭代中断：保留已解析的部分范围。缺行只会收紧覆盖判定（fail-closed），
			// 与 Scan 失败跳过单行的 best-effort 口径一致；留痕供诊断。
			log.Printf("[task_scope] 范围覆盖迭代中断（保留部分结果）: %v", err)
		}
		rows.Close()
	}
	companyIDs := s.taskCompanyIDs(taskID)
	cov.companyIDs = companyIDs
	if len(companyIDs) == 0 {
		return cov
	}
	rows, err = s.db.Query(`SELECT kind, COALESCE(domain,''), COALESCE(net::text,'')
FROM company_scope WHERE state='approved' AND company_id = ANY($1::bigint[])`, companyIDs)
	if err != nil {
		return cov
	}
	defer rows.Close()
	for rows.Next() {
		var kind, domain, netText string
		if rows.Scan(&kind, &domain, &netText) != nil {
			continue
		}
		switch kind {
		case "ip", "cidr":
			if _, n, e := net.ParseCIDR(netText); e == nil {
				cov.companyNets = append(cov.companyNets, n)
			}
		case "domain":
			if d := DomainKey(domain); d != "" {
				cov.companyDomains = append(cov.companyDomains, d)
			}
		}
	}
	if err := rows.Err(); err != nil {
		// 同上：迭代中断保留部分范围，缺行 fail-closed。
		log.Printf("[task_scope] 范围覆盖迭代中断（保留部分结果）: %v", err)
	}
	return cov
}

// taskCompanyIDs 返回与任务关联的企业：已批准的 company 范围行，以及任务资产
// 上已登记的 company_id（资产能挂到任务，说明它已在批准范围内）。
func (s *AssetStore) taskCompanyIDs(taskID int64) []int64 {
	rows, err := s.db.Query(`SELECT DISTINCT company_id FROM (
  SELECT company_id FROM task_scope
   WHERE task_id=$1 AND kind='company' AND state='approved' AND company_id IS NOT NULL
  UNION
  SELECT company_id FROM assets
   WHERE $1 = ANY(task_ids) AND company_id IS NOT NULL
) x`, taskID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		// 迭代中断：保留已读出的企业 id。少一个企业只会少一份覆盖证据，
		// 收紧而非放行。
		log.Printf("[task_scope] 企业覆盖迭代中断（保留部分结果）: %v", err)
	}
	return ids
}

// coversDomain reports whether host is the approved domain or one of its
// subdomains. Evidence names the approved row so the audit trail says why.
func (c scopeCoverage) coversDomain(host string) (bool, string) {
	for _, d := range c.domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true, "任务已批准范围 " + d
		}
	}
	for _, d := range c.companyDomains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true, "企业已批准范围 " + d
		}
	}
	return false, ""
}

// coversNet reports whether candidate is equal to or a subnet of an approved
// network. A broader candidate (e.g. /16 over an approved /24) is NOT covered.
func (c scopeCoverage) coversNet(candidate *net.IPNet) (bool, string) {
	ones, _ := candidate.Mask.Size()
	for _, n := range c.nets {
		if a, _ := n.Mask.Size(); ones >= a && n.Contains(candidate.IP) {
			return true, "任务已批准网段 " + n.String()
		}
	}
	for _, n := range c.companyNets {
		if a, _ := n.Mask.Size(); ones >= a && n.Contains(candidate.IP) {
			return true, "企业已批准网段 " + n.String()
		}
	}
	return false, ""
}

// ownedAssetDomainEvidence 查「企业资产已登记」的强归属证据：候选域名等于某个
// 企业资产的 domain/root_domain，或落在其 root_domain 之下。
func (s *AssetStore) ownedAssetDomainEvidence(companyIDs []int64, host string) (bool, string) {
	if len(companyIDs) == 0 || host == "" {
		return false, ""
	}
	var hit bool
	err := s.db.QueryRow(`SELECT EXISTS(
  SELECT 1 FROM assets
  WHERE company_id = ANY($1::bigint[])
    AND (lower(COALESCE(domain,''))=$2
      OR lower(COALESCE(root_domain,''))=$2
      OR $2 LIKE '%.'||lower(COALESCE(root_domain,'')))
)`, companyIDs, host).Scan(&hit)
	if err != nil || !hit {
		return false, ""
	}
	return true, "企业资产已登记域名 " + host
}

// ownedAssetIPEvidence 只认单主机 IP 且与企业已登记资产完全一致；候选网段不靠
// 单条资产 IP 推断覆盖。
func (s *AssetStore) ownedAssetIPEvidence(companyIDs []int64, n *net.IPNet) (bool, string) {
	if len(companyIDs) == 0 || n == nil {
		return false, ""
	}
	ones, bits := n.Mask.Size()
	if ones != bits {
		return false, ""
	}
	ip := n.IP.String()
	var hit bool
	err := s.db.QueryRow(`SELECT EXISTS(
  SELECT 1 FROM assets WHERE company_id = ANY($1::bigint[]) AND COALESCE(ip,'')=$2
)`, companyIDs, ip).Scan(&hit)
	if err != nil || !hit {
		return false, ""
	}
	return true, "企业资产已登记 IP " + ip
}

// scopeCandidateCovered 判断一条候选范围是否已被已批准的归属证据覆盖。
// company / icp / keyword 属于宽授权或非主机口径，covered 模式下保持 pending，
// 只有 all 模式才自动批准。
func (s *AssetStore) scopeCandidateCovered(cov scopeCoverage, cand TaskScope) (bool, string) {
	switch cand.Kind {
	case "root_domain", "subdomain", "domain":
		host := DomainKey(cand.Domain)
		if host == "" {
			host = DomainKey(cand.Value)
		}
		if host == "" || net.ParseIP(host) != nil || IsAutoScopeInfraHost(host) {
			return false, ""
		}
		if covered, evidence := cov.coversDomain(host); covered {
			return true, evidence
		}
		return s.ownedAssetDomainEvidence(cov.companyIDs, host)
	case "ip", "cidr":
		netText := strings.TrimSpace(cand.Net)
		if netText == "" {
			netText = strings.TrimSpace(cand.Value)
		}
		_, n, err := net.ParseCIDR(netText)
		if err != nil {
			return false, ""
		}
		if covered, evidence := cov.coversNet(n); covered {
			return true, evidence
		}
		return s.ownedAssetIPEvidence(cov.companyIDs, n)
	}
	return false, ""
}

type TaskScope struct {
	ID        int64  `json:"id"`
	TaskID    int64  `json:"task_id"`
	Kind      string `json:"kind"` // company|root_domain|subdomain|ip|cidr|icp|keyword
	CompanyID *int64 `json:"company_id,omitempty"`
	// CompanyName is resolved for kind=company so callers can label a scope row
	// without a second lookup. Empty when the row is not a company reference.
	CompanyName string `json:"company_name,omitempty"`
	Domain      string `json:"domain,omitempty"`
	Net         string `json:"net,omitempty"`
	Value       string `json:"value,omitempty"`
	Source      string `json:"source"`
	// State 是 S1 审批状态：approved 才进入授权白名单；pending 等待运营者；
	// coverage 只用于覆盖统计；rejected 不再放行。
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// stripHostPort drops a trailing :port from a host:port / ip:port / [ipv6]:port
// value, returning the bare host. Bare hosts, bare IPs (v4 or v6, whose colons make
// them ambiguous), and anything not in host:port form are returned unchanged. Scope
// is host/net based, so the port from a target like "10.0.188.136:3000" or
// "api.example.com:8080" is simply discarded rather than baked into the key.
func stripHostPort(v string) string {
	v = strings.TrimSpace(v)
	if host, _, err := net.SplitHostPort(v); err == nil {
		return host
	}
	return v
}

// ipToHostCIDR turns a bare IP into its single-host CIDR (/32 or /128). "" if invalid.
func ipToHostCIDR(ip string) string {
	ip = strings.TrimSpace(ip)
	p := net.ParseIP(ip)
	if p == nil {
		return ""
	}
	if p.To4() != nil {
		return ip + "/32"
	}
	return ip + "/128"
}

// upsertTaskScope inserts one scope row idempotently (uq_task_scope). A duplicate is
// silently ignored. taskID<=0 or empty kind → no-op.
func (s *AssetStore) upsertTaskScopeResult(ts TaskScope) (bool, error) {
	if ts.TaskID <= 0 || ts.Kind == "" {
		return false, nil
	}
	var domainVal, netVal, companyVal, valueVal any
	if ts.Domain != "" {
		domainVal = ts.Domain
	}
	if ts.Net != "" {
		netVal = ts.Net
	}
	if ts.CompanyID != nil && *ts.CompanyID > 0 {
		companyVal = *ts.CompanyID
	}
	if ts.Value != "" {
		valueVal = ts.Value
	}
	src := ts.Source
	if src == "" {
		src = "auto"
	}
	state := ts.State
	switch state {
	case StateScopeApproved, StateScopePending, StateScopeCoverage, StateScopeRejected:
	default:
		state = StateScopeApproved
	}
	query := `
INSERT INTO task_scope(task_id, kind, company_id, domain, net, value, source, state, reason)
VALUES ($1,$2,$3,$4,$5::cidr,$6,$7,$8,NULLIF($9,''))
ON CONFLICT DO NOTHING`
	var (
		result sql.Result
		err    error
	)
	if s.tx != nil {
		result, err = s.tx.Exec(query, ts.TaskID, ts.Kind, companyVal, domainVal, netVal, valueVal, src, state, ts.Reason)
	} else {
		result, err = s.db.Exec(query, ts.TaskID, ts.Kind, companyVal, domainVal, netVal, valueVal, src, state, ts.Reason)
	}
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

func (s *AssetStore) upsertTaskScope(ts TaskScope) error {
	_, err := s.upsertTaskScopeResult(ts)
	return err
}

// AddAutoScope records the conservative task scope implied by ONE explicitly-inserted
// asset item (source='auto'). MUST be called only from insertAssets' top-level loop —
// never from a db-layer side effect (linkHostAssets), so派生资产不会盲目扩大范围。
// Rule: scope granularity follows the asset's own type. taskID<=0 → no-op.
func (s *AssetStore) AddAutoScope(taskID int64, assetType, domain, rawURL, ip string) error {
	if taskID <= 0 {
		return nil
	}
	// 归属闸门（v0.4.71 下放 v0.9.14）：自动入范围必须归属于任务基线——域名同根域、
	// IP 落在基线网段、或任务声明了 company 范围；公共基础设施/CDN 一律不收。
	// 没有基线的老任务保持旧行为（允许自动扩），避免误伤存量工作流。
	if !s.autoScopeAllowed(taskID, assetType, domain, rawURL, ip) {
		return nil
	}
	switch assetType {
	case "root_domain":
		if d := DomainKey(domain); d != "" {
			return s.upsertTaskScope(TaskScope{TaskID: taskID, Source: "auto", State: StateScopeCoverage, Kind: "root_domain", Domain: d})
		}
	case "subdomain":
		if d := DomainKey(domain); d != "" {
			return s.upsertTaskScope(TaskScope{TaskID: taskID, Source: "auto", State: StateScopeCoverage, Kind: "subdomain", Domain: d})
		}
	case "service", "endpoint":
		host := domain
		if host == "" && rawURL != "" {
			host, _, _ = parseURL(normalizeURL(rawURL))
		}
		host = DomainKey(host)
		if host != "" && net.ParseIP(host) == nil {
			return s.upsertTaskScope(TaskScope{TaskID: taskID, Source: "auto", State: StateScopeCoverage, Kind: "subdomain", Domain: host})
		}
		// IP-literal host or no host → fall back to ip scope if we have one.
		if c := ipToHostCIDR(ip); c != "" {
			return s.upsertTaskScope(TaskScope{TaskID: taskID, Source: "auto", State: StateScopeCoverage, Kind: "ip", Net: c})
		}
	case "ip":
		if c := ipToHostCIDR(ip); c != "" {
			return s.upsertTaskScope(TaskScope{TaskID: taskID, Source: "auto", State: StateScopeCoverage, Kind: "ip", Net: c})
		}
	}
	return nil
}

// AddAgentScope parses a (kind,value) pair and records it as task scope.
// source is "agent" when called from an LLM tool, "manual" from the UI.
// company: value = company name or id (must already exist). root_domain/subdomain:
// value = a domain. ip/cidr: value = an IP or CIDR (bare IP → /32,/128).
func (s *AssetStore) AddAgentScope(taskID int64, kind, value, reason, source string) (TaskScope, error) {
	if source == "" {
		source = "agent"
	}
	state := StateScopeApproved
	if source == "agent" {
		state = StateScopePending
	}
	ts := TaskScope{TaskID: taskID, Kind: kind, Source: source, State: state, Reason: reason}
	if taskID <= 0 {
		return ts, fmt.Errorf("需要 task_id")
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return ts, fmt.Errorf("value 不能为空")
	}
	switch kind {
	case "company":
		if s.company == nil {
			return ts, fmt.Errorf("company store 未启用")
		}
		var comp *Company
		var err error
		if id, e := strconv.ParseInt(value, 10, 64); e == nil {
			comp, err = s.company.GetCompany(id)
		} else {
			comp, err = s.company.GetCompanyByName(value)
		}
		if err != nil {
			return ts, err
		}
		if comp == nil {
			return ts, fmt.Errorf("company 不存在: %s（先用 list_companies 确认，或建好企业）", value)
		}
		ts.CompanyID = &comp.ID
	case "root_domain":
		d := DomainKey(stripHostPort(value))
		if d == "" {
			return ts, fmt.Errorf("无效根域: %s", value)
		}
		if suf, _ := publicsuffix.PublicSuffix(d); suf == d {
			return ts, fmt.Errorf("不能用公共后缀作为范围: %s", value)
		}
		root, _ := RootDomain(d)
		if root == "" {
			root = d
		}
		ts.Domain = root
	case "subdomain":
		d := DomainKey(stripHostPort(value))
		if d == "" {
			return ts, fmt.Errorf("无效子域: %s", value)
		}
		if suf, _ := publicsuffix.PublicSuffix(d); suf == d {
			return ts, fmt.Errorf("不能用公共后缀作为范围: %s", value)
		}
		ts.Domain = d
	case "ip", "cidr":
		v := value
		if !strings.Contains(v, "/") {
			v = ipToHostCIDR(stripHostPort(v))
			ts.Kind = "ip"
		} else {
			ts.Kind = "cidr"
		}
		if v == "" {
			return ts, fmt.Errorf("无效 ip/cidr: %s", value)
		}
		ip, ipnet, err := net.ParseCIDR(v)
		if err != nil {
			return ts, fmt.Errorf("无效 ip/cidr: %s", value)
		}
		ones, bits := ipnet.Mask.Size()
		if bits == 32 {
			// 公网 IPv4 至少 /16；私网允许 /8（S0，防止 0.0.0.0/0 一刀切）。
			if ip.IsPrivate() {
				if ones < 8 {
					return ts, fmt.Errorf("私网网段过宽(需 >= /8): %s", value)
				}
			} else if ones < 16 {
				return ts, fmt.Errorf("公网网段过宽(需 >= /16): %s", value)
			}
		} else if bits == 128 && ones < 32 {
			return ts, fmt.Errorf("IPv6 网段过宽(需 >= /32): %s", value)
		}
		ts.Net = ipnet.String()
	case "icp", "keyword":
		parsed, err := ParseScopeInput(ScopeInput{Kind: kind, Value: value})
		if err != nil {
			return ts, err
		}
		ts.Value = parsed.Value
	default:
		return ts, fmt.Errorf("不支持的 kind: %s（company/root_domain/subdomain/ip/cidr/icp/keyword）", kind)
	}
	// agent 申请在写入前先按策略判定：covered 命中已批准归属才自动批准，
	// all 全量放行；其余仍走 pending 审批。审计说明追加在原 reason 之后。
	if source == "agent" {
		if ok, note := s.autoApproveDecision(taskID, ts, source); ok {
			ts.State = StateScopeApproved
			ts.Reason = appendScopeNote(ts.Reason, note)
		}
		// 同一任务的存量 pending 行也按当前策略收口（策略调宽后无需逐条点击）。
		_, _ = s.reconcileAutoApprovableScopes(taskID)
	}
	if err := s.upsertTaskScope(ts); err != nil {
		return ts, err
	}
	// 冲突（同一条范围已存在）时以库里现有状态为准：已批准保持批准，待批保持
	// 待批，已拒绝再次申请直接告知模型（不把 rejected 悄悄翻回 pending）。
	if id, state, existingReason, err := s.lookupTaskScope(ts); err == nil && id > 0 {
		ts.ID, ts.State = id, state
		if existingReason != "" {
			ts.Reason = existingReason
		}
		// 自动发现只算 coverage：显式申请同一条范围时升级它，否则申请会被
		// ON CONFLICT 静默吞掉。升级后的状态必须重新按当前策略判定，否则
		// covered/all 的自动批准会在这一步被无条件改回 pending（agent 先
		// insert_assets 再 add_task_scope 的常见路径）。
		if state == StateScopeCoverage {
			nextState := StateScopePending
			extra := ""
			if ok, note := s.autoApproveDecision(taskID, ts, source); ok {
				nextState = StateScopeApproved
				extra = "\n" + note
			} else if source != "agent" {
				// 运营者在界面上显式添加：本来就是批准动作，不再要求二次审批。
				nextState = StateScopeApproved
			}
			note := "\n[申请] " + strings.TrimSpace(reason)
			q := `UPDATE task_scope SET state=$3, reason=COALESCE(reason,'')||$2||$4
WHERE id=$1 AND state='coverage'`
			var uerr error
			if s.tx != nil {
				_, uerr = s.tx.Exec(q, id, note, nextState, extra)
			} else {
				_, uerr = s.db.Exec(q, id, note, nextState, extra)
			}
			if uerr == nil {
				ts.State = nextState
				ts.Reason = strings.TrimSpace(ts.Reason + note + extra)
			}
		}
	}
	if ts.State == StateScopeRejected {
		return ts, fmt.Errorf("该范围已被运营者拒绝（%s）；如确属目标请让运营者在任务范围里手动添加，不要重复申请", ts.Reason)
	}
	return ts, nil
}

// lookupTaskScope resolves the row id/state for a scope key after an idempotent
// upsert. Empty id means the row is not visible (DB error / transaction issue).
func (s *AssetStore) lookupTaskScope(ts TaskScope) (int64, string, string, error) {
	companyID := int64(0)
	if ts.CompanyID != nil {
		companyID = *ts.CompanyID
	}
	q := `SELECT id, COALESCE(state,'approved'), COALESCE(reason,'')
FROM task_scope
WHERE task_id=$1 AND kind=$2 AND COALESCE(domain,'')=$3
  AND COALESCE(net::text,'')=$4 AND COALESCE(company_id,0)=$5 AND COALESCE(value,'')=$6
ORDER BY id LIMIT 1`
	var id int64
	var state, reason string
	var err error
	if s.tx != nil {
		err = s.tx.QueryRow(q, ts.TaskID, ts.Kind, ts.Domain, ts.Net, companyID, ts.Value).Scan(&id, &state, &reason)
	} else {
		err = s.db.QueryRow(q, ts.TaskID, ts.Kind, ts.Domain, ts.Net, companyID, ts.Value).Scan(&id, &state, &reason)
	}
	return id, state, reason, err
}

// SetTaskScopeState approves/rejects one pending scope row. Only pending rows can
// transition; an already-approved/rejected or missing row returns
// ErrTaskScopeNotPending so the API can answer 409/404 instead of pretending success.
func (s *AssetStore) SetTaskScopeState(taskID, scopeID int64, state, actor string) (TaskScope, error) {
	if state != StateScopeApproved && state != StateScopeRejected {
		return TaskScope{}, fmt.Errorf("unsupported scope state %q", state)
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "operator"
	}
	note := "\n[审批] 已批准（" + actor + "）"
	if state == StateScopeRejected {
		note = "\n[审批] 已拒绝（" + actor + "）"
	}
	res, err := s.db.Exec(`UPDATE task_scope
SET state=$3, reason=COALESCE(reason,'')||$4
WHERE id=$1 AND task_id=$2 AND state='pending'`, scopeID, taskID, state, note)
	if err != nil {
		return TaskScope{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return TaskScope{}, ErrTaskScopeNotPending
	}
	return s.getTaskScopeByID(taskID, scopeID)
}

// TaskScopeExists reports whether a scope row belongs to the task (used to map
// approval conflicts to 404 vs 409).
func (s *AssetStore) TaskScopeExists(taskID, scopeID int64) (bool, error) {
	var ok bool
	err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM task_scope WHERE id=$1 AND task_id=$2)`, scopeID, taskID).Scan(&ok)
	return ok, err
}

// ReconcileAutoApprovableScopes 按当前 scope_auto_approve 策略把任务里可自动批准
// （all 模式下为全部）的 pending 行改为 approved，返回处理条数。策略 off 时为 0。
// 供任务范围列表、任务启动与工具写入时调用：策略调宽后存量 pending 无需逐条点击。
func (s *AssetStore) ReconcileAutoApprovableScopes(taskID int64) (int, error) {
	if taskID <= 0 {
		return 0, nil
	}
	return s.reconcileAutoApprovableScopes(taskID)
}

func (s *AssetStore) reconcileAutoApprovableScopes(taskID int64) (int, error) {
	mode := s.scopeAutoApproveMode()
	if mode == ScopeAutoApproveOff {
		return 0, nil
	}
	rows, err := s.db.Query(`SELECT id, kind, COALESCE(domain,''), COALESCE(net::text,''), COALESCE(value,'')
FROM task_scope WHERE task_id=$1 AND state='pending' ORDER BY id`, taskID)
	if err != nil {
		return 0, err
	}
	type pendingScope struct {
		id   int64
		cand TaskScope
	}
	var list []pendingScope
	for rows.Next() {
		var p pendingScope
		if rows.Scan(&p.id, &p.cand.Kind, &p.cand.Domain, &p.cand.Net, &p.cand.Value) == nil {
			list = append(list, p)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		// 迭代中断时不再自动批准（与查询失败 return 0, err 同口径）。
		return 0, err
	}
	if len(list) == 0 {
		return 0, nil
	}
	var cov scopeCoverage
	if mode == ScopeAutoApproveCovered {
		cov = s.loadScopeCoverage(taskID)
	}
	approved := 0
	var firstErr error
	for _, p := range list {
		evidence := "scope_auto_approve=all（全量放行）"
		if mode == ScopeAutoApproveCovered {
			var ok bool
			if ok, evidence = s.scopeCandidateCovered(cov, p.cand); !ok {
				continue
			}
		} else if IsAutoScopeInfraHost(p.cand.Domain) {
			// all 模式也不收编公共基础设施域（见 autoScopeInfra 注释）。
			continue
		}
		q := `UPDATE task_scope SET state='approved',
reason=COALESCE(reason,'')||$2
WHERE id=$1 AND state='pending'`
		var res sql.Result
		if s.tx != nil {
			res, err = s.tx.Exec(q, p.id, "\n"+evidence)
		} else {
			res, err = s.db.Exec(q, p.id, "\n"+evidence)
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if n, _ := res.RowsAffected(); n > 0 {
			approved++
		}
	}
	return approved, firstErr
}

func (s *AssetStore) getTaskScopeByID(taskID, scopeID int64) (TaskScope, error) {
	var t TaskScope
	var cid int64
	err := s.db.QueryRow(`
SELECT ts.id, ts.task_id, ts.kind, COALESCE(ts.company_id,0), COALESCE(c.name,''), COALESCE(ts.domain,''),
       COALESCE(ts.net::text,''), COALESCE(ts.value,''), ts.source, ts.state, COALESCE(ts.reason,'')
FROM task_scope ts
LEFT JOIN companies c ON c.id=ts.company_id
WHERE ts.task_id=$1 AND ts.id=$2`, taskID, scopeID).
		Scan(&t.ID, &t.TaskID, &t.Kind, &cid, &t.CompanyName, &t.Domain, &t.Net, &t.Value, &t.Source, &t.State, &t.Reason)
	if err != nil {
		return TaskScope{}, err
	}
	if cid > 0 {
		t.CompanyID = &cid
	}
	return t, nil
}

// DeleteTaskScope removes a single scope row by id, scoped to the given task.
// Returns whether a row was actually deleted.
func (s *AssetStore) DeleteTaskScope(taskID, scopeID int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM task_scope WHERE id=$1 AND task_id=$2`, scopeID, taskID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ListTaskScope returns all scope rows for a task.
func (s *AssetStore) ListTaskScope(taskID int64) ([]TaskScope, error) {
	rows, err := s.db.Query(`
SELECT ts.id, ts.kind, COALESCE(ts.company_id,0), COALESCE(c.name,''), COALESCE(ts.domain,''),
       COALESCE(ts.net::text,''), COALESCE(ts.value,''), ts.source, ts.state, COALESCE(ts.reason,'')
FROM task_scope ts
LEFT JOIN companies c ON c.id=ts.company_id
WHERE ts.task_id=$1 ORDER BY ts.id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TaskScope{}
	for rows.Next() {
		var t TaskScope
		var cid int64
		if err := rows.Scan(&t.ID, &t.Kind, &cid, &t.CompanyName, &t.Domain, &t.Net, &t.Value, &t.Source, &t.State, &t.Reason); err != nil {
			return nil, err
		}
		t.TaskID = taskID
		if cid > 0 {
			t.CompanyID = &cid
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CoverageAsset is one in-scope asset (used for the untested backlog sample).
type CoverageAsset struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Label string `json:"label"`
	// Tested 表示该资产已被事实锚点覆盖（覆盖矩阵用；旧查询不扫描此列）。
	Tested bool `json:"tested,omitempty"`
}

// CoverageByType is per-asset-type coverage: total in scope vs tested.
type CoverageByType struct {
	Type   string `json:"type"`
	Total  int    `json:"total"`
	Tested int    `json:"tested"`
}

// Coverage is a task's rough asset test coverage — a reference figure for the agent,
// NOT a precise metric. Denominator = assets matching any active task_scope row;
// Tested = those anchored to at least one fact node in the exploration.
type Coverage struct {
	Enabled     bool             `json:"enabled"`     // 资产覆盖度功能是否开启；false 时其余字段为零值
	ScopeRows   int              `json:"scope_rows"`  // 0 → 范围未锚定
	Denominator int              `json:"denominator"` // 范围内资产数
	Tested      int              `json:"tested"`      // 已测(约)
	Pct         *float64         `json:"pct"`         // 覆盖度；分母 0 时 null
	ByType      []CoverageByType `json:"by_type"`     // 按资产类型的 总数/已测
}

// CoverageEnabled reports whether a task has the asset-coverage feature turned on
// (tasks.coverage_enabled). Missing row / error → true (fail open to the default),
// so unknown/legacy tasks keep the historical behavior. taskID<=0 → true.
func (s *AssetStore) CoverageEnabled(taskID int64) bool {
	if taskID <= 0 {
		return true
	}
	var enabled bool
	if err := s.db.QueryRow(`SELECT COALESCE(coverage_enabled,true) FROM tasks WHERE id=$1`, taskID).Scan(&enabled); err != nil {
		return true
	}
	return enabled
}

// task_scope→assets match predicate, reused by the count / by-type / untested queries. $1=taskID.
const covTargetCTE = `
target AS (
  SELECT DISTINCT a.id, a.type,
         COALESCE(a.url, a.domain, a.ip, a.app_name, a.root_domain, '') AS label
  FROM assets a
  JOIN task_scope ts ON ts.task_id = $1 AND ts.state='approved' AND ts.source <> 'auto' AND (
       (ts.kind='company'     AND a.company_id = ts.company_id)
    OR (ts.kind='root_domain' AND a.root_domain = ts.domain)
    OR (ts.kind='subdomain'   AND a.domain = ts.domain)
    OR (ts.kind IN ('ip','cidr') AND ts.net >>= try_inet(a.ip))
    OR (ts.kind='icp' AND (
         lower(regexp_replace(COALESCE(a.icp,''), '[[:space:]]+', '', 'g')) = ts.value
         OR lower(regexp_replace(COALESCE(a.app_icp,''), '[[:space:]]+', '', 'g')) = ts.value
       ))
  )
),
tested AS (
  SELECT DISTINCT ea.asset_id
  FROM exploration_anchors ea
  JOIN exploration_nodes en ON en.id = ea.node_id
  WHERE en.exploration_id = $2 AND en.kind = 'fact'
)`

// TaskCoverage computes rough per-type coverage for a task. taskID indexes
// task_scope + assets; expID indexes the fact anchors. Reference figure only.
func (s *AssetStore) TaskCoverage(taskID, expID int64) (*Coverage, error) {
	cov := &Coverage{ByType: []CoverageByType{}}
	_ = s.db.QueryRow(`SELECT count(*) FROM task_scope WHERE task_id=$1 AND state='approved' AND source <> 'auto'`, taskID).Scan(&cov.ScopeRows)
	rows, err := s.db.Query(`WITH `+covTargetCTE+`
SELECT t.type, count(*) AS total,
       count(*) FILTER (WHERE t.id IN (SELECT asset_id FROM tested)) AS tested
FROM target t GROUP BY t.type ORDER BY t.type`, taskID, expID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var bt CoverageByType
		if err := rows.Scan(&bt.Type, &bt.Total, &bt.Tested); err != nil {
			return nil, err
		}
		cov.ByType = append(cov.ByType, bt)
		cov.Denominator += bt.Total
		cov.Tested += bt.Tested
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if cov.Denominator > 0 {
		p := float64(cov.Tested) / float64(cov.Denominator)
		cov.Pct = &p
	}
	return cov, nil
}

// ---------------------------------------------------------------------------
// Coverage graph — a force-directed view of a task's in-scope assets.
// ---------------------------------------------------------------------------

// CoverageGraphNode is one node of the asset coverage graph. Node identity is a
// string key: an asset row is "a:<id>", a company is "c:<id>", and a root domain
// with no asset row of its own is the synthetic "r:<domain>". Out-of-scope
// connector nodes (roots pulled in only to link subdomains, and the companies
// above them) carry InScope=false and are rendered gray.
type CoverageGraphNode struct {
	Key         string `json:"key"`
	Kind        string `json:"kind"` // company|root_domain|subdomain|ip|service|app|endpoint
	Label       string `json:"label"`
	Tested      bool   `json:"tested"`
	InScope     bool   `json:"in_scope"`
	AssetID     int64  `json:"asset_id,omitempty"` // 0 for company / synthetic root
	CompanyID   int64  `json:"company_id,omitempty"`
	Domain      string `json:"domain,omitempty"`
	RootDomain  string `json:"root_domain,omitempty"`
	IP          string `json:"ip,omitempty"`
	URL         string `json:"url,omitempty"`
	Port        int    `json:"port,omitempty"`
	ServiceType string `json:"service_type,omitempty"`
	AppName     string `json:"app_name,omitempty"`
	PageTitle   string `json:"page_title,omitempty"`
	StatusCode  int    `json:"status_code,omitempty"`
}

// CoverageGraphEdge is a child→parent containment link (endpoint→service→
// subdomain/ip→root_domain→company, app→company).
type CoverageGraphEdge struct {
	Src string `json:"src"`
	Dst string `json:"dst"`
}

// CoverageGraphData is the whole graph for one task.
type CoverageGraphData struct {
	Nodes []CoverageGraphNode `json:"nodes"`
	Edges []CoverageGraphEdge `json:"edges"`
}

func assetKey(id int64) string   { return "a:" + strconv.FormatInt(id, 10) }
func companyKey(id int64) string { return "c:" + strconv.FormatInt(id, 10) }

// hostPortOf returns the (host, port) a service / endpoint node hangs off — the
// domain if set, otherwise the URL host, otherwise the IP.
func hostPortOf(n *CoverageGraphNode) (string, int) {
	host, port := n.Domain, n.Port
	if host == "" && n.URL != "" {
		h, p, _ := parseURL(normalizeURL(n.URL))
		host = h
		if port == 0 {
			port = p
		}
	}
	if host == "" {
		host = n.IP
	}
	return host, port
}

// BuildCoverageGraph assembles the full coverage graph for a task and its direct
// read-only sources: every in-scope asset plus connector root domains/companies,
// with current-or-source fact anchors reflected in Tested. The legacy expID
// argument is retained for API compatibility; the task registry is authoritative.
func (s *AssetStore) BuildCoverageGraph(taskID, _ int64) (*CoverageGraphData, error) {
	g := &CoverageGraphData{Nodes: []CoverageGraphNode{}, Edges: []CoverageGraphEdge{}}
	if taskID <= 0 {
		return g, nil
	}
	rows, err := s.db.Query(`WITH `+contextCoverageCTE+`
SELECT a.id, a.type, COALESCE(a.company_id,0),
       COALESCE(a.domain,''), COALESCE(a.root_domain,''), COALESCE(a.ip,''),
       COALESCE(a.url,''), COALESCE(a.port,0), COALESCE(a.service_type,''),
       COALESCE(a.app_name,''), COALESCE(a.page_title,''), COALESCE(a.status_code,0),
       (a.id IN (SELECT asset_id FROM tested)) AS tested
FROM assets a JOIN target t ON t.id = a.id
ORDER BY a.id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byKey := map[string]*CoverageGraphNode{}
	rootByDomain := map[string]string{} // root domain → node key
	subByDomain := map[string]string{}  // subdomain    → node key
	ipByAddr := map[string]string{}     // ip literal   → node key
	svcByHostPort := map[string]string{}
	svcByHost := map[string]string{}
	companyIDs := map[int64]bool{} // referenced company ids (need a node)

	add := func(n CoverageGraphNode) *CoverageGraphNode {
		if _, ok := byKey[n.Key]; ok {
			return byKey[n.Key]
		}
		g.Nodes = append(g.Nodes, n)
		p := &g.Nodes[len(g.Nodes)-1]
		byKey[n.Key] = p
		return p
	}

	for rows.Next() {
		var n CoverageGraphNode
		var companyID int64
		if err := rows.Scan(&n.AssetID, &n.Kind, &companyID,
			&n.Domain, &n.RootDomain, &n.IP, &n.URL, &n.Port, &n.ServiceType,
			&n.AppName, &n.PageTitle, &n.StatusCode, &n.Tested); err != nil {
			return nil, err
		}
		n.Key = assetKey(n.AssetID)
		n.CompanyID = companyID
		n.InScope = true
		n.Label = coverageNodeLabel(&n)
		p := add(n)
		switch n.Kind {
		case "root_domain":
			if n.Domain != "" {
				rootByDomain[n.Domain] = p.Key
			}
		case "subdomain":
			if n.Domain != "" {
				subByDomain[n.Domain] = p.Key
			}
		case "ip":
			if n.IP != "" {
				ipByAddr[n.IP] = p.Key
			}
		case "service":
			host, port := hostPortOf(p)
			if host != "" {
				svcByHost[host] = p.Key
				svcByHostPort[host+"|"+strconv.Itoa(port)] = p.Key
			}
		}
		if companyID > 0 {
			companyIDs[companyID] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Connector root domains: any subdomain whose root domain is not itself an
	// in-scope node. Pull the real asset row if one exists (so the drawer shows
	// real detail), else synthesize a bare "r:<domain>" placeholder. Both gray.
	missingRoots := map[string]bool{}
	for _, n := range g.Nodes {
		if n.Kind == "subdomain" && n.RootDomain != "" {
			if _, ok := rootByDomain[n.RootDomain]; !ok {
				missingRoots[n.RootDomain] = true
			}
		}
	}
	for root := range missingRoots {
		var id, companyID int64
		err := s.db.QueryRow(`SELECT id, COALESCE(company_id,0) FROM assets
WHERE type='root_domain' AND domain=$1 LIMIT 1`, root).Scan(&id, &companyID)
		var node CoverageGraphNode
		if err == nil && id > 0 {
			node = CoverageGraphNode{Key: assetKey(id), Kind: "root_domain", AssetID: id,
				CompanyID: companyID, Domain: root, Label: root}
			if companyID > 0 {
				companyIDs[companyID] = true
			}
		} else {
			node = CoverageGraphNode{Key: "r:" + root, Kind: "root_domain", Domain: root, Label: root}
		}
		add(node)
		rootByDomain[root] = node.Key
	}

	// Company nodes for every referenced company id — always gray context.
	for id := range companyIDs {
		key := companyKey(id)
		if _, ok := byKey[key]; ok {
			continue
		}
		var name string
		if err := s.db.QueryRow(`SELECT name FROM companies WHERE id=$1`, id).Scan(&name); err != nil {
			continue
		}
		add(CoverageGraphNode{Key: key, Kind: "company", CompanyID: id,
			Label: name, AssetID: 0})
	}

	// Derived containment edges (only when the parent node exists).
	link := func(childKey, parentKey string) {
		if parentKey == "" || parentKey == childKey {
			return
		}
		if _, ok := byKey[parentKey]; !ok {
			return
		}
		g.Edges = append(g.Edges, CoverageGraphEdge{Src: childKey, Dst: parentKey})
	}
	firstOf := func(keys ...string) string {
		for _, k := range keys {
			if k != "" {
				if _, ok := byKey[k]; ok {
					return k
				}
			}
		}
		return ""
	}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		switch n.Kind {
		case "subdomain":
			link(n.Key, rootByDomain[n.RootDomain])
		case "root_domain", "app", "ip":
			if n.CompanyID > 0 {
				link(n.Key, companyKey(n.CompanyID))
			}
		case "service":
			link(n.Key, firstOf(subByDomain[n.Domain], ipByAddr[n.IP], rootByDomain[n.RootDomain]))
		case "endpoint":
			host, port := hostPortOf(n)
			parent := firstOf(
				svcByHostPort[host+"|"+strconv.Itoa(port)], svcByHost[host],
				subByDomain[host], subByDomain[n.Domain], ipByAddr[host], ipByAddr[n.IP],
				rootByDomain[n.RootDomain])
			link(n.Key, parent)
		}
	}
	return g, nil
}

// coverageNodeLabel picks the human label for a coverage-graph node.
func coverageNodeLabel(n *CoverageGraphNode) string {
	switch n.Kind {
	case "endpoint", "service":
		if n.URL != "" {
			return n.URL
		}
	case "app":
		if n.AppName != "" {
			return n.AppName
		}
	}
	for _, v := range []string{n.URL, n.Domain, n.IP, n.AppName, n.RootDomain} {
		if v != "" {
			return v
		}
	}
	return n.Key
}

// ListUntestedAssets returns a task's in-scope, not-yet-tested assets, optionally
// filtered by asset type, paginated. Returns the page + the total count. limit<=0 → 10.
func (s *AssetStore) ListUntestedAssets(taskID, expID int64, typ string, limit, offset int) ([]CoverageAsset, int, error) {
	if limit <= 0 {
		limit = 10
	}
	if offset < 0 {
		offset = 0
	}
	typeFilter := ""
	args := []any{taskID, expID}
	if typ != "" {
		typeFilter = " AND t.type = $3"
		args = append(args, typ)
	}
	var total int
	_ = s.db.QueryRow(`WITH `+covTargetCTE+`
SELECT count(*) FROM target t WHERE t.id NOT IN (SELECT asset_id FROM tested)`+typeFilter, args...).Scan(&total)
	pageArgs := append(append([]any{}, args...), limit, offset)
	limPos := strconv.Itoa(len(args) + 1)
	offPos := strconv.Itoa(len(args) + 2)
	rows, err := s.db.Query(`WITH `+covTargetCTE+`
SELECT t.id, t.type, t.label FROM target t
WHERE t.id NOT IN (SELECT asset_id FROM tested)`+typeFilter+`
ORDER BY t.id LIMIT $`+limPos+` OFFSET $`+offPos, pageArgs...)
	if err != nil {
		return nil, total, err
	}
	defer rows.Close()
	out := []CoverageAsset{}
	for rows.Next() {
		var a CoverageAsset
		if err := rows.Scan(&a.ID, &a.Type, &a.Label); err != nil {
			return nil, total, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// ScopeCompanyDistribution 统计任务当前（非 company 类）范围资产的公司归属分布，
// 用于任务开跑时的「自动归属公司」判断。
func (d *DB) ScopeCompanyDistribution(taskID int64) (map[int64]int, int, error) {
	rows, err := d.Query(`
WITH target AS (
  SELECT DISTINCT a.id, a.company_id
  FROM assets a
  JOIN task_scope ts ON (
       (ts.kind='root_domain' AND a.root_domain = ts.domain)
    OR (ts.kind='subdomain'   AND a.domain = ts.domain)
    OR (ts.kind IN ('ip','cidr') AND ts.net >>= try_inet(a.ip))
  )
  JOIN tasks t ON t.id=ts.task_id
  WHERE ts.task_id=$1 AND ts.kind<>'company' AND ts.state IN ('approved','coverage')
)
SELECT COALESCE(company_id,0), count(*) FROM target GROUP BY company_id`, taskID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	dist := map[int64]int{}
	total := 0
	for rows.Next() {
		var cid int64
		var n int
		if err := rows.Scan(&cid, &n); err != nil {
			return nil, 0, err
		}
		dist[cid] = n
		total += n
	}
	return dist, total, rows.Err()
}

// CompanyScopeAssetCount 返回某公司当前资产总数（含未入任务的）。
func (d *DB) CompanyScopeAssetCount(companyID int64) (int, error) {
	var n int
	err := d.QueryRow(`SELECT count(*) FROM assets WHERE company_id=$1`, companyID).Scan(&n)
	return n, err
}

// AddCompanyScopeAuto 把任务自动归属到某公司：写 task_scope(kind=company, source=auto)
// 并把该公司现有资产快照进任务（与创建时关联企业同一套语义）。
func (d *DB) AddCompanyScopeAuto(taskID, companyID int64, reason string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
INSERT INTO task_scope(task_id, kind, company_id, source, reason)
VALUES ($1, 'company', $2, 'auto', $3)
ON CONFLICT DO NOTHING`, taskID, companyID, reason); err != nil {
		return err
	}
	if _, err := tx.Exec(`
UPDATE assets
SET task_ids=CASE WHEN $1=ANY(task_ids) THEN task_ids ELSE array_append(task_ids,$1) END
WHERE company_id=$2`, taskID, companyID); err != nil {
		return err
	}
	if _, err := tx.Exec(`
INSERT INTO task_asset_links(task_id, asset_id, source, source_summary)
SELECT $1, a.id, 'auto', $3
FROM assets a WHERE a.company_id=$2 AND $1=ANY(a.task_ids)
ON CONFLICT (task_id, asset_id) DO UPDATE
SET source=EXCLUDED.source, source_summary=EXCLUDED.source_summary, source_node_id=NULL`, taskID, companyID, reason); err != nil {
		return err
	}
	return tx.Commit()
}

// HasCompanyScope 报告任务是否已有关联企业范围。
func (d *DB) HasCompanyScope(taskID int64) (bool, error) {
	var exists bool
	err := d.QueryRow(`SELECT EXISTS(SELECT 1 FROM task_scope WHERE task_id=$1 AND kind='company')`, taskID).Scan(&exists)
	return exists, err
}

var autoScopeInfra = []string{
	"min.io", "github.com", "githubusercontent.com", "githubassets.com",
	"cloudflare.com", "cdnjs.cloudflare.com", "jsdelivr.net", "unpkg.com",
	"googleapis.com", "gstatic.com", "google.com", "googletagmanager.com",
	"bootstrapcdn.com", "fontawesome.com", "jquery.com", "w3.org", "schema.org",
	"mozilla.org", "mozilla.net", "apache.org", "nginx.org", "openssl.org",
	"microsoft.com", "windows.net", "amazonaws.com", "cloudfront.net",
	"aliyuncs.com", "alicdn.com", "bdstatic.com", "qhimg.com", "gtimg.com",
	"byteimg.com", "volccdn.com", "tencent-cloud.com", "huaweicloud.com",
	// 代理出口校验/回显类服务：常出现在任务目标的「检查出口 IP」示例里，不是目标。
	"ifconfig.me", "ifconfig.co", "ipinfo.io", "ip.sb", "ipapi.co", "ip-api.com",
}

// IsAutoScopeInfraHost reports whether host falls under a public-infrastructure
// root domain that must never be auto-approved into a task's scope (auto-scope
// hook 与 scope_auto_approve 共用这份黑名单)。
func IsAutoScopeInfraHost(host string) bool {
	host = DomainKey(host)
	if host == "" {
		return false
	}
	root, _ := RootDomain(host)
	for _, bad := range autoScopeInfra {
		if root == bad || strings.HasSuffix(root, "."+bad) || strings.HasSuffix(host, "."+bad) {
			return true
		}
	}
	return false
}

type scopeBaseline struct {
	domains    []string
	nets       []*net.IPNet
	hasCompany bool
}

// loadScopeBaseline 读取任务的「基线范围」：只有 approved 行才算授权。
// agent 新申请先落 pending、自动发现落 coverage，二者都不放行连接。
func (s *AssetStore) loadScopeBaseline(taskID int64) scopeBaseline {
	var b scopeBaseline
	rows, err := s.db.Query(`SELECT kind, COALESCE(domain,''), COALESCE(net::text,'') FROM task_scope
WHERE task_id=$1 AND state='approved' AND source <> 'auto'`, taskID)
	if err != nil {
		return b
	}
	defer rows.Close()
	for rows.Next() {
		var kind, domain, netText string
		if err := rows.Scan(&kind, &domain, &netText); err != nil {
			continue
		}
		switch kind {
		case "company":
			b.hasCompany = true
		case "ip", "cidr":
			if _, n, err := net.ParseCIDR(netText); err == nil {
				b.nets = append(b.nets, n)
			}
		default:
			if domain != "" {
				b.domains = append(b.domains, domain)
			}
		}
	}
	if err := rows.Err(); err != nil {
		// 迭代中断：保留已读出的部分基线。缺行只会收紧放行判定，
		// 与查询失败返回空基线（空范围即全拒）同向 fail-closed。
		log.Printf("[task_scope] 范围基线迭代中断（保留部分基线）: %v", err)
	}
	return b
}

// allowsDomain：只有运营者批准/导入的域名范围才放行自动发现。company 行只是
// 「发现资产」的入口，不等于域名授权，必须由运营者把解析出的根域批准成明确行；
// 没有域名基线时一律不放行（空范围即全拒）。
func (b scopeBaseline) allowsDomain(host string) bool {
	if len(b.domains) == 0 {
		return false
	}
	root, _ := RootDomain(host)
	for _, d := range b.domains {
		if rd, _ := RootDomain(d); rd == root {
			return true
		}
	}
	return false
}

// allowsIP：只有运营者批准/导入的网段才放行。没有网段基线时返回 false，
// 需要 IP 的任务必须由运营者显式加网段（S0）。
func (b scopeBaseline) allowsIP(ipText string) bool {
	p := net.ParseIP(strings.TrimSpace(ipText))
	if p == nil || len(b.nets) == 0 {
		return false
	}
	for _, n := range b.nets {
		if n.Contains(p) {
			return true
		}
	}
	return false
}

// autoScopeAllowed 判断一个自动发现是否属于任务基线范围。
func (s *AssetStore) autoScopeAllowed(taskID int64, assetType, domain, rawURL, ipText string) bool {
	host := DomainKey(domain)
	if host == "" && rawURL != "" {
		host, _, _ = parseURL(normalizeURL(rawURL))
		host = DomainKey(host)
	}
	isIP := host != "" && net.ParseIP(host) != nil
	if assetType == "ip" || isIP {
		if isIP {
			ipText = host
		}
		if h := strings.TrimSpace(ipText); h != "" {
			return s.loadScopeBaseline(taskID).allowsIP(h)
		}
		// IP-only 的 service/endpoint（domain/url 都空）：只有运营者基线里有网段
		// 且命中时才自动纳入；没有网段基线一律拒绝（S0）。
		return s.loadScopeBaseline(taskID).allowsIP(ipText)
	}
	if host == "" {
		// 域名/IP 都为空：有显式 IP 时仍走网段判定（service/endpoint 常见形态），
		// 否则拒绝（什么都不知道的资产不该进范围）。
		return s.loadScopeBaseline(taskID).allowsIP(ipText)
	}
	// 黑名单按可注册域匹配：play.min.io 命中 min.io。
	root, _ := RootDomain(host)
	for _, bad := range autoScopeInfra {
		if root == bad || strings.HasSuffix(root, "."+bad) || strings.HasSuffix(DomainKey(host), "."+bad) {
			return false
		}
	}
	return s.loadScopeBaseline(taskID).allowsDomain(host)
}

// AutoScopeAudit 是「存量自动范围审计」的一行结果（只读，不删数据）。
type AutoScopeAudit struct {
	TaskID  int64  `json:"task_id"`
	Kind    string `json:"kind"`
	Domain  string `json:"domain,omitempty"`
	Net     string `json:"net,omitempty"`
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"` // ok / infra-blacklist / outside-baseline / no-baseline
}

// AuditAutoScope 按 v0.9.14 的归属规则回放所有 source=auto 的范围行，给出
// 「按新规则应当保留 / 应当清理」的清单。只读；删除必须备份后人工确认。
func (s *AssetStore) AuditAutoScope() ([]AutoScopeAudit, error) {
	rows, err := s.db.Query(`SELECT task_id, kind, COALESCE(domain,''), COALESCE(net::text,'') FROM task_scope WHERE source='auto' ORDER BY task_id, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	baselines := map[int64]scopeBaseline{}
	out := make([]AutoScopeAudit, 0)
	for rows.Next() {
		var (
			item    AutoScopeAudit
			domain  string
			netText string
		)
		if err := rows.Scan(&item.TaskID, &item.Kind, &domain, &netText); err != nil {
			return nil, err
		}
		item.Domain = domain
		item.Net = netText
		b, ok := baselines[item.TaskID]
		if !ok {
			b = s.loadScopeBaseline(item.TaskID)
			baselines[item.TaskID] = b
		}
		noBaseline := len(b.domains) == 0 && len(b.nets) == 0 && !b.hasCompany
		if noBaseline {
			item.Allowed = true
			item.Reason = "no-baseline"
			out = append(out, item)
			continue
		}
		switch item.Kind {
		case "ip", "cidr", "company":
			host := netText
			if i := strings.IndexByte(host, '/'); i > 0 {
				host = host[:i]
			}
			if item.Kind == "company" || b.allowsIP(host) {
				item.Allowed = true
				item.Reason = "ok"
			} else {
				item.Reason = "outside-baseline"
			}
		default:
			root, _ := RootDomain(domain)
			bad := false
			for _, infra := range autoScopeInfra {
				if root == infra || strings.HasSuffix(root, "."+infra) {
					bad = true
					break
				}
			}
			if bad {
				item.Reason = "infra-blacklist"
			} else if b.allowsDomain(domain) {
				item.Allowed = true
				item.Reason = "ok"
			} else {
				item.Reason = "outside-baseline"
			}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ScopeAllowsHost 判断 host 是否落在任务的显式范围里（执行工具的发送前硬检查）。
// hasScope=false 是「未配置」兼容口径：任务只有 coverage/auto 行（从未有过显式
// 授权或申请）时放行，升级在途任务不至于被全拒。一旦存在已批准行或 pending/
// rejected 申请行，进入强制模式：越界一律拒绝（fail-closed），pending 不授权。
// 只认 domain/root_domain/ip/cidr 与 company 关联资产；keyword/icp 无法按 host 判定。
func (s *AssetStore) ScopeAllowsHost(taskID int64, host string) (allowed bool, hasScope bool, err error) {
	host = strings.ToLower(strings.TrimSuffix(stripHostPort(host), "."))
	if host == "" {
		return true, false, nil
	}
	rows, err := s.ListTaskScope(taskID)
	if err != nil {
		return true, false, err
	}
	if len(rows) == 0 {
		return true, false, nil
	}
	ip := net.ParseIP(host)
	hasApproved := false
	hasExplicit := false // pending/rejected 行说明任务已进入显式授权流程
	for _, r := range rows {
		if r.State == StateScopePending || r.State == StateScopeRejected {
			hasExplicit = true
		}
		if (r.State != "" && r.State != StateScopeApproved) || r.Source == "auto" {
			continue // pending/coverage/rejected 与自动发现都不放行任何连接
		}
		hasApproved = true
		switch r.Kind {
		case "root_domain", "subdomain", "domain":
			d := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(r.Domain), "."))
			if d != "" && (host == d || strings.HasSuffix(host, "."+d)) {
				return true, true, nil
			}
			v := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(r.Value), "."))
			if v != "" && (host == v || strings.HasSuffix(host, "."+v)) {
				return true, true, nil
			}
		case "ip":
			if ip != nil {
				// ip 行可能把地址落在 value/domain/net 任一列（不同入口的写入路径不同），
				// 只看 value/domain 会让「已加 IP 范围」仍报越界（A5 实测）。
				for _, raw := range []string{r.Value, r.Domain, r.Net} {
					raw = strings.TrimSpace(raw)
					if p := net.ParseIP(raw); p != nil && p.Equal(ip) {
						return true, true, nil
					}
					// net 列是 cidr 类型，cidr::text 会补成 /32（或 /128）；只有整段
					// 主机掩码才算同一条 IP 范围，不能把网段当单 IP 放行。
					if _, n, perr := net.ParseCIDR(raw); perr == nil && n.IP.Equal(ip) {
						if ones, bits := n.Mask.Size(); ones == bits {
							return true, true, nil
						}
					}
				}
			}
		case "cidr":
			if ip != nil {
				netText := strings.TrimSpace(r.Net)
				if netText == "" {
					netText = strings.TrimSpace(r.Value)
				}
				if _, n, perr := net.ParseCIDR(netText); perr == nil && n.Contains(ip) {
					return true, true, nil
				}
			}
		case "company":
			if r.CompanyID != nil {
				var hit int
				qerr := s.db.QueryRow(`SELECT COUNT(*) FROM assets
WHERE company_id=$1 AND (lower(domain)=$2 OR ip=$2 OR lower(root_domain)=$2 OR $2 LIKE '%.'||lower(root_domain))`,
					*r.CompanyID, host).Scan(&hit)
				if qerr != nil {
					return true, true, qerr
				}
				if hit > 0 {
					return true, true, nil
				}
			}
		}
	}
	// 兼容口径：从未有过显式范围行（只有 pending/coverage/auto 的存量任务）按
	// 未配置处理，不让升级把在途任务的原始目标全部拦死。一旦出现 pending/
	// rejected 行，说明任务已进入显式授权流程，按强制模式拒绝（pending 不授权）。
	if !hasApproved && !hasExplicit {
		return true, false, nil
	}
	return false, true, nil
}
