import DiffsWorker from "@pierre/diffs/worker/worker.js?worker";
import type { WorkerInitializationRenderOptions, WorkerPoolOptions } from "@pierre/diffs/react";
import { diffThemes } from "@/lib/diff-theme";

export const diffPool: WorkerPoolOptions = { workerFactory: () => new DiffsWorker() };

export const diffHighlighter: WorkerInitializationRenderOptions = { theme: diffThemes, lineDiffType: "word-alt" };
