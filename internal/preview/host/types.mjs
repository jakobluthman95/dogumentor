// Prop types from a component's TypeScript source, as shapes the props form
// can edit. It parses with the parser Vite ships (TS-ESTree) and follows type
// imports through the project's own resolver; it doesn't type-check, so what
// it can't follow comes out as { kind: "unknown" } and is edited as JSON.

const MAX_DEPTH = 24;

export function createTypeReader(parseAst, load) {
  const modules = new Map();

  async function moduleOf(file, src) {
    if (modules.has(file)) return modules.get(file);
    const p = (async () => {
      if (src === undefined) {
        const got = await load(null, file);
        if (!got) return null;
        src = got.src;
      }
      return index(file, src);
    })();
    modules.set(file, p);
    return p;
  }

  function index(file, src, offset = 0) {
    const lang = /\.tsx$/.test(file) ? "tsx" : /\.jsx$/.test(file) ? "jsx" : /\.(m?js)$/.test(file) ? "js" : "ts";
    let ast;
    try {
      ast = parseAst(src, { lang });
    } catch {
      return null;
    }
    const m = { file, src, ast, types: new Map(), values: new Map(), imports: new Map(), reexports: [], defaultNode: null };
    const declare = (d, exported) => {
      if (!d) return;
      switch (d.type) {
        case "TSInterfaceDeclaration":
        case "TSTypeAliasDeclaration":
        case "TSEnumDeclaration":
          m.types.set(d.id.name, d);
          break;
        case "FunctionDeclaration":
        case "ClassDeclaration":
          if (d.id) m.values.set(d.id.name, d);
          break;
        case "VariableDeclaration":
          for (const v of d.declarations) if (v.id.type === "Identifier") m.values.set(v.id.name, v);
          break;
      }
    };
    for (const st of ast.body) {
      if (st.type === "ImportDeclaration") {
        for (const s of st.specifiers) {
          const imported = s.type === "ImportDefaultSpecifier" ? "default" : s.type === "ImportNamespaceSpecifier" ? "*" : s.imported.name ?? s.imported.value;
          m.imports.set(s.local.name, { spec: st.source.value, imported });
        }
      } else if (st.type === "ExportNamedDeclaration") {
        declare(st.declaration, true);
        if (st.source) {
          for (const s of st.specifiers) m.reexports.push({ spec: st.source.value, local: s.local.name ?? s.local.value, exported: s.exported.name ?? s.exported.value });
        } else {
          for (const s of st.specifiers) {
            const local = s.local.name ?? s.local.value;
            const exported = s.exported.name ?? s.exported.value;
            if (local !== exported) m.reexports.push({ spec: null, local, exported });
          }
        }
      } else if (st.type === "ExportAllDeclaration") {
        if (!st.exported) m.reexports.push({ spec: st.source.value, all: true });
      } else if (st.type === "ExportDefaultDeclaration") {
        declare(st.declaration, true);
        m.defaultNode = st.declaration;
      } else declare(st, false);
    }
    m.text = (n) => src.slice(n.start - offset, n.end - offset).replace(/\s+/g, " ");
    return m;
  }

  // findType looks a type name up in a module, following imports and
  // re-exports into other files.
  async function findType(m, name, seen = new Set()) {
    if (!m || seen.has(m.file + "#" + name)) return null;
    seen.add(m.file + "#" + name);
    if (m.types.has(name)) return { m, node: m.types.get(name) };
    const imp = m.imports.get(name);
    if (imp && imp.imported !== "*") {
      const other = await follow(m, imp.spec);
      return other ? findType(other, imp.imported, seen) : null;
    }
    for (const r of m.reexports) {
      if (r.all) {
        const other = await follow(m, r.spec);
        const got = other && (await findType(other, name, seen));
        if (got) return got;
      } else if (r.exported === name) {
        if (!r.spec) return findType(m, r.local, seen);
        const other = await follow(m, r.spec);
        return other ? findType(other, r.local, seen) : null;
      }
    }
    return null;
  }

  async function follow(m, spec) {
    const got = await load(spec, m.file);
    if (!got || !/\.(d\.)?[cm]?tsx?$|\.vue$/.test(got.file)) return null;
    if (got.file.endsWith(".vue")) return null;
    return moduleOf(got.file, got.src);
  }

  const unknown = (text) => ({ kind: "unknown", text });
  const keywordShape = {
    TSStringKeyword: "string",
    TSNumberKeyword: "number",
    TSBigIntKeyword: "number",
    TSBooleanKeyword: "boolean",
    TSNullKeyword: "null",
    TSUndefinedKeyword: "undefined",
    TSVoidKeyword: "undefined",
  };

  async function shapeOf(t, m, depth = 0, params = new Map()) {
    if (!t) return unknown("");
    const text = m.text(t);
    if (depth > MAX_DEPTH) return unknown(text);
    const next = (x, mm = m, p = params) => shapeOf(x, mm, depth + 1, p);
    if (keywordShape[t.type]) return { kind: keywordShape[t.type], text };
    switch (t.type) {
      case "TSLiteralType": {
        const v = t.literal.value;
        if (v === null) return { kind: "null", text };
        if (typeof v === "boolean") return { kind: "boolean", text };
        if (typeof v === "string" || typeof v === "number") return { kind: "enum", options: [v], text };
        return unknown(text);
      }
      case "TSTemplateLiteralType":
        return { kind: "string", text };
      case "TSParenthesizedType":
        return next(t.typeAnnotation);
      case "TSFunctionType":
      case "TSConstructorType":
        return { kind: "function", text };
      case "TSArrayType":
        return { kind: "array", of: await next(t.elementType), text };
      case "TSTypeOperator":
        if (t.operator === "readonly") return next(t.typeAnnotation);
        if (t.operator === "keyof") {
          const o = await next(t.typeAnnotation);
          return o.kind === "object" ? { kind: "enum", options: o.fields.map((f) => f.name), text } : unknown(text);
        }
        return unknown(text);
      case "TSTypeLiteral":
        return { kind: "object", fields: await fieldsOf(t.members, m, depth, params), text };
      case "TSUnionType":
        return union(await Promise.all(t.types.map((x) => next(x))), text);
      case "TSIntersectionType": {
        const parts = await Promise.all(t.types.map((x) => next(x)));
        if (parts.every((p) => p.kind === "object")) return { kind: "object", fields: mergeFields(parts.flatMap((p) => p.fields)), text };
        const objs = parts.filter((p) => p.kind === "object");
        if (objs.length) return { kind: "object", fields: mergeFields(objs.flatMap((p) => p.fields)), partial: true, text };
        return unknown(text);
      }
      case "TSIndexedAccessType": {
        const o = await next(t.objectType);
        const key = t.indexType.type === "TSLiteralType" ? t.indexType.literal.value : null;
        if (o.kind === "object" && typeof key === "string") return o.fields.find((f) => f.name === key)?.shape ?? unknown(text);
        if (o.kind === "array" && t.indexType.type === "TSNumberKeyword") return o.of;
        return unknown(text);
      }
      case "TSTypeReference":
        return reference(t, m, depth, params, text);
      default:
        return unknown(text);
    }
  }

  function mergeFields(list) {
    const byName = new Map();
    for (const f of list) byName.set(f.name, f);
    return [...byName.values()];
  }

  function union(parts, text) {
    let optional = false;
    let nullable = false;
    const rest = [];
    for (const p of parts) {
      if (p.kind === "undefined") optional = true;
      else if (p.kind === "null") nullable = true;
      else rest.push(p);
    }
    let out;
    if (!rest.length) out = { kind: nullable ? "null" : "undefined" };
    else if (rest.every((p) => p.kind === "enum")) out = { kind: "enum", options: [...new Set(rest.flatMap((p) => p.options))] };
    else if (rest.every((p) => p.kind === "boolean")) out = { kind: "boolean" };
    else if (rest.length === 1) out = { ...rest[0] };
    else if (rest.every((p) => p.kind === "enum" || p.kind === "string")) out = { kind: "string" };
    else out = { kind: "unknown" };
    out.text = text;
    if (nullable) out.nullable = true;
    if (optional) out.optional = true;
    return out;
  }

  async function reference(t, m, depth, params, text) {
    const name = m.text(t.typeName);
    const args = t.typeArguments?.params || [];
    const next = (x) => shapeOf(x, m, depth + 1, params);
    if (params.has(name)) return params.get(name);
    const base = name.replace(/^React\./, "");
    switch (base) {
      case "ReactNode":
      case "ReactElement":
      case "JSX.Element":
      case "VNode":
        return { kind: "node", text };
      case "Array":
      case "ReadonlyArray":
      case "Set":
        return { kind: "array", of: args[0] ? await next(args[0]) : unknown(""), text };
      case "Partial":
      case "Required":
      case "Readonly":
      case "NonNullable": {
        const inner = await next(args[0]);
        if (base === "NonNullable") return { ...inner, nullable: false, optional: false };
        if (inner.kind === "object") return { ...inner, text, fields: inner.fields.map((f) => ({ ...f, optional: base === "Partial" ? true : base === "Required" ? false : f.optional })) };
        if (inner.kind === "record" && base === "Partial") return { ...inner, text, optionalKeys: true };
        return { ...inner, text };
      }
      case "Pick":
      case "Omit": {
        const inner = await next(args[0]);
        const keys = await next(args[1]);
        if (inner.kind !== "object" || keys.kind !== "enum") return unknown(text);
        const set = new Set(keys.options);
        return { ...inner, text, fields: inner.fields.filter((f) => (base === "Pick" ? set.has(f.name) : !set.has(f.name))) };
      }
      case "Record": {
        const keys = await next(args[0]);
        const value = await next(args[1]);
        return { kind: "record", keys: keys.kind === "enum" ? keys.options.map(String) : null, value, text };
      }
      case "Map":
        return { kind: "record", keys: null, value: args[1] ? await next(args[1]) : unknown(""), text };
      case "Date":
        return { kind: "string", text };
      case "Function":
        return { kind: "function", text };
    }
    const [local, member] = name.split(".");
    const ns = member && m.imports.get(local);
    const owner = ns?.imported === "*" ? await follow(m, ns.spec) : m;
    const found = await findType(owner, ns?.imported === "*" ? member : local);
    if (!found) return unknown(text);
    const { m: dm, node } = found;
    const own = new Map();
    const tps = node.typeParameters?.params || [];
    for (let i = 0; i < tps.length; i++) {
      const arg = args[i] ? await next(args[i]) : tps[i].default ? await shapeOf(tps[i].default, dm, depth + 1) : unknown(tps[i].name.name);
      own.set(tps[i].name.name, arg);
    }
    if (node.type === "TSTypeAliasDeclaration") return withText(await shapeOf(node.typeAnnotation, dm, depth + 1, own), text);
    if (node.type === "TSEnumDeclaration") {
      const options = [];
      let n = 0;
      for (const mem of node.body?.members || node.members || []) {
        const v = mem.initializer?.value;
        if (typeof v === "string" || typeof v === "number") {
          options.push(v);
          if (typeof v === "number") n = v + 1;
        } else options.push(n++);
      }
      return { kind: "enum", options, text };
    }
    if (node.type === "TSInterfaceDeclaration") {
      const fields = [];
      for (const h of node.extends || []) {
        const parent = await shapeOf({ type: "TSTypeReference", typeName: h.expression, typeArguments: h.typeArguments, start: h.start, end: h.end }, dm, depth + 1, own);
        if (parent.kind === "object") fields.push(...parent.fields);
      }
      fields.push(...(await fieldsOf(node.body.body, dm, depth, own)));
      return { kind: "object", fields: mergeFields(fields), text };
    }
    return unknown(text);
  }

  const withText = (s, text) => ({ ...s, text });

  async function fieldsOf(members, m, depth, params) {
    const out = [];
    for (const mem of members) {
      if (mem.type !== "TSPropertySignature" && mem.type !== "TSMethodSignature") continue;
      if (mem.computed) continue;
      const name = mem.key.type === "Identifier" ? mem.key.name : mem.key.value;
      if (typeof name !== "string") continue;
      const shape = mem.type === "TSMethodSignature" ? { kind: "function", text: m.text(mem) } : await shapeOf(mem.typeAnnotation?.typeAnnotation, m, depth + 1, params);
      out.push({ name, optional: !!mem.optional || !!shape.optional, shape });
    }
    return out;
  }

  // propsOf finds the props type of a component: the type of its first
  // parameter (React), or the type argument of defineProps (Vue).
  async function propsOf(file, src, exp) {
    if (file.endsWith(".vue")) return vueProps(file, src);
    const m = await moduleOf(file, src);
    if (!m) return null;
    const typeArg = (t) => t?.typeArguments?.params?.at(-1);
    const fnOf = (n, d = 0) => {
      if (!n || d > 4) return null;
      switch (n.type) {
        case "FunctionDeclaration":
        case "FunctionExpression":
        case "ArrowFunctionExpression":
          return n.params[0]?.typeAnnotation?.typeAnnotation || null;
        case "Identifier":
          return fnOf(m.values.get(n.name), d + 1);
        case "VariableDeclarator": {
          const inner = fnOf(n.init, d + 1);
          const declared = n.id.typeAnnotation?.typeAnnotation;
          return inner || (declared?.type === "TSTypeReference" ? typeArg(declared) : null) || null;
        }
        case "CallExpression":
          return fnOf(n.arguments[0], d + 1) || typeArg(n) || null;
        case "TSAsExpression":
        case "TSSatisfiesExpression":
        case "ParenthesizedExpression":
          return fnOf(n.expression, d + 1);
        default:
          return null;
      }
    };
    const t = fnOf(exp === "default" ? m.defaultNode : m.values.get(exp));
    return t ? propsFrom(await shapeOf(t, m)) : null;
  }

  async function vueProps(file, src) {
    const blocks = [...src.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/g)];
    const setup = blocks.find((b) => /\bsetup\b/.test(b[1]));
    if (!setup || !/lang=["']tsx?["']/.test(setup[1])) return null;
    const others = blocks.filter((b) => b !== setup && /lang=["']tsx?["']/.test(b[1]));
    const code = [setup[2], ...others.map((b) => b[2])].join("\n;\n");
    const m = index(file + ".ts", code);
    if (!m) return null;
    m.file = file;
    let typeNode = null;
    const visit = (n) => {
      if (!n || typeof n !== "object" || typeNode) return;
      if (n.type === "CallExpression" && n.callee?.type === "Identifier" && n.callee.name === "defineProps" && n.typeArguments?.params?.[0]) {
        typeNode = n.typeArguments.params[0];
        return;
      }
      for (const k in n) {
        const v = n[k];
        if (Array.isArray(v)) v.forEach(visit);
        else if (v && typeof v === "object" && typeof v.type === "string") visit(v);
      }
    };
    visit(m.ast);
    return typeNode ? propsFrom(await shapeOf(typeNode, m)) : null;
  }

  function propsFrom(shape) {
    if (shape.kind !== "object") return null;
    return shape.fields.map((f) => ({ name: f.name, required: !f.optional, shape: f.shape }));
  }

  async function responseSample(file, src, type, async = false) {
    const m = await moduleOf(file, src);
    if (!m) return undefined;
    const payload = async ? type?.typeArguments?.params?.[0] : type;
    return sampleOf(await shapeOf(payload, m), 0, true);
  }

  return { propsOf, responseSample };
}

// sampleOf is a valid value of a shape to start a preview with: the empty
// or first choice, so the component renders before anything is filled in.
export function sampleOf(shape, depth = 0, populated = false) {
  if (!shape || depth > 6) return undefined;
  if (shape.nullable && !populated) return null;
  switch (shape.kind) {
    case "string":
    case "node":
      return "Sample text";
    case "number":
      return populated ? 1 : 0;
    case "boolean":
      return populated;
    case "enum":
      return shape.options[0];
    case "array":
      if (!populated) return [];
      const item = sampleOf(shape.of, depth + 1, populated);
      return item === undefined ? [] : [item];
    case "record":
      return populated && shape.keys ? Object.fromEntries(shape.keys.map((key) => [key, sampleOf(shape.value, depth + 1, populated)])) : {};
    case "object": {
      const out = {};
      for (const f of shape.fields) {
        if (f.optional && !populated) continue;
        const v = sampleOf(f.shape, depth + 1, populated);
        if (v !== undefined) Object.defineProperty(out, f.name, { value: v, enumerable: true, writable: true, configurable: true });
      }
      return out;
    }
    default:
      return undefined;
  }
}
