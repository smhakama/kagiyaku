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
# 合言葉は export しない。プロセスを起こすときに、そのプロセスに要る分だけを渡す (as_* と、watch_start の中)。
watch_env() {
  # 呼んだ側の環境に合言葉が残っていると、作り直した値も、全部のプロセスに渡ってしまう (export の印は、代入し直しても残る)。先に消す。
  local stale
  for stale in $(compgen -v KY_ | grep TOKEN || true); do unset "$stale"; done
  KY_INNER_TOKEN="$(openssl rand -hex 16)"
  KY_HALT_TOKEN="$(openssl rand -hex 16)"
  KY_PATROL_TOKEN="$(openssl rand -hex 16)"
  KY_DESK_TOKEN="$(openssl rand -hex 16)"
  KY_RECEIVER_A_TOKEN="$(openssl rand -hex 16)"
  KY_RECEIVER_B_TOKEN="$(openssl rand -hex 16)"
  KY_RECEIVER_TOKENS="${KY_RECEIVER_A_TOKEN},${KY_RECEIVER_B_TOKEN}"
  export KY_OUTER_URL="http://127.0.0.1:${OUTER_PORT}"
  export KY_INNER_DATA="$ROOT/inner"
  # 店 = 顧客が開く宛先 (手前の入口)。一覧も、登録簿も、この文字列で店を指す。
  export KY_WATCH_SHOP="http://127.0.0.1:${FRONT_PORT}"
  RECEIVER_A_URL="http://127.0.0.1:${RECEIVER_A_PORT}"
  RECEIVER_B_URL="http://127.0.0.1:${RECEIVER_B_PORT}"
  DESK_URL="http://127.0.0.1:${DESK_PORT}"
  ROOT_KEY="$ROOT/human/root.key" # 人の鍵。設計では、ふだんつながっていない所に置く。見本は、同じ機械に置く。
}

# as_inner・as_desk_admin・as_patrol コマンド...: その役目の合言葉だけを足して、コマンドを動かす。
as_inner() { KY_INNER_TOKEN="$KY_INNER_TOKEN" "$@"; }
as_desk_admin() { KY_DESK_TOKEN="$KY_DESK_TOKEN" "$@"; }
as_patrol() { KY_PATROL_TOKEN="$KY_PATROL_TOKEN" "$@"; }

# started 名前 pid 渡した合言葉の名前...: 起こしたプロセスと、渡した合言葉を覚える (watch_env_check が見る)。
STARTED=()
started() { PIDS+=("$2"); STARTED+=("$*"); }

