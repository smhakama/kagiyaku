#!/usr/bin/env bash
# 拡張の「確かめる部分」(extension/lib) の守りを 1 つずつ壊した版を作り、試験がそれを見つけるかを確かめる。
# Go の側は scripts/mutation-check.sh が見る。コードの写しを作ってから壊すので、元のコードは変えない。
# 使い方: sample/ の中で  scripts/mutation-check-js.sh
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
WORK="$(mktemp -d)" || exit 1
[ -n "$WORK" ] && [ -d "$WORK" ] || exit 1
trap 'rm -rf "$WORK"' EXIT

# 名前|ファイル|sed の式
MUTATIONS=(
  '署名を確かめる|lib/verify.mjs|s/if (!ok) throw new WatchError("signature");/if (false) throw new WatchError("signature");/'
  '種類ごとに署名を分ける|lib/verify.mjs|s/encode(PREFIX + kind + "\\n")/encode(PREFIX + "programs\\n")/'
  '別の店の一覧を通さない|lib/verify.mjs|s/if (doc.shop !== shop) throw/if (false) throw/'
  '期限が切れた一覧を通さない|lib/verify.mjs|s/if (!(now < expires)) throw/if (false) throw/'
  '期限のちょうどの時刻|lib/verify.mjs|s/if (!(now < expires)) throw/if (!(now <= expires)) throw/'
  'ハッシュを比べる|lib/verify.mjs|s/return programs.files\[path\] === hash ? null : "mismatch";/return null;/'
  '一覧に無いもの|lib/verify.mjs|s/if (!Object.hasOwn(programs.files, path)) return "not_listed";/if (!Object.hasOwn(programs.files, path)) return null;/'
  '公開鍵を比べる|lib/verify.mjs|s/return found \&\& found.public_key === publicKey ? null : "pubkey";/return found ? null : "pubkey";/'
  '用途を比べる|lib/verify.mjs|s/key.key_id === keyId \&\& key.purpose === purpose/key.key_id === keyId/'
  '一覧が無ければ止める側に倒す|lib/inspect.mjs|s/if (!lists.programs) return finding("list_invalid", path, hash, lists);/if (!lists.programs) return null;/'
  '公開鍵の一覧が無ければ止める側に倒す|lib/inspect.mjs|s/if (!lists.pubkeys) return finding("list_invalid", path, hash, lists);/if (!lists.pubkeys) return null;/'
  '問い合わせ付きの道|lib/inspect.mjs|s/const path = u.pathname + u.search;/const path = u.pathname;/'
  '確かめられない一覧を使わない|lib/inspect.mjs|s/lists.programsError = e instanceof WatchError ? e.code : "missing";/lists.programs = { version: 1, files: {} };/'
  'タブの中の要求は自分の要求として通さない|lib/inspect.mjs|s/if (details.tabId !== -1) return false;//'
  '種類を道より先に見る|lib/inspect.mjs|s/if (PROGRAM_TYPES.has(type)) return "program"; \/\/ 守り:種類を道より先に見る/const u0 = new URL(url); if (u0.pathname === PUBKEY_PATH) return "pubkey"; if (PROGRAM_TYPES.has(type)) return "program";/'
  '回送を食い違いにする|lib/inspect.mjs|s/if (statusCode < 300 || statusCode > 399 || kindOf(type, url) === null) return null;/return null;/'
  'サーバーが途中で切った中身も食い違いにする|lib/inspect.mjs|s/if (end.kind === "error" \&\& end.error === "NS_BINDING_ABORTED") return "ignore";/if (end.kind !== "completed") return "ignore";/'
  '利用者がやめた読み込みは知らせない|lib/inspect.mjs|s/if (end.kind === "error" \&\& end.error === "NS_BINDING_ABORTED") return "ignore";//'
  '自分で取り消した要求は知らせない|lib/inspect.mjs|s/if (cancelledByUs) return "ignore";//'
  '知らせに載せる項目|lib/inspect.mjs|s/return { id, shop, kind: found.kind,/return { id, shop, url: found.path, kind: found.kind,/'
)

found=0; missed=0; broken=0
for entry in "${MUTATIONS[@]}"; do
  IFS='|' read -r name file _ <<<"$entry"
  expr="${entry#*|*|}"
  dir="$WORK/m"
  rm -rf "$dir"; mkdir -p "$dir"
  cp -r extension/lib extension/test "$dir/"
  before="$(sha256sum "$dir/$file")"
  sed -i "$expr" "$dir/$file"
  if [ "$before" = "$(sha256sum "$dir/$file")" ]; then
    echo "NG  $name: 壊せなかった (式がコードと合っていない)"; broken=$((broken + 1)); continue
  fi
  if ! node --check "$dir/$file" 2>/dev/null; then
    echo "NG  $name: 壊した版が読めない"; broken=$((broken + 1)); continue
  fi
  output="$(node --test "$dir/test/verify.test.mjs" 2>&1)"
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
