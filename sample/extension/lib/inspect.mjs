// 届いた応答 1 つを、一覧と比べて、食い違いを返す (拡張と、開発機の代わりの見回りが使う)。
// ブラウザの口には触らない。入ってくるのは、要求の種類・宛先・中身のバイト列と、確かめ済みの一覧である。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §10.3
import { WatchError, checkProgram, checkPubKey, sha256Hex, verifyPrograms, verifyPubKeys } from "./verify.mjs";

export const PUBKEY_PATH = "/api/pubkey";
export const LIST_PATHS = ["/watch/programs.json", "/watch/pubkeys.json"];
// 画面を作るもの。画像や、注文を送る要求は、プログラムとして比べない。
const PROGRAM_TYPES = new Set(["main_frame", "sub_frame", "script", "stylesheet", "object", "xslt"]);
// 画面のスクリプトが fetch で取るもの。一覧と公開鍵は、この種類のときだけ、別の扱いにする。
const DATA_TYPES = new Set(["xmlhttprequest"]);

// withTimeout は、run(signal) を、上限つきで動かす。上限で切れたら、名前が "TimeoutError" の誤りにする。
// ブラウザが投げる誤りの名前には頼らない (本文を読んでいる途中で切れたときの名前が、ブラウザによって違う見込みのため)。
// 抜けるときは、どの抜け方でも、要求を打ち切る (誤りで抜けた返事の本文を、開いたままにしない。読み終えた後なら、何も起きない)。
export async function withTimeout(ms, run) {
  const controller = new AbortController();
  let fired = false;
  const timer = setTimeout(() => { fired = true; controller.abort(); }, ms);
  try {
    return await run(controller.signal);
  } catch (e) {
    if (fired) throw Object.assign(new Error("timeout"), { name: "TimeoutError" }); // 守り:上限で切れたことを自分の旗で見分ける
    throw e;
  } finally {
    clearTimeout(timer);
    controller.abort(); // 守り:抜けた後に残った本文を打ち切る
  }
}

// 取りに行く上限で切れたとき (withTimeout) は、"timeout" にする。取れなかったとき ("missing") と分けるのは、
// 見回りが、遅いだけの回を、食い違いでなく「終わらなかった見回り」として机に届けるためである。
function listError(e) {
  if (e instanceof WatchError) return e.code;
  return e?.name === "TimeoutError" ? "timeout" : "missing"; // 守り:上限で切れた一覧を、取れなかった一覧と分ける
}

// listsTimedOut は、一覧のどちらかが、取りに行く上限で切れたかを返す。
export function listsTimedOut(lists) {
  return lists?.programsError === "timeout" || lists?.pubkeysError === "timeout";
}

// patrolFindings は、見回りの結果に入れる食い違いを返す。上限で切れた一覧による「一覧が無い」は、入れない
// (遅いだけで、見回り 1 回で受付を止めないため。その回は「終わらなかった見回り」になる)。ほかの食い違いは、捨てない。
export function patrolFindings(findings) {
  return findings.filter((f) => f.timedOut !== true); // 守り:上限で切れた回でも、ほかの食い違いは捨てない
}

// loadLists は、店から 2 つの一覧を取り、登録簿の公開鍵で確かめる。
// 取れない・署名が合わない・期限が切れているときは、その一覧を null にし、理由を error に入れる (止める側に倒す)。
export async function loadLists(fetchJson, origin, rootPublicKey, now) {
  const lists = { programs: null, pubkeys: null, programsError: null, pubkeysError: null };
  try {
    lists.programs = await verifyPrograms(await fetchJson(origin + LIST_PATHS[0]), rootPublicKey, origin, now);
  } catch (e) {
    lists.programsError = listError(e);
  }
  try {
    lists.pubkeys = await verifyPubKeys(await fetchJson(origin + LIST_PATHS[1]), rootPublicKey, origin, now);
  } catch (e) {
    lists.pubkeysError = listError(e);
  }
  return lists;
}

// isOwnRequest は、拡張が自分の裏の画面から出した要求 (一覧を取る・知らせを送る・公開鍵を見回る) かを返す。
// そういう要求は、タブに属さない。見回りで開いたタブの本文は、出どころが拡張になるが、タブに属するので、比べる側に入れる
// (出どころだけで見分けると、見回りが画面の本文を比べなくなる。Firefox で動かして見つけた)。
export function isOwnRequest(details, ownPrefix) {
  if (details.tabId !== -1) return false; // 守り:タブの中の要求は自分の要求として通さない
  return (details.originUrl ?? "").startsWith(ownPrefix) || (details.documentUrl ?? "").startsWith(ownPrefix);
}

// kindOf は、この要求を、何として比べるかを返す: "program"・"pubkey"・null (比べない)。
export function kindOf(type, url) {
  // 種類を先に見る。画面として開かれるもの・スクリプトとして読まれるものは、道が何であっても、プログラムとして比べる
  // (公開鍵や一覧の道に、画面として動く中身を返されても、通さないため)。
  if (PROGRAM_TYPES.has(type)) return "program"; // 守り:種類を道より先に見る
  if (!DATA_TYPES.has(type)) return null;
  const u = new URL(url);
  if (LIST_PATHS.includes(u.pathname)) return null; // 一覧そのもの。署名で確かめる。
  return u.pathname === PUBKEY_PATH ? "pubkey" : null;
}

