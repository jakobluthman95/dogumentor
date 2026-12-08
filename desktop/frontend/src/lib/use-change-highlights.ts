import { useLayoutEffect, useState, type RefObject } from "react";
import { blockElements, changedRanges, diffBlocks, rangeForText } from "@/lib/block-diff";

const supportsHighlights = typeof CSS !== "undefined" && "highlights" in CSS;

/**
 * Marks what changed in the rendered article compared with baseline (the
 * rendered HTML of an earlier version), and returns the changed elements in
 * document order, for navigation.
 */
export function useChangeHighlights(
  articleRef: RefObject<HTMLElement | null>,
  html: string,
  baseline: string | undefined,
  enabled: boolean,
): HTMLElement[] {
  const [changes, setChanges] = useState<HTMLElement[]>([]);

  useLayoutEffect(() => {
    const article = articleRef.current;
    if (!article || !baseline || !enabled) {
      setChanges([]);
      return;
    }
    const tpl = document.createElement("template");
    tpl.innerHTML = baseline;
    const oldRoot = document.createElement("div");
    oldRoot.append(tpl.content);
    const oldBlocks = blockElements(oldRoot);
    const newBlocks = blockElements(article);
    const diff = diffBlocks(
      oldBlocks.map((b) => b.textContent ?? ""),
      newBlocks.map((b) => b.textContent ?? ""),
    );

    const marked: HTMLElement[] = [];
    const inserted: HTMLElement[] = [];
    const ranges: Range[] = [];
    const removedBefore = new Map<number, HTMLElement[]>();

    for (const c of diff) {
      if (c.kind === "removed") {
        const list = removedBefore.get(c.before) ?? [];
        list.push(oldBlocks[c.oldIndex]);
        removedBefore.set(c.before, list);
        continue;
      }
      const el = newBlocks[c.newIndex];
      el.classList.add(c.kind === "added" ? "dgm-added-block" : "dgm-changed-block");
      marked.push(el);
      if (c.kind === "changed" && supportsHighlights) {
        const next = el.textContent ?? "";
        for (const [s, e] of changedRanges(oldBlocks[c.oldIndex].textContent ?? "", next)) {
          const r = rangeForText(el, s, e);
          if (r) ranges.push(r);
        }
      }
    }

    for (const [before, olds] of removedBefore) {
      const marker = removedMarker(olds);
      const anchor = newBlocks[before];
      const host = anchor ?? newBlocks[newBlocks.length - 1];
      if (!host) {
        article.append(marker);
      } else if (host.tagName === "LI" || host.tagName === "TR") {
        const container = host.closest("ul, ol, table") as HTMLElement;
        if (anchor) container.before(marker);
        else container.after(marker);
      } else if (anchor) {
        host.before(marker);
      } else {
        host.after(marker);
      }
      inserted.push(marker);
    }

    if (supportsHighlights) CSS.highlights.set("dgm-changed", new Highlight(...ranges));
    const all = [...marked, ...inserted].sort((a, b) =>
      a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1,
    );
    setChanges(all);

    return () => {
      for (const el of marked) el.classList.remove("dgm-added-block", "dgm-changed-block");
      for (const el of inserted) el.remove();
      if (supportsHighlights) CSS.highlights.delete("dgm-changed");
    };
  }, [articleRef, html, baseline, enabled]);

  return changes;
}

function removedMarker(olds: HTMLElement[]): HTMLElement {
  const details = document.createElement("details");
  details.className = "dgm-removed";
  details.dataset.dgmUi = "";
  const summary = document.createElement("summary");
  const first = (olds[0].textContent ?? "").replace(/\s+/g, " ").trim();
  const label = olds.length > 1 ? `Removed ${olds.length} passages: ` : "Removed: ";
  summary.textContent = label + (first.length > 80 ? first.slice(0, 80) + "…" : first);
  details.append(summary);
  const body = document.createElement("div");
  body.className = "dgm-removed-body";
  for (const old of olds) {
    const clone = old.cloneNode(true) as HTMLElement;
    if (clone.tagName === "LI") {
      const ul = document.createElement("ul");
      ul.append(clone);
      body.append(ul);
    } else if (clone.tagName === "TR") {
      const p = document.createElement("p");
      p.textContent = clone.textContent;
      body.append(p);
    } else {
      body.append(clone);
    }
  }
  details.append(body);
  return details;
}
