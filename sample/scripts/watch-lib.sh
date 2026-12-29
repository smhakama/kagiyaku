# 見守りの見本を起こす、共通の手順。scripts/run-watch.sh と scripts/e2e-watch.sh が読み込む (単独では動かさない)。
# 前提: sample/ の中にいて、ROOT と fail が決まっている。起こしたプロセスは PIDS に入れるので、呼ぶ側が止める。
#
# 検討中の見本であり、専門家の点検を受けていない。

OUTER_PORT="${KY_OUTER_PORT:-8096}"
FRONT_PORT="${KY_FRONT_PORT:-8098}"
RECEIVER_A_PORT="${KY_RECEIVER_A_PORT:-8099}"
RECEIVER_B_PORT="${KY_RECEIVER_B_PORT:-8100}"
DESK_PORT="${KY_DESK_PORT:-8101}"
TAKEN_PORT="${KY_TAKEN_PORT:-8102}" # 確認用の「乗っ取られた外向きの役」(KY_WATCH_TAKEN=1 のときだけ起こす)
RECEIVER_A_PID=""

port_in_use() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }

wait_http() { # wait_http URL: 返事が返るまで待つ (status は問わない)
  for _ in $(seq 1 50); do
    if curl -s -o /dev/null "$1"; then return 0; fi
    sleep 0.1
  done
  return 1
}

# 合言葉は、起こすたびに作る。役目ごとに別にする。
watch_env() {
  KY_INNER_TOKEN="$(openssl rand -hex 16)"
  KY_HALT_TOKEN="$(openssl rand -hex 16)"
  KY_PATROL_TOKEN="$(openssl rand -hex 16)"
  KY_DESK_TOKEN="$(openssl rand -hex 16)"
  KY_RECEIVER_A_TOKEN="$(openssl rand -hex 16)"
  KY_RECEIVER_B_TOKEN="$(openssl rand -hex 16)"
  KY_RECEIVER_TOKENS="${KY_RECEIVER_A_TOKEN},${KY_RECEIVER_B_TOKEN}"
  export KY_INNER_TOKEN KY_HALT_TOKEN KY_PATROL_TOKEN KY_DESK_TOKEN KY_RECEIVER_A_TOKEN KY_RECEIVER_B_TOKEN KY_RECEIVER_TOKENS
  export KY_OUTER_URL="http://127.0.0.1:${OUTER_PORT}"
  export KY_INNER_DATA="$ROOT/inner"
  # 店 = 顧客が開く宛先 (手前の入口)。一覧も、登録簿も、この文字列で店を指す。
  export KY_WATCH_SHOP="http://127.0.0.1:${FRONT_PORT}"
  RECEIVER_A_URL="http://127.0.0.1:${RECEIVER_A_PORT}"
  RECEIVER_B_URL="http://127.0.0.1:${RECEIVER_B_PORT}"
  DESK_URL="http://127.0.0.1:${DESK_PORT}"
  ROOT_KEY="$ROOT/human/root.key" # 人の鍵。設計では、ふだんつながっていない所に置く。見本は、同じ機械に置く。
}

