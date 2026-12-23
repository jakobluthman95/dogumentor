import fs from 'node:fs';
import path from 'node:path';

// defaultSetup writes the first version of an app's preview setup file: what
// the app's entry file puts around its root component (React providers, Vue
// plugins), so a component previews inside the same context as in the app.
export function defaultSetup({ app, appName, kind, framework, parseAst, setupFile }) {
  const head = [
    `// Preview setup for ${appName}. Dogumentor runs this around every component`,
    `// it previews in this app. Edit it freely; Dogumentor doesn't overwrite it.`,
    `// For a custom theme system, export setTheme(theme) and handle "light", "dark",`,
    `// or null to restore the app default.`,
  ];
  if (kind === 'nuxt') {
    return [
      ...head,
      `// Nuxt plugins, the router, i18n and global CSS already run, as in the app.`,
      ``,
      `import type { App } from "vue";`,
      ``,
      `export async function install(app: App) {}`,
      ``,
      `// Classes for the box the component sits in, e.g. a page's width and padding.`,
      `// Use classes the app already uses: Tailwind only builds those.`,
      `export const container = "";`,
      ``,
    ].join('\n');
  }
  const entry = entryFile(app);
  const found = entry && parseAst ? fromEntry(entry, framework, parseAst, setupFile) : null;
  const from = entry ? `// Taken from ${path.relative(app, entry)}.` : null;
  if (framework === 'react') {
    return [
      ...head,
      ...(found ? [from] : []),
      ``,
      `import type { ReactNode } from "react";`,
      ...(found ? found.imports : []),
      ``,
      `export function wrap(node: ReactNode) {`,
      found ? `  return (\n${indent(found.body, 4)}\n  );` : `  return node;`,
      `}`,
      ``,
      `// Classes for the box the component sits in, e.g. a page's width and padding.`,
      `// Use classes the app already uses: Tailwind only builds those.`,
      `export const container = "";`,
      ``,
    ].join('\n');
  }
  if (framework === 'vue') {
    return [
      ...head,
      ...(found ? [from] : []),
      ``,
      `import type { App } from "vue";`,
      ...(found ? found.imports : []),
      ``,
      `export async function install(app: App) {`,
      ...(found ? found.body.split('\n').map((l) => '  ' + l) : []),
      `}`,
      ``,
      `// Classes for the box the component sits in, e.g. a page's width and padding.`,
      `// Use classes the app already uses: Tailwind only builds those.`,
      `export const container = "";`,
      ``,
    ].join('\n');
  }
  return [...head, ``, `// Classes for the box the component sits in. Use classes the app already uses.`, `export const container = "";`, ``].join('\n');
}

const indent = (text, n) => text.split('\n').map((l) => ' '.repeat(n) + l).join('\n');

