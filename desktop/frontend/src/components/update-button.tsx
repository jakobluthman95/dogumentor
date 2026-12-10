import { ArrowDownToLine, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { ProgressBar, stepLabel, UpdateSteps } from "@/components/update-progress";
import { useUpdate } from "@/lib/use-update";

export function UpdateButton() {
  const { state, install } = useUpdate();
  if (!state?.canInstall && !state?.installing) return null;

  if (state.installing) {
    return (
      <div className="no-drag flex shrink-0 items-center">
        <Button size="sm" disabled className="relative overflow-hidden disabled:opacity-90">
          <Loader2 className="animate-spin" />
          <span className="tabular-nums">{stepLabel(state)}</span>
          {state.step === "download" && state.progress > 0 && (
            <ProgressBar value={state.progress} className="absolute inset-x-0 bottom-0 rounded-none" />
          )}
        </Button>
        <div className="bg-popover text-popover-foreground ring-foreground/10 absolute top-full right-3 z-40 mt-2 grid w-64 gap-2 rounded-lg p-3 shadow-lg ring-1">
          <span className="text-sm font-medium">Updating to v{state.latest}</span>
          <UpdateSteps state={state} />
        </div>
      </div>
    );
  }

  return (
    <div className="no-drag flex shrink-0 items-center">
      <Tooltip>
        <TooltipTrigger asChild>
          <Button size="sm" onClick={install}>
            <ArrowDownToLine />
            Update to v{state.latest}
          </Button>
        </TooltipTrigger>
        <TooltipContent>
          Downloads v{state.latest}, {state.managesCli ? "updates dgm too, " : ""}and restarts the app. Release notes are
          in Settings → Updates.
        </TooltipContent>
      </Tooltip>
    </div>
  );
}
