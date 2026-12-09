export type Anchored = { startLine?: number; endLine?: number; code?: string };

/**
 * Finds where a comment's quoted code is now. Returns the comment unchanged
 * when its lines still hold that code (or it quotes nothing), the comment
 * moved to the nearest place the code appears, or null when the code is gone.
 */
export function reanchor<T extends Anchored>(text: string, c: T): T | null {
  const code = c.code?.replace(/\s+$/, "");
  if (!code || !c.startLine) return c;
  const lines = text.split("\n");
  const want = code.split("\n");
  const at = (start: number) => want.every((w, i) => (lines[start - 1 + i] ?? "").trimEnd() === w.trimEnd());
  if (at(c.startLine)) return c;
  let best = -1;
  for (let start = 1; start + want.length - 1 <= lines.length; start++) {
    if (at(start) && (best < 0 || Math.abs(start - c.startLine) < Math.abs(best - c.startLine))) best = start;
  }
  if (best < 0) return null;
  return { ...c, startLine: best, endLine: best + want.length - 1 };
}
