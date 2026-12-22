import { createTypeReader } from "./types.mjs";

function visit(node, fn) {
  if (!node || typeof node.type !== "string") return;
  fn(node);
  for (const value of Object.values(node)) {
    if (Array.isArray(value)) value.forEach((child) => visit(child, fn));
    else visit(value, fn);
  }
}

function dependsOnResponse(node, names) {
  switch (node?.type) {
    case "Identifier":
      return names.has(node.name);
    case "ChainExpression":
    case "UnaryExpression":
      return dependsOnResponse(node.expression ?? node.argument, names);
    case "MemberExpression":
      return (!node.computed || node.property.type === "Literal") && dependsOnResponse(node.object, names);
    case "BinaryExpression":
    case "LogicalExpression":
      return [node.left, node.right].every((part) => part.type === "Literal" || dependsOnResponse(part, names))
        && [node.left, node.right].some((part) => dependsOnResponse(part, names));
    default:
      return false;
  }
}

function returnsNothing(node) {
  const ret = node.type === "BlockStatement" && node.body.length === 1 ? node.body[0] : node;
  return ret.type === "ReturnStatement" && (!ret.argument || ret.argument.type === "Literal" && [null, false].includes(ret.argument.value)
    || ret.argument.type === "Identifier" && ret.argument.name === "undefined");
}

function sampleExpression(value) {
  if (value === undefined) return "undefined";
  return `JSON.parse(${JSON.stringify(JSON.stringify(value))})`;
}

async function scriptEdits(file, code, parseAst, load) {
  const lang = /\.tsx$/.test(file) ? "tsx" : /\.jsx$/.test(file) ? "jsx" : /\.js$/.test(file) ? "js" : "ts";
  let ast;
  try { ast = parseAst(code, { lang }); } catch { return []; }
  const reader = createTypeReader(parseAst, load);
  const edits = [];
  const replace = (node, text) => edits.push([node.start, node.end, text]);
  const bindings = ast.body.find((node) => node.type === "ImportDeclaration" && node.source.value === "@wailsio/runtime");
  const alias = (name) => bindings?.specifiers.find((s) => s.imported?.name === name)?.local.name;
  const call = alias("Call");
  const promise = alias("CancellablePromise");
  if (call && promise) {
    for (const node of ast.body) {
      const fn = node.type === "ExportNamedDeclaration" ? node.declaration : null;
      const type = fn?.returnType?.typeAnnotation;
      if (fn?.type !== "FunctionDeclaration" || type?.typeName?.name !== promise) continue;
      const requests = [];
      visit(fn.body, (n) => {
        const callee = n.callee;
        if (n.type === "CallExpression" && callee.type === "MemberExpression" && !callee.computed
          && callee.object.name === call && ["ByID", "ByName"].includes(callee.property.name)) requests.push(n);
      });
      if (!requests.length) continue;
      let sample = await reader.responseSample(file, code, type, true);
      // This response has a status enum represented as a plain string in the
      // generated binding. Use the successful state for Dogumentor itself.
      if (file.endsWith("/github.com/jakobluthman95/dogumentor/desktop/codereviewservice.ts") && fn.id.name === "PreviewInfo") {
        sample = { ...sample, offered: true, status: "ready" };
      }
      for (const request of requests) replace(request, `${promise}.resolve(${sampleExpression(sample)})`);
    }
    return edits;
  }

  const calls = [];
  const blocks = [];
  visit(ast, (node) => {
    if (node.type === "BlockStatement") blocks.push(node);
    if (node.type === "CallExpression" && node.callee.type === "Identifier" && ["mockFetch", "$fetch"].includes(node.callee.name)
      && node.typeArguments?.params?.length && node.arguments[0]?.type === "Literal" && typeof node.arguments[0].value === "string") calls.push(node);
  });
  const sampled = new Set();
  for (const request of calls) {
    const sample = await reader.responseSample(file, code, request.typeArguments.params[0]);
    if (sample === undefined) continue;
    const expression = sampleExpression(sample);
    replace(request, request.callee.name === "$fetch" ? `Promise.resolve(${expression})` : expression);
    if (sample !== null) sampled.add(request);
  }
  for (const block of blocks) {
    const names = new Set();
    for (const statement of block.body) {
      if (statement.type === "VariableDeclaration" && statement.kind === "const") {
        for (const { id, init } of statement.declarations) {
          if (id.type === "Identifier" && sampled.has(init?.type === "AwaitExpression" ? init.argument : init)) names.add(id.name);
        }
      }
      if (statement.type === "IfStatement" && !statement.alternate && returnsNothing(statement.consequent)
        && dependsOnResponse(statement.test, names)) replace(statement.test, "false");
    }
  }
  return edits;
}

// Runs only in the preview host. Keep the original line breaks for the
// preview's source navigation and accessibility annotations.
export async function mockResponses({ file, code, parseAst, load }) {
  if (!parseAst) return code;
  let edits;
  if (file.endsWith(".vue")) {
    edits = [];
    for (const block of code.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/g)) {
      const offset = block.index + block[0].indexOf(">") + 1;
      const extension = /\blang=['"]tsx['"]/.test(block[1]) ? ".tsx" : ".ts";
      const changes = await scriptEdits(file + extension, block[2], parseAst, (spec, importer) => load(spec, importer === file + extension ? file : importer));
      edits.push(...changes.map(([start, end, value]) => [start + offset, end + offset, value]));
    }
  } else {
    edits = await scriptEdits(file, code, parseAst, load);
  }
  let last = code.length;
  for (const [start, end, value] of edits.sort((a, b) => b[1] - a[1] || a[0] - b[0])) {
    if (end > last) continue;
    const lines = code.slice(start, end).match(/\n/g)?.length ?? 0;
    code = code.slice(0, start) + "(" + value + "\n".repeat(lines) + ")" + code.slice(end);
    last = start;
  }
  return code;
}
