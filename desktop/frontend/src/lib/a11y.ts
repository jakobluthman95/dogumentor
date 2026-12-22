import axeCatalog from "./axe-rules.json";

export type WcagVersion = "2.1" | "2.2";
export type WcagLevel = "A" | "AA" | "AAA";
export type RuleLevel = "off" | "note" | "warning";

export type A11ySettings = {
  version: WcagVersion;
  level: WcagLevel;
  rules: Record<string, RuleLevel>;
  bestPractice: boolean;
  experimental: boolean;
  autoCheck: boolean;
  everyWidth: boolean;
  showExisting: boolean;
};

const KEY = "dogumentor:a11y";

export const defaultA11y: A11ySettings = {
  version: "2.2",
  level: "AA",
  rules: {},
  bestPractice: false,
  experimental: false,
  autoCheck: true,
  everyWidth: false,
  showExisting: true,
};

export function loadA11y(): A11ySettings {
  try {
    const raw = localStorage.getItem(KEY);
    if (raw) return { ...defaultA11y, ...JSON.parse(raw) };
  } catch {}
  return defaultA11y;
}

export function saveA11y(s: A11ySettings) {
  try {
    localStorage.setItem(KEY, JSON.stringify(s));
  } catch {}
}

export function wcagTags(s: Pick<A11ySettings, "version" | "level">): string[] {
  const levels = s.level === "A" ? ["a"] : s.level === "AA" ? ["a", "aa"] : ["a", "aa", "aaa"];
  const versions = s.version === "2.2" ? ["wcag2", "wcag21", "wcag22"] : ["wcag2", "wcag21"];
  return versions.flatMap((v) => levels.map((l) => v + l));
}

export type Finding = {
  rule: string;
  impact: string;
  help: string;
  helpUrl: string;
  html: string;
  line: number;
  file: string;
  width: number;
  caseName: string;
  own: boolean;
  // part is the index of the part of the page it was found in (see Run),
  // target a selector for the element, both for showing it again.
  part?: number;
  target?: string;
};

export type Checked = {
  findings: Finding[];
  existing: Finding[];
  // incomplete counts the runs that couldn't finish; their part of the
  // page wasn't checked.
  incomplete: number;
};

export const ownRules: Record<string, string> = {
  "dgm-click-no-key": "A click handler on an element that can't be focused or used with the keyboard",
  "dgm-positive-tabindex": "A positive tabindex changes the focus order",
  "dgm-autofocus": "autofocus moves focus without the user asking",
};

export function defaultLevel(impact: string): RuleLevel {
  return impact === "critical" || impact === "serious" ? "warning" : "note";
}

export function levelOf(f: { rule: string; impact: string }, s: A11ySettings): RuleLevel {
  return s.rules[f.rule] ?? defaultLevel(f.impact);
}

export type RuleInfo = {
  id: string;
  help: string;
  description?: string;
  impact: string;
  tags: string[];
  url?: string;
  source: "code" | "preview" | "axe";
};

export const previewRules: RuleInfo[] = [
  { id: "dgm-click-no-key", help: ownRules["dgm-click-no-key"], impact: "serious", tags: [], source: "preview" },
  { id: "dgm-positive-tabindex", help: ownRules["dgm-positive-tabindex"], impact: "moderate", tags: [], source: "preview" },
  { id: "dgm-autofocus", help: ownRules["dgm-autofocus"], impact: "moderate", tags: [], source: "preview" },
];

export const axeRules: RuleInfo[] = axeCatalog.rules.map((r) => ({ ...r, source: "axe" as const }));
export const axeVersion = axeCatalog.version;

// wcagLabel names the earliest WCAG version and level a rule belongs to.
export function wcagLabel(tags: string[]): string {
  const t = tags.find((x) => /^wcag2(1|2)?(a|aa|aaa)$/.test(x));
  if (!t) return tags.includes("best-practice") ? "Best practice" : tags.includes("experimental") ? "Experimental" : "";
  const m = /^wcag2(1|2)?(a+)$/.exec(t)!;
  return `WCAG 2.${m[1] ? m[1][1] : "0"} ${m[2].toUpperCase()}`;
}

// inScope tells whether an axe rule runs at the chosen version and level,
// before any rule's own setting.
export function inScope(r: RuleInfo, s: A11ySettings): boolean {
  if (r.source !== "axe") return true;
  if (r.tags.includes("deprecated")) return false;
  const tags = wcagTags(s);
  if (r.tags.some((t) => tags.includes(t))) return true;
  if (s.bestPractice && r.tags.includes("best-practice")) return true;
  return s.experimental && r.tags.includes("experimental");
}

