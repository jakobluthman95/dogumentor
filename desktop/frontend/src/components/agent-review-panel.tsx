import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";
import { useTheme } from "next-themes";
import { MultiFileDiff, type FileDiffOptions } from "@pierre/diffs/react";
import {
  Bot,
  Check,
  ChevronRight,
  CircleAlert,
  CircleCheck,
  CircleDot,
  CircleX,
  Copy,
  FileText,
  Lightbulb,
  Loader2,
  Search,
  ShieldAlert,
  Undo2,
  UserPen,
  Wand2,
  Wrench,
  X,
} from "lucide-react";
import { TargetName, TargetOptions } from "@/components/target-options";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Textarea } from "@/components/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { AskToFixDialog } from "@/components/ask-to-fix";
import { InlineCode } from "@/components/inline-code";
import { Pre } from "@/components/pre";
import { ResolveControls } from "@/components/resolve-finding";
import { PersonChecks, reviewFindings, StandingCard } from "@/components/review-standing";
import { RepoInstructionsDialog, useRepoInstructions } from "@/components/repo-review-instructions";
import {
  errorMessage,
  PRService,
  ReviewService,
  type AgentReview,
  type Applied,
  type CodeSession,
  type Finding,
  type ReviewStep,
  type Standing,
  type StaticFinding,
  type Target,
} from "@/lib/api";
import { diffThemes, diffThemeType } from "@/lib/diff-theme";
import { relativeTime } from "@/lib/format";
import { cn } from "@/lib/utils";

const copyTarget = "copy";

const recommendationInfo: Record<string, { label: string; className: string; icon: typeof Check }> = {
  approve: { label: "Approve", className: "bg-success/15 text-success border-success/30", icon: CircleCheck },
  approve_with_suggestions: { label: "Approve with suggestions", className: "bg-success/10 text-success border-success/30", icon: Lightbulb },
  needs_closer_look: { label: "Needs a closer look", className: "bg-warning/15 text-warning border-warning/30", icon: Search },
  changes_needed: { label: "Changes needed", className: "bg-danger/15 text-danger border-danger/30", icon: CircleX },
};

const riskClass: Record<string, string> = {
  low: "bg-success/15 text-success border-success/30",
  medium: "bg-warning/15 text-warning border-warning/30",
  high: "bg-danger/15 text-danger border-danger/30",
};

const severities = ["critical", "high", "medium", "low"];

const bySeverity = (a: Finding, b: Finding) => severities.indexOf(a.severity) - severities.indexOf(b.severity);

const findingAnchor = (job: string, finding: string) => `finding-${job}-${finding}`;

const severityClass: Record<string, string> = {
  critical: "bg-danger text-white border-danger",
  high: "bg-danger/15 text-danger border-danger/30",
  medium: "bg-warning/15 text-warning border-warning/30",
  low: "bg-muted text-muted-foreground",
  problem: "bg-danger/15 text-danger border-danger/30",
  warning: "bg-warning/15 text-warning border-warning/30",
  info: "bg-muted text-muted-foreground",
};

const outcomeClass: Record<string, string> = {
  ok: "bg-success border-success",
  concern: "bg-warning border-warning",
  finding: "bg-danger border-danger",
};

const statusLabel: Record<string, string> = {
  requested: "Waiting for the agent",
  reviewing: "Reviewing",
  done: "Done",
  cancelled: "Cancelled",
};

const where = (file?: string, start?: number, end?: number) =>
  !file ? "Across the change" : start ? `${file}:${start}${end && end > start ? `-${end}` : ""}` : file;

export function AgentReviewPanel({
  session,
  targets,
  onJump,
  onFilesChanged,
  onClose,
}: {
  session: CodeSession;
  targets: Target[];
  onJump: (file: string, line?: number) => void;
  onFilesChanged: () => void;
  onClose: () => void;
}) {
  const [standing, setStanding] = useState<Standing | null>(null);
  const [starting, setStarting] = useState<"changes" | "full" | null>(null);
  const filesChanged = useRef(onFilesChanged);
  filesChanged.current = onFilesChanged;

  const load = useCallback(
    () =>
      PRService.ReviewStanding(session.root, session.base.ref)
        .then((s) => setStanding(s))
        .catch((err) => {
          toast.error(errorMessage(err));
          setStanding((s) => s ?? ({ state: "none", review: null, changed: [] } as Standing));
        }),
    [session],
  );
  useEffect(() => {
    load();
    window.addEventListener("focus", load);
    return () => window.removeEventListener("focus", load);
  }, [load]);

  const job = standing?.review ?? null;
  const live = standing?.state === "working";
  useEffect(() => {
    if (!live) return;
    const t = setInterval(load, 2000);
    return () => clearInterval(t);
  }, [live, load]);

  const waitingForFix = standing?.state === "findings" && !!job && reviewFindings(job).some((f) => f.asked && !f.resolution);
  useEffect(() => {
    if (!waitingForFix) return;
    const t = setInterval(load, 10_000);
    return () => clearInterval(t);
  }, [waitingForFix, load]);

  const changedKey = standing && !live ? (standing.changed ?? []).join("\n") : null;
  const seenChanges = useRef<string | null>(null);
  useEffect(() => {
    if (changedKey === null) return;
    if (seenChanges.current !== null && seenChanges.current !== changedKey) filesChanged.current();
    seenChanges.current = changedKey;
  }, [changedKey]);

  const last = useRef<{ id: string; live: boolean } | null>(null);
  useEffect(() => {
    if (job && !live && last.current?.live && last.current.id === job.id) {
      toast.success("The agent's verdict is in", { description: recommendationInfo[job.verdict?.recommendation ?? ""]?.label });
    }
    last.current = job ? { id: job.id, live } : null;
  }, [job, live]);

  return (
    <aside className="bg-background flex w-[28rem] shrink-0 flex-col border-l">
      <div className="flex items-center gap-2 border-b px-3 py-2">
        <Bot className="text-muted-foreground size-4" />
        <span className="text-sm font-medium">Agent review</span>
        <Button variant="ghost" size="icon-sm" className="ml-auto" onClick={onClose} aria-label="Close agent review">
          <X />
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-x-hidden overflow-y-auto">
        {standing === null ? (
          <Loader2 className="text-muted-foreground m-4 animate-spin" />
        ) : job && (live || !starting) ? (
          <JobView standing={standing} job={job} onJump={onJump} onChanged={load} onFilesChanged={onFilesChanged} onReview={(only) => setStarting(only ? "changes" : "full")} />
        ) : (
          <StartForm
            session={session}
            targets={targets}
            changed={starting === "changes" ? (standing.changed ?? []) : null}
            again={!!job}
            onCancel={job ? () => setStarting(null) : undefined}
            onStarted={async () => {
              await load();
              setStarting(null);
            }}
          />
        )}
      </div>
    </aside>
  );
}

