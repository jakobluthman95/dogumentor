//go:build dgmdebug

package preview

func init() {
	debugScript = `window.addEventListener("message", async (e) => {
  const m = e.data || {};
  if (m.type !== "pv-debug-eval") return;
  let value, error = "";
  try {
    value = await new Function("pv", "return (async () => {\n" + m.code + "\n})()")(window.__pv);
  } catch (err) {
    error = String((err && err.stack) || err);
  }
  let text;
  try {
    text = JSON.stringify(value instanceof Element ? value.outerHTML : value === undefined ? null : value);
  } catch {
    text = JSON.stringify(String(value));
  }
  e.source.postMessage({ type: "pv-debug-result", id: m.id, value: text, error }, "*");
});`
}
