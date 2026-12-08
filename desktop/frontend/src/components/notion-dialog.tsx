import { lazy, Suspense, useEffect, useState } from "react";
import { Browser } from "@wailsio/runtime";
import { toast } from "sonner";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage, NotionService, type PageStatus, type PushPlanView } from "@/lib/api";
import { LearnMore } from "@/components/learn-more";

const MarkdownDiff = lazy(() => import("./diff-editor"));

type Target = "parent" | "database" | "private";

type Props = {
  rel: string;
  page?: PageStatus;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

export function NotionDialog({ rel, page, open, onOpenChange }: Props) {
  const isNew = !page;
  const [target, setTarget] = useState<Target>("parent");
  const [location, setLocation] = useState("");
  const [props, setProps] = useState("");
  const [plan, setPlan] = useState<PushPlanView | null>(null);
  const [title, setTitle] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) return;
    setPlan(null);
    setError("");
    setTitle("");
    if (!isNew) review();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, rel]);

  async function review() {
    setBusy(true);
    setError("");
    try {
      const p = await NotionService.PlanPush(rel, {
        parent: isNew && target === "parent" ? location.trim() : "",
        database: isNew && target === "database" ? location.trim() : "",
        private: isNew && target === "private",
        title: "",
        props: isNew && target === "database" ? props.split("\n").map((l) => l.trim()).filter(Boolean) : [],
      });
      setPlan(p);
      setTitle(p.title);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function apply() {
    if (!plan) return;
    setBusy(true);
    setError("");
    try {
      const res = await NotionService.ApplyPush(plan.id, plan.kind === "create" ? title.trim() : "");
      for (const w of res.warnings ?? []) toast.warning(`Notion: ${w}`);
      for (const p of res.problems ?? []) toast.warning(p);
      if (res.error) {
        toast.error(res.error);
      } else {
        toast.success(plan.kind === "create" ? "Created in Notion" : "Pushed to Notion", {
          action: res.url ? { label: "Open", onClick: () => Browser.OpenURL(res.url) } : undefined,
        });
      }
      onOpenChange(false);
    } catch (err) {
      setError(errorMessage(err));
      setPlan(null);
    } finally {
      setBusy(false);
    }
  }

  const wide = plan?.kind === "content";

  return (
    <Dialog open={open} onOpenChange={(o) => !busy && onOpenChange(o)}>
      <DialogContent className={wide ? "flex h-[85vh] flex-col sm:max-w-6xl" : "sm:max-w-lg"}>
        <DialogHeader>
          <DialogTitle>{isNew ? "Publish to Notion" : "Push to Notion"}</DialogTitle>
          <DialogDescription>
            {isNew
              ? "Create a Notion page from this doc. Dogumentor only ever updates pages it created."
              : "Review what changes on the Notion page before pushing."}{" "}
            <LearnMore topic="notion" />
          </DialogDescription>
        </DialogHeader>

        {isNew && !plan && (
          <div className="grid gap-4">
            <RadioGroup value={target} onValueChange={(v) => setTarget(v as Target)} className="grid gap-2">
              <TargetOption value="parent" label="Under a page" />
              <TargetOption value="database" label="As a database entry" />
              <TargetOption value="private" label="As a private top-level page" />
            </RadioGroup>
            {target !== "private" && (
              <div className="grid gap-2">
                <Label htmlFor="notion-location">{target === "parent" ? "Parent page URL or ID" : "Database URL or ID"}</Label>
                <Input
                  id="notion-location"
                  value={location}
                  onChange={(e) => setLocation(e.target.value)}
                  placeholder="https://www.notion.so/…"
                />
              </div>
            )}
            {target === "database" && (
              <div className="grid gap-2">
                <Label htmlFor="notion-props">Properties (optional, one Name=value per line)</Label>
                <Textarea
                  id="notion-props"
                  value={props}
                  onChange={(e) => setProps(e.target.value)}
                  placeholder={"Category=Explanation\nAudience=Developer"}
                  rows={3}
                />
              </div>
            )}
          </div>
        )}

        {plan && (
          <div className={wide ? "flex min-h-0 flex-1 flex-col gap-3" : "grid gap-3"}>
            {plan.notes?.map((n) => (
              <p key={n} className="text-muted-foreground text-sm">
                {n}
              </p>
            ))}
            {plan.kind === "up-to-date" ? (
              <p className="text-sm">The Notion page is up to date.</p>
            ) : (
              <p className="text-sm">{plan.question}</p>
            )}
            {plan.kind === "create" && (
              <div className="grid gap-2">
                <Label htmlFor="notion-title">Title (a leading emoji becomes the icon)</Label>
                <Input id="notion-title" value={title} onChange={(e) => setTitle(e.target.value)} />
              </div>
            )}
            {plan.kind === "content" && (
              <div className="min-h-0 flex-1 overflow-hidden rounded-md border">
                <Suspense fallback={<Loader2 className="m-4 animate-spin" />}>
                  <MarkdownDiff original={plan.old} modified={plan.new} originalLabel="Notion" modifiedLabel="Local" />
                </Suspense>
              </div>
            )}
          </div>
        )}

        {error && <p className="text-destructive text-sm">{error}</p>}

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={busy}>
            {plan?.kind === "up-to-date" ? "Close" : "Cancel"}
          </Button>
          {plan?.kind === "up-to-date" && plan.url && (
            <Button onClick={() => Browser.OpenURL(plan.url)}>Open in Notion</Button>
          )}
          {!plan && isNew && (
            <Button onClick={review} disabled={busy || (target !== "private" && !location.trim())}>
              {busy && <Loader2 className="animate-spin" />}
              Review
            </Button>
          )}
          {plan && plan.kind !== "up-to-date" && (
            <Button onClick={apply} disabled={busy || (plan.kind === "create" && !title.trim())}>
              {busy && <Loader2 className="animate-spin" />}
              {plan.kind === "create" ? "Create page" : plan.kind === "props" ? "Update properties" : "Push changes"}
            </Button>
          )}
          {!plan && !isNew && busy && <Loader2 className="animate-spin self-center" />}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function TargetOption({ value, label }: { value: Target; label: string }) {
  return (
    <div className="flex items-center gap-2">
      <RadioGroupItem value={value} id={`target-${value}`} />
      <Label htmlFor={`target-${value}`} className="font-normal">
        {label}
      </Label>
    </div>
  );
}
