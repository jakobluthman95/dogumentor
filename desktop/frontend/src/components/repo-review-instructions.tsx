import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Bot, Loader2, PencilLine, Sparkles, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Textarea } from "@/components/ui/textarea";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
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
import { errorMessage, PRService, type RepoField, type RepoReviewInstructions } from "@/lib/api";
import { relativeTime } from "@/lib/format";

export function useRepoInstructions(root: string) {
  const [info, setInfo] = useState<RepoReviewInstructions | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = () =>
    PRService.RepoInstructions(root)
      .then((r) => {
        setInfo(r);
        setError(null);
      })
      .catch((e) => setError(errorMessage(e)));
  useEffect(() => {
    load();
  }, [root]);
  return { info, error, reload: load, set: setInfo };
}

export function RepoInstructionsSummary({ root, name }: { root: string; name: string }) {
  const { info, error, reload } = useRepoInstructions(root);
  const [open, setOpen] = useState(false);

  return (
    <div className="flex flex-wrap items-center gap-2 border-t pt-3">
      <Bot className="text-muted-foreground size-4" />
      <div className="grid min-w-0 flex-1 gap-0.5">
        <span className="font-medium">Agent review instructions</span>
        <span className="text-muted-foreground text-xs">
          {error
            ? error
            : !info
              ? "Loading…"
              : info.exists
                ? `Agents follow your instructions for ${info.repo}${info.edited ? ", edited by hand" : ""}${info.updated ? ` · changed ${relativeTime(info.updated)}` : ""}.`
                : "None yet. Agents follow the repo's own instruction files together with Dogumentor's review guide."}
        </span>
      </div>
      <Button variant="outline" size="sm" disabled={!info} onClick={() => setOpen(true)}>
        {info?.exists ? <PencilLine /> : <Sparkles />}
        {info?.exists ? "Edit instructions" : "Add instructions"}
      </Button>
      {info && (
        <RepoInstructionsDialog
          root={root}
          name={name}
          info={info}
          open={open}
          onOpenChange={setOpen}
          onChanged={reload}
        />
      )}
    </div>
  );
}

type Tab = "active" | "form";

