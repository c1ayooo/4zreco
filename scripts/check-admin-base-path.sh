#!/usr/bin/env sh
# 静态门禁（issue #34）：web/src 中拼接 URL 必须经过 withBase() / sseUrl()，
# 否则开启路径前缀后，这些请求会落到前缀之外（404 或绕过反代）。
# 例外：命中行含 base-path-allow 注释；新增例外必须写明理由。
set -eu
cd "$(dirname "$0")/.."

status=0

report() {
  printf '%s\n' "$1"
  status=1
}

check() {
  pattern=$1
  desc=$2
  hits=$(grep -rnE "$pattern" web/src --include='*.ts' --include='*.tsx' || true)
  [ -z "$hits" ] && return 0
  old_ifs=$IFS
  IFS='
'
  for line in $hits; do
    case $line in
      *withBase* | *sseUrl* | *base-path-allow*) continue ;;
    esac
    report "$desc: $line"
  done
  IFS=$old_ifs
}

check 'fetch\(["'"'"'`]/api' 'fetch 根绝对路径必须 withBase()'
check 'new EventSource\(["'"'"'`]/' 'EventSource 根绝对路径必须 sseUrl()'
check 'window\.location\.(href|assign|replace)[[:space:]]*=[[:space:]]*["'"'"'`]/' 'window.location 跳转必须 withBase()'
check 'window\.location\.(assign|replace)\(["'"'"'`]/' 'window.location 跳转必须 withBase()'
check '<(a|img|form)[^>]+(href|src|action)=["'"'"']/' '链接/资源/表单根绝对路径必须 withBase()'

if [ "$status" -eq 0 ]; then
  echo "base-path static gate: ok"
fi
exit "$status"
