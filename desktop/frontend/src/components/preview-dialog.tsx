import { useEffect, useMemo, useRef, useState } from "react";
import { AlertTriangle, Check, Circle, Eye, Info, Loader2, MessageSquarePlus, Package, RotateCcw, X } from "lucide-react";
import { A11yViewer } from "@/components/a11y-viewer";
import { Browser } from "@wailsio/runtime";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { isCurrent, jobKey, startJob, useJob } from "@/lib/a11y-jobs";
import {
  allWidths,
  levelOf,
  loadA11y,
  ownRules,
  saveA11y,
  type A11ySettings,
  type Checked,
  type Finding,
  type RuleLevel,
  frameSource,
  type Run,
  setPreviewCases,
} from "@/lib/a11y";
import { Checkbox } from "@/components/ui/checkbox";
import { cn } from "@/lib/utils";
import { toast } from "sonner";
import { SetupLine } from "@/components/preview-setup";
import { PropsPanel, shapeOfProp, type PreviewCase, type PreviewStep, type PropSchema } from "@/components/preview-props";
import { PreviewInputs } from "@/components/preview-inputs";
import { dynamicRoutes, missingFields } from "@/lib/preview-inputs";
import { CodeReviewService, errorMessage } from "@/lib/api";
import { isURL } from "@/lib/a11y";

const hashOf = (s: string) => {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  return (h >>> 0).toString(36);
};

export type PreviewTarget = {
  export?: string;
  name: string;
  reason: string;
  old: string;
  new: string;
  cases: string[] | null;
  hasContext: boolean;
  context: string;
  libs?: { id: string; package: string; file: string; tag: string; checked: boolean }[] | null;
};

function ScaledFrame({
  px,
  frameKey,
  frameRef,
  title,
  srcDoc,
  onLoad,
  theme,
}: {
  px: number;
  frameKey: string;
  frameRef: (el: HTMLIFrameElement | null) => void;
  title: string;
  srcDoc: string;
  onLoad: () => void;
  theme: PreviewTheme;
}) {
  const box = useRef<HTMLDivElement>(null);
  const frame = useRef<HTMLIFrameElement | null>(null);
  const [size, setSize] = useState({ w: 0, h: 0 });
  const [content, setContent] = useState<{ left: number; width: number } | null>(null);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setSize({ w: el.clientWidth, h: el.clientHeight }));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  useEffect(() => {
    const on = (e: MessageEvent) => {
      if (e.source !== frame.current?.contentWindow || e.data?.type !== "pv-size") return;
      setContent({ left: e.data.left, width: e.data.width });
    };
    window.addEventListener("message", on);
    return () => window.removeEventListener("message", on);
  }, []);
  useEffect(() => setContent(null), [frameKey, px]);

  const width = px || size.w;
  const wide = size.w > 0 && width > size.w;
  const margin = 16;
  let scale = 1;
  let shift = 0;
  if (wide && content) {
    const shown = Math.min(width, content.width + 2 * margin);
    scale = Math.min(1, size.w / shown);
    const start = Math.max(0, Math.min(width - shown, content.left - margin));
    shift = (size.w - shown * scale) / 2 - start * scale;
  } else if (!wide) {
    shift = (size.w - width) / 2;
  }
  return (
    <div ref={box} className={cn("relative h-full w-full", wide && "overflow-hidden")}>
      {size.w > 0 && (
        <>
          <iframe
            key={frameKey}
            ref={(el) => {
              frame.current = el;
              frameRef(el);
            }}
            title={title}
            {...frameSource(srcDoc)}
            onLoad={onLoad}
            className={cn("absolute top-0 block bg-white", !wide && "rounded-md border")}
            style={{
              colorScheme: theme === "default" ? "light dark" : theme,
              width: `${width}px`,
              height: `${size.h / scale}px`,
              left: `${shift}px`,
              transform: scale < 1 ? `scale(${scale})` : undefined,
              transformOrigin: "top left",
            }}
          />
          {wide && (
            <span className="bg-background/90 text-muted-foreground absolute right-1 bottom-1 rounded border px-1.5 py-0.5 text-[10px] tabular-nums">
              {width} px page{scale < 1 ? `, component at ${Math.round(scale * 100)}%` : ", cropped to the component"}
            </span>
          )}
        </>
      )}
    </div>
  );
}

export type PreviewFlag = { target: string; version: string; line?: number; kind: string; message: string };

const widthOptions = [
  { id: "360", label: "360", px: 360 },
  { id: "768", label: "768", px: 768 },
  { id: "1280", label: "1280", px: 1280 },
  { id: "fit", label: "Fit", px: 0 },
];

type PreviewTheme = "default" | "light" | "dark";

