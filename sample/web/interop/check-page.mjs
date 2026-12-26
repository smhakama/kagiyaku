// 通しの確認用: ブラウザの代わりに、画面が読み込むファイルを全部たどる。
// 画面の import map と、プログラムの中の import をたどり、どれも取得できることを確かめる。
// ブラウザでの表示そのものは確かめられない。
// 使い方: node interop/check-page.mjs <外向きのサーバーの URL>
const [baseUrl] = process.argv.slice(2);

const page = await fetch(baseUrl + "/");
const html = await page.text();
const csp = page.headers.get("content-security-policy") ?? "";
const mapMatch = html.match(/<script type="importmap">(.*?)<\/script>/s);
if (!page.ok || !mapMatch) throw new Error("画面か import map を取得できない");
const imports = JSON.parse(mapMatch[1]).imports;

const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(mapMatch[1]));
const hash = "sha256-" + Buffer.from(digest).toString("base64");
if (!csp.includes(hash)) throw new Error("import map のハッシュが、読み込みの制限に入っていない");
if (csp.includes("unsafe-inline")) throw new Error("読み込みの制限が緩い");

const seen = new Set();
const skipped = new Set();
async function walk(url) {
  if (seen.has(url)) return;
  seen.add(url);
  const response = await fetch(url);
  const type = response.headers.get("content-type") ?? "";
  if (!response.ok || !type.includes("javascript")) {
    throw new Error(`取得できない: ${url} (${response.status} ${type})`);
  }
  // 説明の文 (コメント) の中の例は、読み込みではないので外す。
  const source = (await response.text())
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/^\s*\/\/.*$/gm, "");
  const staticPatterns = [
    /^\s*(?:import|export)\b[^;'"]*?\bfrom\s*["']([^"']+)["']/gm,
    /^\s*import\s*["']([^"']+)["']/gm,
  ];
  const specifiers = staticPatterns.flatMap((p) => [...source.matchAll(p)].map((m) => m[1]));
  // 実行の途中で読み込む書き方 (import("...")) は、その行に来たときだけ読み込まれる。
  // 相対の場所のものはたどり、名前だけのもの (Node.js 用の予備など) は一覧にして知らせる。
  for (const match of source.matchAll(/\bimport\(\s*["']([^"']+)["']\s*\)/g)) {
    if (match[1].startsWith("/") || match[1].startsWith(".")) specifiers.push(match[1]);
    else skipped.add(`${match[1]} (${new URL(url).pathname})`);
  }
  for (const specifier of specifiers) {
    const next = imports[specifier] ?? specifier;
    if (!next.startsWith("/") && !next.startsWith(".")) {
      throw new Error(`import map に無い名前: ${specifier} (${url})`);
    }
    await walk(new URL(next, url).href);
  }
}
await walk(new URL("/app.js", baseUrl).href);
const style = await fetch(baseUrl + "/style.css");
if (!style.ok) throw new Error("style.css を取得できない");
process.stdout.write(`画面が読み込むプログラム: ${seen.size} 個。どれも取得できた。\n`);
for (const item of skipped) {
  process.stdout.write(`たどらなかった読み込み (その行に来たときだけ実行される): ${item}\n`);
}