# watch_start BIN: サーバーを起こし、鍵と一覧を用意する。
watch_start() {
  local bin="$1" port
  for port in "$OUTER_PORT" "$FRONT_PORT" "$RECEIVER_A_PORT" "$RECEIVER_B_PORT" "$DESK_PORT"; do
    if port_in_use "$port"; then fail "ポート $port が使われている"; fi
  done
  mkdir -p "$ROOT"
  # 外向きのサーバーは、この道しるべの先の画面を配る。すり替えの確認 (scripts/watch-swap.sh) は、道しるべを付け替える。
  ln -sfn "$(pwd)/web" "$ROOT/web-current"

  "$bin/outer" -addr "127.0.0.1:${OUTER_PORT}" -data "$ROOT/outer" -web "$ROOT/web-current" >>"$ROOT/outer.log" 2>&1 9>&- &
  PIDS+=("$!")
  local upstream="$KY_OUTER_URL"
  if [ "${KY_WATCH_TAKEN:-0}" = 1 ]; then
    # 手前の入口と外向きのあいだに、確認用の「乗っ取られた外向きの役」を入れる。ふだんは、そのまま通す。
    if port_in_use "$TAKEN_PORT"; then fail "ポート $TAKEN_PORT が使われている"; fi
    rm -f "$ROOT/taken-mode"
    node scripts/taken-outer.mjs "$TAKEN_PORT" "$KY_OUTER_URL" "$ROOT" >>"$ROOT/taken-outer.log" 2>&1 9>&- &
    PIDS+=("$!")
    upstream="http://127.0.0.1:${TAKEN_PORT}"
    wait_http "$upstream/api/pubkey" || fail "乗っ取られた外向きの役が起動しない (ログ: $ROOT/taken-outer.log)"
  fi
  "$bin/front" -addr "127.0.0.1:${FRONT_PORT}" -outer "$upstream" -data "$ROOT/front" >>"$ROOT/front.log" 2>&1 9>&- &
  PIDS+=("$!")
  "$bin/receiver" -addr "127.0.0.1:${RECEIVER_A_PORT}" -data "$ROOT/receiver-a" -token-env KY_RECEIVER_A_TOKEN >>"$ROOT/receiver-a.log" 2>&1 9>&- &
  RECEIVER_A_PID="$!"; PIDS+=("$RECEIVER_A_PID")
  "$bin/receiver" -addr "127.0.0.1:${RECEIVER_B_PORT}" -data "$ROOT/receiver-b" -token-env KY_RECEIVER_B_TOKEN >>"$ROOT/receiver-b.log" 2>&1 9>&- &
  PIDS+=("$!")
  wait_http "$KY_OUTER_URL/api/pubkey" && wait_http "$KY_WATCH_SHOP/api/pubkey" && wait_http "$RECEIVER_A_URL/reports" && wait_http "$RECEIVER_B_URL/reports" \
    || fail "サーバーが起動しない (ログ: $ROOT/*.log)"

  # 人の鍵と、内側の署名の鍵を (無ければ) 作る。人の鍵で、内側の鍵を期限つきで認める。
  [ -f "$ROOT_KEY" ] || "$bin/watchsign" keygen -key "$ROOT_KEY" >/dev/null
  mkdir -p "$KY_INNER_DATA/watch"
  if [ ! -f "$KY_INNER_DATA/watch/inner-sign.pub" ]; then
    "$bin/inner" watch-key >"$KY_INNER_DATA/watch/inner-sign.pub.tmp"
    mv "$KY_INNER_DATA/watch/inner-sign.pub.tmp" "$KY_INNER_DATA/watch/inner-sign.pub"
  fi
  "$bin/watchsign" endorse -key "$ROOT_KEY" -shop "$KY_WATCH_SHOP" -inner-pub "$(cat "$KY_INNER_DATA/watch/inner-sign.pub")" -days 60 \
    -out "$KY_INNER_DATA/watch/endorsement.json"
  # 人が、画面のファイルの一覧に署名して、外向きのサーバーの置き場に置く (画面の更新のときの手順の代わり)。
  # 画面に入れる検査の設定 (人の鍵の公開鍵と、受け口の宛先) も、プログラムの 1 つとして、一覧に載せる。
  "$bin/watchsign" page-config -key "$ROOT_KEY" -receivers "${RECEIVER_A_URL},${RECEIVER_B_URL}" -out "$ROOT/outer/watch/page-config.json"
  "$bin/watchsign" programs -key "$ROOT_KEY" -web web -shop "$KY_WATCH_SHOP" -version 1 -days 30 -out "$ROOT/outer/watch/programs.json" \
    -page-config "$ROOT/outer/watch/page-config.json"
  # 内側が、今月の鍵を作り、公開鍵と、署名した公開鍵の一覧を届ける。
  "$bin/inner" rotate

  "$bin/watchdesk" run -addr "127.0.0.1:${DESK_PORT}" -data "$ROOT/watchdesk" -front "$KY_WATCH_SHOP" \
    -receivers "${RECEIVER_A_URL},${RECEIVER_B_URL}" -interval "${KY_DESK_INTERVAL:-1s}" >>"$ROOT/watchdesk.log" 2>&1 9>&- &
  PIDS+=("$!")
  wait_http "$DESK_URL/state" || fail "見守りの机が起動しない (ログ: $ROOT/watchdesk.log)"

  # 拡張に読み込ませる置き場を 2 つ作る。登録簿は、手元のファイルで代える (店の公開鍵と、受け口の宛先)。
  #   ext/customer = 顧客の端末用。ext/store = 店の端末用 (見回りをして、結果を机に届ける。合言葉が入る)。
  rm -rf "$ROOT/ext"
  mkdir -p "$ROOT/ext/customer" "$ROOT/ext/store"
  local kind
  for kind in customer store; do
    (cd extension && tar cf - --exclude=./test .) | (cd "$ROOT/ext/$kind" && tar xf -)
    "$bin/watchsign" registry -key "$ROOT_KEY" -shop "$KY_WATCH_SHOP" -receivers "${RECEIVER_A_URL},${RECEIVER_B_URL}" -out "$ROOT/ext/$kind/registry.json"
  done
  printf '{"shop":"%s","desk_url":"%s","patrol_token":"%s","interval_seconds":%s}\n' \
    "$KY_WATCH_SHOP" "$DESK_URL" "$KY_PATROL_TOKEN" "${KY_PATROL_INTERVAL:-10}" >"$ROOT/ext/store/store-terminal.json"
}