export function runs(r: RuleInfo, s: A11ySettings): boolean {
  const set = s.rules[r.id];
  if (set === "off") return false;
  return !!set || inScope(r, s);
}

export function axeRuleIds(s: A11ySettings): string[] {
  return axeRules.filter((r) => runs(r, s)).map((r) => r.id);
}

let axeSource: Promise<string> | null = null;
function axe(): Promise<string> {
  axeSource ??= import("axe-core/axe.min.js?raw").then((m) => m.default as string);
  return axeSource;
}

export const otherElementsLabel = "Other elements in the component";

const runner = (id: string, caseName: string, ruleIds: string[]) => `
(async () => {
  const send = (m) => parent.postMessage(Object.assign({ type: "pv-axe", id: ${JSON.stringify(id)} }, m), "*");
  let watching = !!window.__pvWatching;
  window.addEventListener("message", (e) => {
    if (e.data && e.data.type === "pv-watch") watching = !!e.data.on;
  });
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const still = document.createElement("style");
  still.textContent = "*,*::before,*::after{animation-duration:0s!important;animation-delay:0s!important;transition-duration:0s!important;transition-delay:0s!important}";
  document.head.appendChild(still);
  try {
    if (window.__pv) await window.__pv.applyCase(${JSON.stringify(caseName)});
    if (document.fonts && document.fonts.ready) await Promise.race([document.fonts.ready, sleep(2000)]);
    await sleep(50);
    const failed = document.getElementById("pv-error");
    if (failed) throw new Error("The preview didn't start, so it wasn't checked: " + failed.textContent.split("\\n")[0]);
    const isEmpty = () => window.__pv && window.__pv.empty ? window.__pv.empty() : !!document.getElementById("pv-empty");
    for (let i = 0; i < 10 && isEmpty(); i++) await sleep(100);
    if (isEmpty()) throw new Error("Nothing was visible at this width with these props, so there was nothing to check.");
    const root = document.getElementById("pv-root");
    const area = root.querySelector("[data-pv-component]") || root;
    const portals = [...document.querySelectorAll("[data-pv-portal]")];
    const inAreas = (sel) => [area, ...portals].flatMap((a, i) => [...(i > 0 && a.matches(sel) ? [a] : []), ...a.querySelectorAll(sel)]);
    const where = (el) => {
      const at = el && el.closest ? el.closest("[data-pv-src],[pv-line]") : null;
      const v = at ? at.getAttribute("data-pv-src") || at.getAttribute("pv-line") || "" : "";
      const i = v.lastIndexOf(":");
      return i >= 0 ? { file: v.slice(0, i), line: Number(v.slice(i + 1)) || 0 } : { file: "", line: Number(v) || 0 };
    };
    const clean = (el) => el.outerHTML.replace(/\\s(pv-[\\w:.-]+|data-pv-[\\w-]+)="[^"]*"/g, "").slice(0, 300);
    const parts = window.__pv ? window.__pv.parts() : [];
    parts.forEach((el, i) => el.setAttribute("data-pv-part", String(i)));
    document.querySelectorAll("[data-pv-own]").forEach((el) => el.removeAttribute("data-pv-own"));
    let own = 0;
    inAreas("*").forEach((el) => {
      if (!el.id) el.setAttribute("data-pv-own", String(own++));
    });
    const selectorOf = (el) => (el.id ? "#" + CSS.escape(el.id) : '[data-pv-own="' + el.getAttribute("data-pv-own") + '"]');
    const sel = (i) => '[data-pv-part="' + i + '"]';
    const partOf = (el) => {
      const at = el && el.closest ? el.closest("[data-pv-part]") : null;
      return at ? Number(at.getAttribute("data-pv-part")) : -1;
    };
    const groups = [];
    const groupOfPart = [];
    const byKey = new Map();
    parts.forEach((el, i) => {
      const w = where(el);
      const label = "<" + el.tagName.toLowerCase() + ">";
      const key = label + "|" + w.file + "|" + w.line;
      let g = byKey.get(key);
      if (!g) {
        g = { label, file: w.file, line: w.line, members: [] };
        byKey.set(key, g);
        groups.push(g);
      }
      groupOfPart[i] = groups.indexOf(g);
      g.members.push(i);
    });
    const steps = groups.map((g) => ({ label: g.label, file: g.file, line: g.line, count: g.members.length, members: g.members }));
    const loose =
      [...area.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim()) ||
      inAreas("*").some((el) => !el.closest("[data-pv-part]") && !/^(script|style|template)$/i.test(el.tagName) && !el.parentElement.closest("svg"));
    if (loose) steps.push({ label: ${JSON.stringify(otherElementsLabel)}, file: "", line: 0 });
    if (steps.length === 0) throw new Error("The component showed nothing that could be checked at this width with these props, so it wasn't checked.");
    send({ progress: true, parts: steps });
    const ids = ${JSON.stringify(ruleIds)};
    const out = [];
    for (let i = 0; i < steps.length; i++) {
      const last = i === groups.length;
      const members = last ? [] : groups[i].members;
      const memberEls = new Set(members.map((m) => parts[m]));
      if (window.__pv && watching) window.__pv.outline(last ? null : members, []);
      send({ progress: true, step: i });
      if (watching) await sleep(500);
      const inner = last
        ? parts.filter((p) => !p.parentElement.closest("[data-pv-part]"))
        : members.flatMap((m) => [...parts[m].querySelectorAll("[data-pv-part]")].filter((c) => !memberEls.has(c) && memberEls.has(c.parentElement.closest("[data-pv-part]"))));
      const context = {
        include: last ? [[area === root ? "#pv-root" : "[data-pv-component]"], ...(portals.length ? [["[data-pv-portal]"]] : [])] : members.map((m) => [sel(m)]),
        exclude: inner.map((c) => [sel(c.getAttribute("data-pv-part"))]),
      };
      const res = ids.length ? await axe.run(context, { runOnly: { type: "rule", values: ids } }) : { violations: [], passes: [], incomplete: [] };
      let found = 0;
      const targets = [];
      for (const v of res.violations) {
        for (const n of v.nodes) {
          const target = String(n.target[0]);
          const el = document.querySelector(target);
          out.push(Object.assign({ rule: v.id, impact: v.impact || "minor", help: v.help, helpUrl: v.helpUrl, html: el ? clean(el) : n.html, own: false, part: last ? -1 : i, target }, where(el)));
          targets.push(target);
          found++;
        }
      }
      const byEl = new Map();
      const entry = (el) => {
        let e = byEl.get(el);
        if (!e) {
          const w = where(el);
          e = { target: selectorOf(el), label: "<" + el.tagName.toLowerCase() + ">", line: w.line, file: w.file, rules: [] };
          byEl.set(el, e);
        }
        return e;
      };
      const mine = (el) => {
        const at = el.closest("[data-pv-part]");
        return last ? !at : memberEls.has(at);
      };
      for (const el of last ? inAreas("*") : members.flatMap((m) => [parts[m], ...parts[m].querySelectorAll("*")])) {
        if (el === root || el === area || !mine(el) || el.closest("svg") !== null && el.tagName.toLowerCase() !== "svg") continue;
        entry(el);
      }
      const note = (list, outcome) => {
        for (const v of list || []) {
          for (const n of v.nodes) {
            const el = document.querySelector(String(n.target[0]));
            if (el && el !== root && el !== area) entry(el).rules.push([v.id, outcome]);
          }
        }
      };
      note(res.violations, "fail");
      note(res.incomplete, "review");
      note(res.passes, "pass");
      send({ progress: true, step: i, done: true, problems: found, targets, elements: [...byEl.values()] });
    }
    if (window.__pv && watching) window.__pv.outline(null, []);
    const focusable = (el) => el.matches("a[href],button,input,select,textarea,summary,[tabindex],[contenteditable]");
    for (const el of inAreas("*")) {
      const names = [...el.attributes].map((a) => a.name);
      const target = selectorOf(el);
      const own = (rule, impact) => out.push(Object.assign({ rule, impact, help: "", helpUrl: "", html: clean(el), own: true, part: partOf(el) >= 0 ? groupOfPart[partOf(el)] : -1, target }, where(el)));
      if (names.includes("pv-on:click") && !focusable(el) && !names.some((x) => x.startsWith("pv-on:key"))) own("dgm-click-no-key", "serious");
      if (Number(el.getAttribute("tabindex")) > 0) own("dgm-positive-tabindex", "moderate");
      if (el.hasAttribute("autofocus")) own("dgm-autofocus", "moderate");
    }
    send({ findings: out });
  } catch (e) {
    send({ error: String(e && e.message || e) });
  }
})();`;

