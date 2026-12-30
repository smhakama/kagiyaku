// 拡張の「確かめる部分」の試験。Node.js で動かす (sample/ の中で): node --test extension/test/verify.test.mjs
// 材料 (vectors.json) は、Go の試験 (internal/watchlist/vectors_test.go) が作り、Go でも同じ答えになることを見ている。
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { WatchError, checkProgram, checkPubKey, sha256Hex, verifyPrograms, verifyPubKeys } from "../lib/verify.mjs";
import { afterWithheld, failedFinding, inspect, isOwnRequest, kindOf, listsTimedOut, loadLists, newReport, patrolFindings, redirectFinding, refreshFinding, withTimeout } from "../lib/inspect.mjs";

const vectors = JSON.parse(readFileSync(new URL("./vectors.json", import.meta.url), "utf8"));
const bytes = (text) => new TextEncoder().encode(text);

async function verdict(v) {
  const now = Date.parse(v.now);
  try {
    if (v.type === "programs") await verifyPrograms(v.signed, v.root_public_key, v.shop, now);
    else await verifyPubKeys(v.bundle, v.root_public_key, v.shop, now);
    return "ok";
  } catch (e) {
    return e instanceof WatchError ? e.code : "other: " + e;
  }
}

test("材料の件数が、Go の側と同じ (減っていたら、試験が痩せている)", () => {
  assert.equal(vectors.length, 16);
});

for (const v of vectors) {
  test(`Go と同じ答え: ${v.name}`, async () => {
    assert.equal(await verdict(v), v.want);
  });
}

const good = vectors.find((v) => v.name === "プログラムの一覧: 正しい");
const goodKeys = vectors.find((v) => v.name === "公開鍵の一覧: 正しい");
const now = Date.parse(good.now);
const shop = good.shop;

async function lists() {
  return {
    programs: await verifyPrograms(good.signed, good.root_public_key, shop, now),
    pubkeys: await verifyPubKeys(goodKeys.bundle, good.root_public_key, shop, now),
  };
}
const servedKey = (publicKey) => bytes(JSON.stringify({ key_id: "order-2026-12", public_key: publicKey }));
const listedKey = btoa(String.fromCharCode(...new Uint8Array(32).fill(7)));

test("人の公開鍵の形が違えば、通さない", async () => {
  await assert.rejects(verifyPrograms(good.signed, "AAAA", shop, now), (e) => e.code === "signature");
  await assert.rejects(verifyPrograms(good.signed, "***", shop, now), (e) => e.code === "format");
});

test("checkProgram: 合う・書き換え・一覧に無い", async () => {
  const { programs } = await lists();
  assert.equal(checkProgram(programs, "/app.js", await sha256Hex(bytes("app"))), null);
  assert.equal(checkProgram(programs, "/app.js", await sha256Hex(bytes("app2"))), "mismatch");
  assert.equal(checkProgram(programs, "/evil.js", await sha256Hex(bytes("app"))), "not_listed");
  assert.equal(checkProgram(programs, "constructor", "x"), "not_listed");
});

test("checkPubKey: 合う・すり替え・名前が違う・用途が違う", async () => {
  const { pubkeys } = await lists();
  assert.equal(checkPubKey(pubkeys, "order-2026-12", "shipping", listedKey), null);
  assert.equal(checkPubKey(pubkeys, "order-2026-12", "shipping", btoa("x".repeat(32))), "pubkey");
  assert.equal(checkPubKey(pubkeys, "order-2027-01", "shipping", listedKey), "pubkey");
  assert.equal(checkPubKey(pubkeys, "order-2026-12", "billing", listedKey), "pubkey");
});

test("kindOf: 画面を作るものと公開鍵だけを比べる", () => {
  assert.equal(kindOf("main_frame", shop + "/"), "program");
  assert.equal(kindOf("script", shop + "/vendor/@hpke/core/esm/mod.js"), "program");
  assert.equal(kindOf("stylesheet", shop + "/style.css"), "program");
  assert.equal(kindOf("xmlhttprequest", shop + "/api/pubkey"), "pubkey");
  assert.equal(kindOf("xmlhttprequest", shop + "/api/orders"), null);
  assert.equal(kindOf("image", shop + "/favicon.ico"), null);
  assert.equal(kindOf("xmlhttprequest", shop + "/watch/programs.json"), null);
});

// 公開鍵や一覧の道に、画面として動く中身を返されても、通さない (レビューで見つかった抜け)。
test("kindOf: 画面やスクリプトとして読まれるものは、道が公開鍵や一覧でも、プログラムとして比べる", () => {
  for (const type of ["main_frame", "sub_frame", "script", "stylesheet", "object", "xslt"]) {
    assert.equal(kindOf(type, shop + "/api/pubkey"), "program", type);
    assert.equal(kindOf(type, shop + "/watch/programs.json"), "program", type);
  }
  assert.equal(kindOf("image", shop + "/api/pubkey"), null);
});

