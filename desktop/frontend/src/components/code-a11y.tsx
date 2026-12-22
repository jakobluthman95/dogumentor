import { useEffect, useMemo, useState } from "react";
import { AlertTriangle, Check, Eye, Loader2, MessageSquarePlus, PersonStanding, X } from "lucide-react";
import { fileStatus, useJobs } from "@/lib/a11y-jobs";
import { cn } from "@/lib/utils";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { CodeReviewService, type FileVersions } from "@/lib/api";
import { levelOf, loadA11y, saveA11y, type RuleLevel } from "@/lib/a11y";

export type CodeFinding = {
  rule: string;
  line: number;
  endLine: number;
  element: string;
  message: string;
  impact: string;
  existing: boolean;
};

const checkable = /\.(vue|svelte|jsx|tsx|astro|html?)$/i;

// The code check runs once per version of a file: results are kept by the
// file's content (local storage, so they outlast the app) until the
// project's review is sent, for at most 30 days and 2000 files.
const CODE_STORE = "dogumentor:a11y-code";
const CODE_KEEP_MS = 30 * 24 * 60 * 60 * 1000;
const CODE_KEEP_MAX = 2000;
type Stored = { at: number; findings: CodeFinding[] };
const codeResults: Map<string, Stored> = (() => {
  try {
    const saved = JSON.parse(localStorage.getItem(CODE_STORE) || "[]") as [string, Stored][];
    return new Map(saved.filter(([, v]) => v && v.at && Date.now() - v.at < CODE_KEEP_MS));
  } catch {
    return new Map();
  }
})();

function saveCodeResults() {
  try {
    const keep = [...codeResults].sort((a, b) => b[1].at - a[1].at).slice(0, CODE_KEEP_MAX);
    localStorage.setItem(CODE_STORE, JSON.stringify(keep));
  } catch {}
}

function contentId(s: string) {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return `${(h >>> 0).toString(36)}-${s.length}`;
}

export function clearCodeChecks(root: string) {
  for (const k of [...codeResults.keys()]) if (k.startsWith(root + "\u0000")) codeResults.delete(k);
  saveCodeResults();
}

export function useCodeA11y(root: string, path: string, versions: FileVersions | null) {
  const [findings, setFindings] = useState<CodeFinding[] | null>(null);
  const [tick, setTick] = useState(0);
  useEffect(() => {
    setFindings(null);
    if (!versions || versions.error || !checkable.test(path)) return;
    const key = `${root}\u0000${path}\u0000${contentId(versions.old)}\u0000${contentId(versions.new)}`;
    const known = codeResults.get(key);
    if (known) {
      setFindings(known.findings);
      return;
    }
    let live = true;
    CodeReviewService.CheckA11y(path, versions.old, versions.new).then((f) => {
      const got = (f ?? []) as CodeFinding[];
      codeResults.set(key, { at: Date.now(), findings: got });
      saveCodeResults();
      if (live) setFindings(got);
    });
    return () => {
      live = false;
    };
  }, [root, path, versions]);
  const settings = useMemo(() => loadA11y(), [tick]); // eslint-disable-line react-hooks/exhaustive-deps
  const shown = (findings ?? []).filter((f) => levelOf(f, settings) !== "off");
  return {
    ready: findings !== null,
    fresh: shown.filter((f) => !f.existing),
    existing: settings.showExisting ? shown.filter((f) => f.existing) : [],
    settings,
    refresh: () => setTick((n) => n + 1),
  };
}

export const openPreviewEvent = "dgm:open-preview";

export function openPreview(path: string) {
  window.dispatchEvent(new CustomEvent(openPreviewEvent, { detail: path }));
}

type PreviewStatus = ReturnType<typeof fileStatus>;

function previewLine(p: PreviewStatus): string {
  if (!p) return "In the preview: not checked. Open a preview to check it.";
  if (p.checking) return p.queued ? "In the preview: waiting for another check to finish." : `In the preview: checking, ${p.done} of ${p.total} runs done.`;
  if (p.failed) return "In the preview: some runs couldn't finish, so part of the preview wasn't checked. Open it for the reason.";
  if (p.problems === 0) return "In the preview: no problems.";
  return `In the preview: ${p.problems} ${p.problems === 1 ? "problem" : "problems"}${p.fresh ? `, ${p.fresh} new` : ""}.`;
}

function codeLine(a11y: ReturnType<typeof useCodeA11y>): string {
  const n = a11y.fresh.length + a11y.existing.length;
  if (n === 0) return "In the code: no problems on the changed lines.";
  return `In the code: ${n} ${n === 1 ? "problem" : "problems"} on the changed lines${a11y.fresh.length && a11y.existing.length ? `, ${a11y.fresh.length} new` : ""}.`;
}

