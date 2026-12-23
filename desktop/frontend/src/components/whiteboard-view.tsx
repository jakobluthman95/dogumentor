import { memo, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { useTheme } from "next-themes";
import { toast } from "sonner";
import {
  CaptureUpdateAction,
  Excalidraw,
  MainMenu,
  WelcomeScreen,
  getSceneVersion,
  hashString,
} from "@excalidraw/excalidraw";
import "@excalidraw/excalidraw/index.css";
import type { ExcalidrawImperativeAPI } from "@excalidraw/excalidraw/types";
import { Download, Ellipsis, FileImage, FolderSearch, Loader2, PenLine, Save, Send, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { BoardService, errorMessage, type BoardLink, type DocFile } from "@/lib/api";
import { autosave, mergeElements, type El } from "@/lib/board-ops";
import {
  blobToBase64,
  exportPNG,
  exportSVG,
  openBoards,
  parseScene,
  sceneOf,
  serializeScene,
  type Scene,
} from "@/lib/excalidraw";
import { AddToDocDialog, SaveBoardDialog, SendBoardDialog } from "@/components/board-dialogs";

type Props = {
  boardRef: string;
  docs: DocFile[];
  folders: string[];
  onRefChange: (ref: string) => void;
  onClosed: () => void;
};

const idle = (fn: () => void) =>
  (window.requestIdleCallback ?? ((f: () => void) => setTimeout(f, 0)))(fn, { timeout: 5000 });

function sceneKey(elements: readonly unknown[], appState: { name?: string | null; viewBackgroundColor?: string }) {
  return getSceneVersion(elements as never) * 1000003 + hashString(`${appState.name ?? ""}|${appState.viewBackgroundColor ?? ""}`);
}

export default function WhiteboardView({ boardRef, docs, folders, onRefChange, onClosed }: Props) {
  const { resolvedTheme } = useTheme();
  const [initial, setInitial] = useState<Scene | null>(null);
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [dialog, setDialog] = useState<null | "save" | "rename" | "doc" | "send">(null);
  const apiRef = useRef<ExcalidrawImperativeAPI | null>(null);
  const refRef = useRef(boardRef);
  const savedFiles = useRef(new Set<string>());
  const hashRef = useRef("");
  const linksRef = useRef<BoardLink[]>([]);
  const chain = useRef<Promise<unknown>>(Promise.resolve());
  const bgTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const loaded = useRef<string | null>(null);
  const lastScene = useRef<Scene | null>(null);
  const draft = boardRef.startsWith("draft:");

  const background = useCallback(() => {
    if (bgTimer.current) clearTimeout(bgTimer.current);
    bgTimer.current = setTimeout(
      () =>
        idle(async () => {
          const api = apiRef.current;
          if (!api) return;
          const scene = sceneOf(api);
          const hash = hashRef.current;
          try {
            const thumb = await exportPNG(scene, { max: 320 });
            await BoardService.SaveThumb(hash, await blobToBase64(thumb));
            const links = linksRef.current.filter((l) => l.hash !== hash);
            if (links.length === 0) return;
            const images: Record<string, string> = {};
            if (links.some((l) => l.format === "png")) images.png = await blobToBase64(await exportPNG(scene, { scale: 2 }));
            if (links.some((l) => l.format === "svg")) images.svg = await exportSVG(scene);
            await BoardService.UpdateLinked(refRef.current, hash, images);
            linksRef.current = linksRef.current.map((l) => ({ ...l, hash }));
          } catch (err) {
            console.warn("board images:", err);
          }
        }),
      5000,
    );
  }, []);

  const doSave = useCallback(async () => {
    const api = apiRef.current;
    const scene = api ? sceneOf(api) : lastScene.current;
    if (!scene) return hashRef.current;
    const files: Record<string, unknown> = {};
    for (const [id, f] of Object.entries(scene.files)) if (!savedFiles.current.has(id)) files[id] = f;
    const hash = await BoardService.Save(refRef.current, await serializeScene(scene), files);
    Object.keys(files).forEach((id) => savedFiles.current.add(id));
    if (hash !== hashRef.current) {
      hashRef.current = hash;
      background();
    }
    return hash;
  }, [background]);

  const saveNow = useCallback(() => {
    const p = chain.current.then(doSave, doSave);
    chain.current = p.catch((err) => toast.error(`Couldn't save the board: ${errorMessage(err)}`));
    return p;
  }, [doSave]);

  const auto = useMemo(() => autosave(() => void saveNow()), [saveNow]);

  useEffect(() => {
    if (loaded.current === boardRef) return;
    refRef.current = boardRef;
    let gone = false;
    setInitial(null);
    setError("");
    BoardService.Read(boardRef)
      .then(async (f) => {
        const scene = await parseScene(f.content);
        if (gone) return;
        hashRef.current = f.hash;
        loaded.current = boardRef;
        savedFiles.current = new Set(Object.keys(scene.files));
        setName(f.name);
        setInitial(scene);
      })
      .catch((err) => !gone && setError(errorMessage(err)));
    BoardService.Links(boardRef).then((l) => (linksRef.current = l ?? []));
    return () => {
      gone = true;
    };
  }, [boardRef]);

  useEffect(() => {
    const flush = () => auto.flush();
    window.addEventListener("pagehide", flush);
    return () => {
      window.removeEventListener("pagehide", flush);
      apiRef.current = null;
      auto.flush();
      const ref = refRef.current;
      openBoards.delete(ref);
      void chain.current.then(() => BoardService.Close(ref));
    };
  }, [auto]);

  useEffect(() => {
    const off = Events.On("boards:changed", async (ev) => {
      const ref = ev.data as string;
      const api = apiRef.current;
      if (ref !== refRef.current || !api) return;
      if (await BoardService.OwnWrite(ref)) return;
      try {
        const f = await BoardService.Read(ref);
        const remote = await parseScene(f.content);
        const local = api.getSceneElementsIncludingDeleted() as unknown as El[];
        const fresh = Object.values(remote.files).filter((x) => !(x as { id: string }).id || !api.getFiles()[(x as { id: string }).id]);
        if (fresh.length) api.addFiles(fresh as never);
        Object.keys(remote.files).forEach((id) => savedFiles.current.add(id));
        const merged = mergeElements(local, remote.elements);
        api.updateScene({ elements: merged as never, captureUpdate: CaptureUpdateAction.NEVER });
        hashRef.current = f.hash;
        auto.seen(sceneKey(merged, api.getAppState()));
      } catch (err) {
        console.warn("reloading board:", err);
      }
    });
    return () => off();
  }, [auto]);

  const onApi = useCallback(
    (api: ExcalidrawImperativeAPI) => {
      apiRef.current = api;
      openBoards.set(refRef.current, { api, saveNow });
    },
    [saveNow],
  );

  const onChange = useCallback(
    (
      elements: readonly unknown[],
      appState: { name?: string | null; viewBackgroundColor?: string },
      files: Record<string, unknown>,
    ) => {
      lastScene.current = {
        elements: elements as El[],
        appState: appState as Record<string, unknown>,
        files,
      };
      auto.change(sceneKey(elements, appState));
    },
    [auto],
  );

  const ready = initial !== null;
  useEffect(() => {
    if (ready && apiRef.current) auto.seen(sceneKey(apiRef.current.getSceneElementsIncludingDeleted(), apiRef.current.getAppState()));
  }, [ready, auto]);

  async function moved(next: string, title: string) {
    const api = apiRef.current;
    openBoards.delete(refRef.current);
    refRef.current = next;
    loaded.current = next;
    if (api) openBoards.set(next, { api, saveNow });
    if (title && title !== name) hashRef.current = await BoardService.SetName(next, title);
    setName(title || name);
    onRefChange(next);
  }

  async function exportAs(format: "png" | "png2" | "svg" | "excalidraw" | "clipboard", o: { dark?: boolean; transparent?: boolean } = {}) {
    const api = apiRef.current;
    if (!api) return;
    try {
      await saveNow();
      const scene = sceneOf(api);
      if (format === "clipboard") {
        const blob = await exportPNG(scene, { scale: 2, ...o });
        await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
        toast.success("Copied the board as an image");
        return;
      }
      let data = "";
      if (format === "png" || format === "png2") data = await blobToBase64(await exportPNG(scene, { scale: format === "png2" ? 2 : 1, ...o }));
      if (format === "svg") data = await exportSVG(scene, o);
      const path = await BoardService.Export(refRef.current, format === "png2" ? "png" : format, data);
      if (path) toast.success(`Saved ${path.split("/").pop()}`);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function discard() {
    try {
      openBoards.delete(refRef.current);
      apiRef.current = null;
      lastScene.current = null;
      await BoardService.Discard(refRef.current);
      toast.success("Discarded the draft");
      onClosed();
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  if (error) {
    return <div className="text-muted-foreground flex flex-1 items-center justify-center p-6 text-sm">{error}</div>;
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex items-center gap-1 border-b px-3 py-1.5">
        <span className="min-w-0 truncate text-sm font-medium" title={draft ? "Not saved to the docs folder yet" : boardRef}>
          {name || "Untitled board"}
        </span>
        <span className="text-muted-foreground truncate text-xs">{draft ? "Unsaved draft, kept for 30 days" : boardRef}</span>
        <div className="ml-auto flex shrink-0 items-center gap-1">
          {draft && (
            <Button size="sm" onClick={() => setDialog("save")}>
              <Save />
              Save
            </Button>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button size="sm" variant="outline">
                <Download />
                Export
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={() => exportAs("png")}>PNG</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => exportAs("png2")}>PNG, 2× scale</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => exportAs("png", { transparent: true })}>PNG, transparent</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => exportAs("png2", { dark: true })}>PNG, dark</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => exportAs("svg")}>SVG</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => exportAs("svg", { dark: true })}>SVG, dark</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => exportAs("excalidraw")}>.excalidraw file</DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem onSelect={() => exportAs("clipboard")}>Copy as image</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
          <Button size="sm" variant="outline" onClick={() => setDialog("doc")}>
            <FileImage />
            Add to doc
          </Button>
          <Button size="sm" variant="outline" onClick={() => setDialog("send")}>
            <Send />
            Send to agent
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button size="icon" variant="ghost" className="size-8" aria-label="More">
                <Ellipsis />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {!draft && (
                <DropdownMenuItem onSelect={() => setDialog("rename")}>
                  <PenLine />
                  Rename or move
                </DropdownMenuItem>
              )}
              <DropdownMenuItem onSelect={() => BoardService.Reveal(refRef.current).catch((e) => toast.error(errorMessage(e)))}>
                <FolderSearch />
                Reveal in Finder
              </DropdownMenuItem>
              {draft && (
                <DropdownMenuItem className="text-destructive focus:text-destructive" onSelect={discard}>
                  <Trash2 />
                  Discard draft
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
      <div className="dgm-board relative min-h-0 flex-1">
        {initial ? (
          <Canvas
            initial={initial}
            name={name}
            theme={resolvedTheme === "dark" ? "dark" : "light"}
            onApi={onApi}
            onChange={onChange}
          />
        ) : (
          <div className="flex h-full items-center justify-center">
            <Loader2 className="text-muted-foreground size-5 animate-spin" />
          </div>
        )}
      </div>
      <SaveBoardDialog
        open={dialog === "save" || dialog === "rename"}
        mode={dialog === "rename" ? "rename" : "save"}
        name={name}
        current={draft ? "" : boardRef}
        folders={folders}
        onOpenChange={(o) => !o && setDialog(null)}
        onSave={async (rel, title) => {
          await saveNow();
          const next = draft ? await BoardService.Move(refRef.current, rel) : await BoardService.Rename(refRef.current, rel);
          await moved(next, title);
          toast.success(`Saved to ${next}`);
          setDialog(null);
        }}
      />
      <AddToDocDialog
        open={dialog === "doc"}
        docs={docs}
        onOpenChange={(o) => !o && setDialog(null)}
        onAdd={async (doc, format, confirmed) => {
          const api = apiRef.current;
          if (!api) return null;
          const hash = await saveNow();
          const scene = sceneOf(api);
          const data = format === "png" ? await blobToBase64(await exportPNG(scene, { scale: 2 })) : await exportSVG(scene);
          const res = await BoardService.Embed(refRef.current, doc, format, data, hash, confirmed);
          linksRef.current = (await BoardService.Links(refRef.current)) ?? [];
          return res;
        }}
      />
      <SendBoardDialog
        open={dialog === "send"}
        onOpenChange={(o) => !o && setDialog(null)}
        onSend={async (note, target) => {
          await saveNow();
          return BoardService.Send(refRef.current, note, target);
        }}
      />
    </div>
  );
}

const Canvas = memo(function Canvas({
  initial,
  name,
  theme,
  onApi,
  onChange,
}: {
  initial: Scene;
  name: string;
  theme: "light" | "dark";
  onApi: (api: ExcalidrawImperativeAPI) => void;
  onChange: (
    elements: readonly unknown[],
    appState: { name?: string | null; viewBackgroundColor?: string },
    files: Record<string, unknown>,
  ) => void;
}) {
  const data = useMemo(
    () => ({
      elements: initial.elements as never,
      appState: { ...initial.appState, name, collaborators: new Map() } as never,
      files: initial.files as never,
      scrollToContent: true,
    }),
    [initial],
  );
  return (
    <Excalidraw
      initialData={data}
      excalidrawAPI={onApi}
      onChange={onChange as never}
      theme={theme}
      name={name}
      aiEnabled={false}
      autoFocus
      handleKeyboardGlobally={false}
      UIOptions={{
        canvasActions: {
          loadScene: false,
          export: false,
          saveAsImage: false,
          saveToActiveFile: false,
          toggleTheme: null,
        },
      }}
    >
      <MainMenu>
        <MainMenu.DefaultItems.SearchMenu />
        <MainMenu.DefaultItems.Help />
        <MainMenu.DefaultItems.ClearCanvas />
        <MainMenu.Separator />
        <MainMenu.DefaultItems.ChangeCanvasBackground />
      </MainMenu>
      <WelcomeScreen>
        <WelcomeScreen.Hints.MenuHint />
        <WelcomeScreen.Hints.ToolbarHint />
        <WelcomeScreen.Hints.HelpHint />
        <WelcomeScreen.Center>
          <WelcomeScreen.Center.Heading>Draw here, or ask your agent to draw for you.</WelcomeScreen.Center.Heading>
        </WelcomeScreen.Center>
      </WelcomeScreen>
    </Excalidraw>
  );
});
