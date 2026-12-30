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
  '鍵の名前の形|internal/keyring/keyring.go|sed|s/`^(order/`(order/'
  "捨てた鍵を使わない|internal/keyring/keyring.go|if|"
  "鍵の名前の一致|internal/keyring/keyring.go|if|"
  "今月の鍵を捨てない|internal/keyring/keyring.go|if|"
  "鍵のファイルを消す|internal/keyring/keyring.go|sed|s#os.Remove(r.path(name)); err != nil { // 守り#error(nil); err != nil { // 守り#"
  "置き換える相手|internal/innerstore/innerstore.go|if|"
  "保管場所が無ければ開かない|internal/innerstore/innerstore.go|if|"
  "保管場所の書きかけだけを消す|internal/innerstore/innerstore.go|if|"
  "置き場の書きかけだけを消す|internal/outer/outer.go|if|"
  "読めない封を飛ばさない|internal/innerstore/innerstore.go|sed|s#return nil, fmt.Errorf(\"innerstore: 封 %q を読めない: %w\", id, err)#continue#"
  "期限を延ばさない|internal/opener/opener.go|if|"
  "し直せなければ渡さない|internal/opener/opener.go|if|"
  "封を置き換える|internal/opener/opener.go|sed|s#return o.store.Replace(got.env, next)#_ = next; return nil#"
  "外向きに残った封|internal/keydrop/keydrop.go|if|"
  "期限の前|internal/keydrop/keydrop.go|if|"
  "確かめられなければ捨てない|internal/keydrop/keydrop.go|if|"
  "未発送の注文|internal/keydrop/keydrop.go|if|"
  "日数を末日から数える|internal/keyring/keyring.go|sed|s/month.AddDate(0, 1, days)/month.AddDate(0, 0, days)/"
  "記録が書けなければ消さない|internal/keyring/keyring.go|if|"
  "鍵の写しも消す|internal/keyring/keyring.go|sed|s#r.removeCopies(name); err != nil#error(nil); err != nil#"
  "注文用の鍵の封だけ受ける|internal/puller/puller.go|if|"
  "発送済みの注文の封|internal/puller/puller.go|if|"
  "外向きの読めない注文|internal/keydrop/keydrop.go|if|"
  "今の鍵の封だけ受ける|internal/outer/outer.go|if|"
  "余った引数|cmd/inner/main.go|if|"
  "開くときの余った引数|cmd/inner/main.go|if|"
  "状態の余った引数|cmd/inner/main.go|if|"
  "ファイルの中の注文の番号|internal/outer/outer.go|if|"
  "捨てるときは日数を明示|cmd/inner/main.go|if|"
  "消し残した鍵|internal/keydrop/keydrop.go|if|"
  "今月の鍵の封だけ数えない|internal/keydrop/keydrop.go|sed|s/p.Envelope.KeyID != current {/p.Envelope.KeyID != current \|\| true {/"
  "公開した鍵は捨てない|internal/keydrop/keydrop.go|if|"
  "保管場所が鍵より新しければ捨てない|internal/keydrop/keydrop.go|if|"
  "作った時刻を読めない鍵は捨てない|internal/keydrop/keydrop.go|if|"
  "鍵を作る前に保管場所を用意する|cmd/inner/main.go|sed|s/if _, err := openStore(); err != nil { \/\/ 守り:鍵を作る前/if err := error(nil); err != nil { \/\/ 守り:鍵を作る前/"
  "保管場所を開くときに目印を置く|cmd/inner/main.go|sed|s/store.Since(clock.Now()); errors.Is(err, innerstore.ErrBadMark)/clock.Now(), error(nil); errors.Is(err, innerstore.ErrBadMark)/"
  "目印の形|internal/innerstore/innerstore.go|if|"
  "一覧が埋まっていれば確かめられない|internal/keydrop/keydrop.go|if|"
  "読めない封は確かめられないに入れる|internal/keydrop/keydrop.go|sed|s/errors.Join(sinceErr, collectErr, storeErr)}/errors.Join(sinceErr, collectErr)}; _ = storeErr/"
  "第 1 段の鍵を調べられなければ始めない|internal/keyring/keyring.go|if|"
  "名前を読めない鍵は残す|internal/keydrop/keydrop.go|sed|s/); err != nil { \/\/ 守り:名前を読めない鍵は残す/); false \&\& err != nil { \/\/ 守り:名前を読めない鍵は残す/"
  "日数の範囲を先に見る|cmd/inner/main.go|if|"
  "-yes が無ければ捨てない|cmd/inner/main.go|sed|s/if yes { \/\/ 守り:-yes が無ければ捨てない/if true {/"
  "受けなかった封があれば失敗で終わる|cmd/inner/main.go|sed|s/if n == 0 { \/\/ 守り:受けなかった封/if true { \/\/ 守り:受けなかった封/"
  "新しい書きかけは消さない|internal/keyring/keyring.go|if|"
  "捨てた記録の行の終わり|internal/keyring/keyring.go|sed|s/ || !bytes.HasSuffix(line/ || false \&\& !bytes.HasSuffix(line/"
  "署名を確かめる|internal/watchlist/watchlist.go|if|"
  "別の店の一覧を通さない|internal/watchlist/watchlist.go|if|"
  "期限が切れた一覧を通さない|internal/watchlist/watchlist.go|if|"
  "ハッシュを比べる|internal/watchlist/watchlist.go|if|"
  "公開鍵を比べる|internal/watchlist/watchlist.go|if|"
  '種類ごとに署名を分ける|internal/watchlist/watchlist.go|sed|s/signaturePrefix+kind+"..")/signaturePrefix)/'
  "預かる件数の上限|internal/receiver/receiver.go|if|"
  "知らせの形|internal/receiver/receiver.go|if|"
  "受け口の合言葉|internal/receiver/receiver.go|if|"
  "止める合言葉|internal/front/front.go|if|"
  "内側の口を入口から通さない|internal/front/front.go|if|"
  "札が立っていれば通さない|internal/front/front.go|if|"
  '内側の札を置く|internal/watchdesk/watchdesk.go|sed|s#os.WriteFile(d.cfg.HaltMark, [^;]*); err != nil { // 守り#error(nil); err != nil { // 守り#'
  "知らせの形と店を確かめる|internal/watchdesk/watchdesk.go|if|"
  "知らせの重なりを除く|internal/watchdesk/watchdesk.go|if|"
  "食い違いの見回りで止める|internal/watchdesk/watchdesk.go|if|"
  "1 回の正しい画面で異常なしとしない|internal/watchdesk/watchdesk.go|sed|s/d.state.CleanCount >= d.cfg.CleanNeeded || /d.state.CleanCount >= 1 || /"
  "終わらなかった見回りを合った回に数えない|internal/watchdesk/watchdesk.go|if|"
  "終わらない見回りがつづいたら止める|internal/watchdesk/watchdesk.go|if|"
  '知らせが来つづけても係に回す|internal/watchdesk/watchdesk.go|sed|s/ || d.state.PendingTotal >= 3\*d.cfg.CleanNeeded {/ {/'
  "再開で札を消せなければ止め直す|internal/watchdesk/watchdesk.go|del|"
  "届かなくなったら、届いている扱いにしない|internal/watchdesk/watchdesk.go|del|"
  '受け口は決めた件数ずつ返す|internal/receiver/receiver.go|sed|s/end := min(len(s.reports), max(after, 0)+pageSize)/end := len(s.reports)/'
  "机の合言葉|internal/watchdesk/watchdesk.go|if|"
  "札があれば封を取りに行かない|cmd/inner/watch.go|if|"
  "受け口は別々のものを 2 つ以上|cmd/watchsign/main.go|if|"
  "画面の検査の受け口は 2 つ以上|internal/watchlist/watchlist.go|if|"
  "受け口の宛先の形|internal/watchlist/watchlist.go|if|"
  "形の違う設定を配らない|internal/outer/outer.go|if|"
  '画面の検査の送り先だけを足す|internal/outer/outer.go|sed|s#connectExtra += " " + receiver#connectExtra += receiver[:0]#'
  '設定を一覧に載せる|cmd/watchsign/main.go|sed|s#files\[watchlist.PageConfigPath\] = watchlist.HashHex(module)#_ = module#'
  '新しい画面のファイルを一覧に載せる|internal/watchlist/watchlist.go|sed|s#"/watch.mjs": "watch.mjs", "/watch-verify.mjs": "watch-verify.mjs",#"/watch.mjs": "watch.mjs",#'
  "受け口は 2 つ以上|cmd/watchdesk/main.go|if|"
  "机の受け口は別々のもの|cmd/watchdesk/main.go|if|"
  "止めている間は、手前の入口を止め直す|internal/watchdesk/watchdesk.go|if|"
  "止め直したことを記録に残す|internal/watchdesk/watchdesk.go|if|"
  "長すぎる見回りの長さを信じない|internal/watchdesk/watchdesk.go|if|"
  "再開より前に始まった見回りを数えない|internal/watchdesk/watchdesk.go|if|"
  "再開の時刻を覚える|internal/watchdesk/watchdesk.go|del|"
  "かかった時間は机の時計で数え直す|internal/watchdesk/watchdesk.go|if|"
  "止めていないときの再開で時刻を進めない|internal/watchdesk/watchdesk.go|sed|s/if wasHalted { \/\/ 守り:止めていないときの再開で時刻を進めない/if wasHalted || true {/"
  "鍵を捨てる調べでも一覧を先に届ける|cmd/inner/main.go|sed|s/watchErr := publishWatch(ctx, ring, outerClient()) \/\/ 守り:鍵を捨てる/watchErr := error(nil) \/\/ 守り:鍵を捨てる/"
  "一覧を届けられなかったことを失敗として知らせる|cmd/inner/main.go|sed|s/return errors.Join(err, refused(report.Pulled), watchErr) \/\/ 守り:一覧を/return errors.Join(err, refused(report.Pulled)) \/\/ 守り:一覧を/"
  "form の送信を止める|internal/outer/outer.go|sed|s# form-action 'none';##"
)