test("inspect: 公開鍵の道を画面として開くと、本物の鍵が入っていても止める", async () => {
  const l = await lists();
  const html = bytes(JSON.stringify({ key_id: "order-2026-12", public_key: listedKey, x: "<script>evil()</script>" }));
  assert.equal(await inspect(l, "xmlhttprequest", shop + "/api/pubkey", html), null);
  assert.equal((await inspect(l, "main_frame", shop + "/api/pubkey", html)).kind, "not_listed");
  assert.equal((await inspect(l, "main_frame", shop + "/watch/pubkeys.json", html)).kind, "not_listed");
});

test("redirectFinding: 比べる対象への回送は食い違いにし、それ以外は通す", () => {
  assert.deepEqual(redirectFinding("script", shop + "/app.js?x=1", 302), { kind: "not_listed", path: "/app.js?x=1", sha256: "", list_version: 0 });
  assert.equal(redirectFinding("main_frame", shop + "/", 301).path, "/");
  assert.equal(redirectFinding("xmlhttprequest", shop + "/api/pubkey", 307).kind, "not_listed");
  assert.equal(redirectFinding("script", shop + "/app.js", 200), null);
  assert.equal(redirectFinding("script", shop + "/app.js", 404), null);
  assert.equal(redirectFinding("image", shop + "/logo.png", 302), null);
  assert.equal(redirectFinding("xmlhttprequest", shop + "/api/orders", 302), null);
});

test("failedFinding: 取れなかったことを、食い違いとして残す", () => {
  assert.deepEqual(failedFinding("pubkey", "/api/pubkey"), { kind: "pubkey", path: "/api/pubkey", sha256: "", list_version: 0 });
});

// Firefox で見た形: 見回りで開いたタブの本文は、出どころが拡張になる。これを自分の要求として通すと、見回りが本文を比べない。
test("isOwnRequest: 裏の画面からの要求だけを通し、見回りのタブの本文は比べる", () => {
  const own = "moz-extension://1234/";
  assert.equal(isOwnRequest({ tabId: -1, originUrl: own + "background.html" }, own), true);
  assert.equal(isOwnRequest({ tabId: -1, documentUrl: own + "background.html" }, own), true);
  assert.equal(isOwnRequest({ tabId: 7, type: "main_frame", originUrl: own }, own), false);
  assert.equal(isOwnRequest({ tabId: 7, type: "main_frame" }, own), false);
  assert.equal(isOwnRequest({ tabId: 7, type: "script", originUrl: shop + "/" }, own), false);
  assert.equal(isOwnRequest({ tabId: -1, originUrl: shop + "/" }, own), false);
});

test("inspect: 正しい画面と公開鍵では、食い違いが出ない", async () => {
  const l = await lists();
  assert.equal(await inspect(l, "main_frame", shop + "/", bytes("<html>")), null);
  assert.equal(await inspect(l, "script", shop + "/app.js", bytes("app")), null);
  assert.equal(await inspect(l, "xmlhttprequest", shop + "/api/pubkey", servedKey(listedKey)), null);
  assert.equal(await inspect(l, "xmlhttprequest", shop + "/api/orders", bytes("anything")), null);
});

test("inspect: すり替えた画面・足されたスクリプト・問い合わせ付きの道・すり替えた公開鍵を見つける", async () => {
  const l = await lists();
  const swapped = await inspect(l, "main_frame", shop + "/", bytes("<html>evil"));
  assert.deepEqual(swapped, { kind: "mismatch", path: "/", sha256: await sha256Hex(bytes("<html>evil")), list_version: 3 });
  assert.equal((await inspect(l, "script", shop + "/evil.js", bytes("x"))).kind, "not_listed");
  assert.equal((await inspect(l, "script", shop + "/app.js?v=2", bytes("app"))).kind, "not_listed");
  assert.equal((await inspect(l, "main_frame", shop + "/other-page", bytes("<html>"))).kind, "not_listed");
  assert.equal((await inspect(l, "xmlhttprequest", shop + "/api/pubkey", servedKey(btoa("x".repeat(32))))).kind, "pubkey");
  assert.equal((await inspect(l, "xmlhttprequest", shop + "/api/pubkey", bytes("not json"))).kind, "pubkey");
});

test("inspect: 一覧が無いときは、正しい中身でも止める側に倒す", async () => {
  const none = { programs: null, pubkeys: null };
  assert.equal((await inspect(none, "main_frame", shop + "/", bytes("<html>"))).kind, "list_invalid");
  assert.equal((await inspect(none, "xmlhttprequest", shop + "/api/pubkey", servedKey(listedKey))).kind, "list_invalid");
  assert.equal(await inspect(none, "image", shop + "/favicon.ico", bytes("x")), null);
});

