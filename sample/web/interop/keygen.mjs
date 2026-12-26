// 互換の確認用: JavaScript の側で鍵を作る。秘密鍵は確認の間だけ使い、保存しない。
import { newSuite, toBase64 } from "../seal.mjs";

const suite = newSuite();
const pair = await suite.kem.generateKeyPair(true);
const publicKey = new Uint8Array(await suite.kem.serializePublicKey(pair.publicKey));
const privateKey = new Uint8Array(await suite.kem.serializePrivateKey(pair.privateKey));
process.stdout.write(
  JSON.stringify({ public_key: toBase64(publicKey), private_key: toBase64(privateKey) }),
);
