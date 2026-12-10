import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const css = readFileSync(new URL("../src/index.css", import.meta.url), "utf8");

function block(selector: string): Record<string, string> {
  const start = css.indexOf(selector + " {");
  const body = css.slice(start, css.indexOf("}", start));
  const out: Record<string, string> = {};
  for (const m of body.matchAll(/--([\w-]+):\s*(#[0-9a-fA-F]{6})\s*;/g)) out[m[1]] = m[2];
  return out;
}

function luminance(hex: string) {
  const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
  const [r, g, b] = c.map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function ratio(a: string, b: string) {
  const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
}

const text: [string, string][] = [
  ["foreground", "background"],
  ["foreground", "card"],
  ["muted-foreground", "background"],
  ["muted-foreground", "card"],
  ["primary-foreground", "primary"],
  ["link", "background"],
  ["link", "card"],
  ["sidebar-foreground", "sidebar"],
  ["muted-foreground", "sidebar"],
  ["success", "background"],
  ["danger", "background"],
  ["diff-add", "background"],
  ["diff-remove", "background"],
];

const marks: [string, string][] = [
  ["warning", "background"],
  ["info", "background"],
  ["highlight", "background"],
  ["destructive", "background"],
  ["ring", "background"],
];

for (const theme of [":root", ".dark"]) {
  const t = block(theme);
  test(`${theme}: text meets WCAG AA (4.5:1)`, () => {
    for (const [fg, bg] of text) {
      assert.ok(t[fg] && t[bg], `${fg} or ${bg} missing in ${theme}`);
      const r = ratio(t[fg], t[bg]);
      assert.ok(r >= 4.5, `${fg} on ${bg} is ${r.toFixed(2)}:1 in ${theme}`);
    }
  });
  test(`${theme}: icons, dots and focus rings meet 3:1`, () => {
    for (const [fg, bg] of marks) {
      const r = ratio(t[fg], t[bg]);
      assert.ok(r >= 3, `${fg} on ${bg} is ${r.toFixed(2)}:1 in ${theme}`);
    }
  });
}
