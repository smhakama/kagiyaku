// 見守りの拡張の見本 (Firefox だけ。手元で一時的に読み込む)。
// 登録簿に載った店について、届いた画面のファイルと公開鍵を、署名の付いた一覧と比べる。
// 食い違えば、中身を画面に渡さず、本人に知らせ、全部の受け口に知らせを送る。
// 店の端末として使うとき (store-terminal.json があるとき) は、決めた間隔で画面を開き、結果を店の机に届ける。
//
// 検討中の見本であり、専門家の点検を受けていない。比べる決まりは lib/ にある。ここは、ブラウザの口とつなぐだけである。
// spec: docs/spec/design-skeleton.md §10.2・§10.3
import { PUBKEY_PATH, afterWithheld, failedFinding, inspect, isOwnRequest, kindOf, listsTimedOut, loadLists, newReport, patrolFindings, redirectFinding, refreshFinding, withTimeout } from "./lib/inspect.mjs";

// 見本の対象は、この機械の中の店だけである (manifest.json の権限と同じ)。
const URLS = ["http://127.0.0.1/*", "http://localhost/*"];
const OWN = browser.runtime.getURL("");
const PATROL_LOAD_MS = 15000;
// 一覧と公開鍵を取りに行く 1 回の上限。返事を少しずつ送って終わらせない相手に、いつまでも待たされないようにする
// (待たされると、見回りが机に何も届けなくなり、次の見回りも始まらない。2026-12-30 の点検)。
// 見回りでは、切れた回を「終わらなかった見回り」として机に届ける (遅いだけで、1 回で受付を止めない)。顧客の画面では、取れなかったときと同じに扱う。
const FETCH_MS = 10000;
// 見回りが、結果を作る前に、比べている途中の応答が終わるのを待つ長さの上限。
const SETTLE_MS = 7000;
const inspecting = new Map(); // タブごとの、比べている途中の応答の数
const LISTS_FRESH_MS = 60000; // 開いたままの画面でも、この長さより古い一覧は取り直す (月の鍵の切り替えと、期限のため)
const MAX_PATROL_FINDINGS = 20; // 机が受ける大きさに収める
const OUTCOME_WAIT_MS = 5000;

const stats = {
  started: new Date().toISOString(), mode: "未設定", consent: false,
  checked: 0, passed: 0, findings: 0, withheld: 0, aborted: 0, errors: 0,
  reports_sent: 0, reports_failed: 0, patrols_ok: 0, patrols_bad: 0, patrols_incomplete: 0, patrol_errors: 0, patrol_posts_failed: 0,
  last_findings: [],
};
let registry = { shops: {} }; // 手元の登録簿 (registry.json)。店の公開鍵と受け口の宛先は、ここから取る。店のサーバーからは受け取らない。
let store = null; // 店の端末の設定 (store-terminal.json)。無ければ、顧客の端末として動く。
const tabs = new Map(); // タブごとの、今の画面の一覧と、見つけた食い違い
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const patrolLoads = new Map(); // 見回りのタブごとの、画面の本体 (main_frame) を取りに行った回数
const patrolTabs = new Set(); // 見回りで開いたタブ。閉じた後も残す (閉じた後に届く結果を、顧客の画面のものと取り違えないため)
// 要求ごとの「終わり方」。届ききった (completed) か、途中で打ち切られた (error) か。
// 打ち切られた要求の中身は、途中までしか無い。それを一覧と比べて、食い違いとして知らせない (Firefox で動かして見つけた)。
const outcomes = new Map();
function watchOutcome(requestId) {
  let settle;
  const ended = new Promise((resolve) => { settle = resolve; });
  outcomes.set(requestId, settle);
  return ended;
}
function settleOutcome(details, value) {
  const settle = outcomes.get(details.requestId);
  if (settle) { outcomes.delete(details.requestId); settle(value); }
}
browser.webRequest.onCompleted.addListener((d) => settleOutcome(d, { kind: "completed" }), { urls: URLS });
browser.webRequest.onErrorOccurred.addListener((d) => settleOutcome(d, { kind: "error", error: d.error }), { urls: URLS });
const cancelled = new Set(); // 拡張が自分で取り消した要求 (回送)。その空の中身を、もう 1 度食い違いにしない。

