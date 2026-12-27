#!/usr/bin/env bash
# 注文 1 件の流れを、本物のプロセス 3 つ (外向き・数えて記録する所・内側) で通しで確かめる。
# 端末の役は Node.js が行う (ブラウザと同じ部品で封をする)。
#
# 検討中の見本であり、専門家の点検を受けていない。
# 使い方: sample/ の中で  scripts/e2e.sh
set -euo pipefail
cd "$(dirname "$0")/.."

OUTER_PORT="${KY_OUTER_PORT:-8096}"
LEDGER_PORT="${KY_LEDGER_PORT:-8097}"
ROOT="var/e2e"
MARKER="e2e-secret-banchi-$$"
NAME_MARKER="e2e-secret-shimei-$$"

fail() { echo "NG: $*" >&2; exit 1; }
ok() { echo "OK: $*"; }

rm -rf "$ROOT"
mkdir -p "$ROOT" bin
go build -o bin/ ./cmd/...

# 合言葉は動かすたびに作り、ファイルには書かない。
KY_INNER_TOKEN="$(openssl rand -hex 16)"
KY_LEDGER_TOKEN="$(openssl rand -hex 16)"
export KY_INNER_TOKEN KY_LEDGER_TOKEN
export KY_OUTER_URL="http://127.0.0.1:${OUTER_PORT}"
export KY_LEDGER_URL="http://127.0.0.1:${LEDGER_PORT}"
export KY_INNER_DATA="$ROOT/inner"

PIDS=()
# 途中で失敗して終わるときも、サーバーを止め、確認用の秘密鍵を残さない。
cleanup() {
  for pid in "${PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  rm -rf "$ROOT/inner/keys"
}
trap cleanup EXIT

bin/ledger -addr "127.0.0.1:${LEDGER_PORT}" -file "$ROOT/ledger/ledger.jsonl" -staff-cap 2 >"$ROOT/ledger.log" 2>&1 &
LEDGER_PID=$!; PIDS+=("$LEDGER_PID")
bin/outer -addr "127.0.0.1:${OUTER_PORT}" -data "$ROOT/outer" -web web >"$ROOT/outer.log" 2>&1 &
PIDS+=("$!")
READY=0
for _ in $(seq 1 50); do
  if curl -s -o /dev/null "$KY_OUTER_URL/api/pubkey" && curl -s -o /dev/null "$KY_LEDGER_URL/permit"; then READY=1; break; fi
  sleep 0.1
done
[ "$READY" = 1 ] || fail "サーバーが起動しない (ログ: $ROOT/outer.log $ROOT/ledger.log)"
# ポートがほかのプログラムに使われていると、自分の起こしたサーバーは終わっている。別の相手に確認を進めない。
for pid in "${PIDS[@]}"; do
  kill -0 "$pid" 2>/dev/null || fail "起こしたサーバーが止まっている。ポートが使われていないかを確かめる"
done

bin/inner rotate >/dev/null
[ "$(stat -c %a "$ROOT"/inner/keys/order-*.json)" = "600" ] || fail "鍵のファイルの権限が 600 でない"
ok "鍵を作り、公開鍵を届けた"

order() { (cd web && node interop/order.mjs "$KY_OUTER_URL" "$1" "$2"); }
open_as() { bin/inner open -order "$1" -actor "$2" -role shipping -reason "今日の出荷" -ref "ship-e2e"; }

