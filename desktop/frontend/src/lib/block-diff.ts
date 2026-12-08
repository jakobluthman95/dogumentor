export type BlockChange =
  | { kind: "changed"; oldIndex: number; newIndex: number }
  | { kind: "added"; newIndex: number }
  | { kind: "removed"; oldIndex: number; before: number };

type Op = { kind: "equal" | "delete" | "insert"; a: number; b: number };

const MAX_CELLS = 4_000_000;

/** Longest-common-subsequence diff of two sequences. */
export function diffSequences<T>(a: T[], b: T[], eq: (x: T, y: T) => boolean = (x, y) => x === y): Op[] | null {
  const n = a.length;
  const m = b.length;
  if (n * m > MAX_CELLS) return null;
  const lcs = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1));
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      lcs[i][j] = eq(a[i], b[j]) ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
    }
  }
  const ops: Op[] = [];
  let i = 0;
  let j = 0;
  while (i < n && j < m) {
    if (eq(a[i], b[j])) {
      ops.push({ kind: "equal", a: i++, b: j++ });
    } else if (lcs[i + 1][j] >= lcs[i][j + 1]) {
      ops.push({ kind: "delete", a: i++, b: j });
    } else {
      ops.push({ kind: "insert", a: i, b: j++ });
    }
  }
  while (i < n) ops.push({ kind: "delete", a: i++, b: j });
  while (j < m) ops.push({ kind: "insert", a: i, b: j++ });
  return ops;
}

/**
 * Matches old blocks to new ones by text. A run of deleted blocks followed by
 * inserted ones pairs up as "changed"; the rest are added or removed.
 */
export function diffBlocks(oldTexts: string[], newTexts: string[]): BlockChange[] {
  const norm = (s: string) => s.replace(/\s+/g, " ").trim();
  const a = oldTexts.map(norm);
  const b = newTexts.map(norm);
  const ops = diffSequences(a, b);
  if (!ops) return b.map((_, newIndex) => ({ kind: "added" as const, newIndex }));
  const out: BlockChange[] = [];
  let k = 0;
  while (k < ops.length) {
    if (ops[k].kind === "equal") {
      k++;
      continue;
    }
    const dels: Op[] = [];
    const ins: Op[] = [];
    while (k < ops.length && ops[k].kind !== "equal") {
      (ops[k].kind === "delete" ? dels : ins).push(ops[k]);
      k++;
    }
    const pairs = Math.min(dels.length, ins.length);
    for (let p = 0; p < pairs; p++) out.push({ kind: "changed", oldIndex: dels[p].a, newIndex: ins[p].b });
    for (let p = pairs; p < ins.length; p++) out.push({ kind: "added", newIndex: ins[p].b });
    const before = ins.length > 0 ? ins[ins.length - 1].b + 1 : (dels[0]?.b ?? b.length);
    for (let p = pairs; p < dels.length; p++) out.push({ kind: "removed", oldIndex: dels[p].a, before });
  }
  return out;
}

/** Character ranges in `next` that aren't in `prev`, at word level. */
export function changedRanges(prev: string, next: string): [number, number][] {
  const tokenize = (s: string) => s.match(/\s+|[\p{L}\p{N}_]+|[^\s\p{L}\p{N}_]/gu) ?? [];
  const a = tokenize(prev);
  const b = tokenize(next);
  const ops = diffSequences(a, b);
  if (!ops) return next.trim() ? [[0, next.length]] : [];
  const offsets: number[] = [];
  let pos = 0;
  for (const t of b) {
    offsets.push(pos);
    pos += t.length;
  }
  const ranges: [number, number][] = [];
  for (const op of ops) {
    if (op.kind !== "insert" || /^\s+$/.test(b[op.b])) continue;
    const start = offsets[op.b];
    const end = start + b[op.b].length;
    const last = ranges[ranges.length - 1];
    if (last && /^\s*$/.test(next.slice(last[1], start))) last[1] = end;
    else ranges.push([start, end]);
  }
  return ranges;
}

/** The blocks a rendered doc is compared by. */
export function blockElements(root: Element): HTMLElement[] {
  const out: HTMLElement[] = [];
  for (const child of Array.from(root.children) as HTMLElement[]) {
    if (child.dataset.dgmUi !== undefined) continue;
    const tag = child.tagName;
    if (tag === "UL" || tag === "OL") {
      out.push(...(Array.from(child.children) as HTMLElement[]).filter((c) => c.tagName === "LI"));
    } else if (tag === "TABLE") {
      out.push(...Array.from(child.querySelectorAll("tr")));
    } else {
      out.push(child);
    }
  }
  return out;
}

/** A DOM range for characters [start, end) of an element's text. */
export function rangeForText(el: Element, start: number, end: number): Range | null {
  const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  let pos = 0;
  const range = document.createRange();
  let started = false;
  for (let node = walker.nextNode() as Text | null; node; node = walker.nextNode() as Text | null) {
    const len = node.data.length;
    if (!started && start < pos + len) {
      range.setStart(node, start - pos);
      started = true;
    }
    if (started && end <= pos + len) {
      range.setEnd(node, end - pos);
      return range;
    }
    pos += len;
  }
  return null;
}
