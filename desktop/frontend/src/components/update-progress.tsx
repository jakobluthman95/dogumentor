import { Check, Circle, Loader2, X } from "lucide-react";
import type { UpdateState } from "@/lib/api";
import { cn } from "@/lib/utils";

const allSteps = [
  { id: "download", label: "Download" },
  { id: "verify", label: "Check the download" },
  { id: "install", label: "Install the app" },
  { id: "cli", label: "Update dgm" },
  { id: "restart", label: "Restart" },
];

export function updateSteps(state: UpdateState) {
  return allSteps.filter((s) => s.id !== "cli" || state.managesCli);
}

export function stepLabel(state: UpdateState) {
  switch (state.step) {
    case "download":
      return state.progress > 0 ? `Downloading ${Math.round(state.progress * 100)}%` : "Downloading…";
    case "verify":
      return "Checking…";
    case "install":
      return "Installing…";
    case "cli":
      return "Updating dgm…";
    case "restart":
      return "Restarting…";
    default:
      return "Updating…";
  }
}

export function ProgressBar({ value, className }: { value: number; className?: string }) {
  return (
    <div
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(value * 100)}
      className={cn("bg-primary/20 h-1 overflow-hidden rounded-full", className)}
    >
      <div className="bg-primary h-full transition-[width] duration-150" style={{ width: `${value * 100}%` }} />
    </div>
  );
}

export function UpdateSteps({ state }: { state: UpdateState }) {
  const steps = updateSteps(state);
  const marker = state.step || state.failedStep;
  if (!marker) return null;
  const current = steps.findIndex((s) => s.id === marker);

  return (
    <ol className="grid gap-1.5 text-sm" aria-live="polite">
      {steps.map((s, i) => {
        const failed = state.failedStep === s.id;
        const done = i < current;
        const active = i === current && !failed;
        return (
          <li key={s.id} className="grid grid-cols-[1rem_minmax(0,1fr)] items-center gap-x-2">
            {failed ? (
              <X className="text-destructive size-4" />
            ) : done ? (
              <Check className="text-success size-4" />
            ) : active ? (
              <Loader2 className="text-primary size-4 animate-spin" />
            ) : (
              <Circle className="text-muted-foreground/50 size-3 justify-self-center" />
            )}
            <span className={cn(!done && !active && !failed && "text-muted-foreground", failed && "text-destructive")}>
              {active ? stepLabel(state) : s.label}
            </span>
            {active && s.id === "download" && state.progress > 0 && (
              <ProgressBar value={state.progress} className="col-start-2 mt-1" />
            )}
          </li>
        );
      })}
    </ol>
  );
}
