import { useCallback, useEffect, useRef, useState } from "react";
import { Clipboard } from "@wailsio/runtime";
import { toast } from "sonner";
import { CircleAlert, CircleCheck, CircleHelp, Info, Loader2, Plug, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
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
import {
  CheckState,
  errorMessage,
  SetupService,
  type Check,
  type ClientStatus,
  type ConnectPlanView,
} from "@/lib/api";
import { openHelp } from "@/lib/help";

const checkHelp: Record<string, [string, string?]> = {
  config: ["configuration"],
  docs: ["setup"],
  notion: ["notion", "connecting-notion"],
  github: ["sharing", "connecting-github"],
  git: ["setup", "requirements"],
  skill: ["agents", "the-skill"],
};

export function SetupView({ onChecks }: { onChecks?: (checks: Check[]) => void }) {
  const [checks, setChecks] = useState<Check[] | null>(null);
  const [agents, setAgents] = useState<ClientStatus[] | null>(null);
  const [agentsError, setAgentsError] = useState("");
  const [plan, setPlan] = useState<ConnectPlanView | null>(null);
  const [busy, setBusy] = useState<string | null>(null);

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
    SetupService.Agents()
      .then((a) => {
        setAgents(a ?? []);
        setAgentsError("");
      })
      .catch((err) => {
        setAgents([]);
        setAgentsError(errorMessage(err));
      });
  }, []);

  useEffect(load, [load]);

  async function connect(client: string) {
    setBusy(client);
    try {
      setPlan(await SetupService.PlanConnect(client));
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(null);
    }
  }

  async function apply() {
    if (!plan?.id) return;
    setBusy("apply");
    try {
      toast.success(await SetupService.ApplyConnect(plan.id));
      setPlan(null);
      load();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(null);
    }
  }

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
              {checks.map((c) => (
                <li key={c.name} className="flex items-start gap-3 px-4 py-3 text-sm">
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
          <h2 className="text-lg font-semibold">Connect an agent</h2>
          <p className="text-muted-foreground text-sm">
            Gives your coding agent Dogumentor&apos;s tools: reviews in this app, and searching your docs. Dogumentor shows the change
            before writing anything.{" "}
            <button type="button" className="underline underline-offset-2" onClick={() => openHelp("agents", "the-mcp-server")}>
              Learn more
            </button>
          </p>
          {agentsError && <p className="text-destructive text-sm">{agentsError}</p>}
          {!agents ? (
            <Loader2 className="text-muted-foreground animate-spin" />
          ) : (
            <ul className="divide-y rounded-lg border">
              {agents.map((a) => (
                <li key={a.name} className="flex items-center gap-3 px-4 py-2.5 text-sm">
                  <span className="flex-1">{a.label}</span>
                  {a.installed ? (
                    <Badge variant="secondary">
                      <CircleCheck className="text-emerald-600 dark:text-emerald-500" />
                      Connected
                    </Badge>
                  ) : (
                    <Button variant="outline" size="sm" disabled={busy !== null} onClick={() => connect(a.name)}>
                      {busy === a.name ? <Loader2 className="animate-spin" /> : <Plug />}
                      {a.manual ? "Show config" : "Connect"}
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>

      <AlertDialog open={!!plan} onOpenChange={(o) => !o && busy !== "apply" && setPlan(null)}>
        <AlertDialogContent className="sm:max-w-2xl">
          <AlertDialogHeader>
            <AlertDialogTitle>Connect {plan?.label}</AlertDialogTitle>
            <AlertDialogDescription>
              {plan?.kind === "file" && <>Dogumentor will make this change to {plan.path}, and keep a backup of the old file.</>}
              {plan?.kind === "command" && <>Dogumentor will run this command:</>}
              {(plan?.kind === "manual" || plan?.kind === "up-to-date") && plan?.note}
            </AlertDialogDescription>
          </AlertDialogHeader>
          {plan?.kind === "file" && <Pre text={plan.diff} diff />}
          {plan?.kind === "command" && <Pre text={(plan.command ?? []).join(" ")} />}
          {plan?.kind === "manual" && <Pre text={plan.snippet} />}
          <AlertDialogFooter>
            {plan?.kind === "manual" ? (
              <>
                <AlertDialogCancel>Close</AlertDialogCancel>
                <AlertDialogAction
                  onClick={async () => {
                    await Clipboard.SetText(plan.snippet);
                    toast.success("Copied");
                  }}
                >
                  Copy
                </AlertDialogAction>
              </>
            ) : plan?.id ? (
              <>
                <AlertDialogCancel disabled={busy === "apply"}>Cancel</AlertDialogCancel>
                <AlertDialogAction
                  disabled={busy === "apply"}
                  onClick={(e) => {
                    e.preventDefault();
                    apply();
                  }}
                >
                  {busy === "apply" && <Loader2 className="animate-spin" />}
                  Connect
                </AlertDialogAction>
              </>
            ) : (
              <AlertDialogCancel>Close</AlertDialogCancel>
            )}
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}

function Pre({ text, diff = false }: { text: string; diff?: boolean }) {
  return (
    <pre className="bg-muted max-h-80 overflow-auto rounded-md p-3 font-mono text-xs leading-relaxed whitespace-pre">
      {diff
        ? text.split("\n").map((line, i) => (
            <div key={i} className={diffLineClass(line)}>
              {line || " "}
            </div>
          ))
        : text}
    </pre>
  );
}

function diffLineClass(line: string): string {
  if (/^(diff --git|index |--- |\+\+\+ )/.test(line)) return "text-muted-foreground";
  if (line.startsWith("@@")) return "text-sky-600 dark:text-sky-400";
  if (line.startsWith("+")) return "bg-emerald-500/10 text-emerald-700 dark:text-emerald-400";
  if (line.startsWith("-")) return "bg-rose-500/10 text-rose-700 dark:text-rose-400";
  return "";
}

function CheckIcon({ state }: { state: CheckState }) {
  switch (state) {
    case CheckState.CheckOK:
      return <CircleCheck className="mt-0.5 size-4 shrink-0 text-emerald-600 dark:text-emerald-500" />;
    case CheckState.CheckProblem:
      return <CircleAlert className="text-destructive mt-0.5 size-4 shrink-0" />;
    default:
      return <Info className="text-muted-foreground mt-0.5 size-4 shrink-0" />;
  }
}