test("loadLists: 取りに行く上限で切れた一覧は、取れなかった一覧と分ける。見回りは、その回の「一覧が無い」を食い違いに入れない", async () => {
  const timeout = () => Object.assign(new Error("signal timed out"), { name: "TimeoutError" });
  const serve = (programs, pubkeys) => async (url) => {
    const doc = url.endsWith("/watch/programs.json") ? programs : pubkeys;
    if (doc === "timeout") throw timeout();
    if (doc === undefined) throw new Error("404");
    return doc;
  };
  const slow = await loadLists(serve("timeout", goodKeys.bundle), shop, good.root_public_key, now);
  assert.deepEqual([slow.programs, slow.programsError, slow.pubkeysError], [null, "timeout", null]);
  assert.equal(listsTimedOut(slow), true);
  const slowKeys = await loadLists(serve(good.signed, "timeout"), shop, good.root_public_key, now);
  assert.deepEqual([slowKeys.programsError, slowKeys.pubkeys, slowKeys.pubkeysError], [null, null, "timeout"]);
  assert.equal(listsTimedOut(slowKeys), true);
  const missing = await loadLists(serve(undefined, undefined), shop, good.root_public_key, now);
  assert.equal(listsTimedOut(missing), false);
  const page = (lists) => inspect(lists, "main_frame", shop + "/", bytes("<html>"));
  const key = (lists) => inspect(lists, "xmlhttprequest", shop + "/api/pubkey", servedKey(listedKey));
  // 切れた一覧で比べた回は、「一覧が無い」だけを外す。ほかの食い違いは、捨てない。
  assert.equal((await page(slow)).timedOut, true);
  assert.equal((await key(slowKeys)).timedOut, true);
  const others = [{ kind: "mismatch", path: "/app.js" }, { kind: "pubkey", path: "/api/pubkey" }];
  assert.deepEqual(patrolFindings([await page(slow), ...others]).map((f) => f.kind), ["mismatch", "pubkey"]);
  // 取れなかった一覧 (切れたのではない) で比べた回は、何も外さない。
  assert.deepEqual(patrolFindings([await page(missing), ...others]).map((f) => f.kind), ["list_invalid", "mismatch", "pubkey"]);
  // 印は、比べるのに使った、その一覧で付ける。もう片方の一覧が切れていても、この一覧が取れなかったのなら、遅いだけとは扱わない。
  const lostAndSlow = await loadLists(serve(undefined, "timeout"), shop, good.root_public_key, now);
  assert.deepEqual([lostAndSlow.programsError, lostAndSlow.pubkeysError], ["missing", "timeout"]);
  assert.deepEqual(patrolFindings([await page(lostAndSlow)]).map((f) => f.kind), ["list_invalid"]);
  assert.equal((await key(lostAndSlow)).timedOut, true);
  const slowAndLost = await loadLists(serve("timeout", undefined), shop, good.root_public_key, now);
  assert.deepEqual(patrolFindings([await key(slowAndLost)]).map((f) => f.kind), ["list_invalid"]);
  assert.equal((await page(slowAndLost)).timedOut, true);
});

test("refreshFinding: 画面の返事に、読み込み直させる頭があれば食い違いにし、それ以外は通す", () => {
  const refresh = [{ name: "Content-Type", value: "text/html" }, { name: "Refresh", value: "5; url=/" }];
  assert.deepEqual(refreshFinding("main_frame", shop + "/?x=1", refresh), { kind: "not_listed", path: "/?x=1", sha256: "", list_version: 0 });
  assert.equal(refreshFinding("sub_frame", shop + "/", [{ name: "refresh", value: "0" }]).path, "/");
  assert.equal(refreshFinding("main_frame", shop + "/", [{ name: "Content-Type", value: "text/html" }]), null);
  assert.equal(refreshFinding("main_frame", shop + "/", undefined), null);
  assert.equal(refreshFinding("script", shop + "/app.js", refresh), null);
  assert.equal(refreshFinding("xmlhttprequest", shop + "/api/pubkey", refresh), null);
});

test("withTimeout: 上限で切れたら TimeoutError にする。切れる前の誤りと結果は、そのまま返す", async () => {
  // 本文を読んでいる途中で切れたときに、ブラウザが別の名前 (AbortError) の誤りを投げても、TimeoutError にする。
  const hang = (signal) => new Promise((_, reject) => signal.addEventListener("abort", () => reject(Object.assign(new Error("aborted"), { name: "AbortError" }))));
  await assert.rejects(withTimeout(20, hang), { name: "TimeoutError" });
  await assert.rejects(withTimeout(1000, async () => { throw Object.assign(new Error("aborted"), { name: "AbortError" }); }), { name: "AbortError" });
  assert.equal(await withTimeout(1000, async () => 7), 7);
  // 抜けた後は、どの抜け方でも、要求を打ち切る (誤りで抜けた返事の本文を、開いたままにしない)。
  let kept;
  await assert.rejects(withTimeout(1000, async (signal) => { kept = signal; throw new Error("status 404"); }), { message: "status 404" });
  assert.equal(kept.aborted, true);
});

