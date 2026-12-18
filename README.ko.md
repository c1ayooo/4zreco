<div align="center">

[🇨🇳 中文](README.md) | [🇬🇧 English](README.en.md) | [🇷🇺 Русский](README.ru.md) | [🇯🇵 日本語](README.ja.md) | **🇰🇷 한국어**

<img src="screenshots/4zreco-logo.png" width="88" alt="4zreco"/>

# 4zreco

**AI 자율 침투 테스트 플랫폼 · 한 줄 목표에서 납품 가능한 취약점 보고서까지**

> 방어선의 균열을 찾아내고, 그 균열을 증명해 보이겠다.

[![CI](https://github.com/c1ayooo/4zreco/actions/workflows/ci.yml/badge.svg)](https://github.com/c1ayooo/4zreco/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-AGPL--3.0-blue)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Docker-lightgrey)
![Docker](https://img.shields.io/badge/Docker-ghcr.io-2496ED?logo=docker&logoColor=white)

**Go 모놀리스 백엔드** · **Next.js 내장 프론트엔드** · **PostgreSQL** · **멀티 에이전트 자율 실행** · **전 구간 증거 트레일**

📦 [한 줄 명령 설치](#빠른-시작) · 🧠 [단일 스킬판 ](https://github.com/chu0119/pojun-skill)<!-- rename-compat: 上游技能仓库仍在旧名下 --> — 플랫폼 방법론을 하나의 스킬로 압축, 어떤 AI 에이전트든 즉시 사용

📊 **실전 기준선(실제 승인 프로젝트, Kali 배치)**: 12개 작업 · 56,000+ 도구 호출 · **295개 확인된 취약점**(치명 28 / 높음 140) — 완전 무인 운영

<img src="screenshots/ko/4zreco-dashboard.png" width="860" alt="4zreco — 작전 상황"/>

<sub>↑ 작전 콘솔 · UI는 中文 / English / Русский / 日本語 / 한국어 지원(합성 데모 데이터, [스크린샷](#스크린샷) 참조)</sub>

</div>

---

## 빠른 시작

> **PostgreSQL** 필요(설치 스크립트/Compose가 자동 처리). 탐색에는 UI에서 **LLM** 설정
> (Anthropic / OpenAI / 호환 게이트웨이, 멀티 채널 로테이션). UI 언어는 중국어·영어·러시아어·
> 일본어·한국어 5개. 첫 설치에서 선택하고, 업데이트 후에도 유지되며, 설정에서 언제든 변경 가능.

**Linux (Debian / Ubuntu / RHEL / Kali, root, 완전 자동 대화형 설치):**

```bash
curl -fsSL https://github.com/c1ayooo/4zreco/releases/latest/download/install.sh | sudo bash
```

설치 스크립트는 먼저 **인터페이스 언어**를 묻습니다(中文 / English / Русский /
日本語 / 한국어 — Enter는 기본값). 이후 설치 대화는 해당 언어로 진행되며 설치된
콘솔도 해당 언어로 열립니다. 이어서 배포 형태(바이너리 / Docker), 아웃바운드 프록시
(빈값 = 직접 연결), 침투 도구 체인 설치 방식(전체 / 경량 / 나중에 — 경량과 나중에는
「호스트 환경」페이지에서 언제든 추가 가능)을 확인합니다.

**macOS 13+ (Apple Silicon / Intel, 한 줄 명령, sudo 불필요):**

```bash
curl -fsSL https://github.com/c1ayooo/4zreco/releases/latest/download/install.sh | bash
```

**Windows / Docker (도구 체인은 이미지 안, 호스트 제로 설치):**

```bash
git clone --depth 1 https://github.com/c1ayooo/4zreco.git 4zreco && cd 4zreco
cp .env.example .env    # Windows는 copy 사용. 최소한 POSTGRES_PASSWORD 변경
# Windows (Docker Desktop, WSL2 백엔드):
docker compose -f docker-compose.yml -f docker-compose.windows.yml up -d
# macOS (Docker Desktop / OrbStack):
docker compose -f docker-compose.yml -f docker-compose.macos.yml up -d
# Linux:
docker compose up -d
# → http://127.0.0.1:8787
```

> **원격 호스트 (VPS / 클라우드)**: 콘솔은 기본적으로 `127.0.0.1`에만 바인드.
> 먼저 터널 `ssh -L 8787:127.0.0.1:8787 <user>@<host>`을 열고 `http://127.0.0.1:8787`
> 접속. 또는 설치 시 `--listen=0.0.0.0:8787` 명시(경고 표시. 공개는 HTTPS 리버스 프록시 권장).

**설치 후 (3분 설정):**

1. `http://127.0.0.1:8787` 열기 → 관리자 비밀번호 초기화(8자 이상)
2. "모델"에서 LLM 채널 구성(≥2 채널 + 로테이션 권장. DeepSeek 예:
   `https://api.deepseek.com` + `deepseek-chat` / `deepseek-reasoner`)
3. "호스트 환경"에서 필요한 도구 설치(Docker 이미지에 주요 도구 체인 내장)
4. 새 작업을 만들고 한 줄 목표 입력

---


## 왜 4zreco인가

"자율 침투 에이전트 = LLM이 스캐너를 계속 호출"이라고 오해하기 쉽습니다. 실제로
승인된 프로젝트를 수행해 본 사람은 어려움이 스캔 발사가 아니라 다음 네 가지 문제임을 압니다:

1. **완료를 스스로 판단할 수 있는가?** 대부분의 에이전트는 "모델이 완료라고 했다"를 완료로
   받아들이고, 보고서는 "의심/가능성" 투성이가 되어 검수할 수 없습니다.
2. **증거를 내놓을 수 있는가?** 스캐너 히트·버전 일치·모델 추측 모두 finding을 만들 수 있지만,
   기계적으로 재현 가능한 요청/응답, 명령 출력, 영향 증명은 내놓지 못합니다.
3. **긴 작업에서 규율을 유지할 수 있는가?** 컨텍스트가 길어지면 목표를 잃고 같은 실수를
   반복하며 범위를 잊습니다. 짧으면 공격 체인을 이어가지 못합니다.
4. **경계를 신뢰할 수 있는가?** "승인 범위만"이라 쓰여 있어도 Bash·MCP·브라우저·프록시가
   제각각 통신하고, 플랫폼은 실제 출구와 실제 요청을 모릅니다.

**이 네 가지 문제, 경쟁사들은 대부분 프롬프트에 맡깁니다. 4zreco은 전부 코드 수준의
메커니즘으로 만들었습니다** — 목표 게이트, 증거 등급과 회귀, 3층 컨텍스트, 쓰기 되돌림
가드와 출구 영수증 — 아래에서 하나씩 펼칩니다.

4zreco의 목표는 "AI가 더 많은 도구를 호출하게 하는 것"이 아니라, 규율 있는 침투 테스터의
작업 방식을 실행 가능한 메커니즘으로 분해하는 것입니다: **목표는 검수 가능, 발견은 증명 가능,
공격 체인은 계속 가능, 범위는 코드로 강제, 긴 작업은 수렴 가능, 비용은 산정 가능.**

### "AI + 스캐너"와의 본질적 차이

| | 일반적 접근 | 4zreco |
|---|---|---|
| 작업 완료 | 모델 자가평가 / 라운드 예산 소진 | 목표 + 검수 기준 + `goal_met` 게이트. 미달성은 "미완료"로 강제 기록 |
| 취약점 확인 | 스캐너 출력 그대로 등록 | 증거 등급 + 기계 검증 + 대항적 자가 점검. critical/high는 재현 필수 |
| 보고서 | finding 나열을 Markdown으로 | Word 공문 수준: 목표 달성 상황·트래픽 증거·재검증 기록·수정 로드맵 |
| 긴 작업 | 컨텍스트 초과로 망각 | Index / Summary / Raw 3층 컨텍스트 + 압축 + 가치 워치독 |
| 범위 제어 | 프롬프트에 "범위 외 금지" | 작업 범위 + 쓰기 되돌림 가드 + Program Profile의 네이티브 HTTP 하드 제약 |
| 출구 | 트래픽의 실제 출구 불명 | 작업 구축 시 읽기 전용 출구 영수증: 역할·캡처·프록시 풀·UA |
| 품질 회귀 | 수동 재실행 | 내장 20개 평가 시나리오 + 결정론적 finding 회귀 라이브러리 |
| 공격면 | 웹 스캔 중심 | 미니프로그램 / APK / 소스 / JS / LLM / 클라우드 / AD / 미들웨어 / 무선 / 컨트랙트 |
| 비용 | 단일 채널이 제한까지 소진 | 멀티 채널 로테이션 + 서킷 브레이커 + 역할 라우팅 + 예산 게이트 + 도구 라우팅 학습 |

> 4zreco은 "한 번의 클릭으로 모든 표적을 뚫는" 것을 추구하지 않습니다. 승인된 범위 안에서
> **증명할 수 있는 것은 깊이 파고, 증명할 수 없는 결론은 강등하고, 완료하지 못한 작업은
> 솔직하게 미완료로 기록합니다.**

실전 기준선(실제 승인 프로젝트, Kali 배치): 12개 작업, 56,000+ 도구 호출,
**295개 확인된 취약점**(치명 28 / 높음 140), 2,752개 자산 노드 — 완전 무인 운영.

### 한 번에 따라 하기 어려운 6가지

1. **WeChat 미니프로그램 풀 체인**: 언팩 스크립트 제공이 아니라 wxapkg 안전 언팩 + 품질 게이트 +
   `miniapp_audit` + A/B 권한 테스트 + 클라우드 개발·결제·오픈 기능 + 증거/보고서.
2. **모바일 / 소스 / JS / 컨트랙트**: APK 리버스, sourcemap 복원, OpenAPI 컨트랙트 열거 —
   모두 네이티브 HTTP와 증거 체인으로 귀결.
3. **멀티 공격면**: AI/LLM, 클라우드/K8s, Windows AD, 15개 미들웨어 프로토콜 라이브러리
   (MQTT/AMQP/Kafka…), 무선/하드웨어, 스마트 컨트랙트 — 웹 스캔만이 아닙니다.
4. **출구 인프라**: 프록시 풀 + Clash/mihomo + SSH 피벗 + C2 3형태 + 작업별 출구 영수증.
5. **조립 가능한 플랫폼**: 24 스킬 / 13 MCP 프리셋 / 92 도구 / 5 플레이북 / 커스텀 도구·에이전트 —
   모두 UI 설정, 다음 에이전트 조립부터 적용.
6. **품질 루프**: 목표 게이트 + 증거 등급 + 결정론적 회귀 + 20개 평가 시나리오 + OTel / 명령 / 로그 감사.

---

## 60초 요약

| 단계 | 4zreco의 동작 |
|---|---|
| **입력** | 한 줄 목표 + 승인 범위(도메인/IP/기업); 선택적으로 SRC Program Profile(플랫폼, scope, excluded, RPS, 시간창, 동시성, dry-run) |
| **전문 공격면** | 미니프로그램(wxapkg) / APK / 소스 / JS / AI-LLM / 클라우드-K8s / AD / 미들웨어 프로토콜 / 무선 / 컨트랙트 — 각자의 스킬과 도구 체인을 로드하고 웹 절차를 억지로 적용하지 않음 |
| **분해** | goals 에이전트가 "최종 검수 가능 목표 + criteria" 생성. 정찰·스캔·검증 같은 과정을 최종 목표로 쓰는 것 금지 |
| **오케스트레이션** | planner가 이중 그래프 상황을 읽고 앵커된 intent를 0~4개 frontier에 투입. worker는 CAS로 하나씩 인출 |
| **실행** | 네이티브 `http_request` / `session_login` / 백그라운드 작업 / 작업 단위 스크립트 / Bash / MCP. HTTP(S)는 MITM 경유로 요청 단위 기록 |
| **쓰기 되돌림** | fact / asset / finding / hint를 두 그래프에 기록. 증거는 baseline / proof / verification / supporting 4류 트래픽에 바인딩 |
| **체인 지속** | high/critical 확인 후 취약점 클래스에 따라 후속 intent 자동 투입: 인젝션→유출→로그인→횡이동. 업로드→설치→능력 경계. 무인증→IDOR 대조→영향 평가 |
| **마무리** | 전체 목표 `met`일 때만 `done`. 그 외에는 `timeout`(미완료)로 목록·상세·보고서 3곳에 일관 표기 |
| **납품** | Word / Markdown / 취약점별 docx. 보고서에 목표 달성 상황·증거·재검증 입구·수정 제안 첨부 |
| **복기** | activity 전 체인 재생. 평가 harness 채점. finding 회귀 라이브러리로 proof 트래픽 수동 재생 |

---

## 스크린샷

> 아래 스크린샷은 모두 `NEXT_PUBLIC_MOCK=1`의 **순수 합성 데모 데이터**입니다:
> 도메인은 RFC 예약역(`*.acme.example` / `*.acme-lab.test`), IP는 TEST-NET / 사설 대역.
> 기업·인명·계정·비밀번호·취약점·트래픽은 모두 가공입니다. UI와 정보 구조 시연 용도로만 사용.

**전체 상황**

| 작전 요약: 처리 대기 발견·이상 작업·Token 소비·활동 스트림을 한 화면에 | 작업 목록: 상태·목표 진행·취약점 분포·워커 한눈에 |
| :---: | :---: |
| ![작전 요약](screenshots/ko/4zreco-dashboard.png) | ![작업 목록](screenshots/ko/4zreco-tasks.png) |

**작업 실행과 휴먼인루프**

| 작업 작전대: planner 판단과 worker 실행 세션 실시간 표시 | 작업 개요: 목표 달성·출구 영수증·Program Profile·로그인 자격증명 |
| :---: | :---: |
| ![작업 상세](screenshots/ko/4zreco-task-detail.png) | ![작업 개요](screenshots/ko/4zreco-task-overview.png) |

| 자산 커버리지 그래프: 검증/미검증과 커버리지 공백을 포스 그래프로 탐색 | 작업 간 발견: 심각도 통계·소속 작업·재검증/심화 입구 |
| :---: | :---: |
| ![커버리지](screenshots/ko/4zreco-task-coverage.png) | ![발견](screenshots/ko/4zreco-findings.png) |

**발견·증거·레드팀**

| 취약점 상세: 요약·재현 명령·증거 PoC·상태 카드·Word 내보내기 | 전역 트래픽: 모든 HTTP(S) 왕래를 요청 단위 보존 |
| :---: | :---: |
| ![취약점 상세](screenshots/ko/4zreco-finding-detail.png) | ![트래픽](screenshots/ko/4zreco-traffic.png) |

| 네이티브 C2: 리스너·임플란트 승인·작업 콘솔·출구 형태 | 전역 자산: 기업 / 루트 도메인 / IP / 서브도메인 / 앱 / 서비스 / 엔드포인트 통합 대장 |
| :---: | :---: |
| ![C2](screenshots/ko/4zreco-c2.png) | ![자산](screenshots/ko/4zreco-assets.png) |

**플랫폼 설정과 품질 운영**

| 취약점 인텔리전스: NVD / KEV / GHSA / PoC 타임라인, EPSS 점수와 동기화 수위 | 스킬 라이브러리: 방법론 스킬·호출 랭킹·미적중 경보 |
| :---: | :---: |
| ![취약점 인텔](screenshots/ko/4zreco-vulnintel.png) | ![스킬](screenshots/ko/4zreco-skills.png) |

| MCP: 기본 프리셋·에이전트별 가시성·헬스 체크와 지연 | Agents: 내장 역할 + 커스텀, 역할별 모델 / 스킬 / MCP / 도구 |
| :---: | :---: |
| ![MCP](screenshots/ko/4zreco-mcp.png) | ![Agents](screenshots/ko/4zreco-agents.png) |

| 모델과 라우팅: 멀티 채널 로테이션·서킷 브레이커·페일오버·할당량 | 호스트 환경: 92개 도구/프로토콜 점검·설치 프록시와 미러·원클릭 설치 |
| :---: | :---: |
| ![모델](screenshots/ko/4zreco-llm.png) | ![호스트 환경](screenshots/ko/4zreco-hostenv.png) |

| 시스템 설정: 보안 강화·알림 보존·표시 언어(5개) 전환 | 로그인: 첫 설치에서 언어 선택 — 5개 언어 즉시 사용 |
| :---: | :---: |
| ![시스템 설정](screenshots/ko/4zreco-settings.png) | ![로그인](screenshots/ko/4zreco-login.png) |

| 채팅 & 협업: 작업 Q&A, 즉석 분석, 다중 세션 컨텍스트 참조 | Egress 상태: 녹화 프록시 / 풀 / 글로벌 / 직접 형태와 누출 판정 |
| :---: | :---: |
| ![채팅](screenshots/ko/4zreco-chat.png) | ![Egress 상태](screenshots/ko/4zreco-egress.png) |

| FOFA 연결 설정: 릴레이 엔드포인트, 다중 키 로테이션, 원클릭 연결 테스트 | 시스템 로그: 엔진/서비스 이벤트 스트림(감사와 문제 해결) |
| :---: | :---: |
| ![FOFA 설정](screenshots/ko/4zreco-mcp-fofa.png) | ![시스템 로그](screenshots/ko/4zreco-logs.png) |

| 고급 설정: 제약 주입 / 인텐트 소프트 예산 / 피크밸 스케줄 / 압축 / 실험 기능을 필요시 표시 | 모바일: 390px 폭에서 채팅 / 작업 / 설정 사용 가능 |
| :---: | :---: |
| ![고급 설정](screenshots/ko/4zreco-settings-advanced.png) | ![모바일](screenshots/ko/4zreco-mobile-chat.png) |

---

## 핵심 기능 목록

| # | 기능 | 한 줄 요약 |
|---|---|---|
| 1 | 멀티 에이전트 자율 실행 | planner가 intent 투입, worker가 CAS 인출, mainagent가 대화 인수. 그래프 변화가 루프를 구동 |
| 2 | 목표 게이트 | 각 목표에 검증 가능한 criteria. 미달성 시 마무리 불허 |
| 3 | 이중 그래프 구조 | 전역 자산 그래프 × 작업별 탐색 그래프, 앵커로 봉합, 계보 추적 가능 |
| 4 | 증거 등급과 결정론적 회귀 | L1~L4 증거, 4류 트래픽 바인딩, 재생 가능한 finding 회귀 spec |
| 5 | 네이티브 실행면 | 네이티브 HTTP, 세션 재사용, 백그라운드 작업, 작업 단위 스크립트, PoC 골격 |
| 6 | 컨텍스트 경제 | Index ≤3KB / Summary ≤12KB / Raw 온디맨드. 규율 필드는 압축하지 않음 |
| 7 | 비용과 모델 거버넌스 | 멀티 채널 로테이션, 서킷 브레이커, 역할 라우팅, 예산 게이트, 할당량 가시화, 도구 라우팅 학습, 선택적 도구 축소 |
| 8 | 범위와 출구 | Program Profile의 네이티브 HTTP 하드 제약 + 작업별 출구 영수증 + 비신뢰 출력 격리 |
| 9 | 취약점 인텔리전스 | NVD/KEV/GHSA/PoC 타임라인, 고위험 30분 패스트레인, 자산 지문 역매칭 |
| 10 | 레드팀과 포스트 익스플로잇 | 콜백 수신기, 네이티브 C2(임플란트 등록 승인) + Payload Lab, 6단계 방법론, 92 도구 |
| 11 | 품질 엔지니어링 | 20개 평가 시나리오, A/B 비교, MCP 헬스, OpenTelemetry, activity 재생 |
| 12 | 납품 | Word / Markdown / 취약점별 docx. 목표 달성 상황과 증거 체인 완전 표시 |
| 13 | WeChat 미니프로그램 | wxapkg 안전 언팩, 품질 게이트, API·시크릿·클라우드 환경 감사, A/B 권한, 클라우드 개발과 오픈 기능 |
| 14 | 멀티 공격면 | APK·모바일, 소스·JS·API 컨트랙트, AI/LLM 앱, 클라우드/K8s, AD, 미들웨어 프로토콜, 무선/하드웨어, 스마트 컨트랙트 |
| 15 | 출구 인프라 | 프록시 풀, Clash/mihomo 구독, SSH 피벗, C2 3형태, 출구 영수증과 범위 하드 제약 |
| 16 | 스케줄링 회복성 | 전기 요금 피크대 자동 중지·재개, 크래시 후 자동 복구, 타임아웃 작업 현장 재시작(컨텍스트 무손실) |

---

## 케이퍼빌리티 맵: 하나의 플랫폼, 하나의 스캐너가 아님

| 영역 | 플랫폼이 실제로 가진 것 | 루프가 닫히는 곳 |
|---|---|---|
| Web / API | 네이티브 HTTP, 세션 재사용, A/B 신원, `diff_responses`, `api_contract`, `js_audit` | 엔드포인트 자산 → IDOR·인젝션 finding → 트래픽 증거 → 회귀 |
| WeChat 미니프로그램 | `mini-program` 스킬, `miniapp_unpack.sh`, `miniapp_audit`, 전용 플레이북 | AppID·API·시크릿·클라우드 → 자산 팩트 → 이중 신원 검증 → 보고서 |
| APK / 모바일 | `apk-reverse` 스킬, jadx/apktool/aapt/adb/frida/objection, 재패키징 스크립트화 | 패키지 해시 증거 → API·서명·시크릿 → 백엔드 API 침투 |
| 소스 / 프론트 | `source-code-hunting` 스킬, `js_audit` sourcemap 복원, semgrep/gitleaks | 소스 라인 → 도달성 검증 → 실제 요청 증거 |
| AI / LLM 앱 | `ai-llm-app-attack` 스킬, 프롬프트 인젝션/RAG/도구 남용 방법론 | 대화·도구 호출·OOB 증거 → finding |
| 클라우드 / K8s | `cloud-attack-methods` 스킬, 메타데이터/STS/IAM/오브젝트 스토리지/K8s/CI-CD 경로 | 자격증명 팩트 → 읽기 전용 영향 검증 → 증거 |
| Windows AD | `active-directory-attack` 스킬, impacket/netexec/certipy/BloodHound/kerbrute | 도메인 경로 → 최소 권한 증명 → 공격 체인 보고서 |
| 미들웨어 프로토콜 | MQTT/AMQP/Kafka/MongoDB/MySQL/PostgreSQL/Redis/SOAP/GitLab/Splunk/네트워크 장비 클라이언트 | 프로토콜 수준 열거 → 설정·데이터면 증거 |
| 무선 / 하드웨어 / 컨트랙트 | `wireless-hardware-attack`, `smart-contract-audit`, 펌웨어·하드웨어 방법론 | 전문 finding과 증거 첨부 |
| 자산 매핑 | 자산 그래프, 기업 scope, FOFA MCP, ScopeSentry 동기화, 커버리지 매트릭스 | 자산 진값 → 계획 → 커버리지 공백 → 보고서 |
| 출구 인프라 | 프록시 풀, Clash/mihomo 구독, SSH 피벗, C2(3형태), 출구 영수증 | 실출구 선언 → 기록·증거 → 납품 |
| 확장성 | 24 스킬, 13 MCP 프리셋, 92 도구, 5 플레이북, 커스텀 command/script/http/shell 도구 | 작업별 조립 → 다음 실행부터 적용 |
| 품질·운영 | 목표 게이트, 증거 등급, 결정론적 회귀, 평가 harness, OTel, 명령·로그 감사 | 검수 가능·재검증 가능·장애 추적 가능 |

> 대부분의 유사 프로젝트는 이 표의 1~2행만 충족하고 "도구 출력"에서 멈춥니다. 4zreco은
> 모든 행을 자산 그래프·증거 체인·finding·보고서에 연결합니다.

---

## 아키텍처

**Go 모놀리스 백엔드**(`cmd/4zreco`): HTTP 서버 + 엔진 스케줄러 + MITM 프록시 + 도구 실행.
**Next.js 프론트엔드**(`web/`): 정적 익스포트를 `go:embed`로 내장, 같은 바이너리가 서빙.
**PostgreSQL**: 유일한 영속 저장소. 이중 그래프(자산 × 탐색)를 앵커로 봉합.

| 차원 | 일반적 접근 | 4zreco의 선택 |
|---|---|---|
| 런타임 | Python 스크립트 + 프레임워크 + Node 프론트 + Redis/Celery | **Go 모놀리스** + `go:embed` 내장 프론트. 바이너리 1개 |
| 상태 | 프로세스 메모리 / 대화 이력 | **PostgreSQL이 유일한 진실원**: 작업·그래프·intent·finding·증거·activity 모두 DB로 |
| 의존성 | Redis / 메시지 큐 / 벡터 DB / K8s | **PostgreSQL만**. MQ·벡터 DB·K8s 없이도 기동 |
| 오케스트레이션 | 거대 프롬프트 1개 / 고정 파이프라인 | **이벤트 구동 그래프 루프**: 그래프 변화를 디바운스해 planner 기상, frontier는 CAS 인출, worker는 한 번에 하나 |
| 경계 | 프롬프트에 "범위 외 금지" | **코드 수준 가드**: 쓰기 되돌림 가드, Program Profile, 네이티브 HTTP 출구 검사, 승인 게이트 |
| 증거 | 산재한 로그·스크린샷 | **독립 증거면**: MITM 트래픽, 4류 바인딩, sha256 스냅샷, 아티팩트, 회귀 spec |
| 확장 | 코드 수정 | 5개 확장면: 스킬 / MCP / 도구 / 플레이북 / 에이전트. UI 설정, 다음 조립부터 적용 |
| 운영 | SSH로 로그 뒤지기 | SSE 실시간 로그, 명령 감사, 진단 패키지, 원클릭 업데이트, 멱등 스키마 마이그레이션 |
| 출구 | 전역 프록시 1개 | 프록시 풀 / Clash-mihomo / SSH 피벗 / C2(3형태) / 작업별 출구 영수증 |
| 비용 | 단일 모델이 제한까지 소진 | 멀티 채널 풀, 서킷 브레이커, 역할 라우팅, 예산 게이트, 계층화 컨텍스트, 도구 라우팅 학습 |

한 문장으로: **불확실성은 모델에, 확실성은 플랫폼에.** 모델은 추측과 시행착오를 할 수 있지만,
작업 상태·범위·증거·완료 판정·출구는 추측에 맡기지 않습니다.

---

## 설치 상세

> [빠른 시작](#빠른-시작)으로 대부분 충분합니다. 여기서는 OS 선택, 4가지 설치 방법,
> 공개 배포와 업데이트의 전체 레퍼런스를 제공합니다.

| OS | 판정 |
|---|---|
| **Debian 12 (bookworm)** | ✅ **최우선**: 안정, systemd, PostgreSQL 리포지토리 내장, LibreOffice/poppler/uv 완비 |
| **Ubuntu 22.04 / 24.04 LTS** | ✅ **최우선**: Debian 동계열, LTS |
| **Windows 10/11 (Docker Desktop)** | ✅ 지원: WSL2 백엔드로 Linux 컨테이너, 도구 체인은 이미지 안 |
| **macOS 13+ (Apple Silicon / Intel)** | ✅ 지원: 한 줄 명령 설치(brew + launchd, sudo 불필요). 누락 도구는 호스트 환경 페이지에 솔직 표시 |
| Kali | ⚠️ 사용 가능(풀 세트 내장)이나 rolling 업데이트 리스크로 운영 환경 비권장 |
| RHEL / Rocky / CentOS Stream | ⚠️ 지원(dnf). ffuf/sqlmap 등 사전 구축이 적어 필요 시 수동 설치 |
| 네이티브 Windows (exe) | ❌ 미지원: 특권 헬퍼·도구 체인·데몬이 Linux 전용. Docker Desktop / WSL2 사용 |

**하드웨어**: 최소 2코어 4G / 20G 디스크. **권장 4코어 8G / 60G**
(SecLists 약 2.5G, nuclei 템플릿, Playwright chromium, LibreOffice 포함).

**방법 1 — 한 줄 명령(Linux, 권장):**

```bash
curl -fsSL https://github.com/c1ayooo/4zreco/releases/latest/download/install.sh | sudo bash
```

대화형(Enter는 기본값): 배치 형태(바이너리 or Docker) → 선택적 출구 프록시 →
의존성 자동 설치(PostgreSQL / LibreOffice / poppler / ImageMagick / 폰트) → 실행 사용자와
디렉터리 → DB 초기화 → systemd 서비스 → 첫 기동 → 주소와 초기 관리자 비밀번호 출력.

비대화형:

```bash
curl -fsSL .../install.sh | sudo bash -s -- -y
curl -fsSL .../install.sh | sudo bash -s -- --install-proxy=http://10.0.0.14:7897 --with-tools
curl -fsSL .../install.sh | sudo bash -s -- --mode=docker
```

멱등: 재실행 = 제자리 업그레이드. config.json / jwt.key / 데이터 / DB 불변.
제거: `systemctl disable --now 4zreco 4zreco-hostd && rm -rf /opt/4zreco`.

**방법 2 — Docker Compose(공개된 이미지):**

```bash
git clone --depth 1 https://github.com/c1ayooo/4zreco.git 4zreco && cd 4zreco
cp .env.example .env      # 최소한 POSTGRES_PASSWORD. ZRECO_TAG로 버전 고정 가능
docker compose up -d      # → http://127.0.0.1:8787
```

이미지 `ghcr.io/c1ayooo/4zreco`, amd64/arm64, `ZRECO_TAG` 기본값 `latest`. 침투 도구
체인은 이미지 내장(바이너리 `--with-tools`와 동일 세트). 데이터는 `./data`, DB는 `pgdata`
볼륨. 업데이트: `docker compose pull && docker compose up -d`. Windows는
`-f docker-compose.windows.yml` 오버라이드 사용(named volume, 콜백 포트 4444-4450 사전
매핑, C2 출구는 `manual` + Windows LAN IP).

**방법 3 — 빌드된 패키지(Linux / macOS, amd64·arm64):**
[Releases](https://github.com/c1ayooo/4zreco/releases)에서
`4zreco-<버전>-<os>-<arch>.zip`(+SHA256SUMS) 다운로드:

```bash
cp config.example.json config.json   # DB 연결 기입
./start.sh                           # → http://127.0.0.1:8787(루프백만)
```

원시 바이너리 대신 `start.sh`로 기동하세요 — 원클릭 업데이트가 이에 의존합니다.

**방법 4 — 소스에서 빌드:**

```bash
cd web && npm ci && npm run build:static && cd ..
cp -r web/out server/webui/dist
CGO_ENABLED=0 go build -tags embedui -o 4zreco ./cmd/4zreco
CGO_ENABLED=0 go build -o 4zreco-hostd ./cmd/4zreco-hostd   # 선택(Linux)
./start.sh
```

**공개 배포**: 내장 보안 기준(브루트포스 방어, 지문을 남기지 않는 health, 비밀번호 변경 시
세션 폐기, 인증면에 제품명 미표시). 필수: HTTPS 리버스 프록시 + `X-Forwarded-For` 재작성.
콘솔은 기본적으로 루프백만 바인드 — 공개하는 것은 HTTPS 프록시만.

**업데이트**: 설정 → 버전의 "원클릭 업데이트": 다운로드 → SHA256 검증 → 스모크 테스트 →
아토믹 교체 → 실패 시 자동 롤백. 데이터 불변, 스키마 마이그레이션은 멱등. 업데이트 전용
프록시(`ZRECO_UPDATE_PROXY` 또는 설정)는 버전 확인과 패키지 다운로드에만 작용하고,
작업 트래픽에는 결코 영향을 주지 않습니다. 개명 전 버전(≤ v0.4.140)에서 업데이트하려면
이전 업데이터가 이전 패키지 이름을 찾으므로 원클릭 업데이트를 사용할 수 없습니다. 설치
명령을 한 번 다시 실행하세요. 디렉터리, 서비스, 데이터는 자동으로 마이그레이션됩니다.

---

## 설정 빠른 참조

**데이터베이스**(`config.json` 또는 `ZRECO_PG_DSN`):

```json
{ "database": { "host": "127.0.0.1", "port": 5432, "user": "zreco",
                "password": "…", "dbname": "zreco", "sslmode": "disable" } }
```

**LLM**: `ANTHROPIC_API_KEY` / `OPENAI_API_KEY` 환경 변수도 폴백으로 동작. 멀티 채널 +
로테이션은 UI에서 설정. 기본 바인드 `127.0.0.1:8787`(루프백만). LAN·공개 직결은
`./start.sh -addr 0.0.0.0:8787` — 리버스 프록시 권장.

**예산**(설정 → 실행과 동시성): `task_budget_tokens` / `task_budget_usd` /
`task_budget_minutes`(0 = 무제한); `task_budget_warn_pct`(기본 80%);
`intent_budget_tokens`(기본 3,000,000, worker intent 단위); 소진 시 최종 planner 라운드 없이 마무리.

**트래픽 보존(선택)**: `traffic_retention_days`(0 = 끔)로 N일 초과 미참조 트래픽 청소.
dry-run 미리보기 지원. 보호 세트는 증거 스냅샷·회귀·finding 타임라인·탐색 그래프에서 읽어
fail-closed.

**도구 가시성(선택)**: `ZRECO_TOOL_VISIBILITY_LIMIT`(기본 0 = 끔)로 주입할 도구 스키마 수
제한. 나머지는 BM25 + deferred tools로 온디맨드 로드.

**리버스 프록시(HTTPS)**: 프론트와 API/SSE는 동일 오리진 — 프록시 버퍼링 비활성
(SSE를 위해 `proxy_buffering off; proxy_read_timeout 3600s;`) 및 `X-Forwarded-For` 전달
(속도 제한이 의존).

---

## 내장 자산: 스킬 / MCP / 도구

**스킬** — 35개 내장 방법론 팩(agentskills.io 규격, intent에 따라 자동 라우팅):
`vuln-hunting` / `attack-surface-recon` / `web-attack-methods` / `api-security-testing` /
`api-recon` / `source-code-hunting` / `component-vuln-intel` / `smart-contract-audit` /
`cloud-attack-methods` / `cloud-k8s-hunting` / `active-directory-attack` / `ai-llm-app-attack` /
`apk-reverse` / `binary-mobile-reversing` / `mini-program` / `wireless-hardware-attack` /
`redteam-ops`(6단계) / `redteam-opsec` / `network-service-enumeration` / `src-hunting`
(48 지식 팩 + 11 프로세스 규칙) / `playwright-cli` / `scopesentry` / `zero-day-research` 등.
`SKILL.md`는 인덱스만. `references/`는 필요 시 로드, 라이브러리 전체를 컨텍스트에 넣지 않습니다.

**5개 내장 플레이북**(규율을 구운 작업 템플릿): Web 풀 플로우 침투 / 내부 도메인 침투 /
APK 리버스 + API 침투 / 정찰 전용 자산 목록화 / WeChat 미니프로그램 침투. 각각 승인 경계·
최소 검증 규율·증거 요건·마무리 조건을 내장.

**13개 MCP 프리셋**(원클릭 설정): FOFA / Quake / Censys / ZoomEye / Playwright /
Chrome DevTools / Burp Suite / Fetch / Sequential Thinking / Memory / Filesystem /
HexStrike(150+ 보안 도구 브리지) / Context7 문서.

**92개 호스트 도구 / 프로토콜 라이브러리**(헬스 체크 + 온디맨드 설치): 네트워크·호스트
(nmap/masscan/naabu/tlsx/openssl/nc/ssh/tcpdump), 서브도메인·DNS(subfinder/dig/dnsx/
amass/gau/waybackurls), 웹·API(httpx/katana/ffuf/feroxbuster/gobuster/nikto/whatweb/
dalfox/arjun/wafw00f/nuclei/sqlmap), 자격증명·익스플로잇(hydra/john/hashcat/impacket/
netexec/certipy/bloodhound-python/kerbrute/responder/evil-winrm/ysoserial/pwntools/searchsploit),
터널·횡이동(chisel/ligolo-ng/socat/proxychains/sshuttle), 포스트익스플로잇 열거
(linpeas/winpeas/pspy/gitleaks/trivy), 모바일(jadx/apktool/aapt/adb/frida/objection/
killwxapkg/wedecode), 미들웨어 프로토콜(MQTT/AMQP/DB 클라이언트/SOAP), 코퍼스
(SecLists / nuclei 템플릿).

---

## 에이전트 자율 범위 승인(scope_auto_approve)과 DeepSeek 네이티브 검색

**scope_auto_approve**(내부판 v0.12.50 이식): 에이전트가 `add_task_scope`로 작업
범위를 넓힐 때 세 가지 정책이 적용됩니다 — **all**(기본: 즉시 approved), **covered**
(승인된 작업/기업 범위 또는 등록된 기업 자산으로 커버될 때만 자동 승인), **off**
(수동 승인, S1 시맨틱). 폭주 방지는 항상 유효: 공개 접미사, 과도하게 넓은 CIDR
(공망 ≥/16), 목표 오타 의심 후보는 항상 거부되며, 공개 인프라 도메인은 절대 채택되지
않고, `remove_task_scope`는 **에이전트가 추가한 행**만 철회할 수 있습니다.
설정 → 보안에서 언제든 전환 가능합니다.

`web_search`의 deepseek 백엔드는 DeepSeek **네이티브 검색 API**
(`POST /v1/tools/search`)를 직접 호출합니다 — 성공 요청 단위 과금(약 1000회 5위안),
**모델 토큰 소모 없음**, 쿼리는 그대로 전달되어 공식 검색 구문이 모두 동작하며,
공식 도메인 https 강제의 독립 자격 증명을 지원합니다.

> 전체 케이퍼빌리티 심화(20장: 엔진, 게이트, 이중 그래프, 증거 체인, 컨텍스트 경제,
> 비용 통제, 범위와 egress, 인텔리전스 운영, 레드팀, 미니프로그램, 모바일 & 바이너리,
> 소스/API 계약, 다중 공격면, egress 인프라, 확장성, 자산 맵, 운영 인계)는
> [중국어 전체판](README.md)에 있습니다.

## 실제로 다른 점

| 차원 | 전형적 유사 제품 | 4zreco |
|---|---|---|
| 완료 판정 | LLM 자가평가로 작업 종료 | 목표 + criteria + `goal_met` 게이트. 미달성은 "미완료" 강제 |
| finding 신뢰성 | 스캐너 출력 직접 등록 | 기계 검증 + L1~L4 등급 + 대항적 자가 점검. critical/high는 L3+ 필수 |
| 중복 제거 | 제목/URL 일치 | 멀티키 dedup(cve/root/endpoint/param) + 통합 타임라인 + 작업 간 |
| 깊은 활용 | 확인으로 종료 | 공격 체인 자동 지속(차원 → 다음 홉), L1→L4 상향 규율 |
| 긴 작업 | 한 번의 타임아웃에 전멸 | 백그라운드 작업 + 작업 단위 공유 스크립트 + 세션 재사용 |
| 트래픽 증거 | 없음 또는 스크린샷 | MITM 요청 단위 보존 + 4류 바인딩 + sha256 버저닝 + 보고서 참조 |
| 사후 검증 | 수동 재실행 | finding 단위 결정론적 회귀: proof 재생 + token/diff/status 어설션 |
| 공격면 | 웹 스캔 | 미니프로그램 / APK / 소스 / JS / LLM / 클라우드 / AD / 미들웨어 / 무선 / 컨트랙트 |
| 컨텍스트 | 전체 이력 / 단순 절단 | Index 3KB / Summary 12KB / Raw 온디맨드. 규율 필드는 압축하지 않음 |
| 범위 | 프롬프트 제약 | 작업 범위 + 쓰기 되돌림 가드 + Program Profile 네이티브 HTTP 하드 제약 |
| 출구 투명성 | 미선언 또는 프록시 주소만 | 프록시 풀 / Clash-mihomo / SSH 피벗 / C2(3형태) + 작업별 출구 영수증 |
| 확장 방식 | 코드 수정 / 프롬프트 추가 | 5개 설정면: 스킬 / MCP / 도구 / 플레이북 / 에이전트 |
| 운영 | SSH로 로그 탐색 | SSE 로그 + 명령 감사 + 진단 패키지 + 원클릭 업데이트 |
| 비용 | 단일 채널 | 멀티 채널 로테이션 + 서킷 브레이커 + 역할 라우팅 + 예산 게이트 + 캐시(실측 93% 적중) |
| 납품 | Markdown | 공문 수준 Word(표지/목차/재검증/트래픽 증거/수정 로드맵) + 취약점별 docx |

이 **조합**(목표 게이트 + 증거 등급 + 결정론적 회귀 + 계층화 컨텍스트 +
범위 하드 제약 + 출구 영수증 + 예산 게이트 + 평가 harness)을 하나의 플랫폼으로 출시하는
오픈소스 자율 침투 플랫폼은 다른 곳에서 본 적이 없습니다.

---

## 적합·부적합

**적합**: 승인된 침투 테스트 / SRC / 버그바운티 / 사내 레드팀. 검수 가능·재현 가능·납품 가능한
보안 평가. 명확한 범위와 시간창이 있는 프로젝트. 에이전트 오케스트레이션·증거 거버넌스·
컨텍스트 경제학을 연구하려는 엔지니어링 팀. K8s·MQ·벡터 DB 없는 단일 머신·소규모 클러스터 배치.

**부적**: 승인받지 않은 모든 온라인 시스템. 멀티테넌트 24×7 SaaS 호스팅(단일 인스턴스 콘솔).
"도메인 입력 → 스캔 보고서"만 원하는 순수 스캐너 용도. 네이티브 Windows 서버 배치
(Docker Desktop / WSL2 사용).

---

## 규율과 안전 경계

- **승인 최우선**: 작업 생성 시 범위 선언. 자산 그래프는 범위 기준 등록, 쓰기 되돌림 가드가
  데이터 계층에서 범위 외 자산 차단.
- **최소 피해 검증**: SQLi 탐지 기본 level 2 / risk 1(읽기 전용). 업로드는 능력 경계 확인만,
  웹셸 설치 안 함. 로그인면 기본 5세트 이하, 대형 사전 무차별 금지.
- **승인 게이트**: 파괴적 명령은 3층 게이트(deny/judge/ask) 통과. 플랫폼 능력 변경은 사람에게.
- **재검증은 수동만**: 플랫폼이 자동으로 재검증을 발화하지 않습니다. 회귀 검사도 바인딩된
  proof 트래픽만 재생, 상태 변경 메서드는 명시적 `allow_write` 필요.
- **자격증명 위생**: LLM 키 / FOFA 키 / 프록시 자격증명은 런타임 설정에만 존재. 리포지터리·
  보고서·스크린샷에 들어가지 않습니다. 내보내기와 로그는 마스킹.
- **경계의 정직함**: Program Profile 하드 제약이 커버하는 것은 네이티브 HTTP만. Bash/MCP의
  출구와 범위는 프롬프트·호스트 정책·조작자 규율에 의존하며, 이를 "하드 제한됨"이라 광고하지 않습니다.

---

## 개발

```bash
./dev.sh        # 백엔드(127.0.0.1:8787) + 트래픽 프록시(127.0.0.1:8788) + next dev(:5173)
go test ./...   # PG 대상 전체 테스트(CI는 -p 1로 크로스패키지 데드락 회피)
cd web && npx tsc --noEmit && NEXT_EXPORT=1 npx next build
```

모크 미리보기: `cd web && NEXT_PUBLIC_MOCK=1 npm run dev`.
Issue·PR 환영: 버그 수정·문서는 바로 제출. 신규 기능은 먼저 Issue로 논의.

---

## 기원

본 프로젝트는 Baidu "Agent+" 공방 챌린지 우승작인
[Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX)의 최종 릴리스(v0.3.15)를 포크하여
시작되었습니다. 원작자 코드는 출발점으로 git 히스토리에 남아 있습니다. 보존: 이중 그래프 구조,
planner/worker 오케스트레이션, MITM 프록시, 승인 게이트 프레임워크, 기본 도구 세트. 재구축:
설계 문서 전반, CI 게이트, 의존성 분리(norma SDK 포크), Docker 소스. 독립 진화: v0.3.16 이후
900+ 커밋·약 5만 줄 추가를 본 리포지터리 메인테이너가 수행 — 취약점 인텔리전스 운영, 목표
게이트, 공격 체인, 실행면, 중복 제거·통합, 증거 체인, 스킬 체계, 컨텍스트 경제, 평가와 회귀에
이르며 코드 수준의 연관은 더 이상 없습니다.

---

## 라이선스와 면책

**AGPL-3.0** — 파생물(네트워크 서비스 포함)은 동일하게 오픈소스화 필요. 전문은
[LICENSE](LICENSE) 참조.

**본 도구는 개인 학습·코드 연구·로컬 기술 검증만을 목적으로 합니다. 온라인 시스템이나 웹사이트
테스트에 사용해서는 안 됩니다.** 허용: 소스 읽기·학습, 격리된 로컬 환경에서의 검증. 금지: 모든
온라인 시스템에 대한 스캔·탐지·익스플로잇(승인 여부 무관), 실제 침투 대항, 운영 환경 사용,
무단 접근, 데이터 절도.

사용자는 소속 관할의 모든 법규를 준수해야 합니다. **본 도구 사용으로 발생한 모든 법적 책임은
사용자에게 귀속됩니다.** "현상 유지"로 제공되며 어떠한 보증도 붙지 않습니다. 다운로드·설치·
사용 시점에 위 조항에 동의한 것으로 간주합니다.

<div align="center">

**4zreco** — 방어선의 균열을 찾아내고, 그 균열을 증명해 보이겠다.

</div>
