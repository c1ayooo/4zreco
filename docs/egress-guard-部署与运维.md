# egress-guard 部署与运维（出站流量白名单）

> 组件定位：**防敏感信息外传的最后一道硬闸（B4 审批兜底）**。流量只准去「要评估的
> 目标 + 常用工具站」，其余目的地全部掐断——即使有风险脚本混进系统，只要目的不在
> 白名单，数据就拿不走。
>
> 源码：`egress-guard/`（移植自 BaaRai-ARTEX egress-guard，dnsmasq + ipset 域名白名单，
> 完整实现见 `egress-guard/entrypoint.sh`，204 行核心 + 本移植版新增 SIGUSR1 热重载）。

## 1. 生效范围：仅 Linux + Docker

egress-guard 依赖两个 Linux 宿主能力，**Windows/macOS 的 Docker Desktop 均不支持**：

1. `network_mode: host` —— 容器直接用宿主机网络命名空间，dnsmasq 才能监听 docker
   桥接网关地址、iptables 才能管理宿主机 `DOCKER-USER` 链；
2. `cap_add: NET_ADMIN/NET_RAW` —— 修改宿主机 iptables/ipset。

因此在 Windows/macOS 上，**本组件不可用且不会自动降级**：`docker-compose.egress-guard.yml`
不提供 windows/macos 变体，与 `docker-compose.windows.yml` / `docker-compose.macos.yml`
**不要叠加**。需要在非 Linux 环境获得同等的防外传能力时，用带审计的远端出口代理代替
（见 §4 配合关系）。若强行叠加，egress-guard 容器会因拿不到 NET_ADMIN 效果而启动失败
或静默不拦（fail-closed 只保证 Linux 宿主上的行为）。

## 2. 架构

```
                    ┌───────────────────────── 宿主机（Linux）─────────────────────────┐
 guard 专用网络     │                                                                    │
 172.31.250.0/24    │   ┌──────────┐      ┌───────────┐      ┌──────────────────────┐  │
                    │   │ postgres │◄────►│   4zreco   │      │  egress-guard (host) │  │
                    │   └──────────┘ 内网 └────┬──────┘      │  dnsmasq 监听网关 .1  │  │
                    │  （同一子网，guard 不过滤） │ DNS 指向 172.31.250.1 ────────────►│  │
                    │                          │ 出站流量走桥接 → DOCKER-USER 链 ────►│  │
                    └──────────────────────────┼──────────────────────────────────────┘
                                               │ 命中 artex_allow/artex_scope → 放行
                                               │ 其余 → monitor 记日志 / enforce REJECT
```

- 专用桥接网络 `pojun-guard` 固定子网 `172.31.250.0/24`、网关 `172.31.250.1`（子网必须 <!-- rename-compat: 网络名沿用改名前，绑定既有部署的子网与防火墙规则 -->
  预先可知，才能给 iptables/DNAT/dnsmasq 写死规则）；
- `4zreco` 的 DNS 指向 `172.31.250.1`（= egress-guard 的 dnsmasq）；发往其它 DNS 服务器
  的查询（dnsx、`dig @8.8.8.8`）被 iptables DNAT 重定向回来，硬编码 DNS 的工具也逃不掉；
- 命中白名单后缀的域名，解析出的 IP 进 `artex_allow` ipset（最后查询起 6h 过期）；
  `lists/scope-cidrs.txt` 的 CIDR 进 `artex_scope`；
- 宿主机 `DOCKER-USER` 链对 `pojun-guard` 子网的**新**出站连接做裁决：目的 IP 在 <!-- rename-compat: 网络名沿用改名前，绑定既有部署的子网与防火墙规则 -->
  ipset 里放行，否则 monitor 记内核日志（前缀 `ARTEX-EGRESS-*`）/ enforce REJECT；
- 子网内互访（4zreco→postgres）不受影响（规则只匹配离开子网的流量）。

## 3. 启用与自检（起容器后跑 selftest 验证白名单生效）