export function RepoInstructionsDialog({
  root,
  name,
  info,
  open,
  onOpenChange,
  onChanged,
}: {
  root: string;
  name: string;
  info: RepoReviewInstructions;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onChanged: () => void;
}) {
  const [current, setCurrent] = useState(info);
  const [tab, setTab] = useState<Tab>(info.exists ? "active" : "form");
  const [text, setText] = useState(info.text);
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState<"save" | "build" | "remove" | null>(null);
  const [confirmRemove, setConfirmRemove] = useState(false);

  useEffect(() => {
    if (!open) return;
    setCurrent(info);
    setTab(info.exists ? "active" : "form");
    setText(info.text);
    setAnswers(Object.fromEntries(Object.entries(info.answers ?? {}).map(([k, v]) => [k, v ?? ""])));
  }, [open, info]);

  const fields = (current.fields ?? []).filter((f): f is RepoField => !!f);
  const dirty = text !== current.text;
  const filled = fields.filter((f) => (answers[f.key] ?? "").trim()).length;

  function changed(next: RepoReviewInstructions | null) {
    if (!next) return;
    setCurrent(next);
    setText(next.text);
    onChanged();
  }

  async function save() {
    setBusy("save");
    try {
      changed(await PRService.SaveRepoInstructions(root, text));
      toast.success("Instructions saved");
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(null);
    }
  }

  async function build() {
    setBusy("build");
    try {
      const next = await PRService.BuildRepoInstructions(root, answers);
      changed(next);
      setTab("active");
      toast.success("Built your instructions from the template", {
        description: "This is what agents get. You can still edit it.",
      });
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(null);
    }
  }

  async function remove() {
    setBusy("remove");
    try {
      await PRService.RemoveRepoInstructions(root);
      const next = await PRService.RepoInstructions(root);
      changed(next);
      setAnswers({});
      setTab("form");
      toast.success("Instructions removed");
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(null);
      setConfirmRemove(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(o) => !busy && onOpenChange(o)}>
      <DialogContent className="flex max-h-[88vh] flex-col gap-4 sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Agent review instructions for {current.repo || name}</DialogTitle>
          <DialogDescription>
            Agents get these first, before the repo&apos;s own instruction files (such as{" "}
            <code>.github/copilot-instructions.md</code>) and Dogumentor&apos;s review guide, which are used together.
            When they disagree with yours, yours win. They apply to every agent review of {current.repo || name}: its project and the pull requests
            you import.
          </DialogDescription>
        </DialogHeader>
        <Tabs value={tab} onValueChange={(v) => setTab(v as Tab)} className="flex min-h-0 flex-1 flex-col gap-3">
          <TabsList>
            <TabsTrigger value="active">Active instructions</TabsTrigger>
            <TabsTrigger value="form">{current.exists ? "Rebuild from the template" : "Build from the template"}</TabsTrigger>
          </TabsList>

          <TabsContent value="active" className="flex min-h-0 flex-1 flex-col gap-3">
            {!current.exists && !dirty ? (
              <div className="text-muted-foreground grid justify-items-start gap-3 rounded-lg border border-dashed p-6 text-sm">
                <p>
                  No instructions for this repo yet, so agents follow only the repo&apos;s own instruction files
                  together with Dogumentor&apos;s review guide.
                </p>
                <p>
                  Build them from the template, where you answer a few questions, or write them yourself in Markdown.
                </p>
                <div className="flex gap-2">
                  <Button size="sm" onClick={() => setTab("form")}>
                    <Sparkles />
                    Build from the template
                  </Button>
                  <Button size="sm" variant="outline" onClick={() => setText(`# Review instructions for ${current.repo}\n\n`)}>
                    <PencilLine />
                    Write them myself
                  </Button>
                </div>
              </div>
            ) : (
              <>
                <div className="text-muted-foreground flex flex-wrap items-center gap-2 text-xs">
                  {current.exists && (
                    <Badge variant="outline">{current.edited ? "Edited by hand" : "Built from the template"}</Badge>
                  )}
                  <span>Markdown. Edit it here; agents get exactly this text.</span>
                  <code className="ml-auto truncate" title={current.path}>
                    {current.path.replace(/^.*\/\.config\//, "~/.config/")}
                  </code>
                </div>
                <Textarea
                  aria-label="Active instructions"
                  className="min-h-[22rem] flex-1 resize-none font-mono text-xs leading-relaxed"
                  value={text}
                  onChange={(e) => setText(e.target.value)}
                />
              </>
            )}
          </TabsContent>

          <TabsContent value="form" className="min-h-0 flex-1 overflow-y-auto pr-1">
            <div className="grid gap-5 text-sm">
              <div className="text-muted-foreground grid gap-1.5">
                <p>
                  Each field fills a gap in Dogumentor&apos;s instructions template. Dogumentor adds a line to each
                  telling the agent how to use it, such as &quot;a break of these is a critical or high finding&quot;.
                  Leave a field empty to leave it out; the repo&apos;s own files and the review guide cover it then.
                </p>
                <p>Write in plain sentences or lists. Short and specific works best.</p>
              </div>
              {current.edited && (
                <p className="border-warning/40 bg-warning/10 text-warning rounded-md border px-3 py-2 text-xs">
                  You edited the active instructions by hand. Building from the template replaces them, edits
                  included. Rules under &quot;Resolved findings&quot; are kept.
                </p>
              )}
              {fields.map((f) => (
                <FieldInput
                  key={f.key}
                  field={f}
                  value={answers[f.key] ?? ""}
                  onChange={(v) => setAnswers((a) => ({ ...a, [f.key]: v }))}
                />
              ))}
            </div>
          </TabsContent>
        </Tabs>
        <DialogFooter className="items-center gap-2 sm:justify-start">
          {current.exists && (
            <Button variant="ghost" size="sm" disabled={!!busy} onClick={() => setConfirmRemove(true)}>
              <Trash2 />
              Remove
            </Button>
          )}
          <span className="flex-1" />
          {tab === "active" ? (
            <>
              {dirty && (
                <Button variant="ghost" size="sm" disabled={!!busy} onClick={() => setText(current.text)}>
                  Undo changes
                </Button>
              )}
              <Button size="sm" disabled={!dirty || !text.trim() || !!busy} onClick={save}>
                {busy === "save" && <Loader2 className="animate-spin" />}
                Save
              </Button>
            </>
          ) : (
            <>
              <span className="text-muted-foreground text-xs">
                {filled} of {fields.length} filled in
              </span>
              <Button size="sm" disabled={filled === 0 || !!busy} onClick={build}>
                {busy === "build" ? <Loader2 className="animate-spin" /> : <Sparkles />}
                {current.exists ? "Rebuild instructions" : "Build instructions"}
              </Button>
            </>
          )}
        </DialogFooter>
      </DialogContent>
      <AlertDialog open={confirmRemove} onOpenChange={(o) => !busy && setConfirmRemove(o)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Remove your instructions for {current.repo}?</AlertDialogTitle>
            <AlertDialogDescription>
              Agents then follow only the repo&apos;s own instruction files together with Dogumentor&apos;s review guide. Reviews
              that already started keep their copy.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={!!busy}>Keep them</AlertDialogCancel>
            <AlertDialogAction
              disabled={!!busy}
              onClick={(e) => {
                e.preventDefault();
                remove();
              }}
            >
              Remove
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Dialog>
  );
}

function FieldInput({ field, value, onChange }: { field: RepoField; value: string; onChange: (v: string) => void }) {
  const id = `repo-instr-${field.key}`;
  return (
    <div className="grid gap-1.5">
      <label htmlFor={id} className="font-medium">
        {field.label}
      </label>
      <p className="text-muted-foreground text-xs">{field.hint}</p>
      <p className="bg-muted/50 rounded-md px-2.5 py-1.5 text-xs">
        <b>How it changes the review:</b> {field.effect}
      </p>
      <Textarea
        id={id}
        rows={Math.min(6, Math.max(field.example.split("\n").length, value.split("\n").length) + 1)}
        className="text-sm"
        placeholder={`For example:\n${field.example}`}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  );
}
