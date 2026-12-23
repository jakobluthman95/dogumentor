import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { ChevronRight, Loader2, Plug, RefreshCw, ShieldAlert, Unplug } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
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
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { errorMessage, SetupService, type AgentStatus, type ConnectPlanView } from "@/lib/api";
import { cn } from "@/lib/utils";
import { Pre } from "@/components/pre";
import { describePart, needsAction, parts, type Tone } from "@/lib/agent-parts";

const toneClass: Record<Tone, string> = {
  ok: "bg-success",
  warn: "bg-warning",
  off: "bg-muted-foreground/40",
  info: "bg-info/70",
};

function PartChip({ part, label, state }: { part: string; label: string; state: string }) {
  const d = describePart(part, state);
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Badge variant="outline" className="gap-1.5 font-normal">
          <span className={cn("size-1.5 rounded-full", toneClass[d.tone])} />
          {label}
        </Badge>
      </TooltipTrigger>
      <TooltipContent className="max-w-64">{d.text}</TooltipContent>
    </Tooltip>
  );
}

export function AgentsCard({ onChanged, compact = false }: { onChanged?: () => void; compact?: boolean }) {
  const [agents, setAgents] = useState<AgentStatus[] | null>(null);
  const [error, setError] = useState("");
  const [plan, setPlan] = useState<ConnectPlanView | null>(null);
  const [busy, setBusy] = useState<string | null>(null);

  const load = useCallback(() => {
    SetupService.Agents()
      .then((a) => {
        setAgents(a ?? []);
        setError("");
      })
      .catch((err) => {
        setAgents([]);
        setError(errorMessage(err));
      });
  }, []);
  useEffect(() => {
    load();
    window.addEventListener("focus", load);
    return () => window.removeEventListener("focus", load);
  }, [load]);

  async function preview(id: string, remove = false, takePlan = false) {
    setBusy(id);
    try {
      setPlan(await SetupService.PlanConnect(id, remove, takePlan));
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
      const msgs = (await SetupService.ApplyConnect(plan.id)) ?? [];
      toast.success(msgs[msgs.length - 1] ?? "Done", { description: msgs.slice(0, -1).join(" ") || undefined });
      setPlan(null);
      load();
      onChanged?.();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(null);
    }
  }

  const found = (agents ?? []).filter((a) => a.detected || a.connected);
  const others = (agents ?? []).filter((a) => !a.detected && !a.connected);

  const row = (a: AgentStatus) => (
    <li key={a.id} className="flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-3 text-sm">
      <div className="grid min-w-36 flex-1 gap-0.5">
        <span className="font-medium">{a.label}</span>
        {a.note && <span className="text-muted-foreground text-xs">{a.note}</span>}
      </div>
      <div className="flex flex-wrap gap-1.5">
        {parts.map((p) => (
          <PartChip key={p.key} part={p.key} label={p.label} state={a[p.key]} />
        ))}
      </div>
      <div className="flex gap-1">
        {a.planHook === "other" && (
          <Button variant="ghost" size="sm" disabled={busy !== null} onClick={() => preview(a.id, false, true)}>
            Take over plans
          </Button>
        )}
        {a.connected && !needsAction(a) ? (
          <Button
            variant="ghost"
            size="icon-sm"
            disabled={busy !== null}
            onClick={() => preview(a.id, true)}
            aria-label={`Disconnect ${a.label}`}
          >
            {busy === a.id ? <Loader2 className="animate-spin" /> : <Unplug />}
          </Button>
        ) : (
          <Button variant="outline" size="sm" disabled={busy !== null} onClick={() => preview(a.id)}>
            {busy === a.id ? <Loader2 className="animate-spin" /> : a.connected ? <RefreshCw /> : <Plug />}
            {a.connected ? "Update" : "Connect"}
          </Button>
        )}
      </div>
      {a.approve && (
        <div role="status" className="border-warning/40 bg-warning/10 flex w-full items-start gap-2 rounded-md border px-3 py-2">
          <ShieldAlert className="text-warning mt-0.5 size-4 shrink-0" />
          <div className="grid gap-0.5">
            <span className="font-medium">Approve the hooks in {a.label}</span>
            <span className="text-muted-foreground">
              {a.approve} Until then, reviews you send to a closed session don&apos;t arrive. This message goes away when it&apos;s done.
            </span>
          </div>
        </div>
      )}
    </li>
  );

  return (
    <div className="grid gap-3">
      {error && <p className="text-destructive text-sm">{error}</p>}
      {!agents ? (
        <Loader2 className="text-muted-foreground animate-spin" />
      ) : (
        <>
          {found.length > 0 ? (
            <ul className="divide-y rounded-lg border">{found.map(row)}</ul>
          ) : (
            !error && <p className="text-muted-foreground text-sm">No coding agents found on this Mac yet.</p>
          )}
          {others.length > 0 && (
            <Collapsible defaultOpen={!compact && found.length === 0}>
              <CollapsibleTrigger className="text-muted-foreground hover:text-foreground group flex items-center gap-1 text-xs font-medium">
                <ChevronRight className="size-3.5 transition-transform group-data-[state=open]:rotate-90" />
                Other agents ({others.length})
              </CollapsibleTrigger>
              <CollapsibleContent>
                <ul className="mt-2 divide-y rounded-lg border">{others.map(row)}</ul>
              </CollapsibleContent>
            </Collapsible>
          )}
        </>
      )}

      <AlertDialog open={!!plan} onOpenChange={(o) => !o && busy !== "apply" && setPlan(null)}>
        <AlertDialogContent className="sm:max-w-2xl">
          <AlertDialogHeader>
            <AlertDialogTitle>
              {plan?.remove ? "Disconnect" : "Connect"} {plan?.label}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {plan?.id
                ? "Dogumentor will make these changes, and keep a backup of every file it edits."
                : plan?.remove
                  ? "There's nothing from Dogumentor to remove."
                  : "Everything that can be set up from here already is."}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <div className="grid max-h-[60vh] min-w-0 gap-3 overflow-y-auto">
            {(plan?.steps ?? []).map((s, i) => (
              <div key={i} className="grid min-w-0 gap-1.5 text-sm">
                <div className="flex items-start gap-2">
                  <Badge variant={s.kind === "change" ? "default" : "secondary"} className="shrink-0 capitalize">
                    {s.part}
                  </Badge>
                  <span className={cn("min-w-0 break-words", s.kind !== "change" && "text-muted-foreground")}>
                    {s.note.split("\n")[0]}
                  </span>
                </div>
                {s.kind === "change" && s.diff && <Pre text={s.diff} diff />}
                {s.kind === "change" && s.command && s.command.length > 0 && <Pre text={s.command.join(" ")} />}
                {s.kind === "manual" && s.note.includes("\n") && <Pre text={s.note.slice(s.note.indexOf("\n") + 1).trim()} />}
              </div>
            ))}
            {(plan?.hints ?? []).map((h) => (
              <p key={h} className="text-muted-foreground text-xs">
                💡 {h}
              </p>
            ))}
          </div>
          <AlertDialogFooter>
            {plan?.id ? (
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
                  {plan.remove ? "Disconnect" : "Connect"}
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
