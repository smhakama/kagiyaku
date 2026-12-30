#!/usr/bin/env bash
# 拡張の「確かめる部分」(extension/lib) と、画面に入れる検査 (web/watch.mjs) の守りを 1 つずつ壊した版を作り、試験がそれを見つけるかを確かめる。
# Go の側は scripts/mutation-check.sh が見る。コードの写しを作ってから壊すので、元のコードは変えない。
# 使い方: sample/ の中で  scripts/mutation-check-js.sh
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
WORK="$(mktemp -d)" || exit 1
[ -n "$WORK" ] && [ -d "$WORK" ] || exit 1
trap 'rm -rf "$WORK"' EXIT

# 名前|ファイル|sed の式
MUTATIONS=(
  '署名を確かめる|extension/lib/verify.mjs|s/if (!ok) throw new WatchError("signature");/if (false) throw new WatchError("signature");/'
  '種類ごとに署名を分ける|extension/lib/verify.mjs|s/encode(PREFIX + kind + "\\n")/encode(PREFIX + "programs\\n")/'
  '別の店の一覧を通さない|extension/lib/verify.mjs|s/if (doc.shop !== shop) throw/if (false) throw/'
  '期限が切れた一覧を通さない|extension/lib/verify.mjs|s/if (!(now < expires)) throw/if (false) throw/'
  '期限のちょうどの時刻|extension/lib/verify.mjs|s/if (!(now < expires)) throw/if (!(now <= expires)) throw/'
  'ハッシュを比べる|extension/lib/verify.mjs|s/return programs.files\[path\] === hash ? null : "mismatch";/return null;/'
  '一覧に無いもの|extension/lib/verify.mjs|s/if (!Object.hasOwn(programs.files, path)) return "not_listed";/if (!Object.hasOwn(programs.files, path)) return null;/'
  '公開鍵を比べる|extension/lib/verify.mjs|s/return found \&\& found.public_key === publicKey ? null : "pubkey";/return found ? null : "pubkey";/'
  '用途を比べる|extension/lib/verify.mjs|s/key.key_id === keyId \&\& key.purpose === purpose/key.key_id === keyId/'
  '一覧が無ければ止める側に倒す|extension/lib/inspect.mjs|s/if (!lists.programs) return listInvalid(path, hash, lists, lists.programsError);/if (!lists.programs) return null;/'
  '公開鍵の一覧が無ければ止める側に倒す|extension/lib/inspect.mjs|s/if (!lists.pubkeys) return listInvalid(path, hash, lists, lists.pubkeysError);/if (!lists.pubkeys) return null;/'
  '問い合わせ付きの道|extension/lib/inspect.mjs|s/const path = u.pathname + u.search;/const path = u.pathname;/'
  '知らせに問い合わせの文字列を載せない|extension/lib/inspect.mjs|s/const name = found.path.split("?")\[0\];/const name = found.path;/'
  '確かめられない一覧を使わない|extension/lib/inspect.mjs|s/lists.programsError = listError(e);/lists.programs = { version: 1, files: {} };/'
  '上限で切れた一覧を、取れなかった一覧と分ける|extension/lib/inspect.mjs|s/return e?.name === "TimeoutError" ? "timeout" : "missing";/return "missing";/'
  '上限で切れた回でも、ほかの食い違いは捨てない|extension/lib/inspect.mjs|s/return findings.filter((f) => f.timedOut !== true);/return [];/'
  '比べた一覧が上限で切れたときだけ印を付ける (片方が切れた)|extension/lib/inspect.mjs|s/return error === "timeout" ? { ...found, timedOut: true } : found;/return listsTimedOut(lists) ? { ...found, timedOut: true } : found;/'
  '比べた一覧が上限で切れたときだけ印を付ける (印なし)|extension/lib/inspect.mjs|s/return error === "timeout" ? { ...found, timedOut: true } : found;/return found;/'
  '読み込み直させる頭を食い違いにする|extension/lib/inspect.mjs|s/if (!(headers ?? \[\]).some((header) => String(header?.name).toLowerCase() === "refresh")) return null;/return null;/'
  '読み込み直させる頭は画面の返事だけで見る|extension/lib/inspect.mjs|s/if (!DOCUMENT_TYPES.has(type)) return null;//'
  '抜けた後に残った本文を打ち切る|extension/lib/inspect.mjs|s/controller.abort(); \/\/ 守り:抜けた後に残った本文を打ち切る//'
  '上限で切れたことを自分の旗で見分ける|extension/lib/inspect.mjs|s/if (fired) throw Object.assign(new Error("timeout"), { name: "TimeoutError" });/if (false) throw e;/'
  'タブの中の要求は自分の要求として通さない|extension/lib/inspect.mjs|s/if (details.tabId !== -1) return false;//'
  '種類を道より先に見る|extension/lib/inspect.mjs|s/if (PROGRAM_TYPES.has(type)) return "program"; \/\/ 守り:種類を道より先に見る/const u0 = new URL(url); if (u0.pathname === PUBKEY_PATH) return "pubkey"; if (PROGRAM_TYPES.has(type)) return "program";/'
  '回送を食い違いにする|extension/lib/inspect.mjs|s/if (statusCode < 300 || statusCode > 399 || kindOf(type, url) === null) return null;/return null;/'
  'サーバーが途中で切った中身も食い違いにする|extension/lib/inspect.mjs|s/if (end.kind === "error" \&\& end.error === "NS_BINDING_ABORTED") return "ignore";/if (end.kind !== "completed") return "ignore";/'
  '利用者がやめた読み込みは知らせない|extension/lib/inspect.mjs|s/if (end.kind === "error" \&\& end.error === "NS_BINDING_ABORTED") return "ignore";//'
  '自分で取り消した要求は知らせない|extension/lib/inspect.mjs|s/if (cancelledByUs) return "ignore";//'
  '知らせに載せる項目|extension/lib/inspect.mjs|s/return { id, shop, kind: found.kind,/return { id, shop, url: found.path, kind: found.kind,/'
  # 画面に入れる検査 (web/watch.mjs)
  '画面: プログラムのハッシュを比べる|web/watch.mjs|s/const kind = checkProgram(programs, path, hash);/const kind = null;/'
  '画面: サーバーが断ったファイルを合ったことにしない|web/watch.mjs|s/if (!response.ok) return { kind: "mismatch", path, sha256: "", list_version: programs.version };/if (!response.ok) return null;/'
  '画面: 取り直せなかったファイルがあれば合ったことにしない|web/watch.mjs|s/return results.includes(FAILED) ? unable() : fine();/return fine();/'
  '画面: 取りに行けなかっただけのものを知らせない|web/watch.mjs|s/return null; \/\/ 守り:取りに行けなかっただけのものを食い違いとして知らせない/return { ok: false, status: 0 };/'
  '画面: サーバーの一時の不具合を知らせない|web/watch.mjs|s/if (response.status >= 500 || response.status === 408 || response.status === 429) return null;//'
  '画面: 途中で切れた中身を食い違いにしない|web/watch.mjs|s/return { ok: response.ok, status: response.status, bytes: new Uint8Array(await response.arrayBuffer()) };/return { ok: response.ok, status: response.status, bytes: new Uint8Array(await response.arrayBuffer().catch(() => new ArrayBuffer(0))) };/'
  '画面: 一覧を取りに行けなければ注文させない|web/watch.mjs|s/if (listed === null) return unable(); \/\/ 守り:一覧を取りに行けなければ注文させない/if (listed === null) return fine();/'
  '画面: 公開鍵の一覧を取りに行けなければ封をさせない|web/watch.mjs|s/if (listed === null) return unable(); \/\/ 守り:公開鍵の一覧を取りに行けなければ封をさせない/if (listed === null) return fine();/'
  '画面: 知らせを待たずに答えを返す|web/watch.mjs|s/return { ok: false, reason, findings, reported: picked.length, done: Promise.all(sending).then(() => {}) };/await Promise.all(sending); return { ok: false, reason, findings, reported: picked.length, done: Promise.resolve() };/;s/  function stop(reason, findings) {/  async function stop(reason, findings) {/'
  '画面: 用意が済む前の送信を受けない|web/app.js|s/  if (!ready || watchStopped) return;//'
  '画面: 408 を知らせない|web/watch.mjs|s/ || response.status === 408 || / || /'
  '画面: 400 番台を一時の不具合にしない|web/watch.mjs|s/if (response.status >= 500 || /if (response.status >= 400 || /'
  '画面: 設定を読み込めなければ動かない|web/app.js|s/^import watchConfig from "\/watch-config.mjs";$/const watchConfig = (await import("\/watch-config.mjs").catch(() => ({ default: null }))).default;/'
  '画面: 終わらない返事を待ちつづけない|web/watch.mjs|s/const timer = setTimeout(() => controller.abort(), takeMs);/const timer = setTimeout(() => {}, takeMs);/'
  '画面: 一覧を確かめられなければ注文させない|web/watch.mjs|s/return stop("unable", \[{ kind: "list_invalid", path: PROGRAMS_PATH, sha256: "", list_version: 0 }\]);/return fine();/'
  '画面: 公開鍵の一覧を確かめられなければ封をさせない|web/watch.mjs|s/return stop("unable", \[{ kind: "list_invalid", path: PUBKEYS_PATH, sha256: "", list_version: 0 }\]);/return fine();/'
  '画面: 封に使う公開鍵を比べる|web/watch.mjs|s/if (checkPubKey(list, key?.key_id, "shipping", key?.public_key) === null) return/if (true) return/'
  '画面: 食い違いを知らせる|web/watch.mjs|s/for (const receiver of receivers) { \/\/ 守り:受け口の全部に送る/for (const receiver of []) {/'
  '画面: 受け口の全部に送る|web/watch.mjs|s/for (const receiver of receivers) { \/\/ 守り:受け口の全部に送る/for (const receiver of receivers.slice(0, 1)) {/'
  '画面: 知らせの数に上限|web/watch.mjs|s/const picked = findings.slice(0, MAX_REPORTS);/const picked = findings;/'
  '画面: 手元の控えと回送を使わない|web/watch.mjs|s/{ cache: "no-store", redirect: "manual", signal: controller.signal }/{ redirect: "follow", signal: controller.signal }/'
  '画面: 確かめる機能が無ければ知らせずに止める|web/watch.mjs|s/if (!(await canVerify())) return unsupported();//'
  '画面: 知らせに載せる項目|web/watch.mjs|s/return { id, shop, kind: found.kind,/return { id, shop, url: found.path, kind: found.kind,/'
  '画面: 返事を読まない送り方|web/watch.mjs|s/mode: "no-cors", credentials: "omit",/credentials: "include",/'
  '画面: 確かめる部品を片方だけ直さない|web/watch-verify.mjs|s/if (!ok) throw new WatchError("signature");/if (!ok) throw new WatchError("signature") ;/'
)