// A11yIndicator sums up both accessibility checks of a file: the one on
// its code and the one on its preview.
export function A11yIndicator({
  a11y,
  root,
  file,
  open,
  onToggle,
}: {
  a11y: ReturnType<typeof useCodeA11y>;
  root: string;
  file: string;
  open: boolean;
  onToggle: () => void;
}) {
  const preview = fileStatus(useJobs(), root, file);
  if (!a11y.ready && !preview) return null;
  const codeCount = a11y.fresh.length + a11y.existing.length;
  const problems = codeCount + (preview && !preview.checking ? preview.problems : 0);
  const fresh = a11y.fresh.length + (preview && !preview.checking ? preview.fresh : 0);
  const checking = !!preview?.checking;
  const failed = !!preview?.failed && !checking;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          variant={open ? "secondary" : "ghost"}
          size="sm"
          className="h-6 gap-1 px-1.5 text-xs"
          aria-expanded={open}
          aria-label={`Accessibility. ${codeLine(a11y)} ${previewLine(preview)}`}
          onClick={onToggle}
        >
          <PersonStanding className="size-3.5" />
          {checking ? (
            <>
              <Loader2 className="size-3.5 animate-spin" />
              {preview && preview.total > 0 && <span className="tabular-nums">{`${preview.done}/${preview.total}`}</span>}
            </>
          ) : failed ? (
            <X className="text-destructive size-3.5" />
          ) : problems === 0 ? (
            <Check className="text-success size-3.5" />
          ) : (
            <>
              <AlertTriangle className={cn("size-3.5", fresh ? "text-destructive" : "text-warning")} />
              <span className="tabular-nums">{problems}</span>
            </>
          )}
        </Button>
      </TooltipTrigger>
      <TooltipContent className="grid gap-0.5">
        <span className="font-medium">Accessibility</span>
        <span>{codeLine(a11y)}</span>
        <span>{previewLine(preview)}</span>
        <span className="opacity-70">Click for details.</span>
      </TooltipContent>
    </Tooltip>
  );
}

export function CodeA11yList({
  a11y,
  root,
  file,
  previewOffered,
  lines,
  onAddComment,
}: {
  a11y: ReturnType<typeof useCodeA11y>;
  root: string;
  file: string;
  previewOffered: boolean;
  lines: string[];
  onAddComment?: (start: number, end: number, code: string, body: string) => void;
}) {
  const row = (f: CodeFinding, i: number) => {
    const level = levelOf(f, a11y.settings);
    return (
      <li key={i} className="flex items-start gap-2 py-1">
        <Badge variant={level === "warning" ? "destructive" : "secondary"} className="mt-0.5 h-4 shrink-0 px-1.5 text-[10px]">
          {level}
        </Badge>
        <span className="text-muted-foreground w-14 shrink-0 font-mono tabular-nums">L{f.line}</span>
        <span className="min-w-0 flex-1">{f.message}</span>
        <select
          aria-label={`Level for ${f.rule}`}
          value={level}
          onChange={(e) => {
            const s = loadA11y();
            saveA11y({ ...s, rules: { ...s.rules, [f.rule]: e.target.value as RuleLevel } });
            a11y.refresh();
          }}
          className="bg-background h-5 shrink-0 rounded border px-1 text-[10px]"
        >
          <option value="off">off</option>
          <option value="note">note</option>
          <option value="warning">warning</option>
        </select>
        {onAddComment && (
          <button
            type="button"
            className="text-muted-foreground hover:text-foreground flex shrink-0 items-center gap-1"
            onClick={() =>
              onAddComment(f.line, f.endLine, lines.slice(f.line - 1, f.endLine).join("\n"), `Accessibility: ${f.message}`)
            }
          >
            <MessageSquarePlus className="size-3" /> Comment
          </button>
        )}
      </li>
    );
  };
  const preview = fileStatus(useJobs(), root, file);
  return (
    <div className="bg-muted/30 grid gap-2 border-b px-4 py-2 text-xs">
      <div>
        <p className="font-medium">In the code</p>
        <p className="text-muted-foreground">
          {a11y.fresh.length + a11y.existing.length === 0
            ? "No problems on the changed lines. "
            : ""}
          Checks names, labels, roles, ARIA and keyboard use in the source. Contrast and size need the preview.
        </p>
      </div>
      {a11y.fresh.length > 0 && <ul className="divide-y">{a11y.fresh.map(row)}</ul>}
      {a11y.existing.length > 0 && (
        <details className="mt-1">
          <summary className="text-muted-foreground cursor-pointer">Already there before this change ({a11y.existing.length})</summary>
          <ul className="divide-y">{a11y.existing.map(row)}</ul>
        </details>
      )}
      {previewOffered && (
        <div className="flex items-center gap-2 border-t pt-2">
          <div className="min-w-0 flex-1">
            <p className="font-medium">In the preview</p>
            <p className="text-muted-foreground">{previewLine(preview).replace("In the preview: ", "")}</p>
          </div>
          <Button variant="outline" size="sm" className="h-6 text-xs" onClick={() => openPreview(file)}>
            <Eye />
            {preview && !preview.checking ? "See results" : "Open preview"}
          </Button>
        </div>
      )}
    </div>
  );
}
