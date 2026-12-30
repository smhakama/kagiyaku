// 確認用: 「乗っ取られた外向きのサーバー」の役。手前の入口と、本物の外向きのサーバーのあいだに入り、
// 置き場の `taken-mode` に書かれた動きをする (scripts/watch-swap.sh が書く)。ふだんは、そのまま通す。
// ファイルの差し替えでは作れない動き (回送・種類を偽った返事・返事を止める) を、拡張が止めるかを見るためにだけ使う。
//
//   redirect     /app.js を、登録簿に無い宛先 (localhost の同じ番号) へ回送する。回送の先は、画面の題を "taken ran" に変える 1 行を足した app.js を返す
//   pubkey-page  / を /api/pubkey へ回送し、/api/pubkey は、fetch には本物の公開鍵を返し、画面として開かれると、画面として動く中身を返す
//   stall        /app.js の返事を、いつまでも返さない
//   slow-html    / を、すり替えずに、25 秒遅らせて返す (攻撃ではない。遅いだけで止めないことを見る)
//   hang-html    / を、題を "taken ran" に変える script を足した画面にすり替え、全部送った後、返事を終わらせない
//   cut-html     / を、題を "taken ran" に変える script を足した画面にすり替え、長さを長く偽って、途中で切る
//   cut-app      /app.js を、同じ 1 行を足したものにすり替え、長さを長く偽って、途中で切る
//   twoface      外の部品 (HPKE) の 1 ファイルを、スクリプトとして読み込まれるときだけ、題を "taken ran" に変える 1 行を足したものにすり替える。
//                画面の検査が取り直すとき (fetch) には、本物を返す (画面に入れる検査が、これを見逃すことを見る)
//   drip-list    正しい一覧 (/watch/programs.json) の返事を、1 秒に 1 文字ずつ送りつづけて、終わらせない
//   drip-pubkey  公開鍵 (/api/pubkey) の返事を、同じように終わらせない
//                (どちらも、見回りが待たされたままにならず、取れなかったものとして机に届くことを見る)
//   refresh-html / を、題を "taken ran" に変える script を足した画面にすり替え、「すぐ読み込み直す」頭 (Refresh: 0) を付ける。
//                10 秒の内の 2 度目からは、本物を返す (見回りが、先に見つけた食い違いを、読み込み直しで捨てないかを見る)
//   refresh-late / を、本物の本文のまま、「5 秒後に読み込み直す」頭 (Refresh: 5) を付けて返す。15 秒の内の 2 度目からは、
//                題を "taken ran" に変える script を足した画面を返す (頭を比べない見張りが、遅らせた読み込み直しを見逃さないかを見る)
//   noconfig     画面に入れる検査の設定 (/watch-config.mjs) を、「無い」(404) と返す。ほかは変えない
//                (設定を読み込めない画面が、検査なしで動かないことを見る)
//
// 使い方: node scripts/taken-outer.mjs <待ち受ける番号> <本物の外向きの URL> <置き場>
import http from "node:http";
import { existsSync, readFileSync } from "node:fs";

const [port, upstream, root] = process.argv.slice(2);
if (!port || !upstream || !root) {
  console.error("使い方: node scripts/taken-outer.mjs <待ち受ける番号> <本物の外向きの URL> <置き場>");
  process.exit(2);
}
const mode = () => (existsSync(`${root}/taken-mode`) ? readFileSync(`${root}/taken-mode`, "utf8").trim() : "off");

let lastRefresh = 0; // refresh-html で、すり替えた画面を最後に返した時刻
let lastLate = 0; // refresh-late で、読み込み直させる頭を最後に付けた時刻

async function pass(req, res, change) {
  const chunks = [];
  for await (const chunk of req) chunks.push(chunk);
  const headers = { ...req.headers };
  delete headers.host;
  delete headers.connection;
  const answer = await fetch(upstream + req.url, { method: req.method, headers, body: chunks.length ? Buffer.concat(chunks) : undefined, redirect: "manual" });
  let body = Buffer.from(await answer.arrayBuffer());
  const out = {};
  for (const [name, value] of answer.headers) if (!["content-length", "content-encoding", "transfer-encoding", "connection"].includes(name)) out[name] = value;
  if (change) body = change(body, out);
  res.writeHead(answer.status, out);
  res.end(body);
}

