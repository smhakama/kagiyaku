// 開発機での、店の端末の「代わり」。Firefox と拡張が無い機械で、机から先の流れを通すためにだけ使う。
// 拡張と同じ部品 (extension/lib) で比べるが、ブラウザではない。画面を動かさないので、
// 画面が後から読み込むもの (足されたスクリプト) は見ない。設計の「店の端末」の確認には数えない。
//
// 使い方: node scripts/patrol-standin.mjs <店> <登録簿のファイル> <机の URL> [--clock-add-days N]
//   合言葉は、環境変数 KY_PATROL_TOKEN から読む。KY_PATROL_FETCH_MS は、一覧と公開鍵を取りに行く 1 回の上限 (既定は、拡張と同じ 10 秒。確認を短くするためにだけ変える)。
//  --clock-add-days は、端末の時計を先へ進めたと見立てる (期限切れの確認用)。
import { readFileSync } from "node:fs";
import { PUBKEY_PATH, failedFinding, inspect, listsTimedOut, loadLists, patrolFindings, refreshFinding, withTimeout } from "../extension/lib/inspect.mjs";

const [shop, registryPath, deskUrl, ...rest] = process.argv.slice(2);
const addDays = rest[0] === "--clock-add-days" ? Number(rest[1]) : 0;
const token = process.env.KY_PATROL_TOKEN;
if (!shop || !registryPath || !deskUrl || !token || Number.isNaN(addDays)) {
  console.error("使い方: node scripts/patrol-standin.mjs <店> <登録簿のファイル> <机の URL> [--clock-add-days N]");
  process.exit(2);
}
const entry = JSON.parse(readFileSync(registryPath, "utf8")).shops[shop];
if (!entry) throw new Error("登録簿に、この店が無い");
const now = Date.now() + addDays * 24 * 3600 * 1000;
const started = new Date().toISOString();

const FETCH_MS = Number(process.env.KY_PATROL_FETCH_MS ?? 10000);
function fetchJson(url) {
  return withTimeout(FETCH_MS, async (signal) => {
    const response = await fetch(url, { cache: "no-store", signal });
    if (!response.ok) throw new Error("status " + response.status);
    return await response.json();
  });
}
// take は、画面のファイルを 1 つ取り、中身と、応答の頭を返す。
async function take(path) {
  const response = await fetch(shop + path, { cache: "no-store" });
  return { bytes: new Uint8Array(await response.arrayBuffer()), headers: [...response.headers].map(([name, value]) => ({ name, value })) };
}
const typeOf = (path) => (path === "/" ? "main_frame" : path.endsWith(".css") ? "stylesheet" : "script");

const lists = await loadLists(fetchJson, shop, entry.root_public_key, now);
// 一覧が確かめられないときも、画面の頭だけは取りに行く (「一覧が無い」という食い違いになる)。
const paths = lists.programs ? Object.keys(lists.programs.files) : ["/"];
const findings = [];
let checked = 0;
for (const path of paths) {
  const { bytes, headers } = await take(path);
  // 画面の返事に、読み込み直させる頭 (Refresh) が付いていたら、食い違いにする (拡張と同じ)。
  const found = refreshFinding(typeOf(path), shop + path, headers) ?? (await inspect(lists, typeOf(path), shop + path, bytes));
  checked++;
  if (found) findings.push(found);
}
// 公開鍵は、取れなかったときも食い違いにする。上限で切れたときだけは、「終わらなかった見回り」にする (拡張と同じ)。
let key;
let keyTimedOut = false;
try {
  const bytes = await withTimeout(FETCH_MS, async (signal) => {
    const response = await fetch(shop + PUBKEY_PATH, { cache: "no-store", signal });
    return new Uint8Array(await response.arrayBuffer());
  });
  key = await inspect(lists, "xmlhttprequest", shop + PUBKEY_PATH, bytes);
} catch (e) {
  if (e?.name === "TimeoutError") keyTimedOut = true;
  else key = failedFinding("pubkey", PUBKEY_PATH);
}
if (key?.timedOut) { key = null; keyTimedOut = true; }
if (!keyTimedOut) checked++;
if (key) findings.push(key);
// 上限で切れた一覧による「一覧が無い」は、食い違いに入れない。
const kept = patrolFindings(findings);
const incomplete = (listsTimedOut(lists) || keyTimedOut) && kept.length === 0;

const result = {
  shop, started, at: new Date().toISOString(), ok: kept.length === 0 && !incomplete, incomplete, checked, list_version: lists.programs?.version ?? 0,
  findings: kept.slice(0, 50).map(({ kind, path, sha256 }) => ({ kind, path, sha256 })),
};
const posted = await fetch(deskUrl + "/patrol", {
  method: "POST",
  headers: { "Content-Type": "application/json", Authorization: "Bearer " + token },
  body: JSON.stringify(result),
});
console.log(JSON.stringify({ ok: result.ok, incomplete, checked, kinds: [...new Set(kept.map((f) => f.kind))].sort(), paths: kept.map((f) => f.path).slice(0, 5), posted: posted.status }));
if (!posted.ok && posted.status !== 500) process.exit(1);
