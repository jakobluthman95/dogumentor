import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { ArrowDown, Bot, CircleCheck, CircleDot, ClipboardCopy, FileDiff, RotateCcw, UserCheck, UserPen } from "lucide-react";
import { InlineCode } from "@/components/inline-code";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { errorMessage, PRService, type AgentReview, type Finding, type Standing } from "@/lib/api";
import { relativeTime } from "@/lib/format";
import { cn } from "@/lib/utils";

const count = (n: number, one: string, many = one + "s") => `${n} ${n === 1 ? one : many}`;

const tone = {
  good: "bg-success/10 border-success/30",
  todo: "bg-info/10 border-info/30",
  careful: "bg-warning/10 border-warning/30",
};

export function reviewFindings(job: AgentReview) {
  return (job.verdict?.findings ?? []).filter((f): f is Finding => !!f);
}

function howResolved(findings: Finding[]) {
  const fixed = findings.filter((f) => f.resolution?.kind === "applied").length;
  const resolved = findings.filter((f) => f.resolution && f.resolution.kind !== "applied").length;
  return [fixed && `${fixed} fixed with the suggested change`, resolved && `${resolved} resolved by you`].filter(Boolean).join(", ");
}

export function StandingCard({
  standing,
  recommendation,
  onNext,
  onReview,
  onCopy,
  onJump,
}: {
  standing: Standing;
  recommendation: string;
  onNext: () => void;
  onReview: (onlyChanges: boolean) => void;
  onCopy: () => void;
  onJump: (file: string) => void;
}) {
  const card = useRef<HTMLElement>(null);
  const shown = useRef(standing.state);
  useEffect(() => {
    if (shown.current === "findings" && standing.state !== "findings") card.current?.scrollIntoView({ block: "start" });
    shown.current = standing.state;
  }, [standing.state]);

  const job = standing.review;
  const v = job?.verdict;
  if (!job || !v) return null;
  const findings = reviewFindings(job);
  const open = findings.filter((f) => !f.resolution).length;
  const checksLeft = (job.checks ?? []).filter((c) => c && !c.done).length;
  const changed = standing.changed ?? [];
  const state = standing.state;
  const allAsked = changed.length > 0 && findings.every((f) => f.resolution || f.asked);
  const byUser = job.approval?.by === "user";

  const title =
    state === "ready"
      ? "Approval recommended"
      : state === "changed"
        ? `${count(changed.length, "file")} changed since the review`
        : state === "checks"
          ? `${count(checksLeft, "check")} left for you`
          : `${open} of ${count(findings.length, "finding")} left`;
  const Icon = state === "ready" ? CircleCheck : state === "changed" ? FileDiff : state === "checks" ? UserCheck : CircleDot;
  const changedLine = `${count(changed.length, "file")} changed since the review.`;

  return (
    <section
      ref={card}
      aria-label="Where this review stands"
      aria-live="polite"
      className={cn("grid scroll-m-4 grid-cols-[minmax(0,1fr)] gap-2 rounded-lg border p-3", state === "ready" ? tone.good : state === "findings" ? tone.todo : tone.careful)}
    >
      <div className="flex items-center gap-2 font-semibold">
        <Icon className={cn("size-4 shrink-0", state === "ready" ? "text-success" : state === "findings" ? "text-info" : "text-warning")} />
        {title}
        {v.byAuthor && (
          <Badge
            variant="outline"
            className="border-warning/40 text-warning ml-auto"
            title="The agent says it wrote some of these changes itself, so it may have missed its own mistakes. Consider a review in another session."
          >
            <UserPen />
            Reviewed by its author
          </Badge>
        )}
      </div>

      {state === "ready" && (
        <p>
          {byUser
            ? findings.length > 0
              ? `Every finding is dealt with: ${howResolved(findings)}.`
              : "You've ticked everything the agent wanted a person to check."
            : <InlineCode text={v.reason} />}{" "}
          Nothing has changed since.
        </p>
      )}
      {state === "findings" && (
        <p>
          <b>{recommendation}:</b> <InlineCode text={v.reason} />
        </p>
      )}
      {state === "checks" && <p>The agent found nothing to fix, but wants a person to check something before approving. Tick it below when you&apos;ve checked.</p>}
      {state === "changed" && (
        <>
          <p>The agent hasn&apos;t seen these changes. Everything else is dealt with.</p>
          <ul className="grid grid-cols-[minmax(0,1fr)] gap-0.5 text-xs">
            {changed.slice(0, 5).map((f) => (
              <li key={f} className="min-w-0">
                <button type="button" title={f} className="text-muted-foreground hover:text-foreground block max-w-full truncate font-mono" onClick={() => onJump(f)}>
                  {f}
                </button>
              </li>
            ))}
            {changed.length > 5 && <li className="text-muted-foreground">and {changed.length - 5} more</li>}
          </ul>
        </>
      )}
      {state === "ready" && checksLeft > 0 && (
        <p className="flex items-start gap-1.5">
          <UserCheck className="text-warning mt-0.5 size-4 shrink-0" />
          {count(checksLeft, "check")} for a person {checksLeft === 1 ? "is" : "are"} still open, below.
        </p>
      )}
      {state === "findings" && changed.length > 0 && <p className="text-muted-foreground text-xs">{changedLine}</p>}

      <div className="flex flex-wrap items-center gap-2 pt-1">
        {state === "findings" && (
          <Button size="sm" variant={allAsked ? "outline" : "default"} onClick={onNext}>
            <ArrowDown />
            Next finding
          </Button>
        )}
        {state === "ready" && (
          <Button size="sm" onClick={onCopy}>
            <ClipboardCopy />
            Copy summary
          </Button>
        )}
        {changed.length > 0 ? (
          <>
            <Button size="sm" variant={state === "changed" || allAsked ? "default" : "outline"} onClick={() => onReview(true)}>
              <Bot />
              Review the changes
            </Button>
            {state === "changed" && (
              <Button size="sm" variant="ghost" onClick={() => onReview(false)}>
                Review everything again
              </Button>
            )}
          </>
        ) : (
          <Button size="sm" variant="ghost" onClick={() => onReview(false)}>
            <RotateCcw />
            {state === "ready" ? "Review again anyway" : "Review again"}
          </Button>
        )}
      </div>
      <p className="text-muted-foreground text-xs">
        {state === "ready" && job.approval ? `Recorded ${relativeTime(job.approval.at)}` : `Reviewed ${relativeTime(job.finished ?? job.requested)}`}
        {job.agent && ` · ${job.agent}`}
        {(job.round ?? 1) > 1 && ` · round ${job.round}`}
      </p>
    </section>
  );
}