function StartForm({
  session,
  targets,
  changed,
  again,
  onStarted,
  onCancel,
}: {
  session: CodeSession;
  targets: Target[];
  changed: string[] | null;
  again: boolean;
  onStarted: () => void;
  onCancel?: () => void;
}) {
  const reachable = targets.filter((t) => t.id.startsWith("session:") || t.id.startsWith("orca:"));
  const [picked, setPicked] = useState<string | null>(null);
  const [authors, setAuthors] = useState<string[]>([]);
  const ids = reachable.map((t) => t.id).join("|");
  useEffect(() => {
    let live = true;
    ReviewService.LikelyAuthors(session.root)
      .then((a) => live && setAuthors(a ?? []))
      .catch(() => live && setAuthors([]));
    return () => {
      live = false;
    };
  }, [session.root, ids]);
  const first = reachable[0]?.id;
  const target = picked ?? (first && !authors.includes(first) ? first : copyTarget);
  const chosen = reachable.find((t) => t.id === target);
  const mayBeAuthor = authors.includes(target);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [checks, setChecks] = useState<StaticFinding[] | null>(null);

  useEffect(() => {
    let live = true;
    PRService.StaticChecks(session.root, session.mergeBase)
      .then((c) => live && setChecks(c ?? []))
      .catch(() => live && setChecks([]));
    return () => {
      live = false;
    };
  }, [session.root, session.mergeBase]);

  async function start() {
    setBusy(true);
    try {
      const res = await PRService.StartAgentReview(session.root, session.base.ref, note, target === copyTarget ? "" : target, !!changed);
      if (!res) return;
      if (res.delivery) {
        toast.success(res.delivery);
      } else {
        try {
          await navigator.clipboard.writeText(res.text);
          toast.success("Copied the request. Paste it into an agent connected to Dogumentor.", { duration: 8000 });
        } catch {
          toast.info("The review is ready. Copy the request from the panel and paste it into an agent.", { duration: 8000 });
        }
      }
      onStarted();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-4 p-4 text-sm">
      {again && (
        <p className="border-info/30 bg-info/10 rounded-md border px-3 py-2">
          {changed
            ? `Reviews only the ${changed.length === 1 ? "file" : `${changed.length} files`} changed since the last review. `
            : "Reviews every file again. "}
          The agent gets the earlier findings with your comments, so it doesn&apos;t report what you&apos;ve resolved.
        </p>
      )}
      <p className="text-muted-foreground">
        An agent reviews these changes against <b className="text-foreground">{session.base.ref}</b> and the
        repo&apos;s review instructions (<code>.github/copilot-instructions.md</code> and similar). You can follow
        each step here while it works, and you don&apos;t have to wait in the agent&apos;s chat. It finishes with a
        verdict, and suggested changes you can apply.
      </p>
      <div className="grid grid-cols-[minmax(0,1fr)] gap-2">
        <span className="font-medium">Dogumentor&apos;s own checks</span>
        {checks === null ? (
          <Loader2 className="text-muted-foreground size-4 animate-spin" />
        ) : checks.length === 0 ? (
          <span className="text-muted-foreground text-xs">Nothing found in the added lines.</span>
        ) : (
          <StaticList items={checks} compact />
        )}
        <span className="text-muted-foreground text-xs">These go to the agent, which confirms or dismisses each one.</span>
      </div>
      <YourInstructionsLine root={session.root} />
      <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
        <label className="font-medium" htmlFor="agent-review-note">
          Anything to focus on? <span className="text-muted-foreground font-normal">(optional)</span>
        </label>
        <Textarea
          id="agent-review-note"
          rows={3}
          value={note}
          placeholder="Something to look at more closely"
          onChange={(e) => setNote(e.target.value)}
        />
        <span className="text-muted-foreground text-xs">Your notes for this review come before all other instructions.</span>
      </div>
      <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
        <label className="font-medium" htmlFor="agent-review-target">
          Agent
        </label>
        <Select value={target} onValueChange={setPicked}>
          <SelectTrigger id="agent-review-target" className="w-full" aria-describedby="agent-review-target-help">
            <SelectValue>
              {chosen ? <TargetName target={chosen} /> : "Copy the request (paste it into a new session)"}
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            <TargetOptions targets={reachable} authors={authors} />
            <SelectItem value={copyTarget}>Copy the request (paste it into a new session)</SelectItem>
          </SelectContent>
        </Select>
        <div id="agent-review-target-help" aria-live="polite">
          {mayBeAuthor ? (
            <div className="border-warning/40 bg-warning/10 grid justify-items-start gap-2 rounded-md border px-3 py-2 text-xs">
              <span className="flex items-start gap-1.5">
                <CircleAlert className="text-warning mt-0.5 size-3.5 shrink-0" />
                <span>
                  <b>This session works in the same repo, so it may have written these changes.</b> An agent easily
                  misses its own mistakes. Copy the request and paste it into a new session instead.
                </span>
              </span>
              <Button variant="outline" size="sm" className="h-7" onClick={() => setPicked(copyTarget)}>
                <Copy />
                Copy the request instead
              </Button>
            </div>
          ) : (
            <span className="text-muted-foreground text-xs">
              Pick a session that didn&apos;t write this code. A fresh one catches more.
            </span>
          )}
        </div>
      </div>
      <div className="flex gap-2">
        <Button onClick={start} disabled={busy}>
          {busy ? <Loader2 className="animate-spin" /> : <Bot />}
          Start review
        </Button>
        {onCancel && (
          <Button variant="ghost" onClick={onCancel}>
            Cancel
          </Button>
        )}
      </div>
    </div>
  );
}

function JobView({
  standing,
  job,
  onJump,
  onChanged,
  onFilesChanged,
  onReview,
}: {
  standing: Standing;
  onReview: (onlyChanges: boolean) => void;
  job: AgentReview;
  onJump: (file: string, line?: number) => void;
  onChanged: () => void;
  onFilesChanged: () => void;
}) {
  const live = job.status === "requested" || job.status === "reviewing";
  const steps = (job.steps ?? []).filter((s): s is ReviewStep => !!s);

  async function copy() {
    try {
      await navigator.clipboard.writeText(await PRService.AgentReviewText(job.id));
      toast.success("Copied the request");
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function copySummary() {
    try {
      await navigator.clipboard.writeText(await PRService.AgentReviewSummary(job.id));
      toast.success("Copied the summary as Markdown. Dogumentor doesn't post it anywhere.");
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  const at = useRef("");
  function next() {
    const open = reviewFindings(job)
      .filter((f) => !f.resolution)
      .sort(bySeverity);
    const f = open[(open.findIndex((x) => x.id === at.current) + 1) % open.length];
    if (!f) return;
    at.current = f.id;
    onJump(f.file, f.startLine);
    const card = document.getElementById(findingAnchor(job.id, f.id));
    card?.scrollIntoView({ block: "start" });
    card?.focus({ preventScroll: true });
  }

  const about = (
    <>
      <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5 rounded-lg border p-3">
        <div className="flex items-center gap-2">
          {live ? <Loader2 className="text-info size-4 animate-spin" /> : job.status === "done" ? <CircleCheck className="text-success size-4" /> : <CircleX className="text-muted-foreground size-4" />}
          <span className="font-medium">{statusLabel[job.status] ?? job.status}</span>
          {job.agent && <span className="text-muted-foreground">· {job.agent}</span>}
          <span className="text-muted-foreground ml-auto text-xs">{relativeTime(job.requested)}</span>
        </div>
        <span className="text-muted-foreground truncate text-xs" title={job.title}>
          {job.pr ? `${job.repo}#${job.pr} · ` : ""}
          {job.title} · against {job.base}
        </span>
        <span className="text-muted-foreground text-xs">
          {job.files?.length ?? 0} files to review
          {(job.excluded?.length ?? 0) > 0 && ` · ${job.excluded!.length} left out (lock files, generated)`}
        </span>
        {((job.instructions?.length ?? 0) > 0 || job.yours) && (
          <div className="flex flex-wrap gap-1">
            {job.yours && (
              <Badge variant="outline" className="border-info/40 text-[11px]" title={`Your instructions for ${job.yours.repo}, as they were when the review started. They come before the repo's own files and the review guide.`}>
                <UserPen />
                Your instructions
              </Badge>
            )}
            {(job.instructions ?? []).map((f) => (
              <Badge key={f!.path} variant="outline" className="font-mono text-[11px]" title={f!.appliesTo ? `Applies to ${f!.appliesTo}` : "Applies to the whole repo"}>
                <FileText />
                {f!.path}
              </Badge>
            ))}
          </div>
        )}
        {job.note && <p className="text-muted-foreground border-l-2 pl-2 text-xs">{job.note}</p>}
        {live && (
          <div className="flex gap-1 pt-1">
            {job.status === "requested" && (
              <span className="text-muted-foreground mr-auto text-xs">
                No steps yet. If the agent didn&apos;t get the request, copy it and paste it in.
              </span>
            )}
            <Button variant="ghost" size="sm" className="h-7" onClick={copy}>
              <Copy />
              Copy request
            </Button>
            <Button
              variant="ghost"
              size="sm"
              className="h-7"
              onClick={() => PRService.CancelAgentReview(job.id).then(onChanged, (e) => toast.error(errorMessage(e)))}
            >
              Cancel
            </Button>
          </div>
        )}
      </div>

      <ReviewProgress job={job} steps={steps} />

      {steps.length > 0 && <Timeline steps={steps} live={live} onJump={onJump} />}
    </>
  );

  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-4 p-4 text-sm">
      {live ? (
        about
      ) : (
        <StandingCard
          standing={standing}
          recommendation={recommendationInfo[job.verdict?.recommendation ?? ""]?.label ?? ""}
          onNext={next}
          onReview={onReview}
          onCopy={copySummary}
          onJump={onJump}
        />
      )}
      <PersonChecks job={job} onChanged={onChanged} />
      {job.verdict && (
        <VerdictView job={job} onJump={onJump} onChanged={onChanged} onFilesChanged={onFilesChanged} />
      )}
      {!live && (
        <Collapsible>
          <CollapsibleTrigger className="group hover:text-foreground text-muted-foreground flex items-center gap-1.5 font-medium">
            <ChevronRight className="size-4 transition-transform group-data-[state=open]:rotate-90" />
            How the agent reviewed ({steps.length} {steps.length === 1 ? "check" : "checks"})
          </CollapsibleTrigger>
          <CollapsibleContent className="grid grid-cols-[minmax(0,1fr)] gap-4 pt-3">{about}</CollapsibleContent>
        </Collapsible>
      )}
      {!job.verdict && (job.static?.length ?? 0) > 0 && (
        <div className="grid grid-cols-[minmax(0,1fr)] gap-2">
          <span className="font-medium">Dogumentor&apos;s checks</span>
          <StaticList items={job.static!} />
        </div>
      )}
    </div>
  );
}

function YourInstructionsLine({ root }: { root: string }) {
  const { info, reload } = useRepoInstructions(root);
  const [open, setOpen] = useState(false);
  if (!info) return null;
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 rounded-md border px-3 py-2">
      <div className="grid min-w-0 gap-0.5">
        <span className="font-medium">Your instructions for {info.repo}</span>
        <span className="text-muted-foreground text-xs">
          {info.exists
            ? "Included. The agent reads them first, before the repo's own files."
            : "None yet. Add some to tell agents what matters most in this repo."}
        </span>
      </div>
      <Button variant="outline" size="sm" onClick={() => setOpen(true)}>
        {info.exists ? "Edit" : "Add"}
      </Button>
      <RepoInstructionsDialog root={root} name={info.repo} info={info} open={open} onOpenChange={setOpen} onChanged={reload} />
    </div>
  );
}

const quietAfter = 30_000;

// useQuiet says when nothing has been reported for a while since a time.
function useQuiet(since: string) {
  const [quiet, setQuiet] = useState(false);
  useEffect(() => {
    setQuiet(false);
    if (!since) return;
    const t = setTimeout(() => setQuiet(true), Math.max(0, Date.parse(since) + quietAfter - Date.now()));
    return () => clearTimeout(t);
  }, [since]);
  return quiet;
}

type PhaseState = "waiting" | "pending" | "active" | "complete" | "stopped";

const phaseIndex: Record<string, number> = { instructions: 0, review: 1, verdict: 2 };

function ReviewProgress({ job, steps }: { job: AgentReview; steps: ReviewStep[] }) {
  const files = (job.files ?? []).filter((f): f is string => !!f);
  const reviewedFiles = job.verdict
    ? job.verdict.coverage.reviewed + (job.verdict.coverage.skipped?.length ?? 0)
    : new Set(steps.map((s) => s.file).filter((f) => f && files.includes(f))).size;
  const total = files.length;
  const repoFiles = job.instructions?.length ?? 0;
  const quiet = useQuiet(job.status === "reviewing" && job.phase === "instructions" ? String(job.started ?? "") : "");

  let current = job.phase ? (phaseIndex[job.phase] ?? 0) : steps.length > 0 ? 1 : 0;
  if (job.status === "done") current = 3;
  const waiting = job.status === "requested";
  const stopped = job.status === "cancelled";

  const sources = [job.note && "your note", job.yours && "your instructions", repoFiles > 0 ? `${repoFiles} repo ${repoFiles === 1 ? "file" : "files"} with the review guide` : "the review guide"].filter(Boolean) as string[];
  const findings = job.verdict?.findings?.length ?? 0;
  const items: { label: string; detail: string; progress?: number }[] = [
    {
      label: "Reading instructions",
      detail: waiting ? "Waiting for the agent to pick up the request" : quiet ? "Nothing reported yet. The agent may already be reviewing." : sources.join(", ").replace(/^./, (c) => c.toUpperCase()),
    },
    {
      label: "Review in progress",
      detail: `${current === 1 && job.now ? `Now: ${job.now.split("/").pop()} · ` : ""}${Math.min(reviewedFiles, total)} of ${total} ${total === 1 ? "file" : "files"} · ${steps.length} ${steps.length === 1 ? "check" : "checks"}`,
      progress: total ? Math.min(reviewedFiles, total) / total : undefined,
    },
    {
      label: "Summarizing verdict",
      detail: current === 2 ? "Writing the verdict" : current > 2 ? `${findings} ${findings === 1 ? "finding" : "findings"}` : "",
    },
    {
      label: "Done",
      detail: job.verdict ? (recommendationInfo[job.verdict.recommendation]?.label ?? job.verdict.recommendation) : stopped ? "Cancelled" : "",
    },
  ];

  const stateOf = (i: number): PhaseState => {
    if (job.status === "done") return "complete";
    if (i < current) return "complete";
    if (i > current) return "pending";
    if (stopped) return "stopped";
    return waiting ? "waiting" : "active";
  };

  return (
    <div className="rounded-lg border p-3">
      <ol aria-label="Review progress" className="grid grid-cols-[minmax(0,1fr)]">
        {items.map((it, i) => {
          const state = stateOf(i);
          const last = i === items.length - 1;
          return (
            <li key={it.label} aria-current={state === "active" || state === "waiting" ? "step" : undefined} className="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-3">
              <div className="flex flex-col items-center">
                <PhaseIcon state={state} final={last} progress={i === 1 ? it.progress : undefined} />
                {!last && <span className={cn("my-1 w-px flex-1", state === "complete" ? "bg-success/60" : "bg-border")} />}
              </div>
              <div className={cn("grid min-w-0 gap-0.5 pt-0.5", !last && "pb-3")}>
                <span className={cn("font-medium", state === "pending" && "text-muted-foreground")}>
                  {it.label}
                  <span className="sr-only">
                    {state === "complete" ? " (done)" : state === "active" ? " (in progress)" : state === "waiting" ? " (waiting)" : state === "stopped" ? " (stopped)" : ""}
                  </span>
                </span>
                {it.detail && (state !== "pending" || i === 1) && (
                  <span className="text-muted-foreground truncate text-xs" title={it.detail}>
                    {state === "pending" && i === 1 ? `${total} ${total === 1 ? "file" : "files"} to review` : it.detail}
                  </span>
                )}
              </div>
            </li>
          );
        })}
      </ol>
    </div>
  );
}

function PhaseIcon({ state, final, progress }: { state: PhaseState; final: boolean; progress?: number }) {
  if (state === "complete") {
    return final ? (
      <span className="bg-success text-background flex size-6 items-center justify-center rounded-full">
        <Check className="size-3.5" strokeWidth={3} />
      </span>
    ) : (
      <span className="border-success text-success flex size-6 items-center justify-center rounded-full border-2">
        <Check className="size-3" strokeWidth={3} />
      </span>
    );
  }
  if (state === "stopped") {
    return (
      <span className="border-muted-foreground text-muted-foreground flex size-6 items-center justify-center rounded-full border-2">
        <X className="size-3" strokeWidth={3} />
      </span>
    );
  }
  if (state === "pending") return <span className="border-border size-6 rounded-full border-2" />;
  const r = 10;
  const circumference = 2 * Math.PI * r;
  const share = progress === undefined ? 0.28 : Math.max(0.08, progress);
  return (
    <svg viewBox="0 0 24 24" className="size-6" aria-hidden>
      <circle cx="12" cy="12" r={r} fill="none" strokeWidth="2.5" className="stroke-border" />
      <g className={cn("origin-center motion-safe:animate-spin", state === "waiting" && "[animation-duration:2.4s]")}>
        <circle
          cx="12"
          cy="12"
          r={r}
          fill="none"
          strokeWidth="2.5"
          strokeLinecap="round"
          strokeDasharray={`${share * circumference} ${circumference}`}
          className={cn("transition-[stroke-dasharray] duration-500", state === "waiting" ? "stroke-muted-foreground" : "stroke-info")}
          transform="rotate(-90 12 12)"
        />
      </g>
    </svg>
  );
}

function Timeline({ steps, live, onJump }: { steps: ReviewStep[]; live: boolean; onJump: (file: string, line?: number) => void }) {
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-2">
      <span className="font-medium">What the agent checked</span>
      <ol className="relative grid grid-cols-[minmax(0,1fr)] gap-0.5 border-l pl-4">
        {steps.map((s, i) => (
          <li key={i} className="relative">
            <span className={cn("absolute top-2 -left-[21px] size-2.5 rounded-full border-2", outcomeClass[s.outcome] ?? "bg-muted border-muted")} />
            <Tooltip delayDuration={150}>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  className="hover:bg-accent grid w-full grid-cols-[minmax(0,1fr)] gap-0.5 rounded-md px-2 py-1 text-left"
                  onClick={() => s.file && onJump(s.file, s.startLine)}
                >
                  <span className="line-clamp-2">
                    <InlineCode text={s.what} />
                  </span>
                  <span className="text-muted-foreground truncate font-mono text-[11px]">
                    {where(s.file, s.startLine, s.endLine)} · {relativeTime(s.at)}
                  </span>
                </button>
              </TooltipTrigger>
              <TooltipContent side="left" className="grid max-w-sm gap-1.5 p-3 text-xs">
                <span className="font-medium">{s.what}</span>
                <span className="opacity-80">{where(s.file, s.startLine, s.endLine)}</span>
                <span>
                  <b>Why:</b> {s.why}
                </span>
                <span>
                  <b>How:</b> {s.how}
                </span>
                {s.note && (
                  <span>
                    <b>Found:</b> {s.note}
                  </span>
                )}
                <span>
                  <b>Outcome:</b> {s.outcome}
                </span>
              </TooltipContent>
            </Tooltip>
          </li>
        ))}
        {live && (
          <li className="text-muted-foreground relative flex items-center gap-2 px-2 py-1 text-xs">
            <span className="bg-info absolute top-2.5 -left-[20px] size-2 animate-pulse rounded-full" />
            Working…
          </li>
        )}
      </ol>
    </div>
  );
}

function VerdictView({
  job,
  onJump,
  onChanged,
  onFilesChanged,
}: {
  job: AgentReview;
  onJump: (file: string, line?: number) => void;
  onChanged: () => void;
  onFilesChanged: () => void;
}) {
  const v = job.verdict!;
  const findings = (v.findings ?? []).filter((f): f is Finding => !!f);
  const sorted = [...findings].sort(
    (a, b) => Number(!!a.resolution) - Number(!!b.resolution) || bySeverity(a, b),
  );
  const resolvedCount = findings.filter((f) => f.resolution).length;
  const notes = new Map((v.static ?? []).map((n) => [n!.id, n!]));
  const [applied, setApplied] = useState<{ finding: Finding; result: Applied } | null>(null);
  const skipped = (v.coverage?.skipped ?? []).filter((x): x is NonNullable<typeof x> => !!x);

  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-4">
      <div className="grid grid-cols-[minmax(0,1fr)] gap-3">
        <span className="font-medium">
          {sorted.length === 0 ? "No findings" : `${sorted.length} ${sorted.length === 1 ? "finding" : "findings"}`}
          {resolvedCount > 0 && <span className="text-muted-foreground font-normal"> · {resolvedCount === sorted.length ? "all" : resolvedCount} resolved</span>}
        </span>
        {sorted.map((f) => (
          <FindingCard
            key={f.id}
            job={job}
            finding={f}
            onJump={onJump}
            onResolved={onChanged}
            onApplied={(result) => {
              setApplied({ finding: f, result });
              onChanged();
              onFilesChanged();
            }}
            onUndone={() => {
              onChanged();
              onFilesChanged();
            }}
          />
        ))}
      </div>

      <div className="grid grid-cols-[minmax(0,1fr)] gap-1">
        <span className="font-medium">Overview</span>
        <p className="text-muted-foreground whitespace-pre-wrap">
          <InlineCode text={v.overview} />
        </p>
      </div>

      <div className="grid grid-cols-[minmax(0,1fr)] gap-2 rounded-lg border p-3">
        <div className="flex items-center gap-2">
          <span className="font-medium">Risk</span>
          <Badge variant="outline" className={cn("capitalize", riskClass[v.risk?.level ?? ""])}>
            {v.risk?.level}
          </Badge>
        </div>
        <p className="text-muted-foreground">
          <InlineCode text={v.risk?.reason} />
        </p>
      </div>

      <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
        <span className="font-medium">Coverage</span>
        <span className="text-muted-foreground">
          Reviewed {v.coverage?.reviewed ?? 0} of {v.coverage?.total ?? 0} files
          {(job.excluded?.length ?? 0) > 0 && `, and left out ${job.excluded!.length} lock or generated files`}.
          {(job.unchanged?.length ?? 0) > 0 && ` ${job.unchanged!.length} more reviewed earlier and unchanged since.`}
        </span>
        {skipped.length > 0 && (
          <ul className="grid gap-1 text-xs">
            {skipped.map((sk) => (
              <li key={sk.path} className="grid grid-cols-[minmax(0,1fr)]">
                <button type="button" className="hover:text-foreground text-muted-foreground truncate text-left font-mono" onClick={() => onJump(sk.path)}>
                  Skipped {sk.path}
                </button>
                <span className="text-muted-foreground">{sk.reason}</span>
              </li>
            ))}
          </ul>
        )}
      </div>

      {(job.static?.length ?? 0) > 0 && (
        <div className="grid grid-cols-[minmax(0,1fr)] gap-2">
          <span className="font-medium">Dogumentor&apos;s checks</span>
          <StaticList items={job.static!} notes={notes} onJump={onJump} />
        </div>
      )}

      <AppliedDialog
        job={job}
        applied={applied}
        onClose={() => setApplied(null)}
        onUndone={() => {
          setApplied(null);
          onChanged();
          onFilesChanged();
        }}
      />
    </div>
  );
}

function FindingCard({
  job,
  finding: f,
  onJump,
  onApplied,
  onUndone,
  onResolved,
}: {
  job: AgentReview;
  finding: Finding;
  onJump: (file: string, line?: number) => void;
  onResolved: () => void;
  onApplied: (a: Applied) => void;
  onUndone: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const s = f.suggestion;
  const isApplied = !!s?.applied;
  const r = f.resolution;
  const [expanded, setExpanded] = useState(false);
  const [asking, setAsking] = useState(false);

  async function apply() {
    setBusy(true);
    try {
      const a = await PRService.ApplySuggestion(job.id, f.id);
      if (a) onApplied(a);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function undo() {
    setBusy(true);
    try {
      await PRService.UndoSuggestion(job.id, f.id);
      toast.success("Put the file back");
      onUndone();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <article id={findingAnchor(job.id, f.id)} tabIndex={-1} className={cn("focus-visible:ring-ring scroll-mt-3 outline-none focus-visible:ring-2 grid grid-cols-[minmax(0,1fr)] gap-2 rounded-lg border p-3", r && "bg-muted/30")}>
      <header className="grid grid-cols-[minmax(0,1fr)] gap-1">
        <div className="flex items-start gap-2">
          <span className={cn("font-medium", r && "text-muted-foreground")}>
            <InlineCode text={f.title} />
          </span>
          <Badge variant="outline" className={cn("ml-auto shrink-0 capitalize", severityClass[f.severity])}>
            {f.severity}
          </Badge>
        </div>
        <div className="text-muted-foreground flex items-center gap-2 text-xs">
          <span className="capitalize">{f.category}</span>
          <button type="button" className="hover:text-foreground truncate font-mono underline-offset-2 hover:underline" onClick={() => onJump(f.file, f.startLine)}>
            {where(f.file, f.startLine, f.endLine)}
          </button>
          {f.carried && <span className="shrink-0">· from an earlier review</span>}
          {!f.changed && <span className="shrink-0">· not on a changed line</span>}
        </div>
      </header>
      {r && (
        <div className="grid grid-cols-[minmax(0,1fr)] gap-1">
          <div className="flex items-center gap-1.5 text-xs">
            <CircleCheck className="text-success size-3.5" />
            <span>
              {r.kind === "applied" ? "Fixed with the suggested change" : r.kind === "not_needed" ? "Resolved as not needed" : "Resolved"} {relativeTime(r.at)}
            </span>
            <button
              type="button"
              aria-expanded={expanded}
              className="text-muted-foreground hover:text-foreground ml-auto underline-offset-2 hover:underline"
              onClick={() => setExpanded((x) => !x)}
            >
              {expanded ? "Hide details" : "Show details"}
            </button>
          </div>
          {r.comment && <p className="text-muted-foreground border-l-2 pl-2 whitespace-pre-wrap">{r.comment}</p>}
        </div>
      )}
      {(!r || expanded) && (
        <>
          <p>
            <InlineCode text={f.problem} />
          </p>
          <CodeExcerpt code={f.code} start={f.codeStart} from={f.startLine} to={f.endLine || f.startLine} />
          <div className="grid grid-cols-[minmax(0,1fr)] gap-1">
            <span className="flex items-center gap-1.5 text-xs font-medium">
              <ShieldAlert className="size-3.5" />
              Why it matters
            </span>
            <p className="text-muted-foreground">
              <InlineCode text={f.why} />
            </p>
            {f.standard && <p className="text-muted-foreground text-xs">Rule from {f.standard}</p>}
          </div>
          <div className="bg-muted/60 grid gap-1 rounded-md p-2">
            <span className="flex items-center gap-1.5 text-xs font-medium">
              <Lightbulb className="size-3.5" />
              When it goes wrong
            </span>
            <p className="text-muted-foreground">
              <InlineCode text={f.when} />
            </p>
          </div>
          {f.fix && (
            <div className="grid grid-cols-[minmax(0,1fr)] gap-1">
              <span className="flex items-center gap-1.5 text-xs font-medium">
                <Wrench className="size-3.5" />
                How to fix it
              </span>
              <p className="text-muted-foreground">
                <InlineCode text={f.fix} />
              </p>
              {!s && f.noSuggestion && (
                <p className="text-muted-foreground text-xs">
                  No ready-made change: <InlineCode text={f.noSuggestion} />
                </p>
              )}
            </div>
          )}
          {s && (
            <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
              <span className="flex items-center gap-1.5 text-xs font-medium">
                <Wand2 className="size-3.5" />
                Suggested change{s.description ? `: ${s.description}` : ""}
              </span>
              <Pre diff text={suggestionDiff(s.original, s.replacement)} />
              <div className="flex items-center gap-2">
                {isApplied ? (
                  <>
                    <span className="text-success flex items-center gap-1 text-xs">
                      <CircleCheck className="size-3.5" />
                      Applied {relativeTime(s.applied!)}
                    </span>
                    <Button variant="ghost" size="sm" className="ml-auto h-7" onClick={undo} disabled={busy}>
                      <Undo2 />
                      Undo
                    </Button>
                  </>
                ) : (
                  <Button size="sm" className="h-7" onClick={apply} disabled={busy}>
                    {busy ? <Loader2 className="animate-spin" /> : <Wand2 />}
                    Apply change
                  </Button>
                )}
              </div>
            </div>
          )}
        </>
      )}
      {r?.kind === "applied" ? (
        !expanded && (
          <div className="flex justify-end border-t pt-2">
            <Button variant="ghost" size="sm" className="h-7" onClick={undo} disabled={busy}>
              <Undo2 />
              Undo
            </Button>
          </div>
        )
      ) : (
        <ResolveControls
          job={job}
          finding={f}
          onChanged={onResolved}
          before={
            !s && (
              <Button variant="outline" size="sm" className="h-7" onClick={() => setAsking(true)}>
                <Wrench />
                {f.asked ? "Ask again…" : "Ask an agent to fix…"}
              </Button>
            )
          }
        />
      )}
      {!r && f.asked && (
        <p className="text-muted-foreground text-xs">
          Sent to {f.asked.to} {relativeTime(f.asked.at)}. When it&apos;s fixed, choose <b>Review the changes</b> at the top.
        </p>
      )}
      <AskToFixDialog job={job} finding={f} open={asking} onOpenChange={setAsking} onSent={onResolved} />
    </article>
  );
}

function suggestionDiff(original: string, replacement: string) {
  const minus = original.split("\n").map((l) => "-" + l);
  const plus = replacement === "" ? [] : replacement.split("\n").map((l) => "+" + l);
  return [...minus, ...plus].join("\n");
}

function CodeExcerpt({ code, start, from, to }: { code: string; start: number; from: number; to: number }) {
  const lines = code.split("\n");
  const width = String(start + lines.length).length;
  return (
    <pre className="bg-muted max-w-full overflow-x-auto rounded-md py-2 font-mono text-xs leading-relaxed">
      <div className="w-max min-w-full">
        {lines.map((l, i) => {
          const n = start + i;
          const hit = n >= from && n <= to;
          return (
            <div
              key={i}
              className={cn(
                "mx-1.5 flex border-x pr-3",
                hit ? "border-warning/40 bg-warning/10" : "border-transparent",
                hit && (n === from || i === 0) && "rounded-t-md border-t",
                hit && (n === to || i === lines.length - 1) && "rounded-b-md border-b",
              )}
            >
              <span className="text-muted-foreground w-[calc(var(--w)*1ch+1.25rem)] shrink-0 pr-3 pl-2 text-right select-none" style={{ "--w": width } as React.CSSProperties}>
                {n}
              </span>
              <span className="whitespace-pre">{l || " "}</span>
            </div>
          );
        })}
      </div>
    </pre>
  );
}

function StaticList({
  items,
  notes,
  compact = false,
  onJump,
}: {
  items: (StaticFinding | null)[];
  notes?: Map<string, { verdict: string; note?: string }>;
  compact?: boolean;
  onJump?: (file: string, line?: number) => void;
}) {
  const list = items.filter((x): x is StaticFinding => !!x);
  const shown = compact ? list.slice(0, 6) : list;
  return (
    <ul className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
      {shown.map((s) => {
        const n = notes?.get(s.id);
        return (
          <li key={s.id} className={cn("grid grid-cols-[minmax(0,1fr)] gap-0.5 rounded-md border px-2 py-1.5 text-xs", n?.verdict === "dismissed" && "opacity-60")}>
            <div className="flex items-center gap-2">
              <Badge variant="outline" className={cn("h-4 px-1 text-[10px] capitalize", severityClass[s.severity])}>
                {s.severity}
              </Badge>
              <span className="min-w-0 flex-1 truncate">{s.message}</span>
              {n && (
                <span className={cn("flex shrink-0 items-center gap-1", n.verdict === "confirmed" ? "text-danger" : "text-muted-foreground")}>
                  {n.verdict === "confirmed" ? <CircleAlert className="size-3" /> : <CircleDot className="size-3" />}
                  {n.verdict}
                </span>
              )}
            </div>
            {s.file && (
              <button
                type="button"
                disabled={!onJump}
                className="text-muted-foreground enabled:hover:text-foreground truncate text-left font-mono"
                onClick={() => onJump?.(s.file!, s.line)}
              >
                {where(s.file, s.line)}
                {s.code ? ` · ${s.code}` : ""}
              </button>
            )}
            {n?.note && <span className="text-muted-foreground">{n.note}</span>}
          </li>
        );
      })}
      {compact && list.length > shown.length && <li className="text-muted-foreground text-xs">and {list.length - shown.length} more</li>}
    </ul>
  );
}

function AppliedDialog({
  job,
  applied,
  onClose,
  onUndone,
}: {
  job: AgentReview;
  applied: { finding: Finding; result: Applied } | null;
  onClose: () => void;
  onUndone: () => void;
}) {
  const { resolvedTheme } = useTheme();
  const [busy, setBusy] = useState(false);
  const r = applied?.result;
  const oldFile = useMemo(() => ({ name: r?.file ?? "", contents: r?.before ?? "" }), [r]);
  const newFile = useMemo(() => ({ name: r?.file ?? "", contents: r?.after ?? "" }), [r]);
  const options = useMemo<FileDiffOptions<undefined, undefined>>(
    () => ({
      theme: diffThemes,
      themeType: diffThemeType(resolvedTheme),
      diffStyle: "unified",
      disableFileHeader: true,
      overflow: "scroll",
      hunkSeparators: "line-info",
      expansionLineCount: 20,
      lineDiffType: "word-alt",
    }),
    [resolvedTheme],
  );

  async function undo() {
    if (!applied) return;
    setBusy(true);
    try {
      await PRService.UndoSuggestion(job.id, applied.finding.id);
      toast.success("Put the file back");
      onUndone();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={!!applied} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="flex max-h-[85vh] w-[92vw] max-w-4xl flex-col sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle>Check the applied change</DialogTitle>
          <DialogDescription>
            Dogumentor changed <code>{r?.file}</code>
            {r && r.endLine > r.startLine ? ` (now lines ${r.startLine}-${r.endLine})` : r && r.endLine === r.startLine ? ` (now line ${r.startLine})` : ""}. The highlighted lines
            are what changed. Check it&apos;s right, or undo it.
          </DialogDescription>
        </DialogHeader>
        <div className="min-h-0 flex-1 overflow-auto rounded-md border">
          {r && <MultiFileDiff oldFile={oldFile} newFile={newFile} options={options} />}
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={undo} disabled={busy}>
            {busy ? <Loader2 className="animate-spin" /> : <Undo2 />}
            Undo
          </Button>
          <Button onClick={onClose}>
            <Check />
            Looks right
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
