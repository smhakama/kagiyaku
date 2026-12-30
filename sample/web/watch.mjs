// 画面に入れる検査。画面が自分で、プログラムと公開鍵を、店の署名つきの一覧と比べる (拡張の無い端末でも動く)。
//
// 検討中の見本であり、専門家の点検を受けていない。この検査の限り:
//   - この検査は、画面と一緒に配られる。画面ごと替えられると、検査ごと外される。
//   - プログラムは、届いて動いているものではなく、取り直したものを比べる。サーバーが、取り直しにだけ
//     正しいものを返せば、見逃す。気づけるのは、店の更新の間違いと、一部だけの雑な書き換えである。
//   - 公開鍵は、封に実際に使う値を比べる。公開鍵だけのすり替えには、拡張の無い端末でも気づける見込みである。
// spec: docs/spec/design-skeleton.md §10.2・§10.3
import { checkProgram, checkPubKey, sha256Hex, verifyPrograms, verifyPubKeys } from "./watch-verify.mjs";

// 検査の設定 (人の鍵の公開鍵・受け口の宛先) を配る道。画面 (app.js) が、プログラムとして読み込む。
// 見守りを入れていない置き場では、外向きのサーバーが「設定なし」(null) を配る。読み込めないときは、画面が動かない
// (読み込めないことを「設定なし」と同じに扱うと、この 1 つを配らないだけで、検査を黙って外せる。Firefox で動かして見つけた)。
export const CONFIG_PATH = "/watch-config.mjs";
export const PROGRAMS_PATH = "/watch/programs.json";
export const PUBKEYS_PATH = "/watch/pubkeys.json";
export const PUBKEY_PATH = "/api/pubkey";
// 1 回の検査で送る知らせの上限。全部のファイルが食い違っても、受け口をあふれさせない。
export const MAX_REPORTS = 3;

// 署名 (Ed25519) を確かめる機能がブラウザにあるかを試すための、公開の試験用の公開鍵 (RFC 8032 の 7.1 の TEST 1)。
const PROBE_KEY = "d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a";

async function canVerify() {
  try {
    const raw = Uint8Array.from(PROBE_KEY.match(/../g), (pair) => parseInt(pair, 16));
    await crypto.subtle.importKey("raw", raw, { name: "Ed25519" }, false, ["verify"]);
    return true;
  } catch {
    return false;
  }
}

// newReport は、受け口へ送る知らせを作る (拡張の知らせと同じ形)。載せるのは、食い違ったファイルの名前・ハッシュ・
// 一覧の版・時刻と、重なりを除くための番号だけである。注文の中身は載せない。
export function newReport(shop, found, now) {
  const id = [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, "0")).join("");
  return { id, shop, kind: found.kind, path: found.path, sha256: found.sha256, list_version: found.list_version, at: new Date(now).toISOString() };
}

