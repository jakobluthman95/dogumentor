import { useImperativeHandle, useState } from "react";
import { Browser, Clipboard } from "@wailsio/runtime";
import { toast } from "sonner";
import { Copy, Link2, Link2Off, Loader2, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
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
import { errorMessage, ShareService, type ShareEntry, type SharePlanView } from "@/lib/api";
import { LearnMore } from "@/components/learn-more";
import { cn } from "@/lib/utils";

export type ShareHandle = { share: () => void; copy: () => void; unshare: () => void };

type Props = { rel: string; entry?: ShareEntry; buttonsClassName?: string; ref?: React.Ref<ShareHandle> };

export function ShareActions({ rel, entry, buttonsClassName, ref }: Props) {
  const [plan, setPlan] = useState<SharePlanView | null>(null);
  const [confirmUnshare, setConfirmUnshare] = useState(false);
  const [busy, setBusy] = useState(false);

  async function copy(url: string) {
    await Clipboard.SetText(url);
    toast.success("Link copied");
  }

  async function review() {
    setBusy(true);
    try {
      const p = await ShareService.PlanShare(rel);
      if (p.kind === "unchanged") {
        toast.info("The shared link is up to date", { action: { label: "Copy link", onClick: () => copy(p.url) } });
        return;
      }
      setPlan(p);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function apply() {
    if (!plan) return;
    setBusy(true);
    try {
      const res = await ShareService.ApplyShare(plan.id);
      for (const p of res.problems ?? []) toast.warning(p);
      if (res.error) toast.error(res.error);
      else {
        await Clipboard.SetText(res.url);
        toast.success(plan.kind === "create" ? "Shared, link copied" : "Shared link updated, link copied", {
          action: { label: "Open", onClick: () => Browser.OpenURL(res.url) },
        });
      }
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
      setPlan(null);
    }
  }

  async function unshare() {
    if (!entry) return;
    setBusy(true);
    try {
      const gone = await ShareService.Unshare(rel, entry.gistId);
      toast.success(gone ? "The gist was already gone; share removed" : "Share deleted");
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
      setConfirmUnshare(false);
    }
  }

  useImperativeHandle(ref, () => ({
    share: () => void review(),
    copy: () => entry && void copy(entry.url),
    unshare: () => entry && setConfirmUnshare(true),
  }));

  return (
    <>
      <span className={cn("flex items-center gap-1", buttonsClassName)}>
        {entry ? (
          <>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button variant="ghost" size="icon-sm" onClick={() => copy(entry.url)} aria-label="Copy share link">
                  <Copy />
                </Button>
              </TooltipTrigger>
              <TooltipContent>Copy share link</TooltipContent>
            </Tooltip>
            {entry.changed && (
              <Button variant="outline" size="sm" onClick={review} disabled={busy}>
                {busy ? <Loader2 className="animate-spin" /> : <RefreshCw />}
                Update link
              </Button>
            )}
            <Tooltip>
              <TooltipTrigger asChild>
                <Button variant="ghost" size="icon-sm" onClick={() => setConfirmUnshare(true)} aria-label="Stop sharing">
                  <Link2Off />
                </Button>
              </TooltipTrigger>
              <TooltipContent>Stop sharing</TooltipContent>
            </Tooltip>
          </>
        ) : (
          <Button variant="outline" size="sm" onClick={review} disabled={busy}>
            {busy ? <Loader2 className="animate-spin" /> : <Link2 />}
            Share link
          </Button>
        )}
      </span>

      <AlertDialog open={!!plan} onOpenChange={(o) => !o && !busy && setPlan(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{plan?.kind === "create" ? "Share by secret link" : "Update shared link"}</AlertDialogTitle>
            <AlertDialogDescription>
              {plan?.question} Anyone with the link can read it. <LearnMore topic="sharing" />
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={busy}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              disabled={busy}
              onClick={(e) => {
                e.preventDefault();
                apply();
              }}
            >
              {busy && <Loader2 className="animate-spin" />}
              {plan?.kind === "create" ? "Share" : "Update"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog open={confirmUnshare} onOpenChange={(o) => !busy && setConfirmUnshare(o)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Stop sharing this doc?</AlertDialogTitle>
            <AlertDialogDescription>
              The gist {entry?.url} is deleted and the link stops working for everyone. This can't be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={busy}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={busy}
              onClick={(e) => {
                e.preventDefault();
                unshare();
              }}
            >
              {busy && <Loader2 className="animate-spin" />}
              Delete link
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
