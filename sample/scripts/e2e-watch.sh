#!/usr/bin/env bash
# 見守りの流れを、本物のプロセス (外向き・手前の入口・受け口 2 つ・机・内側) で通しで確かめる。開発機用。
#
# **この確認は、拡張を通らない。** 開発機には Firefox が無いので、顧客の端末の知らせは手で入れ、
# 店の端末の見回りは、代わりの道具 (scripts/patrol-standin.mjs。拡張と同じ部品で比べるが、ブラウザではない) で行う。
# 「丸ごとのすり替えに、拡張が気づく」ことは、Firefox のある側で別に確かめる (docs/research/verification/)。
#
# 検討中の見本であり、専門家の点検を受けていない。
# 使い方: sample/ の中で  scripts/e2e-watch.sh
set -euo pipefail
cd "$(dirname "$0")/.."

ROOT="var/e2e-watch"
fail() { echo "NG: $*" >&2; exit 1; }
ok() { echo "OK: $*"; }

[ -d web/node_modules/@hpke/core ] || fail "ブラウザ側の部品が無い。先に (cd web && npm install --ignore-scripts) を行う"
# shellcheck source=scripts/watch-lib.sh
. scripts/watch-lib.sh

umask 077
rm -rf "$ROOT"
mkdir -p "$ROOT" bin
go build -o bin/ ./cmd/...
# 月の切り替えの確認にだけ、時計を進められる確認用のビルドの inner を使う。
go build -tags fakeclock -o bin/fakeclock/ ./cmd/inner

PIDS=()
cleanup() {
  for pid in "${PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  rm -rf "$ROOT/inner/keys" "$ROOT/inner/watch/inner-sign.key" "$ROOT/human" "$ROOT/ext/store/store-terminal.json"
}
trap cleanup EXIT

watch_env
# 確認用の「乗っ取られた外向きの役」を、あいだに入れて起こす (ふだんは、そのまま通す。6c で使う)。
KY_WATCH_TAKEN=1 KY_DESK_INTERVAL=300ms watch_start bin
REGISTRY="$ROOT/ext/customer/registry.json"
# 起こした各プロセスに、その役目の合言葉だけが渡っていることを見る。
watch_env_check
echo "OK: 起こした各プロセスの環境に、その役目のほかの合言葉は無い"
N=0

state() { as_desk_admin bin/watchdesk state -url "$DESK_URL"; }
field() { state | sed -n "s/.*\"$1\":\([a-z0-9]*\).*/\1/p"; } # 状態の中の、真偽か数の項目を 1 つ取る
expect() { # expect 項目 値 説明
  local got; got="$(field "$1")"
  [ "$got" = "$2" ] || fail "$3 ($1 が $got。$2 のはず。状態: $(state))"
}
front_status() { curl -s -o /dev/null -w '%{http_code}' "$KY_WATCH_SHOP$1"; }
patrol() { as_patrol node scripts/patrol-standin.mjs "$KY_WATCH_SHOP" "$REGISTRY" "$DESK_URL" "$@"; }
report() { # report 受け口の URL...: 顧客の端末の拡張が送る形の知らせを、手で入れる
  N=$((N + 1))
  local body url
  body="$(printf '{"id":"%032x","shop":"%s","kind":"mismatch","path":"/app.js","sha256":"%064d","list_version":1,"at":"2026-12-29T00:00:00Z"}' "$N" "$KY_WATCH_SHOP" 0)"
  for url in "$@"; do
    [ "$(curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d "$body" "$url/reports")" = 204 ] || fail "受け口 $url が知らせを受けなかった"
  done
}
wait_field() { # wait_field 項目 値: 机が受け口から取ってくるのを待つ
  for _ in $(seq 1 50); do
    if [ "$(field "$1")" = "$2" ]; then return 0; fi
    sleep 0.1
  done
  fail "$1 が $2 にならない (状態: $(state))"
}
resume() {
  as_inner scripts/watch-swap.sh "$ROOT" off >/dev/null
  as_desk_admin bin/watchdesk resume -url "$DESK_URL" -yes >/dev/null
  expect halted false "再開できていない"
  [ "$(front_status /)" = 200 ] || fail "再開の後も、手前の入口が通さない"
}
expect_halt() { # expect_halt 説明 見つけるはずの種類: 見回りの代わりを 1 回動かし、止まることを見る
  local out; out="$(patrol "${@:3}")"
  grep -q '"ok":false' <<<"$out" || fail "$1: 見回りが食い違いを見つけなかった ($out)"
  grep -q "\"$2\"" <<<"$out" || fail "$1: 食い違いの種類が $2 でない ($out)"
  expect halted true "$1: 受付が止まっていない"
  expect front_halted true "$1: 手前の入口に、止める操作が届いていない"
  [ "$(front_status /)" = 503 ] || fail "$1: 手前の入口が、まだ通している"
  [ "$(front_status /api/pubkey)" = 503 ] || fail "$1: 手前の入口が、公開鍵をまだ配っている"
  if as_inner bin/inner pull >"$ROOT/pull.out" 2>&1; then fail "$1: 止めた後に、内側が封を取りに行った"; fi
  grep -q "受付を止めている" "$ROOT/pull.out" || fail "$1: 内側が、別の理由で止まった ($(cat "$ROOT/pull.out"))"
  ok "$1 → 見回りが見つけ ($2)、受付が止まった (手前の入口 503・内側は取りに行かない)"
}