export function PreviewDialog({
  open,
  onOpenChange,
  root,
  path,
  targets,
  flags,
  styleNote,
  noStyles,
  routes,
  setupFile,
  withContext,
  onContextChange,
  onAskFix,
  onAddComment,
  loading,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  root: string;
  path: string;
  targets: PreviewTarget[];
  flags: PreviewFlag[];
  styleNote: string;
  noStyles?: boolean;
  routes?: string[];
  setupFile?: string;
  withContext: boolean;
  onContextChange: (v: boolean) => void;
  onAskFix?: () => void;
  onAddComment?: (line: number, body: string) => void;
  loading: boolean;
}) {
  const [tab, setTab] = useState(0);
  const widthKey = `dgm-pv-width:${root}:${path}`;
  const [width, setWidthState] = useState(() => localStorage.getItem(widthKey) ?? "fit");
  const setWidth = (w: string) => {
    setWidthState(w);
    localStorage.setItem(widthKey, w);
  };
  useEffect(() => setWidthState(localStorage.getItem(widthKey) ?? "fit"), [widthKey]);
  const [theme, setTheme] = useState<PreviewTheme>("default");
  useEffect(() => setTheme("default"), [open, root, path]);
  const [caseName, setCaseName] = useState("");
  const [reload, setReload] = useState(0);
  const [viewer, setViewer] = useState(false);
  const [everyWidth, setEveryWidth] = useState(() => loadA11y().everyWidth);
  const t = targets[Math.min(tab, targets.length - 1)];
  const built = !!t && (isURL(t.new) || isURL(t.old));
  const [caseList, setCaseList] = useState<PreviewCase[]>([{ name: "default" }]);
  const [schemas, setSchemas] = useState<{ old: PropSchema | null; new: PropSchema | null }>({ old: null, new: null });
  const [events, setEvents] = useState<string[]>([]);
  const [problem, setProblem] = useState("");
  const [content, setContent] = useState<{ side: "old" | "new"; caseName: string; missingContent: boolean }>();
  const [inputDialog, setInputDialog] = useState("");
  const [casesLoaded, setCasesLoaded] = useState("");
  const prompted = useRef(new Set<string>());
  const [wrappedIn, setWrappedIn] = useState<{ name: string; from: string; partial: boolean }[]>([]);
  const cases = built ? caseList.map((c) => c.name) : (t?.cases ?? ["default"]);
  const frames = useRef<(HTMLIFrameElement | null)[]>([]);
  const saveTimer = useRef(0);
  const [recording, setRecording] = useState(false);
  const recordingRef = useRef(false);
  const stepRef = useRef<(step: PreviewStep) => void>(() => {});
  const casesKey = t?.export && t.export !== "default" ? `${path}#${t.export}` : path;

  useEffect(() => setTab(0), [targets]);
  useEffect(() => setCaseName(cases[0] ?? "default"), [t?.name, built]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (!open || !built) return;
    let active = true;
    setSchemas({ old: null, new: null });
    setContent(undefined);
    setInputDialog("");
    prompted.current.clear();
    setCasesLoaded("");
    setEvents([]);
    setProblem("");
    CodeReviewService.PreviewCases(root, casesKey).then((c) => {
      if (!active) return;
      const list = (c ?? []) as PreviewCase[];
      setCaseList(list.length ? list : [{ name: "default" }]);
      setCaseName(list[0]?.name ?? "default");
      setCasesLoaded(casesKey);
    }).catch((error) => {
      if (!active) return;
      toast.error(errorMessage(error));
      setCasesLoaded(casesKey);
    });
    return () => { active = false; };
  }, [open, built, root, casesKey]);
  useEffect(() => {
    const on = (e: MessageEvent) => {
      const i = frames.current.findIndex((f) => f?.contentWindow === e.source);
      if (i < 0) return;
      const side: "old" | "new" = i === 0 ? "old" : "new";
      if (e.data?.type === "pv-mounted") setSchemas((s) => ({ ...s, [side]: e.data.schema ?? null }));
      if (e.data?.type === "pv-content") {
        const next = { side, caseName: String(e.data.caseName), missingContent: e.data.missingContent === true };
        setContent((current) => current?.side === "new" && side === "old" ? current : next);
      }
      if (e.data?.type === "pv-mounted" && side === "new") setWrappedIn(e.data.context ?? []);
      if (e.data?.type === "pv-error" && side === "new") setProblem(String(e.data.message ?? ""));
      if (e.data?.type === "pv-step" && side === "new" && recordingRef.current) stepRef.current(e.data.step as PreviewStep);
      if (e.data?.type === "pv-step-error" && side === "new") toast.error(String(e.data.message ?? ""));
      if (e.data?.type === "pv-event" && side === "new") {
        const args = JSON.stringify(e.data.args ?? []).slice(1, -1);
        setEvents((ev) => [...ev.slice(-30), `${e.data.name}(${args})`]);
      }
    };
    window.addEventListener("message", on);
    return () => window.removeEventListener("message", on);
  }, []);

  const caseHash = hashOf(JSON.stringify(caseList));
  useEffect(() => setPreviewCases(built ? caseList : []), [built, caseList]);
  const pageOf = (side: "old" | "new") => {
    const p = t?.[side] ?? "";
    return isURL(p) ? `${p}&pv-cv=${caseHash}${theme === "default" ? "" : `&pv-theme=${theme}`}` : p;
  };
  const frameSrc = (side: "old" | "new") => {
    const p = t?.[side] ?? "";
    return isURL(p) ? `${p}&pv-case=${encodeURIComponent(caseName)}` : p;
  };

  const post = (msg: object) => frames.current.forEach((f) => f?.contentWindow?.postMessage(msg, "*"));
  const onLoad = () => {
    post({ type: "pv-theme", theme });
    if (recordingRef.current) frames.current[1]?.contentWindow?.postMessage({ type: "pv-record", on: true }, "*");
    if (built) post({ type: "pv-cases", cases: caseList, current: caseName });
    else post({ type: "pv-case", name: caseName });
  };
  useEffect(() => post({ type: "pv-theme", theme }), [theme]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (!built) post({ type: "pv-case", name: caseName });
  }, [caseName]); // eslint-disable-line react-hooks/exhaustive-deps

  function changeCases(next: PreviewCase[], remount = false) {
    setCaseList(next);
    post({ type: "pv-cases", cases: next, current: caseName, remount });
    clearTimeout(saveTimer.current);
    saveTimer.current = window.setTimeout(() => {
      CodeReviewService.SavePreviewCases(root, casesKey, next).catch((err) => toast.error(errorMessage(err)));
    }, 400);
  }

  stepRef.current = (step) =>
    changeCases(caseList.map((c) => (c.name === caseName ? { ...c, steps: [...(c.steps ?? []), step] } : c)));
  const stepsKey = (list: PreviewCase[]) => JSON.stringify(list.map((c) => [c.name, c.steps ?? []]));
  function record(on: boolean) {
    setRecording(on);
    recordingRef.current = on;
    frames.current[1]?.contentWindow?.postMessage({ type: "pv-record", on }, "*");
    if (!on) changeCases(caseList, true);
  }
  useEffect(() => {
    setRecording(false);
    recordingRef.current = false;
  }, [caseName]);

  const currentCase = caseList.find((c) => c.name === caseName);
  const inputProps = useMemo(() => (t?.new ? schemas.new : schemas.old)?.props.filter((prop) => {
    const shape = shapeOfProp(prop);
    return shape.kind !== "function" && (prop.required || shape.kind !== "unknown");
  }) ?? [],
    [t?.new, schemas]);
  const required = inputProps.filter((prop) => prop.required && prop.default === undefined);
  const routePatterns = dynamicRoutes(routes ?? []);
  const promptKey = `${casesKey}#${caseName}`;
  const blank = built && casesLoaded === casesKey && content?.caseName === caseName && content.missingContent;
  const needsValues = required.some((prop) => currentCase?.props?.[prop.name] === undefined
    || missingFields(shapeOfProp(prop), currentCase.props[prop.name], prop.name).length > 0);
  const hasFlags = inputProps.some((prop) => ["boolean", "enum"].includes(shapeOfProp(prop).kind));
  const shouldPrompt = !!(open && !loading && blank && currentCase && (needsValues || hasFlags || !currentCase.route && routePatterns.length === 1));
  useEffect(() => {
    if (!shouldPrompt || prompted.current.has(promptKey)) return;
    const timer = window.setTimeout(() => {
      prompted.current.add(promptKey);
      setInputDialog(promptKey);
    }, 350);
    return () => clearTimeout(timer);
  }, [shouldPrompt, promptKey]);

  const px = widthOptions.find((w) => w.id === width)?.px ?? 0;
  const targetFlags = flags.filter((f) => f.target === t?.name);
  const job = useJob(t ? jobKey(root, path, t.name) : "");
  const [fitWidth, setFitWidth] = useState(0);
  useEffect(() => {
    if (px) return;
    let timer = 0;
    const measure = () => {
      clearTimeout(timer);
      timer = window.setTimeout(() => {
        const w = Math.round(frames.current[1]?.clientWidth || frames.current[0]?.clientWidth || 0);
        if (w) setFitWidth(w);
      }, 800);
    };
    measure();
    const ro = new ResizeObserver(measure);
    frames.current.forEach((f) => f && ro.observe(f));
    window.addEventListener("resize", measure);
    return () => {
      clearTimeout(timer);
      ro.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, [px, t?.name, caseName, open]); // eslint-disable-line react-hooks/exhaustive-deps
  const viewWidth = px || fitWidth;
  const checkedWidth = job && job.widths.length === 1 ? job.widths[0] : 0;
  const widthMoved = !!checkedWidth && viewWidth > 0 && checkedWidth !== viewWidth && job?.state !== "running" && job?.state !== "queued";
  const stale = !!job && !!t && (!isCurrent(job, pageOf("old"), pageOf("new")) || widthMoved);
  const result: CheckState | undefined =
    job && !stale
      ? { runs: job.runs, widths: job.widths, cases: job.cases, result: job.result, error: job.error, queued: job.state === "queued" }
      : undefined;

  const shownWidth = () => px || fitWidth || Math.round(frames.current[1]?.clientWidth || frames.current[0]?.clientWidth || 1280);

  function runCheck(all = everyWidth) {
    if (!t?.new) return;
    startJob(root, { file: path, target: t.name, oldPage: pageOf("old"), newPage: pageOf("new"), cases, widths: all ? allWidths : [shownWidth()] });
  }

  useEffect(() => {
    if (!open || !t || (job && !stale) || !t.new || loading || recording || !loadA11y().autoCheck) return;
    const timer = setTimeout(() => runCheck(), 300);
    return () => clearTimeout(timer);
  }, [open, t, tab, loading, stale, recording]); // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        onOpenAutoFocus={(e) => {
          e.preventDefault();
          (e.currentTarget as HTMLElement).focus();
        }}
        className="flex h-[88vh] w-[94vw] !max-w-[1600px] flex-col gap-0 overflow-hidden p-0 shadow-2xl outline-none"
      >
        <DialogTitle className="sr-only">Preview of {path}</DialogTitle>
        <DialogDescription className="sr-only">The old and new version of the changed component, side by side.</DialogDescription>
        <header className="flex min-h-12 flex-wrap items-center gap-2 border-b px-3 py-2 text-sm">
          <span className="font-medium">Preview</span>
          <span className="text-muted-foreground min-w-0 truncate font-mono text-xs">{path}</span>
          {targets.length > 1 && (
            <div className="flex gap-1" role="tablist" aria-label="Changed pieces">
              {targets.map((x, i) => (
                <Button key={x.name} role="tab" aria-selected={i === tab} size="sm" variant={i === tab ? "secondary" : "ghost"} className="h-7" onClick={() => setTab(i)}>
                  {x.name}
                </Button>
              ))}
            </div>
          )}
          <div className="ml-auto flex flex-wrap items-center gap-1">
            <div className="flex rounded-md border p-0.5" role="group" aria-label="Width">
              {widthOptions.map((w) => (
                <button
                  key={w.id}
                  type="button"
                  aria-pressed={width === w.id}
                  onClick={() => setWidth(w.id)}
                  className={cn("rounded px-2 py-0.5 text-xs tabular-nums", width === w.id ? "bg-accent font-medium" : "text-muted-foreground hover:text-foreground")}
                >
                  {w.label}
                </button>
              ))}
            </div>
            {cases.length > 1 && (
              <select
                aria-label="Case"
                value={caseName}
                onChange={(e) => setCaseName(e.target.value)}
                className="bg-background h-7 rounded-md border px-2 text-xs"
              >
                {cases.map((c) => (
                  <option key={c}>{c}</option>
                ))}
              </select>
            )}
            {t?.hasContext && (
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    size="sm"
                    variant="outline"
                    aria-pressed={withContext}
                    className="h-7 text-xs"
                    onClick={() => onContextChange(!withContext)}
                  >
                    Page context: {withContext ? "on" : "off"}
                  </Button>
                </TooltipTrigger>
                <TooltipContent className="grid max-w-sm gap-1">
                  <span>The wrapper the component sits in on the page, such as a width limit or padding:</span>
                  <code className="break-all">{t.context.replace("{target}", "…")}</code>
                </TooltipContent>
              </Tooltip>
            )}
            <select
              aria-label="Preview theme"
              value={theme}
              onChange={(e) => setTheme(e.target.value as PreviewTheme)}
              className="bg-background h-7 rounded-md border px-2 text-xs"
            >
              <option value="default">App default</option>
              <option value="light">Light</option>
              <option value="dark">Dark</option>
            </select>
            <Button size="icon-sm" variant="ghost" aria-label="Reset state" onClick={() => setReload((n) => n + 1)}>
              <RotateCcw />
            </Button>
            <Button size="sm" variant="outline" className="ml-1 h-7 text-xs" onClick={() => onOpenChange(false)} title="Back to code review (Esc)">
              <X />
              Close preview
            </Button>
          </div>
        </header>
        {t?.reason && <p className="text-muted-foreground border-b px-3 py-1.5 text-xs">{t.reason}</p>}
        {noStyles && !loading && (
          <p role="alert" className="bg-warning/10 text-foreground flex gap-1.5 border-b px-3 py-1.5 text-xs">
            <AlertTriangle className="text-warning mt-0.5 size-3.5 shrink-0" />
            <span>
              <strong>No project styles.</strong> The preview shows browser defaults, not how it looks in the app: {styleNote}
            </span>
          </p>
        )}
        <div className="grid min-h-0 flex-1 grid-cols-1 lg:grid-cols-[minmax(0,1fr)_24rem]">
          <div className="grid min-h-0 grid-cols-2 gap-px bg-border">
            {(["old", "new"] as const).map((side, i) => (
              <div key={side} className="bg-muted/30 flex min-h-0 min-w-0 flex-col">
                <div className="bg-background text-muted-foreground border-b px-3 py-1 text-xs font-medium">{side === "old" ? "Old" : "New"}</div>
                <div className="min-h-0 flex-1 overflow-hidden p-3">
                  {loading ? (
                    <div className="text-muted-foreground grid h-full place-content-center justify-items-center gap-2 text-center text-xs">
                      <Loader2 className="animate-spin" />
                      <span>Building with the project's own tools…</span>
                      <span>The first preview of an app starts its build tools, which takes a few seconds.</span>
                    </div>
                  ) : t?.[side] ? (
                    <ScaledFrame
                      px={px}
                      frameKey={`${t.name}-${side}-${reload}-${withContext}${built ? "-" + caseName : ""}`}
                      frameRef={(el) => {
                        frames.current[i] = el;
                      }}
                      title={`${side === "old" ? "Old" : "New"} version of ${t.name}`}
                      srcDoc={frameSrc(side)}
                      theme={theme}
                      onLoad={onLoad}
                    />
                  ) : (
                    <p className="text-muted-foreground p-6 text-center text-sm">{side === "old" ? "Didn't exist before." : "Removed in this change."}</p>
                  )}
                </div>
              </div>
            ))}
          </div>
          <aside className="grid min-h-0 min-w-0 grid-cols-1 content-start gap-4 overflow-x-hidden overflow-y-auto border-l p-3 text-sm">
            {targetFlags.length > 0 && (
            <section className="grid min-w-0 grid-cols-1 gap-1.5">
              <h3 className="font-medium">Matches the source</h3>
              {(
                <>
                  <ul className="grid gap-1 text-xs">
                    {targetFlags.map((f, i) => (
                      <li key={i} className="flex gap-1.5">
                        <AlertTriangle className="text-warning mt-0.5 size-3.5 shrink-0" />
                        <span>
                          <b className="font-medium">{f.version === "old" ? "Old" : f.version === "context" ? "Page context" : "New"}{f.line ? `, line ${f.line}` : ""}:</b> {f.message}
                        </span>
                      </li>
                    ))}
                  </ul>
                  {onAskFix && (
                    <Button size="sm" variant="outline" className="justify-self-start" onClick={onAskFix}>
                      Ask agent to fix
                    </Button>
                  )}
                </>
              )}
            </section>
            )}
            {(t?.libs?.length ?? 0) > 0 && (
              <section className="grid min-w-0 grid-cols-1 gap-1.5">
                <h3 className="font-medium">From packages</h3>
                <p className="text-muted-foreground text-xs">
                  Parts a package draws in its own code. Each is checked against the installed package's code the agent pointed to.
                </p>
                <ul className="grid gap-1 text-xs">
                  {t!.libs!.map((l) => (
                    <li key={l.id} className="flex gap-1.5" title={l.file || undefined}>
                      {l.checked ? (
                        <Check className="text-success mt-0.5 size-3.5 shrink-0" />
                      ) : (
                        <AlertTriangle className="text-warning mt-0.5 size-3.5 shrink-0" />
                      )}
                      <span className="min-w-0">
                        <code>&lt;{l.tag}&gt;</code> {l.id}:{" "}
                        {l.checked ? (
                          <>checked against <b className="font-medium">{l.package}</b></>
                        ) : (
                          <>
                            <b className="font-medium">not checked</b> against {l.package}
                            {l.file ? ", see above" : ", no code cited"}
                          </>
                        )}
                        <Package className="text-muted-foreground ml-1 inline size-3 align-[-2px]" />
                      </span>
                    </li>
                  ))}
                </ul>
              </section>
            )}
            {built && (
              <PropsPanel
                schema={schemas.new}
                oldSchema={t?.old ? schemas.old : null}
                cases={caseList}
                current={caseName}
                onCurrent={setCaseName}
                onChange={(next) => changeCases(next, !recording && stepsKey(next) !== stepsKey(caseList))}
                events={events}
                routes={routes ?? []}
                recording={recording}
                onRecording={record}
              />
            )}
            {blank && <Button variant="outline" size="sm" onClick={() => {
              prompted.current.add(promptKey);
              setInputDialog(promptKey);
            }}>Configure preview inputs</Button>}
            <A11yPanel
              state={result}
              everyWidth={everyWidth}
              onEveryWidth={(v) => {
                setEveryWidth(v);
                runCheck(v);
              }}
              onRun={() => runCheck()}
              shownWidth={px ? `${px} px` : "the width shown"}
              viewing={px}
              note={widthMoved && isCurrent(job, pageOf("old"), pageOf("new")) ? `Checked at ${checkedWidth} px, but the preview is now ${viewWidth} px wide, so that result is out of date.` : ""}
              onAddComment={onAddComment}
              onWatch={() => setViewer(true)}
              onShow={(f) => {
                const w = widthOptions.find((o) => o.px === f.width);
                setWidth(w ? w.id : "fit");
                setCaseName(f.caseName);
                setTimeout(() => {
                  frames.current[1]?.contentWindow?.postMessage({ type: "pv-case", name: f.caseName }, "*");
                  frames.current[1]?.contentWindow?.postMessage({ type: "pv-outline", part: null, targets: [f.target] }, "*");
                }, 150);
              }}
            />
            {built && wrappedIn.length > 0 && (
              <p className="text-muted-foreground flex gap-1.5 text-xs">
                <Info className="mt-0.5 size-3.5 shrink-0" />
                <span>
                  Inside {wrappedIn.map((c, i) => (
                    <span key={i}>
                      {i > 0 && ", "}
                      <code>{c.name}</code>
                    </span>
                  ))}
                  , as where it's used in {[...new Set(wrappedIn.map((c) => c.from))].join(", ")}.
                  {wrappedIn.some((c) => c.partial) && " Props that come from that component's state are left out."}
                </span>
              </p>
            )}
            {built && <SetupLine root={root} path={path} file={setupFile ?? ""} problem={problem} />}
            <p className="text-muted-foreground flex gap-1.5 text-xs">
              <Info className="mt-0.5 size-3.5 shrink-0" />
              {styleNote}
            </p>
          </aside>
        </div>
      </DialogContent>
      {open && inputDialog === promptKey && currentCase && (
        <PreviewInputs key={promptKey} previewCase={currentCase} props={inputProps} routes={routePatterns}
          page={pageOf(t?.new ? "new" : "old")} width={shownWidth()}
          height={(t?.new ? frames.current[1] : frames.current[0])?.clientHeight || 900}
          onClose={() => setInputDialog("")}
          onApply={(next) => {
            setInputDialog("");
            setContent(undefined);
            setProblem("");
            changeCases(caseList.map((c) => c.name === next.name ? next : c), true);
          }}
        />
      )}
      <A11yViewer open={viewer} onOpenChange={setViewer} job={job} pages={{ old: pageOf("old"), new: pageOf("new") }} title={`${path} · ${t?.name ?? ""}`} />
    </Dialog>
  );
}