// redirectFinding は、比べる対象の要求に、店が回送 (300 番台) を返したときの食い違いを作る。
// 回送の先は、比べられない所かもしれないので、見本の店は回送を使わないものとして、止める側に倒す。
export function redirectFinding(type, url, statusCode) {
  if (statusCode < 300 || statusCode > 399 || kindOf(type, url) === null) return null; // 守り:回送を食い違いにする
  const u = new URL(url);
  return { kind: "not_listed", path: u.pathname + u.search, sha256: "", list_version: 0 };
}

// refreshFinding は、画面 (main_frame・sub_frame) の返事に、読み込み直させる頭 (Refresh) が付いていたときの食い違いを作る。
// 頭は、一覧と比べられない。正しい本文にこの頭を付けて、数秒後に別の中身へ移らせる相手を、通さないためである
// (見回りは、画面を読み終えるとタブを閉じるので、遅らせた読み込み直しを見ない。2026-12-30 の点検)。
// 見本の店は、この頭を使わないものとして、回送と同じに、止める側に倒す。
const DOCUMENT_TYPES = new Set(["main_frame", "sub_frame"]);
export function refreshFinding(type, url, headers) {
  if (!DOCUMENT_TYPES.has(type)) return null;
  if (!(headers ?? []).some((header) => String(header?.name).toLowerCase() === "refresh")) return null; // 守り:読み込み直させる頭を食い違いにする
  const u = new URL(url);
  return { kind: "not_listed", path: u.pathname + u.search, sha256: "", list_version: 0 };
}

// afterWithheld は、食い違いの候補の中身を渡さなかった後に、その要求の終わり方を見て、どう扱うかを返す。
//   "ignore" = 知らせない。利用者が自分で読み込みをやめた (別の所へ移る・読み込み直す・中止) か、拡張が自分で取り消した要求。
//              途中までの中身を一覧と比べても、食い違いとは言えない。
//   "report" = 食い違いとして知らせる。届ききった場合のほか、サーバーの側が途中で切った場合と、終わり方が分からない場合も入れる
//              (すり替えた画面を、わざと途中で切って送られると、拡張の無いブラウザでは、切れた画面の script が動く。Firefox で動かして見つけた)。
// end は { kind: "completed" | "error" | "timeout", error }。Firefox は、利用者がやめた読み込みを NS_BINDING_ABORTED と知らせる。
export function afterWithheld(end, cancelledByUs) {
  if (cancelledByUs) return "ignore";
  if (end.kind === "error" && end.error === "NS_BINDING_ABORTED") return "ignore";
  return "report"; // 守り:サーバーが途中で切った中身も食い違いにする
}

// failedFinding は、見回りで、比べるものを取れなかったときの食い違いを作る (取れなかったことを、合っていたに数えないため)。
export function failedFinding(kind, path) {
  return { kind, path, sha256: "", list_version: 0 };
}

function finding(kind, path, sha256, lists) {
  return { kind, path, sha256, list_version: lists.programs?.version ?? 0 };
}

// listInvalid は、「一覧が無い」という食い違いを作る。比べるのに使う、その一覧が、上限で切れていたときだけ、印 (timedOut) を付ける
// (もう片方の一覧が切れていても、この一覧が取れなかった・署名が合わなかったのなら、遅いだけとは扱わない。2026-12-30 のレビュー)。
function listInvalid(path, sha256, lists, error) {
  const found = finding("list_invalid", path, sha256, lists);
  return error === "timeout" ? { ...found, timedOut: true } : found; // 守り:比べた一覧が上限で切れたときだけ印を付ける
}

// inspect は、応答 1 つを比べる。合えば null、合わなければ食い違い { kind, path, sha256, list_version } を返す。
export async function inspect(lists, type, url, body) {
  const kind = kindOf(type, url);
  if (kind === null) return null;
  const u = new URL(url);
  // 問い合わせの文字列が付いた道は、一覧に無いものとして扱う (同じファイルに、別の中身を返させないため)。
  const path = u.pathname + u.search;
  const hash = await sha256Hex(body);
  if (kind === "program") {
    if (!lists.programs) return listInvalid(path, hash, lists, lists.programsError); // 守り:一覧が無ければ止める側に倒す
    const result = checkProgram(lists.programs, path, hash);
    return result ? finding(result, path, hash, lists) : null;
  }
  if (!lists.pubkeys) return listInvalid(path, hash, lists, lists.pubkeysError); // 守り:公開鍵の一覧が無ければ止める側に倒す
  let key;
  try {
    key = JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(body));
  } catch {
    return finding("pubkey", path, hash, lists);
  }
  return checkPubKey(lists.pubkeys, key?.key_id, "shipping", key?.public_key) ? finding("pubkey", path, hash, lists) : null;
}

// newReport は、受け口へ送る知らせを作る。載せるのは、店の宛先・食い違いの種類・道 (? より前)・ハッシュ・一覧の版・時刻と、
// 重なりを除くための番号である。一覧に無い道を開いたときは、その道と、返事のハッシュが載る。
export function newReport(shop, found, now) {
  const id = [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, "0")).join("");
  // 道が長すぎるか、受け口が受けない文字を含むときは、道を載せない (知らせそのものを落とさないため)。
  // 問い合わせの文字列 (? より後ろ) は、載せない。開いたリンクの中身 (番号や合言葉のことがある) を、受け口へ送らないためである。
  const name = found.path.split("?")[0]; // 守り:知らせに問い合わせの文字列を載せない
  const path = /^\/[\x21-\x7e]{0,300}$/.test(name) ? name : "";
  return { id, shop, kind: found.kind, path, sha256: found.sha256, list_version: found.list_version, at: new Date(now).toISOString() };
}