# 置き場・ログ・記録のどこにも、届け先に入れた目印 (住所と氏名) が無いことを確かめる。
# 封は base64 で入っているので、base64 から戻した中身も調べる。
# grep が「見つからない」(終了コード 1) を返したときだけ、平文なしと見る。置き場が無いなど、調べられなかったとき (2 以上) は失敗にする。
no_plaintext() {
  local rc=0 sealed one
  grep -rqe "$MARKER" -e "$NAME_MARKER" "$ROOT/outer" "$ROOT/inner/envelopes" "$ROOT/ledger" "$ROOT"/*.log || rc=$?
  [ "$rc" != 0 ] || fail "置き場・ログ・記録のどこかに、届け先の平文がある ($1)"
  [ "$rc" = 1 ] || fail "置き場・ログ・記録を調べられなかった ($1、grep の終了コード $rc)"
  sealed="$(grep -rhoE '"sealed":"[^"]+"' "$ROOT/outer" "$ROOT/inner/envelopes" | cut -d'"' -f4 || true)"
  [ -n "$sealed" ] || fail "前提: 確かめる封が 1 つも無い ($1)"
  while read -r one; do
    if printf '%s' "$one" | base64 -d | grep -aqe "$MARKER" -e "$NAME_MARKER"; then fail "封の中身が、暗号化されずに base64 で入っている ($1)"; fi
  done <<<"$sealed"
}

ID1="$(order "試験 太郎 $NAME_MARKER" "東京都千代田区 $MARKER")"
grep -rq "$ID1" "$ROOT/outer" || fail "前提: 外向きのサーバーに注文が無い"
# 外向きのサーバーが封を預かっている間 (内側が取りに行く前) の置き場も調べる。
grep -rq '"sealed"' "$ROOT/outer" || fail "前提: 外向きのサーバーが封を預かっていない"
no_plaintext "取り込みの前"
bin/inner pull | grep -q "保管した: 1 件" || fail "内側が封を取れない"
[ -f "$ROOT/inner/envelopes/$ID1.json" ] || fail "前提: 内側の保管場所に封が無い"
ok "端末が封をし、外向きが預かり、内側が取りに行った ($ID1)"

no_plaintext "開封の前"
grep -rq '"sealed"' "$ROOT/outer" && fail "内側が取り終えた封が、外向きのサーバーに残っている"
ok "外向きの置き場・内側の保管場所・ログに、届け先に入れた目印 (住所と氏名) が無い"

OPENED="$(open_as "$ID1" sato)" || fail "開封係が開けない"
grep -q "$MARKER" <<<"$OPENED" && grep -q "$NAME_MARKER" <<<"$OPENED" || fail "開いた中身に、入れた住所と氏名が無い"
grep -q "$ID1" "$ROOT/ledger/ledger.jsonl" || fail "開封の記録が無い"
no_plaintext "開封の後"
bin/ledger -file "$ROOT/ledger/ledger.jsonl" -verify | grep -q "記録は 1 件" || fail "記録の件数が違う"
ok "開封係が 1 件開き、記録が 1 件残った (記録に中身は無い)"

bin/inner status -order "$ID1" -status shipped
curl -s "$KY_OUTER_URL/api/orders/$ID1" | grep -q '"status":"shipped"' || fail "状態が返っていない"
curl -s "$KY_OUTER_URL/api/orders/$ID1" | grep -q "sealed\|$MARKER\|tea-001\|東京都" && fail "注文の番号を知る人への返事に、状態と金額のほかのものがある"
ok "内側は状態だけを返した。注文の番号で見えるのは状態と金額だけ"

ID2="$(order "試験 花子" "大阪府大阪市 $MARKER")"
ID3="$(order "試験 次郎" "愛知県名古屋市 $MARKER")"
bin/inner pull >/dev/null
open_as "$ID2" sato >/dev/null || fail "2 件目を開けない"
if open_as "$ID3" sato >/dev/null 2>"$ROOT/refused.err"; then fail "上限 (2 件) を超えたのに開いた"; fi
grep -q "上限を超えた" "$ROOT/refused.err" || fail "開かなかった理由が、上限ではない: $(cat "$ROOT/refused.err")"
bin/ledger -file "$ROOT/ledger/ledger.jsonl" -verify | grep -q "記録は 3 件" || fail "断った求めが記録に無い"
ok "担当者の上限 (2 件) で止まり、断った求めも記録に残った"

open_as "$ID3" suzuki >/dev/null || fail "別の担当者まで止まった"
ok "別の担当者は開けた"

# 発送: 発送用の鍵で封をし直し、元の封を残さない。
grep -q '"key_id":"order-' "$ROOT/inner/envelopes/$ID3.json" || fail "前提: 発送の前の封が、注文用の鍵の封ではない"
OLD_SEALED="$(grep -oE '"sealed":"[^"]+"' "$ROOT/inner/envelopes/$ID3.json")"
SHIPPED="$(bin/inner ship -order "$ID3" -actor suzuki -role shipping -reason "今日の出荷" -ref "ship-e2e")" || fail "発送できない"
grep -q "$MARKER" <<<"$SHIPPED" || fail "発送のときに、届け先が渡らない"
grep -q '"key_id":"ship-' "$ROOT/inner/envelopes/$ID3.json" || fail "発送用の鍵で封をし直していない"
grep -rqF "$OLD_SEALED" "$ROOT/inner" "$ROOT/outer" && fail "元の封が残っている"
no_plaintext "発送の後"
ok "発送のときに、発送用の鍵で封をし直し、元の封を消した"

# 今月の鍵は、-yes を付けても捨てない。期限が来た鍵を捨てることは、Go の試験で時計を進めて確かめる。
[ "$(find "$ROOT/inner/keys" -name '*-*.json' | wc -l)" = 2 ] || fail "前提: 鍵が 2 つ (注文用と発送用) でない"
if bin/inner drop-keys -yes >/dev/null 2>"$ROOT/nodays.err"; then fail "日数を明示せずに、捨てる命令が通った"; fi
grep -q "日数を明示" "$ROOT/nodays.err" || fail "断った理由が、日数の明示ではない: $(cat "$ROOT/nodays.err")"
DROP="$(bin/inner drop-keys -yes -days 90)" || fail "鍵を調べられない"
[ "$(grep -c '^残す: ' <<<"$DROP")" = 2 ] && grep -q "捨てた鍵: 0 個" <<<"$DROP" || fail "今月の鍵を残していない: $DROP"
[ "$(find "$ROOT/inner/keys" -name '*-*.json' | wc -l)" = 2 ] || fail "今月の鍵を捨てた"
ok "今月の鍵は、捨てる命令を出しても残った"

# 封の保管場所が無いときは、断る。保管場所も作らない。
mv "$ROOT/inner/envelopes" "$ROOT/inner/envelopes.away"
if bin/inner drop-keys -yes -days 90 >/dev/null 2>"$ROOT/nostore.err"; then fail "封の保管場所が無いのに、捨てる命令が通った"; fi
grep -q "保管場所が無い" "$ROOT/nostore.err" || fail "断った理由が、保管場所ではない: $(cat "$ROOT/nostore.err")"
[ ! -e "$ROOT/inner/envelopes" ] || fail "無かった保管場所を作った"
mv "$ROOT/inner/envelopes.away" "$ROOT/inner/envelopes"
ok "封の保管場所が無いと、捨てる命令を断った"

ID4="$(order "試験 三郎" "福岡県福岡市 $MARKER")"
bin/inner pull >/dev/null
kill "$LEDGER_PID"; wait "$LEDGER_PID" 2>/dev/null || true
if open_as "$ID4" tanaka >/dev/null 2>"$ROOT/down.err"; then fail "数えて記録する所が止まっているのに開いた"; fi
grep -q "数える所に届かない" "$ROOT/down.err" || fail "開かなかった理由が、数える所に届かないことではない: $(cat "$ROOT/down.err")"
ok "数えて記録する所が止まっていると、開かない"

(cd web && node interop/check-page.mjs "$KY_OUTER_URL") || fail "画面が読み込むファイルを取得できない"
no_plaintext "終わり"
echo
ok "通しの確認が全部通った"
