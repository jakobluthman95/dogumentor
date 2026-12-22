export type El = {
  id: string;
  type: string;
  version: number;
  versionNonce: number;
  isDeleted?: boolean;
  updated?: number;
  x: number;
  y: number;
  width: number;
  height: number;
  containerId?: string | null;
  boundElements?: { id: string; type: string }[] | null;
  [k: string]: unknown;
};

export type Op = {
  op: string;
  elements?: Record<string, unknown>[] | null;
  mermaid?: string;
  x?: number | null;
  y?: number | null;
  ids?: string[] | null;
  set?: Record<string, unknown> | null;
};

export type Deps = {
  convert: (skeletons: Record<string, unknown>[]) => El[];
  mermaid: (src: string) => Promise<{ elements: Record<string, unknown>[]; files: Record<string, unknown> }>;
};

export type Applied = { elements: El[]; files: Record<string, unknown> };

function bump(e: El): El {
  return {
    ...e,
    version: (e.version ?? 0) + 1,
    versionNonce: Math.floor(Math.random() * 2 ** 31),
    updated: Date.now(),
  };
}

function live(els: El[]): El[] {
  return els.filter((e) => !e.isDeleted);
}

export function bounds(els: El[]): { minX: number; minY: number; maxX: number; maxY: number } | null {
  const xs = live(els);
  if (xs.length === 0) return null;
  let minX = Infinity,
    minY = Infinity,
    maxX = -Infinity,
    maxY = -Infinity;
  for (const e of xs) {
    minX = Math.min(minX, e.x, e.x + e.width);
    minY = Math.min(minY, e.y, e.y + e.height);
    maxX = Math.max(maxX, e.x, e.x + e.width);
    maxY = Math.max(maxY, e.y, e.y + e.height);
  }
  return { minX, minY, maxX, maxY };
}

function shift(els: El[], dx: number, dy: number): El[] {
  if (!dx && !dy) return els;
  return els.map((e) => ({ ...e, x: e.x + dx, y: e.y + dy }));
}

function deleteIds(els: El[], ids: Set<string>): El[] {
  const gone = new Set(ids);
  for (const e of els) {
    if (gone.has(e.id)) for (const b of e.boundElements ?? []) if (b.type === "text") gone.add(b.id);
  }
  for (const e of els) if (e.containerId && gone.has(e.containerId)) gone.add(e.id);
  return els.map((e) => {
    if (gone.has(e.id) && !e.isDeleted) return { ...bump(e), isDeleted: true };
    if (e.boundElements?.some((b) => gone.has(b.id))) {
      return { ...bump(e), boundElements: e.boundElements.filter((b) => !gone.has(b.id)) };
    }
    for (const k of ["startBinding", "endBinding"] as const) {
      const b = e[k] as { elementId?: string } | null | undefined;
      if (b?.elementId && gone.has(b.elementId)) return { ...bump(e), [k]: null };
    }
    return e;
  });
}

const textProps = new Set(["text", "fontSize", "fontFamily", "textAlign", "verticalAlign"]);

function update(els: El[], ids: string[], set: Record<string, unknown>): El[] {
  const want = new Set(ids);
  const missing = ids.filter((id) => !els.some((e) => e.id === id && !e.isDeleted));
  if (missing.length) throw new Error(`no element ${missing.join(", ")} on the board (read_board lists the ids)`);
  const textFor = new Map<string, string>();
  for (const e of els) {
    if (!want.has(e.id)) continue;
    const t = e.boundElements?.find((b) => b.type === "text");
    if (t) textFor.set(t.id, e.id);
  }
  const shape: Record<string, unknown> = {};
  const text: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(set)) {
    if (k === "id" || k === "type" || k === "version" || k === "versionNonce") continue;
    (textProps.has(k) ? text : shape)[k] = v;
  }
  if ("text" in text) text.originalText = text.text;
  return els.map((e) => {
    if (want.has(e.id)) {
      const props = e.type === "text" ? { ...shape, ...text } : shape;
      return { ...bump(e), ...props };
    }
    if (textFor.has(e.id) && Object.keys(text).length) return { ...bump(e), ...text };
    return e;
  });
}

