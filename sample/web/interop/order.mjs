// 通しの確認用: 端末の役をする。ブラウザの画面 (app.js) と同じ順で、外向きのサーバーへ注文を送る。
// 使い方: node interop/order.mjs <外向きのサーバーの URL> <氏名> <住所>
import { PURPOSE_SHIPPING, sealEnvelope } from "../seal.mjs";

const [baseUrl, name, address] = process.argv.slice(2);

async function requestJson(path, options) {
  const response = await fetch(baseUrl + path, options);
  if (!response.ok) throw new Error(`${path}: ${response.status}`);
  return response.json();
}

const key = await requestJson("/api/pubkey");
const { order_id: orderId } = await requestJson("/api/order-id", { method: "POST" });
const envelope = await sealEnvelope({
  publicKeyB64: key.public_key,
  purpose: PURPOSE_SHIPPING,
  keyId: key.key_id,
  orderId,
  plaintext: JSON.stringify({ order_id: orderId, name, postal: "100-0001", address, phone: "" }),
});
await requestJson("/api/orders", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({
    order_id: orderId,
    items: [{ sku: "tea-001", qty: 1 }],
    prefecture: "東京都",
    amount: 1200,
    envelope,
  }),
});
process.stdout.write(orderId);