export function PersonChecks({ job, onChanged }: { job: AgentReview; onChanged: () => void }) {
  const [busy, setBusy] = useState("");
  const checks = (job.checks ?? []).filter((c): c is NonNullable<typeof c> => !!c);
  if (checks.length === 0) return null;
  const editable = job.status === "done";

  async function tick(text: string, done: boolean) {
    setBusy(text);
    try {
      await PRService.TickCheck(job.id, text, done);
      onChanged();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy("");
    }
  }

  return (
    <fieldset className="grid grid-cols-[minmax(0,1fr)] gap-2 rounded-lg border p-3">
      <legend className="sr-only">For a person to check</legend>
      <span aria-hidden className="flex items-center gap-1.5 font-medium">
        <UserCheck className="size-4" />
        For a person to check
      </span>
      {checks.map((c) => (
        <label key={c.text} className="flex cursor-pointer items-start gap-2">
          <Checkbox className="mt-0.5" checked={!!c.done} disabled={!editable || busy === c.text} onCheckedChange={(v) => tick(c.text, v === true)} />
          <span className={cn(c.done && "text-muted-foreground line-through")}>
            <InlineCode text={c.text} />
          </span>
        </label>
      ))}
      {checks.some((c) => !c.done) && (
        <span className="text-muted-foreground text-xs">The agent couldn&apos;t confirm these. They stay here in later reviews until you tick them.</span>
      )}
    </fieldset>
  );
}