# --- 1. すり替えていないときは、止まらない ---
[ "$(front_status /)" = 200 ] || fail "手前の入口から画面が出ない"
[ "$(front_status /inner/pending)" = 404 ] || fail "手前の入口が、内側の口を通している"
out="$(patrol)"
grep -q '"ok":true' <<<"$out" || fail "すり替えていないのに、見回りが食い違いを見つけた ($out)"
(cd web && node interop/order.mjs "$KY_WATCH_SHOP" "e2e-watch-shimei" "e2e-watch-banchi") >/dev/null || fail "手前の入口を通して、注文を送れない"
as_inner bin/inner pull >"$ROOT/pull.out" 2>&1 || fail "内側が封を取りに行けない ($(cat "$ROOT/pull.out"))"
grep -q "保管した: 1 件" "$ROOT/pull.out" || fail "注文の封を保管していない"
expect halted false "すり替えていないのに、止まった"
expect patrols_ok 1 "正しい見回りを数えていない"
ok "すり替えていないとき: 見回りは合い ($out)、注文が通り、受付は止まらない"

# --- 2. 月の鍵の切り替えをはさんでも、止まらない ---
before="$(curl -s "$KY_OUTER_URL/api/pubkey")"
KY_FAKE_CLOCK_ADD=840h as_inner bin/fakeclock/inner rotate >"$ROOT/rotate.out" 2>&1 || fail "先の月の鍵に切り替えられない ($(cat "$ROOT/rotate.out"))"
after="$(curl -s "$KY_OUTER_URL/api/pubkey")"
[ "$before" != "$after" ] || fail "前提: 月を進めたのに、公開鍵が替わっていない"
out="$(patrol)"
grep -q '"ok":true' <<<"$out" || fail "月の鍵を切り替えたら、見回りが食い違いを見つけた ($out)"
expect halted false "月の鍵を切り替えたら、止まった"
ok "月の鍵の切り替え (内側が、新しい公開鍵の一覧に署名して届けた) をはさんでも、止まらない"
as_inner scripts/watch-swap.sh "$ROOT" off >/dev/null # 今月の鍵に戻す

# --- 3. 嘘の知らせだけでは、止まらない ---
for _ in 1 2 3 4 5; do report "$RECEIVER_A_URL" "$RECEIVER_B_URL"; done
wait_field reports 5
expect pending true "知らせを受けたのに、見直しに入っていない"
patrol >/dev/null; patrol >/dev/null
expect escalations 0 "正しい見回り 2 回で、見直しを終えた"
patrol >/dev/null
expect escalations 1 "正しい見回りが 3 回つづいたのに、係に回していない"
expect halted false "嘘の知らせで、受付が止まった"
[ "$(front_status /)" = 200 ] || fail "嘘の知らせで、手前の入口が止まった"
ok "嘘の知らせ 5 件 (受け口 2 つに届き、重なりを除いて 5 件) → 見直し 3 回とも合う → 止めずに、係に回した"