// createWatch は、検査を作る。origin は店 (画面の出どころ)、fetchFn はブラウザの fetch、now は今の時刻 (ミリ秒) を返す関数。
// 検査の答えは { ok, reason, findings, reported, done }:
//   ok = true         合っていた
//   reason = "found"  食い違いを見つけた (findings に中身)
//   reason = "unable" 検査を終えられなかった。サーバーが返事をしたうえで、一覧が無い・署名が合わない・期限切れのときは、
//                     食い違いとして知らせる (findings に中身)。取りに行くこと自体が失敗したとき (回線が切れた・利用者が
//                     読み込みをやめた・サーバーが切った・中身の途中で切れた) は、画面からは見分けられないので、知らせない
//                     (findings は空)。サーバーの一時の不具合 (500 番台・408・429) も、知らせない
//   reason = "unsupported" ブラウザに、署名を確かめる機能が無い (知らせは送らない)
//   reported = 受け口に送ろうとした知らせの件数。done = 送り終えるのを待つための約束 (画面は、待たずに結果を表示する)
// ok でないとき、画面は注文させない (店が決める値。見本は「させない」にしている)。
// takeMs は、店から 1 つ取るのを待つ上限。返事を終わらせない相手に、検査を待たされたままにされないようにする (Firefox で動かして見つけた)。
export function createWatch({ origin, config, fetchFn, now = () => Date.now(), takeMs = 15000 }) {
  const receivers = Array.isArray(config.receivers) ? config.receivers : [];

  // take は、店から 1 つ取り、中身まで受け取る。答えは { ok, status, bytes }。
  // 取りに行くこと自体が失敗したとき・中身の途中で切れたとき・サーバーの一時の不具合 (500 番台・408・429) のときは、null を返す。
  // 回送 (300 番台) は、先へ進まずに受け取る (ブラウザでは、中身の無い、ok でない返事になる)。見本の店は回送を使わないので、
  // 断られたファイルと同じく、食い違いにする (回送を「取りに行けなかった」にすると、スクリプトを別の所へ回送するすり替えを、
  // 知らせなくなる。Firefox で動かして見つけた)。
  async function take(path) {
    // 上限で切れたときも、「取りに行けなかった」(null) にする。誤りの名前は、ブラウザによって違うので、見ない。
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), takeMs); // 守り:終わらない返事を待ちつづけない
    try {
      const response = await fetchFn(origin + path, { cache: "no-store", redirect: "manual", signal: controller.signal });
      if (response.status >= 500 || response.status === 408 || response.status === 429) return null; // 守り:サーバーの一時の不具合を食い違いとして知らせない
      return { ok: response.ok, status: response.status, bytes: new Uint8Array(await response.arrayBuffer()) };
    } catch {
      return null; // 守り:取りに行けなかっただけのものを食い違いとして知らせない
    } finally {
      clearTimeout(timer);
      controller.abort(); // 読まずに抜けた返事の本文を、開いたままにしない (読み終えた後なら、何も起きない)
    }
  }
  const asJson = (bytes) => JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(bytes));
  const unable = () => ({ ok: false, reason: "unable", findings: [], reported: 0, done: Promise.resolve() });
  const unsupported = () => ({ ok: false, reason: "unsupported", findings: [], reported: 0, done: Promise.resolve() });
  const fine = () => ({ ok: true, reason: "", findings: [], reported: 0, done: Promise.resolve() });

  // 受け口は、画面とは別の宛先にある。返事は読めない送り方 (no-cors) にして、受け口の側に、画面のための特別な返事を足さない。
  // 届いたかどうかは、画面からは分からない。送り終えるのを待たずに、検査の答えを返す
  // (受け口が返事をしないときに、本人への表示が遅れないように。Firefox で動かして見つけた)。
  function stop(reason, findings) {
    const sending = [];
    const picked = findings.slice(0, MAX_REPORTS); // 守り:知らせの数に上限
    for (const found of picked) {
      const body = JSON.stringify(newReport(origin, found, now()));
      for (const receiver of receivers) { // 守り:受け口の全部に送る
        sending.push(Promise.resolve()
          .then(() => fetchFn(receiver + "/reports", { method: "POST", mode: "no-cors", credentials: "omit", keepalive: true, body }))
          .catch(() => {}));
      }
    }
    return { ok: false, reason, findings, reported: picked.length, done: Promise.all(sending).then(() => {}) };
  }

  // checkPrograms は、プログラムの一覧に載っているファイルを取り直して、ハッシュを比べる。
  async function checkPrograms() {
    if (!(await canVerify())) return unsupported();
    const listed = await take(PROGRAMS_PATH);
    if (listed === null) return unable(); // 守り:一覧を取りに行けなければ注文させない
    let programs;
    try {
      if (!listed.ok) throw new Error("status " + listed.status);
      programs = await verifyPrograms(asJson(listed.bytes), config.root_public_key, origin, now());
    } catch {
      return stop("unable", [{ kind: "list_invalid", path: PROGRAMS_PATH, sha256: "", list_version: 0 }]); // 守り:一覧を確かめられなければ注文させない
    }
    const FAILED = Symbol("failed");
    const results = await Promise.all(Object.keys(programs.files).map(async (path) => {
      const response = await take(path);
      if (response === null) return FAILED;
      // サーバーが「無い」などと返したファイルは、食い違いにする。
      if (!response.ok) return { kind: "mismatch", path, sha256: "", list_version: programs.version }; // 守り:サーバーが断ったファイルを合ったことにしない
      const hash = await sha256Hex(response.bytes);
      const kind = checkProgram(programs, path, hash);
      return kind ? { kind, path, sha256: hash, list_version: programs.version } : null;
    }));
    const findings = results.filter((found) => found !== null && found !== FAILED);
    if (findings.length > 0) return stop("found", findings);
    return results.includes(FAILED) ? unable() : fine(); // 守り:取り直せなかったファイルがあれば合ったことにしない
  }

  // checkKey は、封に使おうとしている公開鍵 (/api/pubkey の返事そのもの) を、公開鍵の一覧と比べる。
  async function checkKey(key) {
    if (!(await canVerify())) return unsupported();
    const listed = await take(PUBKEYS_PATH);
    if (listed === null) return unable(); // 守り:公開鍵の一覧を取りに行けなければ封をさせない
    let list;
    try {
      if (!listed.ok) throw new Error("status " + listed.status);
      list = await verifyPubKeys(asJson(listed.bytes), config.root_public_key, origin, now());
    } catch {
      return stop("unable", [{ kind: "list_invalid", path: PUBKEYS_PATH, sha256: "", list_version: 0 }]); // 守り:公開鍵の一覧を確かめられなければ封をさせない
    }
    if (checkPubKey(list, key?.key_id, "shipping", key?.public_key) === null) return fine();
    return stop("found", [{ kind: "pubkey", path: PUBKEY_PATH, sha256: "", list_version: 0 }]);
  }

  return { checkPrograms, checkKey };
}