type CheckState = {
  queued?: boolean;
  runs: Run[];
  widths: number[];
  cases: string[];
  result?: Checked;
  error?: string;
};

function A11yPanel({
  state,
  everyWidth,
  onEveryWidth,
  onRun,
  shownWidth,
  viewing,
  onAddComment,
  onWatch,
  onShow,
  note,
}: {
  state: CheckState | undefined;
  everyWidth: boolean;
  onEveryWidth: (v: boolean) => void;
  onRun: () => void;
  shownWidth: string;
  viewing: number;
  note?: string;
  onAddComment?: (line: number, body: string) => void;
  onWatch: () => void;
  onShow: (f: Finding) => void;
}) {
  const [tick, setTick] = useState(0);
  const settings = useMemo(() => loadA11y(), [state?.result, tick]); // eslint-disable-line react-hooks/exhaustive-deps
  const runs = state?.runs ?? [];
  const done = runs.filter((r) => r.state === "done" || r.state === "error").length;
  const running = !!state && !state.result && !state.error;
  const current = runs.find((r) => r.state === "running");
  const result = state?.result;
  const shown = result ? result.findings.filter((f) => levelOf(f, settings) !== "off") : [];

  return (
    <section className="grid min-w-0 grid-cols-1 gap-2">
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
        <h3 className="font-medium">Accessibility</h3>
        <span className="text-muted-foreground text-xs whitespace-nowrap">
          WCAG {settings.version} {settings.level}
        </span>
        <Button
          size="sm"
          variant="ghost"
          className="ml-auto h-6 text-xs"
          onClick={onWatch}
          disabled={!state}
          title={running ? "Watch the check, part by part" : "Replay the check, part by part"}
        >
          <Eye />
          {running ? "Watch" : "Replay"}
        </Button>
        <Button size="sm" variant="ghost" className="h-6 text-xs" onClick={onRun} disabled={running}>
          {running ? <Loader2 className="animate-spin" /> : <RotateCcw />}
          {state ? "Check again" : "Check"}
        </Button>
      </div>
      <label className="text-muted-foreground flex items-center gap-1.5 text-xs">
        <Checkbox checked={everyWidth} disabled={running} onCheckedChange={(v) => onEveryWidth(v === true)} />
        Every width (360, 768 and 1280 px), not only {shownWidth}
      </label>
      {note && !state && <p className="text-muted-foreground text-xs">{note}</p>}

      {state && (
        <div className="grid min-w-0 grid-cols-1 gap-1.5 rounded-md border p-2 text-xs" aria-live="polite">
          <div className="flex items-center gap-2">
            <span className="font-medium">
              {running
                ? current
                  ? describeRun(current)
                  : state.queued
                    ? "Waiting for another check to finish…"
                    : "Starting…"
                : state.result?.incomplete
                  ? `Checked, but ${state.result.incomplete} of ${runs.length} ${runs.length === 1 ? "run" : "runs"} couldn't finish`
                  : state.error
                    ? "The check couldn't run"
                  : "Checked"}
            </span>
            <span className="text-muted-foreground ml-auto tabular-nums">
              {done} of {runs.length}
            </span>
          </div>
          <div
            role="progressbar"
            aria-label="Accessibility check"
            aria-valuemin={0}
            aria-valuemax={runs.length || 1}
            aria-valuenow={done}
            className="bg-primary/20 h-1 overflow-hidden rounded-full"
          >
            <div className="bg-primary h-full transition-[width] duration-200" style={{ width: `${runs.length ? (done / runs.length) * 100 : 0}%` }} />
          </div>
          <details open={runs.some((r) => r.state === "error") || undefined}>
            <summary className="text-muted-foreground cursor-pointer">
              {runs.length} {runs.length === 1 ? "run" : "runs"}: {state.cases.length === 1 ? "1 state" : `${state.cases.length} states`} at{" "}
              {state.widths.map((w) => `${w}`).join(", ")} px
              {runs.some((r) => r.version === "old") ? ", then the old version for comparison" : ""}
            </summary>
            <ol className="mt-1.5 grid gap-0.5">
              {runs.map((r, i) => (
                <li key={i} className="grid grid-cols-[1rem_minmax(0,1fr)_auto] items-center gap-1.5">
                  {r.state === "running" ? (
                    <Loader2 className="text-primary size-3 animate-spin" />
                  ) : r.state === "done" ? (
                    <Check className="text-success size-3" />
                  ) : r.state === "error" ? (
                    <X className="text-destructive size-3" />
                  ) : (
                    <Circle className="text-muted-foreground/50 size-2.5 justify-self-center" />
                  )}
                  <span className={cn("truncate", r.state === "waiting" && "text-muted-foreground")}>{describeRun(r)}</span>
                  <span className={cn("tabular-nums", r.state === "error" ? "text-destructive" : "text-muted-foreground")}>
                    {r.state === "done" ? `${r.problems} found · ${r.ms} ms` : r.state === "error" ? "couldn't run" : ""}
                  </span>
                  {r.state === "error" && (
                    <span className="text-destructive col-start-2 col-end-4 pb-1">
                      {r.error ?? "unknown error"}
                      {r.ms ? ` · after ${(r.ms / 1000).toFixed(1)} s` : ""}. This part of the preview wasn't checked; press Check
                      again to retry.
                    </span>
                  )}
                </li>
              ))}
            </ol>
          </details>
        </div>
      )}

      {result && viewing > 0 && !state.widths.includes(viewing) && (
        <p className="text-muted-foreground text-xs">
          You're looking at {viewing} px, which this check didn't cover. Press Check again to check it.
        </p>
      )}
      {state?.error && <p className="text-destructive text-xs">{state.error}</p>}
      {result && (
        <>
          <FailedRules result={result} settings={settings} />
          {shown.length === 0 ? (
            <p className="text-muted-foreground text-xs">
              {result.incomplete ? "No problems found in the runs that finished." : "No new problems found."}
            </p>
          ) : (
            <ul className="grid gap-2">
              {shown.map((f, i) => (
                <FindingRow key={i} f={f} level={levelOf(f, settings)} onAddComment={onAddComment} onLevel={() => setTick((n) => n + 1)} onShow={onShow} />
              ))}
            </ul>
          )}
          {settings.showExisting && result.existing.length > 0 && (
            <details className="text-xs">
              <summary className="text-muted-foreground cursor-pointer">Already in this file ({result.existing.length})</summary>
              <ul className="mt-2 grid gap-2">
                {result.existing.map((f, i) => (
                  <FindingRow key={i} f={f} level={levelOf(f, settings)} onLevel={() => setTick((n) => n + 1)} onShow={onShow} />
                ))}
              </ul>
            </details>
          )}
          <p className="text-muted-foreground text-xs">
            Not checked here: focus order and what a screen reader announces. Check those by hand with the keyboard and
            VoiceOver. Results from made-up preview data can depend on that data.
          </p>
        </>
      )}
    </section>
  );
}

