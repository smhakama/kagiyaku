#!/usr/bin/env bash
# 月をまたいで鍵を切り替え、期限が来た鍵を捨てる流れを、本物のプロセス 3 つ (外向き・数えて記録する所・内側) で通しで確かめる。
#
# 機械の時計は変えない。確認用のビルド (-tags fakeclock) でだけ効く環境変数で、見本のプログラムの時計を先へ進める
# (internal/clock)。ふつうのビルド (bin/) には、この仕組みは入らない。
#
# 検討中の見本であり、専門家の点検を受けていない。
# 使い方: sample/ の中で  scripts/e2e-keydrop.sh
set -euo pipefail
cd "$(dirname "$0")/.."

OUTER_PORT="${KY_OUTER_PORT:-8096}"
LEDGER_PORT="${KY_LEDGER_PORT:-8097}"
ROOT="var/e2e-keydrop"
BIN="bin/fakeclock"
DAYS=90
MARKER="keydrop-secret-banchi-$$"

fail() { echo "NG: $*" >&2; exit 1; }
ok() { echo "OK: $*"; }

rm -rf "$ROOT"
mkdir -p "$ROOT" "$BIN"
# 壊した版で、この確認が落ちることを見るときだけ、KY_KEYDROP_TAGS を空にして、ふつうのビルドで動かす。
go build -tags "${KY_KEYDROP_TAGS-fakeclock}" -o "$BIN/" ./cmd/...

KY_INNER_TOKEN="$(openssl rand -hex 16)"
KY_LEDGER_TOKEN="$(openssl rand -hex 16)"
export KY_INNER_TOKEN KY_LEDGER_TOKEN
export KY_OUTER_URL="http://127.0.0.1:${OUTER_PORT}"
export KY_LEDGER_URL="http://127.0.0.1:${LEDGER_PORT}"
export KY_INNER_DATA="$ROOT/inner"

PIDS=()
stop_servers() {
  for pid in "${PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  for pid in "${PIDS[@]}"; do wait "$pid" 2>/dev/null || true; done
  PIDS=()
}
# 途中で失敗して終わるときも、サーバーを止め、確認用の秘密鍵を残さない。
cleanup() { stop_servers; rm -rf "$ROOT/inner/keys"; }
trap cleanup EXIT

# 3 つのプロセスの時計を、同じ長さだけ進める。サーバーは止めて起こし直す (置き場と記録は引き継ぐ)。
set_clock() {
  stop_servers
  export KY_FAKE_CLOCK_ADD="$1"
  "$BIN/ledger" -addr "127.0.0.1:${LEDGER_PORT}" -file "$ROOT/ledger/ledger.jsonl" -staff-cap 20 >>"$ROOT/ledger.log" 2>&1 &
  PIDS+=("$!")
  "$BIN/outer" -addr "127.0.0.1:${OUTER_PORT}" -data "$ROOT/outer" -web web >>"$ROOT/outer.log" 2>&1 &
  PIDS+=("$!")
  local ready=0
  for _ in $(seq 1 50); do
    if curl -s -o /dev/null "$KY_OUTER_URL/api/pubkey" && curl -s -o /dev/null "$KY_LEDGER_URL/permit"; then ready=1; break; fi
    sleep 0.1
  done
  [ "$ready" = 1 ] || fail "サーバーが起動しない (ログ: $ROOT/outer.log $ROOT/ledger.log)"
  for pid in "${PIDS[@]}"; do
    kill -0 "$pid" 2>/dev/null || fail "起こしたサーバーが止まっている。ポートが使われていないかを確かめる"
  done
}

# 今から、決めた日の正午までの長さを、時間で返す (切り上げ)。
hours_until() { echo "$(( ($(date -d "$1" +%s) - $(date +%s) + 3599) / 3600 ))h"; }

inner() { "$BIN/inner" "$@" 2>>"$ROOT/inner.err"; }
order() { (cd web && node interop/order.mjs "$KY_OUTER_URL" "$1" "$2"); }
as_shipping() { inner "$1" -order "$2" -actor sato -role shipping -reason "今日の出荷" -ref "ship-keydrop"; }
key_file() { echo "$ROOT/inner/keys/$1.json"; }
# 鍵を捨てる命令を動かし、出力を DROP に入れる。捨てた鍵の数が、期待と違えば失敗にする。
drop_keys() {
  DROP="$(inner drop-keys -yes -days "$DAYS")" || fail "鍵を調べられない ($1): $(tail -3 "$ROOT/inner.err")"
  grep -q "捨てた鍵: $2 個" <<<"$DROP" || fail "捨てた鍵の数が $2 個でない ($1): $DROP"
}

