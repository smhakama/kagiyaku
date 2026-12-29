// 開発機での、顧客の画面の「代わり」。ブラウザが無い機械で、画面に入れる検査 (web/watch.mjs) を、本物のサーバーに向けて動かす。
// 検査の部品は画面と同じものだが、ブラウザではない (画面を開かない・読み込みの制限も働かない)。
// 「拡張の無いブラウザで、画面の検査が気づく」ことの確認には数えない。それは、Firefox のある側で別に見る。
//
// 使い方: node scripts/page-check-standin.mjs <店>
//   答えを 1 行の JSON で出す: { config, programs, key }。設定を配っていない店では config が false になる。
import { CONFIG_PATH, PUBKEY_PATH, createWatch } from "../web/watch.mjs";

const [shop] = process.argv.slice(2);
if (!shop) {
  console.error("使い方: node scripts/page-check-standin.mjs <店>");
  process.exit(2);
}
// ブラウザは、設定をプログラムとして読み込む。ここでは、同じ道から取って、中身を読む。
const response = await fetch(shop + CONFIG_PATH, { cache: "no-store" });
const match = /^export default (\{.*\}|null);\n$/s.exec(await response.text());
if (!response.ok || !match) throw new Error("設定を読み込めない (ブラウザでは、画面が動かない)");
const config = JSON.parse(match[1]);
if (!config) {
  console.log(JSON.stringify({ config: false }));
  process.exit(0);
}
const watch = createWatch({ origin: shop, config, fetchFn: (...args) => fetch(...args) });
// 答えから、送り終えるのを待つ約束 (done) を外して、表示する形にする。送り終えてから終わる。
async function settled(checked) {
  const { done, ...rest } = checked;
  await done;
  return rest;
}
const programs = await settled(await watch.checkPrograms());
const keyResponse = await fetch(shop + PUBKEY_PATH, { cache: "no-store" });
const key = keyResponse.ok ? await settled(await watch.checkKey(await keyResponse.json())) : { ok: false, reason: "no-key", findings: [], reported: 0 };
console.log(JSON.stringify({ config: true, programs, key }));
