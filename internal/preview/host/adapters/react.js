import { Component, createElement } from "react";
import { createRoot } from "react-dom/client";
import { samples, withTypes } from "virtual:dgm-adapter-common";

const unwrap = (c) => {
  for (let i = 0; i < 4 && c && typeof c === "object"; i++) c = c.type || c.render || null;
  return typeof c === "function" ? c : null;
};

function firstParam(src) {
  let i = src.indexOf("(");
  if (i < 0) return null;
  i++;
  while (/\s/.test(src[i])) i++;
  if (src[i] !== "{") return null;
  const parts = [];
  let depth = 0;
  let quote = "";
  let start = i + 1;
  for (let j = i; j < src.length; j++) {
    const ch = src[j];
    if (quote) {
      if (ch === "\\") j++;
      else if (ch === quote) quote = "";
      continue;
    }
    if (ch === '"' || ch === "'" || ch === "`") quote = ch;
    else if ("{[(".includes(ch)) depth++;
    else if ("}])".includes(ch)) {
      depth--;
      if (depth === 0) {
        parts.push(src.slice(start, j));
        return parts;
      }
    } else if (ch === "," && depth === 1) {
      parts.push(src.slice(start, j));
      start = j + 1;
    }
  }
  return null;
}

const literal = (text) => {
  const t = text.trim();
  if (t === "true" || t === "false") return t === "true";
  if (/^-?\d+(\.\d+)?$/.test(t)) return Number(t);
  if (/^(["'`])[^"'`\\$]*\1$/.test(t)) return t.slice(1, -1);
  if (t === "[]") return [];
  if (t === "{}") return {};
  return undefined;
};

const typeOf = (v) =>
  typeof v === "boolean" ? "Boolean" : typeof v === "number" ? "Number" : typeof v === "string" ? "String" : Array.isArray(v) ? "Array" : v && typeof v === "object" ? "Object" : "any";

// describe reads the props a function component destructures, with the
// defaults it gives them. Props named on… are reported as events.
export function describe(Comp) {
  const fn = unwrap(Comp);
  const parts = fn ? firstParam(Function.prototype.toString.call(fn)) : null;
  const props = [];
  const events = [];
  for (const raw of parts || []) {
    const part = raw.trim();
    if (!part || part.startsWith("...")) continue;
    const name = part.match(/^["']?([\w$]+)/)?.[1];
    if (!name) continue;
    const eq = part.match(/^[^=:]*(?::\s*[\w$]+\s*)?=\s*([\s\S]+)$/);
    if (/^on[A-Z]/.test(name)) {
      events.push(name);
      continue;
    }
    const def = eq ? literal(eq[1]) : undefined;
    const out = { name, types: [def === undefined ? "any" : typeOf(def)], required: false };
    if (def !== undefined) out.default = def;
    props.push(out);
  }
  return { props, events };
}

class Boundary extends Component {
  constructor(p) {
    super(p);
    this.state = { failed: false };
  }
  static getDerivedStateFromError() {
    return { failed: true };
  }
  componentDidCatch(e) {
    this.props.onFail();
    this.props.report("error", e);
  }
  render() {
    return this.state.failed ? null : this.props.children;
  }
}

export async function mount(el, Comp, setup, report, hints, context = []) {
  const schema = withTypes(describe(Comp), hints, true);
  const base = samples(schema);
  const listeners = {};
  for (const e of schema.events) listeners[e] = (...args) => report("event", e, args);
  let props = { ...base, ...setup.props };
  let round = 0;
  let failed = false;
  const onFail = () => (failed = true);
  const root = createRoot(el);
  const render = () => {
    let node = createElement("div", { "data-pv-component": "", style: { display: "contents" } }, createElement(Comp, { ...listeners, ...props }));
    for (const c of [...context].reverse()) node = createElement(c.component, c.props, node);
    if (typeof setup.wrap === "function") node = setup.wrap(node);
    if (failed) {
      failed = false;
      round++;
    }
    root.render(createElement(Boundary, { key: round, report, onFail }, node));
  };
  render();
  return {
    schema,
    setProps(next) {
      props = { ...base, ...next };
      render();
    },
    unmount: () => root.unmount(),
  };
}