// Arrows in new skeletons may point at elements already on the board. The
// converter only binds within what it's given, so those elements go in as
// stand-ins and their new bindings are copied back.
function withStandIns(skeletons: Record<string, unknown>[], els: El[]): { input: Record<string, unknown>[]; standIns: Set<string> } {
  const given = new Set(skeletons.map((s) => s.id).filter((id): id is string => typeof id === "string"));
  const standIns = new Set<string>();
  for (const s of skeletons) {
    for (const k of ["start", "end"]) {
      const ref = s[k] as { id?: string } | undefined;
      if (ref?.id && !given.has(ref.id) && els.some((e) => e.id === ref.id && !e.isDeleted)) standIns.add(ref.id);
    }
  }
  const input = [
    ...els
      .filter((e) => standIns.has(e.id))
      .map((e) => ({ type: e.type, id: e.id, x: e.x, y: e.y, width: e.width, height: e.height })),
    ...skeletons,
  ];
  return { input, standIns };
}

function addConverted(els: El[], converted: El[], standIns: Set<string>): El[] {
  const fresh = converted.filter((e) => !standIns.has(e.id));
  const taken = new Set(els.map((e) => e.id));
  const clash = fresh.filter((e) => taken.has(e.id)).map((e) => e.id);
  if (clash.length) throw new Error(`id ${clash.join(", ")} is already on the board; use update for it, or another id`);
  const out = els.map((e) => {
    if (!standIns.has(e.id)) return e;
    const stand = converted.find((c) => c.id === e.id);
    const extra = (stand?.boundElements ?? []).filter((b) => !(e.boundElements ?? []).some((x) => x.id === b.id));
    return extra.length ? { ...bump(e), boundElements: [...(e.boundElements ?? []), ...extra] } : e;
  });
  return [...out, ...fresh];
}

type Box = { x: number; y: number; width: number; height: number };

function boxOf(v: Record<string, unknown> | El | undefined): Box | null {
  if (!v) return null;
  const { x, y, width, height } = v as Record<string, unknown>;
  if ([x, y, width, height].some((n) => typeof n !== "number")) return null;
  return { x: x as number, y: y as number, width: width as number, height: height as number };
}

function edge(b: Box, dx: number, dy: number): [number, number] {
  const cx = b.x + b.width / 2;
  const cy = b.y + b.height / 2;
  const tx = dx ? b.width / 2 / Math.abs(dx) : Infinity;
  const ty = dy ? b.height / 2 / Math.abs(dy) : Infinity;
  const t = Math.min(tx, ty);
  return [cx + dx * t, cy + dy * t];
}

// routeArrow points an arrow from the edge of one box to the edge of the
// other, since the converter binds arrows but doesn't move them.
export function routeArrow(a: Box, b: Box, gap = 8): { x: number; y: number; width: number; height: number; points: [number, number][] } {
  const dx = b.x + b.width / 2 - (a.x + a.width / 2);
  const dy = b.y + b.height / 2 - (a.y + a.height / 2);
  const len = Math.hypot(dx, dy) || 1;
  const [sx, sy] = edge(a, dx, dy);
  const [ex, ey] = edge(b, -dx, -dy);
  const ux = (dx / len) * gap;
  const uy = (dy / len) * gap;
  const x = sx + ux;
  const y = sy + uy;
  const px = ex - ux - x;
  const py = ey - uy - y;
  return { x, y, width: Math.abs(px), height: Math.abs(py), points: [[0, 0], [px, py]] };
}

function normalizeSkeletons(skeletons: Record<string, unknown>[], els: El[]): Record<string, unknown>[] {
  const out = skeletons.map((s) => {
    const o: Record<string, unknown> = { x: 0, y: 0, ...s };
    if (typeof o.label === "string") o.label = { text: o.label };
    if ((o.type === "rectangle" || o.type === "ellipse" || o.type === "diamond") && o.width == null) {
      o.width = 160;
      o.height ??= 80;
    }
    return o;
  });
  const find = (id: unknown) =>
    typeof id !== "string"
      ? null
      : boxOf(out.find((o) => o.id === id && o.type !== "arrow" && o.type !== "line")) ?? boxOf(els.find((e) => e.id === id && !e.isDeleted));
  for (const o of out) {
    if ((o.type !== "arrow" && o.type !== "line") || o.points) continue;
    const a = find((o.start as { id?: string } | undefined)?.id);
    const b = find((o.end as { id?: string } | undefined)?.id);
    if (a && b) Object.assign(o, routeArrow(a, b));
  }
  return out;
}

