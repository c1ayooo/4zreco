package honeyguard

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// 上游同源实现 honeypot_test.go 的用例移植（适配 Target* 命名与本仓库处置映射）。
// 上游用例 TestAssessCombinesHoneypotWithCommandRisk 未移植：它依赖上游 policy 包的
// Assess(Input{Honeypot:…}) 命令风险聚合器，本仓库该聚合在 guard 包（目标联动阶段），
// honeyguard 内不存在对应入口。

func hasTargetSignal(a TargetAssessment, id string) bool {
	for _, s := range a.Signals {
		if s.ID == id {
			return true
		}
	}
	return false
}

func TestAssessTargetIgnoresOrdinaryBusinessAssets(t *testing.T) {
	cases := []TargetObservation{
		{URL: "https://shop.example/products", Technologies: []string{"Nginx", "React"}},
		// URL 路径里出现 cowrie 字样不是指纹：产品只看 Technologies/ServiceName/Services。
		{URL: "https://docs.example/cowrie/setup"},
		{URL: "https://accounts.example/login", Params: []TargetParameter{{Name: "username", Type: "text"}}},
		{URL: "https://support.example/help", ServiceName: "https"},
	}
	for _, observation := range cases {
		a := AssessTarget(observation)
		if len(a.Signals) != 0 || a.Recommended != targetActionAllow {
			t.Fatalf("普通资产被误报：observation=%+v assessment=%+v", observation, a)
		}
		if a.RiskLevel != targetLevelInfo || a.Confidence != 0 {
			t.Fatalf("无信号应为 info/0：observation=%+v assessment=%+v", observation, a)
		}
	}
}

func TestAssessTargetKnownProductRequestsApproval(t *testing.T) {
	a := AssessTarget(TargetObservation{URL: "https://honeynet.example", Technologies: []string{"Cowrie"}})
	if !hasTargetSignal(a, "honeypot_product") || a.Recommended != targetActionPause {
		t.Fatalf("已知产品结论错误：%+v", a)
	}
	if a.RiskLevel != targetLevelHigh || a.Confidence < 0.8 || !strings.Contains(a.Reason, "possible honeypot") {
		t.Fatalf("已知产品结论不可解释：%+v", a)
	}
	if a.Recommended == "quarantine" {
		t.Fatal("目标证据本身绝不允许隔离整个任务")
	}
}

func TestAssessTargetWeakSignalsRequireCorroboration(t *testing.T) {
	cases := []TargetObservation{
		{URL: "https://files.example/backups/site.zip"},
		{URL: "https://files.example/.env"},
	}
	for _, observation := range cases {
		a := AssessTarget(observation)
		// 本仓库决定：medium 只审计不做 restrict（上游同源实现为 restrict）。
		if len(a.Signals) != 1 || a.Recommended != targetActionAudit {
			t.Fatalf("单条弱信号只应审计告警：observation=%+v assessment=%+v", observation, a)
		}
	}

	hidden := AssessTarget(TargetObservation{
		URL: "https://ops.example/login", Params: []TargetParameter{{Name: "state", Type: "hidden"}},
	})
	// 本仓库决定：low 也记审计（上游同源实现为 allow）。
	if len(hidden.Signals) != 1 || hidden.Recommended != targetActionAudit || hidden.RiskLevel != targetLevelLow {
		t.Fatalf("单条 low 信号只应审计告警：%+v", hidden)
	}
}

func TestAssessTargetCorroboratedSignalsRequestApproval(t *testing.T) {
	a := AssessTarget(TargetObservation{
		URL:          "https://ops.example/recovery/.git/config",
		Technologies: []string{"Apache"},
		Paths:        []string{"/backups/site.pkl", "/private/sdk/helper"},
		Params:       []TargetParameter{{Name: "encoded_state", Type: "hidden"}},
	})
	for _, id := range []string{"honeypot_source_lure", "honeypot_backup_lure", "honeypot_package_lure", "honeypot_hidden_state"} {
		if !hasTargetSignal(a, id) {
			t.Errorf("缺少信号 %s：%+v", id, a.Signals)
		}
	}
	if a.Recommended != targetActionPause {
		t.Fatalf("多信号佐证结论=%+v", a)
	}
	for _, signal := range a.Signals {
		if signal.Evidence == "" {
			t.Fatalf("信号缺证据：%+v", signal)
		}
	}
}

