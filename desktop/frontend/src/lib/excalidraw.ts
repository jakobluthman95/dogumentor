import type { ExcalidrawImperativeAPI } from "@excalidraw/excalidraw/types";
import { BoardService } from "@/lib/api";
import { applyOps, fitLabels, type El, type Op } from "@/lib/board-ops";

type Excalidraw = typeof import("@excalidraw/excalidraw");

declare global {
  interface Window {
    EXCALIDRAW_ASSET_PATH?: string | string[];
  }
}

let mod: Promise<Excalidraw> | null = null;

export function loadExcalidraw(): Promise<Excalidraw> {
  if (!mod) {
    window.EXCALIDRAW_ASSET_PATH = "/excalidraw/";
    mod = Promise.all([import("@excalidraw/excalidraw"), import("@excalidraw/excalidraw/index.css")]).then(([m]) => m);
    mod.catch(() => {
      mod = null;
    });
  }
  return mod;
}

export function preloadExcalidraw() {
  loadExcalidraw().catch(() => undefined);
}

export function warmUpWhenIdle() {
  const t = setTimeout(() => {
    const idle = window.requestIdleCallback ?? ((fn: () => void) => setTimeout(fn, 0));
    idle(() => preloadExcalidraw(), { timeout: 10000 });
  }, 5000);
  return () => clearTimeout(t);
}

let mermaidMod: Promise<typeof import("@excalidraw/mermaid-to-excalidraw")> | null = null;

function loadMermaid() {
  mermaidMod ??= import("@excalidraw/mermaid-to-excalidraw");
  return mermaidMod;
}

export type Scene = {
  elements: El[];
  appState: Record<string, unknown>;
  files: Record<string, unknown>;
};

export type OpenBoard = {
  api: ExcalidrawImperativeAPI;
  saveNow: () => Promise<string>;
};

export const openBoards = new Map<string, OpenBoard>();

export async function parseScene(content: string): Promise<Scene> {
  const ex = await loadExcalidraw();
  const data = JSON.parse(content);
  const r = ex.restore(data, null, null, { refreshDimensions: false, repairBindings: true });
  return { elements: r.elements as unknown as El[], appState: r.appState as unknown as Record<string, unknown>, files: r.files };
}

export async function serializeScene(scene: Scene): Promise<string> {
  const ex = await loadExcalidraw();
  return ex.serializeAsJSON(scene.elements as never, scene.appState as never, {}, "local");
}

export async function blobToBase64(b: Blob): Promise<string> {
  const buf = new Uint8Array(await b.arrayBuffer());
  let s = "";
  for (let i = 0; i < buf.length; i += 0x8000) s += String.fromCharCode(...buf.subarray(i, i + 0x8000));
  return btoa(s);
}

export type ImageOptions = { dark?: boolean; transparent?: boolean; scale?: number; max?: number };

export async function exportPNG(scene: Scene, o: ImageOptions = {}): Promise<Blob> {
  const ex = await loadExcalidraw();
  return ex.exportToBlob({
    elements: scene.elements.filter((e) => !e.isDeleted) as never,
    appState: {
      ...(scene.appState as object),
      exportBackground: !o.transparent,
      exportWithDarkMode: !!o.dark,
      exportScale: o.scale ?? 1,
    } as never,
    files: scene.files as never,
    mimeType: "image/png",
    exportPadding: 16,
    ...(o.max ? { maxWidthOrHeight: o.max } : {}),
  });
}

export async function exportSVG(scene: Scene, o: ImageOptions = {}): Promise<string> {
  const ex = await loadExcalidraw();
  const svg = await ex.exportToSvg({
    elements: scene.elements.filter((e) => !e.isDeleted) as never,
    appState: { ...(scene.appState as object), exportBackground: !o.transparent, exportWithDarkMode: !!o.dark } as never,
    files: scene.files as never,
    exportPadding: 16,
  });
  return new XMLSerializer().serializeToString(svg);
}

export function sceneOf(api: ExcalidrawImperativeAPI): Scene {
  return {
    elements: api.getSceneElementsIncludingDeleted() as unknown as El[],
    appState: api.getAppState() as unknown as Record<string, unknown>,
    files: api.getFiles() as unknown as Record<string, unknown>,
  };
}

async function convert(skeletons: Record<string, unknown>[]): Promise<El[]> {
  const ex = await loadExcalidraw();
  return ex.convertToExcalidrawElements(skeletons as never, { regenerateIds: false }) as unknown as El[];
}

async function opsDeps() {
  const ex = await loadExcalidraw();
  return {
    convert: (s: Record<string, unknown>[]) =>
      ex.convertToExcalidrawElements(s as never, { regenerateIds: false }) as unknown as El[],
    mermaid: async (src: string) => {
      const m = await loadMermaid();
      const { elements, files } = await m.parseMermaidToExcalidraw(src, { themeVariables: { fontSize: "16px" } } as never);
      return { elements: elements as unknown as Record<string, unknown>[], files: (files ?? {}) as Record<string, unknown> };
    },
  };
}

export { convert };

type BoardRequest = {
  kind: "apply" | "render" | "export";
  ref: string;
  ops?: Op[] | null;
  image?: boolean;
  format?: string;
};

// handleBoardRequest does what an agent asked of a board: apply changes,
// or make an image. A board open in the editor changes there, so the
// user's own edits are kept.
export async function handleBoardRequest(id: string, req: BoardRequest) {
  try {
    const ex = await loadExcalidraw();
    const open = openBoards.get(req.ref);
    let scene: Scene;
    let hash = "";
    if (open) {
      scene = sceneOf(open.api);
    } else {
      const f = await BoardService.Read(req.ref);
      scene = await parseScene(f.content);
      hash = f.hash;
    }
    if (req.kind === "apply") {
      const res = await applyOps(scene.elements, req.ops ?? [], await opsDeps());
      const restored = fitLabels(
        ex.restoreElements(res.elements as never, null, { refreshDimensions: true, repairBindings: true }) as unknown as El[],
      ) as never as ReturnType<typeof ex.restoreElements>;
      const newFiles = Object.fromEntries(Object.entries(res.files).filter(([k]) => !(k in scene.files)));
      scene = { ...scene, elements: restored as unknown as El[], files: { ...scene.files, ...res.files } };
      if (open) {
        if (Object.keys(newFiles).length) open.api.addFiles(Object.values(newFiles) as never);
        open.api.updateScene({ elements: restored, captureUpdate: ex.CaptureUpdateAction.IMMEDIATELY });
        hash = await open.saveNow();
      } else {
        hash = await BoardService.Save(req.ref, await serializeScene(scene), newFiles);
      }
    } else if (open) {
      hash = await open.saveNow();
    }
    let png = "";
    let data = "";
    if (req.image || req.kind === "render") png = await blobToBase64(await exportPNG(scene, { max: 1600 }));
    if (req.kind === "export") {
      data =
        req.format === "svg"
          ? btoa(unescape(encodeURIComponent(await exportSVG(scene))))
          : await blobToBase64(await exportPNG(scene, { scale: 2 }));
    }
    await BoardService.Reply(id, { hash, png, data, error: "" });
  } catch (err) {
    await BoardService.Reply(id, { hash: "", error: err instanceof Error ? err.message : String(err) });
  }
}
