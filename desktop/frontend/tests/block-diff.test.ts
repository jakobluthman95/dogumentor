import { test } from "node:test";
import assert from "node:assert/strict";
import { changedRanges, diffBlocks } from "../src/lib/block-diff.ts";

test("unchanged blocks produce no changes", () => {
  assert.deepEqual(diffBlocks(["a", "b"], ["a", "b"]), []);
});

test("an edited block pairs up as changed", () => {
  assert.deepEqual(diffBlocks(["Intro", "Step one", "Outro"], ["Intro", "Step one, revised", "Outro"]), [
    { kind: "changed", oldIndex: 1, newIndex: 1 },
  ]);
});

test("added and removed blocks", () => {
  const got = diffBlocks(["A", "B", "C"], ["A", "C", "D"]);
  assert.deepEqual(got, [
    { kind: "removed", oldIndex: 1, before: 1 },
    { kind: "added", newIndex: 2 },
  ]);
});

test("whitespace-only differences are ignored", () => {
  assert.deepEqual(diffBlocks(["a  b\n c"], ["a b c"]), []);
});

test("a moved block shows as removed and added", () => {
  const got = diffBlocks(["A", "B", "C"], ["B", "C", "A"]);
  assert.equal(got.filter((c) => c.kind === "removed").length, 1);
  assert.equal(got.filter((c) => c.kind === "added").length, 1);
});

test("word ranges cover only the new words", () => {
  const next = "Run the migration first, then deploy";
  const ranges = changedRanges("Run the thing first", next);
  const words = ranges.map(([s, e]) => next.slice(s, e));
  assert.deepEqual(words, ["migration", ", then deploy"]);
});

test("no ranges for identical text", () => {
  assert.deepEqual(changedRanges("same text", "same text"), []);
});