# 壊す前に、写しの上で試験が通ることを確かめる (写し忘れや環境の不具合で、いつも落ちる試験を「見つけた」に数えないため)。
copy_tree() {
  rm -rf "$1"; mkdir -p "$1/extension" "$1/web"
  cp -r extension/lib extension/test "$1/extension/"
  cp -r web/watch.mjs web/watch-verify.mjs web/app.js web/index.html web/test "$1/web/"
}
copy_tree "$WORK/base"
if ! node --test "$WORK/base/extension/test/verify.test.mjs" "$WORK/base/web/test/watch.test.mjs" >/dev/null 2>&1; then
  echo "NG: 壊す前の写しで、試験が通らない"; exit 1
fi

found=0; missed=0; broken=0
for entry in "${MUTATIONS[@]}"; do
  IFS='|' read -r name file _ <<<"$entry"
  expr="${entry#*|*|}"
  dir="$WORK/m"
  copy_tree "$dir"
  before="$(sha256sum "$dir/$file")"
  sed -i "$expr" "$dir/$file"
  if [ "$before" = "$(sha256sum "$dir/$file")" ]; then
    echo "NG  $name: 壊せなかった (式がコードと合っていない)"; broken=$((broken + 1)); continue
  fi
  if ! node --check "$dir/$file" 2>/dev/null; then
    echo "NG  $name: 壊した版が読めない"; broken=$((broken + 1)); continue
  fi
  case "$file" in
    web/*) output="$(node --test "$dir/web/test/watch.test.mjs" 2>&1)" ;;
    *) output="$(node --test "$dir/extension/test/verify.test.mjs" 2>&1)" ;;
  esac
  failed="$(grep -E '^not ok' <<<"$output" | head -2 | sed 's/^not ok [0-9]* - //' | paste -sd'/' -)"
  if [ -n "$failed" ]; then
    echo "見つけた  $name  ← $failed"; found=$((found + 1))
  else
    echo "見逃した  $name ($file)"; missed=$((missed + 1))
  fi
done
echo
echo "壊した版: ${#MUTATIONS[@]} / 試験が見つけた: $found / 見逃した: $missed / 壊せなかった: $broken"
[ "$missed" -eq 0 ] && [ "$broken" -eq 0 ]