# --- 4. 受け口を 1 つ落とす → 丸ごとのすり替え → 知らせ → 見直し → 受付を止める ---
kill "$RECEIVER_A_PID"; wait "$RECEIVER_A_PID" 2>/dev/null || true
scripts/watch-swap.sh "$ROOT" all >/dev/null
report "$RECEIVER_B_URL"
wait_field reports 6
expect pending true "残った受け口の知らせで、見直しに入っていない"
expect halted false "知らせだけで、止まった"
expect_halt "受け口を 1 つ落とした後の、丸ごとのすり替え" mismatch
grep -q '"type":"halt"' "$ROOT/watchdesk/events.jsonl" || fail "机の記録に、止めたことが無い"

# --- 5. 止めた後は、人が再開するまで止まったまま ---
# (止めている間の見回りは、手前の入口の「止めています」の画面を見るので、食い違いになる。
#  正しい見回りがつづいても再開しないことは、Go の試験 TestResumeOnlyByCommandAndPatrolDoesNotResume が見ている。)
as_inner scripts/watch-swap.sh "$ROOT" off >/dev/null
patrol >/dev/null; patrol >/dev/null
expect halted true "外向きを元に戻しただけで、受付が再開した"
if as_desk_admin bin/watchdesk resume -url "$DESK_URL" >/dev/null 2>&1; then fail "-yes なしで再開できた"; fi
[ "$(front_status /)" = 503 ] || fail "-yes なしの再開で、手前の入口が通した"
resume
ok "止めた後は、外向きを元に戻しても止まったまま。人の操作 (resume -yes) で再開した"

# --- 6. ほかの差し替えと、一覧の異常でも止まる (知らせが無くても、見回りから止める) ---
scripts/watch-swap.sh "$ROOT" html >/dev/null
expect_halt "画面の頭 (index.html) だけの書き換え" mismatch
resume
scripts/watch-swap.sh "$ROOT" vendor >/dev/null
expect_halt "外の部品 (HPKE) の 1 ファイルだけの書き換え" mismatch
resume
scripts/watch-swap.sh "$ROOT" pubkey >/dev/null
expect_halt "公開鍵だけのすり替え" pubkey
resume
scripts/watch-swap.sh "$ROOT" nolist >/dev/null
expect_halt "プログラムの一覧を配らない" list_invalid
resume
expect_halt "一覧の期限切れ (端末の時計を 400 日進めたと見立てる)" list_invalid --clock-add-days 400
resume

# --- 6b. 見回りが、つづけて終わらなければ止まる (ユーザーの決定 2026-12-29。終わらなかった見回りは、手で入れる) ---
incomplete() {
  [ "$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $KY_PATROL_TOKEN" -H 'Content-Type: application/json' \
    -d "{\"shop\":\"$KY_WATCH_SHOP\",\"at\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"ok\":false,\"incomplete\":true,\"checked\":1,\"list_version\":1,\"findings\":[]}" \
    "$DESK_URL/patrol")" = 204 ] || fail "机が、終わらなかった見回りを受けなかった"
}
sleep 1 # 手で入れる見回りの時刻は秒までなので、再開と同じ秒に入らないようにする (同じ秒だと、再開より前の見回りとして数えられない)
incomplete; incomplete
expect halted false "終わらなかった見回り 2 回で、止まった"
patrol >/dev/null; incomplete; incomplete
expect halted false "合った見回りをはさんだのに、つづきを数えた"
incomplete
expect halted true "終わらなかった見回りが 3 回つづいたのに、止まっていない"
[ "$(front_status /)" = 503 ] || fail "終わらない見回りで止めたのに、手前の入口が通している"
ok "終わらなかった見回り: 2 回では止まらず、合った見回りをはさむと数え直し、3 回つづくと受付が止まった"
resume

