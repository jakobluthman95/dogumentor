import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, type MouseEvent } from "react";
import { Browser, Events } from "@wailsio/runtime";
import { toast } from "sonner";
import {
  CircleCheck,
  CircleDot,
  CircleHelp,
  Copy,
  Ellipsis,
  ExternalLink,
  FileText,
  FolderSearch,
  GitCompare,
  History,
  Link2,
  Link2Off,
  RefreshCw,
  ListChecks,
  Loader2,
  MessageSquare,
  PenTool,
  Send,
  SquarePen,
  Wrench,
  X,
} from "lucide-react";
import { SidebarInset, SidebarProvider, SidebarTrigger, useSidebar } from "@/components/ui/sidebar";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Separator } from "@/components/ui/separator";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { FileTree } from "@/components/file-tree";
import { NotionDialog } from "@/components/notion-dialog";
import { ShareActions, type ShareHandle } from "@/components/share-actions";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { HistoryPanel } from "@/components/history-panel";
import { ReviewableProse } from "@/components/reviewable-prose";
import { agentLabel, basename, ReviewPanel } from "@/components/review-panel";
import { PlanView } from "@/components/plan-view";
import { HelpView } from "@/components/help-view";
import { SetupView } from "@/components/setup-view";
import { CodeReviewView } from "@/components/code-review-view";
import { SettingsDialog, type SettingsSection } from "@/components/settings-dialog";
import { ReviewRequests } from "@/components/review-requests";
import { useReviewRequests } from "@/lib/use-review-requests";
import { UpdateButton } from "@/components/update-button";
import { FirstRun } from "@/components/first-run";
import { BoardList } from "@/components/board-list";
import { handleBoardRequest, warmUpWhenIdle } from "@/lib/excalidraw";
import type { Section } from "@/components/activity-rail";
import { useAddRepo } from "@/components/repo-picker";
import { onOpenHelp, openHelp, type HelpTarget } from "@/lib/help";
import {
  BoardService,
  Decision,
  DocsService,
  errorMessage,
  HistoryService,
  Kind,
  NotionService,
  Origin,
  ReviewService,
  SetupService,
  CodeReviewService,
  CheckState,
  type RepoStatus,
  type BoardList as BoardListData,
  type DiffView,
  type Doc,
  type DocFile,
  type Review,
  type Target,
  type Statuses,
  type Version,
} from "@/lib/api";
import { useReview } from "@/lib/use-review";
import { resolveRel } from "@/lib/tree";
import { dateTime, relativeTime } from "@/lib/format";

const MarkdownDiff = lazy(() => import("@/components/diff-editor"));
const WhiteboardView = lazy(() => import("@/components/whiteboard-view"));

type View = "preview" | "notion" | "version";