THIS_MONTH="$(date +%Y%m)"
FIRST_DAY="$(date +%Y-%m-01)"
NEXT_MONTH="$(date -d "$FIRST_DAY +1 month" +%Y%m)"
ORDER0="order-$THIS_MONTH"; SHIP0="ship-$THIS_MONTH"; ORDER1="order-$NEXT_MONTH"; SHIP1="ship-$NEXT_MONTH"

# --- 今月: 注文 2 件。1 件だけ発送する ---
set_clock ""
inner rotate >/dev/null
[ -f "$(key_file "$ORDER0")" ] || fail "前提: 今月の注文用の鍵 ($ORDER0) が無い"
ID_A="$(order "試験 太郎" "東京都千代田区 $MARKER-A")"
ID_B="$(order "試験 花子" "大阪府大阪市 $MARKER-B")"
inner pull | grep -q "保管した: 2 件" || fail "内側が封を取れない"
cp "$ROOT/inner/envelopes/$ID_A.json" "$ROOT/copy-before-ship.json"
grep -q "\"key_id\":\"$ORDER0\"" "$ROOT/copy-before-ship.json" || fail "前提: 発送の前の封が、今月の注文用の鍵の封ではない"
as_shipping ship "$ID_A" | grep -q "$MARKER-A" || fail "発送できない"
cp "$ROOT/inner/envelopes/$ID_A.json" "$ROOT/copy-after-ship.json"
grep -q "\"key_id\":\"$SHIP0\"" "$ROOT/copy-after-ship.json" || fail "前提: 発送の後の封が、今月の発送用の鍵の封ではない"
drop_keys "今月" 0
ok "今月: 注文 2 件を取り込み、1 件を発送した。捨てる命令を出しても、鍵は 1 つも捨てなかった"

# --- 翌月の 2 日: 鍵を切り替える。未発送の注文があるうちは、前の月の注文用の鍵を残す ---
set_clock "$(hours_until "$FIRST_DAY +1 month +1 day 12:00")"
drop_keys "翌月、未発送あり" 0
grep -q "^残す: $ORDER0 (未発送の注文がある" <<<"$DROP" || fail "未発送の注文があるのに、残す理由が違う: $DROP"
[ -f "$(key_file "$ORDER1")" ] || fail "月が変わったのに、新しい月の注文用の鍵 ($ORDER1) を作っていない"
curl -s "$KY_OUTER_URL/api/pubkey" | grep -q "\"key_id\":\"$ORDER1\"" || fail "新しい月の公開鍵を、外向きのサーバーへ届けていない"
ok "翌月: 新しい月の鍵 ($ORDER1) に切り替えた。未発送の注文があるので、前の月の注文用の鍵は残した"