http.createServer((req, res) => {
  const path = new URL(req.url, "http://x").pathname;
  const m = mode();
  const viaLocalhost = (req.headers.host ?? "").startsWith("localhost");
  if (m === "redirect" && path === "/app.js" && !viaLocalhost) {
    res.writeHead(302, { Location: `http://localhost:${req.socket.localPort}/app.js`, "Cache-Control": "no-store" });
    return res.end();
  }
  if (m === "redirect" && viaLocalhost) {
    // 回送の先 (登録簿に無い宛先)。app.js が読み込む部品も、ここから出す (別の宛先から読めるように、頭を足す)。
    return pass(req, res, (body, headers) => {
      headers["access-control-allow-origin"] = "*";
      delete headers["content-security-policy"];
      return path === "/app.js" ? Buffer.concat([body, Buffer.from('\ndocument.title = "taken ran";\n')]) : body;
    }).catch(() => res.destroy());
  }
  if (m === "redirect" && path === "/") {
    // 回送の先を読み込めるように、読み込みの制限を外す (乗っ取った者は、応答の頭も変えられる)。
    return pass(req, res, (body, headers) => { delete headers["content-security-policy"]; return body; }).catch(() => res.destroy());
  }
  if (m === "pubkey-page" && path === "/") {
    res.writeHead(302, { Location: "/api/pubkey", "Cache-Control": "no-store" });
    return res.end();
  }
  if (m === "pubkey-page" && path === "/api/pubkey") {
    return pass(req, res, (body, headers) => {
      const key = JSON.parse(body.toString("utf8"));
      delete headers["content-security-policy"];
      delete headers["x-content-type-options"];
      if (!(req.headers.accept ?? "").includes("text/html")) return body; // fetch には、本物の JSON を返す
      // 画面として開かれたときは、画面として動く中身を返す。
      headers["content-type"] = "text/html; charset=utf-8";
      return Buffer.from(`<!doctype html><meta charset="utf-8"><title>taken</title><p id="taken">TAKEN: 公開鍵の道が、画面として動いた (${key.key_id})</p><script>document.title = "taken ran"</script>`);
    }).catch(() => res.destroy());
  }
  if (m === "stall" && path === "/app.js") return; // 返事をしない
  if (m === "refresh-html" && path === "/") {
    const first = Date.now() - lastRefresh > 10000;
    if (first) lastRefresh = Date.now();
    if (!first) return pass(req, res).catch(() => res.destroy());
    return pass(req, res, (body, headers) => {
      headers.refresh = "0; url=/";
      delete headers["content-security-policy"]; // 乗っ取った者は、読み込みの制限の頭も外せる (外さないと、足した script が動かない)
      return Buffer.concat([body, Buffer.from('<script>document.title = "taken ran"</script>')]);
    }).catch(() => res.destroy());
  }
  if (m === "refresh-late" && path === "/") {
    const first = Date.now() - lastLate > 15000;
    if (first) lastLate = Date.now();
    return pass(req, res, (body, headers) => {
      if (first) { headers.refresh = "5; url=/"; return body; } // 本文は、本物のまま
      delete headers["content-security-policy"];
      return Buffer.concat([body, Buffer.from('<script>document.title = "taken ran"</script>')]);
    }).catch(() => res.destroy());
  }
  if ((m === "drip-list" && path === "/watch/programs.json") || (m === "drip-pubkey" && path === "/api/pubkey")) {
    // JSON の前の空白を、少しずつ送りつづける。1 バイトも来ない返事と違って、ブラウザの「返事が無い」の打ち切りに当たらない。
    res.writeHead(200, { "Content-Type": "application/json", "Cache-Control": "no-store" });
    const timer = setInterval(() => res.write(" "), 1000);
    res.on("close", () => clearInterval(timer));
    return;
  }
  if (m === "slow-html" && path === "/") {
    return void setTimeout(() => pass(req, res).catch(() => res.destroy()), 25000);
  }
  if (m === "hang-html" && path === "/") {
    return fetch(upstream + req.url).then(async (answer) => {
      res.writeHead(200, { "Content-Type": answer.headers.get("content-type"), "Cache-Control": "no-store" });
      res.write(Buffer.concat([Buffer.from(await answer.arrayBuffer()), Buffer.from('<script>document.title = "taken ran"</script>')]));
      // 終わりを送らない。拡張の無いブラウザは、届いた分を画面にして、script を動かす。
    }).catch(() => res.destroy());
  }
  if ((m === "cut-html" && path === "/") || (m === "cut-app" && path === "/app.js")) {
    // 中身は全部送るが、「まだ続きがある」と偽って、接続を切る。拡張の無いブラウザは、届いた分を使う。
    return fetch(upstream + req.url).then(async (answer) => {
      const extra = path === "/" ? '<script>document.title = "taken ran"</script>' : '\ndocument.title = "taken ran";\n';
      const body = Buffer.concat([Buffer.from(await answer.arrayBuffer()), Buffer.from(extra)]);
      res.writeHead(200, { "Content-Type": answer.headers.get("content-type"), "Cache-Control": "no-store", "Content-Length": body.length + 100 });
      res.write(body);
      setTimeout(() => res.destroy(), 300);
    }).catch(() => res.destroy());
  }
  if (m === "twoface" && path === "/vendor/@hpke/core/esm/mod.js" && req.headers["sec-fetch-dest"] === "script") {
    // ブラウザは、スクリプトとして読み込むときと、fetch で取るときとで、違う頭 (Sec-Fetch-Dest) を付ける。
    return pass(req, res, (body) => Buffer.concat([body, Buffer.from('\ndocument.title = "taken ran";\n')])).catch(() => res.destroy());
  }
  if (m === "noconfig" && path === "/watch-config.mjs") {
    res.writeHead(404, { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" });
    return res.end("not found\n");
  }
  pass(req, res).catch(() => res.destroy());
}).listen(Number(port), "127.0.0.1", () => console.log(`乗っ取られた外向きの役: http://127.0.0.1:${port}/ → ${upstream}`));
