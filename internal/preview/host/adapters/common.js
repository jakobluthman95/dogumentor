const typeName = { string: "String", node: "String", enum: "String", number: "Number", boolean: "Boolean", function: "Function", array: "Array", object: "Object", record: "Object" };

// withTypes adds what the TypeScript source says about each prop: its shape
// for the form and a sample value for required props. With functionsAsEvents
// (React), function props are logged as events instead of shown as props.
export function withTypes(schema, hints, functionsAsEvents) {
  if (!hints || !hints.length) return schema;
  const byName = new Map(schema.props.map((p) => [p.name, p]));
  const props = [];
  const events = new Set(schema.events);
  for (const h of hints) {
    const own = byName.get(h.name);
    byName.delete(h.name);
    if (h.shape.kind === "function" && functionsAsEvents) {
      events.add(h.name);
      continue;
    }
    const types = own && own.types.length && !own.types.includes("any") ? own.types : [typeName[h.shape.kind] || "any"];
    const p = { ...own, name: h.name, types, required: h.required && (own ? own.default === undefined : true), type: h.shape.text, shape: h.shape };
    if (h.shape.kind === "enum") p.options = h.shape.options;
    if (h.sample !== undefined && p.default === undefined) p.sample = h.sample;
    props.push(p);
  }
  return { props: [...props, ...byName.values()], events: [...events] };
}

// samples are the values a preview starts with for required props that have
// no default, so the component renders before anything is filled in.
export function samples(schema, fallback) {
  const out = {};
  for (const p of schema.props) {
    if (!p.required || p.default !== undefined) continue;
    const v = p.sample !== undefined ? p.sample : fallback ? fallback(p) : undefined;
    if (v !== undefined) out[p.name] = v;
  }
  return out;
}
