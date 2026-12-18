<div align="center">

[🇨🇳 中文](README.md) | [🇬🇧 English](README.en.md) | [🇷🇺 Русский](README.ru.md) | **🇯🇵 日本語** | [🇰🇷 한국어](README.ko.md)

<img src="screenshots/4zreco-logo.png" width="88" alt="4zreco"/>

# 4zreco

**AI 自律ペネトレーションテストプラットフォーム · 一言の目標から納品可能な脆弱性レポートまで**

> 防御線の亀裂を見つけ、その亀裂を証明してみせる。

[![CI](https://github.com/c1ayooo/4zreco/actions/workflows/ci.yml/badge.svg)](https://github.com/c1ayooo/4zreco/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-AGPL--3.0-blue)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Docker-lightgrey)
![Docker](https://img.shields.io/badge/Docker-ghcr.io-2496ED?logo=docker&logoColor=white)

**Go モノリスバックエンド** · **Next.js 組み込みフロントエンド** · **PostgreSQL** · **マルチエージェント自律実行** · **完全なエビデンストレイル**

📦 [ワンコマンドインストール](#クイックスタート) · 🧠 [単一スキル版 ](https://github.com/chu0119/pojun-skill)<!-- rename-compat: 上游技能仓库仍在旧名下 --> — 本プラットフォームの手法を 1 スキルに凝縮、任意の AI エージェントで即利用可

📊 **実環境での実測ベースライン（実際の許可案件、Kali 配備）**：12 タスク · 56,000+ ツール呼び出し · **295 件の確認済み脆弱性**（重大 28 / 高危険 140）· 完全無人

<img src="screenshots/ja/4zreco-dashboard.png" width="860" alt="4zreco — 戦況ステータス"/>

<sub>↑ 戦況コンソール · UI は 中文 / English / Русский / 日本語 / 한국語 対応（合成デモデータ、[スクリーンショット](#スクリーンショット)参照）</sub>

</div>

---

## クイックスタート

> **PostgreSQL** が必要（インストールスクリプト / Compose が自動処理）。探索には UI で
> **LLM** を設定（Anthropic / OpenAI / 互換ゲートウェイ、マルチチャネルローテーション）。
> UI 言語は中国語・英語・ロシア語・日本語・韓国語の 5 言語。初回インストール時に選択し、
> アップデート後も保持、設定画面でいつでも変更できます。

**Linux（Debian / Ubuntu / RHEL / Kali、root、完全自動対話式インストール）：**

```bash
curl -fsSL https://github.com/c1ayooo/4zreco/releases/latest/download/install.sh | sudo bash
```

インストーラーは最初に**インターフェース言語**を尋ねます（中文 / English / Русский /
日本語 / 한국어 — Enter で既定値）。以降の対話はその言語で進み、インストールされた
コンソールもその言語で起動します。続いて配置形態（バイナリ / Docker）、アウトバウンド
プロキシ（空欄 = 直接接続）、ペネトレツールチェーンの導入方式（フル / 最小 / 後回し —
最小と後回しは「ホスト環境」ページからいつでも追加可能）を確認します。

**macOS 13+（Apple Silicon / Intel、ワンコマンド、sudo 不要）：**

```bash
curl -fsSL https://github.com/c1ayooo/4zreco/releases/latest/download/install.sh | bash
```

**Windows / Docker（ツールチェーンはイメージ内、ホストはゼロインストール）：**

```bash
git clone --depth 1 https://github.com/c1ayooo/4zreco.git 4zreco && cd 4zreco
cp .env.example .env    # Windows は copy。最低限 POSTGRES_PASSWORD を変更
# Windows（Docker Desktop、WSL2 バックエンド）：
docker compose -f docker-compose.yml -f docker-compose.windows.yml up -d
# macOS（Docker Desktop / OrbStack）：
docker compose -f docker-compose.yml -f docker-compose.macos.yml up -d
# Linux：
docker compose up -d
# → http://127.0.0.1:8787
```

> **リモートホスト（VPS / クラウド）**：コンソールはデフォルトで `127.0.0.1` のみバインド。
> まずトンネル `ssh -L 8787:127.0.0.1:8787 <user>@<host>` を開いてから
> `http://127.0.0.1:8787` にアクセス。またはインストール時に `--listen=0.0.0.0:8787` を明示
> （警告が出ます。公開時は HTTPS リバースプロキシを推奨）。

**インストール後（3 分で開始）：**

1. `http://127.0.0.1:8787` を開く → 管理者パスワードを初期化（8 文字以上）
2. 「モデル」で LLM チャネルを設定（≥2 チャネル＋ローテーション推奨。DeepSeek なら
   `https://api.deepseek.com` + `deepseek-chat` / `deepseek-reasoner`）
3. 「ホスト環境」で必要なツールを導入（Docker イメージには主要ツールチェーン同梱）
4. 新規タスクを作成し、一行の目標を入力

---


## なぜ 4zreco か

「自律ペネトレ Agent = LLM がスキャナを呼び続ける」と思われがちですが、実際に
許可された案件を走らせた人ほど、難所はスキャンの発射ではなく次の 4 問題だと知っています：

1. **完了を自分で判定できているか？** 多くの Agent は「モデルが完了と言った」ことを完了とし、
   「疑わしい」「可能性あり」だらけの報告書になり、検収できません。
2. **証拠を出せるか？** スキャナの検知・バージョン一致・モデルの推測は finding を生成できますが、
   機械的に再現可能なリクエスト/レスポンス、コマンド出力、影響の証明は出せません。
3. **長時間タスクで規律を保てるか？** コンテキストが長くなると目標を失い、同じ失敗を繰り返し、
   スコープを忘れる。短すぎると攻撃チェーンを継げません。
4. **境界は信頼できるか？** 「許可範囲のみ」と書いても、Bash・MCP・ブラウザ・プロキシが
   それぞれ別ルートで通信し、プラットフォームは実際の出口と実際のリクエストを知りません。

**この 4 つの問題、他社の多くはプロンプトに委ねています。4zreco はすべてコードレベルの
メカニズムにしました** — 目標ゲート、エビデンス grading と回帰、3 層コンテキスト、
書き戻しガードと出口受領書 — 以下で順に展開します。

4zreco の設計目標は「AI にもっとツールを呼ばせること」ではなく、規律あるペネトレーション
エンジニアの働き方を実行可能なメカニズムへ分解すること：**目標は検収可能、発見は証明可能、
攻撃チェーンは継続可能、スコープはコードで強制、長時間タスクは収束可能、コストは算定可能。**

### 「AI + スキャナ」との本質的な違い

| | 一般的な手法 | 4zreco |
|---|---|---|
| タスク完了 | モデル自己評価 / ラウンド予算消滅 | 目標 + 検収基準 + `goal_met` ゲート。未達成は「未完了」と強制記録 |
| 脆弱性確認 | スキャナ出力をそのまま登録 | エビデンス grading + 機械検証 + 対抗的自己チェック。critical/high は再現必須 |
| レポート | finding の羅列を Markdown に | Word 公文レベル：目標達成状況・トラフィック証跡・再テスト記録・修正ロードマップ |
| 長時間タスク | コンテキスト超過で忘却 | Index / Summary / Raw の 3 層コンテキスト + 圧縮 + 価値ウォッチドッグ |
| スコープ制御 | プロンプトに「範囲外禁止」 | タスクスコープ + 書き戻しガード + Program Profile によるネイティブ HTTP ハード制約 |
| 出口 | トラフィックの実出口が不明 | タスク構築時に読み取り専用の出口受領書：ロール・キャプチャ・プロキシプール・UA |
| 品質回帰 | 手動での再実行 | 内蔵 20 評価シナリオ + 決定論的 finding 回帰ライブラリ |
| 攻撃面 | Web スキャン中心 | ミニプログラム / APK / ソース / JS / LLM / クラウド / AD / ミドルウェア / 無線 / コントラクト |
| コスト | 単一チャネルがレート制限まで燃焼 | マルチチャネルローテーション + サーキットブレーカ + ロールルーティング + 予算ゲート + ツールルーティング学習 |

> 4zreco は「ワンクリックで全標的を突破する」ことを目指しません。許可された範囲内で
> **証明できるものは深く、証明できない結論は格下げ、未完了のタスクは正直に未完了と記録します。**

実環境での実測ベースライン（実際の許可案件、Kali 配備）：12 タスク、56,000+ ツール呼び出し、
**295 件の確認済み脆弱性**（重大 28 / 高危険 140）、2,752 アセットノード、完全無人。

### 他が一度には真似できない 6 つの点

1. **WeChat ミニプログラムのフルチェーン**：解凍スクリプトの提供ではなく、wxapkg の安全な解凍 +
    品質ゲート + `miniapp_audit` + A/B 越権テスト + クラウド開発/決済/公開機能 + 証跡/レポート。
2. **モバイル / ソース / JS / コントラクト**：APK リバース、sourcemap 復元、OpenAPI 契約の列挙 —
    すべてネイティブ HTTP とエビデンスチェーンに帰着。
3. **マルチ攻撃面**：AI/LLM、クラウド/K8s、Windows AD、15 プロトコルライブラリ（MQTT/AMQP/Kafka…）、
    無線/ハードウェア、スマートコントラクト — Web スキャンだけではありません。
4. **出口インフラ**：プロキシプール + Clash/mihomo + SSH 踏み台 + C2 の 3 形態 + タスク別出口受領書。
5. **組み立て可能なプラットフォーム**：35 スキル / 13 MCP プリセット / 92 ツール / 16 プレイブック /
    カスタムツール・エージェント — すべて UI 設定、次のエージェント組立で反映。
6. **品質ループ**：目標ゲート + エビデンス grading + 決定論的回帰 + 20 評価シナリオ +
    OTel / コマンド / ログ監査。

---

## 60 秒でわかる全体像

| フェーズ | 4zreco の動作 |
|---|---|
| **入力** | 一行の目標 + 許可範囲（ドメイン/IP/企業）；任意で SRC Program Profile（プラットフォーム、scope、excluded、RPS、時間窓、並行数、dry-run） |
| **専門面** | ミニプログラム（wxapkg）/ APK / ソース / JS / AI-LLM / クラウド-K8s / AD / ミドルウェアプロトコル / 無線 / コントラクト — 各自のスキルとツールチェーンをロードし、Web の型を無理に当てはめない |
| **分解** | goals エージェントが「最終検収可能目標 + criteria」を生成。偵察・スキャン・検証といった過程を最終目標にすることを禁止 |
| **オーケストレーション** | planner が二重グラフの状況を読み、アンカー付き intent を 0〜4 件 frontier へ投入。worker は CAS で 1 件ずつ取得 |
| **実行** | ネイティブ `http_request` / `session_login` / バックグラウンドジョブ / タスク単位スクリプト / Bash / MCP。HTTP(S) は MITM 経由でリクエスト単位に記録 |
| **書き戻し** | fact / asset / finding / hint を両グラフへ書き戻し。証拠は baseline / proof / verification / supporting の 4 類トラフィックに紐付け |
| **チェーン継続** | high/critical 確認後、脆弱性クラスに応じて後継 intent を自動投入：注入→持ち出し→ログイン→横展開。アップロード→設置→能力境界。未認証→越権対照→影響評価 |
| **収束** | 全目標 `met` のみ `done`。それ以外は `timeout`（未完了）で、一覧・詳細・レポートの 3 箇所で一致表示 |
| **納品** | Word / Markdown / 脆弱性ごとの docx。レポートに目標達成状況・証跡・再テスト入口・修正提案を添付 |
| **振り返り** | activity の全チェーン再生。評価 harness による採点。finding 回帰ライブラリで proof トラフィックを手動再生 |

---

## スクリーンショット

> 以下のスクリーンショットはすべて `NEXT_PUBLIC_MOCK=1` の**純合成デモデータ**です：
> ドメインは RFC 予約域（`*.acme.example` / `*.acme-lab.test`）、IP は TEST-NET / プライベート帯。
> 企業・人名・アカウント・パスワード・脆弱性・トラフィックはすべて架空です。UI と情報構造の
> デモンストレーション目的のみに使用しています。

**全体状況**

| 戦況サマリ：未処理の発見・異常タスク・Token 消費・活動ストリームを一画面で | タスク一覧：状態・目標進捗・脆弱性分布・Worker を一覧 |
| :---: | :---: |
| ![戦況サマリ](screenshots/ja/4zreco-dashboard.png) | ![タスク一覧](screenshots/ja/4zreco-tasks.png) |

**タスク実行とヒューマンインループ**

| タスク作戦台：planner の状況判断と worker の実行セッションをリアルタイム表示 | タスク概要：目標達成・出口受領書・Program Profile・ログイン認証情報 |
| :---: | :---: |
| ![タスク詳細](screenshots/ja/4zreco-task-detail.png) | ![タスク概要](screenshots/ja/4zreco-task-overview.png) |

| アセットカバレッジグラフ：検証済み/未検証とカバレッジの隙間を力学的グラフで探索 | タスク横断の発見：深刻度統計・帰属タスク・再テスト/深掘り入口 |
| :---: | :---: |
| ![カバレッジ](screenshots/ja/4zreco-task-coverage.png) | ![発見](screenshots/ja/4zreco-findings.png) |

**発見・証跡・レッドチーム**

| 脆弱性詳細：要約・再現コマンド・証跡 PoC・ステータスカード・Word エクスポート | 全局トラフィック：すべての HTTP(S) 通信をリクエスト単位で保管 |
| :---: | :---: |
| ![脆弱性詳細](screenshots/ja/4zreco-finding-detail.png) | ![トラフィック](screenshots/ja/4zreco-traffic.png) |

| ネイティブ C2：リスナー・インプラント承認・タスクコンソール・出口形態 | 全局アセット：企業 / ルートドメイン / IP / サブドメイン / アプリ / サービス / エンドポイントの統合台帳 |
| :---: | :---: |
| ![C2](screenshots/ja/4zreco-c2.png) | ![アセット](screenshots/ja/4zreco-assets.png) |

**プラットフォーム設定と品質運用**

| 脆弱性インテリジェンス：NVD / KEV / GHSA / PoC の時系列、EPSS スコアと同期水位 | スキルライブラリ：手法スキル・呼び出しランキング・未ヒット警告 |
| :---: | :---: |
| ![脆弱性インテル](screenshots/ja/4zreco-vulnintel.png) | ![スキル](screenshots/ja/4zreco-skills.png) |

| MCP：定番プリセット・Agent 別の可視性・ヘルスチェックとレイテンシ | Agents：内蔵ロール + カスタム、ロールごとにモデル / スキル / MCP / ツールを設定 |
| :---: | :---: |
| ![MCP](screenshots/ja/4zreco-mcp.png) | ![Agents](screenshots/ja/4zreco-agents.png) |

| モデルとルーティング：マルチチャネルローテーション・サーキットブレーカ・フェイルオーバー・クォータ | ホスト環境：92 ツール/プロトコル検査・導入プロキシとミラー・ワンクリック導入 |
| :---: | :---: |
| ![モデル](screenshots/ja/4zreco-llm.png) | ![ホスト環境](screenshots/ja/4zreco-hostenv.png) |

| システム設定：セキュリティ強化・通知保持・表示言語（5 言語）切り替え | ログイン：初回インストール時に言語を選択 — 5 言語をすぐに利用可能 |
| :---: | :---: |
| ![システム設定](screenshots/ja/4zreco-settings.png) | ![ログイン](screenshots/ja/4zreco-login.png) |

| チャット & 協働：タスクへの質問、アドホック分析、複数セッションのコンテキスト参照 | Egress 状態：録画プロキシ / プール / グローバル / 直接の形態とリーク判定 |
| :---: | :---: |
| ![チャット](screenshots/ja/4zreco-chat.png) | ![Egress 状態](screenshots/ja/4zreco-egress.png) |

| FOFA 接続設定：中継エンドポイント、複数キーローテーション、ワンクリック接続テスト | システムログ：エンジン/サービスのイベントストリーム（監査とトラブルシュート） |
| :---: | :---: |
| ![FOFA 設定](screenshots/ja/4zreco-mcp-fofa.png) | ![システムログ](screenshots/ja/4zreco-logs.png) |

| 詳細設定：制約注入 / インテント軟予算 / ピークバレースケジュール / 圧縮 / 実験機能を必要に応じて表示 | モバイル：390px 幅でチャット / タスク / 設定が利用可能 |
| :---: | :---: |
| ![詳細設定](screenshots/ja/4zreco-settings-advanced.png) | ![モバイル](screenshots/ja/4zreco-mobile-chat.png) |

---

## コア機能一覧

| # | 機能 | 一言で |
|---|---|---|
| 1 | マルチエージェント自律実行 | planner が intent を投入、worker が CAS 取得、mainagent が対話を引き継ぐ。グラフ変化がループを駆動 |
| 2 | 目標ゲート | 各目標に検証可能な criteria。未達成なら完了を許可しない |
| 3 | 二重グラフ構造 | 全局アセットグラフ × タスク別探索グラフ、アンカーで縫合、系譜を追跡可能 |
| 4 | エビデンス grading と決定論的回帰 | L1〜L4 証拠、4 類トラフィックバインディング、再生可能な finding 回帰 spec |
| 5 | ネイティブ実行面 | ネイティブ HTTP、セッション再利用、バックグラウンドジョブ、タスク単位スクリプト、PoC 骨格 |
| 6 | コンテキスト経済 | Index ≤3KB / Summary ≤12KB / Raw はオンデマンド。規律フィールドは圧縮しない |
| 7 | コストとモデル統治 | マルチチャネルローテーション、サーキットブレーカ、ロールルーティング、予算ゲート、クォータ可視化、ツールルーティング学習、任意のツール縮小 |
| 8 | スコープと出口 | Program Profile のネイティブ HTTP ハード制約 + タスク別出口受領書 + 信頼できない出力の隔離 |
| 9 | 脆弱性インテリジェンス | NVD/KEV/GHSA/PoC の時系列、高危険 30 分ファストレーン、アセット指紋との逆マッチング |
| 10 | レッドチームとポストエクスプロイト | コールバック受信器、ネイティブ C2（インプラント登録承認）+ Payload Lab、6 フェーズ方法論、92 ツール |
| 11 | 品質エンジニアリング | 20 評価シナリオ、A/B 比較、MCP ヘルス、OpenTelemetry、activity 再生 |
| 12 | 納品 | Word / Markdown / 脆弱性ごとの docx。目標達成状況と証拠チェーンを完全表示 |
| 13 | WeChat ミニプログラム | wxapkg 安全解凍、品質ゲート、API・秘密鍵・クラウド環境の監査、A/B 越権、クラウド開発と公開機能 |
| 14 | マルチ攻撃面 | APK・モバイル、ソース・JS・API コントラクト、AI/LLM アプリ、クラウド/K8s、AD、ミドルウェアプロトコル、無線/ハードウェア、スマートコントラクト |
| 15 | 出口インフラ | プロキシプール、Clash/mihomo 購読、SSH 踏み台、C2 の 3 形態、出口受領書とスコープ硬制約 |
| 16 | スケジューリング耐性 | 電価ピーク帯の自動一時停止・再開、クラッシュ後の自動復旧、タイムアウトタスクのその場再起動（コンテキスト零損失） |

---

## ケイパビリティマップ：1 プラットフォームであり、1 スキャナではない

| 領域 | プラットフォームが実際に持つもの | ループの閉じる先 |
|---|---|---|
| Web / API | ネイティブ HTTP、セッション再利用、A/B 身元、`diff_responses`、`api_contract`、`js_audit` | エンドポイント資産 → 越権・注入 finding → トラフィック証拠 → 回帰 |
| WeChat ミニプログラム | `mini-program` スキル、`miniapp_unpack.sh`、`miniapp_audit`、専用プレイブック | AppID・API・秘密鍵・クラウド → 資産ファクト → 双身元検証 → レポート |
| APK / モバイル | `apk-reverse` スキル、jadx/apktool/aapt/adb/frida/objection、再パックの脚本化 | パッケージハッシュ証跡 → API・署名・秘密鍵 → バックエンド API ペネトレ |
| ソース / フロント | `source-code-hunting` スキル、`js_audit` の sourcemap 復元、semgrep/gitleaks | ソース行 → 到達性検証 → 実リクエスト証跡 |
| AI / LLM アプリ | `ai-llm-app-attack` スキル、プロンプト注入/RAG/ツール濫用の手法 | 対話・ツール呼び出し・OOB 証跡 → finding |
| クラウド / K8s | `cloud-attack-methods` スキル、メタデータ/STS/IAM/オブジェクトストレージ/K8s/CI-CD の経路 | 認証情報ファクト → 読み取り専用の影響検証 → 証跡 |
| Windows AD | `active-directory-attack` スキル、impacket/netexec/certipy/BloodHound/kerbrute | ドメイン内経路 → 最小権限の証明 → 攻撃チェーンレポート |
| ミドルウェアプロトコル | MQTT/AMQP/Kafka/MongoDB/MySQL/PostgreSQL/Redis/SOAP/GitLab/Splunk/ネットワーク機器クライアント | プロトコルレベルの列挙 → 設定・データ面の証跡 |
| 無線 / ハードウェア / コントラクト | `wireless-hardware-attack`、`smart-contract-audit`、ファームウェア/ハードウェア手法 | 専門 finding と証跡添付 |
| アセットマッピング | アセットグラフ、企業 scope、FOFA MCP、ScopeSentry 同期、カバレッジマトリクス | アセットの真値 → 計画 → カバレッジギャップ → レポート |
| 出口インフラ | プロキシプール、Clash/mihomo 購読、SSH 踏み台、C2（3 形態）、出口受領書 | 実出口の宣言 → 記録・証跡 → 納品 |
| 拡張性 | 35 スキル、13 MCP プリセット、92 ツール、16 プレイブック、カスタム command/script/http/shell ツール | タスク別に組立て → 次の実行から反映 |
| 品質と運用 | 目標ゲート、エビデンス grading、決定論的回帰、評価 harness、OTel、コマンド/ログ監査 | 検収可能・再テスト可能・障害解析可能 |

> 多くの類似プロジェクトはこの表の 1〜2 行しか満たし、「ツール出力」で止まります。
> 4zreco はすべての行をアセットグラフ・エビデンスチェーン・finding・レポートに接続します。

---

## アーキテクチャ

**Go モノリスバックエンド**（`cmd/4zreco`）：HTTP サーバー + エンジンスケジューラ + MITM プロキシ + ツール実行。
**Next.js フロントエンド**（`web/`）：静的エクスポートを `go:embed` で埋め込み、同一バイナリで配信。
**PostgreSQL**：唯一の永続ストア。二重グラフ（アセット × 探索）をアンカーで縫合。

| 次元 | 一般的な手法 | 4zreco の選択 |
|---|---|---|
| ランタイム | Python スクリプト + フレームワーク + Node フロント + Redis/Celery | **Go モノリス** + 静的エクスポートを `go:embed` で内蔵。バイナリ 1 個 |
| 状態 | プロセスメモリ / 対話履歴 | **PostgreSQL を唯一の真実源に**：タスク・グラフ・intent・finding・証跡・activity をすべて DB へ |
| 依存 | Redis / メッセージキュー / ベクター DB / K8s | **PostgreSQL のみ**。MQ・ベクター DB・K8s は起動に不要 |
| オーケストレーション | 巨大プロンプト 1 本 / 固定パイプライン | **イベント駆動グラフループ**：グラフ変化をデバウンスして planner を起床、frontier は CAS 取得、worker は 1 intent ずつ |
| 境界 | プロンプトに「越境禁止」 | **コードレベルのガード**：書き戻しガード、Program Profile、ネイティブ HTTP の出口検査、承認ゲート |
| 証跡 | 散在するログ/スクショ | **独立した証跡面**：MITM トラフィック、4 類バインディング、sha256 スナップショット、アーティファクト、回帰 spec |
| 拡張 | コード改修 | 5 つの拡張面：スキル / MCP / ツール / プレイブック / エージェント。UI 設定、次回組立で反映 |
| 運用 | SSH でログ巡り | SSE リアルタイムログ、コマンド監査、診断パッケージ、ワンクリック更新、冪等スキーマ移行 |
| 出口 | グローバルプロキシ 1 個 | プロキシプール / Clash-mihomo / SSH 踏み台 / C2（3 形態）/ タスク別出口受領書 |
| コスト | 単一モデルが制限まで燃焼 | マルチチャネルプール、サーキットブレーカ、ロールルーティング、予算ゲート、層化コンテキスト、ツールルーティング学習 |

一言で：**不確実性はモデルに、確実性はプラットフォームに。** モデルは推測と試行錯誤が
できますが、タスク状態・スコープ・証跡・完了判定・出口は推測に任せません。

---

## インストール詳細

> [クイックスタート](#クイックスタート)で大半は足ります。ここでは OS 選定、4 つの導入方法、
> 公開デプロイと更新の完全リファレンスを示します。

| OS | 判定 |
|---|---|
| **Debian 12 (bookworm)** | ✅ **第一推奨**：安定、systemd、PostgreSQL がリポジトリ内、LibreOffice/poppler/uv 完備 |
| **Ubuntu 22.04 / 24.04 LTS** | ✅ **第一推奨**：Debian 同系、LTS |
| **Windows 10/11（Docker Desktop）** | ✅ 対応：WSL2 バックエンドで Linux コンテナ、ツールチェーンはイメージ内 |
| **macOS 13+（Apple Silicon / Intel）** | ✅ 対応：ワンコマンド導入（brew + launchd、sudo 不要）。欠けたツールはホスト環境ページに正直表示 |
| Kali | ⚠️ 利用可（ツールフルセット同梱）だが rolling 更新のリスクがあり本番非推奨 |
| RHEL / Rocky / CentOS Stream | ⚠️ 対応（dnf）。ffuf/sqlmap 等の整備は少なく必要時に手動導入 |
| ネイティブ Windows（exe） | ❌ 非対応：特権ヘルパー・ツールチェーン・デーモンは Linux 前提。Docker Desktop か WSL2 を使用 |

**ハードウェア**：最低 2 コア 4G / 20G ディスク。**推奨 4 コア 8G / 60G**
（SecLists 約 2.5G、nuclei テンプレート、Playwright chromium、LibreOffice を含む）。

**方法 1 — ワンコマンド（Linux、推奨）：**

```bash
curl -fsSL https://github.com/c1ayooo/4zreco/releases/latest/download/install.sh | sudo bash
```

対話式（Enter でデフォルト）：配備形態（バイナリ or Docker）→ 任意の出口プロキシ →
依存自動導入（PostgreSQL / LibreOffice / poppler / ImageMagick / フォント）→ 実行ユーザーと
ディレクトリ → DB 初期化 → systemd サービス → 初回起動 → アドレスと初期管理者パスワードを表示。

非対話：

```bash
curl -fsSL .../install.sh | sudo bash -s -- -y
curl -fsSL .../install.sh | sudo bash -s -- --install-proxy=http://10.0.0.14:7897 --with-tools
curl -fsSL .../install.sh | sudo bash -s -- --mode=docker
```

冪等：再実行 = 同地更新。config.json / jwt.key / データ / DB は不変。
アンインストール：`systemctl disable --now 4zreco 4zreco-hostd && rm -rf /opt/4zreco`。

**方法 2 — Docker Compose（公開済みイメージ）：**

```bash
git clone --depth 1 https://github.com/c1ayooo/4zreco.git 4zreco && cd 4zreco
cp .env.example .env      # 最低限 POSTGRES_PASSWORD を。ZRECO_TAG でバージョン固定も可
docker compose up -d      # → http://127.0.0.1:8787
```

イメージ `ghcr.io/c1ayooo/4zreco`、amd64/arm64、`ZRECO_TAG` 既定は `latest`。ペネトレ
ツールチェーンはイメージ同梱（バイナリの `--with-tools` と同じセット）。データは `./data`、
DB は `pgdata` ボリューム。更新：`docker compose pull && docker compose up -d`。
Windows は `-f docker-compose.windows.yml` の override を使用（named volume、
コールバックポート 4444-4450 を事前マップ、C2 出口は `manual` + Windows の LAN IP）。

**方法 3 — ビルド済みパッケージ（Linux / macOS、amd64・arm64）：**
[Releases](https://github.com/c1ayooo/4zreco/releases) から
`4zreco-<version>-<os>-<arch>.zip`（+SHA256SUMS）をダウンロード：

```bash
cp config.example.json config.json   # DB 接続を記入
./start.sh                           # → http://127.0.0.1:8787（ループバックのみ）
```

生バイナリではなく `start.sh` から起動してください — ワンクリック更新はこれに依存します。

**方法 4 — ソースからビルド：**

```bash
cd web && npm ci && npm run build:static && cd ..
cp -r web/out server/webui/dist
CGO_ENABLED=0 go build -tags embedui -o 4zreco ./cmd/4zreco
CGO_ENABLED=0 go build -o 4zreco-hostd ./cmd/4zreco-hostd   # 任意（Linux）
./start.sh
```

**公開デプロイ**：内蔵のセキュリティ基準（ブルートフォース対策、指紋を残さない health、
パスワード変更でセッション失効、認証面に製品名を表示しない）。必須：HTTPS リバース
プロキシ + `X-Forwarded-For` の上書き。コンソールはデフォルトでループバックのみバインド —
公開するのは HTTPS プロキシのみに。

**更新**：設定 → バージョンの「ワンクリック更新」：ダウンロード → SHA256 検証 → スモーク
テスト → アトミック入れ替え → 失敗時は自動ロールバック。データは不変、スキーマ移行は冪等。
更新専用プロキシ（`ZRECO_UPDATE_PROXY` または設定）はバージョンチェックとパッケージ
ダウンロードのみに作用し、タスクのトラフィックには決して影響しません。
改名前のバージョン（≤ v0.4.140）から更新する場合、旧アップデータは旧パッケージ名を
探すためワンクリック更新は使えません。インストールコマンドを一度再実行してください。
ディレクトリ・サービス・データは自動移行されます。

---

## 設定クイックリファレンス

**データベース**（`config.json` または `ZRECO_PG_DSN`）：

```json
{ "database": { "host": "127.0.0.1", "port": 5432, "user": "zreco",
                "password": "…", "dbname": "zreco", "sslmode": "disable" } }
```

**LLM**：`ANTHROPIC_API_KEY` / `OPENAI_API_KEY` の環境変数もフォールバックとして動作。
マルチチャネル + ローテーションは UI で設定。既定バインドは `127.0.0.1:8787`（ループバックのみ）。
LAN・公開で直結する場合は `./start.sh -addr 0.0.0.0:8787` — リバースプロキシを推奨。

**予算**（設定 → 実行と並行）：`task_budget_tokens` / `task_budget_usd` /
`task_budget_minutes`（0 = 無制限）；`task_budget_warn_pct`（既定 80%）；`intent_budget_tokens`
（既定 3,000,000／worker の intent 単位）；枯渇時は最終 planner ラウンドを走らせずに収束。

**トラフィック保持（任意）**：`traffic_retention_days`（0 = オフ）で N 日超の未参照トラフィックを
清掃。dry-run プレビュー対応。保護セットは証跡スナップショット・回帰・finding タイムライン・
探索グラフから読み取り、fail-closed。

**ツール可視性（任意）**：`ZRECO_TOOL_VISIBILITY_LIMIT`（既定 0 = オフ）で注入するツール
スキーマ数を制限。残りは BM25 + deferred tools でオンデマンドロード。

**リバースプロキシ（HTTPS）**：フロントと API/SSE は同オリジン — プロキシのバッファリングを
無効化（SSE 向けに `proxy_buffering off; proxy_read_timeout 3600s;`）し、
`X-Forwarded-For` を渡す（レート制限が依存）。

---

## 内蔵アセット：スキル / MCP / ツール

**スキル** — 35 個の内蔵手法パック（agentskills.io 仕様、intent に応じて自動ルーティング）：
`vuln-hunting` / `attack-surface-recon` / `web-attack-methods` / `api-security-testing` /
`api-recon` / `source-code-hunting` / `component-vuln-intel` / `smart-contract-audit` /
`cloud-attack-methods` / `cloud-k8s-hunting` / `active-directory-attack` / `ai-llm-app-attack` /
`apk-reverse` / `binary-mobile-reversing` / `mini-program` / `wireless-hardware-attack` /
`redteam-ops`（6 フェーズ）/ `redteam-opsec` / `network-service-enumeration` / `src-hunting`
（48 知識パック + 11 プロセスルール）/ `playwright-cli` / `scopesentry` / `zero-day-research` など。
`SKILL.md` はインデックスのみ。`references/` は必要時に読み込み、ライブラリ全体を
コンテキストに放り込みません。

**5 個の内蔵プレイブック**（規律を焼き込んだタスクテンプレート）：Web フルフローペネトレ /
内部ドメインペネトレ / APK リバース + API ペネトレ / 偵察のみの資産棚卸 / WeChat ミニプログラム
ペネトレ。それぞれに認証境界・最小検証規律・証跡要件・収束条件を組み込み。

**13 個の MCP プリセット**（ワンクリック設定）：FOFA / Quake / Censys / ZoomEye / Playwright /
Chrome DevTools / Burp Suite / Fetch / Sequential Thinking / Memory / Filesystem /
HexStrike（150+ セキュリティツールを橋接続）/ Context7 ドキュメント。

**92 項のホストツール / プロトコルライブラリ**（ヘルスチェック + 必要時導入）：ネットワーク・ホスト
（nmap/masscan/naabu/tlsx/openssl/nc/ssh/tcpdump）、サブドメイン・DNS（subfinder/dig/dnsx/
amass/gau/waybackurls）、Web・API（httpx/katana/ffuf/feroxbuster/gobuster/nikto/whatweb/
dalfox/arjun/wafw00f/nuclei/sqlmap）、認証情報・エクスプロイト（hydra/john/hashcat/impacket/
netexec/certipy/bloodhound-python/kerbrute/responder/evil-winrm/ysoserial/pwntools/searchsploit）、
トンネル・横展開（chisel/ligolo-ng/socat/proxychains/sshuttle）、ポストエクスプロイト列挙
（linpeas/winpeas/pspy/gitleaks/trivy）、モバイル（jadx/apktool/aapt/adb/frida/objection/
killwxapkg/wedecode）、ミドルウェアプロトコル（MQTT/AMQP/DB クライアント/SOAP）、コーパス
（SecLists / nuclei テンプレート）。

---

## Agent 自主のスコープ承認（scope_auto_approve）と DeepSeek ネイティブ検索

**scope_auto_approve**（内部版 v0.12.50 から移植）：Agent が `add_task_scope` で
タスク範囲を広げる際、3 段階のポリシーが適用されます — **all**（既定：即 approved）、
**covered**（承認済みタスク/企業範囲または登録済み企業資産で覆盖される場合のみ
自動承認）、**off**（手動承認、S1 セマンティクス）。暴走防止は常に有効：公共
サフィックス、過広 CIDR（公網 ≥/16）、ゴールのタイプミス疑いは常に拒否、公共
インフラストラクチャドメインは決して採用しない、`remove_task_scope` は
**Agent 自身が追加した行**のみ撤回可能。設定 → セキュリティでいつでも切替可能。

`web_search` の deepseek バックエンドは DeepSeek の**ネイティブ検索 API**
（`POST /v1/tools/search`）を直接呼びます — 成功リクエスト単位の課金
（約 1000 回 5 元）、**モデルトークン消費ゼロ**、クエリはそのまま渡され公式検索
構文が全て使用可能、公式ドメインは https 強制の独立資格情報に対応。

> 完全なケイパビリティ詳細（20 章：エンジン、ゲート、双グラフ、エビデンス
> チェーン、コンテキスト経済、コスト統制、範囲と egress、インテリ運用、レッド
> チーム、mini プログラム、モバイル & バイナリ、ソース/API 契約、多攻撃面、
> egress インフラ、拡張性、資産マップ、運用引き継ぎ）は
> [中国語完全版](README.md) を参照。

## 本当に違うところ

| 次元 | 典型的な類似製品 | 4zreco |
|---|---|---|
| 完了判定 | LLM の自己評価でタスクを閉じる | 目標 + criteria + `goal_met` ゲート。未達成は「未完了」強制 |
| finding の信頼性 | スキャナ出力を直接登録 | 機械検証 + L1〜L4 grading + 対抗的自己チェック。critical/high は L3+ 必須 |
| 重複排除 | タイトル/URL 一致 | マルチキー dedup（cve/root/endpoint/param）+ 統合タイムライン + タスク横断 |
| 深掘り | 確認で終了 | 攻撃チェーン自動継続（次元 → 次のホップ）、L1→L4 昇格規律 |
| 長時間タスク | 一度のタイムアウトで全滅 | バックグラウンドジョブ + タスク単位共有スクリプト + セッション再利用 |
| トラフィック証跡 | 無し or スクショ | MITM のリクエスト単位保管 + 4 類バインディング + sha256 バージョン管理 + レポート参照 |
| 事後検証 | 手動での再実行 | finding 単位の決定論的回帰：proof 再生 + token/diff/status アサーション |
| 攻撃面 | Web スキャン | ミニプログラム / APK / ソース / JS / LLM / クラウド / AD / ミドルウェア / 無線 / コントラクト |
| コンテキスト | 全履歴 / 単純切断 | Index 3KB / Summary 12KB / Raw オンデマンド。規律フィールドは圧縮しない |
| スコープ | プロンプト制約 | タスクスコープ + 書き戻しガード + Program Profile のネイティブ HTTP ハード制約 |
| 出口の透明性 | 未宣言 or プロキシ住所のみ | プロキシプール / Clash-mihomo / SSH 踏み台 / C2（3 形態）+ タスク別出口受領書 |
| 拡張方式 | コード改修 / プロンプト追記 | 5 つの設定面：スキル / MCP / ツール / プレイブック / エージェント |
| 運用 | SSH でログ巡り | SSE ログ + コマンド監査 + 診断パッケージ + ワンクリック更新 |
| コスト | 単一チャネル | マルチチャネルローテーション + サーキットブレーカ + ロールルーティング + 予算ゲート + キャッシュ（実測 93% ヒット） |
| 納品 | Markdown | 公文レベル Word（表紙/目次/再テスト/トラフィック証跡/修正ロードマップ）+ 脆弱性別 docx |

この**組合せ**（目標ゲート + エビデンス grading + 決定論的回帰 + 層化
コンテキスト + スコープ硬制約 + 出口受領書 + 予算ゲート + 評価 harness）を同一プラットフォームで
出荷しているオープンソースの自律ペネトレ基盤は、他に見当たりません。

---

## 適材・不適材

**適する**：許可されたペネトレ / SRC / バグバウンティ / 社内レッドチーム。検収可能・再現可能・
納品可能なセキュリティ評価。明確なスコープと時間窓のある案件。エージェントオーケストレーション、
証跡ガバナンス、コンテキスト経済学を研究したいエンジニアリングチーム。K8s・MQ・ベクター DB なしの
単機・小クラスタ配備。

**不適**：許可のないあらゆるオンラインシステム。マルチテナント 24×7 SaaS ホスティング
（本プラットフォームはシングルインスタンスコンソール）。「ドメインを入力 → スキャンレポート」
だけの純スキャナ用途。ネイティブ Windows サーバー（Docker Desktop / WSL2 を使用）。

---

## 規律と安全性の境界

- **認証優先**：タスク作成時にスコープを宣言。アセットグラフはスコープ基準で登録し、
  書き戻しガードがデータ層で越境アセットを遮断。
- **最小被害の検証**：SQLi 探査は既定 level 2 / risk 1（読み取りのみ）。アップロードは能力境界の
  確認のみで webshell を設置しない。ログイン面は既定 5 組まで、大型辞書による本番システムへの
  総当たりは禁止。
- **承認ゲート**：破壊的コマンドは 3 層ゲート（deny/judge/ask）を通過。プラットフォーム能力の
  変更は人間へ。
- **再テストは手動のみ**：プラットフォームが自動で再テストを発火することはありません。回帰検査も
  紐付け済み proof トラフィックのみを再生し、状態変更メソッドは明示的な `allow_write` が必要。
- **認証情報衛生**：LLM キー / FOFA キー / プロキシ認証情報はランタイム設定のみに存在。リポジトリ・
  レポート・スクリーンショットには入りません。エクスポートとログはマスキング済み。
- **境界への誠実さ**：Program Profile のハード制約が Coverage するのはネイティブ HTTP のみ。
  Bash/MCP の出口とスコープはプロンプト・ホストポリシー・操作者の規律に依存し、
  「ハード制限された」とは謳いません。

---

## 開発

```bash
./dev.sh        # バックエンド(127.0.0.1:8787) + トラフィックプロキシ(127.0.0.1:8788) + next dev(:5173)
go test ./...   # PG に対するフルテスト（CI は -p 1 でクロスパッケージデッドロックを回避）
cd web && npx tsc --noEmit && NEXT_EXPORT=1 npx next build
```

モックプレビュー：`cd web && NEXT_PUBLIC_MOCK=1 npm run dev`。
Issue・PR を歓迎：バグ修正・ドキュメントは直接どうぞ。新機能はまず Issue で議論を。

---

## 起源

本プロジェクトは、Baidu「Agent+」攻防チャレンジの優勝作である
[Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX) の最終リリース（v0.3.15）をフォークして
始まりました。元作者のコードは起点として git 履歴に残っています。保持：二重グラフ構造、
planner/worker オーケストレーション、MITM プロキシ、承認ゲートの枠組み、基本ツールセット。
再構築：設計ドキュメント全般、CI ゲート、依存の分離（norma SDK フォーク）、Docker ソース。
独立進化：v0.3.16 以降 900+ コミット・約 5 万行の追加を本リポジトリのメンテナが実施 —
脆弱性インテリジェンス運用、目標ゲート、攻撃チェーン、実行面、重複排除・統合、証拠チェーン、
スキル体系、コンテキスト経済、評価と回帰に及び、コードレベルの関係はもうありません。

---

## ライセンスと免責

**AGPL-3.0** — 派生物（ネットワークサービスを含む）は同様にオープンソース化が必要です。
全文は [LICENSE](LICENSE) を参照。

**本ツールは個人の学習・コードリサーチ・ローカルでの技術検証のみを目的とします。
オンラインシステムや Web サイトへのテストには使用しないでください。** 許可：ソースの読解・学習、
隔離されたローカル環境での検証。禁止：あらゆるオンラインシステムへのスキャン・探査・エクスプロイト
（許可の有無を問わず）、実際のペネトレーション、本番使用、不正アクセス、データ窃取。

利用者は所属管轄のすべての法令を遵守する必要があります。**本ツールの使用から生じるすべての
法的責任は利用者に帰属します。** 「現状有姿」で提供され、いかなる保証も付きません。
ダウンロード・インストール・使用の時点で上記条項に同意したものとみなします。

<div align="center">

**4zreco** — 防御線の亀裂を見つけ、その亀裂を証明してみせる。

</div>
