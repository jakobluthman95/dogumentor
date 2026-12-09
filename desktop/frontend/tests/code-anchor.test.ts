import { test } from "node:test";
import assert from "node:assert/strict";
import { reanchor } from "../src/lib/code-anchor.ts";

const text = ["a", "b", "<input />", "c", "<input />", "d"].join("\n");

test("a comment whose lines still hold its code stays put", () => {
  const c = { startLine: 3, endLine: 3, code: "<input />" };
  assert.equal(reanchor(text, c), c);
});

test("a comment follows its code when lines were added above", () => {
  const moved = ["new", "new", ...text.split("\n")].join("\n");
  assert.deepEqual(reanchor(moved, { startLine: 3, endLine: 3, code: "<input />" }), {
    startLine: 5,
    endLine: 5,
    code: "<input />",
  });
});

test("with several matches the nearest one wins", () => {
  const long = ["a", "b", "<input />", "c", "d", "e", "f", "g", "h", "<input />"];
  const shifted = ["x", ...long].join("\n");
  assert.equal(reanchor(shifted, { startLine: 10, endLine: 10, code: "<input />" })?.startLine, 11);
});

test("a multi-line quote moves as a block", () => {
  const c = { startLine: 2, endLine: 3, code: "b\n<input />" };
  const moved = ["top", ...text.split("\n")].join("\n");
  assert.deepEqual(reanchor(moved, c), { ...c, startLine: 3, endLine: 4 });
});

test("a comment whose code is gone returns null", () => {
  assert.equal(reanchor("x\ny", { startLine: 1, endLine: 1, code: "<input />" }), null);
});

test("comments without quoted code are left alone", () => {
  const c = { startLine: 9, endLine: 9 };
  assert.equal(reanchor("x", c), c);
});
