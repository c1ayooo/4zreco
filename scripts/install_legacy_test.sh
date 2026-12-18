#!/usr/bin/env bash
# install.sh 改名前布局迁移（LEGACY_HELPERS）的纯 shell 回归。
#
# 背景：迁移会在真实机器上停服务、挪目录、改 .env、删单元，任何一步错都是
# 「升级后数据不见了」，而 CI 的 bash -n 只管语法。本脚本从 install.sh 抽取
# LEGACY_HELPERS 标记之间的函数，用桩替掉 systemctl/docker/launchctl/id，
# 把系统路径全指到临时目录，逐步断言。
#
# 只依赖 bash + coreutils；不联网、不写系统路径。
set -u

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="$ROOT/install.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
TMP="$WORK/helpers.sh"

sed -n '/^# >>> LEGACY_HELPERS/,/^# <<< LEGACY_HELPERS/p' "$SRC" >"$TMP"
if [ ! -s "$TMP" ]; then
  echo "FAIL: install.sh 里找不到 LEGACY_HELPERS 标记" >&2
  exit 1
fi

fail=0
n=0
# 被测代码依赖的最小桩：迁移路径上不该 die；info/ok 静音，warn 记录下来断言。
die(){ printf 'DIE: %s\n' "$*" >&2; exit 1; }
info(){ :; }
ok(){ :; }
WARNINGS=""
warn(){ WARNINGS="$WARNINGS|$*"; }
# 桩的调用记进文件而不是变量：被测代码会在子进程里调它们。
systemctl(){ printf 'systemctl %s\n' "$*" >>"$CALLLOG"; }
docker(){ printf 'docker %s\n' "$*" >>"$CALLLOG"; }
launchctl(){ printf 'launchctl %s\n' "$*" >>"$CALLLOG"; }
id(){ [ "${1:-}" = "-u" ] && { printf '501\n'; return 0; }; return 1; }

SERVICE="4zreco"
RUN_USER="zreco"
IMAGE="ghcr.io/c1ayooo/4zreco"
VERSION="v0.4.141"
IS_MAC=0
# 旧名在 install.sh 顶部赋值（HELPERS 块之外），这里照样只写一次，其余引用变量。
LEGACY_SERVICE='pojun'           # rename-compat
LEGACY_PLIST_LABEL='com.pojun'   # rename-compat

ok_case(){ printf 'ok   %s\n' "$1"; }
fail_case(){ printf 'FAIL %s\n  %s\n' "$1" "$2" >&2; fail=1; }
pass(){ n=$((n + 1)); ok_case "$1"; }
perm(){ stat -c '%a' "$1" 2>/dev/null || stat -f '%Lp' "$1"; }

# 每个用例一套全新的根目录：旧目录、旧单元、旧助手、旧状态目录都在位。
# 路径变量在 helpers 里带默认值，换根目录后要重新 source 一次才会跟着变。
N=0
new_case(){
  N=$((N + 1))
  local root="$WORK/case$N"
  export HOME="$root/home" HOSTD_BIN_DIR="$root/usr-local-bin" HOSTD_LIB_PARENT="$root/var/lib" \
         HOSTD_CACHE_PARENT="$root/var/cache" RUN_PARENT="$root/run" UNIT_DIR="$root/etc-systemd"
  CALLLOG="$root/calls.log"
  # shellcheck disable=SC1090
  . "$TMP"
  INSTALL_DIR="$root/opt/4zreco"
  LEGACY_DIR="$root/opt/$LEGACY_SERVICE"
  mkdir -p "$HOME/Library/LaunchAgents" "$HOSTD_BIN_DIR" "$RUN_PARENT/$LEGACY_SERVICE" "$UNIT_DIR" \
           "$HOSTD_LIB_PARENT/$LEGACY_SERVICE-hostd" "$HOSTD_CACHE_PARENT/$LEGACY_SERVICE-hostd" \
           "$UNIT_DIR/$LEGACY_SERVICE.service.d"
  : >"$CALLLOG"
  : >"$HOSTD_BIN_DIR/$LEGACY_SERVICE-hostd"
  : >"$UNIT_DIR/$LEGACY_SERVICE.service"
  : >"$UNIT_DIR/$LEGACY_SERVICE-hostd.service"
  : >"$HOSTD_LIB_PARENT/$LEGACY_SERVICE-hostd/firewall-leases.json"
  : >"$RUN_PARENT/$LEGACY_SERVICE/hostd.sock"
  WARNINGS=""
}
called(){ grep -qF -- "$1" "$CALLLOG"; }
no_calls(){ [ ! -s "$CALLLOG" ]; }
calls(){ printf '%b' "$(sed 's/$/\\n/' "$CALLLOG")"; }

