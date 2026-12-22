import fs from 'node:fs';
import path from 'node:path';

const skipDirs = new Set(['node_modules', '.git', '.nuxt', '.output', 'dist', 'build', '.cache', 'coverage']);

function sourceFiles(dir, out = [], depth = 0) {
  if (depth > 8) return out;
  let entries;
  try {
    entries = fs.readdirSync(dir, { withFileTypes: true });
  } catch {
    return out;
  }
  for (const e of entries) {
    if (e.name.startsWith('.') && e.name !== '.') continue;
    const p = path.join(dir, e.name);
    if (e.isDirectory()) {
      if (!skipDirs.has(e.name)) sourceFiles(p, out, depth + 1);
    } else if (/\.(tsx|jsx)$/.test(e.name)) out.push(p);
  }
  return out;
}

function walk(node, visit, parents = []) {
  if (!node || typeof node !== 'object') return;
  visit(node, parents);
  const next = [...parents, node];
  for (const k in node) {
    const v = node[k];
    if (Array.isArray(v)) v.forEach((x) => walk(x, visit, next));
    else if (v && typeof v === 'object' && typeof v.type === 'string') walk(v, visit, next);
  }
}

const literalOnly = (n) => {
  if (!n) return false;
  switch (n.type) {
    case 'Literal':
      return true;
    case 'TemplateLiteral':
      return n.expressions.length === 0;
    case 'TSAsExpression':
    case 'TSSatisfiesExpression':
    case 'ParenthesizedExpression':
      return literalOnly(n.expression);
    case 'UnaryExpression':
      return literalOnly(n.argument);
    case 'ArrayExpression':
      return n.elements.every((e) => e && literalOnly(e));
    case 'ObjectExpression':
      return n.properties.every((p) => p.type === 'Property' && !p.computed && literalOnly(p.value));
    default:
      return false;
  }
};

const stripTypes = (n) => (n.type === 'TSAsExpression' || n.type === 'TSSatisfiesExpression' || n.type === 'ParenthesizedExpression' ? stripTypes(n.expression) : n);

// usageContext finds where a component is used in the app and the context
// providers around that use (elements named …Provider), up to the app's
// entry, outermost first. Props that aren't plain values are left out.
export async function usageContext({ app, entry, parseAst, resolve, file, exp, rel }) {
  const files = sourceFiles(app);
  const found = [];
  const seen = new Set();

  async function up(target, name, depth) {
    if (depth > 4 || seen.has(target + '#' + name)) return;
    seen.add(target + '#' + name);
    const base = path.basename(target).replace(/\.[^.]+$/, '');
    for (const f of files) {
      if (f === target || f === entry) continue;
      let src;
      try {
        src = fs.readFileSync(f, 'utf8');
      } catch {
        continue;
      }
      if (!src.includes(base)) continue;
      let ast;
      try {
        ast = parseAst(src, { lang: f.endsWith('.tsx') ? 'tsx' : 'jsx' });
      } catch {
        continue;
      }
      let local = null;
      const imports = new Map();
      for (const st of ast.body) {
        if (st.type !== 'ImportDeclaration') continue;
        for (const s of st.specifiers) {
          const imported = s.type === 'ImportDefaultSpecifier' ? 'default' : s.type === 'ImportNamespaceSpecifier' ? '*' : (s.imported.name ?? s.imported.value);
          imports.set(s.local.name, { spec: st.source.value, imported });
        }
        if (!st.source.value.includes(base)) continue;
        const r = await resolve(st.source.value, f);
        if (r !== target) continue;
        for (const s of st.specifiers) {
          const imported = s.type === 'ImportDefaultSpecifier' ? 'default' : s.type === 'ImportSpecifier' ? (s.imported.name ?? s.imported.value) : null;
          if (imported === name) local = s.local.name;
        }
      }
      if (!local) continue;
      let use = null;
      walk(ast, (n, parents) => {
        if (use || n.type !== 'JSXElement') return;
        const tag = n.openingElement.name;
        if (tag.type === 'JSXIdentifier' && tag.name === local) use = { n, parents };
      });
      if (!use) continue;
      const providers = [];
      for (const p of use.parents) {
        if (p.type !== 'JSXElement') continue;
        const tagText = src.slice(p.openingElement.name.start, p.openingElement.name.end);
        if (!/Provider$/.test(tagText)) continue;
        const root = tagText.split('.')[0];
        const imp = imports.get(root);
        if (!imp) continue;
        const props = [];
        let dropped = false;
        for (const a of p.openingElement.attributes) {
          if (a.type !== 'JSXAttribute' || a.name.type !== 'JSXIdentifier') {
            dropped = true;
            continue;
          }
          const key = a.name.name;
          if (!a.value) props.push(`${JSON.stringify(key)}: true`);
          else if (a.value.type === 'Literal') props.push(`${JSON.stringify(key)}: ${JSON.stringify(a.value.value)}`);
          else if (a.value.type === 'JSXExpressionContainer' && literalOnly(a.value.expression)) {
            const e = stripTypes(a.value.expression);
            props.push(`${JSON.stringify(key)}: (${src.slice(e.start, e.end)})`);
          } else dropped = true;
        }
        if (tagText.includes('.') && dropped) continue;
        let spec = imp.spec;
        if (spec.startsWith('.')) spec = (await resolve(spec, f)) || spec;
        providers.push({ name: tagText, root, imported: imp.imported, spec, member: tagText.split('.').slice(1).join('.'), props: `{${props.join(', ')}}`, from: path.relative(app, f), partial: dropped });
      }
      let owner = null;
      for (const p of use.parents) {
        if (p.type === 'FunctionDeclaration' && p.id) owner = p.id.name;
        if (p.type === 'VariableDeclarator' && p.id.type === 'Identifier') owner = p.id.name;
      }
      const exported = owner && ast.body.some((st) => (st.type === 'ExportDefaultDeclaration' && ((st.declaration.id && st.declaration.id.name === owner) || (st.declaration.type === 'Identifier' && st.declaration.name === owner))) || (st.type === 'ExportNamedDeclaration' && st.declaration && ((st.declaration.id && st.declaration.id.name === owner) || st.declaration.declarations?.some((d) => d.id.name === owner))));
      if (exported) {
        const isDefault = ast.body.some((st) => st.type === 'ExportDefaultDeclaration' && ((st.declaration.id && st.declaration.id.name === owner) || st.declaration.name === owner));
        await up(f, isDefault ? 'default' : owner, depth + 1);
      }
      found.push(...providers);
      return;
    }
  }

  await up(file, exp, 0);
  return found;
}