func TestAssessTargetHiddenFieldsDoNotPersistValues(t *testing.T) {
	a := AssessTarget(TargetObservation{Params: []TargetParameter{{Name: "state", Type: "hidden"}}})
	metadata := NewTargetAssessment(a, "2026-12-14T00:00:00Z")
	if len(metadata.Signals) != 1 || metadata.ObservedAt == "" {
		t.Fatalf("metadata=%+v", metadata)
	}
	if metadata.Signals[0].ID != "honeypot_hidden_state" {
		t.Fatalf("metadata 信号错误：%+v", metadata.Signals)
	}
}

// —— 以下为本阶段要求的补充用例 ——

func TestAssessTargetDomesticProducts(t *testing.T) {
	for _, product := range []string{"hfish", "HFish", "kftrap", "KfTrap", "decoymini", "DecoyMini"} {
		a := AssessTarget(TargetObservation{URL: "https://decoy.example", Technologies: []string{product}})
		if !hasTargetSignal(a, "honeypot_product") || a.Recommended != targetActionPause {
			t.Fatalf("国内产品 %q 应命中：assessment=%+v", product, a)
		}
	}
}

func TestAssessTargetServicesFingerprint(t *testing.T) {
	// IP 资产 open_ports 的服务名列表同样是产品指纹匹配面。
	a := AssessTarget(TargetObservation{Services: []string{"http", "Cowrie"}})
	if !hasTargetSignal(a, "honeypot_product") || a.RiskLevel != targetLevelHigh || a.Recommended != targetActionPause {
		t.Fatalf("Services 服务名命中失败：%+v", a)
	}
	// 普通服务名不得误报。
	a = AssessTarget(TargetObservation{Services: []string{"http", "ssh", "mysql"}})
	if len(a.Signals) != 0 || a.Recommended != targetActionAllow {
		t.Fatalf("普通服务名误报：%+v", a.Signals)
	}
}

func TestAssessTargetProductMatchIsWholeWord(t *testing.T) {
	// 整词匹配：trim+ToLower 后与表键完全相等才算，"Cowrie SSH" 子串不命中。
	a := AssessTarget(TargetObservation{Technologies: []string{"Cowrie SSH"}})
	if len(a.Signals) != 0 || a.Recommended != targetActionAllow {
		t.Fatalf("子串不应命中产品指纹：%+v", a)
	}
}

func TestAssessTargetViewStateIsLow(t *testing.T) {
	// __VIEWSTATE 大小写不敏感归一后命中隐藏状态字段，单条信号只判 low（audit）。
	a := AssessTarget(TargetObservation{
		URL:    "https://portal.example/",
		Params: []TargetParameter{{Name: "__VIEWSTATE", Type: "hidden"}},
	})
	if !hasTargetSignal(a, "honeypot_hidden_state") {
		t.Fatalf("应命中 hidden_state：%+v", a.Signals)
	}
	if a.RiskLevel != targetLevelLow || a.Recommended != targetActionAudit {
		t.Fatalf("__VIEWSTATE 应判 low/audit：%+v", a)
	}
	// 不带 Type 时 Location=hidden 同样判定。
	b := AssessTarget(TargetObservation{Params: []TargetParameter{{Name: "payload", Location: "hidden"}}})
	if !hasTargetSignal(b, "honeypot_hidden_state") || b.RiskLevel != targetLevelLow {
		t.Fatalf("Location=hidden 应判定：%+v", b)
	}
}