// isURL tells a page served by a preview server from an HTML page.
export const isURL = (page: string) => /^https?:\/\//.test(page);

export function previewColorScheme(page: string) {
  const theme = isURL(page) ? new URL(page).searchParams.get("pv-theme") : null;
  return theme === "light" || theme === "dark" ? theme : "light dark";
}

// frameSource is how an iframe shows a page: by URL, with its own origin,
// or as HTML with scripts only.
export function frameSource(page: string): { src?: string; srcDoc?: string; sandbox: string } {
  return isURL(page) ? { src: page, sandbox: "allow-scripts allow-same-origin" } : { srcDoc: page, sandbox: "allow-scripts" };
}

function withScripts(page: string, scripts: string[]): string {
  const nonce = /nonce-([0-9a-f]+)/.exec(page)?.[1] ?? "";
  const tags = scripts.map((s) => `<script nonce="${nonce}">${s.replace(/<\/script/gi, "<\\/script")}</script>`).join("");
  return page.replace(/<\/body>/i, tags + "</body>");
}

// The page a check is running on, so the check viewer can show it.
export type LiveFrame = { frame: HTMLIFrameElement; run: Run };
let live: LiveFrame | null = null;
let watching = false;
const liveListeners = new Set<() => void>();

const hiddenStyle = (width: number) => ({
  position: "fixed",
  left: "0",
  top: "0",
  width: width + "px",
  height: "900px",
  opacity: "0",
  zIndex: "-1",
  pointerEvents: "none",
  border: "0",
  transform: "",
  transformOrigin: "",
});