test("loadLists: 取れない・署名が合わない・期限切れを、理由つきで null にする", async () => {
  const serve = (programs, pubkeys) => async (url) => {
    const doc = url.endsWith("/watch/programs.json") ? programs : pubkeys;
    if (doc === undefined) throw new Error("404");
    return doc;
  };
  const ok = await loadLists(serve(good.signed, goodKeys.bundle), shop, good.root_public_key, now);
  assert.equal(ok.programs.version, 3);
  assert.equal(ok.pubkeys.keys.length, 1);
  const missing = await loadLists(serve(undefined, undefined), shop, good.root_public_key, now);
  assert.deepEqual([missing.programs, missing.programsError, missing.pubkeys, missing.pubkeysError], [null, "missing", null, "missing"]);
  const tampered = vectors.find((v) => v.want === "signature" && v.type === "programs").signed;
  const bad = await loadLists(serve(tampered, goodKeys.bundle), shop, good.root_public_key, now);
  assert.deepEqual([bad.programs, bad.programsError], [null, "signature"]);
  assert.equal(bad.pubkeys.keys.length, 1);
  const late = await loadLists(serve(good.signed, goodKeys.bundle), shop, good.root_public_key, now + 30 * 24 * 3600 * 1000);
  assert.deepEqual([late.programsError, late.pubkeysError], ["expired", "expired"]);
  // 店が自分で名乗った別の鍵では、通らない (鍵は登録簿から取る)。
  const otherRoot = btoa(String.fromCharCode(...new Uint8Array(32).fill(9)));
  const other = await loadLists(serve(good.signed, goodKeys.bundle), shop, otherRoot, now);
  assert.deepEqual([other.programsError, other.pubkeysError], ["signature", "signature"]);
});

test("newReport: 決めた項目だけを載せ、番号は毎回変わる", () => {
  const found = { kind: "mismatch", path: "/app.js", sha256: "0".repeat(64), list_version: 3 };
  const a = newReport(shop, found, now);
  const b = newReport(shop, found, now);
  assert.deepEqual(Object.keys(a).sort(), ["at", "id", "kind", "list_version", "path", "sha256", "shop"]);
  assert.match(a.id, /^[0-9a-f]{32}$/);
  assert.notEqual(a.id, b.id);
  assert.equal(a.at, new Date(now).toISOString());
  assert.equal(newReport(shop, { ...found, path: "/" + "a".repeat(400) }, now).path, "");
  assert.equal(newReport(shop, { ...found, path: "/日本語" }, now).path, "");
});

// 2026-12-29 の点検 (A8): 問い合わせの文字列つきで開いた画面の道を、丸ごと送っていた。
test("newReport: 問い合わせの文字列 (? より後ろ) は、知らせに載せない", () => {
  const found = { kind: "not_listed", path: "/?token=abc123&order=42", sha256: "0".repeat(64), list_version: 3 };
  const report = newReport(shop, found, now);
  assert.equal(report.path, "/");
  assert.ok(!JSON.stringify(report).includes("abc123"));
  assert.equal(newReport(shop, { ...found, path: "/app.js?v=2" }, now).path, "/app.js");
  // 長さは、? より前で見る。
  assert.equal(newReport(shop, { ...found, path: "/a?" + "x".repeat(400) }, now).path, "/a");
});

// Firefox で見た形: 利用者がやめた読み込みは NS_BINDING_ABORTED、サーバーが途中で切ると NS_ERROR_NET_PARTIAL_TRANSFER。
test("afterWithheld: 利用者がやめた読み込みは知らせず、サーバーが途中で切った中身は食い違いにする", () => {
  assert.equal(afterWithheld({ kind: "completed" }, false), "report");
  assert.equal(afterWithheld({ kind: "error", error: "NS_BINDING_ABORTED" }, false), "ignore");
  assert.equal(afterWithheld({ kind: "error", error: "NS_ERROR_NET_PARTIAL_TRANSFER" }, false), "report");
  assert.equal(afterWithheld({ kind: "error", error: "NS_ERROR_NET_RESET" }, false), "report");
  assert.equal(afterWithheld({ kind: "error" }, false), "report");
  assert.equal(afterWithheld({ kind: "timeout" }, false), "report");
  // 拡張が自分で取り消した要求 (回送) は、どの終わり方でも、もう 1 度は知らせない。
  assert.equal(afterWithheld({ kind: "completed" }, true), "ignore");
  assert.equal(afterWithheld({ kind: "error", error: "NS_ERROR_ABORT" }, true), "ignore");
});
