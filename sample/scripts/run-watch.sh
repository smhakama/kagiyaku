#!/usr/bin/env bash
# 見守りの見本を起こして、止めるまで待つ。Firefox に拡張を読み込んで、画面を見るために使う。
# 起こすもの: 外向きのサーバー・手前の入口・知らせの受け口 2 つ・見守りの机。どれも、この機械の中 (127.0.0.1) だけで待ち受ける。
#
# 検討中の見本であり、専門家の点検を受けていない。本物の氏名や住所を入れないこと。
# 使い方: sample/ の中で  scripts/run-watch.sh          (前の回の鍵と記録を引き継ぐ)
#                          scripts/run-watch.sh --clean  (前の回の鍵・封・記録を消してから起こす)
# 止め方: Ctrl-C
set -euo pipefail
cd "$(dirname "$0")/.."

ROOT="var/watch"
SESSION="$ROOT/session"
fail() { echo "NG: $*" >&2; exit 1; }

CLEAN=0
case "${1:-}" in
  "") ;;
  --clean) CLEAN=1 ;;
  *) fail "使い方: scripts/run-watch.sh [--clean]" ;;
esac
[ -d web/node_modules/@hpke/core ] || fail "ブラウザ側の部品が無い。先に (cd web && npm install --ignore-scripts) を行う"
for tool in openssl curl flock; do
  command -v "$tool" >/dev/null || fail "$tool が無い"
done
# shellcheck source=scripts/watch-lib.sh
. scripts/watch-lib.sh

umask 077
mkdir -p var bin
# 同じ置き場で 2 つ動かさない。
exec 9>var/run-watch.lock
flock -n 9 || fail "前の回が動いている。先にそちらを止める"

if [ "$CLEAN" = 1 ]; then rm -rf "$ROOT"; fi
mkdir -p "$ROOT"
go build -o bin/ ./cmd/...

PIDS=()
cleanup() {
  for pid in "${PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  # 合言葉の入ったファイルは、止めるときに消す。
  rm -f "$SESSION" "$ROOT/ext/store/store-terminal.json"
}
trap cleanup EXIT
trap 'exit 0' INT TERM

watch_env
{
  for name in KY_INNER_TOKEN KY_DESK_TOKEN KY_PATROL_TOKEN KY_OUTER_URL KY_INNER_DATA KY_WATCH_SHOP; do
    printf 'export %s=%q\n' "$name" "${!name}"
  done
} >"$SESSION"
watch_start bin

cat <<MSG

見守りの見本が動いている。止めるときは Ctrl-C。

  店の画面 (手前の入口): ${KY_WATCH_SHOP}/
  ほかの機械の Firefox から見るとき (宛先の文字列を変えないように、同じ番号でつなぐ):
    ssh -L ${FRONT_PORT}:127.0.0.1:${FRONT_PORT} -L ${RECEIVER_A_PORT}:127.0.0.1:${RECEIVER_A_PORT} -L ${RECEIVER_B_PORT}:127.0.0.1:${RECEIVER_B_PORT} -L ${DESK_PORT}:127.0.0.1:${DESK_PORT} <この機械>

  拡張 (Firefox の about:debugging →「この Firefox」→「一時的なアドオンを読み込む」で manifest.json を選ぶ):
    顧客の端末用: $ROOT/ext/customer/   (入れると、同意の画面が開く)
    店の端末用:   $ROOT/ext/store/      (${KY_PATROL_INTERVAL:-10} 秒ごとに店の画面を開き、結果を机に届ける。合言葉が入っている)

別の端末で (sample/ の中で):
  scripts/watch-swap.sh $ROOT all      外向きのサーバーを取られたと見立てて、画面と公開鍵を差し替える (vendor・pubkey・nolist もある)
  scripts/watch-swap.sh $ROOT off      元に戻す
  (. $SESSION && bin/watchdesk state)          机の状態を見る
  (. $SESSION && bin/watchdesk resume -yes)    受付を再開する (人の操作でだけ)
  (. $SESSION && bin/inner pull)               内側が封を取りに行く (止めている間は、断る)

本物の氏名や住所を入れないこと。
MSG

wait -n || true
fail "サーバーが止まった (ログ: $ROOT/*.log)"
