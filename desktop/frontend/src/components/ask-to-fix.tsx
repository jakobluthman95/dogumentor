import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Loader2, Send } from "lucide-react";
import { InlineCode } from "@/components/inline-code";
import { TargetName, TargetOptions } from "@/components/target-options";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage, PRService, ReviewService, type AgentReview, type Finding, type Target } from "@/lib/api";

const anyAgent = "any";

export function AskToFixDialog({
  job,
  finding,
  open,
  onOpenChange,
  onSent,
}: {
  job: AgentReview;
  finding: Finding;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSent: () => void;
}) {
  const [targets, setTargets] = useState<Target[]>([]);
  const [inProject, setInProject] = useState<string[]>([]);
  const [target, setTarget] = useState(anyAgent);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!open) return;
    let live = true;
    Promise.all([ReviewService.Targets(), ReviewService.LikelyAuthors(job.root).catch((): string[] => [])]).then(([t, a]) => {
      if (!live) return;
      const list = t ?? [];
      setTargets(list);
      setInProject(a ?? []);
      setTarget(list.find((x) => x.id && x.running && a?.includes(x.id))?.id ?? anyAgent);
    });
    return () => {
      live = false;
    };
  }, [open, job.root]);

  const chosen = targets.find((t) => (t.id || anyAgent) === target);

  async function send() {
    setBusy(true);
    try {
      const res = await PRService.AskToFix(job.id, finding.id, note, target === anyAgent ? "" : target, chosen?.label ?? "Any agent");
      toast.success(res?.note || `Sent to ${chosen?.label ?? "any agent"}. It arrives ${chosen?.delivery ?? "when an agent next checks for reviews"}.`);
      setNote("");
      onOpenChange(false);
      onSent();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Ask an agent to fix this</DialogTitle>
          <DialogDescription>
            The agent gets the finding, <InlineCode text={finding.title} />, with its code and how to fix it. When it&apos;s done, choose <b>Review the changes</b>.
          </DialogDescription>
        </DialogHeader>
        <div className="grid grid-cols-[minmax(0,1fr)] gap-3">
          <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
            <Label htmlFor="fix-target">Send to</Label>
            <Select value={target} onValueChange={setTarget}>
              <SelectTrigger id="fix-target" className="w-full">
                <SelectValue>{chosen && <TargetName target={chosen} />}</SelectValue>
              </SelectTrigger>
              <SelectContent>
                <TargetOptions targets={targets} anyValue={anyAgent} project={{ name: job.root.split("/").pop() ?? "", ids: inProject }} />
              </SelectContent>
            </Select>
            <p className="text-muted-foreground text-xs">
              {chosen && `Arrives ${chosen.delivery}. `}The session that wrote the code is a good choice here.
            </p>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="fix-note">
              Anything to add? <span className="text-muted-foreground font-normal">(optional)</span>
            </Label>
            <Textarea id="fix-note" rows={3} value={note} placeholder="How you want it fixed" onChange={(e) => setNote(e.target.value)} />
          </div>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button onClick={send} disabled={busy}>
            {busy ? <Loader2 className="animate-spin" /> : <Send />}
            Send
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