# ── 1. 二进制形态：停旧服务、挪目录、留软链、清旧名二进制与助手 ──────────────
new_case
L="$LEGACY_SERVICE"
mkdir -p "$LEGACY_DIR/data"
echo '{}' >"$LEGACY_DIR/config.json"
: >"$LEGACY_DIR/data/task-evidence"
for f in "$L" "$L-hostd" "$L-maint" "$L.old" "$L.new" "$L.upgrade.json"; do : >"$LEGACY_DIR/$f"; done
chmod 600 "$LEGACY_DIR/config.json"
migrate_legacy_layout
[ -f "$INSTALL_DIR/config.json" ] && pass "二进制：config.json 跟着目录走" || fail_case "二进制：config.json 跟着目录走" "不存在"
[ -f "$INSTALL_DIR/data/task-evidence" ] && pass "二进制：data/ 跟着目录走" || fail_case "二进制：data/ 跟着目录走" "data 丢失"
[ "$(perm "$INSTALL_DIR/config.json")" = "600" ] && pass "二进制：config.json 权限不变" || fail_case "二进制：config.json 权限不变" "权限变了"
[ -L "$LEGACY_DIR" ] && [ "$(readlink "$LEGACY_DIR")" = "$INSTALL_DIR" ] \
  && pass "二进制：旧路径留软链指向新目录" || fail_case "二进制：旧路径留软链指向新目录" "不是指向新目录的软链"
for f in "$L" "$L-hostd" "$L-maint" "$L.new" "$L.upgrade.json"; do
  [ ! -e "$INSTALL_DIR/$f" ] && pass "二进制：清掉 $f" || fail_case "二进制：清掉 $f" "还在"
done
[ -e "$INSTALL_DIR/$L.old" ] && pass "二进制：回滚备份 $L.old 不动" || fail_case "二进制：回滚备份不动" "备份被删了"
called "systemctl disable --now $L.service $L-hostd.service" \
  && pass "二进制：旧服务先停并禁用" || fail_case "二进制：旧服务先停并禁用" "调用记录：$(calls)"
[ -f "$HOSTD_LIB_PARENT/4zreco-hostd/firewall-leases.json" ] && [ ! -e "$HOSTD_LIB_PARENT/$L-hostd" ] \
  && pass "二进制：助手状态目录（防火墙租约）挪到新名下" || fail_case "二进制：助手状态目录挪到新名下" "租约文件没跟过来"
[ -d "$HOSTD_CACHE_PARENT/4zreco-hostd" ] && [ ! -e "$HOSTD_CACHE_PARENT/$L-hostd" ] \
  && pass "二进制：助手缓存目录挪到新名下" || fail_case "二进制：助手缓存目录挪到新名下" "缓存目录没挪"
[ ! -e "$HOSTD_BIN_DIR/$L-hostd" ] && pass "二进制：旧助手二进制清掉" || fail_case "二进制：旧助手二进制清掉" "还在"
[ ! -e "$RUN_PARENT/$L" ] && pass "二进制：旧运行目录清掉" || fail_case "二进制：旧运行目录清掉" "还在"
printf '%s' "$WARNINGS" | grep -q '未合并' && fail_case "二进制：不该报「未合并」" "$WARNINGS" || pass "二进制：迁移路径无「未合并」告警"

# ── 2. 幂等：迁移过一次之后（旧路径已是软链）再跑什么都不做 ─────────────────
before="$(ls -A "$INSTALL_DIR" | sort | tr '\n' ' ')"
WARNINGS=""; : >"$CALLLOG"
migrate_legacy_layout
no_calls && pass "幂等：不再碰 systemctl/docker" || fail_case "幂等：不再碰 systemctl/docker" "调用记录：$(calls)"
[ "$(ls -A "$INSTALL_DIR" | sort | tr '\n' ' ')" = "$before" ] && pass "幂等：目录内容不变" || fail_case "幂等：目录内容不变" "内容变了"