export default function App() {
  const [files, setFiles] = useState<DocFile[]>([]);
  const [statuses, setStatuses] = useState<Statuses>({ notion: {}, share: {}, errors: [] });
  const [selected, setSelected] = useState<string | null>(null);
  const [doc, setDoc] = useState<Doc | null>(null);
  const [view, setView] = useState<View>("preview");
  const [notionDiff, setNotionDiff] = useState<DiffView | null>(null);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [versions, setVersions] = useState<Version[]>([]);
  const [version, setVersion] = useState<{ v: Version; content: string; html: string } | null>(null);
  const [versionMode, setVersionMode] = useState<"rendered" | "diff">("diff");
  const [notionOpen, setNotionOpen] = useState(false);
  const [reviewMode, setReviewMode] = useState(false);
  const [review, setReview] = useState<Review | null>(null);
  const [plan, setPlan] = useState<Review | null>(null);
  const [screen, setScreen] = useState<
    | { kind: "help"; target: HelpTarget }
    | { kind: "setup" }
    | { kind: "code"; root: string }
    | null
  >(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [firstRun, setFirstRun] = useState(false);
  const [section, setSectionState] = useState<Section>(() => {
    try {
      const v = localStorage.getItem("dgm.section");
      return v === "reviews" || v === "code" || v === "boards" ? v : "docs";
    } catch {
      return "docs";
    }
  });
  const setSection = useCallback((next: Section) => {
    setSectionState(next);
    try {
      localStorage.setItem("dgm.section", next);
    } catch {
      return;
    }
  }, []);
  const [sideTab, setSideTab] = useState<"comments" | "history">("comments");
  const [publishing, setPublishing] = useState({ notion: false, github: false });
  const shareRef = useRef<ShareHandle>(null);
  const [repos, setRepos] = useState<RepoStatus[]>([]);
  const [settingsSection, setSettingsSection] = useState<SettingsSection | undefined>(undefined);
  const { data: requests } = useReviewRequests();
  const [suggestedRepos, setSuggestedRepos] = useState<string[]>([]);
  const loadRepos = useCallback(() => {
    CodeReviewService.Repos().then((r) => setRepos(r ?? []));
    CodeReviewService.Suggested().then((r) => setSuggestedRepos(r ?? []));
  }, []);
  const addRepo = useAddRepo(loadRepos);
  const [setupProblems, setSetupProblems] = useState(0);
  const [pending, setPending] = useState<Review[]>([]);
  const [plans, setPlans] = useState<Review[]>([]);
  const [targets, setTargets] = useState<Target[]>([]);
  const [sinceReview, setSinceReview] = useState<{ html: string; when: string } | null>(null);
  const [board, setBoard] = useState<string | null>(null);
  const [boardKey, setBoardKey] = useState(0);
  const [boards, setBoards] = useState<BoardListData>({ boards: [], drafts: [] });
  const loadBoards = useCallback(() => BoardService.List().then((b) => b && setBoards(b)), []);
  const openBoard = useCallback((ref: string) => {
    setBoard(ref);
    setBoardKey((k) => k + 1);
    setSelected(null);
    setPlan(null);
    setScreen(null);
  }, []);
  const newBoard = useCallback(async () => {
    try {
      const f = await BoardService.New();
      await loadBoards();
      openBoard(f.ref);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }, [loadBoards, openBoard]);
  const rv = useReview(review);
  const selectedRef = useRef(selected);
  selectedRef.current = selected;
  const boardRef = useRef(board);
  boardRef.current = board;
  const openIds = useRef({ review: review?.id, plan: plan?.id });
  openIds.current = { review: review?.id, plan: plan?.id };

  const loadFiles = useCallback(() => DocsService.Files().then((f) => setFiles(f ?? [])), []);
  const loadStatuses = useCallback(() => DocsService.Statuses().then(setStatuses), []);
  const loadDoc = useCallback(async (rel: string) => {
    try {
      setDoc(await DocsService.Read(rel));
    } catch (err) {
      setDoc(null);
      toast.error(errorMessage(err));
    }
  }, []);
  const loadReviews = useCallback(() => {
    ReviewService.Pending().then((p) => setPending((p ?? []).filter((r): r is Review => !!r)));
    ReviewService.Recent().then((p) => setPlans((p ?? []).filter((r): r is Review => !!r)));
  }, []);
  const openPlan = useCallback((id: string) => {
    ReviewService.Get(id)
      .then((r) => {
        if (!r) return;
        setPlan(r);
        setSelected(null);
        setScreen(null);
        setBoard(null);
      })
      .catch((err) => toast.error(errorMessage(err)));
  }, []);
  const loadVersions = useCallback(
    (rel: string) => HistoryService.List(rel).then((v) => setVersions(v ?? [])).catch(() => setVersions([])),
    [],
  );

  useEffect(() => {
    loadFiles();
    loadStatuses();
    loadReviews();
    loadRepos();
    loadBoards();
    const offWarm = warmUpWhenIdle();
    SetupService.Checks().then((c) => {
      setSetupProblems((c ?? []).filter((x) => x.state === CheckState.CheckProblem).length);
      const ok = (name: string) => (c ?? []).some((x) => x.name === name && x.state === CheckState.CheckOK);
      setPublishing({ notion: ok("notion"), github: ok("github") });
    });
    SetupService.NeedsSetup().then((n) => n && setFirstRun(true));
    const offHelp = onOpenHelp((target) => setScreen({ kind: "help", target }));
    DocsService.HighlightCSS().then((css) => {
      const style = document.createElement("style");
      style.textContent = css;
      document.head.appendChild(style);
    });
    const offs = [
      Events.On("docs:tree", () => {
        loadFiles();
        loadBoards();
      }),
      Events.On("boards:changed", () => loadBoards()),
      Events.On("boards:request", (ev) => {
        const { id, request } = JSON.parse(ev.data as string);
        void handleBoardRequest(id, request).finally(() => loadBoards());
      }),
      Events.On("status:changed", () => loadStatuses()),
      Events.On("review:changed", async (ev) => {
        const id = ev.data as string;
        loadReviews();
        const r = await ReviewService.Get(id).catch(() => null);
        if (!r) return;
        if (id === openIds.current.plan) setPlan(r);
        if (id === openIds.current.review) {
          if (r.decision === Decision.Open) setReview(r);
          else {
            setReview(null);
            setReviewMode(false);
            if (r.decision === Decision.Dismissed) toast.info(`${agentLabel(r)} stopped waiting for this review`);
          }
        }
        if (r.kind === Kind.Code) loadRepos();
        if (r.decision !== Decision.Open || r.origin !== Origin.FromAgent) return;
        if (r.kind === Kind.Code && r.repo) {
          setPlan(null);
          setSelected(null);
          setSection("code");
          setScreen({ kind: "code", root: r.repo });
        } else if (r.kind === Kind.Plan) {
          setPlan(r);
          setSelected(null);
          setSection("reviews");
        } else if (r.rel) {
          setPlan(null);
          setSelected(r.rel);
          setSection("reviews");
        }
      }),
      Events.On("app:open", (ev) => {
        const { kind, ref } = JSON.parse(ev.data as string) as { kind: "doc" | "board"; ref: string };
        setSettingsOpen(false);
        setScreen(null);
        setPlan(null);
        if (kind === "board") {
          setSection("boards");
          setSelected(null);
          void loadBoards();
          if (boardRef.current !== ref) openBoard(ref);
        } else {
          setSection("docs");
          loadFiles();
          setSelected(ref);
        }
      }),
      Events.On("docs:changed", (ev) => {
        const rel = ev.data as string;
        if (rel === selectedRef.current) {
          loadDoc(rel);
          loadVersions(rel);
        }
      }),
    ];
    return () => {
      offs.forEach((off) => off());
      offHelp();
      offWarm();
    };
  }, [loadFiles, loadStatuses, loadDoc, loadVersions, loadReviews, loadBoards, openBoard, setSection]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!e.metaKey || e.altKey || e.ctrlKey || e.shiftKey) return;
      const next = ({ "1": "docs", "2": "reviews", "3": "code", "4": "boards" } as const)[e.key as "1" | "2" | "3" | "4"];
      if (!next) return;
      e.preventDefault();
      setSection(next);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [setSection]);

  useEffect(() => {
    setView("preview");
    setVersion(null);
    setNotionDiff(null);
    setReviewMode(false);
    setReview(null);
    setSinceReview(null);
    if (!selected) {
      setDoc(null);
      return;
    }
    setPlan(null);
    setScreen(null);
    setBoard(null);
    loadDoc(selected);
    loadVersions(selected);
    ReviewService.Active(selected).then((r) => {
      if (selectedRef.current !== selected || !r) return;
      setReview(r);
      if (r.origin === Origin.FromAgent) setReviewMode(true);
    });
    ReviewService.LastSent(selected).then(async (r) => {
      if (selectedRef.current !== selected || !r) return;
      const html = await DocsService.RenderMarkdown(selected, r.content).catch(() => "");
      if (html && selectedRef.current === selected) setSinceReview({ html, when: r.decided ?? r.created });
    });
  }, [selected, loadDoc, loadVersions]);

  async function toggleReview() {
    if (reviewMode) {
      setReviewMode(false);
      return;
    }
    if (!selected) return;
    try {
      const r = review ?? (await ReviewService.Start(selected));
      setReview(r);
      setView("preview");
      setSideTab("comments");
      setReviewMode(true);
      ReviewService.Targets().then((t) => setTargets(t ?? []));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function submitReview(decision: Decision, mode: string, target: string) {
    if (!review) return;
    const done = await rv.submit(decision, mode, target);
    if (!done) return;
    const who = agentLabel(review);
    if (review.origin === Origin.FromApp) {
      const where = targets.find((t) => t.id === target);
      if (done.note) toast.info(done.note);
      else toast.success(`Review sent to ${where?.label ?? "any agent"}. It arrives ${where?.delivery ?? "when an agent next checks for reviews"}.`);
    } else if (decision === Decision.Changes) toast.success(`Sent your comments to ${who}`);
    else if (decision === Decision.Approved) toast.success(`Told ${who} it looks good`);
    setReview(null);
    setReviewMode(false);
  }

  async function discardReview() {
    if (!review) return;
    try {
      await ReviewService.Discard(review.id);
      setReview(null);
      setReviewMode(false);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  const page = selected ? statuses.notion?.[selected] : undefined;
  const shared = selected ? statuses.share?.[selected] : undefined;

  useEffect(() => {
    if (view !== "notion" || !selected) return;
    NotionService.Diff(selected)
      .then(setNotionDiff)
      .catch((err) => {
        toast.error(errorMessage(err));
        setView("preview");
      });
  }, [view, selected, doc?.raw]);

  async function selectVersion(v: Version) {
    if (!selected) return;
    try {
      const content = await HistoryService.Get(selected, v.id);
      const html = await DocsService.RenderMarkdown(selected, content);
      setVersion({ v, content, html });
      setView("version");
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  function onDocClick(e: MouseEvent<HTMLDivElement>) {
    const a = (e.target as HTMLElement).closest("a");
    if (!a) return;
    const href = a.getAttribute("href") ?? "";
    e.preventDefault();
    if (href.startsWith("#")) {
      document.getElementById(decodeURIComponent(href.slice(1)))?.scrollIntoView({ behavior: "smooth" });
      return;
    }
    if (/^[a-z][a-z0-9+.-]*:/i.test(href)) {
      Browser.OpenURL(href);
      return;
    }
    if (selected) {
      const target = resolveRel(selected, href.split("#")[0]);
      if (files.some((f) => f.rel === target)) setSelected(target);
      else toast.error(`No doc at ${target}`);
    }
  }

  const folders = useMemo(() => {
    const set = new Set<string>();
    for (const f of files) {
      const i = f.rel.lastIndexOf("/");
      if (i > 0) set.add(f.rel.slice(0, i));
    }
    for (const b of boards.boards ?? []) {
      const i = b.ref.lastIndexOf("/");
      if (i > 0) set.add(b.ref.slice(0, i));
    }
    return [...set].sort();
  }, [files, boards.boards]);

  const showNotion = publishing.notion || !!page;
  const showShare = publishing.github || !!shared;

  return (
    <SidebarProvider className="h-svh overflow-hidden" style={{ "--sidebar-width": "19.5rem" } as React.CSSProperties}>
      <FileTree
        files={files}
        statuses={statuses}
        selected={selected}
        onSelect={setSelected}
        pending={pending}
        recent={plans}
        activePlan={plan?.id ?? null}
        onSelectPlan={openPlan}
        page={settingsOpen ? "settings" : screen?.kind === "code" ? null : (screen?.kind ?? null)}
        setupProblems={setupProblems}
        onOpenPage={(kind) =>
          kind === "settings"
            ? setSettingsOpen(true)
            : setScreen(kind === "help" ? { kind, target: { topic: "app" } } : { kind })
        }
        section={section}
        onSection={(next) => {
          setSection(next);
          if (screen && screen.kind !== "code") setScreen(null);
        }}
        repos={repos}
        suggestedRepos={suggestedRepos}
        activeRepo={screen?.kind === "code" ? screen.root : null}
        onSelectRepo={(root) => {
          setPlan(null);
          setSelected(null);
          setScreen({ kind: "code", root });
        }}
        onAddRepo={addRepo.start}
        onAddSuggested={(p) => addRepo.add([p])}
        boards={<BoardList list={boards} selected={board} onSelect={openBoard} onNew={newBoard} />}
        requestCount={(requests?.requests ?? []).filter((r) => !r.imported).length}
        reviewRequests={
          <ReviewRequests
            activeRoot={screen?.kind === "code" ? screen.root : null}
            onOpen={(root) => {
              setPlan(null);
              setSelected(null);
              setBoard(null);
              setSection("code");
              setScreen({ kind: "code", root });
            }}
            onOpenSettings={() => {
              setSettingsSection("requests");
              setSettingsOpen(true);
            }}
          />
        }
      />
      {addRepo.dialog}
      <SettingsDialog
        open={settingsOpen}
        initialSection={settingsSection}
        onOpenChange={(o) => {
          setSettingsOpen(o);
          if (!o) setSettingsSection(undefined);
        }}
        onReposChanged={loadRepos}
        onRunSetup={() => {
          setSettingsOpen(false);
          setFirstRun(true);
        }}
      />
      {firstRun && (
        <FirstRun
          onDone={() => {
            setFirstRun(false);
            loadRepos();
            SetupService.Checks().then((c) =>
              setSetupProblems((c ?? []).filter((x) => x.state === CheckState.CheckProblem).length),
            );
          }}
        />
      )}
      <SidebarInset className="min-w-0">
        <header className="drag-region @container/header relative flex h-12 shrink-0 items-center gap-2 border-b px-3">
          <WindowControlsSpace />
          <SidebarTrigger className="no-drag" />
          <Separator orientation="vertical" className="mr-1 data-[orientation=vertical]:h-4" />
          {screen ? (
            <>
              <span className="text-sm font-medium">
                {screen.kind === "help"
                  ? "Help"
                  : screen.kind === "setup"
                    ? "Setup"
                    : "Code review"}
              </span>
              <div className="no-drag ml-auto">
                <IconButton label="Close" onClick={() => setScreen(null)}>
                  <X />
                </IconButton>
              </div>
            </>
          ) : plan ? (
            <>
              <ListChecks className="text-muted-foreground size-4 shrink-0" />
              <span className="truncate text-sm font-medium">{plan.title}</span>
              {plan.cwd && <span className="text-muted-foreground truncate text-sm">{basename(plan.cwd)}</span>}
              <div className="no-drag ml-auto">
                <IconButton label="Close plan" onClick={() => setPlan(null)}>
                  <X />
                </IconButton>
              </div>
            </>
          ) : board ? (
            <>
              <PenTool className="text-muted-foreground size-4 shrink-0" />
              <span className="text-sm font-medium">Whiteboard</span>
              <div className="no-drag ml-auto">
                <IconButton label="Close board" onClick={() => setBoard(null)}>
                  <X />
                </IconButton>
              </div>
            </>
          ) : doc ? (
            <>
              <span className="text-muted-foreground min-w-0 truncate text-sm" title={doc.rel}>
                {doc.rel}
              </span>
              <NotionBadge state={page?.state} />
              <div className="no-drag ml-auto flex shrink-0 items-center gap-1">
                <Button variant={reviewMode ? "secondary" : "outline"} size="sm" onClick={toggleReview}>
                  <MessageSquare />
                  {reviewMode ? "Reviewing" : "Review"}
                  {!reviewMode && review && review.comments && review.comments.length > 0 && (
                    <Badge variant="secondary" className="ml-0.5 h-4 px-1.5">
                      {review.comments.length}
                    </Badge>
                  )}
                </Button>
                {page && (
                  <Tabs
                    className="hidden @3xl/header:flex"
                    value={view === "version" || reviewMode ? "" : view}
                    onValueChange={(v) => {
                      setReviewMode(false);
                      setView(v as View);
                    }}
                  >
                    <TabsList>
                      <TabsTrigger value="preview">Preview</TabsTrigger>
                      <TabsTrigger value="notion">Notion diff</TabsTrigger>
                    </TabsList>
                  </Tabs>
                )}
                {(showNotion || showShare) && (
                  <Separator orientation="vertical" className="mx-1 hidden data-[orientation=vertical]:h-4 @4xl/header:block" />
                )}
                {showNotion && (
                  <Button
                    variant={page ? "outline" : "default"}
                    size="sm"
                    className="hidden @4xl/header:inline-flex"
                    onClick={() => setNotionOpen(true)}
                  >
                    <Send />
                    {page ? "Push" : "Publish"}
                  </Button>
                )}
                {showShare && (
                  <ShareActions ref={shareRef} rel={doc.rel} entry={shared} buttonsClassName="hidden @4xl/header:flex" />
                )}
                <IconButton
                  label="History"
                  active={reviewMode ? sideTab === "history" : historyOpen}
                  onClick={() => {
                    if (reviewMode) setSideTab((t) => (t === "history" ? "comments" : "history"));
                    else setHistoryOpen((o) => !o);
                  }}
                >
                  <History />
                </IconButton>
                <MoreMenu
                  rel={doc.rel}
                  notionUrl={page?.url}
                  hasPage={!!page}
                  shared={!!shared}
                  showNotion={showNotion}
                  showShare={showShare}
                  onPreview={() => {
                    setReviewMode(false);
                    setView("preview");
                  }}
                  onNotionDiff={() => {
                    setReviewMode(false);
                    setView("notion");
                  }}
                  onPublish={() => setNotionOpen(true)}
                  share={shareRef}
                />
              </div>
            </>
          ) : (
            <span className="text-muted-foreground mr-auto text-sm">Dogumentor</span>
          )}
          <UpdateButton />
        </header>

        {screen?.kind === "help" ? (
          <HelpView target={screen.target} onNavigate={(target) => setScreen({ kind: "help", target })} />
        ) : screen?.kind === "code" ? (
          <CodeReviewView key={screen.root} root={screen.root} />
        ) : screen?.kind === "setup" ? (
          <SetupView
            onChecks={(c) => setSetupProblems(c.filter((x) => x.state === CheckState.CheckProblem).length)}
          />
        ) : plan ? (
          <PlanView key={plan.id} plan={plan} />
        ) : board ? (
          <Suspense fallback={<Spinner />}>
            <WhiteboardView
              key={boardKey}
              boardRef={board}
              docs={files}
              folders={folders}
              onRefChange={(ref) => {
                loadBoards();
                setBoard(ref);
              }}
              onClosed={() => {
                loadBoards();
                setBoard(null);
              }}
            />
          </Suspense>
        ) : !doc && section === "boards" ? (
          <Empty className="flex-1">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <PenTool />
              </EmptyMedia>
              <EmptyTitle>No board open</EmptyTitle>
              <EmptyDescription>
                Pick a board in the sidebar or start a new one. Your agent can draw on boards too, from Mermaid or shapes.
              </EmptyDescription>
            </EmptyHeader>
            <EmptyContent>
              <Button size="sm" onClick={newBoard}>
                <PenTool />
                New whiteboard
              </Button>
            </EmptyContent>
          </Empty>
        ) : !doc ? (
          <Empty className="flex-1">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <FileText />
              </EmptyMedia>
              <EmptyTitle>No doc open</EmptyTitle>
              <EmptyDescription>
                Pick a doc in the sidebar. New here? Check your setup and connect your coding agent, or read how Dogumentor works.
              </EmptyDescription>
            </EmptyHeader>
            <EmptyContent>
              <div className="flex gap-2">
                <Button size="sm" onClick={() => setScreen({ kind: "setup" })}>
                  <Wrench />
                  Setup
                </Button>
                <Button size="sm" variant="outline" onClick={() => setScreen({ kind: "help", target: { topic: "app" } })}>
                  <CircleHelp />
                  How Dogumentor works
                </Button>
              </div>
            </EmptyContent>
          </Empty>
        ) : (
          <ResizablePanelGroup orientation="horizontal" className="min-h-0 flex-1">
            <ResizablePanel id="content" minSize="40" className="flex min-w-0 flex-col">
              {view === "preview" && (
                <ReviewableProse
                  html={doc.html}
                  onClick={onDocClick}
                  reviewing={reviewMode}
                  comments={reviewMode ? rv.comments : []}
                  activeId={rv.activeId}
                  onAdd={rv.add}
                  reviewId={review?.id}
                  onSelectComment={rv.setActiveId}
                  onMissing={rv.onMissing}
                  baseline={sinceReview && sinceReview.html !== doc.html ? sinceReview.html : undefined}
                  baselineLabel={sinceReview ? `your review ${relativeTime(sinceReview.when)}` : undefined}
                />
              )}
              {view === "notion" &&
                (notionDiff ? (
                  <Suspense fallback={<Spinner />}>
                    <MarkdownDiff
                      original={notionDiff.old}
                      modified={notionDiff.new}
                      originalLabel="Notion (last push)"
                      modifiedLabel="Local"
                      note={notionDiff.note}
                    />
                  </Suspense>
                ) : (
                  <Spinner />
                ))}
              {view === "version" && version && (
                <div className="flex min-h-0 flex-1 flex-col">
                  <div className="flex items-center gap-2 border-b px-4 py-2 text-sm">
                    <span>
                      Version from <span className="font-medium">{dateTime(version.v.time)}</span>
                    </span>
                    <ToggleGroup
                      type="single"
                      size="sm"
                      variant="outline"
                      className="ml-auto"
                      value={versionMode}
                      onValueChange={(v) => v && setVersionMode(v as "rendered" | "diff")}
                    >
                      <ToggleGroupItem value="diff">Compare with current</ToggleGroupItem>
                      <ToggleGroupItem value="rendered">Rendered</ToggleGroupItem>
                    </ToggleGroup>
                    {reviewMode ? (
                      <Button size="sm" variant="outline" onClick={() => setView("preview")}>
                        Back to review
                      </Button>
                    ) : (
                      <IconButton label="Close version" onClick={() => setView("preview")}>
                        <X />
                      </IconButton>
                    )}
                  </div>
                  {versionMode === "rendered" ? (
                    <ReviewableProse html={version.html} onClick={onDocClick} />
                  ) : (
                    <Suspense fallback={<Spinner />}>
                      <MarkdownDiff
                        original={version.content}
                        modified={doc.raw}
                        originalLabel={dateTime(version.v.time)}
                        modifiedLabel="Current"
                      />
                    </Suspense>
                  )}
                </div>
              )}
            </ResizablePanel>
            {reviewMode && review ? (
              <>
                <ResizableHandle />
                <ResizablePanel id="review" defaultSize="30" minSize="22" maxSize="45" className="flex min-w-0 flex-col">
                  <Tabs value={sideTab} onValueChange={(v) => setSideTab(v as "comments" | "history")} className="shrink-0 border-b px-3 py-2">
                    <TabsList className="w-full">
                      <TabsTrigger value="comments">
                        Comments{rv.comments.length > 0 ? ` (${rv.comments.length})` : ""}
                      </TabsTrigger>
                      <TabsTrigger value="history">History</TabsTrigger>
                    </TabsList>
                  </Tabs>
                  <div className="min-h-0 min-w-0 flex-1">
                    {sideTab === "history" ? (
                      <HistoryPanel
                        bare
                        versions={versions}
                        selected={view === "version" ? (version?.v.id ?? null) : null}
                        onSelect={selectVersion}
                      />
                    ) : (
                      <ReviewPanel
                        review={review}
                        comments={rv.comments}
                        note={rv.note}
                        missing={rv.missing}
                        activeId={rv.activeId}
                        targets={targets}
                        busy={rv.busy}
                        onSelect={rv.setActiveId}
                        onChange={rv.change}
                        onSubmit={submitReview}
                        onDiscard={discardReview}
                        onCopy={rv.copy}
                        onClose={() => setReviewMode(false)}
                      />
                    )}
                  </div>
                </ResizablePanel>
              </>
            ) : historyOpen && (
              <>
                <ResizableHandle />
                <ResizablePanel id="history" defaultSize="24" minSize="16" maxSize="40">
                  <HistoryPanel
                    versions={versions}
                    selected={view === "version" ? (version?.v.id ?? null) : null}
                    onSelect={selectVersion}
                  />
                </ResizablePanel>
              </>
            )}
          </ResizablePanelGroup>
        )}
      </SidebarInset>
      {doc && <NotionDialog rel={doc.rel} page={page} open={notionOpen} onOpenChange={setNotionOpen} />}
    </SidebarProvider>
  );
}

function NotionBadge({ state }: { state?: string }) {
  if (!state) return null;
  return state === "synced" ? (
    <Badge variant="secondary" className="shrink-0">
      <CircleCheck className="text-success" />
      Synced
    </Badge>
  ) : (
    <Badge variant="secondary" className="shrink-0">
      <CircleDot className="text-warning" />
      Changed since push
    </Badge>
  );
}

function IconButton({
  label,
  active,
  onClick,
  children,
}: {
  label: string;
  active?: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button variant={active ? "secondary" : "ghost"} size="icon-sm" onClick={onClick} aria-label={label}>
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}

function MoreMenu({
  rel,
  notionUrl,
  hasPage,
  shared,
  showNotion,
  showShare,
  onPreview,
  onNotionDiff,
  onPublish,
  share,
}: {
  rel: string;
  notionUrl?: string;
  hasPage: boolean;
  shared: boolean;
  showNotion: boolean;
  showShare: boolean;
  onPreview: () => void;
  onNotionDiff: () => void;
  onPublish: () => void;
  share: React.RefObject<ShareHandle | null>;
}) {
  const run = (fn: () => Promise<unknown>) => fn().catch((err) => toast.error(errorMessage(err)));
  return (
    <DropdownMenu>
      <Tooltip>
        <TooltipTrigger asChild>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon-sm" aria-label="More">
              <Ellipsis />
            </Button>
          </DropdownMenuTrigger>
        </TooltipTrigger>
        <TooltipContent>More</TooltipContent>
      </Tooltip>
      <DropdownMenuContent align="end">
        {hasPage && (
          <>
            <DropdownMenuItem onSelect={onPreview}>
              <FileText />
              Preview
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={onNotionDiff}>
              <GitCompare />
              Notion diff
            </DropdownMenuItem>
          </>
        )}
        {showNotion && (
          <DropdownMenuItem onSelect={onPublish}>
            <Send />
            {hasPage ? "Push to Notion…" : "Publish to Notion…"}
          </DropdownMenuItem>
        )}
        {showShare &&
          (shared ? (
            <>
              <DropdownMenuItem onSelect={() => share.current?.copy()}>
                <Copy />
                Copy share link
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => share.current?.share()}>
                <RefreshCw />
                Update shared link…
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => share.current?.unshare()}>
                <Link2Off />
                Stop sharing…
              </DropdownMenuItem>
            </>
          ) : (
            <DropdownMenuItem onSelect={() => share.current?.share()}>
              <Link2 />
              Share by link…
            </DropdownMenuItem>
          ))}
        {!showNotion && !showShare && (
          <DropdownMenuItem onSelect={() => openHelp("notion", "connecting-notion")}>
            <Send />
            Set up publishing…
          </DropdownMenuItem>
        )}
        <DropdownMenuSeparator />
        {notionUrl && (
          <DropdownMenuItem onSelect={() => run(() => Browser.OpenURL(notionUrl))}>
            <ExternalLink />
            Open in Notion
          </DropdownMenuItem>
        )}
        <DropdownMenuItem onSelect={() => run(() => DocsService.OpenInEditor(rel))}>
          <SquarePen />
          Open in editor
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => run(() => DocsService.Reveal(rel))}>
          <FolderSearch />
          Reveal in Finder
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function Spinner() {
  return (
    <div className="text-muted-foreground flex flex-1 items-center justify-center">
      <Loader2 className="animate-spin" />
    </div>
  );
}

/** Leaves room for the macOS window controls when the sidebar, which usually sits under them, is closed. */
function WindowControlsSpace() {
  const { open } = useSidebar();
  return open ? null : <div className="w-[72px] shrink-0" />;
}
