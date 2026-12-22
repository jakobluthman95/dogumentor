import { Call, Events } from "@wailsio/runtime";
import { liveFrame } from "@/lib/a11y";

// The debug bridge exists only in local builds made with the dgmdebug tag
// (make desktop-dev-install). In any other build the app has no
// DebugService, the first call fails, and nothing here is switched on.

const svc = "main.DebugService.";

function describe(v: unknown, depth = 0): unknown {
  if (v instanceof Element) return v.outerHTML.length > 2000 ? v.outerHTML.slice(0, 2000) + "…" : v.outerHTML;
  if (v instanceof NodeList || v instanceof HTMLCollection) return [...v].map((x) => describe(x, depth + 1));
  if (Array.isArray(v)) return depth > 3 ? "[…]" : v.map((x) => describe(x, depth + 1));
  if (v instanceof Error) return `${v.name}: ${v.message}\n${v.stack ?? ""}`;
  if (v && typeof v === "object" && depth < 4) {
    return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, describe(x, depth + 1)]));
  }
  return v;
}

function text(v: unknown): string {
  try {
    const out = JSON.stringify(describe(v), null, 2);
    return out === undefined ? String(v) : out;
  } catch {
    return String(v);
  }
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

let frameSeq = 0;

// findFrame picks a preview page: "new" or "old" (the preview window),
// "replay" (the check viewer), "check" (the page a running accessibility
// check is on), a number (any iframe, in page order) or a selector.
function findFrame(which: string | number): HTMLIFrameElement | null {
  const frames = [...document.querySelectorAll<HTMLIFrameElement>("iframe")];
  if (typeof which === "number") return frames[which] ?? null;
  const byTitle = (start: string) => frames.find((f) => f.title.startsWith(start)) ?? null;
  switch (which) {
    case "new":
      return byTitle("New version");
    case "old":
      return byTitle("Old version");
    case "replay":
      return byTitle("Replay");
    case "check":
      return liveFrame()?.frame ?? null;
  }
  return document.querySelector<HTMLIFrameElement>(which);
}

function frame(which: string | number) {
  return {
    eval(code: string, ms = 10000): Promise<unknown> {
      const f = findFrame(which);
      if (!f?.contentWindow) return Promise.reject(new Error(`no preview page for ${String(which)}`));
      const id = `f${++frameSeq}`;
      return new Promise((resolve, reject) => {
        const timer = setTimeout(() => {
          window.removeEventListener("message", on);
          reject(new Error(`the preview page didn't answer in ${ms} ms`));
        }, ms);
        const on = (e: MessageEvent) => {
          if (e.data?.type !== "pv-debug-result" || e.data.id !== id) return;
          clearTimeout(timer);
          window.removeEventListener("message", on);
          if (e.data.error) reject(new Error(e.data.error));
          else resolve(e.data.value ? JSON.parse(e.data.value) : null);
        };
        window.addEventListener("message", on);
        f.contentWindow!.postMessage({ type: "pv-debug-eval", id, code }, "*");
      });
    },
  };
}

// Helpers for code sent to the bridge, available as `dgm`.
const helpers = {
  frame,
  call: (method: string, ...args: unknown[]) => Call.ByName(method.includes(".") ? "main." + method : method, ...args),
  frames: () => [...document.querySelectorAll<HTMLIFrameElement>("iframe")].map((f, i) => ({ i, title: f.title, width: f.style.width })),
  sleep,
  q: (sel: string) => document.querySelector(sel),
  qa: (sel: string) => [...document.querySelectorAll(sel)],
  byText(t: string, sel = "button, a, [role=button], [role=tab], label, summary, li, span, p, h1, h2, h3") {
    return [...document.querySelectorAll<HTMLElement>(sel)].find((el) => el.textContent?.trim() === t)
      ?? [...document.querySelectorAll<HTMLElement>(sel)].find((el) => el.textContent?.includes(t)) ?? null;
  },
  click(target: string | Element) {
    const el = typeof target === "string" ? (document.querySelector(target) ?? helpers.byText(target)) : target;
    if (!el) throw new Error(`nothing to click for ${String(target)}`);
    (el as HTMLElement).click();
    return (el as HTMLElement).outerHTML.slice(0, 200);
  },
  async waitFor(sel: string, ms = 10000) {
    const end = Date.now() + ms;
    while (Date.now() < end) {
      const el = document.querySelector(sel) ?? helpers.byText(sel);
      if (el) return el;
      await sleep(100);
    }
    throw new Error(`waited ${ms} ms for ${sel}`);
  },
  text: (sel = "body") => (document.querySelector(sel) as HTMLElement | null)?.innerText ?? "",
};

export async function startDebugBridge() {
  try {
    if (!(await Call.ByName(svc + "Enabled"))) return;
  } catch {
    return;
  }
  const log = (level: string, args: unknown[]) => {
    Call.ByName(svc + "Log", level, args.map((a) => (typeof a === "string" ? a : text(a))).join(" ")).catch(() => {});
  };
  for (const level of ["log", "info", "warn", "error", "debug"] as const) {
    const orig = console[level].bind(console);
    console[level] = (...args: unknown[]) => {
      orig(...args);
      log(level, args);
    };
  }
  window.addEventListener("error", (e) => log("uncaught", [`${e.message}\n${e.error?.stack ?? ""}`]));
  window.addEventListener("unhandledrejection", (e) => log("unhandled rejection", [e.reason]));
  (window as unknown as { dgm: typeof helpers }).dgm = helpers;
  Events.On("debug:eval", async (ev) => {
    const { id, code } = ev.data as { id: string; code: string };
    try {
      const fn = new Function("dgm", `return (async () => {\n${code}\n})()`);
      const value = await fn(helpers);
      await Call.ByName(svc + "Result", id, text(value), "");
    } catch (err) {
      await Call.ByName(svc + "Result", id, "", err instanceof Error ? `${err.message}\n${err.stack ?? ""}` : String(err));
    }
  });
  console.info("Dogumentor debug bridge is on (local build).");
}
