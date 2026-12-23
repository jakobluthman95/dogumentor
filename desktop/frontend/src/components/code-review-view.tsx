import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Browser, Events } from "@wailsio/runtime";
import { toast } from "sonner";
import { Bot, Camera, ChevronRight, ChevronUp, ChevronsDownUp, ChevronsUpDown, ExternalLink, FileCode2, Folder, GitPullRequest, History, Loader2, MessageSquare, PanelLeftClose, PanelLeftOpen, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Checkbox } from "@/components/ui/checkbox";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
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
import { dateTime } from "@/lib/format";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { CodeDiff, type NewCodeComment } from "@/components/code-diff";
import { agentLabel, ReviewPanel } from "@/components/review-panel";
import { PreviewButton } from "@/components/preview-button";
import { AgentReviewPanel } from "@/components/agent-review-panel";
import { A11yIndicator, clearCodeChecks, CodeA11yList, useCodeA11y } from "@/components/code-a11y";
import { clearJobs } from "@/lib/a11y-jobs";

const previewOffered = (path: string) => /\.(vue|svelte|jsx|tsx|astro|html?|hbs|njk|erb|twig|liquid)$/i.test(path);
import {
  CodeReviewService,
  Decision,
  errorMessage,
  Origin,
  ReviewService,
  type CodeSession,
  type Comment,
  type FileChange,
  type FileVersions,
  type PRInfo,
  type Review,
  type Target,
  type Thread,
} from "@/lib/api";
import { reanchor } from "@/lib/code-anchor";
import { codeTree } from "@/lib/code-tree";
import type { TreeNode } from "@/lib/tree";
import { useReview } from "@/lib/use-review";
import { cn } from "@/lib/utils";
import { WorkerPoolContextProvider } from "@pierre/diffs/react";
import { diffHighlighter, diffPool } from "@/lib/diff-worker";

const statusLetter: Record<string, [string, string]> = {
  added: ["A", "text-success"],
  untracked: ["U", "text-success"],
  modified: ["M", "text-warning"],
  renamed: ["R", "text-info"],
  deleted: ["D", "text-danger"],
};

const sectionId = (path: string) => "file-" + encodeURIComponent(path);

export function CodeReviewView({ root }: { root: string }) {
  return (
    <WorkerPoolContextProvider poolOptions={diffPool} highlighterOptions={diffHighlighter}>
      <ReviewBody root={root} />
    </WorkerPoolContextProvider>
  );
}

