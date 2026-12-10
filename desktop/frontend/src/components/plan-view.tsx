import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { toast } from "sonner";
import { History, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { relativeTime } from "@/lib/format";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ReviewableProse } from "@/components/reviewable-prose";
import { agentLabel, ReviewPanel, type PreviousRound } from "@/components/review-panel";
import { Decision, DocsService, errorMessage, ReviewService, type Review } from "@/lib/api";
import { findQuote, indexText } from "@/lib/quotes";
import { useReview } from "@/lib/use-review";

const MarkdownDiff = lazy(() => import("@/components/diff-editor"));

export function PlanView({ plan }: { plan: Review }) {
  const [html, setHtml] = useState("");
  const [prevHtml, setPrevHtml] = useState<string | undefined>(undefined);
  const [prevReview, setPrevReview] = useState<Review | null>(null);
  const [tab, setTab] = useState<"plan" | "changes">("plan");
  const [focus, setFocus] = useState<{ quote: string; n: number } | undefined>(undefined);
  const [rounds, setRounds] = useState<Review[]>([]);
  const [compareId, setCompareId] = useState<string | null>(null);
  const [earlier, setEarlier] = useState<Review[] | null>(null);
  const r = useReview(plan);
  const open = plan.decision === Decision.Open;
  const prevRound = Math.max((plan.round ?? 2) - 1, 1);
  const compare = rounds.find((x) => x.id === compareId) ?? null;
  const compareRound = compare?.round ?? prevRound;
  const compareContent = compare ? compare.content : plan.previous;

  useEffect(() => {
    setCompareId(null);
    ReviewService.Rounds(plan.id)
      .then((list) => setRounds((list ?? []).filter((x): x is Review => !!x)))
      .catch(() => setRounds([]));
  }, [plan.id, plan.previousId]);

  async function showEarlier() {
    try {
      const list = ((await ReviewService.Earlier(plan.id)) ?? []).filter((x): x is Review => !!x);
      if (list.length === 0) toast.info("No earlier plans from this folder in the last week.");
      else setEarlier(list);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function link(prev: Review) {
    try {
      await ReviewService.LinkPrevious(plan.id, prev.id);
      setEarlier(null);
      toast.success(`Linked as round ${(prev.round ?? 1) + 1}`);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  useEffect(() => {
    setTab("plan");
    DocsService.RenderMarkdown("plan.md", plan.content)
      .then(setHtml)
      .catch((err) => toast.error(errorMessage(err)));
    setPrevHtml(undefined);
    if (plan.previous) {
      DocsService.RenderMarkdown("plan.md", plan.previous)
        .then(setPrevHtml)
        .catch(() => setPrevHtml(undefined));
    }
    setPrevReview(null);
    if (plan.previousId) {
      ReviewService.Get(plan.previousId)
        .then((p) => setPrevReview(p ?? null))
        .catch(() => setPrevReview(null));
    }
  }, [plan.id, plan.content, plan.previous, plan.previousId]);

  const previous = useMemo<PreviousRound | undefined>(() => {
    if (!prevReview?.comments?.length || !html) return undefined;
    const root = document.createElement("div");
    root.innerHTML = html;
    const index = indexText(root);
    return {
      round: prevReview.round ?? prevRound,
      comments: prevReview.comments.map((comment) => ({ comment, found: !!findQuote(index, comment.quote) })),
    };
  }, [prevReview, html, prevRound]);

  async function submit(decision: Decision, mode: string) {
    const done = await r.submit(decision, mode, "");
    if (!done) return;
    const who = agentLabel(plan);
    if (decision === Decision.Approved) toast.success(`Plan approved. ${who} can start the work.`);
    else if (decision === Decision.Changes) toast.success(`Changes requested. ${who} gets your comments to revise the plan.`);
  }

  return (
    <ResizablePanelGroup orientation="horizontal" className="min-h-0 flex-1">
      <ResizablePanel id="plan" minSize="40" className="flex min-w-0 flex-col">
        {plan.previous ? (
          <div className="flex flex-wrap items-center gap-2 border-b px-4 py-2">
            <Tabs value={tab} onValueChange={(v) => setTab(v as "plan" | "changes")}>
              <TabsList>
                <TabsTrigger value="plan">Plan</TabsTrigger>
                <TabsTrigger value="changes">Side by side with round {compareRound}</TabsTrigger>
              </TabsList>
            </Tabs>
            {rounds.length > 2 && (
              <Select
                value={compareId ?? plan.previousId ?? ""}
                onValueChange={(v) => {
                  setCompareId(v);
                  setTab("changes");
                }}
              >
                <SelectTrigger size="sm" className="ml-auto w-auto">
                  <SelectValue placeholder="Rounds" />
                </SelectTrigger>
                <SelectContent align="end">
                  {rounds.slice(0, -1).map((x) => (
                    <SelectItem key={x.id} value={x.id}>
                      Round {x.round ?? 1} · {roundSummary(x)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          </div>
        ) : (
          (plan.round ?? 1) <= 1 && (
            <div className="text-muted-foreground flex items-center gap-2 border-b px-4 py-1.5 text-xs">
              Round 1
              <Button variant="ghost" size="sm" className="ml-auto h-7 text-xs" onClick={showEarlier}>
                <History />
                Compare with an earlier plan…
              </Button>
            </div>
          )
        )}
        {tab === "changes" && compareContent ? (
          <Suspense fallback={<Spinner />}>
            <MarkdownDiff
              key={compareId ?? "prev"}
              original={compareContent}
              modified={plan.content}
              originalLabel={`Round ${compareRound}`}
              modifiedLabel={`Round ${plan.round}`}
            />
          </Suspense>
        ) : html ? (
          <ReviewableProse
            html={html}
            reviewing={open}
            comments={r.comments}
            activeId={r.activeId}
            onAdd={r.add}
            reviewId={plan.id}
            onSelectComment={r.setActiveId}
            onMissing={r.onMissing}
            baseline={plan.previous ? prevHtml : undefined}
            baselineLabel={`round ${prevRound}`}
            focusQuote={focus}
          />
        ) : (
          <Spinner />
        )}
      </ResizablePanel>
      <ResizableHandle />
      <ResizablePanel id="plan-review" defaultSize="30" minSize="22" maxSize="45">
        <ReviewPanel
          review={plan}
          comments={r.comments}
          note={r.note}
          missing={r.missing}
          activeId={r.activeId}
          targets={[]}
          previous={previous}
          busy={r.busy}
          onSelect={r.setActiveId}
          onFocusQuote={(quote) => {
            setTab("plan");
            setFocus((f) => ({ quote, n: (f?.n ?? 0) + 1 }));
          }}
          onChange={r.change}
          onSubmit={(d, mode) => submit(d, mode)}
          onDiscard={() => {}}
          onCopy={r.copy}
          onClose={() => {}}
        />
      </ResizablePanel>
      <Dialog open={!!earlier} onOpenChange={(o) => !o && setEarlier(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Compare with an earlier plan</DialogTitle>
            <DialogDescription>
              Pick the plan this one revises. It becomes the round before, so you see what changed since.
            </DialogDescription>
          </DialogHeader>
          <ul className="grid max-h-80 gap-1.5 overflow-y-auto">
            {(earlier ?? []).map((x) => (
              <li key={x.id}>
                <button
                  type="button"
                  onClick={() => link(x)}
                  className="hover:bg-accent grid w-full min-w-0 gap-0.5 rounded-md border px-3 py-2 text-left text-sm"
                >
                  <span className="truncate font-medium">{x.title}</span>
                  <span className="text-muted-foreground text-xs">
                    {agentLabel(x)} · {relativeTime(x.created)} · {roundSummary(x)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </DialogContent>
      </Dialog>
    </ResizablePanelGroup>
  );
}

function roundSummary(x: Review) {
  const n = x.comments?.length ?? 0;
  const what =
    x.decision === Decision.Approved
      ? "approved"
      : x.decision === Decision.Changes
        ? "changes requested"
        : x.decision === Decision.Dismissed
          ? "closed"
          : "open";
  return `${what}${n ? `, ${n} ${n === 1 ? "comment" : "comments"}` : ""}`;
}

function Spinner() {
  return (
    <div className="text-muted-foreground flex flex-1 items-center justify-center">
      <Loader2 className="animate-spin" />
    </div>
  );
}
