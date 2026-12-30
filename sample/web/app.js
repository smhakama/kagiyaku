// 端末 (ブラウザ) の画面の処理。届け先に封をしてから、外向きのサーバーへ送る。
//
// 検討中の見本であり、専門家の点検を受けていない。
// このプログラムは外向きのサーバーが配る。サーバーを乗っ取られ続けると、封をする前の値を
// 盗むプログラムにすり替えられる。この弱みは見本でも残る (docs/spec/design-skeleton.md §7 の 1)。
// spec: docs/spec/design-skeleton.md §5.1
import { PURPOSE_SHIPPING, sealEnvelope } from "/seal.mjs";
import { createWatch } from "/watch.mjs";
// 検査の設定。見守りを入れていない置き場 (第 1 段・第 2 段の見本) では、外向きのサーバーが「設定なし」(null) を配る。
// 読み込めないときは、このプログラムごと動かない (注文のボタンは押せないまま)。
import watchConfig from "/watch-config.mjs";

const form = document.getElementById("order-form");
const message = document.getElementById("message");
const submitButton = document.getElementById("submit-button");

// 返事を待つ上限。返事を終わらせない相手に、画面が「封をして送っています。」のままにされないようにする (Firefox で動かして見つけた)。
const REQUEST_MS = 15000;

async function requestJson(path, options) {
  // 上限で切れたことは、自分の旗で見分ける (本文を読んでいる途中で切れたときの誤りの名前が、ブラウザによって違う。Firefox で動かして見つけた)。
  const controller = new AbortController();
  let timedOut = false;
  const timer = setTimeout(() => { timedOut = true; controller.abort(); }, REQUEST_MS);
  try {
    const response = await fetch(path, { ...options, signal: controller.signal });
    if (!response.ok) {
      throw new Error(`サーバーが ${response.status} を返しました`);
    }
    return await response.json();
  } catch (error) {
    if (timedOut) throw new Error("サーバーの返事が、決めた時間の内に終わりませんでした");
    throw error;
  } finally {
    clearTimeout(timer);
    controller.abort(); // 誤りで抜けた返事の本文を、開いたままにしない (読み終えた後なら、何も起きない)
  }
}

// 封の中身は、発送のときに内側で確かめられる。そこではじかれる入力は、送る前に知らせる。
// (改行・タブなどの制御文字・書式文字・行と段落の区切り。内側の決まりと同じ。目に見えない文字を全部断るわけではない。)
const INVISIBLE = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u;
const SEALED_FIELDS = { name: "氏名", postal: "郵便番号", address: "住所", phone: "電話番号" };

function findBadField(fields) {
  for (const [key, label] of Object.entries(SEALED_FIELDS)) {
    const value = String(fields[key] ?? "");
    if (INVISIBLE.test(value) || [...value].length > 200) return label;
  }
  return null;
}

// 画面に入れる検査 (見守り)。設定が「なし」の置き場では、検査なしで動く。
// spec: docs/spec/design-skeleton.md §10.2
const watch = watchConfig ? createWatch({ origin: location.origin, config: watchConfig, fetchFn: (...args) => fetch(...args) }) : null;
// 検査が通らなかったら真にする。真の間は、注文させない (ページを読み込み直すと、検査をやり直す)。
let watchStopped = false;

class WatchStop extends Error {}

function watchStopText(what, checked) {
  if (checked.reason === "unsupported") {
    return `このブラウザでは、${what}を店の一覧と比べられません。注文は受け付けていません。`;
  }
  if (checked.reason === "unable") {
    const told = checked.reported > 0 ? "店の知らせの受け口に、知らせを送ろうとしました。" : "";
    return `${what}を、店の一覧と比べ終えられませんでした。注文は受け付けていません。${told}ページを読み込み直しても同じときは、この画面を使わないでください。`;
  }
  return `${what}が、店の一覧と合いません。注文は送っていません。この画面を使わないでください。店の知らせの受け口に、知らせを送ろうとしました (届いたかどうかは、この画面からは分かりません)。`;
}

