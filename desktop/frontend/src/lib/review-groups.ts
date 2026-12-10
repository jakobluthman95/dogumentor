import type { Review } from "@/lib/api";

export type ReviewGroup = {
  key: string;
  kind: "plan" | "doc";
  rounds: Review[];
  base: Review;
  latest: Review;
  state: "open" | "approved" | "dismissed";
};

const time = (r: Review) => Date.parse(String(r.created)) || 0;

function roundRoot(r: Review, byId: Map<string, Review>): string {
  const seen = new Set<string>();
  let cur = r;
  while (cur.previousId && byId.has(cur.previousId) && !seen.has(cur.id)) {
    seen.add(cur.id);
    cur = byId.get(cur.previousId)!;
  }
  return cur.id;
}

export function groupReviews(reviews: Review[]): ReviewGroup[] {
  const byId = new Map(reviews.map((r) => [r.id, r]));
  const groups = new Map<string, Review[]>();
  for (const r of reviews) {
    const key = r.kind === "doc" ? `doc:${r.rel}` : `plan:${roundRoot(r, byId)}`;
    groups.set(key, [...(groups.get(key) ?? []), r]);
  }
  const out: ReviewGroup[] = [];
  for (const [key, list] of groups) {
    const rounds = [...list].sort((a, b) => time(a) - time(b));
    const latest = rounds[rounds.length - 1];
    const state =
      latest.decision === "approved" ? "approved" : latest.decision === "dismissed" ? "dismissed" : "open";
    const approved = [...rounds].reverse().find((r) => r.decision === "approved");
    out.push({
      key,
      kind: latest.kind === "doc" ? "doc" : "plan",
      rounds,
      base: state === "open" ? latest : (approved ?? latest),
      latest,
      state,
    });
  }
  return out.sort((a, b) => time(b.latest) - time(a.latest));
}
