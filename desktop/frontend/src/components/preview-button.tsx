import { useCallback, useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { Eye } from "lucide-react";
import { openPreviewEvent } from "@/components/code-a11y";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { PreviewDialog, type PreviewFlag, type PreviewTarget } from "@/components/preview-dialog";
import { CodeReviewService, errorMessage, type CodeSession, type FileChange, type Target } from "@/lib/api";
import { stopJobs } from "@/lib/a11y-jobs";
import { holdHosts, hostsSettled } from "@/lib/preview-hosts";

type Info = {
  offered: boolean;
  status: string;
  skipped?: string;
};

type Rendered = { targets: PreviewTarget[]; flags: PreviewFlag[]; styleNote: string; noStyles: boolean; routes: string[]; setupFile: string };

export function PreviewButton({
  file,
  session,
  onAddComment,
}: {
  file: FileChange;
  session: CodeSession;
  targets: Target[];
  onAddComment?: (line: number, body: string) => void;
}) {
  const [info, setInfo] = useState<Info | null>(null);
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [rendered, setRendered] = useState<Rendered | null>(null);

  useEffect(() => {
    let live = true;
    CodeReviewService.PreviewInfo(session.root, file).then((i) => live && setInfo(i as Info));
    return () => {
      live = false;
    };
  }, [session.root, file]);

  useEffect(() => {
    if (!open) return;
    const release = holdHosts(session.root);
    return () => {
      stopJobs(session.root, file.path);
      release();
    };
  }, [open, session.root, file.path]);

  const render = useCallback(async () => {
    setOpen(true);
    setLoading(true);
    try {
      await hostsSettled(session.root);
      const r = await CodeReviewService.RenderPreview(session.root, session.mergeBase, file, true);
      setRendered({
        targets: (r?.targets ?? []) as PreviewTarget[],
        flags: (r?.flags ?? []) as PreviewFlag[],
        styleNote: r?.styleNote ?? "",
        noStyles: !!r?.noStyles,
        routes: r?.routes ?? [],
        setupFile: r?.setupFile ?? "",
      });
    } catch (err) {
      toast.error(errorMessage(err));
      setOpen(false);
    } finally {
      setLoading(false);
    }
  }, [session.root, session.mergeBase, file]);

  const openRef = useRef<() => void>(() => {});
  openRef.current = () => {
    if (info?.status === "ready") render();
  };
  useEffect(() => {
    const on = (e: Event) => {
      if ((e as CustomEvent<string>).detail === file.path) openRef.current();
    };
    window.addEventListener(openPreviewEvent, on);
    return () => window.removeEventListener(openPreviewEvent, on);
  }, [file.path]);

  if (!info?.offered || info.status === "none") return null;

  if (info.status === "skipped") {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <span className="text-muted-foreground shrink-0 text-xs">No preview</span>
        </TooltipTrigger>
        <TooltipContent>{info.skipped}</TooltipContent>
      </Tooltip>
    );
  }

  return (
    <span className="flex shrink-0 items-center gap-1">
      <Tooltip>
        <TooltipTrigger asChild>
          <Button variant="outline" size="sm" className="h-6 text-xs" onClick={render}>
            <Eye />
            Generate preview
          </Button>
        </TooltipTrigger>
        <TooltipContent>The component old and new, built by the project's own build tools</TooltipContent>
      </Tooltip>
      <PreviewDialog
        open={open}
        onOpenChange={setOpen}
        root={session.root}
        path={file.path}
        targets={rendered?.targets ?? []}
        flags={rendered?.flags ?? []}
        styleNote={rendered?.styleNote ?? ""}
        noStyles={!!rendered?.noStyles}
        routes={rendered?.routes ?? []}
        setupFile={rendered?.setupFile ?? ""}
        loading={loading}
        withContext={true}
        onContextChange={() => {}}
        onAddComment={onAddComment}
      />
    </span>
  );
}