# ── 3. Docker 形态：收旧容器、.env 换前缀、镜像与标签重设、项目名钉住 ─────────
new_case
mkdir -p "$LEGACY_DIR/data"
L='POJUN'   # rename-compat: 改名前安装器写出的 .env，键名用变量拼，免得旧名散落
printf '%s\n' 'POSTGRES_USER=legacyrole' 'POSTGRES_PASSWORD=s3cret' 'POSTGRES_DB=legacydb' \
  "${L}_IMAGE=ghcr.io/chu0119/$L" "${L}_TAG=v0.4.140" "${L}_INSTALL_PROXY=http://127.0.0.1:7890" >"$LEGACY_DIR/.env"
chmod 600 "$LEGACY_DIR/.env"
printf 'services: {}\n' >"$LEGACY_DIR/docker-compose.yml"
: >"$LEGACY_DIR/data/note"
migrate_legacy_layout
called "docker compose down --remove-orphans" && pass "Docker：先按旧 compose 收掉旧容器" || fail_case "Docker：先收旧容器" "调用记录：$(calls)"
grep -q '^POSTGRES_USER=legacyrole$' "$INSTALL_DIR/.env" && grep -q '^POSTGRES_DB=legacydb$' "$INSTALL_DIR/.env" \
  && grep -q '^POSTGRES_PASSWORD=s3cret$' "$INSTALL_DIR/.env" \
  && pass "Docker：库名、角色、密码原样保留" || fail_case "Docker：库名角色密码保留" "$(cat "$INSTALL_DIR/.env")"
grep -q '^ZRECO_IMAGE=ghcr.io/c1ayooo/4zreco$' "$INSTALL_DIR/.env" && grep -q '^ZRECO_TAG=v0.4.141$' "$INSTALL_DIR/.env" \
  && pass "Docker：镜像与标签按本次安装重设" || fail_case "Docker：镜像与标签重设" "$(cat "$INSTALL_DIR/.env")"
grep -q '^ZRECO_INSTALL_PROXY=http://127.0.0.1:7890$' "$INSTALL_DIR/.env" && pass "Docker：装机代理跟着换前缀" || fail_case "Docker：装机代理换前缀" "$(cat "$INSTALL_DIR/.env")"
! grep -q "^${L}_" "$INSTALL_DIR/.env" && pass "Docker：.env 里不再有旧前缀的键" || fail_case "Docker：.env 不留旧前缀" "$(cat "$INSTALL_DIR/.env")"
grep -q "^COMPOSE_PROJECT_NAME=$LEGACY_SERVICE\$" "$INSTALL_DIR/.env" && pass "Docker：旧 compose 项目名钉住（数据卷挂在它下面）" || fail_case "Docker：项目名钉住" "$(cat "$INSTALL_DIR/.env")"
[ "$(perm "$INSTALL_DIR/.env")" = "600" ] && pass "Docker：.env 权限仍是 600" || fail_case "Docker：.env 权限" "变了"
[ -f "$INSTALL_DIR/docker-compose.yml" ] && [ -f "$INSTALL_DIR/data/note" ] && pass "Docker：compose 与 data 跟着走" || fail_case "Docker：compose 与 data" "丢失"
[ -f "$UNIT_DIR/$LEGACY_SERVICE.service" ] && pass "Docker 形态：不删单元（那是 cleanup 的事）" || fail_case "Docker 形态：不该动单元" "单元被删"

# ── 4. 没有旧布局：什么都不做 ───────────────────────────────────────────────
new_case
LEGACY_DIR="$WORK/case$N/opt/no-such-dir"
migrate_legacy_layout
no_calls && [ -z "$WARNINGS" ] && [ ! -e "$INSTALL_DIR" ] && pass "无旧布局：零动作" || fail_case "无旧布局：零动作" "calls=$(calls) warnings=$WARNINGS"

# ── 5. 两个目录各有一份安装：不合并，只告警 ─────────────────────────────────
new_case
mkdir -p "$LEGACY_DIR" "$INSTALL_DIR"
echo '{}' >"$LEGACY_DIR/config.json"; echo '{"new":1}' >"$INSTALL_DIR/config.json"
migrate_legacy_layout
[ -d "$LEGACY_DIR" ] && [ ! -L "$LEGACY_DIR" ] && [ "$(cat "$INSTALL_DIR/config.json")" = '{"new":1}' ] && no_calls \
  && pass "双安装：两边都不动、不碰服务" || fail_case "双安装：两边都不动" "有目录或服务被动了"
