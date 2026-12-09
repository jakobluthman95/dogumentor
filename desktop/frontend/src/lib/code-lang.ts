import "monaco-editor/languages/definitions/typescript/register";
import "monaco-editor/languages/definitions/javascript/register";
import "monaco-editor/languages/definitions/html/register";
import "monaco-editor/languages/definitions/css/register";
import "monaco-editor/languages/definitions/scss/register";
import "monaco-editor/languages/definitions/less/register";
import "monaco-editor/languages/definitions/yaml/register";
import "monaco-editor/languages/definitions/go/register";
import "monaco-editor/languages/definitions/python/register";
import "monaco-editor/languages/definitions/shell/register";
import "monaco-editor/languages/definitions/sql/register";
import "monaco-editor/languages/definitions/xml/register";
import "monaco-editor/languages/definitions/dockerfile/register";
import "monaco-editor/languages/definitions/php/register";
import "monaco-editor/languages/definitions/java/register";
import "monaco-editor/languages/definitions/kotlin/register";
import "monaco-editor/languages/definitions/swift/register";
import "monaco-editor/languages/definitions/ruby/register";
import "monaco-editor/languages/definitions/rust/register";
import "monaco-editor/languages/definitions/graphql/register";
import "monaco-editor/languages/definitions/ini/register";

const byExt: Record<string, string> = {
  ts: "typescript", tsx: "typescript", mts: "typescript", cts: "typescript",
  js: "javascript", jsx: "javascript", mjs: "javascript", cjs: "javascript", json: "javascript",
  vue: "html", svelte: "html", html: "html", htm: "html",
  css: "css", scss: "scss", sass: "scss", less: "less",
  yml: "yaml", yaml: "yaml", go: "go", py: "python",
  sh: "shell", bash: "shell", zsh: "shell", sql: "sql", xml: "xml", svg: "xml",
  php: "php", java: "java", kt: "kotlin", kts: "kotlin", swift: "swift",
  rb: "ruby", rs: "rust", graphql: "graphql", gql: "graphql", ini: "ini", toml: "ini",
  md: "markdown", markdown: "markdown",
};

export function languageFor(path: string): string {
  const name = path.split("/").pop() ?? "";
  if (/^Dockerfile/i.test(name)) return "dockerfile";
  const ext = name.includes(".") ? name.split(".").pop()!.toLowerCase() : "";
  return byExt[ext] ?? "plaintext";
}
