const KINDS = { mismatch: "一覧のハッシュと違う", not_listed: "一覧に無いものが届いた", list_invalid: "一覧が無い・署名が合わない・期限が切れている", pubkey: "公開鍵が一覧と違う" };
const query = new URLSearchParams(location.search);
document.getElementById("shop").textContent = query.get("shop") ?? "";
document.getElementById("kind").textContent = KINDS[query.get("kind")] ?? "不明";
document.getElementById("path").textContent = query.get("path") ?? "";
