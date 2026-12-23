// Dogumentor's preview host: one version (old or new) of one app, served by
// the app's own Vite (or Nuxt's Vite). Started by the desktop app with a
// config file; talks back on file descriptor 3, one JSON message a line,
// because Nuxt and Vite log to stdout.
import fs from 'node:fs';
import http from 'node:http';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { createRequire } from 'node:module';
import { performance } from 'node:perf_hooks';
import { createTypeReader, sampleOf } from './types.mjs';
import { defaultSetup } from './setupgen.mjs';
import { usageContext } from './context.mjs';
import { tagSources } from './srcmap.mjs';
import { mockResponses } from './responses.mjs';

const cfg = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const here = path.dirname(new URL(import.meta.url).pathname);

function send(msg) {
  try {
    fs.writeSync(3, JSON.stringify(msg) + '\n');
  } catch {
    process.exit(0);
  }
}

const parent = process.ppid;
setInterval(() => {
  if (process.ppid !== parent) process.exit(0);
}, 2000).unref();
process.on('uncaughtException', (e) => {
  send({ type: 'error', message: String(e?.stack || e) });
  process.exit(1);
});
process.on('unhandledRejection', (e) => {
  send({ type: 'log', message: 'unhandled: ' + String(e?.stack || e) });
});

const t0 = performance.now();
const elapsed = () => Math.round(performance.now() - t0);
const timings = {};

function findPackage(name, from) {
  let dir = from;
  for (;;) {
    const p = path.join(dir, 'node_modules', name);
    if (fs.existsSync(path.join(p, 'package.json'))) return fs.realpathSync(p);
    const up = path.dirname(dir);
    if (up === dir) return '';
    dir = up;
  }
}

function pickExport(e) {
  if (typeof e === 'string') return e;
  if (!e || typeof e !== 'object') return '';
  for (const k of ['node', 'import', 'module', 'default']) {
    if (k in e) {
      const v = pickExport(e[k]);
      if (v) return v;
    }
  }
  return '';
}

function entryOf(dir, sub = '.') {
  const pkg = JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8'));
  let rel = '';
  if (pkg.exports) {
    const e = typeof pkg.exports === 'string' || !Object.keys(pkg.exports).some((k) => k.startsWith('.')) ? { '.': pkg.exports } : pkg.exports;
    rel = pickExport(e[sub]);
  }
  if (!rel && sub === '.') rel = pkg.module || pkg.main || 'index.js';
  if (!rel) throw new Error(`${pkg.name} has no export ${sub}`);
  return path.join(dir, rel);
}

async function importFromApp(name, sub) {
  const dir = findPackage(name, cfg.app);
  if (!dir) throw new Error(`${name} isn't installed for ${cfg.app}; run the project's install first`);
  return import(pathToFileURL(entryOf(dir, sub)).href);
}

const overlay = new Map(Object.entries(cfg.overlay || {}));
const exts = ['', '.vue', '.svelte', '.ts', '.tsx', '.js', '.jsx', '.mjs', '/index.ts', '/index.js', '/index.vue'];
const read = (name) => fs.readFileSync(path.join(here, name), 'utf8');
const fsPath = (abs) => '/@fs' + (abs.startsWith('/') ? '' : '/') + abs.split(path.sep).join('/');

let setupCode = '';
let rootDir = cfg.app;
let headScript = '';
let routes = [];

function setupModule(extra) {
  const lines = [];
  for (const css of extra.css) lines.push(`import ${JSON.stringify(css)};`);
  if (extra.i18n) {
    lines.push(`import { createI18n } from 'vue-i18n';`);
    if (extra.i18n.file) lines.push(`import * as dgmMessages from ${JSON.stringify(fsPath(extra.i18n.file))};`);
  }
  if (extra.pinia) lines.push(`import { createPinia } from 'pinia';`);
  if (cfg.setup) lines.push(`import * as dgmUser from ${JSON.stringify(fsPath(cfg.setup))};`);
  else lines.push('const dgmUser = {};');
  lines.push(read('setup.js'));
  lines.push(`export default makeSetup({
    i18n: ${extra.i18n ? `{ locale: ${JSON.stringify(extra.i18n.locale)}, messages: ${extra.i18n.file ? 'dgmMessages' : 'null'}, createI18n }` : 'null'},
    pinia: ${extra.pinia ? 'createPinia' : 'null'},
    user: dgmUser,
  });`);
  return lines.join('\n');
}

