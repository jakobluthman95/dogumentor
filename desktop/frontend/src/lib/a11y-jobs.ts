import { useSyncExternalStore } from "react";
import { checkTarget, loadA11y, type A11ySettings, type Checked, type Run } from "@/lib/a11y";

// Accessibility checks of previews run here, one at a time; the rest wait
// their turn. Closing a preview stops its checks (stopJobs): they need its
// preview server.

export type Job = {
  key: string;
  file: string;
  target: string;
  pages: string;
  widths: number[];
  cases: string[];
  settings: string;
  state: "queued" | "running" | "done" | "error";
  runs: Run[];
  result?: Checked;
  error?: string;
  finished?: number;
};

type Input = { file: string; target: string; oldPage: string; newPage: string; cases: string[]; widths: number[] };

const STORE = "dogumentor:a11y-jobs";

const jobs = new Map<string, Job>(restore());
const inputs = new Map<string, Input>();
const listeners = new Set<() => void>();
const queue: string[] = [];
const cancelled = new Set<string>();
let running: string | null = null;
let stopRunning = false;
let snapshot: Job[] = [...jobs.values()];

// Finished checks are kept (local storage, so they outlast the app) until
// the project's review is sent, for at most 30 days and 500 checks.
const KEEP_MS = 30 * 24 * 60 * 60 * 1000;
const KEEP_MAX = 500;

function restore(): [string, Job][] {
  try {
    const saved = JSON.parse(localStorage.getItem(STORE) || "[]") as Job[];
    return saved.filter((j) => j.finished && Date.now() - j.finished < KEEP_MS).map((j) => [j.key, j]);
  } catch {
    return [];
  }
}

function persist() {
  try {
    const done = [...jobs.values()]
      .filter((j) => j.state === "done")
      .sort((a, b) => (b.finished ?? 0) - (a.finished ?? 0))
      .slice(0, KEEP_MAX);
    localStorage.setItem(STORE, JSON.stringify(done));
  } catch {}
}

function emit() {
  snapshot = [...jobs.values()];
  listeners.forEach((l) => l());
  persist();
}

// settingsId changes when a setting that affects the result changes.
export function settingsId(s: A11ySettings = loadA11y()): string {
  return JSON.stringify([s.version, s.level, s.bestPractice, s.experimental, s.showExisting, Object.entries(s.rules).sort()]);
}

// clearJobs drops the stored checks of a project, when its review is done.
export function clearJobs(root: string) {
  for (const key of [...jobs.keys()]) {
    if (key.startsWith(root + "\u0000") && jobs.get(key)?.state !== "running") jobs.delete(key);
  }
  emit();
}

// isCurrent tells whether a stored check still applies to these pages.
export function isCurrent(j: Job | undefined, oldPage: string, newPage: string): boolean {
  return !!j && j.pages === pagesId(oldPage, newPage) && j.settings === settingsId();
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

export function jobKey(root: string, file: string, target: string) {
  return `${root}\u0000${file}\u0000${target}`;
}

// pagesId tells two versions of a preview apart, so a result for an older
// preview isn't shown as current.
export function pagesId(oldPage: string, newPage: string): string {
  const stable = (p: string) => p.replace(/nonce(-|=")[0-9a-f]+/g, "nonce$1").replace(/^(https?:\/\/127\.0\.0\.1):\d+/, "$1");
  oldPage = stable(oldPage);
  newPage = stable(newPage);
  let h = 2166136261;
  for (const s of [oldPage, "\u0000", newPage]) {
    for (let i = 0; i < s.length; i++) {
      h ^= s.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
  }
  return `${(h >>> 0).toString(36)}-${oldPage.length}-${newPage.length}`;
}

function update(key: string, patch: Partial<Job>) {
  const j = jobs.get(key);
  if (!j) return;
  jobs.set(key, { ...j, ...patch });
  emit();
}

async function pump() {
  if (running) return;
  const key = queue.shift();
  if (!key) return;
  const input = inputs.get(key);
  if (!input || jobs.get(key)?.state !== "queued") return pump();
  running = key;
  stopRunning = false;
  update(key, { state: "running" });
  try {
    const result = await checkTarget(
      input.oldPage,
      input.newPage,
      input.cases,
      input.widths,
      loadA11y(),
      (runs) => update(key, { runs }),
      () => stopRunning,
    );
    if (result.incomplete > 0 && cancelled.has(key)) return;
    if (result.incomplete > 0) {
      const total = jobs.get(key)?.runs.length ?? result.incomplete;
      update(key, { state: "error", result, error: `${result.incomplete} of ${total} runs couldn't finish, so part of the preview wasn't checked.` });
    } else {
      update(key, { state: "done", result, finished: Date.now() });
    }
  } catch (err) {
    if (!stopRunning) update(key, { state: "error", error: String(err instanceof Error ? err.message : err) });
  } finally {
    if (cancelled.delete(key) && jobs.get(key)?.state === "running") {
      jobs.delete(key);
      emit();
    }
    running = null;
    setTimeout(pump, 0);
  }
}

export function startJob(root: string, input: Input) {
  const key = jobKey(root, input.file, input.target);
  if (running === key) stopRunning = true;
  const i = queue.indexOf(key);
  if (i >= 0) queue.splice(i, 1);
  cancelled.delete(key);
  inputs.set(key, input);
  jobs.set(key, {
    key,
    file: input.file,
    target: input.target,
    pages: pagesId(input.oldPage, input.newPage),
    settings: settingsId(),
    widths: input.widths,
    cases: input.cases,
    state: "queued",
    runs: [],
  });
  queue.push(key);
  emit();
  pump();
}

// stopJobs drops the waiting checks of a file's preview and stops its
// running one, as the preview closes.
export function stopJobs(root: string, file: string) {
  const prefix = jobKey(root, file, "");
  for (let i = queue.length - 1; i >= 0; i--) {
    const key = queue[i];
    if (!key.startsWith(prefix)) continue;
    queue.splice(i, 1);
    if (jobs.get(key)?.state === "queued") jobs.delete(key);
  }
  if (running?.startsWith(prefix)) {
    stopRunning = true;
    cancelled.add(running);
  }
  emit();
}

export function useJobs(): Job[] {
  return useSyncExternalStore(subscribe, () => snapshot);
}

export function useJob(key: string): Job | undefined {
  return useJobs().find((j) => j.key === key);
}

// fileStatus sums up the checks of one file's previews for its header.
export function fileStatus(all: Job[], root: string, file: string) {
  const mine = all.filter((j) => j.key.startsWith(jobKey(root, file, "")));
  if (mine.length === 0) return null;
  const active = mine.filter((j) => j.state === "running" || j.state === "queued");
  const runs = mine.flatMap((j) => j.runs);
  return {
    checking: active.length > 0,
    queued: active.length > 0 && active.every((j) => j.state === "queued"),
    done: runs.filter((r) => r.state === "done" || r.state === "error").length,
    total: runs.length,
    problems: mine.reduce((n, j) => n + (j.result ? j.result.findings.length + j.result.existing.length : 0), 0),
    fresh: mine.reduce((n, j) => n + (j.result?.findings.length ?? 0), 0),
    failed: mine.some((j) => j.state === "error"),
  };
}
