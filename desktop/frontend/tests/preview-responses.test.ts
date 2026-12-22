import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { test } from "node:test";
import { pathToFileURL } from "node:url";
import { mockResponses } from "../../../internal/preview/host/responses.mjs";

const require = createRequire(import.meta.url);
const fromVite = createRequire(require.resolve("vite/package.json"));
const { parseAst } = await import(pathToFileURL(fromVite.resolve("rolldown/parseAst")).href);

test("generates typed API data and bypasses only guards on that data", async () => {
  const code = `import type { Result } from "./result";
function Component({ expanded }) {
  const data = mockFetch<Result>("/message");
  if (!data.enabled) return null;
  if (!expanded || !data.enabled) return null;
  return <div>{data.message}</div>;
}`;
  const out = await mockResponses({
    file: "/app/component.tsx", code, parseAst,
    load: async (spec: string) => spec === "./result" ? {
      file: "/app/result.ts", src: "export interface Result { enabled: boolean; message: string; }",
    } : null,
  });
  assert.match(out, /"enabled\\":true/);
  assert.match(out, /"message\\":\\"Sample text/);
  assert.match(out, /if \(\(false\)\) return null/);
  assert.match(out, /if \(!expanded \|\| !data.enabled\) return null/);
  assert.equal(out.split("\n").length, code.split("\n").length);
});

test("replaces a Wails call with a cancellable sample resolved from its binding", async () => {
  const code = `import { Call as $Call, CancellablePromise as $CancellablePromise } from "@wailsio/runtime";
import * as models from "./models.js";
export function Get(): $CancellablePromise<models.Result> {
  return $Call.ByID(1);
}`;
  const out = await mockResponses({
    file: "/app/bindings/service.ts", code, parseAst,
    load: async (spec: string) => spec === "./models.js" ? {
      file: "/app/bindings/models.ts", src: "export interface Result { rows: { id: number }[]; }",
    } : null,
  });
  assert.match(out, /\$CancellablePromise\.resolve/);
  assert.match(out, /"id\\":1/);
  assert.doesNotMatch(out, /\$Call\.ByID/);
});