```bash
# 1) 起容器（首次构建 guard 镜像；Linux 宿主、docker compose v2+）
cp .env.example .env          # 至少改 POSTGRES_PASSWORD
docker compose -f docker-compose.yml -f docker-compose.egress-guard.yml up -d --build

# 2) 等 egress-guard 健康（healthcheck 检查 dnsmasq pidfile）
docker compose -f docker-compose.yml -f docker-compose.egress-guard.yml ps
#    期望 egress-guard 状态 healthy

# 3) 自检一：容器内 selftest（不碰宿主机防火墙，验证镜像与核心逻辑）
docker build -t 4zreco-egress-guard:local ./egress-guard
docker run --rm --cap-add NET_ADMIN --cap-add NET_RAW \
  -e SELFTEST_SUBNET=172.31.250.0/24 -e SELFTEST_GATEWAY=172.31.250.1 \
  -v "$PWD/egress-guard/selftest.sh:/selftest.sh:ro" \
  --entrypoint bash 4zreco-egress-guard:local /selftest.sh
#    期望：10 项 PASS、fail=0（stale IP 被刷掉 / 规则落链 / enforce REJECT / DNS DNAT /
#          fail-closed DROP 保留 / 退出码非零等）

# 4) 自检二：实机验证规则已落到宿主机
sudo iptables -S DOCKER-USER | grep -E 'ARTEX-EGRESS|bootstrap-deny'   # 有跳转、无 bootstrap
sudo iptables -t nat -S PREROUTING | grep ARTEX-DNS                      # DNS 重定向存在
sudo ipset list artex_scope                                             # 任务范围 CIDR 已灌入

# 5) 自检三：从 4zreco 容器验证 DNS 走 guard、白名单外域名解析但不通
docker compose -f docker-compose.yml -f docker-compose.egress-guard.yml exec 4zreco \
  sh -c 'nslookup github.com 172.31.250.1 && nslookup example.com 172.31.250.1'
#    两个域名都应能解析（dnsmasq 代理上游解析）；enforce 模式下
#    curl -m 5 https://example.com 应被 REJECT，curl https://github.com 应通。
```

> 说明：`start.sh` 是 4zreco 二进制的容器内守护脚本，不持有 docker 上下文，无法挂接
> guard 自检；自检按上述步骤在宿主执行（不改动 start.sh 默认行为）。

## 4. 与出口代理的配合关系

**egress-guard 管「能去哪」，出口代理管「从哪出」**，两者正交、叠加使用：

| 维度 | egress-guard | 出口代理（代理池/mihomo/SSH 跳板/录制 MITM） |
|---|---|---|
| 回答的问题 | 目的 IP 是否在白名单内 | 用哪个出口身份、走哪条路径出去 |
| 执行位置 | 宿主机 DOCKER-USER 链（容器外） | 容器内（录制 MITM / mihomo 本地节点）或容器外（远端代理） |
| 保护性质 | 默认拒绝（enforce 时） | 默认选择出口（严格出口开启时失败即断） |

- **代理在容器内**（录制 MITM、mihomo 本地节点、`127.0.0.1` 上游）：代理解析目标域名
  → 经容器 DNS → dnsmasq → IP 进 ipset → 代理连接该 IP 时被 guard 放行。**guard 对最终
  目的地完整生效**，这是最严的组合。
- **代理在容器外**（远端 HTTP/SOCKS 上游）：guard 只看得见「到代理 IP」的连接——把代理
  的域名/IP 加进 `base-domains.txt` 后连接可建立，但**目标域名在代理本地解析，guard
  无法裁决**。此时防外传依赖远端代理自身的白名单/审计；guard 退化为「只放行已知代理
  出口」，并防止旁路直连（enforce + `EGRESS_FILTER_GATEWAY=1` 还能封掉子网→网关的
  非 DNS 旁路，见 `egress-guard/README.md` 已知缺口）。
- **OAST 注意**：`base-domains.txt` 里的 interactsh 域名（oast.*）与 GitHub gist 都是
  任意数据接收器，本身也是外传通道——不用 OAST 就把这些行删掉；gist 只在确实需要
  下 gist 时保留。

## 5. 白名单更新流程

两个清单文件：`egress-guard/lists/base-domains.txt`（人工维护的常用工具站）与
`scope-domains.txt` / `scope-cidrs.txt`（自动生成的任务范围）。

