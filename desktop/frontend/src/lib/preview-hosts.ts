import { CodeReviewService } from "@/lib/api";

const holds = new Map<string, number>();
const timers = new Map<string, ReturnType<typeof setTimeout>>();
const closing = new Map<string, Promise<void>>();
const grace = 3000;

// holdHosts keeps root's preview servers running until the returned release
// is called. Once nothing holds them for a moment, they're stopped.
export function holdHosts(root: string): () => void {
  holds.set(root, (holds.get(root) ?? 0) + 1);
  const t = timers.get(root);
  if (t) {
    clearTimeout(t);
    timers.delete(root);
  }
  let released = false;
  return () => {
    if (released) return;
    released = true;
    const n = (holds.get(root) ?? 1) - 1;
    if (n > 0) {
      holds.set(root, n);
      return;
    }
    holds.delete(root);
    timers.set(
      root,
      setTimeout(() => {
        timers.delete(root);
        if (holds.has(root)) return;
        const p = Promise.resolve(CodeReviewService.ClosePreviews(root))
          .catch(() => {})
          .finally(() => closing.delete(root));
        closing.set(root, p);
      }, grace),
    );
  };
}

// hostsSettled waits for a stop of root's servers that's under way, so a new
// preview doesn't reuse a server that's about to go.
export function hostsSettled(root: string): Promise<void> {
  return closing.get(root) ?? Promise.resolve();
}
