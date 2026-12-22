import { useCallback, useEffect, useRef, useState } from "react";
import { CircleAlert, CircleCheck, CircleHelp, Info, Loader2, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { CheckState, errorMessage, SetupService, type Check } from "@/lib/api";
import { openHelp } from "@/lib/help";
import { AgentsCard } from "@/components/agents-card";
import { CliCard } from "@/components/cli-card";

const checkHelp: Record<string, [string, string?]> = {
  config: ["configuration"],
  docs: ["setup"],
  notion: ["notion", "connecting-notion"],
  github: ["sharing", "connecting-github"],
  gh: ["app", "review-requests"],
  git: ["setup", "requirements"],
  skill: ["agents", "the-skill"],
};

export function SetupView({ onChecks }: { onChecks?: (checks: Check[]) => void }) {
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [checksError, setChecksError] = useState("");
  const onChecksRef = useRef(onChecks);
  onChecksRef.current = onChecks;

  const load = useCallback(() => {
    setChecks(null);
    setChecksError("");
    SetupService.Checks()
      .then((c) => {
        setChecks(c ?? []);
        onChecksRef.current?.(c ?? []);
      })
      .catch((err) => {
        setChecks([]);
        setChecksError(errorMessage(err));
      });
  }, []);

  useEffect(load, [load]);

  return (
    <div className="min-h-0 flex-1 overflow-y-auto">
      <div className="mx-auto grid max-w-3xl gap-10 px-8 py-10">
        <section className="grid gap-3">
          <div className="flex items-center gap-2">
            <h2 className="text-lg font-semibold">Your setup</h2>
            <Button variant="ghost" size="icon-sm" onClick={load} aria-label="Check again">
              <RefreshCw />
            </Button>
          </div>
          <p className="text-muted-foreground text-sm">
            The same checks as <code>dgm doctor</code>. Only the docs folder is required; Notion and GitHub are only needed
            to publish.
          </p>
          {checksError && <p className="text-destructive text-sm">{checksError}</p>}
          {!checks ? (
            <Loader2 className="text-muted-foreground animate-spin" />
          ) : (
            <ul className="divide-y rounded-lg border">
              {checks.map((c, i) => (
                <li key={c.name + i} className="flex items-start gap-3 px-4 py-3 text-sm">
                  <CheckIcon state={c.state} />
                  <span className="w-16 shrink-0 font-medium">{c.name}</span>
                  <span className="text-muted-foreground min-w-0 flex-1 break-words">{c.detail}</span>
                  {c.state !== CheckState.CheckOK && checkHelp[c.name] && (
                    <Button
                      variant="ghost"
                      size="sm"
                      className="-my-1 shrink-0"
                      onClick={() => openHelp(...checkHelp[c.name])}
                    >
                      <CircleHelp />
                      How to
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          )}
        </section>

        <section className="grid gap-3">
          <h2 className="text-lg font-semibold">Command-line tool</h2>
          <CliCard onChanged={load} />
        </section>

        <section className="grid gap-3">
          <h2 className="text-lg font-semibold">Agents</h2>
          <p className="text-muted-foreground text-sm">
            Connecting an agent gives it Dogumentor&apos;s instructions (the skill), its tools (reviews in this app,
            finding and writing docs) and, where the agent allows it, hooks that open plans here and deliver your
            reviews. Dogumentor shows every change before writing anything.{" "}
            <button type="button" className="underline underline-offset-2" onClick={() => openHelp("agents")}>
              Learn more
            </button>
          </p>
          <AgentsCard onChanged={load} />
        </section>
      </div>
    </div>
  );
}

function CheckIcon({ state }: { state: CheckState }) {
  switch (state) {
    case CheckState.CheckOK:
      return <CircleCheck className="mt-0.5 size-4 shrink-0 text-success" />;
    case CheckState.CheckProblem:
      return <CircleAlert className="text-destructive mt-0.5 size-4 shrink-0" />;
    default:
      return <Info className="text-muted-foreground mt-0.5 size-4 shrink-0" />;
  }
}
