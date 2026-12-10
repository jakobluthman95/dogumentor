import { test } from "node:test";
import assert from "node:assert/strict";
import { groupReviews } from "../src/lib/review-groups.ts";

const r = (id: string, created: string, more: Record<string, unknown> = {}) =>
  ({ id, kind: "plan", decision: "changes", created, ...more }) as never;

test("plan rounds linked by previousId form one group based on the approved round", () => {
  const groups = groupReviews([
    r("p3", "2026-12-10T12:00:00Z", { previousId: "p2", decision: "approved" }),
    r("p2", "2026-12-10T11:00:00Z", { previousId: "p1" }),
    r("p1", "2026-12-10T10:00:00Z"),
  ]);
  assert.equal(groups.length, 1);
  assert.equal(groups[0].state, "approved");
  assert.equal(groups[0].base.id, "p3");
  assert.deepEqual(groups[0].rounds.map((x: { id: string }) => x.id), ["p1", "p2", "p3"]);
});

test("a plan still in progress is open and based on its latest round", () => {
  const [g] = groupReviews([
    r("a1", "2026-12-10T10:00:00Z", { decision: "approved" }),
    r("a2", "2026-12-10T11:00:00Z", { previousId: "a1", decision: "" }),
  ]);
  assert.equal(g.state, "open");
  assert.equal(g.base.id, "a2");
});

test("doc reviews group by file and groups sort newest first", () => {
  const groups = groupReviews([
    r("d1", "2026-12-09T10:00:00Z", { kind: "doc", rel: "x.md", decision: "changes" }),
    r("d2", "2026-12-10T10:00:00Z", { kind: "doc", rel: "x.md", decision: "approved" }),
    r("p", "2026-12-10T09:00:00Z", { decision: "dismissed" }),
  ]);
  assert.deepEqual(
    groups.map((g) => [g.key, g.state, g.rounds.length]),
    [
      ["doc:x.md", "approved", 2],
      ["plan:p", "dismissed", 1],
    ],
  );
});
