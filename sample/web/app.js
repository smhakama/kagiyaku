// 端末 (ブラウザ) の画面の処理。届け先に封をしてから、外向きのサーバーへ送る。
//
// 検討中の見本であり、専門家の点検を受けていない。
// このプログラムは外向きのサーバーが配る。サーバーを乗っ取られ続けると、封をする前の値を
// 盗むプログラムにすり替えられる。この弱みは見本でも残る (docs/spec/design-skeleton.md §7 の 1)。
// spec: docs/spec/design-skeleton.md §5.1
import { PURPOSE_SHIPPING, sealEnvelope } from "/seal.mjs";

const form = document.getElementById("order-form");
const message = document.getElementById("message");
const submitButton = document.getElementById("submit-button");

async function requestJson(path, options) {
  const response = await fetch(path, options);
  if (!response.ok) {
    throw new Error(`サーバーが ${response.status} を返しました`);
  }
  return response.json();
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

// progress.sending は、注文そのものを送り始めたら真にする。失敗したときに、送る前か後かを画面で言い分けるために使う。
async function placeOrder(fields, progress) {
  const key = await requestJson("/api/pubkey");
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
  // ここから先で失敗したら、サーバーが注文を受け付けたかどうかは、画面からは分からない。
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

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  const fields = Object.fromEntries(new FormData(form).entries());
  const badField = findBadField(fields);
  if (badField) {
    message.textContent = `${badField}に、改行やタブなどの使えない文字が入っているか、長すぎます。直してからもう一度お試しください。`;
    return;
  }
  message.textContent = "封をして送っています。";
  // 送っている間は押せないようにする (同じ注文を 2 度送らない)。
  submitButton.disabled = true;
  const progress = { sending: false };
  try {
    const orderId = await placeOrder(fields, progress);
    form.reset();
    message.textContent = `注文を受け付けました。注文の番号: ${orderId}`;
  } catch (error) {
    // 公開鍵や注文の番号を取る所・封をする所で失敗したときは、注文をまだ送っていない。
    message.textContent = progress.sending
      ? `注文を送れたか分かりません。すでに受け付けられている場合があります。入力は残してあります。(${error.message})`
      : `注文は送っていません。入力は残してあります。もう一度お試しください。(${error.message})`;
  } finally {
    submitButton.disabled = false;
  }
});

// ボタンは、初めは押せない。このプログラムが読み込めて、封をする用意ができてから押せるようにする。
// (読み込めないまま押されると、封をしていない届け先がそのままサーバーへ送られるため。)
// 画面に初めから出ている「準備ができるまで注文できません」の知らせも、ここで消す。
submitButton.disabled = false;
message.textContent = "";
