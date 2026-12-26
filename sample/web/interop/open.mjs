// 互換の確認用: Go が作った封を、JavaScript の側で開く。
import { buildInfo, fromBase64, newSuite } from "../seal.mjs";

const [privateKeyB64, envelopeJson] = process.argv.slice(2);
const envelope = JSON.parse(envelopeJson);
const suite = newSuite();
const privateKey = await suite.kem.deserializePrivateKey(fromBase64(privateKeyB64));
const sealed = fromBase64(envelope.sealed);
const encSize = 32; // X25519 の公開鍵の長さ
const plaintext = await suite.open(
  {
    recipientKey: privateKey,
    enc: sealed.slice(0, encSize),
    info: buildInfo(envelope.purpose, envelope.key_id, envelope.order_id),
  },
  sealed.slice(encSize),
);
process.stdout.write(new TextDecoder().decode(plaintext));
