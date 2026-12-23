import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Check as CheckIcon, FolderOpen, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { CheckState, errorMessage, SetupService, type Check, type DocsFolder } from "@/lib/api";
import { openHelp } from "@/lib/help";
import { cn } from "@/lib/utils";
import { GitHubCliCard } from "@/components/github-cli-card";
import { AgentsCard } from "@/components/agents-card";
import { CliCard } from "@/components/cli-card";

const steps = ["Docs folder", "Command-line tool", "Agents", "Publishing", "Done"];

export function FirstRun({ onDone }: { onDone: () => void }) {
  const [step, setStep] = useState(0);

  async function finish() {
    await SetupService.FinishSetup().catch(() => {});
    onDone();
  }

  return (
    <div className="bg-background fixed inset-0 z-50 flex flex-col">
      <div className="drag-region h-10 shrink-0" />
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto grid max-w-2xl gap-8 px-8 pb-10">
          <div className="grid gap-2">
            <h1 className="text-2xl font-semibold">Set up Dogumentor</h1>
            <p className="text-muted-foreground text-sm">
              A few steps, all optional except the docs folder. You can come back to this any time from Settings →
              General → Run setup again.
            </p>
          </div>
          <ol className="flex flex-wrap gap-2 text-xs">
            {steps.map((s, i) => (
              <li key={s}>
                <button
                  type="button"
                  onClick={() => setStep(i)}
                  className={cn(
                    "flex items-center gap-1.5 rounded-full border px-2.5 py-1",
                    i === step ? "border-primary text-foreground" : "text-muted-foreground",
                  )}
                >
                  {i < step ? <CheckIcon className="size-3" /> : <span>{i + 1}</span>}
                  {s}
                </button>
              </li>
            ))}
          </ol>

          {step === 0 && <FolderStep />}
          {step === 1 && (
            <section className="grid gap-3">
              <h2 className="text-lg font-semibold">The command-line tool</h2>
              <p className="text-muted-foreground text-sm">
                Agents run <code>dgm</code> to reach Dogumentor: its MCP server, its hooks, and the commands in the skill.
                The app carries it, so there&apos;s nothing else to download.
              </p>
              <CliCard />
            </section>
          )}
          {step === 2 && (
            <section className="grid gap-3">
              <h2 className="text-lg font-semibold">Connect your agents</h2>
              <p className="text-muted-foreground text-sm">
                Each agent gets Dogumentor&apos;s instructions and tools, and, where it allows it, hooks that open plans
                here and deliver your reviews. You see every change before it&apos;s written.
              </p>
              <AgentsCard compact />
            </section>
          )}
          {step === 3 && (
            <section className="grid gap-3">
              <h2 className="text-lg font-semibold">GitHub and publishing (optional)</h2>
              <p className="text-muted-foreground text-sm">
                Dogumentor works fully without these. Some features need the GitHub CLI (<code>gh</code>) itself and
                stay off without it; publishing to Notion and sharing by a secret GitHub link are set up separately.
              </p>
              <GitHubCliCard compact />
              <div className="flex flex-wrap gap-2">
                <Button variant="outline" size="sm" onClick={() => openHelp("notion", "connecting-notion")}>
                  How to connect Notion
                </Button>
                <Button variant="outline" size="sm" onClick={() => openHelp("sharing", "connecting-github")}>
                  How to share by link
                </Button>
              </div>
            </section>
          )}
          {step === 4 && <DoneStep />}

          <div className="flex items-center gap-2 border-t pt-4">
            <Button variant="ghost" onClick={finish}>
              {step === steps.length - 1 ? "Close" : "Skip setup"}
            </Button>
            <div className="ml-auto flex gap-2">
              {step > 0 && (
                <Button variant="outline" onClick={() => setStep(step - 1)}>
                  Back
                </Button>
              )}
              {step < steps.length - 1 ? (
                <Button onClick={() => setStep(step + 1)}>Next</Button>
              ) : (
                <Button onClick={finish}>Start using Dogumentor</Button>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

function FolderStep() {
  const [folder, setFolder] = useState<DocsFolder | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    SetupService.DocsFolder().then(setFolder);
  }, []);

  async function change(path: string) {
    setBusy(true);
    try {
      await SetupService.SetDocsFolder(path);
    } catch (err) {
      toast.error(errorMessage(err));
      setBusy(false);
    }
  }

  async function pick() {
    const p = await SetupService.PickDocsFolder().catch(() => "");
    if (p) change(p);
  }

  return (
    <section className="grid gap-3">
      <h2 className="text-lg font-semibold">Where your docs live</h2>
      <p className="text-muted-foreground text-sm">
        One folder of Markdown files, for you and your agents. Dogumentor never puts docs in your repos.
      </p>
      {!folder ? (
        <Loader2 className="text-muted-foreground animate-spin" />
      ) : (
        <div className="grid gap-3 rounded-lg border p-4 text-sm">
          <div className="flex flex-wrap items-center gap-3">
            <FolderOpen className="text-muted-foreground size-4 shrink-0" />
            <code className="min-w-0 flex-1 break-all">{folder.path}</code>
            <span className="text-muted-foreground text-xs">
              {folder.docs} {folder.docs === 1 ? "doc" : "docs"}
            </span>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" size="sm" disabled={busy} onClick={pick}>
              {busy && <Loader2 className="animate-spin" />}
              Choose another folder…
            </Button>
            {folder.suggested !== folder.path && (
              <Button variant="ghost" size="sm" disabled={busy} onClick={() => change(folder.suggested)}>
                Use {folder.suggested.replace(/^\/Users\/[^/]+/, "~")}
              </Button>
            )}
          </div>
          <p className="text-muted-foreground text-xs">Changing it restarts the app.</p>
        </div>
      )}
    </section>
  );
}

function DoneStep() {
  const [checks, setChecks] = useState<Check[] | null>(null);
  useEffect(() => {
    SetupService.Checks().then((c) => setChecks(c ?? []));
  }, []);
  return (
    <section className="grid gap-3">
      <h2 className="text-lg font-semibold">All set</h2>
      <p className="text-muted-foreground text-sm">
        The same checks as <code>dgm doctor</code>. Anything marked can be fixed later from Setup, at the bottom of the rail.
      </p>
      {!checks ? (
        <Loader2 className="text-muted-foreground animate-spin" />
      ) : (
        <ul className="divide-y rounded-lg border">
          {checks.map((c, i) => (
            <li key={c.name + i} className="flex items-start gap-3 px-4 py-2.5 text-sm">
              <span
                className={cn(
                  "mt-1.5 size-1.5 shrink-0 rounded-full",
                  c.state === CheckState.CheckOK
                    ? "bg-success"
                    : c.state === CheckState.CheckProblem
                      ? "bg-destructive"
                      : "bg-muted-foreground/50",
                )}
              />
              <span className="w-16 shrink-0 font-medium">{c.name}</span>
              <span className="text-muted-foreground min-w-0 flex-1 break-words">{c.detail}</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
