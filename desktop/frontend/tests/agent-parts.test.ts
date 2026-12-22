import { test } from "node:test";
import assert from "node:assert/strict";
import { describePart, needsAction } from "../src/lib/agent-parts.ts";

const connected = { instructions: "ok", tools: "ok", planHook: "ok", delivery: "ok" };

test("a fully connected agent needs nothing", () => {
  assert.equal(needsAction(connected), false);
});

test("missing parts, outdated skills and plans still in the agent need action", () => {
  assert.equal(needsAction({ ...connected, instructions: "missing" }), true);
  assert.equal(needsAction({ ...connected, instructions: "update" }), true);
  assert.equal(needsAction({ ...connected, planHook: "pending" }), true);
  assert.equal(needsAction({ ...connected, delivery: "update" }), true);
});

test("features an agent doesn't have don't count as missing", () => {
  assert.equal(needsAction({ ...connected, planHook: "none", delivery: "notes" }), false);
  assert.equal(needsAction({ ...connected, planHook: "other" }), false);
  assert.equal(needsAction({ ...connected, delivery: "approve" }), false);
});

test("every state is described in plain words, never naming one agent", () => {
  for (const [part, states] of Object.entries({
    instructions: ["ok", "missing", "update", "manual"],
    tools: ["ok", "missing", "update", "manual"],
    planHook: ["ok", "pending", "missing", "other", "none"],
    delivery: ["ok", "missing", "update", "approve", "notes"],
  })) {
    for (const s of states) {
      const d = describePart(part, s);
      assert.ok(d.text.length > 10, `${part}/${s}`);
      assert.doesNotMatch(d.text, /claude|cursor|codex|gemini/i, `${part}/${s}`);
    }
  }
  assert.equal(describePart("planHook", "ok").tone, "ok");
  assert.equal(describePart("planHook", "other").tone, "warn");
});
