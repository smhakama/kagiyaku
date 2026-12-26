#!/usr/bin/env bash
# 守りの 1 行を消した版を作り、試験がそれを見つけるかを確かめる。
# 見つけない試験は飾りである (docs/research/lessons-from-prior-project.md §3)。
#
# コードの写しを作ってから壊すので、元のコードは変えない。
# 使い方: sample/ の中で  scripts/mutation-check.sh
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
SRC="$(pwd)"
# 作業用の場所を作れなければ、何も消さずに終わる。
WORK="$(mktemp -d)" || exit 1
[ -n "$WORK" ] && [ -d "$WORK" ] || exit 1
trap 'rm -rf "$WORK"' EXIT

# 名前|ファイル|壊し方|引数
#   if  : 「// 守り:名前」の付いた if の条件を、いつも成り立たない形にする
#   del : 「// 守り:名前」の付いた行を消す
#   sed : 引数の sed の式をそのまま当てる
MUTATIONS=(
  "記録の鎖|internal/ledger/ledger.go|if|"
  "上限|internal/ledger/ledger.go|if|"
  "数える所の合言葉|internal/ledger/http.go|if|"
  "担当者ごとに数える|internal/ledger/ledger.go|sed|s/return day + \"|\" + req.Actor/return day/"
  "書けなければ許可しない|internal/ledger/ledger.go|if|"
  "記録の行の形|internal/ledger/ledger.go|if|"
  "二度受けない|internal/innerstore/innerstore.go|sed|s/os.Link(tmpName, s.path(env.OrderID))/os.Rename(tmpName, s.path(env.OrderID))/"
  "保管場所の外を読まない|internal/innerstore/innerstore.go|if|"
  "後ろの余り|internal/inputcheck/inputcheck.go|if|"
  "見えない文字|internal/inputcheck/inputcheck.go|if|"
  "記録が先|internal/opener/opener.go|if|"
  "中身の注文番号|internal/opener/opener.go|if|"
  "中身を信用しない|internal/opener/opener.go|if|"
  "封と注文の結び付け|internal/envelope/envelope.go|sed|s/Version, purpose, keyID, orderID), nil/Version, purpose, keyID, \"x\"), nil/"
  "封と注文の番号|internal/outer/outer.go|if|"
  "番号の発行|internal/outer/outer.go|if|"
  "内側の合言葉|internal/outer/outer.go|if|"
  "注文の番号の形|internal/outer/outer.go|if|"
  "状態と金額だけ見せる|internal/outer/outer.go|sed|s/writeJSON(w, http.StatusOK, OrderView{OrderID: order.OrderID, Status: order.Status, Amount: order.Amount})/writeJSON(w, http.StatusOK, order)/"
  "取り終えた封を消す|internal/outer/outer.go|del|"
  "外向きを信用しない|internal/puller/puller.go|if|"
  "読めない封があれば消させない|internal/puller/puller.go|if|"
  "保管した封の形|internal/innerstore/innerstore.go|if|"
  "返事の照合|internal/ledger/http.go|if|"
  "許可の求めは回送に従わない|internal/ledger/http.go|sed|s#return http.ErrUseLastResponse }, // 守り:許可の求めは回送に従わない#return nil },#"
  "取り込みは回送に従わない|internal/puller/puller.go|sed|s#return http.ErrUseLastResponse }, // 守り:取り込みは回送に従わない#return nil },#"
  "form の送信を止める|internal/outer/outer.go|sed|s# form-action 'none';##"
)

copy_source() {
  rm -rf "$WORK/sample"
  mkdir -p "$WORK/sample"
  (cd "$SRC" && tar cf - --exclude=./var --exclude=./bin --exclude=./web/node_modules .) | (cd "$WORK/sample" && tar xf -)
}

# 写しを作れなければ、壊す前のコードを試験して「見つけた」と数えてしまう。その場で終わる。
copy_or_stop() { copy_source || { echo "NG: コードの写しを作れない。" >&2; exit 1; }; }

copy_or_stop
if ! (cd "$WORK/sample" && go test -count=1 ./... >/dev/null 2>&1); then
  echo "NG: 壊す前の試験が通らない。先にそれを直す。" >&2
  exit 1
fi

found=0; missed=0; broken=0
for entry in "${MUTATIONS[@]}"; do
  IFS='|' read -r name file kind arg <<<"$entry"
  # sed の式の中の "|" は区切りと重なるので、4 つ目より後ろをつなぎ直す。
  arg="${entry#*|*|*|}"
  copy_or_stop
  target="$WORK/sample/$file"
  before="$(sha256sum "$target")"
  case "$kind" in
    if)  sed -i "s#^\([[:space:]]*\)if \(.*; \)\{0,1\}\(.*\) { // 守り:${name}\$#\1if \2(\3) \&\& false { // 守り:${name}#" "$target" ;;
    del) sed -i "\#// 守り:${name}\$#d" "$target" ;;
    sed) sed -i "$arg" "$target" ;;
  esac
  if [ "$before" = "$(sha256sum "$target")" ]; then
    echo "NG  $name: 壊せなかった (目印か式がコードと合っていない)"
    broken=$((broken + 1))
    continue
  fi
  # 壊した版がコンパイルできなければ、試験が見つけたことにならない。
  if ! (cd "$WORK/sample" && go vet ./... >/dev/null 2>&1); then
    echo "NG  $name: 壊した版がコンパイルできない (壊し方を直す)"
    broken=$((broken + 1))
    continue
  fi
  output="$(cd "$WORK/sample" && go test -count=1 ./... 2>&1)"
  failed="$(grep -E '^--- FAIL' <<<"$output" | head -3 | sed 's/^--- FAIL: \([^ ]*\).*/\1/' | paste -sd' ' -)"
  if [ -n "$failed" ]; then
    # 落ちた試験の名前を出す。関係のない理由で落ちていないかを、人が見て確かめられるようにする。
    echo "見つけた  $name  ← $failed"
    found=$((found + 1))
  elif grep -q '^FAIL' <<<"$output"; then
    echo "NG  $name: 試験が、試験の失敗でない理由で止まった"
    broken=$((broken + 1))
  else
    echo "見逃した  $name ($file)"
    missed=$((missed + 1))
  fi
done

echo
echo "壊した版: ${#MUTATIONS[@]} / 試験が見つけた: $found / 見逃した: $missed / 壊せなかった: $broken"
[ "$missed" -eq 0 ] && [ "$broken" -eq 0 ]
