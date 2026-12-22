import { useState } from "react";
import { Check, ChevronRight, Copy, History, Loader2, MessageSquare, Pencil, Send, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { ScrollArea } from "@/components/ui/scroll-area";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Decision, Kind, Origin, type Attachment, type Comment, type Review, type Target } from "@/lib/api";
import { CommentEditor, ImageThumb } from "@/components/comment-editor";
import { cn } from "@/lib/utils";
import { LearnMore } from "@/components/learn-more";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";

const anyAgent = "__any__";

export type PreviousRound = { round: number; comments: { comment: Comment; found: boolean }[] };

type Props = {
  review: Review;
  comments: Comment[];
  note: string;
  missing: string[];
  activeId: string | null;
  targets: Target[];
  previous?: PreviousRound;
  busy: boolean;
  onSelect: (id: string | null) => void;
  onFocusQuote?: (quote: string) => void;
  onChange: (comments: Comment[], note: string) => void;
  onSubmit: (decision: Decision, mode: string, target: string) => void;
  onDiscard: () => void;
  onCopy: () => void;
  onClose: () => void;
  closeLabel?: string;
};

export function ReviewPanel(props: Props) {
  const { review, comments, note, missing, activeId, targets, previous, busy } = props;
  const [mode, setMode] = useState("default");
  const [target, setTarget] = useState(anyAgent);
  const open = review.decision === Decision.Open;
  const waiting = open && review.origin === Origin.FromAgent;
  const isPlan = review.kind === Kind.Plan;
  const hasFeedback = comments.length > 0 || note.trim() !== "";
  const chosen = targets.find((t) => (t.id || anyAgent) === target);

  function edit(id: string, body: string, attachments: Attachment[]) {
    props.onChange(
      comments.map((c) => (c.id === id ? { ...c, body, attachments } : c)),
      note,
    );
  }

  const [confirmAll, setConfirmAll] = useState(false);

  function removeAll() {
    props.onChange([], note);
    props.onSelect(null);
    setConfirmAll(false);
  }

  function remove(id: string) {
    props.onChange(
      comments.filter((c) => c.id !== id),
      note,
    );
    if (activeId === id) props.onSelect(null);
  }

  return (
    <div className="flex h-full flex-col">
      <div className="flex h-12 shrink-0 items-center gap-2 border-b px-4 text-sm font-medium">
        <MessageSquare className="size-4" />
        {isPlan ? "Plan review" : "Review"}
        <StatusBadge review={review} />
        {!isPlan && (
          <Button variant="ghost" size="icon-sm" className="ml-auto" onClick={props.onClose} aria-label={props.closeLabel ?? "Leave review mode"} title={props.closeLabel ?? "Leave review mode"}>
            <X />
          </Button>
        )}
      </div>
      {waiting && (
        <p className="text-muted-foreground border-b px-4 py-2 text-xs">
          <span className="text-foreground font-medium">{agentLabel(review)}</span> is waiting for your decision
          {review.cwd && basename(review.cwd) ? ` · project: ${basename(review.cwd)}` : ""}
        </p>
      )}

      <ScrollArea className="min-h-0 min-w-0 flex-1 [&_[data-slot=scroll-area-viewport]>div]:!block">
        {comments.length === 0 ? (
          <Empty className="py-10">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <MessageSquare />
              </EmptyMedia>
              <EmptyTitle>No comments yet</EmptyTitle>
              <EmptyDescription>
                {open ? "Select text in the document and press Comment." : "This review had no comments."}{" "}
                <LearnMore topic="app" anchor="reviewing">
                  How reviews work
                </LearnMore>
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <>
          <div className="flex items-center gap-2 px-3 pt-3 text-sm">
            <span className="font-medium">Comments ({comments.length})</span>
            {open && (
              <Button variant="ghost" size="sm" className="text-muted-foreground ml-auto h-7 text-xs" onClick={() => setConfirmAll(true)}>
                <Trash2 />
                Remove all
              </Button>
            )}
          </div>
          <ol className="grid min-w-0 grid-cols-1 gap-2 p-3">
            {comments.map((c, i) => (
              <CommentCard
                key={c.id}
                n={i + 1}
                comment={c}
                reviewId={review.id}
                active={activeId === c.id}
                missing={missing.includes(c.id)}
                editable={open}
                onSelect={() => props.onSelect(activeId === c.id ? null : c.id)}
                onEdit={(body, images) => edit(c.id, body, images)}
                onRemove={() => remove(c.id)}
              />
            ))}
          </ol>
          </>
        )}
        <AlertDialog open={confirmAll} onOpenChange={setConfirmAll}>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>Remove all {comments.length} comments?</AlertDialogTitle>
              <AlertDialogDescription>
                They're removed from this review. The overall note stays. This can't be undone.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel>Cancel</AlertDialogCancel>
              <AlertDialogAction variant="destructive" onClick={removeAll}>
                Remove all
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
        {previous && previous.comments.length > 0 && (
          <PreviousComments previous={previous} onFocusQuote={props.onFocusQuote} />
        )}
      </ScrollArea>

      <div className="grid shrink-0 gap-3 border-t p-3">
        <div className="grid gap-1.5">
          <Label htmlFor="review-note">Overall note</Label>
          <Textarea
            id="review-note"
            rows={3}
            placeholder={open ? "Anything that isn't tied to one passage" : ""}
            value={note}
            disabled={!open}
            onChange={(e) => props.onChange(comments, e.target.value)}
          />
        </div>

        {open && isPlan && review.modes && (
          <RadioGroup value={mode} onValueChange={setMode} className="gap-2">
            <Label className="text-muted-foreground text-xs font-normal">After approval</Label>
            <div className="flex items-center gap-2">
              <RadioGroupItem value="default" id="mode-default" />
              <Label htmlFor="mode-default" className="font-normal">
                Ask before each edit
              </Label>
            </div>
            <div className="flex items-center gap-2">
              <RadioGroupItem value="acceptEdits" id="mode-accept" />
              <Label htmlFor="mode-accept" className="font-normal">
                Accept edits automatically
              </Label>
            </div>
            <p className="text-muted-foreground text-xs">{agentLabel(review)} switches to this mode when you approve.</p>
          </RadioGroup>
        )}

        {open && review.origin === Origin.FromApp && (
          <div className="grid gap-1.5">
            <Label className="text-muted-foreground text-xs font-normal">Send to</Label>
            <Select value={target} onValueChange={setTarget}>
              <SelectTrigger className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {targets.map((t) => (
                  <SelectItem key={t.id || anyAgent} value={t.id || anyAgent}>
                    {t.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {chosen && <p className="text-muted-foreground text-xs">Arrives {chosen.delivery}.</p>}
          </div>
        )}

        {open && (
          <div className="flex flex-wrap items-center justify-end gap-2">
            {review.origin === Origin.FromApp ? (
              <>
                <Button variant="ghost" size="sm" className="mr-auto" onClick={props.onDiscard} disabled={busy}>
                  <Trash2 />
                  Discard
                </Button>
                <Button variant="outline" size="sm" onClick={props.onCopy} disabled={!hasFeedback}>
                  <Copy />
                  Copy
                </Button>
                <Button
                  size="sm"
                  disabled={!hasFeedback || busy}
                  onClick={() => props.onSubmit(Decision.Changes, "", target === anyAgent ? "" : target)}
                >
                  {busy ? <Loader2 className="animate-spin" /> : <Send />}
                  Request changes
                </Button>
              </>
            ) : (
              <>
                <Button
                  variant="ghost"
                  size="sm"
                  className="mr-auto"
                  disabled={busy}
                  onClick={() => props.onSubmit(Decision.Dismissed, "", "")}
                >
                  Close
                </Button>
                <Button
                  variant={hasFeedback ? "outline" : "default"}
                  size="sm"
                  disabled={busy}
                  onClick={() => props.onSubmit(Decision.Approved, isPlan ? mode : "", "")}
                >
                  <Check />
                  {isPlan ? "Approve" : "Looks good"}
                </Button>
                <Button
                  variant={hasFeedback ? "default" : "outline"}
                  size="sm"
                  disabled={!hasFeedback || busy}
                  onClick={() => props.onSubmit(Decision.Changes, "", "")}
                >
                  {busy ? <Loader2 className="animate-spin" /> : <Send />}
                  Request changes
                </Button>
              </>
            )}
          </div>
        )}
      </div>
    </div>
  );
}

function PreviousComments({ previous, onFocusQuote }: { previous: PreviousRound; onFocusQuote?: (q: string) => void }) {
  const changed = previous.comments.filter((c) => !c.found).length;
  return (
    <Collapsible className="group/prev border-t px-3 py-2">
      <CollapsibleTrigger className="text-muted-foreground hover:text-foreground flex w-full items-center gap-2 py-1 text-xs font-medium">
        <ChevronRight className="size-3.5 transition-transform group-data-[state=open]/prev:rotate-90" />
        <History className="size-3.5" />
        Your comments on round {previous.round}
        <span className="ml-auto font-normal">
          {changed}/{previous.comments.length} passages changed
        </span>
      </CollapsibleTrigger>
      <CollapsibleContent>
        <ol className="grid min-w-0 grid-cols-1 gap-2 pt-2">
          {previous.comments.map(({ comment, found }) => (
            <li key={comment.id} className="min-w-0">
              <button
                type="button"
                disabled={!found}
                onClick={() => onFocusQuote?.(comment.quote)}
                className={cn(
                  "grid w-full min-w-0 grid-cols-1 gap-1 rounded-lg border p-2.5 text-left text-sm",
                  found ? "hover:bg-accent/50" : "opacity-80",
                )}
              >
                <span className="flex min-w-0 items-center gap-2 text-xs">
                  {comment.section && <span className="text-muted-foreground truncate">{comment.section}</span>}
                  <Badge variant={found ? "outline" : "secondary"} className="ml-auto shrink-0">
                    {found ? "Unchanged" : "Text changed"}
                  </Badge>
                </span>
                <span className="text-muted-foreground line-clamp-2 border-l-2 pl-2 text-xs italic [overflow-wrap:anywhere]">
                  {comment.quote}
                </span>
                <span className="whitespace-pre-wrap [overflow-wrap:anywhere]">{comment.body}</span>
              </button>
            </li>
          ))}
        </ol>
      </CollapsibleContent>
    </Collapsible>
  );
}

function CommentCard({
  n,
  comment,
  reviewId,
  active,
  missing,
  editable,
  onSelect,
  onEdit,
  onRemove,
}: {
  n: number;
  comment: Comment;
  reviewId: string;
  active: boolean;
  missing: boolean;
  editable: boolean;
  onSelect: () => void;
  onEdit: (body: string, attachments: Attachment[]) => void;
  onRemove: () => void;
}) {
  const [editing, setEditing] = useState(false);
  const [body, setBody] = useState(comment.body);
  const [images, setImages] = useState<Attachment[]>(comment.attachments ?? []);

  return (
    <li
      className={cn(
        "grid min-w-0 grid-cols-1 gap-2 rounded-lg border p-3 text-sm transition-colors",
        active ? "border-highlight bg-highlight/10" : "hover:bg-accent/50",
      )}
    >
      <button type="button" onClick={onSelect} className="grid min-w-0 grid-cols-1 gap-1 text-left">
        <span className="text-muted-foreground flex min-w-0 items-center gap-2 text-xs">
          <span className="shrink-0 font-medium">#{n}</span>
          {comment.section && <span className="truncate">{comment.section}</span>}
          {missing && (
            <Badge variant="outline" className="ml-auto shrink-0">
              Text changed
            </Badge>
          )}
        </span>
        {comment.file ? (
          <pre className="bg-muted text-muted-foreground max-h-24 max-w-full overflow-auto rounded px-2 py-1 font-mono text-xs">
            {comment.code || comment.quote}
          </pre>
        ) : (
          <span className="text-muted-foreground line-clamp-3 border-l-2 pl-2 text-xs italic [overflow-wrap:anywhere]">
            {comment.quote}
          </span>
        )}
      </button>
      {editing ? (
        <div className="grid min-w-0 grid-cols-1 gap-2">
          <CommentEditor
            autoFocus
            reviewId={reviewId}
            value={body}
            onChange={setBody}
            images={images}
            onImages={setImages}
            onSubmit={() => {
              onEdit(body.trim(), images);
              setEditing(false);
            }}
          />
          <div className="flex justify-end gap-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setBody(comment.body);
                setImages(comment.attachments ?? []);
                setEditing(false);
              }}
            >
              Cancel
            </Button>
            <Button
              size="sm"
              disabled={!body.trim()}
              onClick={() => {
                onEdit(body.trim(), images);
                setEditing(false);
              }}
            >
              Save
            </Button>
          </div>
        </div>
      ) : (
        <div className="flex min-w-0 items-start gap-1">
          <div className="grid min-w-0 flex-1 gap-2">
            <p className="whitespace-pre-wrap [overflow-wrap:anywhere]">{comment.body}</p>
            {(comment.attachments ?? []).length > 0 && (
              <div className="flex flex-wrap gap-2">
                {(comment.attachments ?? []).map((a) => (
                  <ImageThumb key={a.file} reviewId={reviewId} image={a} />
                ))}
              </div>
            )}
          </div>
          {editable && (
            <>
              <Button variant="ghost" size="icon-xs" onClick={() => setEditing(true)} aria-label="Edit comment">
                <Pencil />
              </Button>
              <Button variant="ghost" size="icon-xs" onClick={onRemove} aria-label="Delete comment">
                <Trash2 />
              </Button>
            </>
          )}
        </div>
      )}
    </li>
  );
}

function StatusBadge({ review }: { review: Review }) {
  const round = review.kind === Kind.Plan && (review.round ?? 1) > 1 ? ` · round ${review.round}` : "";
  switch (review.decision) {
    case Decision.Approved:
      return <Badge variant="secondary">Approved{round}</Badge>;
    case Decision.Changes:
      return (
        <Badge variant="secondary">
          {review.origin === Origin.FromApp ? (review.sent ? "Picked up" : "Sent") : "Changes requested"}
          {round}
        </Badge>
      );
    case Decision.Dismissed:
      return <Badge variant="outline">Closed{round}</Badge>;
    default:
      return review.origin === Origin.FromAgent ? (
        <Badge>Awaiting decision{round}</Badge>
      ) : (
        <Badge variant="outline">Draft</Badge>
      );
  }
}

/** Names the agent behind a review, or a neutral fallback. */
export function agentLabel(r: Review): string {
  return r.client || "Your agent";
}

export function basename(p?: string) {
  if (!p) return "";
  const parts = p.split("/").filter(Boolean);
  return parts[parts.length - 1] ?? "";
}
