import type { RenderOutcome } from "./preview-inputs";

export function checkPreviewRendering({
  page, route, width, height, props, fill, signal,
}: {
  page: string;
  route: string;
  width: number;
  height: number;
  props: Record<string, unknown>;
  fill?: boolean;
  signal: AbortSignal;
}): Promise<RenderOutcome> {
  const base = new URL(page);
  const url = new URL(route || "/", base.origin);
  if (url.origin !== base.origin || signal.aborted) return Promise.resolve("unknown");
  base.searchParams.forEach((value, key) => url.searchParams.set(key, value));
  url.searchParams.set("pv-probe", "1");
  const frame = document.createElement("iframe");
  frame.title = "Preview rendering check";
  frame.setAttribute("aria-hidden", "true");
  frame.tabIndex = -1;
  frame.setAttribute("sandbox", "allow-scripts allow-same-origin");
  Object.assign(frame.style, {
    position: "fixed", left: "0", top: "0", opacity: "0", zIndex: "-1", pointerEvents: "none", border: "0",
    width: `${width}px`, height: `${height}px`,
    colorScheme: base.searchParams.get("pv-theme") ?? "light dark",
  });
  return new Promise((resolve) => {
    let settle: number | undefined;
    let errored = false;
    const finish = (outcome: RenderOutcome) => {
      window.clearTimeout(timeout);
      window.clearTimeout(settle);
      window.removeEventListener("message", receive);
      signal.removeEventListener("abort", cancel);
      frame.remove();
      resolve(outcome);
    };
    const cancel = () => finish("unknown");
    const receive = (event: MessageEvent) => {
      if (event.source !== frame.contentWindow || event.origin !== url.origin) return;
      switch (event.data?.type) {
        case "pv-probe-ready":
          frame.contentWindow?.postMessage({ type: "pv-probe-start", props, fill }, url.origin);
          break;
        case "pv-error":
          errored = true;
          break;
        case "pv-content":
          if (typeof event.data.missingContent !== "boolean") break;
          window.clearTimeout(settle);
          settle = window.setTimeout(() => {
            finish(event.data.missingContent ? (errored ? "error" : "blank") : "renders");
          }, 750);
          break;
      }
    };
    const timeout = window.setTimeout(() => finish(errored ? "error" : "unknown"), 8000);
    signal.addEventListener("abort", cancel, { once: true });
    window.addEventListener("message", receive);
    frame.src = url.href;
    document.body.appendChild(frame);
  });
}
