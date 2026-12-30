// 画面に入れる検査 (web/watch.mjs) の試験。Node.js で動かす (sample/ の中で): node --test web/test/watch.test.mjs
// 一覧の材料は、拡張の試験と同じもの (extension/test/vectors.json。Go の試験が作る) を使う。
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { CONFIG_PATH, MAX_REPORTS, createWatch, newReport } from "../watch.mjs";

const read = (path) => readFileSync(new URL(path, import.meta.url));
const vectors = JSON.parse(read("../../extension/test/vectors.json").toString("utf8"));
const good = vectors.find((v) => v.name === "プログラムの一覧: 正しい");
const goodKeys = vectors.find((v) => v.name === "公開鍵の一覧: 正しい");
const expired = vectors.find((v) => v.name === "プログラムの一覧: 期限のちょうどの時刻");
const otherKey = vectors.find((v) => v.name === "プログラムの一覧: 別の鍵で署名した");
const shop = good.shop;
const RECEIVERS = ["http://127.0.0.1:8099", "http://127.0.0.1:8100"];
const listedKey = { key_id: "order-2026-12", public_key: btoa(String.fromCharCode(...new Uint8Array(32).fill(7))) };

// shopOf は、店の役の fetch を作る。files は「道 → 中身」。送られた知らせは sent にたまる。
function shopOf(files, { programs = good.signed, pubkeys = goodKeys.bundle, now = Date.parse(good.now) } = {}) {
  const sent = [];
  const asked = [];
  const answers = { "/watch/programs.json": programs, "/watch/pubkeys.json": pubkeys };
  const fetchFn = async (url, options = {}) => {
    asked.push({ url, options });
    for (const receiver of RECEIVERS) {
      if (url === receiver + "/reports") {
        sent.push({ receiver, options, report: JSON.parse(options.body) });
        return { ok: false, status: 0 }; // 返事は読めない (no-cors)
      }
    }
    assert.ok(url.startsWith(shop), "店と受け口のほかへ、取りに行かない: " + url);
    const path = url.slice(shop.length);
    if (path in answers) {
      if (answers[path] instanceof Error) throw answers[path];
      if (answers[path] === null) return { ok: false, status: 404, arrayBuffer: async () => new ArrayBuffer(0) };
      if (typeof answers[path].arrayBuffer === "function") return answers[path];
      return { ok: true, status: 200, arrayBuffer: async () => new TextEncoder().encode(JSON.stringify(answers[path])).buffer };
    }
    if (!(path in files)) return { ok: false, status: 404, arrayBuffer: async () => new ArrayBuffer(0) };
    if (files[path] instanceof Error) throw files[path];
    if (typeof files[path] === "object") return files[path];
    return { ok: true, status: 200, arrayBuffer: async () => new TextEncoder().encode(files[path]).buffer };
  };
  const watch = createWatch({ origin: shop, config: { root_public_key: good.root_public_key, receivers: RECEIVERS }, fetchFn, now: () => now });
  return { watch, sent, asked };
}
const RIGHT = { "/": "<html>", "/app.js": "app" };
// settled は、知らせを送り終えるのを待ち、答えから、待つための約束 (done) を外す。
async function settled(checking) {
  const { done, ...rest } = await checking;
  assert.ok(done instanceof Promise);
  await done;
  return rest;
}

test("確かめる部品は、拡張のものと同じ中身 (片方だけを直していない)", () => {
  assert.ok(read("../watch-verify.mjs").equals(read("../../extension/lib/verify.mjs")));
});

test("プログラム: 取り直した中身が一覧と合えば、合ったとし、知らせを送らない", async () => {
  const { watch, sent, asked } = shopOf(RIGHT);
  assert.deepEqual(await settled(watch.checkPrograms()), { ok: true, reason: "", findings: [], reported: 0 });
  assert.equal(sent.length, 0);
  // 一覧と、一覧に載っているファイルの全部を、手元の控えを使わずに取り直している。
  const got = asked.map((a) => a.url.slice(shop.length)).sort();
  assert.deepEqual(got, ["/", "/app.js", "/watch/programs.json"]);
  for (const a of asked) {
    const { signal, ...rest } = a.options;
    assert.deepEqual(rest, { cache: "no-store", redirect: "manual" });
    assert.ok(signal instanceof AbortSignal); // 待つ上限のための合図
  }
});

