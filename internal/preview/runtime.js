(() => {
  const cases = JSON.parse(document.getElementById("pv-cases").textContent || "[]");
  let state = {};
  const mem = (seed) => {
    let m = new Map(Object.entries(seed || {}));
    return {
      getItem: (k) => (m.has(String(k)) ? m.get(String(k)) : null),
      setItem: (k, v) => { m.set(String(k), String(v)); render(); },
      removeItem: (k) => { m.delete(String(k)); render(); },
      clear: () => { m.clear(); render(); },
      key: (i) => [...m.keys()][i] ?? null,
      get length() { return m.size; },
      reset: (s) => { m = new Map(Object.entries(s || {})); },
    };
  };
  const local = mem(), session = mem();
  for (const [name, store] of [["localStorage", local], ["sessionStorage", session]]) {
    try { Object.defineProperty(window, name, { value: store, configurable: true }); } catch {}
  }
  window.fetch = () => Promise.resolve(new Response("{}", { status: 200, headers: { "content-type": "application/json" } }));
  window.XMLHttpRequest = function () { return { open() {}, send() {}, setRequestHeader() {}, abort() {}, addEventListener() {} }; };
  window.open = () => null;
  try { history.pushState = history.replaceState = () => {}; } catch {}
  document.addEventListener("click", (e) => {
    const a = e.target.closest && e.target.closest("a[href]");
    if (a) e.preventDefault();
  }, true);
  document.addEventListener("submit", (e) => e.preventDefault(), true);

  // A tiny expression language: literals, names, a.b, !, + - * /, comparisons,
  // && || ?:, assignments (x = …, x += …), and ; between statements.
  function tokenize(src) {
    const re = /\s*(?:(\d+(?:\.\d+)?)|("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')|([A-Za-z_$][\w$]*)|(===|!==|==|!=|<=|>=|&&|\|\||\+=|-=|[-+*/%<>!?:.=;(),\[\]]))/y;
    const out = [];
    let m;
    re.lastIndex = 0;
    while (re.lastIndex < src.length) {
      const at = re.lastIndex;
      if (!(m = re.exec(src))) {
        if (/^\s*$/.test(src.slice(at))) break;
        throw new Error("can't read " + src.slice(at));
      }
      if (m[1]) out.push({ t: "num", v: Number(m[1]) });
      else if (m[2]) out.push({ t: "str", v: m[2].slice(1, -1).replace(/\\(.)/g, "$1") });
      else if (m[3]) out.push({ t: "name", v: m[3] });
      else if (m[4]) out.push({ t: "op", v: m[4] });
    }
    return out;
  }
  function run(src, scope, assign) {
    const tk = tokenize(src);
    let i = 0;
    const peek = (v) => tk[i] && tk[i].t === "op" && tk[i].v === v;
    const eat = (v) => { if (peek(v)) { i++; return true; } return false; };
    const lookup = (name) => {
      if (name in scope) return scope[name];
      if (name === "true") return true;
      if (name === "false") return false;
      if (name === "null") return null;
      if (name === "undefined") return undefined;
      return state[name];
    };
    function primary() {
      const tok = tk[i++];
      if (!tok) throw new Error("unexpected end");
      if (tok.t === "num" || tok.t === "str") return { get: () => tok.v };
      if (tok.t === "op" && tok.v === "(") { const e = ternary(); eat(")"); return e; }
      if (tok.t === "op" && tok.v === "!") { const e = unary(); return { get: () => !e.get() }; }
      if (tok.t === "op" && tok.v === "-") { const e = unary(); return { get: () => -e.get() }; }
      if (tok.t === "name") {
        let path = [tok.v];
        while (peek(".") || peek("[")) {
          if (eat(".")) path.push(tk[i++].v);
          else { eat("["); const k = ternary(); eat("]"); path.push(k); }
        }
        const key = (p) => (typeof p === "object" ? p.get() : p);
        return {
          get: () => path.slice(1).reduce((o, p) => (o == null ? undefined : o[key(p)]), lookup(path[0])),
          set: (v) => {
            if (path.length === 1) { (path[0] in scope ? scope : state)[path[0]] = v; return; }
            let o = lookup(path[0]);
            for (const p of path.slice(1, -1)) o = o == null ? o : o[key(p)];
            if (o != null) o[key(path[path.length - 1])] = v;
          },
        };
      }
      throw new Error("unexpected " + tok.v);
    }
    const unary = primary;
    function binary(next, ops) {
      return () => {
        let l = next();
        while (tk[i] && tk[i].t === "op" && ops.includes(tk[i].v)) {
          const op = tk[i++].v, r = next(), a = l;
          l = { get: () => {
            const x = a.get(), y = r.get();
            switch (op) {
              case "*": return x * y; case "/": return x / y; case "%": return x % y;
              case "+": return x + y; case "-": return x - y;
              case "<": return x < y; case ">": return x > y; case "<=": return x <= y; case ">=": return x >= y;
              case "===": case "==": return x === y; case "!==": case "!=": return x !== y;
            }
          } };
        }
        return l;
      };
    }
    const mul = binary(unary, ["*", "/", "%"]);
    const add = binary(mul, ["+", "-"]);
    const cmp = binary(add, ["<", ">", "<=", ">="]);
    const eq = binary(cmp, ["===", "!==", "==", "!="]);
    function and() { let l = eq(); while (eat("&&")) { const a = l, r = eq(); l = { get: () => a.get() && r.get() }; } return l; }
    function or() { let l = and(); while (eat("||")) { const a = l, r = and(); l = { get: () => a.get() || r.get() }; } return l; }
    function ternary() {
      const c = or();
      if (!eat("?")) return c;
      const a = ternary(); eat(":"); const b = ternary();
      return { get: () => (c.get() ? a.get() : b.get()) };
    }
    function statement() {
      const target = ternary();
      if (assign && (peek("=") || peek("+=") || peek("-="))) {
        const op = tk[i++].v, value = ternary();
        return () => {
          const v = value.get();
          target.set(op === "=" ? v : op === "+=" ? target.get() + v : target.get() - v);
        };
      }
      return () => target.get();
    }
    let last;
    while (i < tk.length) {
      const s = statement();
      last = s();
      if (!eat(";")) break;
    }
    return last;
  }
  const evaluate = (expr, scope) => { try { return run(expr, scope || {}, false); } catch { return undefined; } };

  const root = document.getElementById("pv-root");
  const loops = [];
  root.querySelectorAll("[pv-for]").forEach((el) => {
    const [, item, index, list] = el.getAttribute("pv-for").match(/^\s*\(?\s*(\w+)\s*(?:,\s*(\w+))?\s*\)?\s+(?:in|of)\s+(.+)$/) || [];
    const anchor = document.createComment("pv-for");
    el.replaceWith(anchor);
    el.removeAttribute("pv-for");
    loops.push({ el, anchor, item, index, list, clones: [] });
  });

  function bind(el, scope) {
    const all = [el, ...el.querySelectorAll("*")];
    for (const node of all) {
      if (node.__pvBound) continue;
      node.__pvBound = true;
      node.__pvScope = scope;
      for (const attr of [...node.attributes]) {
        if (attr.name.startsWith("pv-on:")) {
          const [ev, ...mods] = attr.name.slice(6).split(".");
          const code = attr.value;
          node.addEventListener(ev, (e) => {
            if (mods.includes("prevent")) e.preventDefault();
            if (mods.includes("stop")) e.stopPropagation();
            try { run(code, Object.assign({ $event: e }, node.__pvScope), true); } catch {}
            render();
          });
        } else if (attr.name === "pv-model") {
          const name = attr.value;
          const ev = node.type === "checkbox" || node.type === "radio" || node.tagName === "SELECT" ? "change" : "input";
          node.addEventListener(ev, () => {
            const v = node.type === "checkbox" ? node.checked : node.value;
            try { run(name + " = $v", Object.assign({ $v: v }, node.__pvScope), true); } catch {}
            render();
          });
        }
      }
    }
  }

  function update(scopeRoot, scope) {
    for (const node of [scopeRoot, ...scopeRoot.querySelectorAll("[pv-show],[pv-class],[pv-text],[pv-model]")]) {
      if (!node.getAttribute) continue;
      const sc = node.__pvScope || scope;
      if (node.hasAttribute("pv-show")) node.style.display = evaluate(node.getAttribute("pv-show"), sc) ? "" : "none";
      if (node.hasAttribute("pv-text")) node.textContent = String(evaluate(node.getAttribute("pv-text"), sc) ?? "");
      if (node.hasAttribute("pv-class")) {
        const next = String(evaluate(node.getAttribute("pv-class"), sc) || "").split(/\s+/).filter(Boolean);
        (node.__pvClasses || []).forEach((c) => node.classList.remove(c));
        next.forEach((c) => node.classList.add(c));
        node.__pvClasses = next;
      }
      if (node.hasAttribute("pv-model") && document.activeElement !== node) {
        const v = evaluate(node.getAttribute("pv-model"), sc);
        if (node.type === "checkbox") node.checked = !!v;
        else if (v !== undefined) node.value = v;
      }
    }
  }

  // pv-if takes elements out of the page, like v-if and {cond && …}, so
  // sibling spacing (space-x-*, gap, :first-child) works as in the app.
  const conds = [];
  function watchIf(scopeRoot, scope, list) {
    const els = [...(scopeRoot.matches && scopeRoot.matches("[pv-if]") ? [scopeRoot] : []), ...scopeRoot.querySelectorAll("[pv-if]")];
    for (const el of els) {
      const anchor = document.createComment("pv-if");
      el.before(anchor);
      list.push({ el, anchor, scope });
    }
  }
  function applyIf(list) {
    for (const c of list) {
      const show = !!evaluate(c.el.getAttribute("pv-if"), c.el.__pvScope || c.scope);
      if (show && !c.el.isConnected) c.anchor.after(c.el);
      if (!show && c.el.isConnected) c.el.remove();
    }
  }

  function render() {
    for (const loop of loops) {
      loop.clones.forEach((c) => c.remove());
      const items = evaluate(loop.list, {}) || [];
      loop.clones = (Array.isArray(items) ? items : typeof items === "number" ? [...Array(items).keys()] : Object.values(items)).map((v, n) => {
        const c = loop.el.cloneNode(true);
        const scope = { [loop.item]: v };
        if (loop.index) scope[loop.index] = n;
        loop.anchor.parentNode.insertBefore(c, loop.anchor);
        bind(c, scope);
        const local = [];
        watchIf(c, scope, local);
        applyIf(local);
        update(c, scope);
        return c;
      });
    }
    applyIf(conds);
    update(root, {});
  }

  function applyCase(name) {
    const c = cases.find((x) => x.name === name) || cases[0] || {};
    state = JSON.parse(JSON.stringify(c.state || {}));
    local.reset(c.storage);
    session.reset();
    render();
  }

  // parts lists the pieces a check goes through, in page order: every
  // element the agent tied to a source line, or only the outermost ones
  // when there are very many.
  const shown = (el) => (el.checkVisibility ? el.checkVisibility() : el.getClientRects().length > 0);
  function parts() {
    const all = [...root.querySelectorAll("[pv-line],[pv-lib]")].filter(shown);
    return all.length > 60 ? all.filter((el) => !el.parentElement.closest("[pv-line],[pv-lib]")) : all;
  }

  let outlineStyle = null;
  // pickable lets the viewer's user click elements; a click reports which
  // one instead of doing what the element normally does.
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
    if (!pickTargets.length) return;
    const el = e.target && e.target.closest ? e.target.closest("[data-pv-pick]") : null;
    if (!el) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    parent.postMessage({ type: "pv-picked", index: Number(el.getAttribute("data-pv-pick")) }, "*");
  }, true);

  function outline(part, targets, picked) {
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
    parts().forEach((el, i) => el.setAttribute("data-pv-part", String(i)));
    let n = 0;
    root.querySelectorAll("*").forEach((el) => {
      if (!el.id) el.setAttribute("data-pv-own", String(n++));
    });
    const mark = (el, kind) => el && el.setAttribute("data-pv-hl", ((el.getAttribute("data-pv-hl") || "") + " " + kind).trim());
    let first = null;
    if (part != null && part >= 0) {
      first = parts()[part] || null;
      mark(first, "part");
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
    if (first && first.scrollIntoView) first.scrollIntoView({ block: "nearest", inline: "nearest" });
  }

  const html = document.documentElement;
  const defaultDark = html.classList.contains("dark");
  const defaultLight = html.classList.contains("light");
  const defaultScheme = html.style.colorScheme;
  window.addEventListener("message", (e) => {
    const m = e.data || {};
    if (m.type === "pv-outline") {
      outline(m.part, m.targets, m.picked);
      if (m.pickable) pickable(m.pickable);
    }
    if (m.type === "pv-case") applyCase(m.name);
    if (m.type === "pv-theme" && e.source === parent) {
      const theme = m.theme === "light" || m.theme === "dark" ? m.theme : null;
      html.classList.toggle("dark", theme ? theme === "dark" : defaultDark);
      html.classList.toggle("light", theme ? theme === "light" : defaultLight);
      html.style.colorScheme = theme ?? defaultScheme;
    }
  });

  let sizeQueued = false;
  function reportSize() {
    if (sizeQueued) return;
    sizeQueued = true;
    requestAnimationFrame(() => {
      sizeQueued = false;
      let left = Infinity, right = -Infinity, bottom = 0;
      for (const el of root.querySelectorAll("[pv-line],[pv-lib]")) {
        const r = el.getBoundingClientRect();
        if (!r.width && !r.height) continue;
        left = Math.min(left, r.left + scrollX);
        right = Math.max(right, r.right + scrollX);
        bottom = Math.max(bottom, r.bottom + scrollY);
      }
      if (left === Infinity) return;
      parent.postMessage({ type: "pv-size", left, width: right - left, bottom }, "*");
    });
  }

  bind(root, {});
  watchIf(root, {}, conds);
  applyCase((cases[0] || {}).name);
  if (typeof ResizeObserver === "function") new ResizeObserver(reportSize).observe(document.documentElement);
  new MutationObserver(reportSize).observe(root, { subtree: true, childList: true, attributes: true });
  addEventListener("load", reportSize);
  reportSize();
  window.__pv = { evaluate, run, render, applyCase, parts, outline, get state() { return state; } };
})();