// fitLabels grows shapes whose label no longer fits, and centres the label.
export function fitLabels(els: El[], pad = 10): El[] {
  const texts = new Map(els.filter((e) => e.type === "text" && e.containerId && !e.isDeleted).map((t) => [t.containerId as string, t]));
  const moved = new Map<string, El>();
  const out = els.map((e) => {
    const t = texts.get(e.id);
    if (!t || e.isDeleted) return e;
    const width = Math.max(e.width, t.width + pad * 2);
    const height = Math.max(e.height, t.height + pad * 2);
    let next = e;
    if (width !== e.width || height !== e.height) {
      next = { ...bump(e), width, height, x: e.x - (width - e.width) / 2 };
    }
    const tx = next.x + (next.width - t.width) / 2;
    const ty = next.y + (next.height - t.height) / 2;
    if (Math.abs(tx - t.x) > 0.5 || Math.abs(ty - t.y) > 0.5) moved.set(t.id, { ...bump(t), x: tx, y: ty });
    return next;
  });
  return out.map((e) => moved.get(e.id) ?? e);
}

export async function applyOps(elements: El[], ops: Op[], deps: Deps): Promise<Applied> {
  let els = elements;
  const files: Record<string, unknown> = {};
  for (const op of ops) {
    switch (op.op) {
      case "delete":
        els = deleteIds(els, new Set(op.ids ?? []));
        break;
      case "update":
        els = update(els, op.ids ?? [], op.set ?? {});
        break;
      case "replace_all":
      case "add": {
        if (op.op === "replace_all") els = deleteIds(els, new Set(live(els).map((e) => e.id)));
        if (op.mermaid) {
          const m = await deps.mermaid(op.mermaid);
          let converted = deps.convert(m.elements);
          const b = bounds(converted);
          const at = bounds(els);
          const x = op.x ?? (at ? at.maxX + 100 : 0);
          const y = op.y ?? (at ? at.minY : 0);
          if (b) converted = shift(converted, x - b.minX, y - b.minY);
          els = addConverted(els, converted, new Set());
          Object.assign(files, m.files);
        }
        if (op.elements?.length) {
          const { input, standIns } = withStandIns(normalizeSkeletons(op.elements, els), els);
          els = addConverted(els, deps.convert(input), standIns);
        }
        break;
      }
      default:
        throw new Error(`unknown op ${op.op}`);
    }
  }
  return { elements: els, files };
}

// mergeElements takes in a version of the board saved elsewhere: for each
// element the higher version wins, so neither side's edits are lost.
export function mergeElements(local: El[], remote: El[]): El[] {
  const byId = new Map(local.map((e) => [e.id, e]));
  const seen = new Set<string>();
  const out: El[] = [];
  for (const r of remote) {
    seen.add(r.id);
    const l = byId.get(r.id);
    out.push(!l || r.version > l.version ? r : l);
  }
  for (const l of local) if (!seen.has(l.id)) out.push(l);
  return out;
}

export type Clock = {
  now: () => number;
  set: (fn: () => void, ms: number) => unknown;
  clear: (t: unknown) => void;
};

// Autosave runs save once changes stop for idle ms, and at least every
// maxWait ms while they go on. It ignores changes that don't change version.
export function autosave(save: () => void, idle = 1000, maxWait = 5000, clock?: Clock) {
  const c: Clock = clock ?? {
    now: () => Date.now(),
    set: (fn, ms) => setTimeout(fn, ms),
    clear: (t) => clearTimeout(t as ReturnType<typeof setTimeout>),
  };
  let saved: number | null = null;
  let pending: number | null = null;
  let first = 0;
  let timer: unknown = null;
  const run = () => {
    timer = null;
    if (pending === null) return;
    saved = pending;
    pending = null;
    save();
  };
  return {
    seen(version: number) {
      saved = version;
      pending = null;
    },
    change(version: number) {
      if (version === saved || version === pending) return;
      if (pending === null) first = c.now();
      pending = version;
      if (timer !== null) c.clear(timer);
      const wait = Math.max(0, Math.min(idle, first + maxWait - c.now()));
      timer = c.set(run, wait);
    },
    flush() {
      if (timer !== null) c.clear(timer);
      run();
    },
    dirty: () => pending !== null,
  };
}