async function readOwnJson(name) {
  try {
    const response = await fetch(browser.runtime.getURL(name));
    return response.ok ? await response.json() : null;
  } catch {
    return null;
  }
}

function fetchJson(url) {
  return withTimeout(FETCH_MS, async (signal) => {
    const response = await fetch(url, { cache: "no-store", credentials: "omit", signal });
    if (!response.ok) throw new Error("status " + response.status);
    return await response.json();
  });
}

const ready = (async () => {
  registry = (await readOwnJson("registry.json")) ?? { shops: {} };
  store = await readOwnJson("store-terminal.json");
  stats.consent = (await browser.storage.local.get("consent")).consent === true;
  stats.mode = store ? "店の端末" : "顧客の端末";
  if (store) setInterval(patrol, Math.max(2, Number(store.interval_seconds) || 30) * 1000);
})();

// 見張りになるのは、同意した人だけである。店の端末は、店が自分で入れるので、同意の画面を通さない。
const active = () => store !== null || stats.consent;

function stateFor(tabId, origin, shop) {
  let state = tabs.get(tabId);
  if (!state || state.origin !== origin) {
    state = { origin, checked: 0, findings: [], reported: new Set(), lists: null, loadedAt: 0 };
    tabs.set(tabId, state);
  }
  if (state.lists === null || Date.now() - state.loadedAt > LISTS_FRESH_MS) {
    state.loadedAt = Date.now();
    state.lists = loadLists(fetchJson, origin, shop.root_public_key, state.loadedAt);
  }
  return state;
}

function sendReports(origin, shop, found) {
  const body = JSON.stringify(newReport(origin, found, Date.now()));
  // 全部の受け口に、同じ知らせを送る。
  for (const receiver of shop.receivers ?? []) {
    fetch(receiver + "/reports", { method: "POST", headers: { "Content-Type": "application/json" }, body, credentials: "omit" })
      .then((r) => { if (r.ok) stats.reports_sent++; else stats.reports_failed++; }, () => { stats.reports_failed++; });
  }
}

function onFinding(tabId, origin, shop, state, found) {
  stats.findings++;
  stats.last_findings = [...stats.last_findings, { origin, ...found }].slice(-20);
  state.findings.push(found);
  if (patrolTabs.has(tabId)) return; // 見回りの結果は、店の机に届ける。
  if (!state.reported.has(found.path)) {
    state.reported.add(found.path);
    // 店の端末は、見回りのタブのほかで見つけたもの (Firefox が裏で取りに行く縮小図など) を、受け口へは送らない
    // (顧客の端末の知らせと混ざるため。Firefox で動かして見つけた)。画面は、顧客の端末と同じに止める。
    if (store === null) sendReports(origin, shop, found);
  }
  if (tabId >= 0) {
    const query = new URLSearchParams({ shop: origin, kind: found.kind, path: found.path });
    browser.tabs.update(tabId, { url: browser.runtime.getURL("stopped.html") + "?" + query }).catch(() => {});
  }
}