- **任务范围（自动）**：`scripts/egress_guard_sync.sh` 从 PostgreSQL 读取 `task_scope`
  表（kind=root_domain/subdomain→域名；ip/cidr→CIDR；company→该公司资产折算），只取
  未删除/未归档且状态 ∈ created/running/paused/timeout 的任务，写入清单后向 guard 发
  **SIGUSR1 热重载**（无变化则不动，幂等）。新任务/新范围要即时生效就跑一次：

  ```bash
  ./scripts/egress_guard_sync.sh
  ```

  自动联动（推荐）：crontab 每 5 分钟跑一次，新任务范围在下个周期自动加白：

  ```cron
  # crontab -e（root 或 adm 组用户，在仓库根目录）
  */5 * * * * cd /opt/4zreco && ./scripts/egress_guard_sync.sh >> /var/log/egress-sync.log 2>&1
  ```

  读的是哪张表：`task_scope`（字段 `kind/domain/net/company_id`）+ `tasks`（过滤
  `deleted_at/archived_at/status`）+ `assets`（company 范围折算用 `root_domain/domain/ip`）。
- **常用工具站（人工）**：改 `egress-guard/lists/base-domains.txt`（逐条注释用途），
  然后 `./scripts/egress_guard_sync.sh` 或 `docker compose ... restart egress-guard`。
- **校准**：`sudo egress-guard/report.sh`（或 `"48 hours ago"`）——看被拦记录与白名单外
  被解析的域名，决定 base-domains 增删。
- **切换 enforce**：`EGRESS_MODE=monitor` 校准期过后，在 `docker-compose.egress-guard.yml`
  里改为 `enforce` 并 `up -d egress-guard`。enforce 启动 fail-closed：先装「子网出站全拒」
  再建白名单，中途失败保留全拒并以非零码退出。

## 6. 故障排查

| 症状 | 排查顺序 |
|---|---|
| 4zreco 容器 DNS 全不通 | 1) `docker compose ... ps` 看 egress-guard 是否 healthy；2) `docker logs 4zreco-egress-guard` 看 dnsmasq 是否监听、`dnsmasq --test` 是否通过；3) 宿主机 `ss -lunp | grep :53` 确认 53/udp 在 172.31.250.1 上监听；4) UPSTREAM_DNS 不通——内网环境在 .env 设 `UPSTREAM_DNS=<内网DNS>` 重启。 |
| 4zreco 出站全断（enforce） | guard 启动失败会保留 bootstrap-deny（fail-closed 预期行为）：`sudo iptables -S DOCKER-USER | grep bootstrap-deny`；看 `docker logs 4zreco-egress-guard` 的 FATAL 行，修复后 guard 自动重启并撤 deny。 |
| 目标域名解析正常但连不上 | 1) 目标 IP 是否已进 `sudo ipset list artex_allow`；2) 直连 IP 目标要在 `scope-cidrs.txt`（走 `add_task_scope` 加范围再同步）；3) `sudo egress-guard/report.sh` 看内核日志 `ARTEX-EGRESS-*` 被拦记录。 |
| 任务范围没进白名单 | 1) `./scripts/egress_guard_sync.sh` 看输出（读库/写清单/热重载三步各自有日志）；2) psql 报错时确认 postgres 容器在跑、`ZRECO_DB_NAME` 正确；3) 任务状态必须是 created/running/paused/timeout 且未删除/归档；4) 检查 `egress-guard/lists/scope-*.txt` 是否刚被写入、guard 是否收到 USR1（`docker logs` 出现 `SIGUSR1 received: reloading allowlist`）。 |
| 热重载失败 | 同步脚本会回退 `docker compose restart egress-guard`（整容器重启，规则重建）。观察日志里 `reload aborted: dnsmasq config test failed`——多为清单里有非法行，检查 `lists/` 两个文件。 |
| enforce 下想放行新的工具站 | 加 `base-domains.txt` → 同步脚本热重载；一次没生效就 `restart egress-guard`。 |
| guard 反复重启 | `docker logs 4zreco-egress-guard`：多为 `ARTEX_SUBNET/ARTEX_GATEWAY` 与 compose 网络不匹配（手动改过网络段）、或宿主机无 DOCKER-USER 链（dockerd 未运行）、iptables 后端不兼容（legacy/nft 混用，可用 `IPTABLES_BIN` 覆盖，见 entrypoint.sh 头注释）。 |

## 7. 已知限制（沿用上游设计，见 egress-guard/README.md）

IPv6 不过滤（网络保持 IPv4-only）；容器→网关流量走 INPUT 链绕过（可选
`EGRESS_FILTER_GATEWAY=1` 关闭）；CDN 共享 IP 放行连带；经允许目的地的外传（gist/OAST/
范围内受控主机）无法由本组件阻止——这些是白名单模型的固有边界，防护纵深请叠加审批
拦截与出口代理审计。
