#!/usr/bin/env bash
# scripts/run-local.sh で起こしたサーバーに向けて、内側の命令 (取りに行く・開く・発送する・状態を返す・鍵を調べて捨てる) を行う。
# 使い方: sample/ の中で  scripts/local-inner.sh pull   など (引数は bin/inner と同じ)
set -euo pipefail
cd "$(dirname "$0")/.."
SESSION="var/local/session"
[ -f "$SESSION" ] || { echo "NG: サーバーが動いていない。先に scripts/run-local.sh を起こす" >&2; exit 1; }
# shellcheck disable=SC1090
. "$SESSION"
exec bin/inner "$@"
