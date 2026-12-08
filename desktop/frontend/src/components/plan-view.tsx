import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { toast } from "sonner";
import { Loader2 } from "lucide-react";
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
  const r = useReview(plan);
  const open = plan.decision === Decision.Open;
  const prevRound = Math.max((plan.round ?? 2) - 1, 1);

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
        {plan.previous && (
          <div className="flex items-center border-b px-4 py-2">
            <Tabs value={tab} onValueChange={(v) => setTab(v as "plan" | "changes")}>
              <TabsList>
                <TabsTrigger value="plan">Plan</TabsTrigger>
                <TabsTrigger value="changes">Side by side with round {prevRound}</TabsTrigger>
              </TabsList>
            </Tabs>
          </div>
        )}
        {tab === "changes" && plan.previous ? (
          <Suspense fallback={<Spinner />}>
            <MarkdownDiff
              original={plan.previous}
              modified={plan.content}
              originalLabel={`Round ${prevRound}`}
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
    </ResizablePanelGroup>
  );
}

function Spinner() {
  return (
    <div className="text-muted-foreground flex flex-1 items-center justify-center">
      <Loader2 className="animate-spin" />
    </div>
  );
}