# --- 6b'. 再開より前に始まった見回りの食い違いでは、止まり直さない (止めている間の見回りは、「止めています」の画面を見ている) ---
sleep 1 # 見回りの時刻は秒までなので、再開と同じ秒に入らないようにする
stale_patrol() { # stale_patrol 始めた時刻: 食い違いの見回りを、手で入れる
  [ "$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $KY_PATROL_TOKEN" -H 'Content-Type: application/json' \
    -d "{\"shop\":\"$KY_WATCH_SHOP\",\"started\":\"$1\",\"at\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"ok\":false,\"checked\":1,\"list_version\":1,\"findings\":[{\"kind\":\"mismatch\",\"path\":\"/\",\"sha256\":\"$(printf '%064d' 0)\"}]}" \
    "$DESK_URL/patrol")" = 204 ] || fail "机が、手で入れた見回りを受けなかった"
}
# 見回りの代わりの道具が、始めた時刻を送っていることも見る (送らなくなると、机は、終わった時刻で比べる動きに戻る)。
grep -q '"type":"patrol".*"started":"20' "$ROOT/watchdesk/events.jsonl" || fail "見回りの記録に、始めた時刻が無い"
stale_patrol "$(date -u -d '5 minutes ago' +%Y-%m-%dT%H:%M:%SZ)" # 5 分かかった見回り (机が信じる長さの上限は 10 分)
expect halted false "再開より前に始まった見回りで、止まり直した"
expect patrols_stale 1 "再開より前に始まった見回りを、数えなかった回に入れていない"
stale_patrol "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
expect halted true "再開の後に始まった見回りの食い違いで、止まっていない"
ok "再開より前に始まった見回りの食い違いでは止まり直さず、再開の後に始まった見回りの食い違いでは止まった"
resume

# --- 6c. 画面に入れる検査 (web/watch.mjs。顧客の画面の代わりの道具で動かす。ブラウザではない) ---
page_check() { node scripts/page-check-standin.mjs "$KY_WATCH_SHOP"; }
reports_now() { field reports; }
out="$(page_check)"
[ "$out" = '{"config":true,"programs":{"ok":true,"reason":"","findings":[],"reported":0},"key":{"ok":true,"reason":"","findings":[],"reported":0}}' ] \
  || fail "すり替えていないのに、画面の検査が合わない ($out)"
