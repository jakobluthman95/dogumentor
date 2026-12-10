import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createRoot, type Root } from "react-dom/client";
import { DiffEditor, loader } from "@monaco-editor/react";
import * as monaco from "monaco-editor/editor/editor.api";
import EditorWorker from "monaco-editor/editor/editor.worker?worker";
import { useTheme } from "next-themes";
import { editorTheme } from "@/lib/monaco-theme";
import { ExternalLink, Trash2 } from "lucide-react";
import { Browser } from "@wailsio/runtime";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { CommentEditor, ImageThumb } from "@/components/comment-editor";
import { Checkbox } from "@/components/ui/checkbox";
import type { Attachment, Comment, Thread } from "@/lib/api";
import { relativeTime } from "@/lib/format";
import { cn } from "@/lib/utils";
import "@/lib/code-lang";

self.MonacoEnvironment = { getWorker: () => new EditorWorker() };
loader.config({ monaco });

type Side = "old" | "new";
type Editor = monaco.editor.ICodeEditor;

export type NewCodeComment = {
  side: Side;
  startLine: number;
  endLine: number;
  code: string;
  body: string;
  attachments: Attachment[];
};

type Item =
  | { key: string; kind: "comment"; side: Side; line: number; comment: Comment }
  | { key: string; kind: "thread"; side: Side; line: number; thread: Thread }
  | { key: string; kind: "draft"; side: Side; line: number; startLine: number };

type Props = {
  language: string;
  original: string;
  modified: string;
  sideBySide: boolean;
  autoInline: boolean;
  /** Grow to fit the content and let the page scroll, instead of filling the parent. */
  autoHeight?: boolean;
  comments: Comment[];
  threads: Thread[];
  includedThreads: Set<string>;
  editable: boolean;
  activeId: string | null;
  onAdd: (c: NewCodeComment) => void;
  onRemove: (id: string) => void;
  onSelect: (id: string) => void;
  onToggleThread: (t: Thread, include: boolean) => void;
  reviewId?: string;
  resolveReview?: () => Promise<string | null>;
  onHeight?: (h: number) => void;
};

const maxDiffHeight = 900;

