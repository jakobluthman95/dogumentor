import type { Shape } from "../components/preview-props";

export type InputPath = (string | number)[];
export type ChoiceValue = string | number | boolean | null | undefined;
export type RenderOutcome = "renders" | "blank" | "error" | "unknown";
export const choiceKey = (path: InputPath, value: ChoiceValue) => JSON.stringify([path, value === undefined ? [] : [value]]);

export function inputChoices(shape: Shape, value: unknown, path: InputPath): { path: InputPath; value: ChoiceValue }[] {
  const options: ChoiceValue[] | undefined = shape.kind === "boolean" ? [true, false] : shape.kind === "enum" ? [...(shape.options ?? [])] : undefined;
  if (options) {
    if (shape.nullable) options.push(null);
    if (shape.optional) options.push(undefined);
    return options.map((value) => ({ path, value }));
  }
  const item = shape.of;
  if (shape.kind === "array" && item && Array.isArray(value)) {
    return value.flatMap((entry, index) => inputChoices(item, entry, [...path, index]));
  }
  if (!value || typeof value !== "object" || Array.isArray(value)) return [];
  const values = value as Record<string, unknown>;
  if (shape.kind === "object") {
    return (shape.fields ?? []).flatMap((field) => inputChoices({ ...field.shape, optional: field.optional }, values[field.name], [...path, field.name]));
  }
  const entry = shape.value;
  if (shape.kind === "record" && entry) {
    const entries = shape.keys ? shape.keys.map((key) => [key, values[key]] as const) : Object.entries(values);
    return entries.flatMap(([key, value]) => inputChoices({ ...entry, optional: !!shape.keys }, value, [...path, key]));
  }
  return [];
}

export function withInputChoice(values: Record<string, unknown>, path: InputPath, choice: ChoiceValue): Record<string, unknown> {
  function update(container: unknown, index: number): unknown {
    if (index === path.length) return choice;
    const key = path[index];
    if (Array.isArray(container)) {
      return container.map((item, position) => position === key ? update(item, index + 1) : item);
    }
    const object = (container ?? {}) as Record<string, unknown>;
    return { ...object, [key]: update(object[key], index + 1) };
  }
  return update(values, 0) as Record<string, unknown>;
}

const routeParam = /^:([a-zA-Z_][\w-]*)(\?)?$/;

export function routeFields(pattern: string) {
  return pattern.split("/").flatMap((segment) => {
    const match = routeParam.exec(segment);
    return match ? [{ name: match[1], optional: !!match[2] }] : [];
  });
}

export function dynamicRoutes(routes: string[]) {
  return routes.filter((route) => routeFields(route).length > 0
    && route.split("/").every((segment) => !segment.includes(":") || routeParam.test(segment)));
}

export function resolveRoute(pattern: string, values: Record<string, string>) {
  const invalid = routeFields(pattern).some(({ name, optional }) => {
    const value = values[name]?.trim();
    return !value ? !optional : value === "." || value === "..";
  });
  if (invalid) return undefined;
  return pattern.split("/").flatMap((segment) => {
    const match = routeParam.exec(segment);
    if (!match) return [segment];
    const value = values[match[1]]?.trim();
    return value ? [encodeURIComponent(value)] : [];
  }).join("/") || "/";
}

export function clearGeneratedEnumChoices(shape: Shape, sample: unknown): unknown {
  if (shape.kind === "enum" && (shape.options?.length ?? 0) > 1) return undefined;
  const itemShape = shape.of;
  if (shape.kind === "array" && itemShape && Array.isArray(sample)) {
    return sample.map((item) => clearGeneratedEnumChoices(itemShape, item));
  }
  if (!sample || typeof sample !== "object" || Array.isArray(sample)) return sample;
  if (shape.kind === "object") {
    const values = { ...sample } as Record<string, unknown>;
    for (const field of shape.fields ?? []) {
      if (!Object.hasOwn(values, field.name)) continue;
      const value = clearGeneratedEnumChoices(field.shape, values[field.name]);
      if (value === undefined) delete values[field.name];
      else values[field.name] = value;
    }
    return values;
  }
  const entryShape = shape.value;
  if (shape.kind === "record" && entryShape) {
    return Object.fromEntries(Object.entries(sample).map(([key, value]) => [key, clearGeneratedEnumChoices(entryShape, value)]));
  }
  return sample;
}

export function missingFields(shape: Shape, value: unknown, path: string): string[] {
  if (shape.kind === "unknown" || shape.kind === "function" || shape.kind === "undefined") return [];
  if (value === null && shape.nullable) return [];
  if (shape.kind === "object") {
    const valid = value !== null && typeof value === "object" && !Array.isArray(value);
    const object = valid ? value as Record<string, unknown> : {};
    const missing = (shape.fields ?? []).flatMap((field) => field.optional && object[field.name] === undefined
      ? [] : missingFields(field.shape, object[field.name], `${path}.${field.name}`));
    return missing.length || valid ? missing : [path];
  }
  if (shape.kind === "enum") return shape.options?.some((option) => option === value) ? [] : [path];
  if (shape.kind === "number") return typeof value === "number" && Number.isFinite(value) ? [] : [path];
  if (shape.kind === "boolean" || shape.kind === "string") return typeof value === shape.kind ? [] : [path];
  if (shape.kind === "array" && !Array.isArray(value)) return [path];
  if (shape.kind === "record" && (!value || typeof value !== "object" || Array.isArray(value))) return [path];
  const itemShape = shape.of;
  if (shape.kind === "array" && Array.isArray(value) && itemShape) {
    return value.flatMap((item, index) => missingFields(itemShape, item, `${path}[${index}]`));
  }
  const entryShape = shape.value;
  if (shape.kind === "record" && value && typeof value === "object" && entryShape) {
    return Object.entries(value).flatMap(([name, item]) => missingFields(entryShape, item, `${path}.${name}`));
  }
  return value === undefined || (value === null && shape.kind !== "null") ? [path] : [];
}
