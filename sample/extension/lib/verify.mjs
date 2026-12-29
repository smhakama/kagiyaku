// 見守りの一覧を確かめる (Go の internal/watchlist と同じ決まり)。
// ブラウザと Node.js の両方で動く、Web Crypto だけの部品。
// 同じ中身を 2 か所に置く: 拡張 (extension/lib/verify.mjs) と、画面に入れる検査 (web/watch-verify.mjs)。
// 片方だけを直さない (2 つが同じであることは、web/test/watch.test.mjs が見る)。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §10.2・§10.3

const PREFIX = "kagiyaku-watch/v1/";
const HASH = /^[0-9a-f]{64}$/;

export class WatchError extends Error {
  // code: signature・expired・shop・format
  constructor(code, message) {
    super(message ?? code);
    this.code = code;
  }
}

function fromBase64(text, what) {
  // Go の側と同じく、きっちりした base64 だけを受ける。
  if (typeof text !== "string" || !/^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/.test(text)) {
    throw new WatchError("format", what);
  }
  return Uint8Array.from(atob(text), (c) => c.charCodeAt(0));
}

export async function sha256Hex(bytes) {
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

// open は、署名を確かめてから中身を読む。確かめる前の中身は、使わない。
async function open(kind, signed, publicKeyBytes) {
  const payload = fromBase64(signed?.payload, "payload");
  let ok = false;
  try {
    const signature = fromBase64(signed?.signature, "signature");
    const key = await crypto.subtle.importKey("raw", publicKeyBytes, { name: "Ed25519" }, false, ["verify"]);
    const head = new TextEncoder().encode(PREFIX + kind + "\n");
    const message = new Uint8Array(head.length + payload.length);
    message.set(head);
    message.set(payload, head.length);
    ok = await crypto.subtle.verify({ name: "Ed25519" }, key, signature, message);
  } catch {
    ok = false;
  }
  if (!ok) throw new WatchError("signature"); // 守り:署名を確かめる
  try {
    return JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(payload));
  } catch {
    throw new WatchError("format", "payload の JSON");
  }
}

function checkCommon(doc, kind, shop, now) {
  if (doc?.kind !== kind) throw new WatchError("format", "種類");
  if (doc.shop !== shop) throw new WatchError("shop"); // 守り:別の店の一覧を通さない
  const expires = Date.parse(doc.expires_at);
  if (Number.isNaN(expires)) throw new WatchError("format", "期限");
  if (!(now < expires)) throw new WatchError("expired"); // 守り:期限が切れた一覧を通さない
}

// verifyPrograms は、人の鍵の署名・店・期限・形を確かめて、プログラムの一覧を返す。now はミリ秒。
export async function verifyPrograms(signed, rootPublicKey, shop, now) {
  const doc = await open("programs", signed, fromBase64(rootPublicKey, "人の公開鍵"));
  checkCommon(doc, "programs", shop, now);
  const files = doc.files;
  if (files === null || typeof files !== "object" || Object.keys(files).length === 0 || !Number.isInteger(doc.version) || doc.version < 1) {
    throw new WatchError("format", "ファイルか版が無い");
  }
  for (const [path, hash] of Object.entries(files)) {
    if (!path.startsWith("/") || typeof hash !== "string" || !HASH.test(hash)) throw new WatchError("format", path);
  }
  return doc;
}

// verifyPubKeys は、人の鍵が認めた内側の鍵で、公開鍵の一覧の署名を確かめる。
export async function verifyPubKeys(bundle, rootPublicKey, shop, now) {
  const endorsement = await open("endorsement", bundle?.endorsement, fromBase64(rootPublicKey, "人の公開鍵"));
  checkCommon(endorsement, "endorsement", shop, now);
  const inner = fromBase64(endorsement.inner_public_key, "内側の公開鍵");
  if (inner.length !== 32) throw new WatchError("format", "内側の公開鍵");
  const list = await open("pubkeys", bundle?.list, inner);
  checkCommon(list, "pubkeys", shop, now);
  if (!Array.isArray(list.keys) || list.keys.length === 0) throw new WatchError("format", "鍵が無い");
  for (const key of list.keys) {
    if (!key?.key_id || !key.purpose || fromBase64(key.public_key, "公開鍵").length !== 32) throw new WatchError("format", "鍵");
  }
  return list;
}

// checkProgram は、届いたファイルのハッシュを一覧と比べる。合えば null、合わなければ食い違いの種類を返す。
export function checkProgram(programs, path, hash) {
  if (!Object.hasOwn(programs.files, path)) return "not_listed";
  return programs.files[path] === hash ? null : "mismatch"; // 守り:ハッシュを比べる
}

// checkPubKey は、届いた公開鍵を一覧と比べる。合えば null、合わなければ "pubkey" を返す。
export function checkPubKey(list, keyId, purpose, publicKey) {
  const found = list.keys.find((key) => key.key_id === keyId && key.purpose === purpose);
  return found && found.public_key === publicKey ? null : "pubkey"; // 守り:公開鍵を比べる
}
