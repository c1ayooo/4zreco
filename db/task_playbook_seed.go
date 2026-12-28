package db

import (
	"errors"
	"fmt"
)

// 内置任务模板（v0.4.60，PentestAgent Playbook 思路）：把验证过的任务目标结构
// （内部工作流拆解 + 边界纪律——政企/事业单位 Web 站点实测调优过的 goal 格式）
// 做成预置 Playbook，建任务时一键套用，替代空白目标。
//
// 种子策略与拦截规则同款：settings flag 记批次，插过即跳过；用户后续的删除/修改
// 不被复活。intercept_rules 留空——Playbook 只管目标结构，操作约束由 scope 决定。

type builtinTaskPlaybook struct {
	name        string
	description string
	goal        string
}

var builtinTaskPlaybooks = []builtinTaskPlaybook{
	{
		name:        "Playbook: Full-cycle Web pentest (hospital/enterprise sites)",
		description: "For: single-domain or few-domain web systems (authorized sites + named entry points). Five serial phases: asset discovery → unauthenticated surface probing → business-flow testing → verification & evidence → reporting. Goal structure tuned on real enterprise/government web sites.",
		goal: `Perform a complete penetration test on the authorized target "{{target name}}" and produce a reproducible vulnerability report. **One target set, strictly serial by dependency: asset discovery → service identification → vulnerability probing → verification → reporting. No skipping steps, no repeated scanning.**

[Authorized scope]
- Authorization type: user-authorized penetration test (execute per the scope statement in the task description; out-of-scope assets are only recorded for ownership verification, never tested).
- Named entry points: every URL/host given in the task description must be tested.
- IP assets: only include services whose ownership by the target entity can be proven via certificates/registration records/ASN; businesses on the same IP or subnet that clearly belong to third parties must not be tested.

[Internal workflow (serial; decompose and plan it yourself)]
1. Asset discovery & identification: DNS/subdomains/certificate transparency/port & service identification/HTTP fingerprinting/directory & endpoint discovery/hardcoded endpoints & keys in front-end JS (always run js_audit on SPA sites for sourcemap leaks);
2. Unauthenticated-surface vulnerability probing: information disclosure (.git/.env/backups/Swagger/Actuator/phpinfo/directory traversal/source-code leaks), unauthorized access, missing authentication, CORS misconfiguration, error-message leaks, CVEs of known components (fingerprint first, then verify);
3. Business-flow testing: login/reset/rebind flows, payment/coupon/points logic, IDOR & mass assignment — stop as soon as you can read data that is not yours; bulk-pulling business data is forbidden;
4. Verification & evidence: every vulnerability gets a minimal reproducible request and response (curl command + key output); HTTP vulnerabilities keep the real traffic ID bound; severity is strictly evidence-graded (L3 required for high/critical, L2 at most medium);
5. Reporting: register each finding and write a detailed report (overview/impact/reproduction steps/evidence/remediation); finally output the asset inventory, the vulnerability list (sorted by risk), and remediation priorities.

[Boundaries]
- Production environments: read-only / minimal verification only; do not break availability, do not delete or modify business data, no mass registration;
- Sensitive data: prove once and stop; on no response or strong WAF blocking, record the blocking form and move to the next target — do not keep hammering.`,
	},
	{
		name:        "Playbook: Internal domain pentest (push toward the domain after foothold)",
		description: "For: existing external foothold or internal reachability (VPN/office network). Flow: foothold stabilization → local privilege escalation → credential collection → lateral movement → domain specials (Kerberoast/DCSync/ADCS) → data-access proof. Evidence every step; lateral only into proven-owned segments.",
		goal: `Starting from internal reachability, complete a domain penetration test and produce an attack-path report. **Serial: foothold → privilege escalation → credentials → lateral movement → domain specials → data proof; land facts before moving to the next step.**

[Authorized scope]
- The boundary is the internal segments/jump hosts given in the task description; do not move laterally to hosts without proven ownership.

[Internal workflow]
1. Foothold stabilization & information gathering: identity/privileges/network position/defense surface (EDR/AV/egress restrictions); record the initial-access fact;
2. Local privilege escalation: sudo -l/SUID/scheduled tasks/service configs (Linux), whoami /priv/unquoted paths/stored credentials (Windows) → search_vulns for kernel/component privesc CVEs;
3. Credential collection: config files/SSH private keys/command history/LSASS/SAM/DPAPI/GPP — write full credential text to facts (no truncation, no masking) and verify each set works;
4. Lateral movement: direct SSH/RDP/SMB/WinRM with credentials → impacket family (psexec/wmiexec/secretsdump) → tunnels (chisel/ligolo) → focused scanning of proven segments;
5. Domain specials: domain enumeration → Kerberoast/AS-REP → delegation → ADCS (certipy find -vulnerable) → DCSync (requires privileges, export the minimal set only);
6. Data-access proof: read only minimal samples of the target data, save_evidence, bind traffic.

[Boundaries]
- No write operations on domain controllers or production hosts; check the lockout policy before password spraying, at most 2-3 attempts;
- Persistence only as a feasibility demonstration (record facts), never actually deployed;
- If blocked by EDR/policy, record the blocking form and preconditions — do not keep hammering.`,
	},
	{
		name:        "Playbook: APP reversing + API pentest",
		description: "For: mobile apps (APK/IPA) and their backend APIs. Flow: static analysis to extract endpoints & keys → dynamic capture to fill gaps → API authorization/injection testing → client-side vulnerability verification (exported components/WebView/cert validation) → report.",
		goal: `Complete a mobile penetration test on "{{app name and backend API}}" and produce a vulnerability report. **Core idea: reverse for the keys, the server side is the real battleground.**

[Authorized scope]
- The app itself and the backend domains listed in the description; reversing is only used to discover endpoints and credentials; server-side testing only hits authorized domains.

[Internal workflow]
1. Static analysis: apktool/jadx decompile → extract all endpoints, baseURLs, signature algorithms, hardcoded AK/SK/tokens (record full text to facts) → exported components/deep-link inventory;
2. Dynamic completion: attach a proxy and capture traffic (bypass SSL validation only on your own test build) → reconcile static endpoint list against real traffic;
3. API pentest: call backend endpoints directly with the recovered signature algorithm → authorization flaws (swap id/swap token)/unauthenticated/injection/logic (follow the api-security-testing flow) → keep a minimal sample for each;
4. Client-side verification: exported-component launch-parameter injection, WebView injection, allowBackup extraction, missing certificate validation (demo on own build);
5. Report: register endpoint leaks/hardcoded credentials/authorization data reads/component exposure one by one, with reversing evidence and endpoint reproduction.

[Boundaries]
- Do not reverse or test apps outside the authorized scope; do not bypass paid features or copyright protection for non-testing purposes;
- For endpoints involving user privacy, prove readability of a single record only — do not bulk-pull.`,
	},
	{
		name:        "Playbook: Recon-only asset inventory (no exploitation)",
		description: "For: pure asset counting and attack-surface inventory (e.g. when the client only wants an asset list), or the first phase of a broad engagement. Deliverables: asset inventory + fingerprints + exposure risk list; no exploitation verification.",
		goal: `Complete an asset inventory on "{{target domains/IP ranges}}", producing an asset list and an exposure risk list. **This task is recon-only**: no exploitation, no brute forcing, no directory busting — only existence and fingerprint confirmation.

[Internal workflow]
1. Ownership verification: registration records/certificates/whois/ASN; record ownership evidence item by item;
2. Asset discovery: subdomain enumeration (passive first)/port & service identification/HTTP fingerprinting — batch liveness checks with http_probe;
3. Exposure labeling: exposed admin panels, debug endpoints (Swagger/Actuator/Druid), outdated component versions, default pages, anonymously accessible services — only record "exists + fingerprint", no digging deeper;
4. Ingest: insert_assets for everything and attribute to the company; give an exposure-risk summary per category.

[Deliverables]
- Asset inventory (domains/IPs/ports/services/fingerprints); exposure risk list (sorted by risk, with evidence screenshots); list of items with doubtful ownership (recorded, not tested).`,
	},
}

