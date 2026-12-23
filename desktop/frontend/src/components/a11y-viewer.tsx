import { useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { Check, ChevronLeft, ChevronRight, Circle, Loader2, X } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Browser } from "@wailsio/runtime";
import {
  frameSource,
  hideLive,
  liveFrame,
  otherElementsLabel,
  previewColorScheme,
  ruleInfo,
  setWatching,
  showLive,
  subscribeLive,
  type CheckedElement,
  type Run,
} from "@/lib/a11y";
import type { Job } from "@/lib/a11y-jobs";
import { cn } from "@/lib/utils";

const describe = (r: Run) => `${r.version === "new" ? "New" : "Old"} version · ${r.caseName} · ${r.width} px`;

// A11yViewer shows a preview's accessibility check part by part: live while
// it runs (the page being checked, with the part axe is on outlined in
// blue), and as a replay once it's done (with problems outlined in red).
export function A11yViewer({
  open,
  onOpenChange,
  job,
  pages,
  title,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  job: Job | undefined;
  pages: { old: string; new: string };
  title: string;
}) {
  const live = useSyncExternalStore(subscribeLive, liveFrame);
  const running = !!job && (job.state === "running" || job.state === "queued");
  const showingLive = open && running && !!live && job!.runs.includes(live.run);
  const [runIndex, setRunIndex] = useState(0);
  const [part, setPart] = useState(0);
  const partList = useRef<HTMLOListElement>(null);
  const [picked, setPicked] = useState<number | null>(null);
  const [box, setBox] = useState<HTMLDivElement | null>(null);
  const replay = useRef<HTMLIFrameElement>(null);

  useEffect(() => {
    if (!open) return;
    setWatching(true);
    return () => setWatching(false);
  }, [open]);

  useLayoutEffect(() => {
    if (!showingLive || !box) return;
    const place = () => showLive(box.getBoundingClientRect());
    place();
    const ro = new ResizeObserver(place);
    ro.observe(box);
    window.addEventListener("resize", place);
    const t = window.setInterval(place, 250);
    return () => {
      ro.disconnect();
      window.removeEventListener("resize", place);
      clearInterval(t);
      hideLive();
    };
  }, [showingLive, live, box]);

  const runs = job?.runs ?? [];
  const current = showingLive ? live!.run : runs[Math.min(runIndex, runs.length - 1)];
  const parts = current?.parts ?? [];
  const shownPart = showingLive ? (current?.step ?? 0) : Math.min(part, Math.max(0, parts.length - 1));
  const page = current ? (current.version === "new" ? pages.new : pages.old) : "";
  const elements = (!showingLive && parts[shownPart]?.elements) || [];
  const pickedEl = picked != null ? elements[picked] : undefined;
  const groups = useMemo(() => {
    const byKey = new Map<string, { key: string; label: string; line: number; items: number[] }>();
    elements.forEach((el, i) => {
      const key = `${el.label}|${el.file}|${el.line}`;
      let g = byKey.get(key);
      if (!g) {
        g = { key, label: el.label, line: el.line, items: [] };
        byKey.set(key, g);
      }
      g.items.push(i);
    });
    return [...byKey.values()];
  }, [elements]);
  const order = useMemo(() => groups.flatMap((g) => g.items), [groups]);
  const pickedAt = picked != null ? order.indexOf(picked) : -1;
  const step = (d: number) => setPicked(order[Math.min(order.length - 1, Math.max(0, pickedAt < 0 ? 0 : pickedAt + d))]);
  const pickedGroup = picked != null ? groups.find((g) => g.items.includes(picked)) : undefined;
  const copyAt = pickedGroup && picked != null ? pickedGroup.items.indexOf(picked) : -1;

  useEffect(() => setPicked(null), [shownPart, runIndex, showingLive]);
  useEffect(() => {
    partList.current?.querySelector(`[data-part="${shownPart}"]`)?.scrollIntoView({ block: "nearest" });
  }, [shownPart, runIndex]);

  useEffect(() => {
    const on = (e: MessageEvent) => {
      if (e.source !== replay.current?.contentWindow || e.data?.type !== "pv-picked") return;
      setPicked(e.data.index);
    };
    window.addEventListener("message", on);
    return () => window.removeEventListener("message", on);
  }, []);

  useEffect(() => {
    if (!running && runs.length) {
      const first = runs.findIndex((r) => r.parts?.some((p) => p.problems));
      setRunIndex(first >= 0 ? first : 0);
      setPart(0);
    }
  }, [running]); // eslint-disable-line react-hooks/exhaustive-deps

  const outline = () => {
    if (showingLive || !current) return;
    const p = parts[shownPart];
    const w = replay.current?.contentWindow;
    w?.postMessage({ type: "pv-case", name: current.caseName }, "*");
    w?.postMessage(
      {
        type: "pv-outline",
        part: p && p.label !== otherElementsLabel && p.label !== "The rest of the page" ? (p.members ?? shownPart) : null,
        targets: p?.targets ?? [],
        picked: pickedEl?.target,
        pickable: (p?.elements ?? []).map((el) => el.target),
      },
      "*",
    );
  };
  useEffect(outline, [shownPart, runIndex, showingLive, picked]); // eslint-disable-line react-hooks/exhaustive-deps

  const [scale, setScale] = useState(1);
  useLayoutEffect(() => {
    if (showingLive || !box || !current) return;
    const fit = () => setScale(Math.min(1, box.clientWidth / current.width));
    fit();
    const ro = new ResizeObserver(fit);
    ro.observe(box);
    return () => ro.disconnect();
  }, [showingLive, current, box]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex h-[84vh] w-[90vw] !max-w-[1400px] flex-col gap-0 overflow-hidden p-0" showCloseButton={false}>
        <header className="flex items-center gap-2 border-b px-3 py-2 text-sm">
          <DialogTitle className="text-sm font-medium">Accessibility check</DialogTitle>
          <DialogDescription className="text-muted-foreground truncate text-xs">{title}</DialogDescription>
          <span
            className={cn(
              "ml-2 rounded px-1.5 py-0.5 text-xs",
              showingLive ? "bg-primary/15 text-primary" : "bg-muted text-muted-foreground",
            )}
          >
            {showingLive ? "Live" : running ? "Waiting for the check to start" : "Replay"}
          </span>
          <Button size="sm" variant="outline" className="ml-auto h-7 text-xs" onClick={() => onOpenChange(false)}>
            <X />
            Close
          </Button>
        </header>
        <div className="grid min-h-0 flex-1 grid-cols-1 lg:grid-cols-[minmax(0,1fr)_22rem]">
          <div className="bg-muted/30 flex min-h-0 flex-col">
            <div className="text-muted-foreground flex items-center gap-2 border-b px-3 py-1 text-xs">
              {current ? describe(current) : "Nothing checked yet"}
              <span className="ml-auto flex items-center gap-3">
                <Legend className="border-[#2563eb] border-dashed" text="Being checked" />
                <Legend className="border-[#dc2626]" text="Problem" />
                <Legend className="border-[#7c3aed]" text="Selected" />
              </span>
            </div>
            <div ref={setBox} className="relative m-3 flex min-h-0 flex-1 items-start justify-center overflow-hidden">
              {!showingLive && current && page && (
                <iframe
                  ref={replay}
                  title={`Replay of ${describe(current)}`}
                  {...frameSource(page)}
                  onLoad={outline}
                  className="ring-border block flex-none rounded-md bg-white ring-1"
                  style={{ colorScheme: previewColorScheme(page), width: current.width, height: `${100 / scale}%`, transform: `scale(${scale})`, transformOrigin: "top center" }}
                />
              )}
            </div>
          </div>
          <aside className="flex min-h-0 flex-col gap-3 border-l p-3 text-xs">
            {!showingLive && runs.length > 1 && (
              <label className="grid gap-1">
                <span className="font-medium">Run</span>
                <select
                  value={runIndex}
                  onChange={(e) => {
                    setRunIndex(Number(e.target.value));
                    setPart(0);
                  }}
                  className="bg-background h-7 rounded-md border px-2"
                >
                  {runs.map((r, i) => (
                    <option key={i} value={i}>
                      {describe(r)}
                      {r.parts?.some((p) => p.problems) ? " · problems" : ""}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <div className="flex items-center gap-2">
              <span className="font-medium">Parts</span>
              <span className="text-muted-foreground">
                {parts.length ? `${Math.min(shownPart + 1, parts.length)} of ${parts.length}` : "—"}
              </span>
              {!showingLive && parts.length > 1 && (
                <span className="ml-auto flex gap-1">
                  <Button size="icon-sm" variant="outline" aria-label="Previous part" disabled={shownPart === 0} onClick={() => setPart(shownPart - 1)}>
                    <ChevronLeft />
                  </Button>
                  <Button
                    size="icon-sm"
                    variant="outline"
                    aria-label="Next part"
                    disabled={shownPart >= parts.length - 1}
                    onClick={() => setPart(shownPart + 1)}
                  >
                    <ChevronRight />
                  </Button>
                </span>
              )}
            </div>
            {parts.length === 0 ? (
              <p className="text-muted-foreground">
                {running ? "The check is starting…" : "This check has no part-by-part record. Press Check again in the preview."}
              </p>
            ) : (
              <ol ref={partList} className="grid max-h-[40vh] shrink-0 gap-0.5 overflow-y-auto rounded-md border p-1">
                {parts.map((p, i) => (
                  <li key={i} data-part={i}>
                    <button
                      type="button"
                      disabled={showingLive}
                      onClick={() => setPart(i)}
                      className={cn(
                        "grid w-full grid-cols-[1rem_minmax(0,1fr)_auto] items-center gap-1.5 rounded px-1.5 py-1 text-left",
                        i === shownPart && "bg-accent",
                      )}
                    >
                      {p.state === "running" ? (
                        <Loader2 className="text-primary size-3 animate-spin" />
                      ) : p.state === "done" ? (
                        p.problems ? (
                          <X className="text-destructive size-3" />
                        ) : (
                          <Check className="text-success size-3" />
                        )
                      ) : (
                        <Circle className="text-muted-foreground/50 size-2.5 justify-self-center" />
                      )}
                      <span className="truncate">
                        <code>{p.label}</code>
                        {p.line ? <span className="text-muted-foreground"> · {p.file ? `${p.file.split("/").pop()}:` : "line "}{p.line}</span> : null}
                        {p.count && p.count > 1 ? <span className="text-muted-foreground"> ×{p.count}</span> : null}
                      </span>
                      <span className={cn("tabular-nums", p.problems ? "text-destructive" : "text-muted-foreground")}>
                        {p.state === "done" ? (p.problems ? `${p.problems} found` : "ok") : ""}
                      </span>
                    </button>
                  </li>
                ))}
              </ol>
            )}
            <div className="grid min-h-0 flex-1 content-start gap-3 overflow-y-auto">
            {!showingLive && elements.length > 0 && (
              <div className="grid gap-1">
                <div className="flex items-center gap-2">
                  <span className="font-medium">Elements in this part ({elements.length})</span>
                  {elements.length > 1 && (
                    <span className="ml-auto flex items-center gap-1">
                      {pickedAt >= 0 && <span className="text-muted-foreground tabular-nums">{pickedAt + 1} of {order.length}</span>}
                      <Button size="icon-sm" variant="outline" aria-label="Previous element" disabled={pickedAt === 0} onClick={() => step(-1)}>
                        <ChevronLeft />
                      </Button>
                      <Button size="icon-sm" variant="outline" aria-label="Next element" disabled={pickedAt === order.length - 1} onClick={() => step(1)}>
                        <ChevronRight />
                      </Button>
                    </span>
                  )}
                </div>
                <span className="text-muted-foreground">
                  Click one here or in the page to see which rules it was checked against. Elements from the same line are grouped.
                </span>
                <ul className="grid gap-0.5">
                  {groups.map((g) => {
                    const items = g.items.map((i) => elements[i]);
                    const failing = items.filter((el) => el.rules.some((r) => r[1] === "fail")).length;
                    const review = items.filter((el) => el.rules.some((r) => r[1] === "review")).length;
                    const none = items.every((el) => el.rules.length === 0);
                    const one = items.length === 1 ? items[0] : null;
                    const active = picked != null && g.items.includes(picked);
                    return (
                      <li key={g.key}>
                        <button
                          type="button"
                          onClick={() => setPicked(g.items.find((i) => elements[i].rules.some((r) => r[1] === "fail")) ?? g.items[0])}
                          className={cn("flex w-full items-center gap-1.5 rounded px-1.5 py-1 text-left", active && "bg-accent")}
                        >
                          <code className="truncate">{g.label}</code>
                          {g.line ? <span className="text-muted-foreground">· {g.line}</span> : null}
                          {items.length > 1 && <span className="text-muted-foreground">×{items.length}</span>}
                          <span className="ml-auto flex shrink-0 gap-1.5 tabular-nums">
                            {none ? (
                              <span className="text-muted-foreground">no rules apply</span>
                            ) : one ? (
                              <>
                                {failing > 0 && <span className="text-destructive">✕ {one.rules.filter((r) => r[1] === "fail").length}</span>}
                                {review > 0 && <span className="text-warning">? {one.rules.filter((r) => r[1] === "review").length}</span>}
                                <span className="text-muted-foreground">✓ {one.rules.filter((r) => r[1] === "pass").length}</span>
                              </>
                            ) : (
                              <>
                                {failing > 0 && <span className="text-destructive">✕ {failing} of {items.length}</span>}
                                {review > 0 && <span className="text-warning">? {review}</span>}
                                {failing === 0 && <span className="text-muted-foreground">✓ all</span>}
                              </>
                            )}
                          </span>
                        </button>
                      </li>
                    );
                  })}
                </ul>
              </div>
            )}
            {pickedEl && (
              <ElementRules
                el={pickedEl}
                copy={pickedGroup && pickedGroup.items.length > 1 ? { at: copyAt, of: pickedGroup.items.length, go: (d) => setPicked(pickedGroup.items[copyAt + d]) } : undefined}
              />
            )}
            <p className="text-muted-foreground">
              axe checks each part on its own, inside the page, so contrast still sees the colours around it. While this window is
              open, each part stays outlined for half a second so you can follow along.
            </p>
            </div>
          </aside>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function Legend({ className, text }: { className: string; text: string }) {
  return (
    <span className="flex items-center gap-1">
      <span className={cn("inline-block size-3 rounded-sm border-2", className)} />
      {text}
    </span>
  );
}

const outcomeOrder = { fail: 0, review: 1, pass: 2 } as const;

function ElementRules({ el, copy }: { el: CheckedElement; copy?: { at: number; of: number; go: (d: number) => void } }) {
  const rules = [...el.rules].sort((a, b) => outcomeOrder[a[1]] - outcomeOrder[b[1]]);
  return (
    <div className="grid gap-1 rounded-md border border-[#7c3aed]/60 p-2">
      <div className="flex items-center gap-2">
        <span className="font-medium">
          Rules checked on <code>{el.label}</code>
          {el.line ? <span className="text-muted-foreground font-normal"> · line {el.line}</span> : null}
        </span>
        {copy && (
          <span className="ml-auto flex shrink-0 items-center gap-1">
            <span className="text-muted-foreground tabular-nums">
              copy {copy.at + 1} of {copy.of}
            </span>
            <Button size="icon-xs" variant="ghost" aria-label="Previous copy" disabled={copy.at === 0} onClick={() => copy.go(-1)}>
              <ChevronLeft />
            </Button>
            <Button size="icon-xs" variant="ghost" aria-label="Next copy" disabled={copy.at === copy.of - 1} onClick={() => copy.go(1)}>
              <ChevronRight />
            </Button>
          </span>
        )}
      </div>
      {rules.length === 0 && (
        <span className="text-muted-foreground">
          No rule applies to this element: nothing about it can be checked automatically, such as a layout box without
          text, role or ARIA.
        </span>
      )}
      <ul className="grid gap-1">
        {rules.map(([id, outcome]) => {
          const info = ruleInfo(id);
          return (
            <li key={id} className="grid grid-cols-[1rem_minmax(0,1fr)] gap-x-1.5">
              {outcome === "fail" ? (
                <X className="text-destructive mt-0.5 size-3" />
              ) : outcome === "review" ? (
                <span className="text-warning text-center font-bold">?</span>
              ) : (
                <Check className="text-success mt-0.5 size-3" />
              )}
              <span className="min-w-0">
                <code>{id}</code> {info?.help ?? ""}
                {outcome === "review" && <span className="text-muted-foreground"> · axe couldn't decide; check it by hand</span>}
                {info?.url && (
                  <button type="button" className="text-muted-foreground ml-1 underline" onClick={() => Browser.OpenURL(info.url!)}>
                    About
                  </button>
                )}
              </span>
            </li>
          );
        })}
      </ul>
      <span className="text-muted-foreground">Rules that don't apply to this kind of element aren't run on it.</span>
    </div>
  );
}
