// 同意の最小の画面。文言と見せ方は、決めていない (ADR-028)。
const show = (consent) => { document.getElementById("state").textContent = consent ? "同意している (見張りになっている)" : "同意していない (何も見ていない)"; };
browser.runtime.sendMessage({ type: "status" }).then((status) => {
  document.getElementById("shops").textContent = status.shops.join("、") || "(登録簿が空)";
  show(status.consent);
});
for (const [id, value] of [["agree", true], ["decline", false]]) {
  document.getElementById(id).addEventListener("click", async () => {
    show((await browser.runtime.sendMessage({ type: "consent", value })).consent);
  });
}
