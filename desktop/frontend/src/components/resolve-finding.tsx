import { useEffect, useMemo, useState, type ReactNode } from "react";
import { toast } from "sonner";
import { useTheme } from "next-themes";
import { MultiFileDiff, type FileDiffOptions } from "@pierre/diffs/react";
import { Check, ChevronDown, CircleSlash, Loader2, MessageSquareText, RotateCcw, UserPen } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { errorMessage, PRService, type AgentReview, type Finding, type RuleProposal } from "@/lib/api";
import { diffThemes, diffThemeType } from "@/lib/diff-theme";

export function ResolveControls({ job, finding: f, onChanged, before }: { job: AgentReview; finding: Finding; onChanged: () => void; before?: ReactNode }) {
  const [busy, setBusy] = useState(false);
  const [writing, setWriting] = useState<"" | "resolved" | "not_needed">("");
  const needsComment = (f.severity === "critical" || f.severity === "high") && !f.suggestion?.applied;
  const pick = (kind: "resolved" | "not_needed") => (needsComment ? setWriting(kind) : resolve(kind));
  const [comment, setComment] = useState("");
  const [ruleOpen, setRuleOpen] = useState(false);
  const r = f.resolution;

  async function run(action: () => Promise<void>, then?: () => void) {
    setBusy(true);
    try {
      await action();
      then?.();
      onChanged();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  const resolve = (kind: string, text = "") =>
    run(
      () => PRService.ResolveFinding(job.id, f.id, kind, text),
      () => {
        setWriting("");
        if (text.trim()) setRuleOpen(true);
      },
    );

  const reopen = () =>
    run(
      () => PRService.ReopenFinding(job.id, f.id),
      () => {
        setComment(r?.comment ?? "");
        if (f.rule)
          toast.info("Reopened. The rule is still in your instructions.", {
            description: "Resolve with a comment again to update it, or remove it in Settings → Code review.",
          });
      },
    );

  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-2 border-t pt-2">
      {r ? (
        <div className="flex flex-wrap items-center gap-2">
          {f.rule && (
            <span className="text-muted-foreground flex items-center gap-1 text-xs">
              <UserPen className="size-3.5" />
              Added to your instructions
            </span>
          )}
          {r.comment && (
            <Button variant={f.rule ? "ghost" : "outline"} size="sm" className="h-7" onClick={() => setRuleOpen(true)}>
              {!f.rule && <UserPen />}
              {f.rule ? "Edit rule…" : "Add to instructions…"}
            </Button>
          )}
          <Button variant="ghost" size="sm" className="ml-auto h-7" disabled={busy} onClick={reopen}>
            <RotateCcw />
            Reopen
          </Button>
        </div>
      ) : writing ? (
        <form
          className="grid gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (comment.trim()) resolve(writing, comment);
          }}
        >
          <label htmlFor={`resolve-${f.id}`} className="text-xs font-medium">
            {writing === "not_needed" ? "Why isn't this needed?" : "Why is this resolved?"}
          </label>
          <Textarea
            id={`resolve-${f.id}`}
            autoFocus
            rows={3}
            className="text-sm"
            placeholder="The reason, in a sentence or two"
            value={comment}
            onChange={(e) => setComment(e.target.value)}
          />
          <span className="text-muted-foreground text-xs">
            {needsComment && `A ${f.severity} finding needs a reason, unless you apply the suggested change. `}
            Next, Dogumentor asks if agents should follow this in later reviews of the repo.
          </span>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" size="sm" className="h-7" disabled={busy} onClick={() => setWriting("")}>
              Cancel
            </Button>
            <Button type="submit" size="sm" className="h-7" disabled={busy || !comment.trim()}>
              {busy ? <Loader2 className="animate-spin" /> : <Check />}
              Resolve
            </Button>
          </div>
        </form>
      ) : (
        <div className="flex items-center">
          {before}
          <Button variant="outline" size="sm" className="ml-auto h-7 rounded-r-none" disabled={busy} onClick={() => pick("resolved")}>
            {busy ? <Loader2 className="animate-spin" /> : <Check />}
            Resolve
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="sm" className="h-7 rounded-l-none border-l-0 px-1.5" disabled={busy} aria-label="More ways to resolve">
                <ChevronDown />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" onCloseAutoFocus={(e) => !!writing && e.preventDefault()}>
              <DropdownMenuItem onSelect={() => setWriting("resolved")}>
                <MessageSquareText />
                Resolve with comment…
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => pick("not_needed")}>
                <CircleSlash />
                Resolve as not needed
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      )}
      <RuleDialog job={job} finding={f} open={ruleOpen} onOpenChange={setRuleOpen} onAdded={onChanged} />
    </div>
  );
}

const wholeRepo = "whole-repo";