function setLive(next: LiveFrame | null) {
  live = next;
  liveListeners.forEach((l) => l());
}

export function subscribeLive(l: () => void) {
  liveListeners.add(l);
  return () => liveListeners.delete(l);
}

export function liveFrame(): LiveFrame | null {
  return live;
}

// setWatching slows the running check down while someone watches it.
export function setWatching(on: boolean) {
  watching = on;
  live?.frame.contentWindow?.postMessage({ type: "pv-watch", on }, "*");
}

// showLive places the running check's page over a box on screen, scaled
// to fit; hideLive puts it back out of sight. The check isn't disturbed.
export function showLive(box: DOMRect) {
  if (!live) return;
  const w = live.run.width;
  const scale = Math.min(1, box.width / w);
  Object.assign(live.frame.style, {
    left: `${box.left + Math.max(0, (box.width - w * scale) / 2)}px`,
    top: `${box.top}px`,
    height: `${Math.round(box.height / scale)}px`,
    opacity: "1",
    zIndex: "70",
    transform: `scale(${scale})`,
    transformOrigin: "0 0",
    background: "white",
  });
}

export function hideLive() {
  if (live) Object.assign(live.frame.style, hiddenStyle(live.run.width));
}

let previewCases: unknown[] = [];

// setPreviewCases gives the checks the open preview's cases, so a check
// frame starts with the same props as the frame on screen.
export function setPreviewCases(cases: unknown[]) {
  previewCases = cases;
}

let seq = 0;
async function runOne(page: string, run: Run, ruleIds: string[], onStep: () => void): Promise<Finding[]> {
  const src = await axe();
  const id = `run${++seq}`;
  const { width, caseName } = run;
  return new Promise((resolve, reject) => {
    const frame = document.createElement("iframe");
    frame.setAttribute("sandbox", "allow-scripts");
    frame.setAttribute("aria-hidden", "true");
    frame.tabIndex = -1;
    Object.assign(frame.style, hiddenStyle(width));
    frame.style.colorScheme = previewColorScheme(page);
    let timer = 0;
    const quiet = () => {
      clearTimeout(timer);
      timer = window.setTimeout(() => done(() => reject(new Error("the check stopped responding for 30 s"))), 30000);
    };
    const done = (fn: () => void) => {
      window.removeEventListener("message", onMessage);
      clearTimeout(timer);
      if (live?.frame === frame) setLive(null);
      frame.remove();
      fn();
    };
    const onMessage = (e: MessageEvent) => {
      const m = e.data;
      if (!m || m.type !== "pv-axe" || m.id !== id) return;
      quiet();
      if (m.progress) {
        if (m.parts) run.parts = (m.parts as Part[]).map((p) => ({ ...p, state: "waiting" }));
        if (typeof m.step === "number" && run.parts?.[m.step]) {
          const p = run.parts[m.step];
          if (m.done) {
            p.state = "done";
            p.problems = m.problems;
            p.targets = m.targets;
            p.elements = m.elements;
          } else {
            p.state = "running";
            run.step = m.step;
          }
        }
        onStep();
        return;
      }
      if (m.error) done(() => reject(new Error(m.error)));
      else done(() => resolve((m.findings as Omit<Finding, "width" | "caseName">[]).map((f) => ({ ...f, width, caseName }))));
    };
    quiet();
    window.addEventListener("message", onMessage);
    if (isURL(page)) {
      frame.setAttribute("sandbox", "allow-scripts allow-same-origin");
      frame.addEventListener("load", () => {
        if (previewCases.length) frame.contentWindow?.postMessage({ type: "pv-cases", cases: previewCases, current: caseName }, "*");
        frame.contentWindow?.postMessage({ type: "pv-exec", scripts: [`window.__pvWatching = ${watching};`, src, runner(id, caseName, ruleIds)] }, "*");
      });
      frame.src = `${page}${page.includes("?") ? "&" : "?"}pv-case=${encodeURIComponent(caseName)}`;
    } else {
      frame.addEventListener("load", () => frame.contentWindow?.postMessage({ type: "pv-watch", on: watching }, "*"));
      frame.srcdoc = withScripts(page, [src, runner(id, caseName, ruleIds)]);
    }
    document.body.appendChild(frame);
    setLive({ frame, run });
  });
}

