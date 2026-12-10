import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { CircleCheck, Download, Info, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { errorMessage, SetupService, type CLIState, type PathPlan } from "@/lib/api";
import { Pre } from "@/components/pre";

export function CliCard({ onChanged }: { onChanged?: () => void }) {
  const [cli, setCli] = useState<CLIState | null>(null);
  const [path, setPath] = useState<PathPlan | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    SetupService.CLI().then(setCli).catch(() => setCli(null));
    SetupService.PlanPath().then(setPath).catch(() => setPath(null));
  }, []);
  useEffect(load, [load]);

  async function run(fn: () => Promise<string>) {
    setBusy(true);
    try {
      toast.success(await fn());
      load();
      onChanged?.();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  if (!cli) return <Loader2 className="text-muted-foreground animate-spin" />;

  return (
    <div className="grid gap-3 rounded-lg border p-4 text-sm">
      <div className="flex flex-wrap items-start gap-3">
        {cli.path ? (
          <CircleCheck className="mt-0.5 size-4 shrink-0 text-success" />
        ) : (
          <Info className="text-muted-foreground mt-0.5 size-4 shrink-0" />
        )}
        <div className="grid min-w-0 flex-1 gap-1">
          {cli.path ? (
            <span>
              <code>dgm</code> {cli.version} is installed in <code className="break-all">{cli.path}</code>
            </span>
          ) : (
            <span>
              <code>dgm</code> isn&apos;t installed yet. Agents run it to reach Dogumentor: its tools, hooks and
              commands.
            </span>
          )}
          {cli.needsUpdate && (
            <span className="text-muted-foreground">This app has a newer version ({cli.bundledVersion}).</span>
          )}
          {!cli.bundled && !cli.path && (
            <span className="text-muted-foreground">
              This build of the app doesn&apos;t include it; install it with <code>install.sh</code> (Help → Setup).
            </span>
          )}
        </div>
        {cli.canInstall && (!cli.path || cli.needsUpdate) && (
          <Button size="sm" disabled={busy} onClick={() => run(() => SetupService.InstallCLI())}>
            {busy ? <Loader2 className="animate-spin" /> : <Download />}
            {cli.path ? "Update" : "Install"}
          </Button>
        )}
      </div>
      {cli.managed && !cli.onPath && path?.diff && (
        <div className="grid gap-2">
          <p className="text-muted-foreground">
            To type <code>dgm</code> in a terminal, <code>~/.local/bin</code> needs to be on your PATH. Agents don&apos;t
            need this: they get the full path. Dogumentor can add this line to {path.file}:
          </p>
          <Pre text={path.diff} diff />
          <div>
            <Button variant="outline" size="sm" disabled={busy} onClick={() => run(() => SetupService.AddPath())}>
              Add it
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}
