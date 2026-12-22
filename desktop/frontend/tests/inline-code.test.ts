import { test } from "node:test";
import assert from "node:assert/strict";
import { splitCode } from "../src/lib/inline-code.ts";

const codes = (s: string) => splitCode(s).filter((p) => p.code).map((p) => p.text);

test("splits code from text", () => {
  assert.deepEqual(splitCode("Use `a` or `b.c()`."), [
    { text: "Use ", code: false },
    { text: "a", code: true },
    { text: " or ", code: false },
    { text: "b.c()", code: true },
    { text: ".", code: false },
  ]);
  assert.deepEqual(codes("``a `b` c``"), ["a `b` c"]);
});

test("leaves unmatched backticks and plain text alone", () => {
  for (const s of ["", "plain", "one ` tick", "over `two\nlines`"])
    assert.equal(splitCode(s).map((p) => p.text).join(""), s);
  assert.deepEqual(codes("one ` tick"), []);
});
