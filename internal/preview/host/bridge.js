(() => {
  const ok = () => Promise.resolve(new Response("{}", { status: 200, headers: { "content-type": "application/json" } }));
  const realFetch = window.fetch.bind(window);
  window.fetch = (input, init) => {
    const url = typeof input === "string" ? input : input && input.url ? input.url : String(input);
    try {
      const u = new URL(url, location.href);
      if (u.origin === location.origin && /^\/(_nuxt\/|@vite|@fs|@id|node_modules\/|__vite)/.test(u.pathname)) return realFetch(input, init);
    } catch {}
    return ok();
  };
  window.XMLHttpRequest = function () {
    return { open() {}, send() {}, setRequestHeader() {}, abort() {}, addEventListener() {}, removeEventListener() {} };
  };
  window.open = () => null;
  try {
    history.pushState = history.replaceState = () => {};
  } catch {}
  document.addEventListener("click", (e) => {
    const a = e.target && e.target.closest && e.target.closest("a[href]");
    if (a) e.preventDefault();
  }, true);
  document.addEventListener("submit", (e) => e.preventDefault(), true);

  const post = (m) => parent.postMessage(m, "*");
  const root = () => document.getElementById("pv-root");
  const clone = (v) => JSON.parse(JSON.stringify(v ?? {}));
  let mounted = null;
  const query = new URLSearchParams(location.search);
  const isProbe = query.has("pv-probe");
  let resolveProbe;
  const probeReady = isProbe ? new Promise((resolve) => { resolveProbe = resolve; }) : null;
  const storeKey = "dgm-pv:" + (query.get("pv-file") || "") + (query.get("pv-export") && query.get("pv-export") !== "default" ? "#" + query.get("pv-export") : "");
  const stored = (() => {
    if (isProbe) return null;
    try {
      return JSON.parse(localStorage.getItem(storeKey) || "null");
    } catch {
      return null;
    }
  })();
  let cases = stored && Array.isArray(stored.cases) && stored.cases.length ? stored.cases : [{ name: "default", props: {} }];
  let current = query.get("pv-case") || cases[0].name;
  const save = () => {
    try {
      localStorage.setItem(storeKey, JSON.stringify({ cases }));
    } catch {}
  };
  const caseOf = (name) => cases.find((x) => x.name === name) || cases[0] || { name: "default", props: {} };
  // atRoute moves the page to a case's route before the component starts,
  // since a component may read the route as it sets up.
  function atRoute(name) {
    if (isProbe) return true;
    const target = new URL(caseOf(name).route || "/", location.origin);
    if (target.pathname === location.pathname && (query.get("pv-case") || cases[0].name) === name) {
      sessionStorage.removeItem("dgm-pv-hops");
      return true;
    }
    const hops = Number(sessionStorage.getItem("dgm-pv-hops") || 0);
    if (hops >= 3) {
      sessionStorage.removeItem("dgm-pv-hops");
      return true;
    }
    sessionStorage.setItem("dgm-pv-hops", String(hops + 1));
    const q = new URLSearchParams(location.search);
    target.searchParams.forEach((v, k) => q.set(k, v));
    q.set("pv-case", name);
    location.replace(target.pathname + "?" + q.toString());
    return false;
  }
  let readyResolve;
  const ready = new Promise((r) => (readyResolve = r));

  const override = (theme) => theme === "light" || theme === "dark" ? theme : null;
  let theme = override(query.get("pv-theme"));
  let setAppTheme;
  let providerCount = 0;
  let previousTheme;
  const themeListeners = new Set();
  const html = document.documentElement;
  function applyTheme() {
    for (const name of ["dark", "light"]) {
      if (html.classList.contains(name) !== (theme === name)) html.classList.toggle(name, theme === name);
    }
    if (html.style.colorScheme !== theme) html.style.colorScheme = theme;
  }
  const themeObserver = new MutationObserver(applyTheme);
  function updateTheme() {
    if (setAppTheme || providerCount || !theme) {
      if (previousTheme) {
        themeObserver.disconnect();
        html.classList.toggle("dark", previousTheme.dark);
        html.classList.toggle("light", previousTheme.light);
        html.style.setProperty("color-scheme", previousTheme.scheme, previousTheme.priority);
        previousTheme = undefined;
      }
      return;
    }
    if (!previousTheme) {
      previousTheme = {
        dark: html.classList.contains("dark"),
        light: html.classList.contains("light"),
        scheme: html.style.colorScheme,
        priority: html.style.getPropertyPriority("color-scheme"),
      };
      themeObserver.observe(html, { attributes: true, attributeFilter: ["class", "style"] });
    }
    applyTheme();
  }
  window.__pvTheme = {
    get: () => theme,
    subscribe(listener) {
      themeListeners.add(listener);
      return () => themeListeners.delete(listener);
    },
    useProvider() {
      providerCount++;
      updateTheme();
      return () => {
        providerCount--;
        updateTheme();
      };
    },
  };
  function setTheme(next) {
    if (theme === next) return;
    theme = next;
    updateTheme();
    setAppTheme?.(theme);
    for (const listener of themeListeners) listener();
  }
  const seenErrors = new Set();
  function showError(message, own) {
    const el = root();
    if (!el || seenErrors.has(message)) return;
    seenErrors.add(message);
    document.getElementById("pv-empty")?.remove();
    let box = document.getElementById("pv-error");
    if (!box) {
      box = document.createElement("pre");
      box.id = "pv-error";
      box.setAttribute("style", "white-space:pre-wrap;font:12px/1.5 ui-monospace,monospace;color:#991b1b;background:#fef2f2;border:1px solid #fecaca;border-radius:6px;padding:10px;margin:0 0 12px");
      el.prepend(box);
    }
    if (!own && !document.getElementById("pv-error-hint")) {
      const hint = document.createElement("div");
      hint.setAttribute("style", "font:12px/1.5 system-ui,sans-serif;color:#7f1d1d;margin-top:8px");
      hint.textContent = "The page is at " + location.pathname + ". If the component reads the URL, set a Route for this case in the Props panel. If it needs a provider or plugin the app adds around it, add that in the app's preview setup file.";
      box.after(hint);
      hint.id = "pv-error-hint";
    }
    box.textContent = (box.textContent ? box.textContent + "\n\n" : "") + message;
    post({ type: "pv-error", message });
  }
  const describe = (e) => {
    if (!e || !e.message) return String(e);
    const at = String(e.stack || "").split("\n").filter((l) => /^\s*at |@/.test(l)).slice(0, 3).map((l) => "  " + l.trim().replace(/https?:\/\/127\.0\.0\.1:\d+/g, ""));
    return at.length ? e.message + "\n" + at.join("\n") : e.message;
  };
  // Vite's own client (hot reload) isn't part of the component: its errors,
  // such as a hot-reload socket that can't connect, aren't shown.
  const fromViteClient = (e) => /\/@vite\/client|\/@vite\/env/.test(String((e && (e.stack || e.filename)) || ""));
  window.addEventListener("error", (e) => {
    if (fromViteClient(e.error) || fromViteClient(e)) return;
    showError(describe(e.error || e.message));
  });
  window.addEventListener("unhandledrejection", (e) => {
    if (fromViteClient(e.reason)) return;
    showError(describe(e.reason));
  });

  function report(kind, a, b) {
    if (kind === "error") showError(describe(a));
    if (kind === "event") post({ type: "pv-event", name: a, args: (() => { try { return JSON.parse(JSON.stringify(b)); } catch { return []; } })() });
  }

  window.__pvStart = async (mod, exp, setup, mount, hints, context) => {
    if (probeReady) {
      post({ type: "pv-probe-ready" });
      cases = [await probeReady];
      current = cases[0].name;
    }
    if (!atRoute(current)) return;
    try {
      const Comp = exp === "default" ? mod.default : mod[exp];
      if (!Comp) {
        showError(exp === "default" ? "The file has no default export." : `The file has no export named ${exp}.`, true);
        return;
      }
      let el = root();
      if (setup.container) {
        const wrap = document.createElement("div");
        wrap.className = setup.container;
        el.appendChild(wrap);
        el = wrap;
      }
      const host = document.createElement("div");
      host.id = "pv-app";
      el.appendChild(host);
      if (!isProbe && !stored && setup.props && Object.keys(setup.props).length) {
        cases = cases.map((c) => c.name === "default" ? { ...c, props: { ...clone(setup.props), ...c.props } } : c);
      }
      const initialSetup = { ...setup, props: clone(caseOf(current).props) };
      watchPortals();
      mounted = await mount(host, Comp, initialSetup, report, hints, context || []);
      setAppTheme = setup.setTheme;
      updateTheme();
      setAppTheme?.(theme);
      watchEmpty();
      applyCase(current);
      post({ type: "pv-mounted", schema: mounted.schema || null, context: (context || []).map((c) => ({ name: c.name, from: c.from, partial: c.partial })) });
    } catch (e) {
      showError(describe(e));
    } finally {
      readyResolve();
    }
  };

  const media = /^(IMG|SVG|svg|CANVAS|VIDEO|IFRAME|INPUT|SELECT|TEXTAREA|BUTTON|PROGRESS|METER)$/;
  const visible = (el) => {
    if (/^(SCRIPT|STYLE|TEMPLATE|NOSCRIPT)$/.test(el.tagName)) return false;
    const r = el.getBoundingClientRect();
    if (r.width < 1 || r.height < 1) return false;
    if (media.test(el.tagName)) return true;
    for (const n of el.childNodes) if (n.nodeType === 3 && n.textContent.trim()) return true;
    return false;
  };
  function rendered() {
    for (const el of document.body.querySelectorAll("*")) {
      if (el.closest("#pv-empty, #pv-error, #pv-error-hint")) continue;
      if (visible(el)) return true;
    }
    return false;
  }
  function checkEmpty() {
    const el = root();
    const hasVisibleContent = rendered();
    const missingContent = !!document.getElementById("pv-app") && !hasVisibleContent;
    if (lastContent?.caseName !== current || lastContent.missingContent !== missingContent) {
      lastContent = { caseName: current, missingContent };
      post({ type: "pv-content", ...lastContent });
    }
    if (!el || document.getElementById("pv-error")) return;
    let note = document.getElementById("pv-empty");
    if (hasVisibleContent) return note && note.remove();
    if (note) return;
    note = document.createElement("p");
    note.id = "pv-empty";
    note.setAttribute("style", "font:13px/1.5 system-ui,sans-serif;color:#6b7280;margin:0;padding:12px;border:1px dashed #d1d5db;border-radius:6px");
    note.textContent = `Nothing visible at ${innerWidth} px with these props. Some components only show on wider screens (try 1280), or need other props.`;
    el.prepend(note);
  }
  let lastContent;
  let emptyTimer = 0;
  function watchEmpty() {
    const later = () => {
      clearTimeout(emptyTimer);
      emptyTimer = setTimeout(checkEmpty, 150);
    };
    new MutationObserver((list) => {
      if (list.every((m) => m.target.id === "pv-empty" || m.type === "childList" && [...m.addedNodes, ...m.removedNodes].every((n) => n.id === "pv-empty"))) return;
      later();
    }).observe(document.body, { childList: true, subtree: true, characterData: true, attributes: true });
    window.addEventListener("resize", later);
    later();
  }

  function applyCase(name) {
    const c = caseOf(name);
    if (!atRoute(c.name)) return Promise.resolve();
    current = c.name;
    const app = document.getElementById("pv-app");
    if (app) app.style.cssText = c.fill ? "display:grid;min-height:calc(100vh - 32px)" : "";
    if (mounted && mounted.setProps) mounted.setProps(clone(c.props));
    if (lastContent?.caseName !== current) requestAnimationFrame(checkEmpty);
    return mounted ? runSteps(c) : Promise.resolve();
  }

  // Steps are clicks a case makes after the component starts, once per page
  // load: a case switch loads the page again, so they start from scratch.
  let stepsRun = null;
  let recording = false;
  const nextFrame = () => new Promise((r) => requestAnimationFrame(() => r()));
  const accName = (el) => (el.getAttribute("aria-label") || el.textContent || el.getAttribute("title") || el.getAttribute("value") || "").replace(/\s+/g, " ").trim().slice(0, 80);
  const pressable = (el) => el.closest("button, a[href], input, select, textarea, summary, label, [role=button], [role=tab], [role=menuitem], [role=menuitemcheckbox], [role=menuitemradio], [role=option], [role=checkbox], [role=radio], [role=switch], [role=link], [role=treeitem], [tabindex]") || el;
  const matches = (t) => inAreas(t.tag || "*").filter((el) => accName(el) === t.name && (!t.src || el.getAttribute("data-pv-src") === t.src));
  function targetOf(el) {
    const t = { tag: el.tagName.toLowerCase(), name: accName(el), src: el.getAttribute("data-pv-src") || "" };
    return { ...t, nth: Math.max(0, matches(t).indexOf(el)) };
  }
  async function findTarget(t) {
    for (let i = 0; i < 30; i++) {
      let list = matches(t);
      if (!list.length && t.src) list = matches({ ...t, src: "" });
      const el = list[t.nth] || list[0];
      if (el) return el;
      await new Promise((r) => setTimeout(r, 100));
    }
    return null;
  }
  function press(el) {
    const r = el.getBoundingClientRect();
    const o = { bubbles: true, cancelable: true, composed: true, button: 0, clientX: r.left + r.width / 2, clientY: r.top + r.height / 2, pointerId: 1, pointerType: "mouse", isPrimary: true };
    el.dispatchEvent(new PointerEvent("pointerdown", { ...o, buttons: 1 }));
    el.dispatchEvent(new MouseEvent("mousedown", { ...o, buttons: 1 }));
    if (el.focus) el.focus();
    el.dispatchEvent(new PointerEvent("pointerup", o));
    el.dispatchEvent(new MouseEvent("mouseup", o));
    el.click();
  }
  function runSteps(c) {
    if (stepsRun) return stepsRun;
    const steps = c.steps || [];
    stepsRun = (async () => {
      for (let i = 0; i < steps.length; i++) {
        const s = steps[i];
        const el = await findTarget(s.target || {});
        if (!el) throw new Error(`Step ${i + 1} (click ${s.label || "an element"}) found nothing to click.`);
        press(el);
        await nextFrame();
        await nextFrame();
        await new Promise((r) => setTimeout(r, 120));
      }
    })();
    stepsRun.catch((e) => post({ type: "pv-step-error", message: String((e && e.message) || e) }));
    return stepsRun;
  }
  document.addEventListener("click", (e) => {
    if (!recording || !e.isTrusted || !e.target || !e.target.closest) return;
    const el = pressable(e.target);
    if (!areas().some((a) => a === el || a.contains(el))) return;
    const t = targetOf(el);
    post({ type: "pv-step", step: { action: "click", label: t.name ? "“" + t.name + "”" : "<" + t.tag + ">", target: t } });
  }, true);

  const shown = (el) => (el.checkVisibility ? el.checkVisibility() : el.getClientRects().length > 0);
  const scope = () => {
    const top = root();
    return top && (top.querySelector("[data-pv-component]") || top);
  };
  // areas are where the component's DOM lives: its marker, and what it
  // portals straight into the body, such as dialogs and popovers.
  const areas = () => {
    const s = scope();
    return s ? [s, ...document.querySelectorAll("[data-pv-portal]")] : [];
  };
  const inAreas = (sel) => areas().flatMap((a, i) => [...(i > 0 && a.matches(sel) ? [a] : []), ...a.querySelectorAll(sel)]);
  function watchPortals() {
    const before = new Set(document.body.children);
    const mark = (el) => {
      if (before.has(el) || el.id === "pv-root" || /^(SCRIPT|STYLE|LINK|TEMPLATE)$/.test(el.tagName) || el.hasAttribute("data-radix-focus-guard")) return;
      el.setAttribute("data-pv-portal", "");
    };
    new MutationObserver((list) => list.forEach((m) => m.addedNodes.forEach((n) => n.nodeType === 1 && mark(n)))).observe(document.body, { childList: true });
  }
  function parts() {
    if (!scope()) return [];
    const all = inAreas("[data-pv-src]").filter(shown);
    return all;
  }

  let outlineStyle = null;
  let pickTargets = [];
  function pickable(targets) {
    pickTargets = targets || [];
    document.querySelectorAll("[data-pv-pick]").forEach((el) => el.removeAttribute("data-pv-pick"));
    pickTargets.forEach((t, i) => {
      let el = null;
      try { el = document.querySelector(t); } catch {}
      if (el && !el.hasAttribute("data-pv-pick")) el.setAttribute("data-pv-pick", String(i));
    });
  }
  document.addEventListener("click", (e) => {
    if (!pickTargets.length || !e.isTrusted) return;
    const el = e.target && e.target.closest ? e.target.closest("[data-pv-pick]") : null;
    if (!el) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    post({ type: "pv-picked", index: Number(el.getAttribute("data-pv-pick")) });
  }, true);

  function outline(part, targets, picked, scroll = true) {
    if (!outlineStyle) {
      outlineStyle = document.createElement("style");
      outlineStyle.textContent =
        '[data-pv-hl~="part"]{outline:2px dashed #2563eb!important;outline-offset:2px}' +
        '[data-pv-hl~="problem"]{outline:2px solid #dc2626!important;outline-offset:3px}' +
        '[data-pv-pick]{cursor:pointer}[data-pv-pick]:hover{outline:2px dotted #7c3aed!important;outline-offset:1px}' +
        '[data-pv-hl~="picked"]{outline:3px solid #7c3aed!important;outline-offset:1px}';
      document.head.appendChild(outlineStyle);
    }
    document.querySelectorAll("[data-pv-hl]").forEach((el) => el.removeAttribute("data-pv-hl"));
    const ps = parts();
    ps.forEach((el, i) => el.setAttribute("data-pv-part", String(i)));
    document.querySelectorAll("[data-pv-own]").forEach((el) => el.removeAttribute("data-pv-own"));
    let n = 0;
    inAreas("*").forEach((el) => {
      if (!el.id) el.setAttribute("data-pv-own", String(n++));
    });
    const mark = (el, kind) => el && el.setAttribute("data-pv-hl", ((el.getAttribute("data-pv-hl") || "") + " " + kind).trim());
    let first = null;
    for (const p of part == null ? [] : Array.isArray(part) ? part : [part]) {
      const el = ps[p];
      if (!el) continue;
      mark(el, "part");
      first = first || el;
    }
    for (const sel of targets || []) {
      let el = null;
      try { el = document.querySelector(sel); } catch {}
      mark(el, "problem");
      first = first || el;
    }
    if (picked) {
      let el = null;
      try { el = document.querySelector(picked); } catch {}
      mark(el, "picked");
      first = el || first;
    }
    if (scroll && first && first.scrollIntoView) first.scrollIntoView({ block: "nearest", inline: "nearest" });
  }

  let lastOutline = null;
  let outlineFollowed = false;
  let outlineQueued = false;
  function showOutline(scroll) {
    const m = lastOutline;
    if (!m) return;
    outline(m.part, m.targets, m.picked, scroll);
    if (m.pickable) pickable(m.pickable);
  }
  // followOutline outlines again when the component's DOM changes, so an
  // outline asked for before the component rendered still finds its elements.
  function followOutline() {
    const r = document.body;
    if (outlineFollowed || !r) return;
    outlineFollowed = true;
    new MutationObserver((list) => {
      if (list.every((m) => m.type === "attributes" && m.attributeName.startsWith("data-pv-"))) return;
      if (outlineQueued) return;
      outlineQueued = true;
      requestAnimationFrame(() => {
        outlineQueued = false;
        showOutline(false);
      });
    }).observe(r, { childList: true, subtree: true, characterData: true, attributes: true });
  }

  async function exec(scripts) {
    await ready;
    await new Promise((r) => requestAnimationFrame(() => r()));
    for (const s of scripts || []) {
      const el = document.createElement("script");
      el.textContent = s;
      document.body.appendChild(el);
    }
  }

  window.addEventListener("message", (e) => {
    if (e.source !== parent) return;
    const m = e.data || {};
    if (isProbe) {
      if (m.type === "pv-probe-start") resolveProbe({ name: "default", props: m.props, fill: m.fill });
      return;
    }
    if (m.type === "pv-outline") {
      ready.then(() => {
        lastOutline = m;
        showOutline(true);
        followOutline();
      });
    }
    if (m.type === "pv-case") ready.then(() => applyCase(m.name));
    if (m.type === "pv-cases" && Array.isArray(m.cases) && m.cases.length) {
      cases = m.cases;
      save();
      ready.then(() => {
        const name = m.current || current;
        if (!m.remount) return applyCase(name);
        if (atRoute(caseOf(name).name)) location.reload();
      });
    }
    if (m.type === "pv-props") ready.then(() => mounted && mounted.setProps && mounted.setProps(clone(m.props)));
    if (m.type === "pv-theme") setTheme(override(m.theme));
    if (m.type === "pv-exec") exec(m.scripts);
    if (m.type === "pv-record") ready.then(() => {
      recording = !!m.on;
      if (recording && !stepsRun) stepsRun = Promise.resolve();
    });
  });

  let sizeQueued = false;
  function reportSize() {
    if (sizeQueued) return;
    sizeQueued = true;
    requestAnimationFrame(() => {
      sizeQueued = false;
      const r = root();
      if (!r) return;
      let left = Infinity, right = -Infinity, bottom = 0;
      for (const el of r.querySelectorAll("#pv-app *, #pv-error, #pv-error-hint, #pv-empty")) {
        const b = el.getBoundingClientRect();
        if (!b.width && !b.height) continue;
        left = Math.min(left, b.left + scrollX);
        right = Math.max(right, b.right + scrollX);
        bottom = Math.max(bottom, b.bottom + scrollY);
      }
      if (left === Infinity) return;
      post({ type: "pv-size", left, width: right - left, bottom });
    });
  }
  document.addEventListener("DOMContentLoaded", () => {
    if (typeof ResizeObserver === "function") new ResizeObserver(reportSize).observe(document.documentElement);
    new MutationObserver(reportSize).observe(root(), { subtree: true, childList: true, attributes: true });
  });
  addEventListener("load", reportSize);

  const empty = () => !!mounted && !document.getElementById("pv-error") && !rendered();
  window.__pv = { applyCase, parts, outline, ready, empty, get state() { return {}; } };
})();