test("プログラム: 1 つでも食い違えば、注文させず、受け口の全部に知らせる", async () => {
  const { watch, sent } = shopOf({ "/": "<html>", "/app.js": "app2" });
  const checked = await settled(watch.checkPrograms());
  assert.equal(checked.ok, false);
  assert.equal(checked.reason, "found");
  assert.equal(checked.reported, 1);
  assert.equal(checked.findings.length, 1);
  assert.equal(checked.findings[0].kind, "mismatch");
  assert.equal(checked.findings[0].path, "/app.js");
  assert.match(checked.findings[0].sha256, /^[0-9a-f]{64}$/);
  assert.equal(checked.findings[0].list_version, 3);
  assert.deepEqual(sent.map((s) => s.receiver).sort(), RECEIVERS);
  assert.equal(sent[0].report.id, sent[1].report.id, "同じ知らせは、どの受け口にも同じ番号で送る (重なりを除けるように)");
  assert.deepEqual(Object.keys(sent[0].report).sort(), ["at", "id", "kind", "list_version", "path", "sha256", "shop"]);
  assert.equal(sent[0].report.shop, shop);
  assert.deepEqual(sent[0].options, { method: "POST", mode: "no-cors", credentials: "omit", keepalive: true, body: sent[0].options.body });
});

test("プログラム: 400 番台 (408・429 のほか) を返されたファイルは、食い違いとして知らせる", async () => {
  for (const code of [400, 403, 409, 428, 430, 499]) {
    const { watch, sent } = shopOf({ "/": "<html>", "/app.js": { ok: false, status: code, arrayBuffer: async () => new ArrayBuffer(0) } });
    assert.equal((await settled(watch.checkPrograms())).reason, "found", String(code));
    assert.equal(sent.length, 2);
  }
});

test("プログラム: サーバーが「無い」と返したファイルは、食い違いとして知らせる", async () => {
  const { watch, sent } = shopOf({ "/": "<html>" });
  const checked = await settled(watch.checkPrograms());
  assert.equal(checked.ok, false);
  assert.equal(checked.reason, "found");
  assert.deepEqual(checked.findings, [{ kind: "mismatch", path: "/app.js", sha256: "", list_version: 3 }]);
  assert.equal(sent.length, 2);
});

// 回送を「取りに行けなかった」にすると、スクリプトを別の所へ回送するすり替えを、知らせなくなる (Firefox で動かして見つけた)。
test("回送 (300 番台) を返されたファイルと一覧は、食い違いとして知らせる", async () => {
  // ブラウザは、先へ進まない回送を、中身の無い返事 (status 0・type "opaqueredirect") にする。Node.js は、300 番台の返事そのものを返す。
  const inBrowser = { ok: false, status: 0, type: "opaqueredirect", arrayBuffer: async () => new ArrayBuffer(0) };
  const inNode = { ok: false, status: 302, arrayBuffer: async () => new ArrayBuffer(0) };
  for (const redirect of [inBrowser, inNode]) {
    const file = shopOf({ "/": "<html>", "/app.js": redirect });
    const checked = await settled(file.watch.checkPrograms());
    assert.equal(checked.reason, "found");
    assert.deepEqual(checked.findings, [{ kind: "mismatch", path: "/app.js", sha256: "", list_version: 3 }]);
    assert.equal(file.sent.length, 2);
    const list = shopOf(RIGHT, { programs: redirect });
    assert.equal((await settled(list.watch.checkPrograms())).findings[0].kind, "list_invalid");
    assert.equal(list.sent.length, 2);
    const keys = shopOf(RIGHT, { pubkeys: redirect });
    assert.equal((await settled(keys.watch.checkKey(listedKey))).findings[0].kind, "list_invalid");
    assert.equal(keys.sent.length, 2);
  }
});

