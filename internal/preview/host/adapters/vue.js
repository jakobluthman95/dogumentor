import { createApp, defineComponent, h, reactive } from "vue";
import { samples, withTypes } from "virtual:dgm-adapter-common";

export { withTypes };

const typeNames = (t) => {
  const list = Array.isArray(t) ? t : t ? [t] : [];
  return list.map((c) => (typeof c === "function" && c.name ? c.name : "any"));
};

export function describe(Comp) {
  const raw = Comp.props || {};
  const entries = Array.isArray(raw) ? raw.map((n) => [n, {}]) : Object.entries(raw);
  const props = [];
  for (const [name, def] of entries) {
    if (name.endsWith("Modifiers")) continue;
    const d = typeof def === "function" || Array.isArray(def) ? { type: def } : def || {};
    const types = typeNames(d.type);
    const out = { name, types, required: !!d.required };
    if (d.default !== undefined && (typeof d.default !== "function" || types.includes("Function"))) {
      try {
        out.default = JSON.parse(JSON.stringify(d.default));
      } catch {}
    }
    props.push(out);
  }
  const emits = Comp.emits ? (Array.isArray(Comp.emits) ? Comp.emits : Object.keys(Comp.emits)) : [];
  return { props, events: emits };
}

const sample = (p) => {
  const t = p.types[0];
  if (t === "Boolean") return false;
  if (t === "Number") return 1;
  if (t === "Array") return [];
  if (t === "Object") return {};
  if (t === "Function") return undefined;
  return "Sample text";
};

// propsState holds the props a preview passes: samples for required props,
// v-model updates written back, and events reported to the dialog.
export function propsState(schema, report, initial) {
  const base = samples(schema, sample);
  const props = reactive({ ...base, ...initial });
  const listeners = {};
  for (const p of schema.props) listeners["onUpdate:" + p.name] = (v) => (props[p.name] = v);
  for (const e of schema.events) {
    if (e.startsWith("update:")) continue;
    listeners["on" + e[0].toUpperCase() + e.slice(1)] = (...args) => report("event", e, args);
  }
  const setProps = (next) => {
    const merged = { ...base, ...next };
    for (const k of Object.keys(props)) if (!(k in merged)) delete props[k];
    Object.assign(props, merged);
  };
  return { props, listeners, setProps };
}

export async function mount(el, Comp, setup, report, hints) {
  const schema = withTypes(describe(Comp), hints, false);
  const { props, listeners, setProps } = propsState(schema, report, setup.props);
  const Root = defineComponent({ name: "DogumentorPreview", setup: () => () => h(Comp, { ...listeners, ...props }) });
  const app = createApp(Root);
  app.config.errorHandler = (e) => report("error", e);
  app.config.warnHandler = () => {};
  await setup.vue(app);
  app.mount(el);
  return { schema, setProps, unmount: () => app.unmount() };
}
