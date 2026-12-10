import { useEffect, useLayoutEffect, useRef, useState, type MouseEvent } from "react";
import { ChevronDown, ChevronUp, MessageSquarePlus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Toggle } from "@/components/ui/toggle";
import type { Attachment, Comment } from "@/lib/api";
import { CommentEditor } from "@/components/comment-editor";
import { ImageViewer, type ViewerImage } from "@/components/image-viewer";
import { findQuote, indexText, sectionOf } from "@/lib/quotes";
import { useChangeHighlights } from "@/lib/use-change-highlights";

type Selected = { quote: string; section: string; range: Range; top: number; left: number };

type Props = {
  html: string;
  onClick?: (e: MouseEvent<HTMLDivElement>) => void;
  reviewing?: boolean;
  comments?: Comment[];
  activeId?: string | null;
  onAdd?: (c: { quote: string; section: string; body: string; attachments?: Attachment[] }) => void;
  reviewId?: string;
  onSelectComment?: (id: string) => void;
  onMissing?: (ids: string[]) => void;
  baseline?: string;
  baselineLabel?: string;
  focusQuote?: { quote: string; n: number };
};

const supportsHighlights = typeof CSS !== "undefined" && "highlights" in CSS;

export function ReviewableProse({
  html,
  onClick,
  reviewing = false,
  comments = [],
  activeId,
  onAdd,
  onSelectComment,
  onMissing,
  baseline,
  baselineLabel,
  focusQuote,
  reviewId,
}: Props) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const articleRef = useRef<HTMLElement>(null);
  const rangesRef = useRef<Map<string, Range>>(new Map());
  const [selected, setSelected] = useState<Selected | null>(null);
  const [writing, setWriting] = useState(false);
  const [body, setBody] = useState("");
  const [images, setImages] = useState<Attachment[]>([]);
  const [zoomed, setZoomed] = useState<ViewerImage | null>(null);
  const missingKey = useRef("");
  const [showChanges, setShowChanges] = useState(true);
  const [changeAt, setChangeAt] = useState(-1);
  const changes = useChangeHighlights(articleRef, html, baseline, showChanges);

  useEffect(() => setChangeAt(-1), [changes]);

  function goToChange(step: number) {
    if (changes.length === 0) return;
    const next = (changeAt + step + changes.length) % changes.length;
    setChangeAt(next);
    const el = changes[next];
    el.scrollIntoView({ behavior: "smooth", block: "center" });
    el.classList.add("dgm-change-focus");
    window.setTimeout(() => el.classList.remove("dgm-change-focus"), 900);
  }

  useEffect(() => {
    if (!baseline || !showChanges) return;
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement;
      if (t.closest("input, textarea, [contenteditable]") || !e.altKey) return;
      if (e.key === "ArrowDown") {
        e.preventDefault();
        goToChange(1);
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        goToChange(-1);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  useLayoutEffect(() => {
    const article = articleRef.current;
    if (!article) return;
    const index = indexText(article);
    const ranges = new Map<string, Range>();
    const missing: string[] = [];
    for (const c of comments) {
      const r = findQuote(index, c.quote);
      if (r) ranges.set(c.id, r);
      else missing.push(c.id);
    }
    rangesRef.current = ranges;
    const key = missing.join(",");
    if (key !== missingKey.current) {
      missingKey.current = key;
      onMissing?.(missing);
    }
    if (!supportsHighlights) return;
    const all = [...ranges.entries()].filter(([id]) => id !== activeId).map(([, r]) => r);
    CSS.highlights.set("dgm-comment", new Highlight(...all));
    const active = activeId ? ranges.get(activeId) : undefined;
    if (active) CSS.highlights.set("dgm-comment-active", new Highlight(active));
    else CSS.highlights.delete("dgm-comment-active");
  }, [html, comments, activeId, onMissing]);

  useEffect(
    () => () => {
      if (!supportsHighlights) return;
      CSS.highlights.delete("dgm-comment");
      CSS.highlights.delete("dgm-comment-active");
      CSS.highlights.delete("dgm-pending");
    },
    [],
  );

  useEffect(() => {
    const article = articleRef.current;
    if (!focusQuote || !article) return;
    const r = findQuote(indexText(article), focusQuote.quote);
    const el = r?.startContainer.parentElement;
    if (!el) return;
    el.scrollIntoView({ behavior: "smooth", block: "center" });
    el.classList.add("dgm-change-focus");
    const t = window.setTimeout(() => el.classList.remove("dgm-change-focus"), 900);
    return () => window.clearTimeout(t);
  }, [focusQuote]);

  useEffect(() => {
    if (!activeId) return;
    const r = rangesRef.current.get(activeId);
    const el = r?.startContainer.parentElement;
    el?.scrollIntoView({ behavior: "smooth", block: "center" });
  }, [activeId]);

  useEffect(() => {
    if (!supportsHighlights) return;
    if (writing && selected) CSS.highlights.set("dgm-pending", new Highlight(selected.range));
    else CSS.highlights.delete("dgm-pending");
  }, [writing, selected]);

  useEffect(() => {
    if (!reviewing) cancel();
  }, [reviewing]);

  function cancel() {
    setSelected(null);
    setWriting(false);
    setBody("");
    setImages([]);
  }

  function onMouseUp() {
    if (!reviewing || writing) return;
    const sel = window.getSelection();
    const article = articleRef.current;
    const scroller = scrollRef.current;
    if (!sel || sel.isCollapsed || !article || !scroller) {
      setSelected(null);
      return;
    }
    const range = sel.getRangeAt(0);
    if (!article.contains(range.commonAncestorContainer)) return;
    const quote = sel.toString().trim();
    if (!quote) return;
    const rect = range.getBoundingClientRect();
    const box = scroller.getBoundingClientRect();
    setSelected({
      quote,
      section: sectionOf(range, article),
      range: range.cloneRange(),
      top: rect.bottom - box.top + scroller.scrollTop + 6,
      left: Math.min(Math.max(rect.left - box.left, 8), box.width - 336),
    });
  }

  function onArticleClick(e: MouseEvent<HTMLDivElement>) {
    const img = (e.target as HTMLElement).closest("img");
    if (img && (e.altKey || !img.closest("a"))) {
      e.preventDefault();
      setZoomed({ src: img.currentSrc || img.src, alt: img.alt });
      return;
    }
    if (reviewing && supportsHighlights && onSelectComment) {
      const hit = commentAt(e.clientX, e.clientY);
      if (hit) {
        onSelectComment(hit);
        return;
      }
    }
    if (reviewing && !window.getSelection()?.isCollapsed) return;
    onClick?.(e);
  }

  function commentAt(x: number, y: number): string | null {
    for (const [id, r] of rangesRef.current) {
      for (const rect of r.getClientRects()) {
        if (x >= rect.left && x <= rect.right && y >= rect.top && y <= rect.bottom) return id;
      }
    }
    return null;
  }

  function add() {
    if (!selected || !body.trim()) return;
    onAdd?.({ quote: selected.quote, section: selected.section, body: body.trim(), attachments: images });
    setImages([]);
    window.getSelection()?.removeAllRanges();
    cancel();
  }

  return (
    <div ref={scrollRef} className="relative min-h-0 flex-1 overflow-y-auto">
      {baseline !== undefined && (
        <div className="bg-background/90 sticky top-0 z-20 flex items-center gap-2 border-b px-4 py-1.5 text-sm backdrop-blur">
          <span className="text-muted-foreground">
            {!showChanges
              ? `Changes since ${baselineLabel ?? "the earlier version"} hidden`
              : changes.length === 0
                ? `No changes since ${baselineLabel ?? "the earlier version"}`
                : `${changes.length} ${changes.length === 1 ? "change" : "changes"} since ${baselineLabel ?? "the earlier version"}`}
          </span>
          {showChanges && changes.length > 0 && (
            <>
              <Button variant="ghost" size="icon-xs" onClick={() => goToChange(-1)} aria-label="Previous change (Alt+↑)">
                <ChevronUp />
              </Button>
              <Button variant="ghost" size="icon-xs" onClick={() => goToChange(1)} aria-label="Next change (Alt+↓)">
                <ChevronDown />
              </Button>
            </>
          )}
          <Toggle
            size="sm"
            variant="outline"
            className="ml-auto"
            pressed={showChanges}
            onPressedChange={setShowChanges}
          >
            Highlight changes
          </Toggle>
        </div>
      )}
      <article
        ref={articleRef}
        className="doc-prose prose prose-neutral dark:prose-invert mx-auto max-w-3xl px-8 py-10"
        onClick={onArticleClick}
        onMouseUp={onMouseUp}
        dangerouslySetInnerHTML={{ __html: html }}
      />
      {reviewing && selected && !writing && (
        <Button
          size="sm"
          className="absolute z-10 shadow-md"
          style={{ top: selected.top, left: selected.left }}
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => setWriting(true)}
        >
          <MessageSquarePlus />
          Comment
        </Button>
      )}
      {reviewing && selected && writing && (
        <div
          className="bg-popover text-popover-foreground absolute z-10 grid w-80 gap-2 rounded-lg border p-3 shadow-lg"
          style={{ top: selected.top, left: selected.left }}
        >
          <p className="text-muted-foreground line-clamp-2 border-l-2 pl-2 text-xs italic">{selected.quote}</p>
          <CommentEditor
            autoFocus
            reviewId={reviewId}
            placeholder="What should change? Paste images here too."
            value={body}
            onChange={setBody}
            images={images}
            onImages={setImages}
            onSubmit={add}
            onCancel={cancel}
          />
          <div className="flex justify-end gap-2">
            <Button variant="ghost" size="sm" onClick={cancel}>
              Cancel
            </Button>
            <Button size="sm" onClick={add} disabled={!body.trim()}>
              Add comment
            </Button>
          </div>
        </div>
      )}
      <ImageViewer image={zoomed} onClose={() => setZoomed(null)} />
    </div>
  );
}