// 利用者が読み込みをやめた・回線が切れた・サーバーが切った、を画面からは見分けられない (Firefox で、読み込み直しただけで知らせが出た)。
test("取りに行くこと自体が失敗したら、注文させないが、食い違いとして知らせない", async () => {
  const failed = { ok: false, reason: "unable", findings: [], reported: 0 };
  const cut = { ok: true, status: 200, arrayBuffer: async () => { throw new Error("cut"); } };
  for (const files of [{ "/": "<html>", "/app.js": new Error("net") }, { "/": "<html>", "/app.js": cut }]) {
    const { watch, sent } = shopOf(files);
    assert.deepEqual(await settled(watch.checkPrograms()), failed);
    assert.equal(sent.length, 0);
  }
  // 一覧も同じ: 取りに行けない・中身の途中で切れた (Firefox で、一覧の途中で読み込み直すと知らせが出た)・500 番台。
  const cutList = { ok: true, status: 200, arrayBuffer: async () => { throw new Error("cut"); } };
  const busy = { ok: false, status: 503, arrayBuffer: async () => new ArrayBuffer(0) };
  const tooMany = { ok: false, status: 429, arrayBuffer: async () => new ArrayBuffer(0) };
  const status = (code) => ({ ok: false, status: code, arrayBuffer: async () => new ArrayBuffer(0) });
  for (const files of [{ "/": "<html>", "/app.js": busy }, { "/": "<html>", "/app.js": tooMany }, { "/": "<html>", "/app.js": status(408) }, { "/": "<html>", "/app.js": status(500) }]) {
    const { watch, sent } = shopOf(files);
    assert.deepEqual(await settled(watch.checkPrograms()), failed);
    assert.equal(sent.length, 0);
  }
  for (const options of [{ programs: new Error("net") }, { pubkeys: new Error("net") }, { programs: cutList }, { pubkeys: cutList }, { programs: busy }, { pubkeys: busy }]) {
    const { watch, sent } = shopOf(RIGHT, options);
    const checked = options.programs ? await settled(watch.checkPrograms()) : await settled(watch.checkKey(listedKey));
    assert.deepEqual(checked, failed);
    assert.equal(sent.length, 0);
  }
});

test("取り直せなかったファイルがあっても、ほかのファイルの食い違いは知らせる", async () => {
  const { watch, sent } = shopOf({ "/": "swapped", "/app.js": new Error("net") });
  const checked = await settled(watch.checkPrograms());
  assert.equal(checked.reason, "found");
  assert.deepEqual(checked.findings.map((found) => found.path), ["/"]);
  assert.equal(sent.length, 2);
});

test("プログラム: 一覧を取れない・署名が合わない・期限切れなら、検査を終えられないとして、注文させない", async () => {
  const cases = [
    { programs: null },
    { programs: otherKey.signed },
    { programs: expired.signed, now: Date.parse(expired.now) },
    { programs: { payload: "e30=", signature: "AA==" } },
    { programs: { ok: true, status: 200, arrayBuffer: async () => new TextEncoder().encode("<html>not json").buffer } },
  ];
  for (const options of cases) {
    const { watch, sent } = shopOf(RIGHT, options);
    const checked = await settled(watch.checkPrograms());
    assert.equal(checked.ok, false);
    assert.equal(checked.reason, "unable");
    assert.deepEqual(checked.findings, [{ kind: "list_invalid", path: "/watch/programs.json", sha256: "", list_version: 0 }]);
    assert.equal(checked.reported, 1);
    assert.equal(sent.length, 2);
  }
});

test("ブラウザに署名を確かめる機能が無ければ、注文させないが、知らせは送らない", async () => {
  const original = crypto.subtle.importKey;
  crypto.subtle.importKey = async () => { throw new Error("NotSupportedError"); };
  try {
    const { watch, sent, asked } = shopOf(RIGHT);
    for (const checked of [await settled(watch.checkPrograms()), await settled(watch.checkKey(listedKey))]) {
      assert.deepEqual(checked, { ok: false, reason: "unsupported", findings: [], reported: 0 });
    }
    assert.equal(sent.length, 0);
    assert.equal(asked.length, 0);
  } finally {
    crypto.subtle.importKey = original;
  }
});

