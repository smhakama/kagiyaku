// 端末 (ブラウザ) の側で、公開鍵を使って封をする処理。
//
// 検討中の見本であり、専門家の点検を受けていない。
// HPKE の部品 (@hpke/core) も、第三者の点検を受けたという情報は見つかっていない。
// spec: docs/spec/design-skeleton.md §4・§5.1
import {
  Aes256Gcm,
  CipherSuite,
  DhkemX25519HkdfSha256,
  HkdfSha256,
} from "@hpke/core";

export const VERSION = 1;
export const PURPOSE_SHIPPING = "shipping";
export const MAX_SEALED_BYTES = 8 * 1024;

const ORDER_ID_PATTERN = /^[A-Za-z0-9-]{8,64}$/;
const KEY_ID_PATTERN = /^[A-Za-z0-9-]{1,32}$/;

export function newSuite() {
  return new CipherSuite({
    kem: new DhkemX25519HkdfSha256(),
    kdf: new HkdfSha256(),
    aead: new Aes256Gcm(),
  });
}

// 封を用途・鍵・注文の番号に結び付ける値。内側の Go の実装と同じ形にする。
export function buildInfo(purpose, keyId, orderId) {
  if (
    purpose !== PURPOSE_SHIPPING ||
    !KEY_ID_PATTERN.test(keyId) ||
    !ORDER_ID_PATTERN.test(orderId)
  ) {
    throw new Error("封の項目の形が正しくない");
  }
  return new TextEncoder().encode(
    `sealed-checkout/v${VERSION}|${purpose}|${keyId}|${orderId}`,
  );
}

export function toBase64(bytes) {
  let binary = "";
  for (const b of bytes) binary += String.fromCharCode(b);
  return btoa(binary);
}

export function fromBase64(text) {
  const binary = atob(text);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

// 公開鍵で封をして、外向きのサーバーへ送る形にして返す。
export async function sealEnvelope({ publicKeyB64, purpose, keyId, orderId, plaintext }) {
  const info = buildInfo(purpose, keyId, orderId);
  const suite = newSuite();
  const publicKey = await suite.kem.deserializePublicKey(fromBase64(publicKeyB64));
  const { ct, enc } = await suite.seal(
    { recipientPublicKey: publicKey, info },
    new TextEncoder().encode(plaintext),
  );
  const sealed = new Uint8Array(enc.byteLength + ct.byteLength);
  sealed.set(new Uint8Array(enc), 0);
  sealed.set(new Uint8Array(ct), enc.byteLength);
  if (sealed.byteLength > MAX_SEALED_BYTES) {
    throw new Error("封が大きすぎる");
  }
  return {
    v: VERSION,
    purpose,
    key_id: keyId,
    order_id: orderId,
    sealed: toBase64(sealed),
  };
}