function ReviewBody({ root }: { root: string }) {
  const [session, setSession] = useState<CodeSession | null>(null);
  const [error, setError] = useState("");
  const [review, setReview] = useState<Review | null>(null);
  const [pr, setPR] = useState<PRInfo | null>(null);
  const [prError, setPRError] = useState("");
  const [showThreads, setShowThreads] = useState(true);
  const [targets, setTargets] = useState<Target[]>([]);
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  const [viewed, setViewed] = useState<Set<string>>(new Set());
  const [treeOpen, setTreeOpen] = useState(true);
  const [drawer, setDrawer] = useState(false);
  const [agentOpen, setAgentOpen] = useState(false);
  const [current, setCurrent] = useState<string | null>(null);
  const jumping = useRef<(() => void) | null>(null);
  useEffect(() => () => jumping.current?.(), []);
  const [confirmSnapshot, setConfirmSnapshot] = useState(false);
  const scrollRef = useRef<HTMLDivElement>(null);
  const rv = useReview(review);

  async function takeSnapshot() {
    try {
      const info = await CodeReviewService.TakeSnapshot(root);
      toast.success(`Saved a snapshot of ${info.files} files. The review now shows changes from here on.`);
      setConfirmSnapshot(false);
      load();
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  const load = useCallback(
    async (base = "") => {
      setError("");
      try {
        const s = await CodeReviewService.Open(root, base);
        if (s) setSession(s);
      } catch (err) {
        setError(errorMessage(err));
      }
    },
    [root],
  );

  useEffect(() => {
    setSession(null);
    setReview(null);
    setPR(null);
    setViewed(new Set());
    setCollapsed(new Set());
    load();
    CodeReviewService.Active(root).then((r) => setReview(r ?? null));
    CodeReviewService.PullRequest(root)
      .then((p) => setPR(p ?? null))
      .catch((err) => setPRError(errorMessage(err)));
    ReviewService.Targets().then((t) => setTargets(t ?? []));
  }, [root, load]);

  useEffect(() => {
    const off = Events.On("review:changed", async () => {
      const r = await CodeReviewService.Active(root);
      setReview((cur) => (r && (!cur || r.id !== cur.id) ? r : cur));
    });
    return () => off();
  }, [root]);

  const files = session?.files ?? [];

  useEffect(() => {
    const scroller = scrollRef.current;
    if (!scroller || files.length === 0) return;
    const io = new IntersectionObserver(
      (entries) => {
        const top = entries
          .filter((e) => e.isIntersecting)
          .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)[0];
        if (top && !jumping.current) setCurrent((top.target as HTMLElement).dataset.path ?? null);
      },
      { root: scroller, rootMargin: "0px 0px -70% 0px" },
    );
    scroller.querySelectorAll("[data-path]").forEach((el) => io.observe(el));
    return () => io.disconnect();
  }, [files]);

  const comments = rv.comments;
  const commentCount = useMemo(() => {
    const m = new Map<string, number>();
    for (const c of comments) if (c.file) m.set(c.file, (m.get(c.file) ?? 0) + 1);
    if (showThreads)
      for (const t of pr?.feedback?.threads ?? [])
        if (!comments.some((c) => c.id === "gh:" + t.id)) m.set(t.path, (m.get(t.path) ?? 0) + 1);
    return m;
  }, [comments, pr, showThreads]);
  const includedThreads = useMemo(
    () => new Set(comments.filter((c) => c.id.startsWith("gh:")).map((c) => c.id.slice(3))),
    [comments],
  );

  async function ensureReview(): Promise<Review | null> {
    if (review) return review;
    try {
      const r = await CodeReviewService.Start(root, session?.base.ref ?? "");
      setReview(r ?? null);
      return r ?? null;
    } catch (err) {
      toast.error(errorMessage(err));
      return null;
    }
  }

  async function addComments(added: Comment[]) {
    const r = await ensureReview();
    if (!r) return;
    if (review) {
      rv.change([...comments, ...added], rv.note);
      return;
    }
    const next = [...(r.comments ?? []), ...added];
    await ReviewService.Update(r.id, next, r.note ?? "");
    setReview({ ...r, comments: next });
  }

  function addComment(file: FileChange, c: NewCodeComment) {
    const lines = c.startLine === c.endLine ? `${c.endLine}` : `${c.startLine}-${c.endLine}`;
    addComments([
      {
        id: crypto.randomUUID(),
        file: file.path,
        side: c.side,
        startLine: c.startLine,
        endLine: c.endLine,
        code: c.code,
        body: c.body,
        attachments: c.attachments,
        quote: c.code,
        section: `${file.path}:${lines}${c.side === "old" ? " (old)" : ""}`,
      },
    ]);
  }

  function removeComment(id: string) {
    rv.change(
      comments.filter((c) => c.id !== id),
      rv.note,
    );
  }

  function includeThread(t: Thread) {
    const first = t.comments?.[0];
    addComments([
      {
        id: "gh:" + t.id,
        file: t.path,
        side: t.side,
        startLine: t.startLine || t.line,
        endLine: t.line,
        body: (t.comments ?? []).map((c) => `@${c.author}: ${c.body}`).join("\n\n"),
        author: "github:" + (first?.author ?? "ghost"),
        url: first?.url ?? "",
        quote: "",
        section: `${t.path}:${t.line} (from the PR)`,
      },
    ]);
  }

  function toggleReviewSummary(id: string, author: string, state: string, body: string, url: string, include: boolean) {
    if (!include) return removeComment(id);
    const label = state === "CHANGES_REQUESTED" ? "requested changes" : "commented";
    addComments([
      { id, body: body || "(no text)", author: "github:" + author, url, quote: "", section: `@${author} ${label} on the PR` },
    ]);
  }

  function jumpTo(path: string) {
    setCollapsed((c) => {
      const n = new Set(c);
      n.delete(path);
      return n;
    });
    setCurrent(path);
    jumping.current?.();
    const scroller = scrollRef.current;
    if (!scroller) return;
    let frame = 0;
    let stable = 0;
    const started = performance.now();
    const stop = () => {
      cancelAnimationFrame(frame);
      scroller.removeEventListener("wheel", stop);
      jumping.current = null;
    };
    jumping.current = stop;
    scroller.addEventListener("wheel", stop, { passive: true });
    const align = () => {
      const el = document.getElementById(sectionId(path));
      if (!el) return stop();
      const off = el.getBoundingClientRect().top - scroller.getBoundingClientRect().top;
      if (Math.abs(off) > 1) {
        scroller.scrollTop += off;
        stable = 0;
      } else stable++;
      if (stable >= 8 || performance.now() - started > 1500) return stop();
      frame = requestAnimationFrame(align);
    };
    frame = requestAnimationFrame(align);
  }

  function toggleCollapsed(path: string) {
    setCollapsed((c) => {
      const n = new Set(c);
      if (n.has(path)) n.delete(path);
      else n.add(path);
      return n;
    });
  }

  function toggleViewed(path: string, v: boolean) {
    setViewed((s) => {
      const n = new Set(s);
      if (v) n.add(path);
      else n.delete(path);
      return n;
    });
    setCollapsed((c) => {
      const n = new Set(c);
      if (v) n.add(path);
      else n.delete(path);
      return n;
    });
  }

  async function changeBase(base: string) {
    await CodeReviewService.RememberBase(root, base).catch(() => {});
    load(base);
  }

  async function submit(decision: Decision, mode: string, target: string) {
    const done = await rv.submit(decision, mode, target);
    if (!done) return;
    clearJobs(root);
    clearCodeChecks(root);
    const who = review ? agentLabel(review) : "the agent";
    if (done.note) toast.info(done.note);
    else if (review?.origin === Origin.FromApp) {
      const where = targets.find((t) => t.id === target);
      toast.success(
        `Review sent to ${where?.label ?? "any agent"}. It arrives ${where?.delivery ?? "when an agent next checks"}.`,
      );
    } else if (decision === Decision.Approved) toast.success(`Told ${who} the changes look good`);
    else if (decision === Decision.Changes) toast.success(`Sent your comments to ${who}`);
    setDrawer(false);
    setReview(null);
  }

  if (error) {
    return (
      <Empty className="flex-1">
        <EmptyHeader>
          <EmptyTitle>Can't open this repo</EmptyTitle>
          <EmptyDescription>{error}</EmptyDescription>
        </EmptyHeader>
        <Button variant="outline" size="sm" onClick={() => load()}>
          Try again
        </Button>
      </Empty>
    );
  }
  if (!session) {
    return (
      <div className="text-muted-foreground flex flex-1 items-center justify-center">
        <Loader2 className="animate-spin" />
      </div>
    );
  }

  const editable = !review || review.decision === Decision.Open;
  const candidates = Array.from(new Set([session.base.ref, ...(session.candidates ?? [])]));
  const agentWaiting = !!review && review.origin === Origin.FromAgent && review.decision === Decision.Open;
  const allCollapsed = files.length > 0 && files.every((f) => collapsed.has(f.path));
  const totals = files.reduce((a, f) => [a[0] + f.additions, a[1] + f.deletions], [0, 0]);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b px-3 py-2 text-sm">
        <Tooltip>
          <TooltipTrigger asChild>
            <Button variant="ghost" size="icon-sm" onClick={() => setTreeOpen((o) => !o)} aria-label="Toggle the file tree">
              {treeOpen ? <PanelLeftClose /> : <PanelLeftOpen />}
            </Button>
          </TooltipTrigger>
          <TooltipContent>{treeOpen ? "Hide files" : "Show files"}</TooltipContent>
        </Tooltip>
        <span className="font-medium">{session.name}</span>
        {session.folder ? (
          <>
            <Badge variant="outline">
              <Folder />
              Not a git repo
            </Badge>
            <span className="text-muted-foreground text-xs">
              {session.snapshot
                ? `compared with the snapshot from ${dateTime(session.snapshot.taken)}`
                : "no snapshot yet, so every file shows as new"}
            </span>
            <Button variant="outline" size="sm" className="h-7" onClick={() => setConfirmSnapshot(true)}>
              <Camera />
              {session.snapshot ? "New snapshot" : "Start tracking"}
            </Button>
          </>
        ) : (
          <>
            <span className="text-muted-foreground truncate">{session.branch || "detached"} →</span>
            <Select value={session.base.ref} onValueChange={changeBase}>
              <SelectTrigger size="sm" className="h-7 w-auto min-w-32">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {candidates.map((c) => (
                  <SelectItem key={c} value={c}>
                    {c}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <span className="text-muted-foreground text-xs">{session.base.reason}</span>
          </>
        )}
        {session.folder ? null : pr?.pr ? (
          <Badge variant="secondary" className="cursor-pointer" onClick={() => Browser.OpenURL(pr.pr!.url)}>
            <GitPullRequest />#{pr.pr.number}
            <ExternalLink />
          </Badge>
        ) : prError ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <Badge variant="outline">PR unavailable</Badge>
            </TooltipTrigger>
            <TooltipContent>{prError}</TooltipContent>
          </Tooltip>
        ) : null}
        {review && (review.round ?? 1) > 1 && <Badge>Round {review.round}</Badge>}
        <div className="ml-auto flex items-center gap-1">
          <span className="text-muted-foreground mr-2 font-mono text-xs">
            {files.length} files <span className="text-success">+{totals[0]}</span>{" "}
            <span className="text-danger">−{totals[1]}</span>
          </span>
          {!session.folder && (
            <Button variant={agentOpen ? "secondary" : "ghost"} size="sm" onClick={() => setAgentOpen((o) => !o)}>
              <Bot />
              Agent review
            </Button>
          )}
          {!session.folder && pr?.feedback && (pr.feedback.threads?.length ?? 0) > 0 && (
            <Button variant={showThreads ? "secondary" : "ghost"} size="sm" onClick={() => setShowThreads((s) => !s)}>
              <MessageSquare />
              PR comments
            </Button>
          )}
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon-sm"
                onClick={() => setCollapsed(allCollapsed ? new Set() : new Set(files.map((f) => f.path)))}
                aria-label={allCollapsed ? "Expand all" : "Collapse all"}
              >
                {allCollapsed ? <ChevronsUpDown /> : <ChevronsDownUp />}
              </Button>
            </TooltipTrigger>
            <TooltipContent>{allCollapsed ? "Expand all" : "Collapse all"}</TooltipContent>
          </Tooltip>
          <Button
            variant="ghost"
            size="icon-sm"
            onClick={() => load(session.base.reason === "chosen" ? session.base.ref : "")}
            aria-label="Refresh"
          >
            <RefreshCw />
          </Button>
        </div>
      </div>

      <div className="flex min-h-0 flex-1">
        {treeOpen && (
          <aside className="flex w-64 shrink-0 flex-col overflow-y-auto border-r py-1.5 text-xs">
            {codeTree(files.map((f) => f.path)).map((n) => (
              <TreeRow
                key={n.path}
                node={n}
                depth={0}
                files={files}
                current={current}
                viewed={viewed}
                counts={commentCount}
                onPick={jumpTo}
              />
            ))}
            {(pr?.feedback?.reviews?.length ?? 0) > 0 && (
              <div className="mt-2 grid gap-2 border-t px-3 pt-3">
                <span className="text-muted-foreground font-medium">Reviews on the PR</span>
                {pr!.feedback!.reviews!.map((r) => {
                  const id = "ghr:" + r.url;
                  return (
                    <label key={r.url} className="flex cursor-pointer items-start gap-2">
                      <Checkbox
                        checked={comments.some((c) => c.id === id)}
                        disabled={!editable}
                        onCheckedChange={(v) => toggleReviewSummary(id, r.author, r.state, r.body, r.url, v === true)}
                      />
                      <span className="grid gap-0.5">
                        <span>
                          <span className="font-medium">@{r.author}</span>{" "}
                          {r.state === "CHANGES_REQUESTED" ? "requested changes" : r.state.toLowerCase().replace("_", " ")}
                        </span>
                        {r.body && <span className="text-muted-foreground line-clamp-3">{r.body}</span>}
                      </span>
                    </label>
                  );
                })}
              </div>
            )}
          </aside>
        )}

        <div ref={scrollRef} data-code-scroll className="min-w-0 flex-1 overflow-y-auto">
          {files.length === 0 ? (
            <p className="text-muted-foreground p-6 text-sm">
              {session.folder
                ? session.snapshot
                  ? `No changes since the snapshot from ${dateTime(session.snapshot.taken)}.`
                  : "This folder has no files to review."
                : `No changes against ${session.base.ref}.`}
            </p>
          ) : (
            files.map((f) => (
              <FileSection
                key={f.path}
                file={f}
                session={session}
                scrollRoot={scrollRef}
                collapsed={collapsed.has(f.path)}
                viewed={viewed.has(f.path)}
                comments={comments.filter((c) => c.file === f.path)}
                threads={showThreads ? (pr?.feedback?.threads ?? []).filter((t) => t.path === f.path) : []}
                includedThreads={includedThreads}
                previousReview={review?.previousId}
                editable={editable}
                activeId={rv.activeId}
                commentCount={commentCount.get(f.path) ?? 0}
                onToggle={() => toggleCollapsed(f.path)}
                onViewed={(v) => toggleViewed(f.path, v)}
                onAdd={(c) => addComment(f, c)}
                onRemove={removeComment}
                onSelect={rv.setActiveId}
                onToggleThread={(t) => includeThread(t)}
                reviewId={review?.id}
                resolveReview={async () => (await ensureReview())?.id ?? null}
                targets={targets}
              />
            ))
          )}
        </div>
        {agentOpen && !session.folder && (
          <AgentReviewPanel
            session={session}
            targets={targets}
            onJump={(file) => jumpTo(file)}
            onFilesChanged={() => load(session.base.reason === "chosen" ? session.base.ref : "")}
            onClose={() => setAgentOpen(false)}
          />
        )}
      </div>

      <div className="flex items-center gap-3 border-t px-4 py-2 text-sm">
        {agentWaiting ? (
          <span>
            <span className="font-medium">{agentLabel(review!)}</span>
            <span className="text-muted-foreground"> is waiting for your review</span>
          </span>
        ) : comments.length === 0 ? (
          <span className="text-muted-foreground">
            Hover a line and click <b>+</b> to comment. Drag from <b>+</b> to comment on a range.
          </span>
        ) : null}
        {comments.length > 0 && (
          <Button variant="ghost" size="sm" onClick={() => setDrawer(true)} title="Show all comments">
            <MessageSquare />
            {comments.length} {comments.length === 1 ? "comment" : "comments"}
            <ChevronUp className="opacity-60" />
          </Button>
        )}
        {(agentWaiting || comments.length > 0) && (
          <Button size="sm" className="ml-auto" onClick={() => setDrawer(true)}>
            {comments.length > 0 ? "Send my comments…" : "Answer the agent…"}
          </Button>
        )}
      </div>

      <Sheet open={drawer} onOpenChange={setDrawer}>
        <SheetContent side="right" showCloseButton={false} className="w-[400px] gap-0 p-0 sm:max-w-[440px]">
          <SheetTitle className="sr-only">Review</SheetTitle>
          {review && (
            <ReviewPanel
              review={review}
              comments={comments}
              note={rv.note}
              missing={[]}
              activeId={rv.activeId}
              targets={targets}
              busy={rv.busy}
              onSelect={(id) => {
                rv.setActiveId(id);
                const c = comments.find((x) => x.id === id);
                if (c?.file) {
                  setDrawer(false);
                  jumpTo(c.file);
                }
              }}
              onChange={rv.change}
              onSubmit={submit}
              onDiscard={async () => {
                await ReviewService.Discard(review.id).catch((err) => toast.error(errorMessage(err)));
                setDrawer(false);
                setReview(null);
              }}
              onCopy={rv.copy}
              onClose={() => setDrawer(false)}
              closeLabel="Close panel"
            />
          )}
        </SheetContent>
      </Sheet>
      <AlertDialog open={confirmSnapshot} onOpenChange={setConfirmSnapshot}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{session.snapshot ? "Take a new snapshot?" : "Start tracking this folder?"}</AlertDialogTitle>
            <AlertDialogDescription>
              Dogumentor saves a copy of the folder&apos;s files as they are now. From then on, this review shows only
              what changes after this moment.
              {session.snapshot && " The current changes stop showing, because they become part of the new baseline."}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction onClick={takeSnapshot}>{session.snapshot ? "Take snapshot" : "Start tracking"}</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}

function TreeRow({
  node,
  depth,
  files,
  current,
  viewed,
  counts,
  onPick,
}: {
  node: TreeNode;
  depth: number;
  files: FileChange[];
  current: string | null;
  viewed: Set<string>;
  counts: Map<string, number>;
  onPick: (path: string) => void;
}) {
  const [open, setOpen] = useState(true);
  if (node.children) {
    return (
      <>
        <button
          type="button"
          style={{ paddingLeft: 8 + depth * 12 }}
          className="hover:bg-accent flex w-full items-center gap-1.5 py-1 pr-2 text-left"
          onClick={() => setOpen((o) => !o)}
        >
          <ChevronRight className={cn("size-3 shrink-0 transition-transform", open && "rotate-90")} />
          <Folder className="text-muted-foreground size-3.5 shrink-0" />
          <span className="truncate" title={node.path}>
            {node.name}
          </span>
        </button>
        {open &&
          node.children.map((c) => (
            <TreeRow
              key={c.path}
              node={c}
              depth={depth + 1}
              files={files}
              current={current}
              viewed={viewed}
              counts={counts}
              onPick={onPick}
            />
          ))}
      </>
    );
  }
  const f = files.find((x) => x.path === node.path);
  const [letter, color] = statusLetter[f?.status ?? ""] ?? ["?", ""];
  const n = counts.get(node.path) ?? 0;
  return (
    <button
      type="button"
      style={{ paddingLeft: 8 + depth * 12 + 16 }}
      className={cn(
        "hover:bg-accent flex w-full items-center gap-1.5 py-1 pr-2 text-left",
        current === node.path && "bg-accent",
        viewed.has(node.path) && current !== node.path && "opacity-50",
      )}
      title={node.path}
      onClick={() => onPick(node.path)}
    >
      <FileCode2 className="text-muted-foreground size-3.5 shrink-0" />
      <span className="truncate">{node.name}</span>
      <span className="ml-auto flex shrink-0 items-center gap-1.5">
        {n > 0 && (
          <span className="text-muted-foreground flex items-center gap-0.5">
            <MessageSquare className="size-3" />
            {n}
          </span>
        )}
        <span className={cn("font-mono font-bold", color)}>{letter}</span>
      </span>
    </button>
  );
}

function FileSection(props: {
  file: FileChange;
  session: CodeSession;
  scrollRoot: React.RefObject<HTMLDivElement | null>;
  collapsed: boolean;
  viewed: boolean;
  comments: Comment[];
  threads: Thread[];
  includedThreads: Set<string>;
  previousReview?: string;
  editable: boolean;
  activeId: string | null;
  commentCount: number;
  onToggle: () => void;
  onViewed: (v: boolean) => void;
  onAdd: (c: NewCodeComment) => void;
  onRemove: (id: string) => void;
  onSelect: (id: string) => void;
  onToggleThread: (t: Thread) => void;
  reviewId?: string;
  resolveReview: () => Promise<string | null>;
  targets: Target[];
}) {
  const { file, session } = props;
  const ref = useRef<HTMLElement>(null);
  const [near, setNear] = useState(false);
  const [versions, setVersions] = useState<FileVersions | null>(null);
  const [previous, setPrevious] = useState<string | null>(null);
  const [since, setSince] = useState(false);

  const [diffHeight, setDiffHeight] = useState<number | null>(null);
  const a11y = useCodeA11y(session.root, file.path, versions);
  const [a11yOpen, setA11yOpen] = useState(false);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const io = new IntersectionObserver(
      (e) => {
        if (!e.some((x) => x.isIntersecting)) return;
        setNear(true);
        io.disconnect();
      },
      { root: props.scrollRoot.current, rootMargin: "1200px 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [props.scrollRoot]);

  useEffect(() => setVersions(null), [session.root, session.mergeBase, file, props.previousReview]);

  useEffect(() => {
    if (!near || props.collapsed || versions) return;
    let live = true;
    CodeReviewService.Versions(session.root, session.mergeBase, file).then((v) => live && setVersions(v));
    if (props.previousReview) {
      CodeReviewService.Previous(props.previousReview, file.path).then(([c, ok]) => live && setPrevious(ok ? c : null));
    }
    return () => {
      live = false;
    };
  }, [near, props.collapsed, versions, session.root, session.mergeBase, file, props.previousReview]);

  const [letter, color] = statusLetter[file.status] ?? ["?", ""];
  const placed = props.comments.map((c) => ({
    c,
    at: versions && !versions.error ? reanchor(c.side === "old" ? versions.old : versions.new, c) : c,
  }));
  const shown = placed.flatMap((p) => (p.at ? [p.at] : []));
  const lost = placed.filter((p) => !p.at).map((p) => p.c);
  const showSince = since && previous !== null;
  const slash = file.path.lastIndexOf("/");

  return (
    <section id={sectionId(file.path)} data-path={file.path} ref={ref} className="border-b">
      <header className="bg-background/95 sticky top-0 z-20 flex items-center gap-2 border-b px-3 py-1.5 text-xs backdrop-blur">
        <button
          type="button"
          onClick={props.onToggle}
          className="flex min-w-0 items-center gap-2 text-left"
          title={file.oldPath ? `${file.oldPath} → ${file.path}` : file.path}
        >
          <ChevronRight className={cn("size-3.5 shrink-0 transition-transform", !props.collapsed && "rotate-90")} />
          <span className={cn("font-mono font-bold", color)}>{letter}</span>
          <span className="truncate font-mono">
            <span className="text-muted-foreground">{slash >= 0 ? file.path.slice(0, slash + 1) : ""}</span>
            {file.path.slice(slash + 1)}
          </span>
        </button>
        {!file.binary && (
          <span className="shrink-0 font-mono">
            <span className="text-success">+{file.additions}</span>{" "}
            <span className="text-danger">−{file.deletions}</span>
          </span>
        )}
        {props.commentCount > 0 && (
          <span className="text-muted-foreground flex shrink-0 items-center gap-0.5">
            <MessageSquare className="size-3" />
            {props.commentCount}
          </span>
        )}
        {previous !== null && previous !== versions?.new && (
          <Button variant={since ? "secondary" : "outline"} size="sm" className="h-6 text-xs" onClick={() => setSince((s) => !s)}>
            <History />
            {since ? "Showing changes since your review" : "Changed since your review"}
          </Button>
        )}
        <A11yIndicator a11y={a11y} root={session.root} file={file.path} open={a11yOpen} onToggle={() => setA11yOpen((o) => !o)} />
        <PreviewButton
          file={file}
          session={session}
          targets={props.targets}
          onAddComment={
            props.editable
              ? (line, body) =>
                  props.onAdd({ side: "new", startLine: line, endLine: line, code: versions?.new.split("\n")[line - 1] ?? "", body, attachments: [] })
              : undefined
          }
        />
        <label className="text-muted-foreground ml-auto flex shrink-0 cursor-pointer items-center gap-1.5">
          <Checkbox checked={props.viewed} onCheckedChange={(v) => props.onViewed(v === true)} />
          Viewed
        </label>
      </header>
      {!props.collapsed && (
        <>
          {a11yOpen && (
            <CodeA11yList
              a11y={a11y}
              root={session.root}
              file={file.path}
              previewOffered={previewOffered(file.path)}
              lines={versions?.new.split("\n") ?? []}
              onAddComment={
                props.editable
                  ? (start, end, code, body) => props.onAdd({ side: "new", startLine: start, endLine: end, code, body, attachments: [] })
                  : undefined
              }
            />
          )}
          {lost.length > 0 && (
            <p className="text-muted-foreground border-b px-4 py-1.5 text-xs">
              The code {lost.length === 1 ? "1 comment refers to is" : `${lost.length} comments refer to is`} no longer in
              this file; {lost.length === 1 ? "it stays" : "they stay"} in your review.
            </p>
          )}
          {!near || !versions ? (
            <div
              className="text-muted-foreground flex items-center justify-center"
              style={{ height: diffHeight ?? Math.min(600, 60 + (file.additions + file.deletions) * 19) }}
            >
              {near && <Loader2 className="animate-spin" />}
            </div>
          ) : versions.error ? (
            <p className="text-muted-foreground px-4 py-3 text-sm">{versions.error}</p>
          ) : (
            <CodeDiff
              key={showSince ? "since" : "base"}
              path={file.path}
              original={showSince ? previous! : versions.old}
              modified={versions.new}
              comments={showSince ? [] : shown}
              threads={showSince ? [] : props.threads}
              includedThreads={props.includedThreads}
              editable={props.editable && !showSince}
              activeId={props.activeId}
              onAdd={props.onAdd}
              onRemove={props.onRemove}
              onSelect={props.onSelect}
              onToggleThread={(t, include) => include && props.onToggleThread(t)}
              onHeight={setDiffHeight}
              reviewId={props.reviewId}
              resolveReview={props.resolveReview}
            />
          )}
        </>
      )}
    </section>
  );
}