browser.webRequest.onBeforeRequest.addListener((details) => {
  // この拡張が、裏の画面から自分で出した要求 (一覧を取る・知らせを送る・公開鍵を見回る) は、通す。
  if (isOwnRequest(details, OWN)) return {};
  if (kindOf(details.type, details.url) === null) return {};
  // 画面を開き直すたびに、そのタブの記録を新しくする (ここでだけ行う。後の段で作り直すと、先に見つけた食い違いを捨ててしまう)。
  // 見回りのタブでは、新しくしない。すり替えた画面に「すぐ読み込み直す」頭 (Refresh) を付け、2 度目に本物を返す相手に、
  // 先に見つけた食い違いを消させないためである (Firefox で動かして見つけた)。読み込み直しがあった回は、合った回にしない。
  if (details.type === "main_frame") {
    if (patrolTabs.has(details.tabId)) patrolLoads.set(details.tabId, (patrolLoads.get(details.tabId) ?? 0) + 1);
    else tabs.delete(details.tabId);
  }
  const ended = watchOutcome(details.requestId);
  const filter = browser.webRequest.filterResponseData(details.requestId);
  const chunks = [];
  filter.ondata = (event) => chunks.push(new Uint8Array(event.data));
  filter.onerror = () => { stats.errors++; };
  const compare = async () => {
    const body = new Uint8Array(chunks.reduce((n, c) => n + c.length, 0));
    let at = 0;
    for (const chunk of chunks) { body.set(chunk, at); at += chunk.length; }
    let pass = false;
    let pending = null; // 食い違いの候補。要求が届ききったと分かってから、食い違いとして扱う。
    try {
      await ready;
      const origin = new URL(details.url).origin;
      const shop = registry.shops[origin];
      if (!shop || !active()) {
        pass = true; // 登録簿に無い店と、同意していない人の画面は、比べず、知らせも送らない (返事は、ここまでで受け取りきっている)。
      } else {
        const state = stateFor(details.tabId, origin, shop);
        const lists = await state.lists;
        const found = await inspect(lists, details.type, details.url, body);
        if (found === null) {
          stats.checked++;
          stats.passed++;
          state.checked++;
          if (details.type === "main_frame") state.mainChecked = true;
          pass = true;
        } else {
          pending = { origin, shop, state, found };
        }
      }
    } catch (e) {
      stats.errors++; // 比べられなかったときは、渡さない (止める側に倒す)。
      console.error("kagiyaku watch:", e);
    }
    if (pass) filter.write(body); // 守り:食い違った中身を画面に渡さない
    else stats.withheld++;
    filter.close();
    if (pending === null) { outcomes.delete(details.requestId); return; }
    // 中身は、もう渡していない。知らせるのは、要求が届ききった (途中で打ち切られていない) と分かったときだけにする。
    const end = await Promise.race([ended, sleep(OUTCOME_WAIT_MS).then(() => ({ kind: "timeout" }))]);
    outcomes.delete(details.requestId);
    if (afterWithheld(end, cancelled.delete(details.requestId)) === "ignore") {
      stats.aborted++;
      pending.state.aborted = (pending.state.aborted ?? 0) + 1;
      return;
    }
    stats.checked++;
    pending.state.checked++;
    if (details.type === "main_frame") pending.state.mainChecked = true;
    onFinding(details.tabId, pending.origin, pending.shop, pending.state, pending.found);
  };
  // 比べている途中の数を、タブごとに数える (見回りが、見つけた食い違いが記録に入る前に、結果を作らないようにする)。
  filter.onstop = async () => {
    inspecting.set(details.tabId, (inspecting.get(details.tabId) ?? 0) + 1);
    try {
      await compare();
    } finally {
      // タブが、比べている途中で閉じていることがある (そのときは、数を残さない)。
      const left = (inspecting.get(details.tabId) ?? 1) - 1;
      if (left > 0) inspecting.set(details.tabId, left); else inspecting.delete(details.tabId);
    }
  };
  return {};
}, { urls: URLS }, ["blocking"]);

// 受け口へ送る知らせから、送り元の頭 (Origin) を外す。Firefox は、拡張の裏の画面からの POST に、入れた端末ごとに違う番号の付いた
// Origin: moz-extension://… を付ける。付いたままだと、受け口が、同じ端末の知らせを結び付けられる (Firefox で動かして見つけた)。
browser.webRequest.onBeforeSendHeaders.addListener((details) => {
  if (!isOwnRequest(details, OWN) || details.method !== "POST" || !new URL(details.url).pathname.endsWith("/reports")) return {};
  return { requestHeaders: details.requestHeaders.filter((header) => header.name.toLowerCase() !== "origin") };
}, { urls: URLS }, ["blocking", "requestHeaders"]);