// signedPrograms は、この試験の中で作った鍵で、ファイルの多い一覧に署名する (材料の一覧は、ファイルが 2 つしか無いため)。
async function signedPrograms(files) {
  const pair = await crypto.subtle.generateKey({ name: "Ed25519" }, true, ["sign", "verify"]);
  const b64 = (bytes) => btoa(String.fromCharCode(...new Uint8Array(bytes)));
  const payload = new TextEncoder().encode(JSON.stringify({ kind: "programs", shop, version: 9, issued_at: good.now, expires_at: "2099-01-01T00:00:00Z", files }));
  const head = new TextEncoder().encode("kagiyaku-watch/v1/programs\n");
  const message = new Uint8Array(head.length + payload.length);
  message.set(head);
  message.set(payload, head.length);
  return {
    rootPublicKey: b64(await crypto.subtle.exportKey("raw", pair.publicKey)),
    signed: { payload: b64(payload), signature: b64(await crypto.subtle.sign({ name: "Ed25519" }, pair.privateKey, message)) },
  };
}

test("プログラム: 食い違いが多くても、知らせは上限まで", async () => {
  assert.equal(MAX_REPORTS, 3);
  const paths = ["/", "/a.js", "/b.js", "/c.js", "/d.js"];
  const { rootPublicKey, signed } = await signedPrograms(Object.fromEntries(paths.map((path) => [path, "0".repeat(64)])));
  const sent = [];
  const fetchFn = async (url, options) => {
    if (url.endsWith("/reports")) return void sent.push(JSON.parse(options.body));
    if (url === shop + "/watch/programs.json") return { ok: true, status: 200, arrayBuffer: async () => new TextEncoder().encode(JSON.stringify(signed)).buffer };
    return { ok: true, status: 200, arrayBuffer: async () => new TextEncoder().encode("swapped").buffer };
  };
  const watch = createWatch({ origin: shop, config: { root_public_key: rootPublicKey, receivers: RECEIVERS }, fetchFn, now: () => Date.parse(good.now) });
  const checked = await settled(watch.checkPrograms());
  assert.equal(checked.ok, false);
  assert.equal(checked.findings.length, 5);
  assert.equal(checked.reported, 3);
  assert.equal(sent.length, 6);
  assert.equal(new Set(sent.map((report) => report.id)).size, 3);
});

test("公開鍵: 封に使う鍵が一覧と合えば、合ったとする", async () => {
  const { watch, sent } = shopOf(RIGHT);
  assert.deepEqual(await settled(watch.checkKey(listedKey)), { ok: true, reason: "", findings: [], reported: 0 });
  assert.equal(sent.length, 0);
});

test("公開鍵: 中身だけ替えた鍵・名前の違う鍵・形の無い返事では、封をさせず、知らせる", async () => {
  const swapped = btoa(String.fromCharCode(...new Uint8Array(32).fill(9)));
  for (const key of [{ ...listedKey, public_key: swapped }, { ...listedKey, key_id: "order-2026-11" }, {}, null]) {
    const { watch, sent } = shopOf(RIGHT);
    const checked = await settled(watch.checkKey(key));
    assert.equal(checked.ok, false);
    assert.equal(checked.reason, "found");
    assert.deepEqual(checked.findings, [{ kind: "pubkey", path: "/api/pubkey", sha256: "", list_version: 0 }]);
    assert.equal(sent.length, 2);
    assert.equal(sent[0].report.kind, "pubkey");
  }
});

test("公開鍵: 一覧を確かめられなければ、封をさせない", async () => {
  for (const pubkeys of [null, { list: goodKeys.bundle.list, endorsement: good.signed }]) {
    const { watch, sent } = shopOf(RIGHT, { pubkeys });
    const checked = await settled(watch.checkKey(listedKey));
    assert.equal(checked.ok, false);
    assert.equal(checked.reason, "unable");
    assert.equal(checked.findings[0].kind, "list_invalid");
    assert.equal(sent.length, 2);
  }
});