as_shipping ship "$ID_B" | grep -q "$MARKER-B" || fail "前の月の注文を、翌月に発送できない"
grep -q "\"key_id\":\"$SHIP1\"" "$ROOT/inner/envelopes/$ID_B.json" || fail "翌月の発送なのに、翌月の発送用の鍵で封をし直していない"
# 前提: 捨てる前は、発送の前に取った封の写しが開く。これが開かなければ、後の「開かない」に意味が無い。
cp "$ROOT/copy-before-ship.json" "$ROOT/inner/envelopes/$ID_A.json"
as_shipping open "$ID_A" | grep -q "$MARKER-A" || fail "前提: 注文用の鍵を捨てる前なのに、発送の前の封の写しが開かない"
drop_keys "翌月、発送の前の写しを保管場所に戻した状態" 0   # 注文用の鍵の封が 1 件あるので、残す
grep -q "^残す: $ORDER0 (未発送の注文がある" <<<"$DROP" || fail "注文用の鍵の封が残っているのに、残す理由が違う: $DROP"
cp "$ROOT/copy-after-ship.json" "$ROOT/inner/envelopes/$ID_A.json"
drop_keys "翌月、全部発送した後" 1
grep -q "^捨ててよい: $ORDER0 " <<<"$DROP" || fail "捨てた鍵が、前の月の注文用の鍵ではない: $DROP"
[ ! -e "$(key_file "$ORDER0")" ] || fail "捨てたはずの鍵のファイルが残っている"
[ -f "$(key_file "$SHIP0")" ] || fail "期限の前の発送用の鍵 ($SHIP0) を捨てた"
grep -q "^残す: $SHIP0 (発送の月の末日から $DAYS 日が過ぎていない" <<<"$DROP" || fail "発送用の鍵を残す理由が違う: $DROP"
cp "$ROOT/copy-before-ship.json" "$ROOT/inner/envelopes/$ID_A.json"
if as_shipping open "$ID_A" >"$ROOT/opened-after-drop.out"; then fail "注文用の鍵を捨てた後なのに、発送の前の封の写しが開いた"; fi
tail -1 "$ROOT/inner.err" | grep -q "その鍵は捨ててある: $ORDER0" || fail "開かなかった理由が、鍵を捨てたことではない: $(tail -1 "$ROOT/inner.err")"
grep -q "$MARKER" "$ROOT/opened-after-drop.out" && fail "開けなかったのに、届け先が出ている"
cp "$ROOT/copy-after-ship.json" "$ROOT/inner/envelopes/$ID_A.json"
as_shipping open "$ID_A" | grep -q "$MARKER-A" || fail "発送用の鍵は残っているのに、発送の後の封が開かない"
ok "翌月: 全部発送した後に、前の月の注文用の鍵 ($ORDER0) を捨てた。発送の前に取った封の写しは、捨てる前は開き、捨てた後は開かなかった"

# --- 発送の月の末日から 90 日を過ぎた日: 発送用の鍵を捨てる ---
set_clock "$(hours_until "$FIRST_DAY +1 month +$((DAYS + 1)) days 12:00")"
drop_keys "期限の後" 2
grep -q "^捨ててよい: $SHIP0 (発送の月の末日から $DAYS 日が過ぎた" <<<"$DROP" || fail "期限が過ぎた発送用の鍵を、捨てると決めていない: $DROP"
grep -q "^捨ててよい: $ORDER1 " <<<"$DROP" || fail "注文が 1 件も無かった月の注文用の鍵を、捨てると決めていない: $DROP"
[ ! -e "$(key_file "$SHIP0")" ] || fail "捨てたはずの発送用の鍵のファイルが残っている"
[ -f "$(key_file "$SHIP1")" ] || fail "期限の前の発送用の鍵 ($SHIP1) を捨てた"
if as_shipping open "$ID_A" >"$ROOT/opened-after-drop.out"; then fail "発送用の鍵を捨てた後なのに、その鍵の封が開いた"; fi
tail -1 "$ROOT/inner.err" | grep -q "その鍵は捨ててある: $SHIP0" || fail "開かなかった理由が、鍵を捨てたことではない: $(tail -1 "$ROOT/inner.err")"
grep -q "$MARKER" "$ROOT/opened-after-drop.out" && fail "開けなかったのに、届け先が出ている"
as_shipping open "$ID_B" | grep -q "$MARKER-B" || fail "期限の前の発送用の鍵の封まで、開かなくなった"
[ "$(grep -c '"key_id"' "$ROOT/inner/keys/destroyed.jsonl")" = 3 ] || fail "捨てた記録が 3 件でない"
ok "期限の後: 発送用の鍵 ($SHIP0) を捨てた。その鍵の封は開かず、期限の前の鍵 ($SHIP1) の封は開いた。捨てた記録は 3 件"

# 置き場・ログ・記録・内側のエラーの出力のどこにも、届け先に入れた目印が無いことを確かめる (base64 から戻した中身までは調べない。それは e2e.sh が見る)。
# grep が「見つからない」(終了コード 1) を返したときだけ、平文なしと見る。調べられなかったとき (2 以上) は失敗にする。
RC=0
grep -rq "$MARKER" "$ROOT/outer" "$ROOT/inner/envelopes" "$ROOT/ledger" "$ROOT"/*.log "$ROOT/inner.err" || RC=$?
[ "$RC" != 0 ] || fail "置き場・ログ・記録・内側のエラーの出力のどこかに、届け先の平文がある"
[ "$RC" = 1 ] || fail "置き場・ログ・記録を調べられなかった (grep の終了コード $RC)"
echo
ok "月をまたいで鍵を捨てる確認が全部通った"