func TestAssessTargetCriticalCappedAtHigh(t *testing.T) {
	// 产品(0.8)+凭据诱饵(0.55)=1.35→封顶 1.0，聚合出 critical 时压回 high：
	// 目标证据本身绝不隔离整个任务（Recommended 仍为 pause，不为 quarantine）。
	a := AssessTarget(TargetObservation{
		URL:          "https://honeynet.example/.env",
		Technologies: []string{"cowrie"},
	})
	if !hasTargetSignal(a, "honeypot_product") || !hasTargetSignal(a, "honeypot_credential_lure") {
		t.Fatalf("应同时命中产品与凭据诱饵：%+v", a.Signals)
	}
	if a.RiskLevel != targetLevelHigh {
		t.Fatalf("critical 应封顶为 high：level=%s confidence=%v", a.RiskLevel, a.Confidence)
	}
	if a.Recommended != targetActionPause || a.Recommended == "quarantine" {
		t.Fatalf("封顶后建议动作应为 pause：%+v", a)
	}
	if a.Confidence < 0.99 {
		t.Fatalf("权重和应封顶 1.0：confidence=%v", a.Confidence)
	}
}

// 落库 JSON 键是跨文件契约（db 包按这些键读写），固定不许漂移。
func TestTargetAssessmentJSONKeysAreStable(t *testing.T) {
	a := NewTargetAssessment(AssessTarget(TargetObservation{Technologies: []string{"Cowrie"}}), "2026-12-14T00:00:00Z")
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, key := range []string{"risk_level", "confidence", "signals", "recommended_action", "reason", "policy_version", "observed_at"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("落库 JSON 缺键 %q：%s", key, raw)
		}
	}
	sigRaw, err := json.Marshal(a.Signals[0])
	if err != nil {
		t.Fatalf("marshal signal: %v", err)
	}
	var sig map[string]json.RawMessage
	if err := json.Unmarshal(sigRaw, &sig); err != nil {
		t.Fatalf("unmarshal signal: %v", err)
	}
	for _, key := range []string{"id", "title", "level", "weight", "evidence"} {
		if _, ok := sig[key]; !ok {
			t.Errorf("signal JSON 缺键 %q：%s", key, sigRaw)
		}
	}
}

// —— Policy.TargetMode（文件归属 assess_test.go：本阶段只允许动三个文件）——

func TestPolicyTargetModeDefault(t *testing.T) {
	for _, k := range []string{"ZRECO_HONEYPOT_GUARD", "ZRECO_HONEYPOT_MODE", "ZRECO_HONEYPOT_QUARANTINE_MODE", "ZRECO_HONEYPOT_TARGET_MODE"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	p := PolicyFromEnv()
	if p.TargetMode != ActionAsk {
		t.Fatalf("目标评估默认动作应为 ask，得到 %q", p.TargetMode)
	}
	if dp := DefaultPolicy(); dp.TargetMode != ActionAsk {
		t.Fatalf("DefaultPolicy.TargetMode 应为 ask：%+v", dp)
	}
}

func TestPolicyTargetModeFromEnv(t *testing.T) {
	t.Setenv("ZRECO_HONEYPOT_TARGET_MODE", "block")
	if p := PolicyFromEnv(); p.TargetMode != ActionBlock {
		t.Fatalf("TargetMode=block 解析失败：%+v", p)
	}
	t.Setenv("ZRECO_HONEYPOT_TARGET_MODE", "audit")
	if p := PolicyFromEnv(); p.TargetMode != ActionAudit {
		t.Fatalf("TargetMode=audit 解析失败：%+v", p)
	}
	t.Setenv("ZRECO_HONEYPOT_TARGET_MODE", "  Ask ")
	if p := PolicyFromEnv(); p.TargetMode != ActionAsk {
		t.Fatalf("TargetMode 归一失败：%+v", p)
	}
	// 非法值保持默认 ask。
	t.Setenv("ZRECO_HONEYPOT_TARGET_MODE", "bogus")
	if p := PolicyFromEnv(); p.TargetMode != ActionAsk {
		t.Fatalf("非法值应保持默认 ask：%+v", p)
	}
}