function entryFile(app) {
  const html = path.join(app, 'index.html');
  if (!fs.existsSync(html)) return null;
  const m = /<script[^>]+type=["']module["'][^>]+src=["']([^"']+)["']/i.exec(fs.readFileSync(html, 'utf8'));
  if (!m) return null;
  const file = path.join(app, m[1].replace(/^\//, ''));
  return fs.existsSync(file) ? file : null;
}

function walk(node, visit) {
  if (!node || typeof node !== 'object') return;
  if (visit(node) === false) return;
  for (const k in node) {
    const v = node[k];
    if (Array.isArray(v)) v.forEach((x) => walk(x, visit));
    else if (v && typeof v === 'object' && typeof v.type === 'string') walk(v, visit);
  }
}

function fromEntry(entry, framework, parseAst, setupFile) {
  const src = fs.readFileSync(entry, 'utf8');
  let ast;
  try {
    ast = parseAst(src, { lang: /\.tsx$/.test(entry) ? 'tsx' : /\.jsx$/.test(entry) ? 'jsx' : 'ts' });
  } catch {
    return null;
  }
  const imports = ast.body.filter((s) => s.type === 'ImportDeclaration');
  const rootName = imports.find((s) => s.source.value.startsWith('.') && s.specifiers.some((x) => x.type === 'ImportDefaultSpecifier'))?.specifiers.find((x) => x.type === 'ImportDefaultSpecifier')?.local.name;
  const body = framework === 'react' ? reactTree(ast, src, rootName) : framework === 'vue' ? vuePlugins(ast, src) : null;
  if (!body) return null;
  const out = [];
  for (const st of imports) {
    const source = st.source.value;
    const spec = source.startsWith('.') ? path.resolve(path.dirname(entry), source) : source;
    if (!st.specifiers.length) {
      if (/\.(css|scss|sass|less|styl|pcss)$/.test(source)) out.push(`import ${JSON.stringify(spec)};`);
      continue;
    }
    const used = st.specifiers.filter((x) => x.local.name !== rootName && new RegExp(`\\b${x.local.name}\\b`).test(body));
    if (!used.length) continue;
    const def = used.find((x) => x.type === 'ImportDefaultSpecifier');
    const ns = used.find((x) => x.type === 'ImportNamespaceSpecifier');
    const named = used.filter((x) => x.type === 'ImportSpecifier').map((x) => {
      const imported = x.imported.name ?? x.imported.value;
      return imported === x.local.name ? imported : `${imported} as ${x.local.name}`;
    });
    const parts = [];
    if (def) parts.push(def.local.name);
    if (ns) parts.push(`* as ${ns.local.name}`);
    if (named.length) parts.push(`{ ${named.join(', ')} }`);
    out.push(`import ${parts.join(', ')} from ${JSON.stringify(spec)};`);
  }
  return { imports: out, body };
}

const unwrapped = /^(StrictMode|React\.StrictMode|\w*ErrorBoundary)$/;

// reactTree prints the JSX the entry renders, with the root component
// replaced by {node} and StrictMode and error boundaries left out.
function reactTree(ast, src, rootName) {
  let tree = null;
  walk(ast, (n) => {
    if (tree) return false;
    if (n.type === 'CallExpression' && n.callee?.type === 'MemberExpression' && n.callee.property?.name === 'render') {
      const arg = n.arguments[0];
      if (arg && (arg.type === 'JSXElement' || arg.type === 'JSXFragment')) tree = arg;
    }
  });
  if (!tree) return null;
  const nameOf = (el) => src.slice(el.openingElement.name.start, el.openingElement.name.end);
  let hasRoot = false;
  const print = (n) => {
    if (n.type === 'JSXText') return n.value.trim() ? n.value.trim() : '';
    if (n.type === 'JSXExpressionContainer') return src.slice(n.start, n.end);
    if (n.type === 'JSXFragment') return n.children.map(print).filter(Boolean).join('\n');
    if (n.type !== 'JSXElement') return src.slice(n.start, n.end);
    const name = nameOf(n);
    if (name === rootName || (!rootName && name === 'App')) {
      hasRoot = true;
      return '{node}';
    }
    const kids = n.children.map(print).filter(Boolean);
    if (unwrapped.test(name)) return kids.join('\n');
    const open = src.slice(n.openingElement.start, n.openingElement.end).replace(/\s+/g, ' ');
    if (!n.closingElement) return open;
    return `${open}\n${indent(kids.join('\n'), 2)}\n</${name}>`;
  };
  let out = print(tree);
  if (!hasRoot) return null;
  if (tree.type === 'JSXFragment' || out.split('\n').filter((l) => /^<\w/.test(l)).length > 1) out = `<>\n${indent(out, 2)}\n</>`;
  return out;
}

// vuePlugins collects the .use(...) calls the entry makes on its app.
function vuePlugins(ast, src) {
  const uses = [];
  walk(ast, (n) => {
    if (n.type === 'CallExpression' && n.callee?.type === 'MemberExpression' && n.callee.property?.name === 'use' && n.arguments.length) {
      uses.push(`app.use(${n.arguments.map((a) => src.slice(a.start, a.end)).join(', ')});`);
    }
  });
  return uses.length ? uses.reverse().join('\n') : null;
}