export function CodeDiff(props: Props) {
  const { resolvedTheme } = useTheme();
  const [editors, setEditors] = useState<{ old: Editor; new: Editor } | null>(null);
  const [draft, setDraft] = useState<{ side: Side; startLine: number; endLine: number } | null>(null);
  const roots = useRef(new Map<string, Root>());
  const diffRef = useRef<monaco.editor.IStandaloneDiffEditor | null>(null);
  const [diffVersion, setDiffVersion] = useState(0);
  const [height, setHeight] = useState(200);
  const capped = height >= maxDiffHeight;
  const wrapRef = useRef<HTMLDivElement>(null);
  const zoneIds = useRef<{ editor: Editor; id: string; key: string; dom: HTMLElement; line: number }[]>([]);
  const heights = useRef(new Map<string, number>());
  const hover = useRef(new Map<Editor, string[]>());
  const propsRef = useRef(props);
  propsRef.current = props;

  const items: Item[] = [];
  for (const c of props.comments) {
    if (c.endLine || c.startLine) {
      items.push({ key: "c:" + c.id, kind: "comment", side: c.side === "old" ? "old" : "new", line: c.endLine || c.startLine || 1, comment: c });
    }
  }
  for (const t of props.threads) {
    if (!props.includedThreads.has(t.id)) {
      items.push({ key: "t:" + t.id, kind: "thread", side: t.side === "old" ? "old" : "new", line: t.line || 1, thread: t });
    }
  }
  if (draft) items.push({ key: "draft", kind: "draft", side: draft.side, line: draft.endLine, startLine: draft.startLine });
  const itemsKey = items.map((i) => `${i.key}@${i.side}:${i.line}`).join("|");

  useEffect(() => setDraft(null), [props.original, props.modified]);

  const onMount = useCallback((diff: monaco.editor.IStandaloneDiffEditor) => {
    diffRef.current = diff;
    diff.onDidUpdateDiff(() => setDiffVersion((v) => v + 1));
    const old = diff.getOriginalEditor();
    const now = diff.getModifiedEditor();
    for (const [ed, side] of [[old, "old"], [now, "new"]] as const) {
      ed.updateOptions({ glyphMargin: true, lineDecorationsWidth: 6 });
      ed.onMouseMove((e) => {
        const line = e.target.position?.lineNumber;
        const prev = hover.current.get(ed) ?? [];
        const next =
          propsRef.current.editable && line
            ? [{ range: new monaco.Range(line, 1, line, 1), options: { glyphMarginClassName: "dgm-comment-glyph" } }]
            : [];
        hover.current.set(ed, ed.deltaDecorations(prev, next));
      });
      ed.onMouseLeave(() => hover.current.set(ed, ed.deltaDecorations(hover.current.get(ed) ?? [], [])));
      ed.onMouseDown((e) => {
        if (!propsRef.current.editable || e.target.type !== monaco.editor.MouseTargetType.GUTTER_GLYPH_MARGIN) return;
        const line = e.target.position?.lineNumber;
        if (!line) return;
        const sel = ed.getSelection();
        let startLine = line;
        let endLine = line;
        if (sel && !sel.isEmpty() && line >= sel.startLineNumber && line <= sel.endLineNumber) {
          startLine = sel.startLineNumber;
          endLine = sel.endColumn === 1 && sel.endLineNumber > sel.startLineNumber ? sel.endLineNumber - 1 : sel.endLineNumber;
        }
        setDraft({ side, startLine, endLine });
      });
    }
    const fit = () => {
      const h = Math.min(maxDiffHeight, Math.max(old.getContentHeight(), now.getContentHeight()) + 14);
      setHeight(h);
      propsRef.current.onHeight?.(h);
    };
    old.onDidContentSizeChange(fit);
    now.onDidContentSizeChange(fit);
    fit();
    setEditors({ old, new: now });
  }, []);

  useLayoutEffect(() => {
    if (!editors) return;
    for (const z of zoneIds.current) z.editor.changeViewZones((acc) => acc.removeZone(z.id));
    zoneIds.current = [];
    const old = [...roots.current.values()];
    roots.current.clear();
    setTimeout(() => old.forEach((r) => r.unmount()));
    for (const item of items) {
      const inlineOld = item.side === "old" && !props.sideBySide;
      const ed = item.side === "old" && !inlineOld ? editors.old : editors.new;
      const afterLine = inlineOld ? oldLineInNew(item.line) : item.line;
      const dom = document.createElement("div");
      dom.className = "dgm-zone";
      // Each zone is its own React root: the editor stops mouse and keyboard
      // events from bubbling up, so the app's root would never see them.
      roots.current.set(item.key, createRoot(dom));
      for (const type of ["mousedown", "pointerdown", "click", "keydown", "keyup", "keypress"]) {
        dom.addEventListener(type, (e) => e.stopPropagation());
      }
      ed.changeViewZones((acc) => {
        const id = acc.addZone({
          afterLineNumber: afterLine,
          heightInPx: heights.current.get(item.key) ?? 96,
          domNode: dom,
          suppressMouseDown: true,
        });
        zoneIds.current.push({ editor: ed, id, key: item.key, dom, line: afterLine });
      });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [editors, itemsKey, diffVersion, props.sideBySide]);

  useEffect(
    () => () => {
      const all = [...roots.current.values()];
      roots.current.clear();
      setTimeout(() => all.forEach((r) => r.unmount()));
    },
    [],
  );

  useLayoutEffect(() => {
    for (const [key, root] of roots.current) {
      const item = items.find((i) => i.key === key);
      if (item) root.render(renderItem(item));
    }
  });

  useEffect(() => {
    if (!editors) return;
    const decorate = (ed: Editor, side: Side) =>
      ed.createDecorationsCollection(
        props.comments
          .filter((c) => (c.side === "old" ? "old" : "new") === side && c.startLine)
          .map((c) => ({
            range: new monaco.Range(c.startLine!, 1, c.endLine || c.startLine!, 1),
            options: { isWholeLine: true, className: c.id === props.activeId ? "dgm-commented-active" : "dgm-commented" },
          })),
      );
    const a = decorate(editors.old, "old");
    const b = decorate(editors.new, "new");
    return () => {
      a.clear();
      b.clear();
    };
  }, [editors, props.comments, props.activeId]);

  useEffect(() => {
    if (!editors || !props.activeId) return;
    const c = props.comments.find((x) => x.id === props.activeId);
    if (!c?.startLine) return;
    const ed = c.side === "old" ? editors.old : editors.new;
    const scroller = wrapRef.current?.closest("[data-code-scroll]") as HTMLElement | null;
    if (props.autoHeight && scroller && wrapRef.current) {
      const offset = wrapRef.current.getBoundingClientRect().top - scroller.getBoundingClientRect().top;
      scroller.scrollTo({ top: scroller.scrollTop + offset + ed.getTopForLineNumber(c.startLine) - scroller.clientHeight / 3, behavior: "smooth" });
    } else {
      ed.revealLineInCenter(c.startLine);
    }
  }, [editors, props.activeId, props.comments]);

  function setZoneHeight(key: string, h: number) {
    if (heights.current.get(key) === h) return;
    heights.current.set(key, h);
    const z = zoneIds.current.find((x) => x.key === key);
    if (!z) return;
    z.editor.changeViewZones((acc) => {
      acc.removeZone(z.id);
      z.id = acc.addZone({ afterLineNumber: z.line, heightInPx: h, domNode: z.dom, suppressMouseDown: true });
    });
  }

  /** Where a line of the old file sits in the new one, for showing old-side comments in one column. */
  function oldLineInNew(line: number): number {
    const changes = diffRef.current?.getLineChanges() ?? [];
    let delta = 0;
    for (const c of changes) {
      const origEnd = c.originalEndLineNumber || c.originalStartLineNumber;
      if (c.originalEndLineNumber > 0 && line >= c.originalStartLineNumber && line <= origEnd) {
        return Math.max(c.modifiedEndLineNumber > 0 ? c.modifiedEndLineNumber : c.modifiedStartLineNumber, 1);
      }
      if (origEnd < line) {
        const origLen = c.originalEndLineNumber > 0 ? c.originalEndLineNumber - c.originalStartLineNumber + 1 : 0;
        const modLen = c.modifiedEndLineNumber > 0 ? c.modifiedEndLineNumber - c.modifiedStartLineNumber + 1 : 0;
        delta += modLen - origLen;
      }
    }
    return Math.max(line + delta, 1);
  }

  function renderItem(item: Item) {
    const key = item.key;
    return (
      <Measure key={key} onHeight={(h) => setZoneHeight(key, h)}>
        {item.kind === "comment" && (
          <CommentZone
            comment={item.comment}
            reviewId={props.reviewId}
            active={item.comment.id === props.activeId}
            editable={props.editable}
            onSelect={() => props.onSelect(item.comment.id)}
            onRemove={() => props.onRemove(item.comment.id)}
          />
        )}
        {item.kind === "thread" && (
          <ThreadZone thread={item.thread} editable={props.editable} onInclude={() => props.onToggleThread(item.thread, true)} />
        )}
        {item.kind === "draft" && draft && (
          <DraftZone
            lines={draft.startLine === draft.endLine ? `line ${draft.endLine}` : `lines ${draft.startLine}–${draft.endLine}`}
            reviewId={props.reviewId}
            resolveReview={props.resolveReview}
            onCancel={() => setDraft(null)}
            onSave={(body, attachments) => {
              props.onAdd({
                side: draft.side,
                startLine: draft.startLine,
                endLine: draft.endLine,
                code: codeFor(draft.side, draft.startLine, draft.endLine),
                body,
                attachments,
              });
              setDraft(null);
            }}
          />
        )}
      </Measure>
    );
  }

  function codeFor(side: Side, start: number, end: number) {
    const text = side === "old" ? props.original : props.modified;
    return text.split("\n").slice(start - 1, end).join("\n");
  }

  return (
    <div
      ref={wrapRef}
      className={props.autoHeight ? "relative" : "relative min-h-0 flex-1"}
      style={props.autoHeight ? { height } : undefined}
    >
      <DiffEditor
        original={props.original}
        modified={props.modified}
        language={props.language}
        theme={editorTheme(resolvedTheme)}
        onMount={onMount}
        options={{
          readOnly: true,
          originalEditable: false,
          renderSideBySide: props.sideBySide,
          useInlineViewWhenSpaceIsLimited: props.autoInline,
          renderSideBySideInlineBreakpoint: 900,
          minimap: { enabled: false },
          scrollBeyondLastLine: false,
          renderOverviewRuler: false,
          fontSize: 12.5,
          lineNumbersMinChars: 4,
          automaticLayout: true,
          hideUnchangedRegions: { enabled: true, contextLineCount: 4, minimumLineCount: 6 },
          ...(props.autoHeight
            ? {
                scrollbar: {
                  vertical: capped ? ("auto" as const) : ("hidden" as const),
                  horizontal: "auto" as const,
                  horizontalScrollbarSize: 10,
                  handleMouseWheel: true,
                  alwaysConsumeMouseWheel: false,
                },
                scrollBeyondLastLine: false,
              }
            : {}),
        }}
      />
    </div>
  );
}

function Measure({ children, onHeight }: { children: React.ReactNode; onHeight: (h: number) => void }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const report = () => onHeight(Math.ceil(el.getBoundingClientRect().height) + 12);
    report();
    const ro = new ResizeObserver(report);
    ro.observe(el);
    return () => ro.disconnect();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  return (
    <div ref={ref} className="px-3 pt-1.5 pb-1.5 font-sans" onKeyDown={(e) => e.stopPropagation()}>
      {children}
    </div>
  );
}

function CommentZone({
  comment,
  reviewId,
  active,
  editable,
  onSelect,
  onRemove,
}: {
  comment: Comment;
  reviewId?: string;
  active: boolean;
  editable: boolean;
  onSelect: () => void;
  onRemove: () => void;
}) {
  const fromGitHub = comment.author?.startsWith("github:");
  return (
    <div
      className={cn(
        "bg-background max-w-3xl min-w-0 rounded-md border p-2.5 text-sm shadow-sm",
        active ? "border-highlight" : "",
      )}
      onClick={onSelect}
    >
      <div className="text-muted-foreground mb-1 flex items-center gap-2 text-xs">
        <span className="font-medium">{fromGitHub ? "@" + comment.author!.slice(7) : "You"}</span>
        {fromGitHub && <Badge variant="outline">from the PR</Badge>}
        {editable && (
          <Button variant="ghost" size="icon-xs" className="ml-auto" onClick={onRemove} aria-label="Delete comment">
            <Trash2 />
          </Button>
        )}
      </div>
      <p className="whitespace-pre-wrap [overflow-wrap:anywhere]">{comment.body}</p>
      {reviewId && (comment.attachments ?? []).length > 0 && (
        <div className="mt-2 flex flex-wrap gap-2">
          {(comment.attachments ?? []).map((a) => (
            <ImageThumb key={a.file} reviewId={reviewId} image={a} />
          ))}
        </div>
      )}
    </div>
  );
}

function ThreadZone({ thread, editable, onInclude }: { thread: Thread; editable: boolean; onInclude: () => void }) {
  return (
    <div className={cn("bg-background max-w-3xl min-w-0 rounded-md border border-dashed p-2.5 text-sm", thread.resolved && "opacity-70")}>
      <div className="text-muted-foreground mb-1.5 flex flex-wrap items-center gap-2 text-xs">
        <span className="font-medium">Pull request thread</span>
        {thread.resolved && <Badge variant="secondary">Resolved</Badge>}
        {thread.outdated && <Badge variant="outline">Outdated</Badge>}
        {editable && (
          <label className="ml-auto flex cursor-pointer items-center gap-1.5">
            <Checkbox checked={false} onCheckedChange={() => onInclude()} />
            Include in my review
          </label>
        )}
      </div>
      <ul className="grid gap-2">
        {(thread.comments ?? []).map((c, i) => (
          <li key={i} className="grid gap-0.5">
            <span className="text-muted-foreground flex items-center gap-1.5 text-xs">
              <span className="text-foreground font-medium">@{c.author}</span>
              {relativeTime(c.createdAt)}
              {c.url && (
                <button type="button" className="hover:text-foreground" onClick={() => Browser.OpenURL(c.url)} aria-label="Open on GitHub">
                  <ExternalLink className="size-3" />
                </button>
              )}
            </span>
            <p className="whitespace-pre-wrap [overflow-wrap:anywhere]">{c.body}</p>
          </li>
        ))}
      </ul>
    </div>
  );
}

function DraftZone({
  lines,
  reviewId,
  resolveReview,
  onCancel,
  onSave,
}: {
  lines: string;
  reviewId?: string;
  resolveReview?: () => Promise<string | null>;
  onCancel: () => void;
  onSave: (body: string, attachments: Attachment[]) => void;
}) {
  const [body, setBody] = useState("");
  const [images, setImages] = useState<Attachment[]>([]);
  const save = () => body.trim() && onSave(body.trim(), images);
  return (
    <div className="bg-background grid max-w-3xl min-w-0 gap-2 rounded-md border p-2.5 shadow-sm">
      <span className="text-muted-foreground text-xs">Comment on {lines}</span>
      <CommentEditor
        autoFocus
        reviewId={reviewId}
        resolveReview={resolveReview}
        value={body}
        placeholder="What should change? Paste images here too."
        onChange={setBody}
        images={images}
        onImages={setImages}
        onSubmit={save}
        onCancel={onCancel}
      />
      <div className="flex justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={onCancel}>
          Cancel
        </Button>
        <Button size="sm" disabled={!body.trim()} onClick={save}>
          Add comment
        </Button>
      </div>
    </div>
  );
}
