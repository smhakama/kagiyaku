browser.runtime.sendMessage({ type: "status" }).then((status) => {
  document.getElementById("status").textContent = JSON.stringify(status, null, 1);
});
