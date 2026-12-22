import assert from "node:assert/strict";
import { test } from "node:test";
import { clearGeneratedEnumChoices, dynamicRoutes, inputChoices, missingFields, resolveRoute, withInputChoice } from "../src/lib/preview-inputs.ts";
import type { Shape } from "../src/components/preview-props.tsx";

test("asks only for incomplete fields of required objects", () => {
  const user: Shape = {
    kind: "object",
    fields: [
      { name: "name", optional: false, shape: { kind: "string" } },
      { name: "role", optional: false, shape: { kind: "enum", options: ["admin", "member"] } },
      { name: "active", optional: false, shape: { kind: "boolean" } },
      { name: "nickname", optional: true, shape: { kind: "string" } },
    ],
  };
  assert.deepEqual(missingFields(user, { role: "owner", active: false }, "user"), ["user.name", "user.role"]);
  assert.deepEqual(missingFields(user, { name: "Ada", role: "member", active: false }, "user"), []);
});

test("fills required route parameters and encodes each as a single segment", () => {
  const route = "/:region/foo/bar";
  assert.deepEqual(dynamicRoutes(["/", route, "/:catchAll(.*)*"]), [route]);
  assert.equal(resolveRoute(route, {}), undefined);
  assert.equal(resolveRoute(route, { region: "eu-west" }), "/eu-west/foo/bar");
  assert.equal(resolveRoute(route, { region: "eu/west" }), "/eu%2Fwest/foo/bar");
  assert.equal(resolveRoute(route, { region: ".." }), undefined);
  assert.equal(resolveRoute("/:region?/foo/bar", {}), "/foo/bar");
});

test("leaves generated enum choices unset in preview recovery", () => {
  const role: Shape = { kind: "enum", options: ["guest", "member", "admin"] };
  const user: Shape = {
    kind: "object",
    fields: [
      { name: "name", optional: false, shape: { kind: "string" } },
      { name: "role", optional: false, shape: role },
      { name: "groups", optional: false, shape: { kind: "array", of: role } },
      { name: "kind", optional: false, shape: { kind: "enum", options: ["user"] } },
    ],
  };
  const original = { name: "Sample text", role: "guest", groups: ["guest"], kind: "user" };
  const draft = clearGeneratedEnumChoices(user, original);
  assert.deepEqual(draft, { name: "Sample text", groups: [undefined], kind: "user" });
  assert.deepEqual(missingFields(user, draft, "user"), ["user.role", "user.groups[0]"]);
  assert.equal(original.role, "guest");
  assert.equal(clearGeneratedEnumChoices(role, "guest"), undefined);
});

test("isolates nested enum choices and boolean flags for rendering checks", () => {
  const shape: Shape = {
    kind: "object",
    fields: [
      { name: "role", optional: false, shape: { kind: "enum", options: ["guest", "member"] } },
      { name: "visible", optional: true, shape: { kind: "boolean" } },
    ],
  };
  const inputs = { user: { role: "guest", visible: false }, theme: "dark" };
  const choices = inputChoices(shape, inputs.user, ["user"]);
  assert.deepEqual(choices, [
    { path: ["user", "role"], value: "guest" },
    { path: ["user", "role"], value: "member" },
    { path: ["user", "visible"], value: true },
    { path: ["user", "visible"], value: false },
    { path: ["user", "visible"], value: undefined },
  ]);
  assert.deepEqual(withInputChoice(inputs, choices[1].path, choices[1].value), { user: { role: "member", visible: false }, theme: "dark" });
  assert.equal(inputs.user.role, "guest");
  assert.deepEqual(withInputChoice({ roles: ["guest", "guest"] }, ["roles", 1], "member"), { roles: ["guest", "member"] });
});
