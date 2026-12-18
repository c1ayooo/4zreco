<div align="center">

[🇨🇳 中文](README.md) | **🇬🇧 English** | [🇷🇺 Русский](README.ru.md) | [🇯🇵 日本語](README.ja.md) | [🇰🇷 한국어](README.ko.md)

<img src="screenshots/4zreco-logo.png" width="88" alt="4zreco"/>

# 4zreco

**AI-powered autonomous penetration testing platform · from a one-line objective to a deliverable vulnerability report**

> Find the crack in the perimeter, and prove it.

[![CI](https://github.com/c1ayooo/4zreco/actions/workflows/ci.yml/badge.svg)](https://github.com/c1ayooo/4zreco/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-AGPL--3.0-blue)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Docker-lightgrey)
![Docker](https://img.shields.io/badge/Docker-ghcr.io-2496ED?logo=docker&logoColor=white)

**Go monolith backend** · **Next.js embedded frontend** · **PostgreSQL** · **Multi-agent autonomous execution** · **Full evidence trail**

📦 [One-command install](#quick-start) · 🧠 [Single-skill edition ](https://github.com/chu0119/pojun-skill)<!-- rename-compat: 上游技能仓库仍在旧名下 --> — the platform's methodology as one installable skill for any AI agent

📊 **Field baseline (real authorized engagement, Kali deployment)**: 12 tasks · 56,000+ tool calls · **295 confirmed vulnerabilities** (28 critical / 140 high) — fully unattended

<img src="screenshots/en/4zreco-dashboard.png" width="860" alt="4zreco — Operations Situation"/>

<sub>↑ Operations console · UI in 中文 / English / Русский / 日本語 / 한국어 (synthetic demo data, see [Interface](#interface))</sub>

</div>

---

## Quick Start

> Requires **PostgreSQL** (handled by install script / Compose); exploration needs an
> **LLM** configured in the UI (Anthropic / OpenAI / any compatible gateway, multi-channel
> rotation). UI language: Chinese, English, Russian, Japanese, Korean — chosen at first
> install, persistent across updates, switchable in Settings.

**Linux (Debian / Ubuntu / RHEL / Kali, root, fully automated interactive install):**

```bash
curl -fsSL https://github.com/c1ayooo/4zreco/releases/latest/download/install.sh | sudo bash
```

The installer first asks for the **interface language** (中文 / English / Русский /
日本語 / 한국어 — Enter for the default); everything after that runs in that language
and the installed console comes up in it. Then it walks through deployment mode
(binary / Docker), an outbound proxy (empty = direct), and the pentest toolchain
(full / lean / skip — lean & skip can be topped up later from the Host Environment page).

**macOS 13+ (Apple Silicon / Intel, one command, no sudo):**

```bash
curl -fsSL https://github.com/c1ayooo/4zreco/releases/latest/download/install.sh | bash
```

Automated: Homebrew detection → PostgreSQL 16 install & service → download & verify the
darwin package → generate config.json → register a launchd user service (auto-start +
crash recovery) → health check. Pentest tools and LibreOffice are installed via `brew`
as needed; missing tools are honestly reported on the Host Environment page.

**Windows / Docker (toolchain inside the image, zero host install):**

```bash
git clone --depth 1 https://github.com/c1ayooo/4zreco.git 4zreco && cd 4zreco
cp .env.example .env    # Windows: use copy; at minimum set POSTGRES_PASSWORD
# Windows (Docker Desktop, WSL2 backend):
docker compose -f docker-compose.yml -f docker-compose.windows.yml up -d
# macOS (Docker Desktop / OrbStack):
docker compose -f docker-compose.yml -f docker-compose.macos.yml up -d
# Linux / others:
docker compose up -d
# → http://127.0.0.1:8787
```

> **Remote host (VPS / cloud)**: the console binds to `127.0.0.1` only. Open a tunnel
> first: `ssh -L 8787:127.0.0.1:8787 <user>@<host>`, then open `http://127.0.0.1:8787`;
> or pass `--listen=0.0.0.0:8787` at install time (warned; use an HTTPS reverse proxy on
> public networks).

**After install (3-minute setup):**

1. Open `http://127.0.0.1:8787` → set the admin password (≥8 chars)
2. Configure LLM channels in "Models" (≥2 channels + rotation recommended; e.g. DeepSeek:
   `https://api.deepseek.com` + `deepseek-chat` / `deepseek-reasoner`)
3. Install tools as needed in "Host Environment" (the Docker image ships the common toolchain)
4. Create a task with a one-line objective

---


## Why 4zreco

"Autonomous pentest agent" is easily misunderstood as "let an LLM call scanners in a
loop". Anyone who has run authorized engagements knows the hard part is not launching
scans — it is these four problems:

1. **Does it know when it is done?** Most agents accept "the model says so" as done and
   fill reports with "suspected / possible" findings a client cannot accept.
2. **Can it produce evidence?** Scanner hits, version matches and model guesses can all
   generate a finding — without mechanically reproducible request/response pairs,
   command output and impact proof.
3. **Can it keep discipline over long tasks?** Long context loses goals, repeats mistakes,
   forgets scope; short context cannot continue the attack chain.
4. **Is its boundary trustworthy?** It says "authorized scope only", but Bash, MCP,
   browser and proxy all go their own way — the platform doesn't know the real egress
   or the real requests.

**These four problems, competitors mostly leave to prompts; 4zreco turns all of them into code-level mechanisms** — goal gate,
evidence grading & regression, three-layer context, write-back guard and egress
receipts — detailed below.

4zreco's goal is not "more tool calls per run". It decomposes the working style of a
disciplined penetration engineer into mechanisms: **goals must be acceptable, findings
must be provable, attack chains must continue, scope must be enforced in code, long
tasks must stay under control, and cost must be accountable.**

### The difference vs "AI + scanner"

| | Common approach | 4zreco |
|---|---|---|
| Task completion | Model self-assessment / round budget exhausted | Goal + acceptance criteria + `goal_met` gate; unmet goals forced to "incomplete" |
| Finding confirmation | Scanner output goes straight to the DB | Evidence grading + mechanical verification + adversarial self-check; critical/high must be reproducible |
| Reporting | Concatenate findings into Markdown | Word-grade deliverable: goal achievement, traffic evidence, retest records, remediation roadmap |
| Long tasks | Context overflow → forget everything | Index / Summary / Raw three-layer context + compaction + value watchdog |
| Scope control | "Don't go out of scope" in the prompt | Task scope + write-back guard + Program Profile native HTTP hard constraints |
| Egress | Unknown where traffic exits | Read-only per-task egress receipt: roles, capture, proxy pool, UA |
| Quality regression | Manual re-runs | 20 built-in eval scenarios + deterministic finding regression specs |
| Attack surface | Web scanning | Mini-programs / APK / source / JS / LLM / cloud / AD / middleware / wireless / contracts |
| Cost | Single channel burns to rate limit | Multi-channel rotation + circuit breaker + role routing + budget gates + tool-routing learning |

> 4zreco does not chase "one-click pwn everything". Within authorized scope it proves
> what it can, downgrades what it can't, and honestly marks what's incomplete.

Field-tested baseline (real authorized engagement, Kali deployment): 12 tasks, 56,000+
tool calls, **295 confirmed vulnerabilities** (28 critical / 140 high), 2,752 asset
nodes — fully unattended.

### Six things that are hard to copy at once

1. **Mini-program full chain**: not "an unpack script" — wxapkg safe unpack + quality
   gate + `miniapp_audit` + A/B authorization testing + cloud/pay/open-capability + evidence/report.
2. **Mobile / source / JS / contracts**: APK reversing, sourcemap recovery, OpenAPI
   contract enumeration — all landing back on native HTTP and the evidence chain.
3. **Multi attack surface**: AI/LLM, cloud/K8s, Windows AD, 15 middleware protocol
   libraries (MQTT/AMQP/Kafka…), wireless/hardware, smart contracts — not just web scanning.
4. **Egress infrastructure**: proxy pool + Clash/mihomo + SSH pivots + C2 in three forms + per-task egress receipt.
5. **Composable platform**: 35 skills / 13 MCP presets / 92 tools / 16 playbooks / custom
   tools & agents — all UI-configured, effective on next agent assembly.
6. **Quality loop**: goal gate + evidence grading + deterministic regression + 20 eval
   scenarios + OTel / command / log audit trails.

---

## The 60-second version

| Stage | What 4zreco does |
|---|---|
| **Input** | One-line objective + authorized scope (domains/IPs/company); optional SRC Program Profile (platform, scope, excluded, RPS, window, concurrency, dry-run) |
| **Surface** | Mini-program (wxapkg) / APK / source / JS / AI-LLM / cloud-K8s / AD / middleware protocols / wireless / contracts — each loads its own skill & toolchain, never forced through a web-scanning flow |
| **Decompose** | goals agent produces "final acceptable objective + criteria"; process steps (recon/scan/validate) are forbidden as final goals |
| **Orchestrate** | planner reads the dual-graph situation and dispatches 0–4 anchored intents to the frontier; workers CAS-claim one intent at a time |
| **Execute** | native `http_request` / `session_login` / background jobs / task-level scripts / Bash / MCP; HTTP(S) goes through the MITM proxy request-by-request |
| **Write back** | fact / asset / finding / hint written back to both graphs; evidence binds to baseline / proof / verification / supporting traffic |
| **Chain** | after high/critical confirmation, successor intents are auto-dispatched per vulnerability class: injection → exfil → login → lateral; upload → landing → capability bound; unauthorized → IDOR control → impact |
| **Close** | `done` only when every goal is `met`; otherwise `timeout` (incomplete), marked consistently in list / detail / report |
| **Deliver** | Word / Markdown / per-finding docx; reports include goal achievement, evidence, retest entry and remediation advice |
| **Replay** | full activity replay; eval harness scoring; finding regression library replays proof traffic on demand |

---

## Interface

> All screenshots come from `NEXT_PUBLIC_MOCK=1` **purely synthetic demo data**:
> domains use RFC reserved ranges (`*.acme.example` / `*.acme-lab.test`), IPs use
> TEST-NET / private ranges; companies, people, accounts, passwords, vulnerabilities
> and traffic are all fictional. They demonstrate UI and information structure only.

**Global situation**

| Operations overview: pending findings, abnormal tasks, token usage and activity in one screen | Task list: status, goal progress, finding distribution, workers |
| :---: | :---: |
| ![Overview](screenshots/en/4zreco-dashboard.png) | ![Tasks](screenshots/en/4zreco-tasks.png) |

**Task execution & human in the loop**

| Task console: planner reasoning and worker sessions in real time | Task overview: goal achievement, egress receipt, Program Profile, credentials |
| :---: | :---: |
| ![Task console](screenshots/en/4zreco-task-detail.png) | ![Task overview](screenshots/en/4zreco-task-overview.png) |

| Asset coverage graph: tested vs untested and coverage gaps, force-directed | Cross-task findings: severity stats, task attribution, retest/deepen |
| :---: | :---: |
| ![Coverage](screenshots/en/4zreco-task-coverage.png) | ![Findings](screenshots/en/4zreco-findings.png) |

**Findings, evidence & red team**

| Finding detail: summary, repro commands, evidence PoC, status card, Word export | Global traffic: every HTTP(S) exchange stored request-by-request |
| :---: | :---: |
| ![Finding detail](screenshots/en/4zreco-finding-detail.png) | ![Traffic](screenshots/en/4zreco-traffic.png) |

| Native C2: listeners, implant approval, task console, egress modes | Global assets: companies / root domains / IPs / subdomains / apps / services / endpoints |
| :---: | :---: |
| ![C2](screenshots/en/4zreco-c2.png) | ![Assets](screenshots/en/4zreco-assets.png) |

**Platform config & quality operations**

| Vuln intelligence: NVD / KEV / GHSA / PoC time streams, EPSS scoring, sync waterline | Skills: methodology skills, invocation ranking, unmatched-call alerts |
| :---: | :---: |
| ![Vuln intel](screenshots/en/4zreco-vulnintel.png) | ![Skills](screenshots/en/4zreco-skills.png) |

| MCP: presets, per-agent visibility, health checks and latency | Agents: built-in roles + custom, per-role model / skill / MCP / tools |
| :---: | :---: |
| ![MCP](screenshots/en/4zreco-mcp.png) | ![Agents](screenshots/en/4zreco-agents.png) |

| Models & routing: multi-channel rotation, circuit breaking, failover, quota | Host environment: 92-tool health check, install proxy & mirrors, one-click install |
| :---: | :---: |
| ![Models](screenshots/en/4zreco-llm.png) | ![Host env](screenshots/en/4zreco-hostenv.png) |

| Settings: security hardening, notification retention, interface language (5) | Sign-in: choose your language at first install — 5 languages out of the box |
| :---: | :---: |
| ![Settings](screenshots/en/4zreco-settings.png) | ![Sign-in](screenshots/en/4zreco-login.png) |

| Chat & collaboration: task Q&A, ad-hoc analysis, multi-session context | Egress status: recording proxy / pool / global / direct forms and leak verdicts |
| :---: | :---: |
| ![Chat](screenshots/en/4zreco-chat.png) | ![Egress status](screenshots/en/4zreco-egress.png) |

| FOFA connection config: relay endpoint, multi-key rotation, one-click connectivity test | System logs: engine/service event stream for audit & troubleshooting |
| :---: | :---: |
| ![FOFA config](screenshots/en/4zreco-mcp-fofa.png) | ![System logs](screenshots/en/4zreco-logs.png) |

| Advanced settings: constraint injection / intent soft budget / peak-valley scheduling / compaction / experiments, on demand | Mobile: chat / tasks / settings usable at 390px |
| :---: | :---: |
| ![Advanced settings](screenshots/en/4zreco-settings-advanced.png) | ![Mobile](screenshots/en/4zreco-mobile-chat.png) |

---

## Core capabilities

| # | Capability | Summary |
|---|---|---|
| 1 | Multi-agent autonomous execution | planner dispatches intents, workers CAS-claim, main agent takes over conversation; graph changes drive the loop |
| 2 | Goal gate | Every goal carries verifiable criteria; unmet goals block closure |
| 3 | Dual-graph architecture | Global asset graph × per-task exploration graph, stitched by anchors, lineage traceable |
| 4 | Evidence grading & deterministic regression | L1–L4 evidence, four-class traffic binding, replayable finding regression specs |
| 5 | Native execution surface | Native HTTP, session reuse, background jobs, task-level scripts, PoC scaffolds |
| 6 | Context economy | Index ≤3KB / Summary ≤12KB / Raw on demand; discipline fields are never compacted |
| 7 | Cost & model governance | Multi-channel rotation, circuit breaking, role routing, budget gates, quota visibility, tool-routing learning, optional tool trimming |
| 8 | Scope & egress | Program Profile native HTTP hard constraints + per-task egress receipt + untrusted-output isolation |
| 9 | Vulnerability intelligence | NVD/KEV/GHSA/PoC time streams, 30-minute high-severity fast lane, asset fingerprint reverse-matching |
| 10 | Red team & post-exploitation | Callback receiver, native C2 (implant registration approval) + Payload Lab, six-phase methodology, 92 tools/protocol libs |
| 11 | Quality engineering | 20 eval scenarios, A/B comparison, MCP health, OpenTelemetry, activity replay |
| 12 | Delivery | Word / Markdown / per-finding docx; goal achievement and evidence chain fully presented |
| 13 | WeChat mini-programs | wxapkg safe unpack, quality gate, endpoint/secret/cloud audit, A/B authorization tests, cloud dev & open capabilities |
| 14 | Multi attack surface | APK/mobile, source/JS/API contracts, AI/LLM apps, cloud/K8s, AD, middleware protocols, wireless/hardware, smart contracts |
| 15 | Egress infrastructure | Proxy pool, Clash/mihomo subscriptions, SSH pivots, C2 in three forms, egress receipts and scope hard constraints |
| 16 | Scheduling resilience | Peak/valley pricing auto pause-resume, crash restart recovery, in-place restart of timed-out tasks (zero context loss) |

---

## Capability map: one platform, not one scanner

| Domain | What the platform actually ships | Where it closes the loop |
|---|---|---|
| Web / API | Native HTTP, session reuse, A/B identities, `diff_responses`, `api_contract`, `js_audit` | Endpoint assets → IDOR/injection findings → traffic evidence → regression |
| WeChat mini-programs | `mini-program` skill, `miniapp_unpack.sh`, `miniapp_audit`, dedicated playbook | AppID/endpoints/secrets/cloud → asset facts → dual-identity verification → report |
| APK / mobile | `apk-reverse` skill, jadx/apktool/aapt/adb/frida/objection, scripted repack | Package-hash evidence → endpoints/signatures/secrets → backend API pentest |
| Source / frontend | `source-code-hunting` skill, `js_audit` sourcemap recovery, semgrep/gitleaks | Source line → reachability validation → actual request evidence |
| AI / LLM apps | `ai-llm-app-attack` skill, prompt-injection/RAG/tool-abuse methodology | Conversation/tool-call/OOB evidence → finding |
| Cloud / K8s | `cloud-attack-methods` skill, metadata/STS/IAM/object storage/K8s/CI-CD paths | Credential facts → read-only impact validation → evidence |
| Windows AD | `active-directory-attack` skill, impacket/netexec/certipy/BloodHound/kerbrute | Domain paths → least-privilege proof → attack-chain report |
| Middleware protocols | MQTT/AMQP/Kafka/MongoDB/MySQL/PostgreSQL/Redis/SOAP/GitLab/Splunk/network-device clients | Protocol-level enumeration → config/data-plane evidence |
| Wireless / hardware / contracts | `wireless-hardware-attack`, `smart-contract-audit`, firmware/hardware methodology | Dedicated findings and evidence attachments |
| Asset mapping | Asset graph, company scope, FOFA MCP, ScopeSentry sync, coverage matrix | Asset ground truth → planning → coverage gaps → report |
| Egress infrastructure | Proxy pool, Clash/mihomo subscriptions, SSH pivots, C2 (3 forms), egress receipts | Real egress declaration → recording/evidence → delivery |
| Extensibility | 35 skills, 13 MCP presets, 92 tools, 16 playbooks, custom command/script/http/shell tools | Per-task assembly → effective next run |
| Quality & ops | Goal gate, evidence grading, deterministic regression, eval harness, OTel, command/log audit | Acceptable, retestable, debuggable |

> Most comparable projects cover one or two rows of this table and stop at "tool
> output". 4zreco wires every row into the asset graph, evidence chain, findings and
> the report.

---

## Architecture

**Go monolith backend** (`cmd/4zreco`): HTTP server + engine scheduler + MITM proxy + tool execution.
**Next.js frontend** (`web/`): static export embedded via `go:embed`, served from the same binary.
**PostgreSQL**: the sole persistent store; dual-graph (asset × exploration) with anchor stitching.

| Dimension | Common approach | 4zreco's choice |
|---|---|---|
| Runtime | Python scripts + frameworks + Node frontend + Redis/Celery | **Go monolith** + static-export frontend embedded via `go:embed`; one binary |
| State | Process memory / chat history | **PostgreSQL as the single source of truth**: tasks, graphs, intents, findings, evidence, activity all in DB |
| Dependencies | Redis / message queue / vector DB / K8s | **PostgreSQL only**; no MQ, vector DB or K8s required to start |
| Orchestration | One big prompt / fixed pipeline | **Event-driven graph loop**: debounced graph changes wake the planner, frontier CAS-claims, workers take one intent at a time |
| Boundaries | "Don't go out of scope" in the prompt | **Code-level guards**: write-back guard, Program Profile, native HTTP egress checks, approval gates |
| Evidence | Scattered logs/screenshots | **Independent evidence plane**: MITM traffic, four-class binding, sha256 snapshots, artifacts, regression specs |
| Extensibility | Change code | Five extension planes: skills / MCP / tools / playbooks / agents, UI-configured, effective next assembly |
| Ops | SSH and grep logs | SSE live logs, command audit, diagnostics bundle, one-click update, idempotent schema migration |
| Egress | One global proxy | Proxy pool / Clash-mihomo / SSH pivots / C2 (3 forms) / per-task egress receipt |
| Cost | Single model to rate limit | Multi-channel pool, circuit breaking, role routing, budget gates, layered context, tool-routing learning |

In one sentence: **leave uncertainty to the model, keep certainty in the platform.**
The model may guess and try — task state, scope, evidence, completion judgement and
egress may not rely on guesses.

---

## Installation details

> The [Quick Start](#quick-start) covers most cases; this section is the full reference
> for OS choice, four install methods, public deployment and upgrades.

| System | Verdict |
|---|---|
| **Debian 12 (bookworm)** | ✅ **Preferred**: stable, systemd, PostgreSQL in repo, LibreOffice/poppler/uv complete |
| **Ubuntu 22.04 / 24.04 LTS** | ✅ **Preferred**: same family as Debian, LTS |
| **Windows 10/11 (Docker Desktop)** | ✅ Supported: WSL2 backend runs Linux containers, toolchain inside the image |
| **macOS 13+ (Apple Silicon / Intel)** | ✅ Supported: one-command install (brew + launchd, no sudo); missing tools shown honestly in Host Environment |
| Kali | ⚠️ Works (full toolkit out of the box) but rolling updates are risky for production |
| RHEL / Rocky / CentOS Stream | ⚠️ Supported (dnf path); fewer prebuilt tools like ffuf/sqlmap — install as needed |
| Native Windows (exe) | ❌ Not supported: privileged helper / toolchain / daemon scripts are Linux-native; use Docker Desktop or WSL2 |

**Hardware**: minimum 2C4G / 20G disk (excluding tools); **recommended 4C8G / 60G**
(SecLists ~2.5G, nuclei templates, Playwright chromium, LibreOffice).
**Network**: GitHub and LLM gateway access needed during install; use `--install-proxy` in restricted environments.

**Method 1 — one command (Linux, recommended):**

```bash
curl -fsSL https://github.com/c1ayooo/4zreco/releases/latest/download/install.sh | sudo bash
```

Interactive (Enter accepts defaults): deployment form (binary or Docker) → optional
egress proxy → automatic dependency install (PostgreSQL / LibreOffice / poppler /
ImageMagick / fonts) → run user & directories → database init → systemd services →
first start → prints the URL and initial admin password.

Non-interactive:

```bash
# All defaults (binary, direct)
curl -fsSL .../install.sh | sudo bash -s -- -y
# With proxy + common pentest tools
curl -fsSL .../install.sh | sudo bash -s -- --install-proxy=http://10.0.0.14:7897 --with-tools
# Docker form
curl -fsSL .../install.sh | sudo bash -s -- --mode=docker
```

Idempotent: re-running = in-place upgrade; config.json / jwt.key / data / DB untouched.
Uninstall: `systemctl disable --now 4zreco 4zreco-hostd && rm -rf /opt/4zreco`.

**Method 2 — Docker Compose (published images):**

```bash
git clone --depth 1 https://github.com/c1ayooo/4zreco.git 4zreco && cd 4zreco
cp .env.example .env      # at minimum set POSTGRES_PASSWORD; ZRECO_TAG pins a version
docker compose up -d      # → http://127.0.0.1:8787
```

Image `ghcr.io/c1ayooo/4zreco`, amd64/arm64, `ZRECO_TAG` defaults to `latest`; the
pentest toolchain ships inside the image (same set as binary `--with-tools`). Data
lands in `./data`; DB in the `pgdata` volume. Upgrade: `docker compose pull && docker
compose up -d`. Windows uses the `-f docker-compose.windows.yml` override (named
volume for data; callback ports 4444-4450 pre-mapped; set C2 egress mode to `manual`
with the Windows LAN IP).

**Method 3 — prebuilt packages (Linux / macOS, amd64 & arm64):**
download `4zreco-<version>-<os>-<arch>.zip` (+SHA256SUMS) from
[Releases](https://github.com/c1ayooo/4zreco/releases), then:

```bash
cp config.example.json config.json   # fill the database connection
./start.sh                           # → http://127.0.0.1:8787 (loopback only)
```

Use `start.sh` rather than the raw binary — the one-click updater relies on it.

**Method 4 — build from source:**

```bash
cd web && npm ci && npm run build:static && cd ..
cp -r web/out server/webui/dist
CGO_ENABLED=0 go build -tags embedui -o 4zreco ./cmd/4zreco
CGO_ENABLED=0 go build -o 4zreco-hostd ./cmd/4zreco-hostd   # optional (Linux)
./start.sh
```

**Public deployment**: built-in baseline (brute-force protection, fingerprint-resistant
health endpoint, password change revokes sessions, no product name on auth surfaces).
Required: HTTPS reverse proxy + overwrite `X-Forwarded-For`. The console binds to
loopback by default — expose only the HTTPS proxy.

**Upgrades**: one-click update in Settings → Versions: download → SHA256 verify →
smoke test → atomic swap → auto rollback on failure. Data untouched; schema migrations
are idempotent. An update-only proxy (`ZRECO_UPDATE_PROXY` or settings) applies to
version checks and package downloads only — never to task traffic. Upgrading from a
pre-rename release (≤ v0.4.140)? Its updater looks for the old asset names: re-run the
install command once; directories, services and data migrate automatically.

---

## Configuration quick reference

**Database** (`config.json` or `ZRECO_PG_DSN`):

```json
{ "database": { "host": "127.0.0.1", "port": 5432, "user": "zreco",
                "password": "…", "dbname": "zreco", "sslmode": "disable" } }
```

**LLM**: `ANTHROPIC_API_KEY` / `OPENAI_API_KEY` env vars work as fallback; configure
multi-channel + rotation in the UI. Default bind: `127.0.0.1:8787` (loopback only);
use `./start.sh -addr 0.0.0.0:8787` for LAN/public — prefer a reverse proxy.

**Budgets** (Settings → Execution & concurrency):

- `task_budget_tokens` / `task_budget_usd` / `task_budget_minutes`: 0 = unlimited;
- `task_budget_warn_pct`: default 80%, injects a convergence reminder;
- `intent_budget_tokens`: default 3,000,000 per worker intent;
- exhaustion closes the task without running a final planner round.

**Traffic retention (optional)**: `traffic_retention_days` (0 = off) cleans unreferenced
traffic older than N days; dry-run preview; protection set reads evidence snapshots /
regressions / finding timeline / exploration graph — fail-closed.

**Tool visibility (optional)**: `ZRECO_TOOL_VISIBILITY_LIMIT` (default 0 = off) caps
injected tool schemas; the rest load via BM25 + deferred tools.

**Reverse proxy (HTTPS)**: frontend and API/SSE are same-origin — disable proxy
buffering (`proxy_buffering off; proxy_read_timeout 3600s;` for SSE) and pass
`X-Forwarded-For` (rate limiting depends on it).

---

## Built-in inventory: skills / MCP / tools

**Skills** — 24 built-in methodology packs (agentskills.io spec), auto-routed by intent:
`vuln-hunting` / `attack-surface-recon` / `web-attack-methods` / `api-security-testing` /
`api-recon` / `source-code-hunting` / `component-vuln-intel` / `smart-contract-audit` /
`cloud-attack-methods` / `cloud-k8s-hunting` / `active-directory-attack` / `ai-llm-app-attack` /
`apk-reverse` / `binary-mobile-reversing` / `mini-program` / `wireless-hardware-attack` /
`redteam-ops` (six-phase) / `redteam-opsec` / `network-service-enumeration` / `src-hunting`
(48 knowledge packs + 11 process rules) / `playwright-cli` / `scopesentry` / `zero-day-research`
and more. `SKILL.md` is an index; `references/` load on demand — never dumped into context.

**5 built-in playbooks** (task templates with baked-in discipline): Web full-flow pentest /
Internal domain pentest / APK reversing + API pentest / Recon-only asset inventory /
WeChat mini-program pentest. Each embeds authorization boundaries, minimal-verification
discipline, evidence requirements and closure conditions.

**13 MCP presets** (one-click config): FOFA / Quake / Censys / ZoomEye / Playwright /
Chrome DevTools / Burp Suite / Fetch / Sequential Thinking / Memory / Filesystem /
HexStrike (bridges 150+ security tools) / Context7 docs.

**92 host tools / protocol libraries** (health check + on-demand install): network &
host (nmap/masscan/naabu/tlsx/openssl/nc/ssh/tcpdump), subdomains & DNS (subfinder/dig/
dnsx/amass/gau/waybackurls), web & API (httpx/katana/ffuf/feroxbuster/gobuster/nikto/
whatweb/dalfox/arjun/wafw00f/nuclei/sqlmap), credentials & exploitation (hydra/john/
hashcat/impacket/netexec/certipy/bloodhound-python/kerbrute/responder/evil-winrm/
ysoserial/pwntools/searchsploit), tunneling & lateral (chisel/ligolo-ng/socat/
proxychains/sshuttle), post-exploitation enum (linpeas/winpeas/pspy/gitleaks/trivy),
mobile (jadx/apktool/aapt/adb/frida/objection/killwxapkg/wedecode), middleware protocols
(MQTT/AMQP/DB clients/SOAP), corpora (SecLists / nuclei templates).

---

## Agent-owned scope approvals & native DeepSeek search

**scope_auto_approve** (ported from the internal edition): when an agent widens the
engagement range with `add_task_scope`, three policies control the outcome — **all**
(default: approved immediately), **covered** (auto-approve only when the candidate is
covered by approved task/company scope or a registered company asset), **off**
(manual approval per row, S1 semantics). Runaway protection stays on regardless:
public suffixes, over-broad CIDRs (≥/16 public) and goal-typo candidates are always
rejected; public-infrastructure domains are never adopted; `remove_task_scope` can
only retract **agent-added** rows. Switch tiers anytime in Settings → Security & Management.

`web_search`'s deepseek backend now calls DeepSeek's **native search API**
(`POST /v1/tools/search`) — billed per successful request (~¥5 / 1000), **zero model
tokens**, raw query passthrough with full official search syntax, and an independent
credential with https enforcement on official domains.

> The Chinese README carries the full capability deep dives (20 chapters: engine,
> gates, dual-graph, evidence chain, context economy, cost governance, scope & egress,
> intel ops, red team, mini-program, mobile & binary, source/API contracts, multi
> attack surface, egress infrastructure, extensibility, asset mapping, ops handoff) —
> [中文完整版](README.md).

## What's genuinely different

| Dimension | Typical peers | 4zreco |
|---|---|---|
| Completion judgement | LLM self-assessment closes the task | Goal + criteria + `goal_met` gate; unmet goals forced to incomplete |
| Finding trust | Scanner output straight to DB | Mechanical verification + L1–L4 grading + adversarial self-check; critical/high need L3+ |
| Deduplication | Title/URL matching | Multi-key dedup (cve/root/endpoint/param) + merge timeline + cross-task |
| Deep exploitation | Stop at confirmation | Attack-chain auto-continuation (dimension → next hop), L1→L4 escalation discipline |
| Long tasks | One timeout kills the run | Background jobs + task-level shared scripts + session reuse |
| Traffic evidence | None or screenshots | MITM per-request storage + four-class binding + sha256 versioning + report references |
| Post-hoc verification | Manual re-run | Finding-level deterministic regression: replay proof + token/diff/status assertions |
| Attack surface | Web scanning | Mini-programs / APK / source / JS / LLM / cloud / AD / middleware / wireless / contracts |
| Context | Full history / naive truncation | Index 3KB / Summary 12KB / Raw on demand; discipline fields never compacted |
| Scope | Prompt constraints | Task scope + write-back guard + Program Profile native HTTP hard constraints |
| Egress transparency | Undeclared or a proxy address | Proxy pool / Clash-mihomo / SSH pivots / C2 (3 forms) + per-task egress receipt |
| Extensibility | Change code / write prompts | Five configuration planes: skill / MCP / tool / playbook / agent |
| Ops | SSH and grep | SSE logs + command audit + diagnostics + one-click update |
| Cost | Single channel | Multi-channel rotation + circuit breaking + role routing + budget gates + cache (93% hit in the field) |
| Delivery | Markdown | Office-grade Word (cover/TOC/retests/traffic evidence/remediation roadmap) + per-finding docx |

We have not found a second open-source autonomous pentest platform that ships the
**combination**: goal gate + evidence grading + deterministic regression + layered
context + scope hard constraints + egress receipts + budget gates + eval harness.

---

## Fit and non-fit

**Good fit:** authorized pentesting / SRC / bug bounty / internal red teams; assessments
that must be acceptable, reproducible and deliverable; projects with clear scope and
windows; engineering teams studying agent orchestration, evidence governance and context
economics; single-machine or small-cluster deployment without K8s/MQ/vector DB.

**Not a fit:** any unauthorized online system; multi-tenant 24×7 SaaS hosting (this is a
single-instance console); pure "domain in → scan report out" scanning; native Windows
server deployments (use Docker Desktop / WSL2).

---

## Discipline & safety boundaries

- **Authorization first**: tasks declare scope at creation; the asset graph registers
  by scope; the write-back guard blocks out-of-scope assets at the data layer.
- **Minimal-impact verification**: SQLi probes default level 2 / risk 1 (read-only);
  uploads prove capability without dropping backdoors; login tests stop after ≤5
  default-credential attempts; no dictionary bombing of production systems.
- **Approval gates**: destructive commands pass the three-layer gate (deny/judge/ask);
  platform-capability changes go to humans.
- **Manual retests only**: the platform never fires retests automatically; regression
  checks replay bound proof traffic only, state-changing methods need explicit `allow_write`.
- **Credential hygiene**: LLM keys / FOFA keys / proxy credentials live only in runtime
  config — never in the repo, reports or screenshots; exports and logs are sanitized.
- **Boundary honesty**: Program Profile hard constraints cover native HTTP only; Bash/MCP
  egress and scope rely on prompts, host policy and operator discipline — never marketed
  as "hard-limited".

---

## Development

```bash
./dev.sh        # backend(127.0.0.1:8787) + traffic proxy(127.0.0.1:8788) + next dev(:5173)
go test ./...   # full suite against PG (CI runs -p 1 to avoid cross-package deadlocks)
cd web && npx tsc --noEmit && NEXT_EXPORT=1 npx next build
```

Mock preview: `cd web && NEXT_PUBLIC_MOCK=1 npm run dev`.
Issues and PRs welcome: bug fixes / docs directly; features — open an issue first.

---

## Origin

This project began as a fork of the final release (v0.3.15) of
[Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX) — the champion of Baidu's
"Agent+" attack-defense challenge — whose original code lives in git history as the
starting point. Preserved: dual-graph architecture, planner/worker orchestration, MITM
proxy, approval-gate framework, base toolset. Rebuilt: all design docs, CI gates,
dependency decoupling (norma SDK fork), Docker sources. Independently evolved: 900+
commits and ~50k added lines since v0.3.16 across intelligence ops, goal gates, attack
chains, execution surface, dedup/merge, evidence chain, the skill system, context
economy, evaluation and regression — no code-level relation to the original remains.

---

## License & disclaimer

**AGPL-3.0** — derivative works (including network services) must be open-sourced alike.
Full terms in [LICENSE](LICENSE).

**This tool is for personal learning, code research and local technical verification
only. It must not be used to test any online system or website.** Permitted: reading and
studying the source, verification in isolated local environments. Prohibited: scanning,
probing or exploiting any online system (authorized or not), real penetration
engagements, production use, unauthorized access, data theft.

Users must comply with all applicable laws and regulations in their jurisdiction.
**All legal liability arising from use of this tool rests solely with the user.**
Provided "as is", without warranty. Downloading, installing or using it constitutes
acceptance of these terms.

<div align="center">

**4zreco** — find the crack in the perimeter, and prove it.

</div>