function FailedRules({ result, settings }: { result: Checked; settings: A11ySettings }) {
  const byRule = new Map<string, { f: Finding; fresh: number; before: number }>();
  for (const [list, fresh] of [
    [result.findings, true],
    [result.existing, false],
  ] as const) {
    for (const f of list) {
      if (levelOf(f, settings) === "off") continue;
      const e = byRule.get(f.rule) ?? { f, fresh: 0, before: 0 };
      if (fresh) e.fresh++;
      else e.before++;
      byRule.set(f.rule, e);
    }
  }
  if (byRule.size === 0) return null;
  return (
    <div className="grid gap-1 text-xs">
      <span className="font-medium">Rules that failed ({byRule.size})</span>
      <ul className="grid gap-1">
        {[...byRule.values()].map(({ f, fresh, before }) => {
          const level = levelOf(f, settings);
          return (
            <li key={f.rule} className="flex items-start gap-1.5">
              <Badge variant={level === "warning" ? "destructive" : "secondary"} className="mt-0.5 h-4 shrink-0 px-1.5 text-[10px]">
                {level}
              </Badge>
              <span className="min-w-0">
                <code className="font-medium">{f.rule}</code> {f.own ? ownRules[f.rule] : f.help}
                <span className="text-muted-foreground">
                  {" "}
                  · {[fresh && `${fresh} new`, before && `${before} already there`].filter(Boolean).join(", ")}
                </span>
                {f.helpUrl && (
                  <button type="button" className="text-muted-foreground ml-1 underline" onClick={() => Browser.OpenURL(f.helpUrl)}>
                    About
                  </button>
                )}
              </span>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function describeRun(r: Run) {
  const what = r.version === "new" ? "New version" : `Old version, ${r.rules === 1 ? "1 rule" : `${r.rules ?? 0} rules`} that found something`;
  return `${what} · ${r.caseName} · ${r.width} px`;
}

function FindingRow({
  f,
  level,
  onAddComment,
  onLevel,
  onShow,
}: {
  f: Finding;
  level: string;
  onAddComment?: (line: number, body: string) => void;
  onLevel?: () => void;
  onShow?: (f: Finding) => void;
}) {
  const help = f.own ? ownRules[f.rule] : f.help;
  const where = f.line ? (f.file ? `${f.file}:${f.line}` : `line ${f.line}`) : "";
  return (
    <li className="grid gap-1 rounded-md border p-2 text-xs">
      <div className="flex items-start gap-1.5">
        <Badge variant={level === "warning" ? "destructive" : "secondary"} className="h-4 shrink-0 px-1.5 text-[10px]">
          {level}
        </Badge>
        <span className="min-w-0 flex-1">{help}</span>
        {onShow && f.target && (
          <button
            type="button"
            className="text-muted-foreground hover:text-foreground shrink-0 underline"
            onClick={() => onShow(f)}
            title="Outline it in red in the preview, in the state and width it was found in"
          >
            Show
          </button>
        )}
        <select
          aria-label={`Level for ${f.rule}`}
          value={level}
          onChange={(e) => {
            const s = loadA11y();
            saveA11y({ ...s, rules: { ...s.rules, [f.rule]: e.target.value as RuleLevel } });
            onLevel?.();
          }}
          className="bg-background h-5 shrink-0 rounded border px-1 text-[10px]"
        >
          <option value="off">off</option>
          <option value="note">note</option>
          <option value="warning">warning</option>
        </select>
      </div>
      <code className="text-muted-foreground block truncate" title={f.html}>
        {f.html}
      </code>
      <div className="text-muted-foreground flex flex-wrap items-center gap-x-2">
        {where && <span>{where}</span>}
        <span>
          {f.width}px, {f.caseName}
        </span>
        <code>{f.rule}</code>
        {onAddComment && f.line > 0 && !f.file && (
          <button
            type="button"
            className="hover:text-foreground ml-auto flex items-center gap-1"
            onClick={() => onAddComment(f.line, `Accessibility (${f.rule}): ${help}`)}
          >
            <MessageSquarePlus className="size-3" /> Comment
          </button>
        )}
      </div>
    </li>
  );
}