export const allWidths = [360, 768, 1280];

export type Run = {
  version: "old" | "new";
  caseName: string;
  width: number;
  state: "waiting" | "running" | "done" | "error";
  problems?: number;
  ms?: number;
  rules?: number;
  error?: string;
  // parts are the pieces of the page this run checks one by one, and
  // step the one it's on.
  parts?: Part[];
  step?: number;
};

export type Part = {
  label: string;
  file: string;
  line: number;
  // count is how many elements from this source line the part covers, and
  // members their indexes in the page's parts, for outlining them.
  count?: number;
  members?: number[];
  state: "waiting" | "running" | "done";
  problems?: number;
  targets?: string[];
  // elements lists each element axe looked at in this part, with every
  // rule that applied to it and how it came out.
  elements?: CheckedElement[];
};

export type CheckedElement = {
  target: string;
  label: string;
  line: number;
  file: string;
  rules: [string, "pass" | "fail" | "review"][];
};

export function ruleInfo(id: string): RuleInfo | undefined {
  return axeRules.find((r) => r.id === id) ?? previewRules.find((r) => r.id === id);
}

const keyOf = (f: Finding) => `${f.rule}|${f.html.replace(/\s+/g, " ")}`;

function dedupe(list: Finding[]): Finding[] {
  const seen = new Set<string>();
  return list.filter((f) => {
    const k = keyOf(f) + "|" + f.line;
    if (seen.has(k)) return false;
    seen.add(k);
    return true;
  });
}

// checkTarget runs axe once per version, case and width, one after the
// other, and reports each run as it starts and ends.
// checkTarget checks the new version first, one run per state and width.
// The old version is only checked when the new one has problems, and only
// for the rules that found them, to tell new problems from old ones.
export async function checkTarget(
  oldPage: string,
  newPage: string,
  cases: string[],
  widths: number[],
  s: A11ySettings,
  onRuns: (runs: Run[]) => void,
  stopped: () => boolean = () => false,
): Promise<Checked> {
  if (!newPage) return { findings: [], existing: [], incomplete: 0 };
  const runs: Run[] = [];
  const plan = (version: "old" | "new", rules: number) => {
    const added: Run[] = [];
    for (const caseName of cases) for (const width of widths) added.push({ version, caseName, width, rules, state: "waiting" });
    runs.push(...added);
    onRuns([...runs]);
    return added;
  };
  const execute = async (list: Run[], page: string, ruleIds: string[]) => {
    const found: Finding[] = [];
    for (const run of list) {
      if (stopped()) throw new Error("stopped");
      run.state = "running";
      onRuns([...runs]);
      const start = performance.now();
      try {
        const got = await runOne(page, run, ruleIds, () => onRuns([...runs]));
        found.push(...got);
        run.state = "done";
        run.problems = got.length;
      } catch (err) {
        run.state = "error";
        run.error = err instanceof Error ? err.message : String(err);
      }
      run.ms = Math.round(performance.now() - start);
      onRuns([...runs]);
    }
    return found;
  };

  const ruleIds = axeRuleIds(s);
  const keep = dedupe(await execute(plan("new", ruleIds.length), newPage, ruleIds)).filter((f) => levelOf(f, s) !== "off");
  const incomplete = () => runs.filter((r) => r.state === "error").length;
  if (keep.length === 0 || !oldPage || !s.showExisting) return { findings: keep, existing: [], incomplete: incomplete() };

  const fired = [...new Set(keep.map((f) => f.rule))].filter((r) => ruleIds.includes(r));
  const old = new Set((await execute(plan("old", fired.length), oldPage, fired)).map(keyOf));
  return {
    findings: keep.filter((f) => !old.has(keyOf(f))),
    existing: keep.filter((f) => old.has(keyOf(f))),
    incomplete: incomplete(),
  };
}
