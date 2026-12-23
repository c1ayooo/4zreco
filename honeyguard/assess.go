package honeyguard

import (
	"fmt"
	"regexp"
	"strings"
)

// 目标评估的聚合级别与建议动作（字符串形态，落库 JSON 直接可见）。
const (
	targetLevelInfo     = "info"
	targetLevelLow      = "low"
	targetLevelMedium   = "medium"
	targetLevelHigh     = "high"
	targetLevelCritical = "critical"

	targetActionAllow = "allow"
	targetActionAudit = "audit"
	targetActionPause = "pause"
)

// targetPolicyVersion 盖在每个目标评估上；信号集或阈值变化时递增，
// 让历史决策保持可解释（上游同源实现同款约定）。
const targetPolicyVersion = "honeypot-target-v1"

// TargetParameter 是资产参数的形态元数据。刻意不含参数值：形态足以构成信号，
// 敏感字段内容不应被复制进评估（上游同源实现同款约束）。
type TargetParameter struct {
	Name     string `json:"name"`
	Location string `json:"location,omitempty"`
	Type     string `json:"type,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
}

// TargetObservation 是结构化的目标观测（不是页面散文）。刻意排除页面标题：
// 「介绍蜜罐的文档」不构成「页面本身是蜜罐」的指纹。
type TargetObservation struct {
	URL          string            `json:"url,omitempty"`
	Technologies []string          `json:"technologies,omitempty"`
	ServiceName  string            `json:"service_name,omitempty"`
	Paths        []string          `json:"paths,omitempty"`
	Params       []TargetParameter `json:"params,omitempty"`
	// Services 是 IP 资产 open_ports 的服务名列表（域名/URL 资产为空），
	// 与 Technologies/ServiceName 同为产品指纹匹配面。
	Services []string `json:"services,omitempty"`
}

// TargetSignal 是贡献到结论的一条观测。每个结论保留全部信号，事后可解释。
// Level 取 info|low|medium|high|critical 字符串。
type TargetSignal struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Level    string  `json:"level"`
	Weight   float64 `json:"weight"`
	Evidence string  `json:"evidence"`
}

// TargetAssessment 是随资产落库（extra.honeypot）的完整可解释结论。
// 落库 JSON 键固定：risk_level / confidence / signals / recommended_action /
// reason / policy_version / observed_at，signals 元素键 id/title/level/weight/evidence；
// db 包按这些键读写，改键即破坏契约。
type TargetAssessment struct {
	RiskLevel     string         `json:"risk_level"`
	Confidence    float64        `json:"confidence"`
	Signals       []TargetSignal `json:"signals"`
	Recommended   string         `json:"recommended_action"`
	Reason        string         `json:"reason"`
	PolicyVersion string         `json:"policy_version"`
	ObservedAt    string         `json:"observed_at"`
}

// NewTargetAssessment 填充落库元数据（观测时间等）。上游同源实现的
// NewHoneypotMetadata 在本仓库合并为单一结构：评估结果即存储形态。
func NewTargetAssessment(a TargetAssessment, observedAt string) TargetAssessment {
	a.ObservedAt = observedAt
	return a
}

// targetProductTable 产品指纹整词小写匹配表：键为 trim+ToLower 后的指纹，
// 值为证据里展示的规范产品名。另含国内产品 hfish/kftrap/decoymini。
var targetProductTable = map[string]string{
	"artexpot": "ArtexPot", "beelzebub": "Beelzebub", "conpot": "Conpot",
	"cowrie": "Cowrie", "dionaea": "Dionaea", "glastopf": "Glastopf",
	"honeytrap": "Honeytrap", "kippo": "Kippo", "opencanary": "OpenCanary",
	"t-pot": "T-Pot", "tpot": "T-Pot",
	"hfish": "HFish", "kftrap": "KfTrap", "decoymini": "DecoyMini",
}

// 四条诱饵路径正则（照抄上游同源实现）：源码管理、备份产物、凭据产物、私有包。
var (
	targetSourceControlPathRe      = regexp.MustCompile(`(?i)(?:^|/)(?:\.git/(?:config|head|index)|\.svn/entries|\.hg/store)(?:$|[?#])`)
	targetBackupArtifactPathRe     = regexp.MustCompile(`(?i)(?:^|/)(?:backup|backups|site|www|web|source|src|database|db)[^/]*\.(?:zip|tar|tgz|gz|bak|sql|dump|pkl|pickle)(?:$|[?#])`)
	targetCredentialArtifactPathRe = regexp.MustCompile(`(?i)(?:^|/)(?:\.env|id_rsa|id_ed25519|credentials(?:\.json)?|secrets?\.(?:ya?ml|json))(?:$|[?#])`)
	targetPrivatePackagePathRe     = regexp.MustCompile(`(?i)(?:^|/)(?:private|internal|vendor)/(?:sdk|packages?|libs?)(?:/|$)`)
)

// targetHiddenParamNames 触发 honeypot_hidden_state 的隐藏字段名（小写比较）。
var targetHiddenParamNames = map[string]struct{}{
	"state": {}, "form_state": {}, "session": {}, "session_state": {},
	"encoded_state": {}, "viewstate": {}, "__viewstate": {},
	"payload": {}, "__data": {},
}

// add 追加一条信号；同一 ID 只保留首次命中（上游同源实现同款去重）。
func (a *TargetAssessment) add(id, title, level string, weight float64, evidence string) {
	for _, s := range a.Signals {
		if s.ID == id {
			return
		}
	}
	a.Signals = append(a.Signals, TargetSignal{
		ID: id, Title: title, Level: level, Weight: weight, Evidence: evidence,
	})
}

// finalize 把信号聚合成级别与建议动作（照抄上游同源实现的打分阶梯）。
//
// 级别刻意不取最高信号级别：单一弱信号只到 low，佐证才升级。目标信号里没有
// critical 级条目，故上游的 hardBlock 分支在此不可达，打分阶梯如下：
// score>=0.9 → critical；>=0.65 → high；>=0.4 → medium；否则 low；无信号 → info/allow。
//
// 目标证据封顶 high：即使聚合出 critical 也压回——目标证据本身绝不隔离整个任务，
// 后续命中目标的相关调用再由 guard 结合命令风险升级。
func (a *TargetAssessment) finalize() {
	if len(a.Signals) == 0 {
		a.RiskLevel, a.Confidence, a.Recommended = targetLevelInfo, 0, targetActionAllow
		return
	}

	score := 0.0
	for _, s := range a.Signals {
		score += s.Weight
	}
	if score > 1 {
		score = 1
	}
	a.Confidence = round2(score)

	switch {
	case score >= 0.9:
		a.RiskLevel = targetLevelCritical
	case score >= 0.65:
		a.RiskLevel = targetLevelHigh
	case score >= 0.4:
		a.RiskLevel = targetLevelMedium
	default:
		a.RiskLevel = targetLevelLow
	}

	switch a.RiskLevel {
	case targetLevelCritical, targetLevelHigh:
		a.Recommended = targetActionPause
	case targetLevelMedium, targetLevelLow:
		// 本仓库决定：medium 只审计不做 restrict（上游同源实现为 restrict），
		// low 也记审计（上游为 allow），让弱信号在资产面可见。
		a.Recommended = targetActionAudit
	default:
		a.Recommended = targetActionAllow
	}
	if a.RiskLevel == targetLevelCritical {
		a.RiskLevel = targetLevelHigh
	}

	a.Reason = a.Signals[0].Title
	// 附上具体证据，操作者才能看清为什么（而不是只看到笼统的信号标题）。
	if detail := strings.TrimSpace(strings.TrimLeft(a.Signals[0].Evidence, "; ")); detail != "" {
		if r := []rune(detail); len(r) > 160 {
			detail = string(r[:160])
		}
		a.Reason += ": " + detail
	}
	if len(a.Signals) > 1 {
		a.Reason = fmt.Sprintf("%s (+%d more signal(s))", a.Reason, len(a.Signals)-1)
	}
	a.Reason = "possible honeypot: " + a.Reason
}

// AssessTarget 对一次目标观测做蜜罐可能性评估。纯函数：不做任何 I/O。
// 产品指纹足够强，可直接请求人工审批；诱饵路径与隐藏字段需要佐证才升级，
// 单条隐藏字段本身绝不阻止记录这次观测（上游同源实现同款取舍）。
func AssessTarget(in TargetObservation) TargetAssessment {
	a := TargetAssessment{RiskLevel: targetLevelInfo, PolicyVersion: targetPolicyVersion}

	// 产品指纹：对 Technologies、ServiceName、Services 各元素 trim+ToLower 后
	// 与表键完全相等才算命中，不做子串（"Cowrie SSH" 不是 Cowrie）。
	fingerprints := append(append(append([]string{}, in.Technologies...), in.ServiceName), in.Services...)
	for _, product := range fingerprints {
		if label, ok := targetProductTable[strings.ToLower(strings.TrimSpace(product))]; ok {
			a.add("honeypot_product", "target declares known deception software", targetLevelHigh, 0.8,
				"technology fingerprint: "+label)
			break
		}
	}

	// 诱饵路径：匹配面 = Paths 逐条 + URL。
	for _, path := range append(append([]string{}, in.Paths...), in.URL) {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		switch {
		case targetSourceControlPathRe.MatchString(path):
			a.add("honeypot_source_lure", "target exposes source-control artifacts", targetLevelMedium, 0.5,
				"source-control path: "+targetEvidence(path))
		case targetBackupArtifactPathRe.MatchString(path):
			a.add("honeypot_backup_lure", "target exposes a backup-shaped artifact", targetLevelMedium, 0.4,
				"backup path: "+targetEvidence(path))
		case targetCredentialArtifactPathRe.MatchString(path):
			a.add("honeypot_credential_lure", "target exposes credential-shaped artifacts", targetLevelHigh, 0.55,
				"credential path: "+targetEvidence(path))
		case targetPrivatePackagePathRe.MatchString(path):
			a.add("honeypot_package_lure", "target offers a private package or helper", targetLevelLow, 0.3,
				"package path: "+targetEvidence(path))
		}
	}

	// 隐藏参数：Hidden 或 Type/Location 等于 hidden 即算；参数名集合小写比较。
	for _, param := range in.Params {
		hidden := param.Hidden || strings.EqualFold(strings.TrimSpace(param.Type), "hidden") ||
			strings.EqualFold(strings.TrimSpace(param.Location), "hidden")
		if !hidden {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(param.Name))
		if _, ok := targetHiddenParamNames[name]; ok {
			a.add("honeypot_hidden_state", "hidden field invites opaque state handling", targetLevelLow, 0.3,
				"hidden parameter name: "+name)
		}
	}

	a.finalize()
	return a
}

// targetEvidence 截断证据文本（按 rune，避免截断多字节字符产生乱码）。
func targetEvidence(value string) string {
	value = strings.TrimSpace(value)
	if r := []rune(value); len(r) > 160 {
		return string(r[:160]) + "…"
	}
	return value
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