# 写しは壊し方ごとに別の場所に作るので、並行に動かせる。機械を占有しないように、数を絞る。
JOBS="${KY_MUTATION_JOBS:-$(( $(nproc) * 3 / 8 ))}"
[ "$JOBS" -ge 1 ] || JOBS=1
[ "$JOBS" -le 6 ] || JOBS=6
export GOMAXPROCS=2
# 写しの場所が違っても、コンパイルの結果を使い回す。壊した所に関わらない部品の試験は、Go が前の結果を使う。
# 壊した部品と、それを使う部品は、中身が変わるので必ず走り直す。
export GOFLAGS=-trimpath

copy_source() {
  mkdir -p "$1"
  (cd "$SRC" && tar cf - --exclude=./var --exclude=./bin --exclude=./web/node_modules .) | (cd "$1" && tar xf -)
}

# 写しを作れなければ、壊す前のコードを試験して「見つけた」と数えてしまう。その場で終わる。
copy_source "$WORK/base" || { echo "NG: コードの写しを作れない。" >&2; exit 1; }
if ! (cd "$WORK/base" && go test ./... >/dev/null 2>&1); then
  echo "NG: 壊す前の試験が通らない。先にそれを直す。" >&2
  exit 1
fi

# 1 つの壊し方を試し、結果を 1 行で出す。行の頭は 見つけた・見逃した・NG のどれか。
try_one() {
  local dir="$1" entry="$2" name file kind arg target before output failed
  IFS='|' read -r name file kind arg <<<"$entry"
  # sed の式の中の "|" は区切りと重なるので、4 つ目より後ろをつなぎ直す。
  arg="${entry#*|*|*|}"
  copy_source "$dir" || { echo "NG  $name: コードの写しを作れない"; return; }
  target="$dir/$file"
  before="$(sha256sum "$target")"
  case "$kind" in
    if)  sed -i "s#^\([[:space:]]*\)if \(.*; \)\{0,1\}\(.*\) { // 守り:${name}\$#\1if \2(\3) \&\& false { // 守り:${name}#" "$target" ;;
    del) sed -i "\#// 守り:${name}\$#d" "$target" ;;
    sed) sed -i "$arg" "$target" ;;
  esac
  if [ "$before" = "$(sha256sum "$target")" ]; then
    echo "NG  $name: 壊せなかった (目印か式がコードと合っていない)"
    return
  fi
  output="$(cd "$dir" && go test ./... 2>&1)"
  # 壊した版がコンパイルできなければ、試験が見つけたことにならない。
  if grep -qE '\[(build|setup) failed\]' <<<"$output"; then
    echo "NG  $name: 壊した版がコンパイルできない (壊し方を直す)"
    return
  fi
  failed="$(grep -E '^--- FAIL' <<<"$output" | head -3 | sed 's/^--- FAIL: \([^ ]*\).*/\1/' | paste -sd' ' -)"
  if [ -n "$failed" ]; then
    # 落ちた試験の名前を出す。関係のない理由で落ちていないかを、人が見て確かめられるようにする。
    echo "見つけた  $name  ← $failed"
  elif grep -q '^FAIL' <<<"$output"; then
    echo "NG  $name: 試験が、試験の失敗でない理由で止まった"
  else
    echo "見逃した  $name ($file)"
  fi
}

mkdir -p "$WORK/results"
running=0
for n in "${!MUTATIONS[@]}"; do
  if [ "$running" -ge "$JOBS" ]; then wait -n; running=$((running - 1)); fi
  { try_one "$WORK/m$n" "${MUTATIONS[$n]}" >"$WORK/results/$(printf '%03d' "$n")"; rm -rf "${WORK:?}/m$n"; } &
  running=$((running + 1))
done
wait

RESULTS="$(cat "$WORK"/results/*)"
echo "$RESULTS"
found="$(grep -c '^見つけた' <<<"$RESULTS")"
missed="$(grep -c '^見逃した' <<<"$RESULTS")"
# 結果の行が無いもの (途中で止まったもの) も、壊せなかった側に数える。
broken=$((${#MUTATIONS[@]} - found - missed))
echo
echo "壊した版: ${#MUTATIONS[@]} / 試験が見つけた: $found / 見逃した: $missed / 壊せなかった: $broken"
[ "$missed" -eq 0 ] && [ "$broken" -eq 0 ]