# watch_env_check: 起こした各プロセスの環境に、渡すと決めた合言葉のほかの合言葉が無いことを見る (/proc の無い機械では、失敗で止まる)。
watch_env_check() {
  local entry name pid allowed found var
  for entry in "${STARTED[@]}"; do
    read -r name pid allowed <<<"$entry"
    [ -r "/proc/$pid/environ" ] || fail "$name の環境を読めない (pid $pid)"
    found="$(tr '\0' '\n' <"/proc/$pid/environ" | sed -n 's/^\(KY_[A-Z_]*TOKEN[A-Z_]*\)=.*/\1/p' | sort | tr '\n' ' ')"
    for var in $found; do
      case " $allowed " in *" $var "*) ;; *) fail "$name に、要らない合言葉 $var が渡っている" ;; esac
    done
    for var in $allowed; do
      case " $found " in *" $var "*) ;; *) fail "$name に、合言葉 $var が渡っていない" ;; esac
    done
  done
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

  # 裏で起こすものは、関数を通さずに渡す (関数を通すと、$! が別のシェルを指す)。
  KY_INNER_TOKEN="$KY_INNER_TOKEN" "$bin/outer" -addr "127.0.0.1:${OUTER_PORT}" -data "$ROOT/outer" -web "$ROOT/web-current" >>"$ROOT/outer.log" 2>&1 9>&- &
  started outer "$!" KY_INNER_TOKEN
  local upstream="$KY_OUTER_URL"
  if [ "${KY_WATCH_TAKEN:-0}" = 1 ]; then
    # 手前の入口と外向きのあいだに、確認用の「乗っ取られた外向きの役」を入れる。ふだんは、そのまま通す。
    if port_in_use "$TAKEN_PORT"; then fail "ポート $TAKEN_PORT が使われている"; fi
    rm -f "$ROOT/taken-mode"
    node scripts/taken-outer.mjs "$TAKEN_PORT" "$KY_OUTER_URL" "$ROOT" >>"$ROOT/taken-outer.log" 2>&1 9>&- &
    started taken-outer "$!"
    upstream="http://127.0.0.1:${TAKEN_PORT}"
    wait_http "$upstream/api/pubkey" || fail "乗っ取られた外向きの役が起動しない (ログ: $ROOT/taken-outer.log)"
  fi
  KY_HALT_TOKEN="$KY_HALT_TOKEN" "$bin/front" -addr "127.0.0.1:${FRONT_PORT}" -outer "$upstream" -data "$ROOT/front" >>"$ROOT/front.log" 2>&1 9>&- &
  started front "$!" KY_HALT_TOKEN
  KY_RECEIVER_A_TOKEN="$KY_RECEIVER_A_TOKEN" "$bin/receiver" -addr "127.0.0.1:${RECEIVER_A_PORT}" -data "$ROOT/receiver-a" -token-env KY_RECEIVER_A_TOKEN >>"$ROOT/receiver-a.log" 2>&1 9>&- &
  RECEIVER_A_PID="$!"; started receiver-a "$RECEIVER_A_PID" KY_RECEIVER_A_TOKEN
  KY_RECEIVER_B_TOKEN="$KY_RECEIVER_B_TOKEN" "$bin/receiver" -addr "127.0.0.1:${RECEIVER_B_PORT}" -data "$ROOT/receiver-b" -token-env KY_RECEIVER_B_TOKEN >>"$ROOT/receiver-b.log" 2>&1 9>&- &
  started receiver-b "$!" KY_RECEIVER_B_TOKEN
  wait_http "$KY_OUTER_URL/api/pubkey" && wait_http "$KY_WATCH_SHOP/api/pubkey" && wait_http "$RECEIVER_A_URL/reports" && wait_http "$RECEIVER_B_URL/reports" \
    || fail "サーバーが起動しない (ログ: $ROOT/*.log)"

  # 人の鍵と、内側の署名の鍵を (無ければ) 作る。人の鍵で、内側の鍵を期限つきで認める。
  [ -f "$ROOT_KEY" ] || "$bin/watchsign" keygen -key "$ROOT_KEY" >/dev/null
  mkdir -p "$KY_INNER_DATA/watch"
  if [ ! -f "$KY_INNER_DATA/watch/inner-sign.pub" ]; then
    as_inner "$bin/inner" watch-key >"$KY_INNER_DATA/watch/inner-sign.pub.tmp"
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
  as_inner "$bin/inner" rotate

  KY_RECEIVER_TOKENS="$KY_RECEIVER_TOKENS" KY_HALT_TOKEN="$KY_HALT_TOKEN" KY_PATROL_TOKEN="$KY_PATROL_TOKEN" KY_DESK_TOKEN="$KY_DESK_TOKEN" \
    "$bin/watchdesk" run -addr "127.0.0.1:${DESK_PORT}" -data "$ROOT/watchdesk" -front "$KY_WATCH_SHOP" \
    -receivers "${RECEIVER_A_URL},${RECEIVER_B_URL}" -interval "${KY_DESK_INTERVAL:-1s}" >>"$ROOT/watchdesk.log" 2>&1 9>&- &
  started watchdesk "$!" KY_DESK_TOKEN KY_HALT_TOKEN KY_PATROL_TOKEN KY_RECEIVER_TOKENS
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
