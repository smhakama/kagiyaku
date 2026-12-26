// 互換の確認用: Go が作った公開鍵で封をして、封を標準出力に出す。
import { PURPOSE_SHIPPING, sealEnvelope } from "../seal.mjs";

const [publicKeyB64, keyId, orderId, plaintext] = process.argv.slice(2);
const envelope = await sealEnvelope({
  publicKeyB64,
  purpose: PURPOSE_SHIPPING,
  keyId,
  orderId,
  plaintext,
});
process.stdout.write(JSON.stringify(envelope));