let parser;
let vueParse;
function vueParser() {
  if (vueParse !== undefined) return vueParse;
  vueParse = null;
  try {
    const dir = findPackage('vue', cfg.app);
    if (dir) vueParse = createRequire(path.join(fs.realpathSync(dir), 'package.json'))('@vue/compiler-dom').parse;
  } catch {}
  return vueParse;
}
async function loadParser() {
  parser ??= (async () => {
    const dir = findPackage('vite', cfg.app);
    if (!dir) return null;
    const file = createRequire(path.join(dir, 'package.json')).resolve('rolldown/parseAst');
    return (await import(pathToFileURL(file).href)).parseAst;
  })().catch(() => null);
  return parser;
}

async function ensureSetupFile() {
  if (!cfg.setup || fs.existsSync(cfg.setup)) return;
  let text;
  try {
    text = defaultSetup({ app: cfg.app, appName: cfg.appName || path.basename(cfg.app), kind: cfg.kind, framework: cfg.framework, parseAst: await loadParser(), setupFile: cfg.setup });
  } catch (e) {
    process.stderr.write(`default setup file: ${e.stack || e.message}\n`);
    text = `export const container = "";\n`;
  }
  fs.mkdirSync(path.dirname(cfg.setup), { recursive: true });
  fs.writeFileSync(cfg.setup, text);
}
function readSource(file) {
  return overlay.has(file) ? overlay.get(file) : fs.readFileSync(file, 'utf8');
}
async function loadForTypes(spec, importer) {
  let file = importer;
  if (spec !== null) {
    const container = vite.server.environments?.client?.pluginContainer || vite.server.pluginContainer;
    const r = await container.resolveId(spec, importer);
    if (!r || r.external) return null;
    file = r.id.split('?')[0];
  }
  if (!path.isAbsolute(file)) return null;
  try {
    return { file, src: readSource(file) };
  } catch {
    return null;
  }
}

async function typeHints(abs, exp) {
  if (!/\.(tsx?|vue)$/.test(abs)) return null;
  try {
    const parseAst = await loadParser();
    if (!parseAst) return null;
    const props = await createTypeReader(parseAst, loadForTypes).propsOf(abs, readSource(abs), exp);
    return props && props.map((p) => ({ ...p, sample: p.required ? sampleOf(p.shape) : undefined }));
  } catch (e) {
    process.stderr.write(`prop types of ${abs}: ${e.stack || e.message}\n`);
    return null;
  }
}

