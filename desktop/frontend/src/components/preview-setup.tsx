import { useEffect, useState } from "react";
import { Bot, ChevronDown, FileCog } from "lucide-react";
import { toast } from "sonner";
import { TargetText } from "@/components/target-options";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { CodeReviewService, ReviewService, errorMessage, type Target } from "@/lib/api";

// SetupLine shows the app's preview setup file: what wraps every previewed
// component (providers, plugins, container). It opens the file, or asks an
// agent to write it.
export function SetupLine({ root, path, file, problem }: { root: string; path: string; file: string; problem: string }) {
  const [targets, setTargets] = useState<Target[]>([]);
  useEffect(() => {
    ReviewService.Targets().then((t) => setTargets(t ?? []));
  }, []);
  if (!file) return null;
  const name = file.split("/").pop();
  return (
    <div className="grid gap-1.5 text-xs">
      <div className="flex items-center gap-1.5">
        <FileCog className="text-muted-foreground size-3.5 shrink-0" />
        <span className="text-muted-foreground">Setup file</span>
        <code className="truncate text-[11px]" title={file}>
          {name}
        </code>
      </div>
      <p className="text-muted-foreground">The providers, plugins and container around every component previewed in this app.</p>
      <div className="flex flex-wrap gap-1.5">
        <Button size="sm" variant="outline" className="h-7 text-xs" onClick={() => CodeReviewService.OpenPreviewSetup(file).catch((e) => toast.error(errorMessage(e)))}>
          Edit
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button size="sm" variant="outline" className="h-7 text-xs">
              <Bot /> Write with agent <ChevronDown />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start">
            {targets.map((t) => (
              <DropdownMenuItem
                key={t.id}
                onSelect={() =>
                  CodeReviewService.RequestSetupFile(root, path, problem, t.id)
                    .then((msg) => toast.success(msg))
                    .catch((e) => toast.error(errorMessage(e)))
                }
              >
                <TargetText target={t} />
              </DropdownMenuItem>
            ))}
            {targets.length > 0 && <DropdownMenuSeparator />}
            <DropdownMenuItem
              onSelect={() =>
                CodeReviewService.SetupRequest(root, path, problem)
                  .then((text) => navigator.clipboard.writeText(text))
                  .then(() => toast.success("Copied the request. Paste it into an agent."))
                  .catch((e) => toast.error(errorMessage(e)))
              }
            >
              Copy the request
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
  );
}
