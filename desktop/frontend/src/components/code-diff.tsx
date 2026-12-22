import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { MultiFileDiff, type DiffLineAnnotation, type FileDiffOptions, type SelectedLineRange } from "@pierre/diffs/react";
import { useTheme } from "next-themes";
import { ExternalLink, Trash2 } from "lucide-react";
import { Browser } from "@wailsio/runtime";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { CommentEditor, ImageThumb } from "@/components/comment-editor";
import { Checkbox } from "@/components/ui/checkbox";
import type { Attachment, Comment, Thread } from "@/lib/api";
import { diffThemes, diffThemeType } from "@/lib/diff-theme";
import { relativeTime } from "@/lib/format";
import { cn } from "@/lib/utils";

type Side = "old" | "new";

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

type Meta = { item: Item };

type Props = {
  path: string;
  original: string;
  modified: string;
  sideBySide?: boolean;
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

const sideOf = (s: string | undefined): Side => (s === "deletions" ? "old" : "new");
const libSide = (s: Side) => (s === "old" ? "deletions" : "additions");

export function commentAnchorId(id: string) {
  return "dgm-comment-" + id;
}

export function CodeDiff(props: Props) {
  const { resolvedTheme } = useTheme();
  const [draft, setDraft] = useState<{ side: Side; startLine: number; endLine: number } | null>(null);
  const wrapRef = useRef<HTMLDivElement>(null);
  const propsRef = useRef(props);
  propsRef.current = props;

  useEffect(() => setDraft(null), [props.original, props.modified]);

  useEffect(() => {
    const el = wrapRef.current;
    if (!el) return;
    const ro = new ResizeObserver(() => propsRef.current.onHeight?.(Math.ceil(el.getBoundingClientRect().height)));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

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
  const itemsKey = JSON.stringify(
    items.map((i) => [
      i.key,
      i.side,
      i.line,
      i.kind === "comment" ? [i.comment.body, i.comment.attachments?.length ?? 0, i.comment.id === props.activeId] : null,
      i.kind === "thread" ? [i.thread.resolved, i.thread.outdated, i.thread.comments?.length ?? 0] : null,
    ]),
  );
  const annotations = useMemo<DiffLineAnnotation<Meta>[]>(
    () => items.map((i) => ({ side: libSide(i.side), lineNumber: i.line, metadata: { item: i } })),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [itemsKey, props.editable, props.reviewId],
  );

  const active = props.comments.find((c) => c.id === props.activeId && c.startLine);
  const range = draft
    ? [draft.startLine, draft.endLine, draft.side]
    : active
      ? [active.startLine!, active.endLine || active.startLine!, active.side === "old" ? "old" : "new"]
      : null;
  const rangeKey = range ? range.join(":") : "";
  const selected = useMemo<SelectedLineRange | null>(
    () => (range ? { start: range[0] as number, end: range[1] as number, side: libSide(range[2] as Side) } : null),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [rangeKey],
  );
  const oldFile = useMemo(() => ({ name: props.path, contents: props.original }), [props.path, props.original]);
  const newFile = useMemo(() => ({ name: props.path, contents: props.modified }), [props.path, props.modified]);

  useEffect(() => {
    if (!props.activeId) return;
    const t = setTimeout(() => document.getElementById(commentAnchorId(props.activeId!))?.scrollIntoView({ block: "center", behavior: "smooth" }), 0);
    return () => clearTimeout(t);
  }, [props.activeId]);

  const options = useMemo<FileDiffOptions<Meta, undefined>>(
    () => ({
      theme: diffThemes,
      themeType: diffThemeType(resolvedTheme),
      diffStyle: props.sideBySide ? "split" : "unified",
      disableFileHeader: true,
      overflow: "scroll",
      hunkSeparators: "line-info",
      expansionLineCount: 20,
      lineDiffType: "word-alt",
      enableGutterUtility: props.editable,
      onGutterUtilityClick: (r: SelectedLineRange) => {
        const side = sideOf(r.side);
        const a = r.start;
        const b = r.endSide && r.endSide !== r.side ? r.start : r.end;
        setDraft({ side, startLine: Math.min(a, b), endLine: Math.max(a, b) });
      },
    }),
    [resolvedTheme, props.sideBySide, props.editable],
  );

  function codeFor(side: Side, start: number, end: number) {
    const text = side === "old" ? props.original : props.modified;
    return text.split("\n").slice(start - 1, end).join("\n");
  }

  const renderRef = useRef<(item: Item) => React.ReactNode>(() => null);
  renderRef.current = renderItem;
  const renderAnnotation = useCallback((a: DiffLineAnnotation<Meta>) => renderRef.current(a.metadata.item), []);

  function renderItem(item: Item) {
    return (
      <div className="px-3 py-1.5 font-sans" id={item.kind === "comment" ? commentAnchorId(item.comment.id) : undefined}>
        {item.kind === "comment" && (
          <CommentZone
            comment={item.comment}
            reviewId={props.reviewId}
            active={item.comment.id === props.activeId}
            editable={props.editable}
            onSelect={() => propsRef.current.onSelect(item.comment.id)}
            onRemove={() => propsRef.current.onRemove(item.comment.id)}
          />
        )}
        {item.kind === "thread" && (
          <ThreadZone thread={item.thread} editable={props.editable} onInclude={() => propsRef.current.onToggleThread(item.thread, true)} />
        )}
        {item.kind === "draft" && draft && (
          <DraftZone
            lines={draft.startLine === draft.endLine ? `line ${draft.endLine}` : `lines ${draft.startLine}–${draft.endLine}`}
            reviewId={props.reviewId}
            resolveReview={props.resolveReview}
            onCancel={() => setDraft(null)}
            onSave={(body, attachments) => {
              propsRef.current.onAdd({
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
      </div>
    );
  }

  return (
    <div ref={wrapRef} className="dgm-diff">
      <MultiFileDiff<Meta, undefined>
        oldFile={oldFile}
        newFile={newFile}
        options={options}
        lineAnnotations={annotations}
        selectedLines={selected}
        renderAnnotation={renderAnnotation}
      />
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
          <Button
            variant="ghost"
            size="icon-xs"
            onClick={(e) => {
              e.stopPropagation();
              onRemove();
            }}
            aria-label="Delete comment"
            title="Delete comment"
          >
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