// 店が回送 (300 番台) を返したら、先へ進ませない。回送の先は、比べられない所かもしれない。
// 画面の返事に、読み込み直させる頭 (Refresh) が付いていたときも、同じに扱う (頭は、一覧と比べられない)。
browser.webRequest.onHeadersReceived.addListener(async (details) => {
  if (isOwnRequest(details, OWN)) return {};
  const found = redirectFinding(details.type, details.url, details.statusCode) ?? refreshFinding(details.type, details.url, details.responseHeaders);
  if (found === null) return {};
  await ready;
  const origin = new URL(details.url).origin;
  const shop = registry.shops[origin];
  if (!shop || !active()) return {};
  const state = stateFor(details.tabId, origin, shop);
  stats.checked++;
  stats.withheld++;
  state.checked++;
  if (details.type === "main_frame") state.mainChecked = true;
  onFinding(details.tabId, origin, shop, state, found);
  cancelled.add(details.requestId);
  setTimeout(() => cancelled.delete(details.requestId), 60000);
  return { cancel: true };
}, { urls: URLS }, ["blocking", "responseHeaders"]);

browser.tabs.onRemoved.addListener((tabId) => { tabs.delete(tabId); inspecting.delete(tabId); patrolLoads.delete(tabId); });

// 見回り: 店の画面を、ふつうのタブで開く。届いたものは、上の検査がそのまま比べる。
// 公開鍵は、注文のときにしか取りに行かない画面なので、ここで別に取って比べる。
let patrolling = false;
async function patrol() {
  if (patrolling) return;
  patrolling = true;
  let tabId = null;
  try {
    const origin = store.shop;
    const shop = registry.shops[origin];
    if (!shop) throw new Error("登録簿に、見回る店が無い");
    const started = new Date().toISOString(); // 机は、再開より前に始まった見回りを数えない
    const tab = await browser.tabs.create({ url: "about:blank", active: false });
    tabId = tab.id;
    patrolTabs.add(tabId);
    tabs.delete(tabId);
    await browser.tabs.update(tabId, { url: origin + "/" });
    const deadline = Date.now() + PATROL_LOAD_MS;
    let state;
    let complete = false;
    for (;;) {
      await sleep(300);
      state = tabs.get(tabId);
      complete = (await browser.tabs.get(tabId)).status === "complete";
      if ((state && complete) || Date.now() > deadline) break;
    }
    if (state && complete) await sleep(300);
    // 本文が届かず、タブの記録が無い回も、一覧は自分で取って、公開鍵を正しく比べる
    // (一覧なしで比べると、店の返事が遅いだけで「一覧が無い」という食い違いになり、受付を止めてしまう。Firefox で動かして見つけた)。
    const lists = state ? await state.lists : await loadLists(fetchJson, origin, shop.root_public_key, Date.now());
    // 公開鍵は、取れなかったときも食い違いにする (裏の要求だけを切られても、画面で見つけた食い違いを捨てない)。
    // 上限で切れたときだけは、食い違いにせず、「終わらなかった見回り」にする。
    let key;
    let keyTimedOut = false;
    try {
      const body = await withTimeout(FETCH_MS, async (signal) => {
        const response = await fetch(origin + PUBKEY_PATH, { cache: "no-store", credentials: "omit", redirect: "error", signal });
        return new Uint8Array(await response.arrayBuffer());
      });
      key = await inspect(lists, "xmlhttprequest", origin + PUBKEY_PATH, body);
    } catch (e) {
      if (e?.name === "TimeoutError") keyTimedOut = true;
      else key = failedFinding("pubkey", PUBKEY_PATH);
    }
    // 公開鍵の一覧が上限で切れていた回は、公開鍵を比べていない。食い違いにも、合った回にも数えない。
    if (key?.timedOut) { key = null; keyTimedOut = true; }
    // 比べている途中の応答が終わるのを待つ (一覧が遅いと、見つけた食い違いが、まだ記録に入っていないことがある。2026-12-30 の点検)。
    // タブの記録は、公開鍵を取った後で読む (公開鍵を待っているあいだに入った食い違いを、結果から落とさないため。2026-12-30 の点検)。
    const settleBy = Date.now() + SETTLE_MS;
    while ((inspecting.get(tabId) ?? 0) > 0 && Date.now() < settleBy) await sleep(100);
    const unsettled = (inspecting.get(tabId) ?? 0) > 0;
    state = tabs.get(tabId) ?? state;
    // 上限で切れた一覧による「一覧が無い」は、食い違いに入れず、「終わらなかった見回り」にする (印は、比べた一覧ごとに付いている)。
    const all = state ? [...state.findings] : [];
    const findings = patrolFindings(all);
    const timedOut = listsTimedOut(lists) || findings.length !== all.length;
    let checked = state ? state.checked : 0;
    if (!keyTimedOut) {
      checked++;
      stats.checked++;
    }
    if (keyTimedOut) {
      // 比べていないので、数えない。
    } else if (key) {
      findings.push(key);
      stats.findings++;
      stats.last_findings = [...stats.last_findings, { origin, ...key }].slice(-20);
    } else {
      stats.passed++;
    }
    // 画面の本文を比べていない回と、読み込みが終わらなかった回は、「合っていた」にしない。
    // 食い違いが 1 つも無ければ、「終わらなかった見回り」として机に届ける (机は、合った回に数えない)。
    // やめた読み込みが 1 つでもあれば、その分は比べていない。
    // 画面の本体を 2 度以上取りに行った回 (読み込み直しがあった回) も、合った回にしない。
    const reloaded = (patrolLoads.get(tabId) ?? 0) > 1;
    const incomplete = !state || !state.mainChecked || !complete || (state.aborted ?? 0) > 0 || unsettled || timedOut || keyTimedOut || reloaded;
    const result = {
      shop: origin, started, at: new Date().toISOString(), ok: findings.length === 0 && !incomplete, incomplete: incomplete && findings.length === 0,
      checked, list_version: lists?.programs?.version ?? 0,
      findings: findings.slice(0, MAX_PATROL_FINDINGS).map(({ kind, path, sha256 }) => ({ kind, path: path.slice(0, 300), sha256 })),
    };
    if (result.ok) stats.patrols_ok++; else if (result.incomplete) stats.patrols_incomplete++; else stats.patrols_bad++;
    const posted = await fetch(store.desk_url + "/patrol", {
      method: "POST", credentials: "omit",
      headers: { "Content-Type": "application/json", Authorization: "Bearer " + store.patrol_token },
      body: JSON.stringify(result),
    });
    if (!posted.ok) stats.patrol_posts_failed++;
  } catch (e) {
    stats.patrol_errors++;
    console.error("kagiyaku watch patrol:", e);
  } finally {
    if (tabId !== null) await browser.tabs.remove(tabId).catch(() => {});
    patrolling = false;
  }
}

browser.runtime.onMessage.addListener((message) => {
  if (message?.type === "status") return ready.then(() => ({ ...stats, shops: Object.keys(registry.shops) }));
  if (message?.type === "consent") {
    stats.consent = message.value === true;
    return browser.storage.local.set({ consent: stats.consent }).then(() => ({ consent: stats.consent }));
  }
  return undefined;
});

// 入れた直後に、何を見て、何を送るかを示して、同意を聞く (顧客の端末のとき)。
browser.runtime.onInstalled.addListener(async () => {
  await ready;
  if (!store && !stats.consent) browser.tabs.create({ url: browser.runtime.getURL("consent.html") });
});