before="$(reports_now)"
scripts/watch-swap.sh "$ROOT" pubkey >/dev/null
out="$(page_check)"
grep -q '"key":{"ok":false,"reason":"found","findings":\[{"kind":"pubkey","path":"/api/pubkey"' <<<"$out" || fail "公開鍵だけのすり替えに、画面の検査が気づかない ($out)"
grep -q '"programs":{"ok":true' <<<"$out" || fail "公開鍵だけのすり替えで、プログラムの検査が食い違った ($out)"
wait_field reports $((before + 1))
expect pending true "画面の検査の知らせで、見直しに入っていない"
expect halted false "画面の検査の知らせだけで、止まった"
expect_halt "公開鍵だけのすり替え (画面の検査が気づいて知らせ、残っている受け口を通って、机に 1 件として届いた)" pubkey
resume
scripts/watch-swap.sh "$ROOT" vendor >/dev/null
out="$(page_check)"
grep -q '"programs":{"ok":false,"reason":"found","findings":\[{"kind":"mismatch","path":"/vendor/@hpke/core/esm/mod.js"' <<<"$out" || fail "外の部品の書き換えに、画面の検査が気づかない ($out)"
scripts/watch-swap.sh "$ROOT" nolist >/dev/null
out="$(page_check)"
grep -q '"programs":{"ok":false,"reason":"unable","findings":\[{"kind":"list_invalid"' <<<"$out" || fail "一覧を配らないのに、画面の検査が終わった ($out)"
as_inner scripts/watch-swap.sh "$ROOT" off >/dev/null
ok "画面の検査: すり替えなしでは合い、公開鍵だけのすり替え・外の部品の書き換え・一覧を配らない、に気づいた (検査の設定をそのまま残した差し替え)"
# 画面の検査の弱み: 取り直しにだけ本物を返されると、見逃す。丸ごとの差し替えでは、検査ごと外される。
scripts/watch-swap.sh "$ROOT" twoface >/dev/null
swapped="$(curl -s -H 'Sec-Fetch-Dest: script' "$KY_WATCH_SHOP/vendor/@hpke/core/esm/mod.js" | grep -c 'taken ran' || true)"
[ "$swapped" = 1 ] || fail "前提: スクリプトとして読み込むときに、すり替えた部品が出ていない"
out="$(page_check)"
grep -q '"programs":{"ok":true' <<<"$out" || fail "取り直しにだけ本物を返す差し替えを、画面の検査が見つけた (弱みの説明と合わない: $out)"
scripts/watch-swap.sh "$ROOT" all >/dev/null
grep -q '^const watchConfig = null;$' <(curl -s "$KY_WATCH_SHOP/app.js") || fail "前提: 丸ごと差し替えた画面から、検査が外れていない"
as_inner scripts/watch-swap.sh "$ROOT" off >/dev/null
[ "$(field halted)" = false ] || resume
ok "画面の検査の弱み: 取り直しにだけ本物を返す差し替えは、見逃した。丸ごとの差し替えでは、検査が外れている (気づくのは拡張)"

# --- 6d. 一覧か公開鍵の返事を終わらせない相手に、見回りが待たされたままにならない (2026-12-30 の点検) ---
# 見回りの代わりの道具で見る (取りに行く 1 回の上限を、確認のために短くする)。拡張の側は、Firefox でしか見られない。
# 上限で切れた回は、食い違いでなく「終わらなかった見回り」として机に届く。3 回つづくと、受付が止まる。
slow_patrol() { # slow_patrol 説明: 上限を短くした見回りを 1 回動かし、「終わらなかった見回り」として届くことを見る
  local out; out="$(KY_PATROL_FETCH_MS=1500 patrol)"
  grep -q '"ok":false,"incomplete":true' <<<"$out" || fail "$1: 終わらなかった見回りとして届いていない ($out)"
  grep -q '"posted":204' <<<"$out" || fail "$1: 机が、見回りの結果を受けなかった ($out)"
}
for mode in drip-list drip-pubkey; do
  sleep 1 # 再開と同じ秒に入らないようにする
  scripts/watch-swap.sh "$ROOT" "$mode" >/dev/null
  slow_patrol "$mode"; slow_patrol "$mode"
  expect halted false "$mode: 終わらなかった見回り 2 回で、止まった"
  slow_patrol "$mode"
  expect halted true "$mode: 終わらなかった見回りが 3 回つづいたのに、止まっていない"
  resume
done
ok "一覧・公開鍵の返事を終わらせない形: 見回りは待たされたままにならず、終わらなかった見回りとして届き、3 回つづくと受付が止まった"

# --- 6e. 正しい本文に、読み込み直させる頭 (Refresh) を付けた形は、食い違いになる (2026-12-30 の点検) ---
# 頭は、一覧と比べられない。見回りの代わりの道具で見る (拡張の側は、Firefox でしか見られない)。
sleep 1 # 再開と同じ秒に入らないようにする
scripts/watch-swap.sh "$ROOT" refresh-late >/dev/null
expect_halt "正しい本文に、読み込み直させる頭を付けた形" not_listed
resume

# --- 7. 元に戻した後は、見回りが合う (差し替えを外せば、食い違いが出つづけないこと) ---
out="$(patrol)"
grep -q '"ok":true' <<<"$out" || fail "元に戻した後の見回りが合わない ($out)"

echo
echo "机の数: $(state)"
echo "通しの確認 (拡張を除いた部分) が通った。確認用の秘密鍵と合言葉は消した。"