function RuleDialog({
  job,
  finding: f,
  open,
  onOpenChange,
  onAdded,
}: {
  job: AgentReview;
  finding: Finding;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onAdded: () => void;
}) {
  const { resolvedTheme } = useTheme();
  const [proposal, setProposal] = useState<RuleProposal | null>(null);
  const [rule, setRule] = useState("");
  const [saving, setSaving] = useState(false);

  async function propose(about: string, scope: string) {
    try {
      const p = await PRService.ProposeRule(job.id, f.id, about, scope, "");
      setProposal(p);
      setRule(p?.rule ?? "");
    } catch (err) {
      toast.error(errorMessage(err));
      onOpenChange(false);
    }
  }

  useEffect(() => {
    if (!open) return;
    setProposal(null);
    propose("", "");
  }, [open]);

  const about = proposal?.about;
  const scope = proposal?.scope;
  const shown = proposal?.rule;
  useEffect(() => {
    if (!open || !about || !rule.trim() || rule === shown) return;
    let stale = false;
    const t = setTimeout(() => {
      PRService.ProposeRule(job.id, f.id, about, scope ?? "", rule).then(
        (p) => !stale && p && setProposal({ ...p, rule }),
        (err) => !stale && toast.error(errorMessage(err)),
      );
    }, 250);
    return () => {
      stale = true;
      clearTimeout(t);
    };
  }, [open, rule, about, scope, shown, job.id, f.id]);

  const before = proposal?.before ?? "";
  const after = proposal?.after ?? "";
  const oldFile = useMemo(() => ({ name: "instructions.md", contents: before }), [before]);
  const newFile = useMemo(() => ({ name: "instructions.md", contents: after }), [after]);
  const options = useMemo<FileDiffOptions<undefined, undefined>>(
    () => ({
      theme: diffThemes,
      themeType: diffThemeType(resolvedTheme),
      diffStyle: "unified",
      disableFileHeader: true,
      overflow: "wrap",
      hunkSeparators: "line-info",
      expansionLineCount: 20,
    }),
    [resolvedTheme],
  );

  async function add() {
    setSaving(true);
    try {
      await PRService.AddRule(job.id, f.id, rule);
      toast.success(proposal?.replaces ? "Updated your instructions" : proposal?.exists ? "Added to your instructions" : `Created your instructions for ${proposal?.repo}`, {
        description: "Agents follow it from the next review.",
      });
      onAdded();
      onOpenChange(false);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  const creates = proposal && !proposal.exists;

  return (
    <Dialog open={open} onOpenChange={(o) => !saving && onOpenChange(o)}>
      <DialogContent className="flex max-h-[88vh] flex-col gap-4 sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>
            {creates
              ? `Create review instructions for ${proposal.repo}?`
              : proposal?.replaces
                ? `Update this rule in your instructions for ${proposal.repo}?`
                : `Add this to your instructions${proposal ? ` for ${proposal.repo}` : ""}?`}
          </DialogTitle>
          <DialogDescription>
            {creates
              ? "The finding is resolved. This repo has no review instructions of its own yet. Dogumentor can create them, based on its review guide, with your explanation as the first rule. Agents still get the whole guide, and follow your rules first."
              : "The finding is resolved. With your explanation in the repo's instructions, agents won't report this again in later reviews."}
          </DialogDescription>
        </DialogHeader>
        {!proposal ? (
          <Loader2 className="text-muted-foreground animate-spin" />
        ) : (
          <div className="grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)] gap-4 overflow-y-auto pr-3 text-sm">
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
                <label htmlFor={`rule-about-${f.id}`} className="font-medium">
                  Don&apos;t report
                </label>
                <Select value={proposal.about} onValueChange={(v) => propose(v, proposal.scope)}>
                  <SelectTrigger id={`rule-about-${f.id}`} className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="finding">Only this problem</SelectItem>
                    {proposal.canCategory && <SelectItem value="category">All {proposal.category} problems</SelectItem>}
                  </SelectContent>
                </Select>
              </div>
              <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
                <label htmlFor={`rule-scope-${f.id}`} className="font-medium">
                  Where
                </label>
                <Select value={proposal.scope || wholeRepo} onValueChange={(v) => propose(proposal.about, v === wholeRepo ? "" : v)}>
                  <SelectTrigger id={`rule-scope-${f.id}`} className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {(proposal.scopes ?? []).map((s) => (
                      <SelectItem key={s || wholeRepo} value={s || wholeRepo}>
                        {s || "The whole repo"}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>
            <div className="grid gap-1.5">
              <label htmlFor={`rule-text-${f.id}`} className="font-medium">
                The rule
              </label>
              <Textarea
                id={`rule-text-${f.id}`}
                rows={5}
                className="font-mono text-xs leading-relaxed"
                value={rule}
                onChange={(e) => setRule(e.target.value)}
              />
              <span className="text-muted-foreground text-xs">You can edit the text. Changing a choice above writes it again.</span>
            </div>
            <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
              <span className="font-medium">{creates ? "The new instructions" : "Where it goes in your instructions"}</span>
              <div className="overflow-hidden rounded-md border">
                <MultiFileDiff oldFile={oldFile} newFile={newFile} options={options} />
              </div>
            </div>
          </div>
        )}
        <DialogFooter>
          <Button variant="outline" disabled={saving} onClick={() => onOpenChange(false)}>
            {creates ? "Don't create" : proposal?.replaces ? "Keep it as it is" : "Don't add"}
          </Button>
          <Button disabled={saving || !proposal || !rule.trim()} onClick={add}>
            {saving ? <Loader2 className="animate-spin" /> : <UserPen />}
            {creates ? "Create instructions" : proposal?.replaces ? "Update rule" : "Add to instructions"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
