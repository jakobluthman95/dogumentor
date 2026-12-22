import { test } from "node:test";
import assert from "node:assert/strict";
import { applyOps, autosave, fitLabels, mergeElements, routeArrow, type El } from "../src/lib/board-ops.ts";

function el(id: string, extra: Partial<El> = {}): El {
  return { id, type: "rectangle", version: 1, versionNonce: 1, x: 0, y: 0, width: 100, height: 50, ...extra };
}

const deps = {
  convert: (s: Record<string, unknown>[]) =>
    s.map((x, i) => {
      const e = el((x.id as string) ?? `gen${i}`, { type: x.type as string, x: x.x as number, y: x.y as number });
      if (x.type === "arrow") {
        const start = (x.start as { id: string }).id;
        e.startBinding = { elementId: start };
      }
      if (x.type !== "arrow" && s.some((o) => o.type === "arrow" && (o.start as { id: string })?.id === x.id)) {
        e.boundElements = [{ id: "arr", type: "arrow" }];
      }
      return e;
    }),
  mermaid: async () => ({ elements: [{ type: "rectangle", id: "m1", x: 0, y: 0 }], files: { f: { id: "f" } } }),
};

test("delete marks elements, their bound text and bindings to them", async () => {
  const els = [
    el("a", { boundElements: [{ id: "t", type: "text" }] }),
    el("t", { type: "text", containerId: "a" }),
    el("r", { type: "arrow", startBinding: { elementId: "a" } }),
  ];
  const { elements } = await applyOps(els, [{ op: "delete", ids: ["a"] }], deps);
  assert.equal(elements.find((e) => e.id === "a")?.isDeleted, true);
  assert.equal(elements.find((e) => e.id === "t")?.isDeleted, true);
  assert.equal(elements.find((e) => e.id === "r")?.startBinding, null);
  assert.ok(elements.every((e) => e.version >= 1));
  assert.equal(elements.find((e) => e.id === "a")?.version, 2);
});

test("update sets shape props on the shape and text on its label", async () => {
  const els = [el("a", { boundElements: [{ id: "t", type: "text" }] }), el("t", { type: "text", containerId: "a", text: "old" })];
  const { elements } = await applyOps(els, [{ op: "update", ids: ["a"], set: { text: "new", backgroundColor: "#fff" } }], deps);
  const a = elements.find((e) => e.id === "a")!;
  const t = elements.find((e) => e.id === "t")!;
  assert.equal(a.backgroundColor, "#fff");
  assert.equal(a.text, undefined);
  assert.equal(t.text, "new");
  assert.equal(t.originalText, "new");
});

test("update of an unknown id is refused", async () => {
  await assert.rejects(applyOps([el("a")], [{ op: "update", ids: ["zz"], set: { x: 1 } }], deps), /no element zz/);
});

test("add binds arrows to elements already on the board", async () => {
  const { elements } = await applyOps(
    [el("a")],
    [{ op: "add", elements: [{ type: "arrow", id: "arr", start: { id: "a" }, end: { id: "b" } }, { type: "ellipse", id: "b" }] }],
    deps,
  );
  assert.deepEqual(
    elements.map((e) => e.id),
    ["a", "arr", "b"],
  );
  assert.deepEqual(elements[0].boundElements, [{ id: "arr", type: "arrow" }]);
  assert.equal(elements[0].version, 2);
});

test("add refuses ids that are taken", async () => {
  await assert.rejects(applyOps([el("a")], [{ op: "add", elements: [{ type: "rectangle", id: "a" }] }], deps), /already on the board/);
});

test("mermaid goes to the right of what's there, and replace_all clears first", async () => {
  const placed = await applyOps([el("a", { x: 0, width: 100 })], [{ op: "add", mermaid: "graph TD; A-->B" }], deps);
  assert.equal(placed.elements.find((e) => e.id === "m1")?.x, 200);
  assert.ok("f" in placed.files);
  const replaced = await applyOps([el("a")], [{ op: "replace_all", mermaid: "graph TD; A" }], deps);
  assert.equal(replaced.elements.find((e) => e.id === "a")?.isDeleted, true);
  assert.equal(replaced.elements.find((e) => e.id === "m1")?.x, 0);
});

test("merge keeps the newer version of each element from either side", () => {
  const local = [el("a", { version: 3, x: 1 }), el("mine", { version: 1 })];
  const remote = [el("a", { version: 2, x: 9 }), el("b", { version: 5 })];
  const out = mergeElements(local, remote);
  assert.deepEqual(
    out.map((e) => [e.id, e.x]),
    [
      ["a", 1],
      ["b", 0],
      ["mine", 0],
    ],
  );
  const newer = mergeElements(local, [el("a", { version: 4, x: 7 })]);
  assert.equal(newer.find((e) => e.id === "a")?.x, 7);
});

test("autosave waits for a pause, saves during long edits, and skips unchanged versions", () => {
  let t = 0;
  const timers: { at: number; fn: () => void; id: number }[] = [];
  let ids = 0;
  const clock = {
    now: () => t,
    set: (fn: () => void, ms: number) => {
      const id = ++ids;
      timers.push({ at: t + ms, fn, id });
      return id;
    },
    clear: (id: unknown) => {
      const i = timers.findIndex((x) => x.id === id);
      if (i >= 0) timers.splice(i, 1);
    },
  };
  const advance = (ms: number) => {
    const end = t + ms;
    for (;;) {
      timers.sort((a, b) => a.at - b.at);
      const next = timers[0];
      if (!next || next.at > end) break;
      timers.shift();
      t = next.at;
      next.fn();
    }
    t = end;
  };
  let saves = 0;
  const a = autosave(() => saves++, 1000, 5000, clock);
  a.seen(1);
  a.change(1);
  advance(2000);
  assert.equal(saves, 0, "an unchanged version isn't saved");
  a.change(2);
  advance(500);
  a.change(3);
  advance(999);
  assert.equal(saves, 0, "still drawing");
  advance(1);
  assert.equal(saves, 1, "saved after a pause");
  for (let v = 4; v < 30; v++) {
    a.change(v);
    advance(300);
  }
  assert.ok(saves >= 2 && saves <= 3, `saved every 5 s during a long stroke, got ${saves}`);
  a.change(100);
  a.flush();
  assert.equal(a.dirty(), false);
});

test("arrows between two shapes run from edge to edge", () => {
  const r = routeArrow({ x: 0, y: 0, width: 100, height: 50 }, { x: 300, y: 0, width: 100, height: 50 }, 8);
  assert.deepEqual([r.x, r.y], [108, 25]);
  assert.deepEqual(r.points[1], [184, 0]);
  const down = routeArrow({ x: 0, y: 0, width: 100, height: 50 }, { x: 0, y: 200, width: 100, height: 50 }, 0);
  assert.deepEqual([down.x, down.y, down.points[1][1]], [50, 50, 150]);
});

test("a label that outgrows its shape makes the shape bigger and stays centred", () => {
  const out = fitLabels([
    el("box", { width: 72, height: 48 }),
    el("t", { type: "text", containerId: "box", width: 60, height: 50, x: 6, y: -1 }),
  ]);
  const box = out.find((e) => e.id === "box")!;
  const t = out.find((e) => e.id === "t")!;
  assert.equal(box.width, 80);
  assert.equal(box.height, 70);
  assert.equal(t.x, box.x + 10);
  assert.equal(t.y, box.y + 10);
  const fine = fitLabels([el("b2", { width: 200, height: 100 }), el("t2", { type: "text", containerId: "b2", width: 50, height: 20, x: 75, y: 40 })]);
  assert.equal(fine[0].version, 1);
});