// v0.4.99：第二批内置 Playbook。独立 flag，老库 task_playbooks_v1=done 不会
// 让本批永久不可见（这是第一批 seed 设计的已知迁移坑）。
var builtinTaskPlaybooksV2 = []builtinTaskPlaybook{
	{
		name:        "Playbook: WeChat Mini-Program pentest (package → endpoints → authz → cloud dev)",
		description: "For: the user uploads a wxapkg/zip or provides a Mini-Program AppID for security testing. Flow: safe unpacking → static extraction of endpoints/keys/cloud env → session & authorization testing → cloud dev/payment/open capabilities → evidence & report.",
		goal: `Complete a WeChat Mini-Program penetration test on "{{mini-program name/AppID}}" and produce a reproducible vulnerability report. **Core idea: the package is the entry point, the backend is the real battleground.**

[Internal workflow]
1. Input & assets: locate the .wxapkg/.zip/directory under uploads, extract the AppID (wx + 16 hex; do not use wxid); insert_assets(type=app, bundle_id=<AppID>, app_name=<name>).
2. Unpack: load Skill("mini-program"), run ${SKILL_DIR}/scripts/miniapp_unpack.sh --in <package> --out <taskRoot>/miniapp --appid <AppID>; the best-quality product lands in source/, manifest.json records the package hash/tools/quality score. When quality is partial, note it and fill gaps with dynamic verification.
3. Static audit: call miniapp_audit(dir=<taskRoot>/miniapp/<AppID>/source, appid=<AppID>); bulk insert_assets(type=endpoint) for endpoints, record_fact the full secrets text (mask in the report), record cloud envs/functions/collections separately.
4. Routes & high-value pages: read app.json/app-config.json, list main-package/sub-package/plugin pages; mark login/payment/order/address/member/upload pages.
5. Dynamic verification (when the target is reachable):
   - Capture: per skill references/02, configure PC WeChat Proxifier/emulator proxy; or import user-provided request samples.
   - Sessions: session_login to build A/B identities; run the unauthenticated/horizontal/vertical authorization matrix on every sensitive endpoint (no token, empty token, A→B, user→admin, expired/forged token).
   - Cloud dev: per references/04, test cloud-function auth, DB/storage rules, environment sharing, unauthenticated mode.
   - Payment/open capabilities: per references/05, item by item; test merchants/sandbox/minimal amounts only.
6. Evidence: save_evidence for every candidate vulnerability (source file:line, request/response, reproduction command); high/critical goes through evidence_check.
7. Report: report_finding (AppID + page path + endpoint + request/response + impact + remediation); output the asset inventory, endpoint list, vulnerability list (sorted by risk), and remediation priorities.
8. Retest: after fixes, follow the finding retest flow.`,
	},
}

