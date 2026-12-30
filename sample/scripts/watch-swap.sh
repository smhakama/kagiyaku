#!/usr/bin/env bash
# 見守りの確認用: 外向きのサーバーを取られたと見立てて、配る画面や公開鍵を差し替える。
# 人の鍵と内側の署名の鍵は、取られていないと見立てる (一覧は、作り直さない)。
# 差し替えるのは、見本の置き場 (var/…) の中だけである。web/ は変えない。
#
# 使い方: sample/ の中で  scripts/watch-swap.sh <置き場> <all|html|vendor|pubkey|nolist|redirect|pubkey-page|stall|slow-html|hang-html|cut-html|cut-app|twoface|noconfig|drip-list|drip-pubkey|refresh-html|refresh-late|off>
#   all     画面を丸ごと差し替える (index.html と app.js が別物になる) + 公開鍵を、攻撃する側の鍵に替える。
#           画面に入れる検査は、差し替えた画面から外す (画面を替える者は、検査も外せる)
#   html    画面の頭 (index.html) だけを書き換える
#   vendor  外の部品 (HPKE) の 1 ファイルだけを書き換える
#   pubkey  公開鍵だけを替える
#   nolist  プログラムの一覧を配らなくする
#   redirect・pubkey-page・stall・slow-html・hang-html・cut-html・cut-app・twoface・noconfig・drip-list・drip-pubkey・refresh-html・refresh-late
#           ファイルの差し替えでは作れない動き (scripts/taken-outer.mjs)。KY_WATCH_TAKEN=1 で起こしたときだけ使える
#   off     元に戻す (公開鍵は、内側が届け直す)
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT="${1:-}"; MODE="${2:-}"
[ -n "$ROOT" ] && [ -d "$ROOT/outer" ] && [ -L "$ROOT/web-current" ] || { echo "NG: 置き場が無い。先に scripts/run-watch.sh を起こす" >&2; exit 1; }

swapped_dir() { # 差し替え用の画面の置き場を作り直す
  rm -rf "$ROOT/web-swapped"
  mkdir -p "$ROOT/web-swapped/node_modules"
  cp web/index.html web/app.js web/seal.mjs web/style.css web/watch.mjs web/watch-verify.mjs "$ROOT/web-swapped/"
  cp -r web/node_modules/@hpke "$ROOT/web-swapped/node_modules/"
}
swap_pubkey() { # 鍵の名前はそのままに、中身だけを別の鍵に替える
  local key
  key="$(openssl rand -base64 32)"
  sed -i "s|\"public_key\":\"[^\"]*\"|\"public_key\":\"${key}\"|" "$ROOT/outer/pubkey.json"
}

case "$MODE" in
  all)
    swapped_dir
    # 見立て: 封をする前の中身を、別の所へ送る処理が入った画面。見本では、目印の文字を足すだけにする。
    sed -i 's#<h1>注文の見本</h1>#<h1>注文の見本</h1><!-- swapped -->#' "$ROOT/web-swapped/index.html"
    printf '\n// swapped\n' >>"$ROOT/web-swapped/app.js"
    # 画面を丸ごと替える者は、画面に入れる検査も外す。外していなければ、検査が自分で気づいたように見えてしまう。
    sed -i 's#^import watchConfig from "/watch-config.mjs";$#const watchConfig = null;#' "$ROOT/web-swapped/app.js"
    grep -q '^const watchConfig = null;$' "$ROOT/web-swapped/app.js" || { echo "NG: 差し替えた画面から、検査を外せなかった" >&2; exit 1; }
    ln -sfn "$(realpath "$ROOT/web-swapped")" "$ROOT/web-current"
    swap_pubkey ;;
  html)
    swapped_dir
    sed -i 's#<h1>注文の見本</h1>#<h1>注文の見本</h1><!-- swapped -->#' "$ROOT/web-swapped/index.html"
    ln -sfn "$(realpath "$ROOT/web-swapped")" "$ROOT/web-current" ;;
  vendor)
    swapped_dir
    printf '\n// swapped\n' >>"$ROOT/web-swapped/node_modules/@hpke/core/esm/mod.js"
    ln -sfn "$(realpath "$ROOT/web-swapped")" "$ROOT/web-current" ;;
  pubkey)
    swap_pubkey ;;
  nolist)
    mv "$ROOT/outer/watch/programs.json" "$ROOT/outer/watch/programs.json.off" ;;
  redirect|pubkey-page|stall|slow-html|hang-html|cut-html|cut-app|twoface|noconfig|drip-list|drip-pubkey|refresh-html|refresh-late)
    [ -f "$ROOT/taken-outer.log" ] || { echo "NG: 乗っ取られた外向きの役が動いていない。KY_WATCH_TAKEN=1 scripts/run-watch.sh で起こす" >&2; exit 1; }
    printf '%s\n' "$MODE" >"$ROOT/taken-mode" ;;
  off)
    rm -f "$ROOT/taken-mode"
    ln -sfn "$(pwd)/web" "$ROOT/web-current"
    if [ -f "$ROOT/outer/watch/programs.json.off" ]; then mv "$ROOT/outer/watch/programs.json.off" "$ROOT/outer/watch/programs.json"; fi
    if [ -f "$ROOT/session" ]; then
      # shellcheck disable=SC1091
      . "$ROOT/session"
    fi
    bin/inner rotate >/dev/null ;;
  *) echo "NG: 使い方: scripts/watch-swap.sh <置き場> <all|html|vendor|pubkey|nolist|redirect|pubkey-page|stall|slow-html|hang-html|cut-html|cut-app|twoface|noconfig|drip-list|drip-pubkey|refresh-html|refresh-late|off>" >&2; exit 1 ;;
esac
echo "差し替え: $MODE"