// progress.sending は、注文そのものを送り始めたら真にする。失敗したときに、送る前か後かを画面で言い分けるために使う。
async function placeOrder(fields, progress) {
  const key = await requestJson("/api/pubkey");
  if (watch) {
    // 封に使う前に、この公開鍵を、店の公開鍵の一覧と比べる。合わなければ、封をしない。
    const checked = await watch.checkKey(key);
    if (!checked.ok) throw new WatchStop(watchStopText("封に使う公開鍵", checked));
  }
  const issued = await requestJson("/api/order-id", { method: "POST" });
  const orderId = issued.order_id;
  const envelope = await sealEnvelope({
    publicKeyB64: key.public_key,
    purpose: PURPOSE_SHIPPING,
    keyId: key.key_id,
    orderId,
    plaintext: JSON.stringify({
      order_id: orderId,
      name: fields.name,
      postal: fields.postal,
      address: fields.address,
      phone: fields.phone,
    }),
  });
  // ここから先で失敗したら、サーバーが注文を受け付けたかどうかは、画面からは分からないものとして扱う
  // (サーバーがはっきり断った場合も、同じ文を出す)。
  progress.sending = true;
  await requestJson("/api/orders", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      order_id: orderId,
      items: [{ sku: fields.sku, qty: Number(fields.qty) }],
      prefecture: fields.prefecture,
      amount: Number(fields.amount),
      envelope,
    }),
  });
  return orderId;
}

// 結果の分からない回が前にあったら真にする。注文を受け付けたと分かるまで下ろさない。
// 後の回が送る前に失敗しても、前の回の注文は受け付けられているかもしれないことを、画面から消さないためである。
// ページを読み込み直すと消える。
let earlierUnknown = false;
const EARLIER_NOTE = "前に送った注文は、受け付けられている場合があります。";

// 画面の用意 (検査を含む) が済んだら真にする。済む前と、検査が通らなかった後は、送信を受けない。
// ボタンを押せなくしてあっても、ブラウザが、読み込み直しの後に、前の「押せる」状態を戻すことがあるため、ここでも見る。
let ready = false;

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (!ready || watchStopped) return;
  const fields = Object.fromEntries(new FormData(form).entries());
  const badField = findBadField(fields);
  if (badField) {
    message.textContent = `${badField}に、改行やタブなどの使えない文字が入っているか、長すぎます。直してからもう一度お試しください。${earlierUnknown ? EARLIER_NOTE : ""}`;
    return;
  }
  message.textContent = "封をして送っています。";
  // 送っている間は押せないようにする (同じ注文を 2 度送らない)。
  submitButton.disabled = true;
  const progress = { sending: false };
  try {
    const orderId = await placeOrder(fields, progress);
    form.reset();
    earlierUnknown = false;
    message.textContent = `注文を受け付けました。注文の番号: ${orderId}`;
  } catch (error) {
    if (error instanceof WatchStop) {
      watchStopped = true;
      message.textContent = `${error.message}${earlierUnknown ? EARLIER_NOTE : ""}`;
      return;
    }
    // 公開鍵や注文の番号を取る所・封をする所で失敗したときは、注文をまだ送っていない。
    if (progress.sending) {
      earlierUnknown = true;
      message.textContent = `注文を送れたか分かりません。すでに受け付けられている場合があります。入力は残してあります。(${error.message})`;
    } else if (earlierUnknown) {
      message.textContent = `今回は、注文を送っていません。${EARLIER_NOTE}入力は残してあります。(${error.message})`;
    } else {
      message.textContent = `注文は送っていません。入力は残してあります。もう一度お試しください。(${error.message})`;
    }
  } finally {
    submitButton.disabled = watchStopped;
  }
});

// ボタンは、初めは押せない。このプログラムが読み込めて、封をする用意ができてから押せるようにする。
// (読み込めないまま押されると、封をしていない届け先がそのままサーバーへ送られるため。)
// 画面に初めから出ている「準備ができるまで注文できません」の知らせも、ここで消す。
// 検査があるときは、プログラムを店の一覧と比べ終えてから、押せるようにする。
if (watch) {
  document.getElementById("watch-note").hidden = false;
  message.textContent = "画面のプログラムを、店の一覧と比べています。";
  const checked = await watch.checkPrograms();
  if (!checked.ok) {
    watchStopped = true;
    message.textContent = watchStopText("画面のプログラム", checked);
  }
}
if (!watchStopped) {
  ready = true;
  submitButton.disabled = false;
  message.textContent = "";
}