printf '%s' "$WARNINGS" | grep -q '未合并' && pass "双安装：给出「未合并」告警" || fail_case "双安装：告警" "$WARNINGS"

# ── 6. set_env_line：有则改值，无则追加 ────────────────────────────────────
new_case
mkdir -p "$INSTALL_DIR"
printf 'A=1\nB=2\n' >"$INSTALL_DIR/.env"
set_env_line B 20; set_env_line C 3
[ "$(cat "$INSTALL_DIR/.env")" = "$(printf 'A=1\nB=20\nC=3')" ] && pass "set_env_line：改值与追加" || fail_case "set_env_line" "$(cat "$INSTALL_DIR/.env")"
set_env_line A 'http://u:p@127.0.0.1:7890'
[ "$(head -n1 "$INSTALL_DIR/.env")" = 'A=http://u:p@127.0.0.1:7890' ] && pass "set_env_line：带冒号斜杠的值原样写入" || fail_case "set_env_line 特殊字符" "$(head -n1 "$INSTALL_DIR/.env")"
[ ! -e "$INSTALL_DIR/.env.tmp" ] && pass "set_env_line：不留临时文件" || fail_case "set_env_line：临时文件" ".env.tmp 残留"

# ── 7. cleanup_legacy_units：新服务起来后清旧单元，drop-in 只告警 ───────────
new_case
cleanup_legacy_units
[ ! -e "$UNIT_DIR/$LEGACY_SERVICE.service" ] && [ ! -e "$UNIT_DIR/$LEGACY_SERVICE-hostd.service" ] \
  && pass "清旧单元：两份旧单元都移除" || fail_case "清旧单元" "还有残留"
called "systemctl daemon-reload" && pass "清旧单元：daemon-reload 一次" || fail_case "清旧单元：daemon-reload" "调用记录：$(calls)"
[ -d "$UNIT_DIR/$LEGACY_SERVICE.service.d" ] && printf '%s' "$WARNINGS" | grep -q 'drop-in' \
  && pass "清旧单元：drop-in 保留并提示未迁移" || fail_case "清旧单元：drop-in" "目录被删或没提示"
: >"$CALLLOG"; cleanup_legacy_units
no_calls && pass "清旧单元：没有可清的不再 daemon-reload" || fail_case "清旧单元：重复调用" "调用记录：$(calls)"

# ── 8. macOS：launchd 卸载旧标签，plist 清掉，不碰 systemd 与助手目录 ────────
new_case
IS_MAC=1
mkdir -p "$LEGACY_DIR"; echo '{}' >"$LEGACY_DIR/config.json"
: >"$HOME/Library/LaunchAgents/$LEGACY_PLIST_LABEL.plist"
migrate_legacy_layout
called "launchctl bootout gui/501/$LEGACY_PLIST_LABEL" && pass "macOS：先 bootout 旧 launchd 服务" || fail_case "macOS：bootout" "调用记录：$(calls)"
! grep -q '^systemctl' "$CALLLOG" && pass "macOS：不调 systemctl" || fail_case "macOS：systemd" "调用记录：$(calls)"
[ -f "$INSTALL_DIR/config.json" ] && [ -L "$LEGACY_DIR" ] && pass "macOS：目录迁移并留软链" || fail_case "macOS：目录迁移" "结果不对"
[ -e "$HOSTD_BIN_DIR/$LEGACY_SERVICE-hostd" ] && pass "macOS：不碰 Linux 的助手路径" || fail_case "macOS：助手路径" "被动了"
: >"$CALLLOG"; cleanup_legacy_units
[ ! -e "$HOME/Library/LaunchAgents/$LEGACY_PLIST_LABEL.plist" ] && no_calls \
  && pass "macOS：旧 plist 清掉" || fail_case "macOS：清 plist" "plist 还在或调了 systemctl"
IS_MAC=0

echo
if [ "$fail" = "0" ]; then
  echo "install_legacy_test: all $n checks passed"
  exit 0
fi
echo "install_legacy_test: FAILED" >&2
exit 1