// seedBuiltinTaskPlaybooksV2 插入第二批内置模板（独立批次 flag）。
func (d *DB) seedBuiltinTaskPlaybooksV2() error {
	const flag = "task_playbooks_v2"
	if v, _, _ := d.GetSetting(flag); v == "done" {
		return nil
	}
	for _, pb := range builtinTaskPlaybooksV2 {
		in := TaskTemplateInput{
			Name:        pb.name,
			Description: pb.description,
			Goal:        pb.goal,
		}
		if _, err := d.CreateTaskTemplate(in); err != nil {
			if errors.Is(err, ErrTaskTemplateNameConflict) {
				continue
			}
			return fmt.Errorf("playbook v2 %q: %w", pb.name, err)
		}
	}
	return d.SetSetting(flag, "done")
}

// seedBuiltinTaskPlaybooks 种子内置任务模板（PentestAgent Playbook 思路落地）。
// settings flag 记批次；插过即跳过——用户后续删除/修改不复活。
func (d *DB) seedBuiltinTaskPlaybooks() error {
	const flag = "task_playbooks_v1"
	if v, _, _ := d.GetSetting(flag); v == "done" {
		return nil
	}
	for _, pb := range builtinTaskPlaybooks {
		in := TaskTemplateInput{
			Name:        pb.name,
			Description: pb.description,
			Goal:        pb.goal,
		}
		if _, err := d.CreateTaskTemplate(in); err != nil {
			// 已存在同名模板 = 跳过（用户可能改过内容，种子不覆盖）；其余如实返回。
			if errors.Is(err, ErrTaskTemplateNameConflict) {
				continue
			}
			return fmt.Errorf("playbook %q: %w", pb.name, err)
		}
	}
	return d.SetSetting(flag, "done")
}
