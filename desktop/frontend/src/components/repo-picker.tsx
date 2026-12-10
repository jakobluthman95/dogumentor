import { useState } from "react";
import { toast } from "sonner";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { CodeReviewService, errorMessage } from "@/lib/api";

/** Asks for a folder; adds it if it's a repo or a plain project folder, or lets you tick the repos inside it. */
export function useAddRepo(onAdded: () => void) {
  const [found, setFound] = useState<{ folder: string; repos: string[] } | null>(null);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);

  async function start() {
    try {
      const folder = await CodeReviewService.PickFolder();
      if (!folder) return;
      const repos = (await CodeReviewService.FindRepos(folder)) ?? [];
      if (repos.length === 0 || (repos.length === 1 && repos[0] === folder)) {
        await add([folder]);
        return;
      }
      setPicked(new Set());
      setFound({ folder, repos });
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function add(paths: string[]) {
    setBusy(true);
    try {
      await CodeReviewService.AddRepos(paths);
      toast.success(paths.length === 1 ? "Added" : `${paths.length} added`);
      setFound(null);
      onAdded();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  const dialog = (
    <Dialog open={!!found} onOpenChange={(o) => !o && setFound(null)}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Add projects</DialogTitle>
          <DialogDescription>
            Git repos found in {found?.folder}. Tick the ones to add as projects, or add the folder itself to review it
            without git.
          </DialogDescription>
        </DialogHeader>
        <ul className="grid max-h-80 gap-1.5 overflow-y-auto">
          {found?.repos.map((r) => (
            <li key={r}>
              <label className="flex cursor-pointer items-center gap-2 text-sm">
                <Checkbox
                  checked={picked.has(r)}
                  onCheckedChange={(v) =>
                    setPicked((p) => {
                      const n = new Set(p);
                      if (v === true) n.add(r);
                      else n.delete(r);
                      return n;
                    })
                  }
                />
                <span className="font-medium">{r.split("/").pop()}</span>
                <span className="text-muted-foreground truncate text-xs">{r}</span>
              </label>
            </li>
          ))}
        </ul>
        <DialogFooter>
          <Button variant="ghost" onClick={() => setFound(null)}>
            Cancel
          </Button>
          <Button variant="outline" disabled={busy} onClick={() => found && add([found.folder])}>
            Add {found?.folder.split("/").pop()} itself
          </Button>
          <Button disabled={picked.size === 0 || busy} onClick={() => add([...picked])}>
            {busy && <Loader2 className="animate-spin" />}
            Add {picked.size || ""}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );

  return { start, add, dialog };
}
