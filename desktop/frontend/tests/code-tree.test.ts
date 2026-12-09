import { test } from "node:test";
import assert from "node:assert/strict";
import { codeTree } from "../src/lib/code-tree.ts";

test("single-child folders merge into one row", () => {
  const tree = codeTree([
    "apps/web-app/app/pages/booking/select-slot.vue",
    "apps/web-app/translations/da.json",
    "apps/web-app/translations/de.json",
    "packages/vue-ui/src/Icon.vue",
  ]);
  assert.deepEqual(
    tree.map((n) => n.name),
    ["apps/web-app", "packages/vue-ui/src"],
  );
  const web = tree[0];
  assert.deepEqual(
    web.children!.map((n) => n.name),
    ["app/pages/booking", "translations"],
  );
  assert.equal(web.children![0].children![0].path, "apps/web-app/app/pages/booking/select-slot.vue");
});