function appEntry() {
  const html = path.join(cfg.app, 'index.html');
  if (!fs.existsSync(html)) return null;
  const m = /<script[^>]+type=["']module["'][^>]+src=["']([^"']+)["']/i.exec(fs.readFileSync(html, 'utf8'));
  return m ? path.join(cfg.app, m[1].replace(/^\//, '')) : null;
}

async function resolveFile(spec, importer) {
  const got = await loadForTypes(spec, importer).catch(() => null);
  return got ? got.file : null;
}

async function contextOf(abs, exp) {
  try {
    const parseAst = await loadParser();
    if (!parseAst) return [];
    return await usageContext({ app: cfg.app, entry: appEntry(), parseAst, resolve: resolveFile, file: abs, exp });
  } catch (e) {
    process.stderr.write(`usage context of ${abs}: ${e.stack || e.message}\n`);
    return [];
  }
}

async function entryModule(params) {
  const file = params.get('file');
  const exp = params.get('export') || 'default';
  const framework = params.get('framework') || 'vue';
  const adapter = cfg.kind === 'nuxt' && framework === 'vue' ? 'nuxt' : framework;
  const abs = path.resolve(cfg.repo, file);
  const hints = framework === 'react' || framework === 'vue' ? await typeHints(abs, exp) : null;
  const ctx = framework === 'react' ? await contextOf(abs, exp) : [];
  const ctxImports = ctx.map((c, i) => {
    const from = JSON.stringify(path.isAbsolute(c.spec) ? fsPath(c.spec) : c.spec);
    return c.imported === 'default' ? `import dgmCtx${i} from ${from};` : c.imported === '*' ? `import * as dgmCtx${i} from ${from};` : `import { ${c.imported} as dgmCtx${i} } from ${from};`;
  });
  const ctxList = ctx.map((c, i) => `{ component: dgmCtx${i}${c.member ? '.' + c.member : ''}, props: ${c.props}, name: ${JSON.stringify(c.name)}, from: ${JSON.stringify(c.from)}, partial: ${c.partial} }`);
  return `import setup from 'virtual:dgm-setup';
import * as mod from ${JSON.stringify(fsPath(abs))};
import { mount } from 'virtual:dgm-adapter-${adapter}';
${ctxImports.join('\n')}
const context = [${ctxList.join(', ')}];
window.__pvStart(mod, ${JSON.stringify(exp)}, setup, mount, ${JSON.stringify(hints)}, context);`;
}

const plugin = {
  name: 'dogumentor-preview',
  enforce: 'pre',
  async config() {
    if (!cfg.setup) return;
    const { searchForWorkspaceRoot } = await importFromApp('vite');
    return { server: { fs: { allow: [path.dirname(cfg.setup), searchForWorkspaceRoot(cfg.app)] } } };
  },
  configureServer(server) {
    if (cfg.setup) server.watcher.add(cfg.setup);
  },
  async transform(code, id) {
    if (id.startsWith('\0') || id.includes('?') || id.includes('/node_modules/')) return null;
    if (!id.startsWith(cfg.repo + path.sep)) return null;
    if (!/\.(?:[jt]sx?|vue)$/.test(id)) return null;
    const kind = id.endsWith('.vue') ? 'vue' : /\.(tsx|jsx)$/.test(id) ? 'jsx' : null;
    const hasRequests = /(?:\bmockFetch|\$fetch|\bCancellablePromise)\b/.test(code);
    const parse = kind === 'jsx' || hasRequests ? await loadParser() : null;
    const mocked = hasRequests ? await mockResponses({ file: id, code, parseAst: parse, load: loadForTypes }) : code;
    const tagged = kind && tagSources({ code: mocked, rel: path.relative(cfg.repo, id).split(path.sep).join('/'), kind, parseAst: parse, vueParse: kind === 'vue' ? vueParser() : null });
    return tagged || mocked !== code ? { code: tagged || mocked, map: null } : null;
  },
  async resolveId(id, importer) {
    if (id.startsWith('virtual:dgm-')) return '\0' + id;
    if (cfg.setup && importer && importer.split('?')[0] === cfg.setup && !id.startsWith('.') && !path.isAbsolute(id) && !id.startsWith('\0')) {
      if (id === 'next-themes') return '\0virtual:dgm-next-themes';
      return this.resolve(id, path.join(cfg.app, 'index.html'), { skipSelf: true });
    }
    if (overlay.size && importer && id.startsWith('.')) {
      const base = path.resolve(path.dirname(importer.split('?')[0]), id);
      for (const ext of exts) if (overlay.has(base + ext)) return base + ext;
    }
    return null;
  },
  async load(id) {
    if (id.startsWith('\0virtual:dgm-entry')) return entryModule(new URLSearchParams(id.split('?')[1] || ''));
    if (id === '\0virtual:dgm-setup') return setupCode;
    if (id === '\0virtual:dgm-next-themes') return read('next-themes.js');
    if (id.startsWith('\0virtual:dgm-adapter-')) {
      const name = id.slice('\0virtual:dgm-adapter-'.length);
      if (!/^[a-z]+$/.test(name) || !fs.existsSync(path.join(here, 'adapters', name + '.js'))) {
        return `export function mount() { throw new Error(${JSON.stringify(name + " components can't be previewed yet")}); }`;
      }
      return read(path.join('adapters', name + '.js'));
    }
    if (!overlay.size) return null;
    const [clean, query] = id.split('?');
    if (query && /(^|&)(type|raw|url|worker)\b/.test(query)) return null;
    return overlay.has(clean) ? overlay.get(clean) : null;
  },
};

function cssImports(list) {
  return list.filter(Boolean).map((p) => (path.isAbsolute(p) ? fsPath(p) : p));
}



function hasDep(name) {
  return !!findPackage(name, cfg.app);
}

async function startNuxt(httpServer) {
  const { loadNuxt, build } = await importFromApp('nuxt');
  const cache = path.join(cfg.app, 'node_modules', '.cache', 'dogumentor', cfg.version);
  const overrides = {
    dev: true,
    buildDir: path.join(cache, '.nuxt'),
    devtools: { enabled: false },
    typescript: { typeCheck: false },
    vite: { cacheDir: path.join(cache, 'vite'), clearScreen: false, logLevel: 'warn' },
  };
  if (overlay.size) {
    overrides.tailwindcss = { config: { content: [...overlay.values()].map((raw) => ({ raw, extension: 'vue' })) } };
  }
  const nuxt = await loadNuxt({ cwd: cfg.app, dev: true, overrides });
  timings.config = elapsed();
  if (!nuxt.options.dev) {
    await nuxt.close();
    throw new Error('Nuxt did not start in dev mode; stopped before it could build for production');
  }
  let pages = [];
  nuxt.hook('pages:resolved', (p) => {
    pages = p;
  });
  const ready = new Promise((resolve) => {
    nuxt.hook('vite:extendConfig', (config, env) => {
      if (env && env.isServer && !env.isClient) return;
      config.plugins = [plugin, ...(config.plugins || [])];
      const hmr = typeof config.server?.hmr === 'object' ? config.server.hmr : {};
      config.server = { ...(config.server || {}), hmr: { ...hmr, server: httpServer, port: undefined, clientPort: undefined } };
    });
    nuxt.hook('vite:serverCreated', (server, env) => {
      if (!env || env.isClient) resolve(server);
    });
  });
  await build(nuxt);
  const server = await ready;
  rootDir = nuxt.options.rootDir;
  routes = routesOf(pages.length ? pages : nuxt.apps?.default?.pages || []);
  setupCode = setupModule({ css: [], i18n: null, pinia: false });
  const app = nuxt.options.app || {};
  const config = {
    public: nuxt.options.runtimeConfig?.public || {},
    app: { baseURL: app.baseURL || '/', buildAssetsDir: app.buildAssetsDir || '/_nuxt/', cdnURL: app.cdnURL || '' },
  };
  headScript = `window.__NUXT__={serverRendered:false,config:${JSON.stringify(config).replace(/</g, '\\u003c')}};`;
  return { server, base: server.config.base, close: () => nuxt.close() };
}

function routesOf(pages, parent = '') {
  const out = [];
  for (const p of pages) {
    const own = p.path || '';
    const full = (own.startsWith('/') ? own : parent.replace(/\/$/, '') + '/' + own).replace(/\(\)/g, '').replace(/\(\.\*\)\*?/g, '') || '/';
    if (!/:pathMatch|\*/.test(full)) out.push(full);
    if (p.children?.length) out.push(...routesOf(p.children, full));
  }
  return [...new Set(out)].sort();
}

function viteEntryCSS() {
  const html = path.join(cfg.app, 'index.html');
  const out = [];
  if (!fs.existsSync(html)) return out;
  const src = /<script[^>]+type=["']module["'][^>]+src=["']([^"']+)["']/i.exec(fs.readFileSync(html, 'utf8'));
  if (!src) return out;
  const entry = path.join(cfg.app, src[1].replace(/^\//, ''));
  if (!fs.existsSync(entry)) return out;
  const code = fs.readFileSync(entry, 'utf8');
  for (const m of code.matchAll(/^\s*import\s+["']([^"']+\.(?:css|scss|sass|less|styl|pcss|postcss))["']/gm)) {
    out.push(m[1].startsWith('.') ? path.resolve(path.dirname(entry), m[1]) : m[1]);
  }
  return out;
}

async function startVite(httpServer) {
  const vite = await importFromApp('vite');
  const cache = path.join(cfg.app, 'node_modules', '.cache', 'dogumentor', cfg.version);
  const server = await vite.createServer({
    root: cfg.app,
    configFile: cfg.configFile || undefined,
    cacheDir: path.join(cache, 'vite'),
    clearScreen: false,
    logLevel: 'warn',
    appType: 'custom',
    server: { middlewareMode: true, hmr: { server: httpServer } },
    plugins: [plugin],
  });
  timings.config = elapsed();
  let css = viteEntryCSS();
  if (!css.length && cfg.globalCss) css = [cfg.globalCss];
  setupCode = setupModule({
    css: cssImports(css),
    i18n: null,
    pinia: !cfg.setup && cfg.framework === 'vue' && hasDep('pinia'),
  });
  return { server, base: server.config.base, close: () => server.close() };
}

const bridge = read('bridge.js');

function htmlRoot() {
  const index = path.join(cfg.app, 'index.html');
  if (cfg.kind !== 'vite' || !fs.existsSync(index)) return '<html lang="en">';
  return fs.readFileSync(index, 'utf8').match(/<html\b(?:[^"'<>]|"[^"]*"|'[^']*')*>/i)?.[0] ?? '<html lang="en">';
}

function page(params) {
  const entry = `/@id/__x00__virtual:dgm-entry?${params.toString()}`;
  return `<!doctype html>${htmlRoot()}<head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Dogumentor preview</title>
<script>${bridge.replace(/<\/script/gi, '<\\/script')}</script>${headScript ? `<script>${headScript}</script>` : ''}
<style>#pv-root{padding:16px}</style>
</head><body><div id="pv-root"></div><script type="module" src="${entry}"></script></body></html>`;
}

const httpServer = http.createServer();
let vite;
try {
  await ensureSetupFile();
  vite = cfg.kind === 'nuxt' ? await startNuxt(httpServer) : await startVite(httpServer);
} catch (e) {
  send({ type: 'error', message: String(e?.message || e), stack: String(e?.stack || '') });
  process.exit(1);
}
timings.ready = elapsed();

httpServer.on('request', async (req, res) => {
  const url = new URL(req.url, 'http://localhost');
  if (url.searchParams.has('pv-file') && (req.headers.accept || '').includes('text/html')) {
    const params = new URLSearchParams();
    for (const k of ['file', 'export', 'framework']) if (url.searchParams.get('pv-' + k)) params.set(k, url.searchParams.get('pv-' + k));
    try {
      const html = await vite.server.transformIndexHtml(url.pathname, page(params));
      res.setHeader('content-type', 'text/html; charset=utf-8');
      res.setHeader('cache-control', 'no-store');
      res.end(html);
    } catch (e) {
      res.statusCode = 500;
      res.end(String(e?.message || e));
    }
    return;
  }
  if (url.pathname === '/health') {
    res.end('ok');
    return;
  }
  vite.server.middlewares(req, res, () => {
    res.statusCode = 404;
    res.end('not found');
  });
});

httpServer.listen(0, '127.0.0.1', () => {
  send({ type: 'ready', port: httpServer.address().port, timings, base: vite.base, root: rootDir, routes });
});

process.stdin.on('end', async () => {
  try {
    await vite.close();
  } finally {
    process.exit(0);
  }
});
process.stdin.resume();
