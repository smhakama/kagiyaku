#!/usr/bin/env bash
# 見本のサーバー 2 つ (外向き・数えて記録する所) を起こして、止めるまで待つ。画面をブラウザで見るために使う。
# サーバーは、この機械の中 (127.0.0.1) だけで待ち受ける。ほかの機械のブラウザから見るときは、SSH の転送でつなぐ。
#
# 検討中の見本であり、専門家の点検を受けていない。本物の氏名や住所を入れないこと。
# 使い方: sample/ の中で  scripts/run-local.sh          (前の回の鍵と封を引き継ぐ)
#                          scripts/run-local.sh --clean  (前の回の鍵・封・記録を消してから起こす)
# 止め方: Ctrl-C
set -euo pipefail
cd "$(dirname "$0")/.."

OUTER_PORT="${SC_OUTER_PORT:-8096}"
LEDGER_PORT="${SC_LEDGER_PORT:-8097}"
ROOT="var/local"
SESSION="$ROOT/session"

fail() { echo "NG: $*" >&2; exit 1; }

port_in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }

CLEAN=0
case "${1:-}" in
  "") ;;
  --clean) CLEAN=1 ;;
  *) fail "使い方: scripts/run-local.sh [--clean]" ;;
esac
[ -d web/node_modules/@hpke/core ] || fail "ブラウザ側の部品が無い。先に (cd web && npm install --ignore-scripts) を行う"
for tool in openssl curl flock; do
  command -v "$tool" >/dev/null || fail "$tool が無い"
done

umask 077
mkdir -p var bin
# 同じ置き場で 2 つ動かさない。前の回が動いている間は、何も消さず、何も起こさずに終わる。
exec 9>var/run-local.lock
flock -n 9 || fail "前の回が動いている。先にそちらを止める"

if [ "$CLEAN" = 1 ]; then rm -rf "$ROOT"; fi
mkdir -p "$ROOT"
go build -o bin/ ./cmd/...

# ポートをほかのプログラムが使っていたら、始めない (合言葉を別の相手に送らないため)。
for port in "$OUTER_PORT" "$LEDGER_PORT"; do
  if port_in_use "$port"; then fail "ポート $port が使われている"; fi
done

# 合言葉は起こすたびに作る。内側の命令 (scripts/local-inner.sh) が使えるように、動かしている間だけ
# 持ち主しか読めないファイルに置き、止めるときに消す。
SC_INNER_TOKEN="$(openssl rand -hex 16)"
SC_LEDGER_TOKEN="$(openssl rand -hex 16)"
export SC_INNER_TOKEN SC_LEDGER_TOKEN
export SC_OUTER_URL="http://127.0.0.1:${OUTER_PORT}"
export SC_LEDGER_URL="http://127.0.0.1:${LEDGER_PORT}"
export SC_INNER_DATA="$ROOT/inner"

PIDS=()
cleanup() {
  for pid in "${PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  rm -f "$SESSION"
}
trap cleanup EXIT
trap 'exit 0' INT TERM

{
  printf 'export SC_INNER_TOKEN=%q\n' "$SC_INNER_TOKEN"
  printf 'export SC_LEDGER_TOKEN=%q\n' "$SC_LEDGER_TOKEN"
  printf 'export SC_OUTER_URL=%q\n' "$SC_OUTER_URL"
  printf 'export SC_LEDGER_URL=%q\n' "$SC_LEDGER_URL"
  printf 'export SC_INNER_DATA=%q\n' "$SC_INNER_DATA"
} >"$SESSION"

# サーバーには、置き場の鍵 (9 番) を渡さない。この手順が強制的に止められたときに、鍵が残らないようにする。
bin/ledger -addr "127.0.0.1:${LEDGER_PORT}" -file "$ROOT/ledger/ledger.jsonl" >>"$ROOT/ledger.log" 2>&1 9>&- &
PIDS+=("$!")
bin/outer -addr "127.0.0.1:${OUTER_PORT}" -data "$ROOT/outer" -web web >>"$ROOT/outer.log" 2>&1 9>&- &
PIDS+=("$!")

READY=0
for _ in $(seq 1 50); do
  if curl -s -o /dev/null "$SC_OUTER_URL/api/pubkey" && curl -s -o /dev/null "$SC_LEDGER_URL/permit"; then READY=1; break; fi
  sleep 0.1
done
[ "$READY" = 1 ] || fail "サーバーが起動しない (ログ: $ROOT/outer.log $ROOT/ledger.log)"
for pid in "${PIDS[@]}"; do
  kill -0 "$pid" 2>/dev/null || fail "起こしたサーバーが止まっている (ログ: $ROOT/outer.log $ROOT/ledger.log)"
done

bin/inner rotate

cat <<MSG

見本のサーバーが動いている。止めるときは Ctrl-C。

  画面:           http://127.0.0.1:${OUTER_PORT}/
  ほかの機械から: ssh -L ${OUTER_PORT}:127.0.0.1:${OUTER_PORT} <この機械>  でつなぎ、ブラウザで http://localhost:${OUTER_PORT}/ を開く

別の端末で (sample/ の中で):
  scripts/local-inner.sh pull
  scripts/local-inner.sh open -order <注文の番号> -actor <名前> -role shipping -reason <理由> -ref <突き合わせの値>
  scripts/local-inner.sh ship -order <注文の番号> -actor <名前> -role shipping -reason <理由> -ref <突き合わせの値>
  scripts/local-inner.sh status -order <注文の番号> -status shipped
  scripts/local-inner.sh drop-keys

本物の氏名や住所を入れないこと。
MSG

# どちらかのサーバーが止まったら、全部を止めて終わる。
wait -n || true
fail "サーバーが止まった (ログ: $ROOT/outer.log $ROOT/ledger.log)"
