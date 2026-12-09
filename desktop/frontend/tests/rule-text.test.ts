import { test } from "node:test";
import assert from "node:assert/strict";
import { patternToText, textToPattern } from "../src/lib/rule-text.ts";

test("contains-rules read as plain words and round-trip", () => {
  assert.equal(patternToText("*auth-client*"), "auth-client");
  assert.equal(textToPattern("auth-client"), "*auth-client*");
  assert.equal(textToPattern(" vetpanel "), "*vetpanel*");
});

test("real patterns are kept as written", () => {
  assert.equal(patternToText("tap-*-auth-*"), "tap-*-auth-*");
  assert.equal(textToPattern("release/*"), "release/*");
  assert.equal(patternToText("**"), "**");
});