test("受け口が返事をしなくても、検査の答えは待たずに返す (本人への表示を遅らせない)", async () => {
  let asked = 0;
  const fetchFn = async (url) => {
    if (url.endsWith("/reports")) {
      asked++;
      return new Promise(() => {}); // 返事をしない受け口
    }
    return { ok: false, status: 404, arrayBuffer: async () => new ArrayBuffer(0) };
  };
  const watch = createWatch({ origin: shop, config: { root_public_key: good.root_public_key, receivers: RECEIVERS }, fetchFn, now: () => Date.parse(good.now) });
  const checked = await watch.checkPrograms();
  assert.equal(checked.ok, false);
  assert.equal(checked.reason, "unable");
  assert.equal(checked.reported, 1);
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(asked, 2, "答えを返した後も、受け口へは送っている");
});

test("受け口へ送れなくても、検査の答えは返す (注文させない)", async () => {
  const fetchFn = async (url) => {
    if (url.endsWith("/reports")) throw new Error("down");
    return { ok: false, status: 404, arrayBuffer: async () => new ArrayBuffer(0) };
  };
  const watch = createWatch({ origin: shop, config: { root_public_key: good.root_public_key, receivers: RECEIVERS }, fetchFn, now: () => Date.parse(good.now) });
  const checked = await settled(watch.checkPrograms());
  assert.equal(checked.ok, false);
  assert.equal(checked.reason, "unable");
});

test("知らせの形: 拡張の知らせと同じ項目で、番号は 32 桁の 16 進", () => {
  const report = newReport(shop, { kind: "pubkey", path: "/api/pubkey", sha256: "", list_version: 0 }, Date.parse("2026-12-29T00:00:00Z"));
  assert.match(report.id, /^[0-9a-f]{32}$/);
  assert.deepEqual({ ...report, id: "" }, { id: "", shop, kind: "pubkey", path: "/api/pubkey", sha256: "", list_version: 0, at: "2026-12-29T00:00:00.000Z" });
});

// 設定を読み込めないことを「設定なし」と同じに扱うと、設定を配らないだけで、検査を黙って外せる (Firefox で動かして見つけた)。
// ブラウザは、読み込み直しの後に、ボタンの「押せる」状態を戻すことがある。検査が済む前の送信を、画面が受けないこと。
test("画面は、用意が済む前と、検査が通らなかった後の送信を受けない", () => {
  const app = read("../app.js").toString("utf8");
  assert.match(app, /event\.preventDefault\(\);\n  if \(!ready \|\| watchStopped\) return;/);
  assert.equal(app.match(/ready = true;/g).length, 1);
  assert.match(app, /if \(!watchStopped\) \{\n  ready = true;/);
  assert.match(read("../index.html").toString("utf8"), /<button type="submit" id="submit-button" autocomplete="off" disabled>/);
});

test("設定は、画面が、プログラムとして読み込む (読み込めなければ、画面ごと動かない)", () => {
  assert.equal(CONFIG_PATH, "/watch-config.mjs");
  const app = read("../app.js").toString("utf8");
  assert.match(app, /^import watchConfig from "\/watch-config\.mjs";$/m);
  assert.doesNotMatch(app, /import\(/, "設定を、失敗しても先へ進める読み込み方で読んでいない");
  assert.doesNotMatch(read("../watch.mjs").toString("utf8"), /import\(/);
});

test("終わらない返事: 上限で切って、検査を「終えられなかった」にする (待たされたままにならない)", async () => {
  // 返事の頭も本文も、いつまでも返さない相手。切られたら、ブラウザと同じに、誤りで終わる。
  const fetchFn = (_url, options) => new Promise((_, reject) => {
    options.signal.addEventListener("abort", () => reject(Object.assign(new Error("aborted"), { name: "AbortError" })));
  });
  const watch = createWatch({ origin: shop, config: { root_public_key: good.root_public_key, receivers: RECEIVERS }, fetchFn, now: () => Date.parse(good.now), takeMs: 20 });
  const hung = new Promise((resolve) => setTimeout(() => resolve({ reason: "待たされたまま" }), 1000));
  assert.equal((await Promise.race([watch.checkPrograms(), hung])).reason, "unable");
  assert.equal((await Promise.race([watch.checkKey({ key_id: "k", public_key: "p" }), hung])).reason, "unable");
});
