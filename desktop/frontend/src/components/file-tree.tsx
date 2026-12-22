import { useMemo, useState } from "react";
import {
  ChevronRight,
  CircleCheck,
  CircleDot,
  CircleSlash,
  FileText,
  Folder,
  FolderOpen,
  Link2,
  ListChecks,
  MessageSquare,
  Plus,
  FolderGit2,
} from "lucide-react";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupAction,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInput,
  SidebarMenu,
  SidebarMenuAction,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  SidebarRail,
} from "@/components/ui/sidebar";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Decision, type DocFile, type RepoStatus, type Review, type Statuses } from "@/lib/api";
import { buildTree, type TreeNode } from "@/lib/tree";
import { relativeTime } from "@/lib/format";
import { ActivityRail, sections, type Section } from "@/components/activity-rail";
import { groupReviews, type ReviewGroup } from "@/lib/review-groups";

type Props = {
  files: DocFile[];
  statuses: Statuses;
  selected: string | null;
  onSelect: (rel: string) => void;
  pending: Review[];
  recent: Review[];
  activePlan: string | null;
  onSelectPlan: (id: string) => void;
  page: "help" | "setup" | "settings" | null;
  setupProblems: number;
  onOpenPage: (page: "help" | "setup" | "settings") => void;
  repos: RepoStatus[];
  suggestedRepos: string[];
  activeRepo: string | null;
  onSelectRepo: (path: string) => void;
  onAddRepo: () => void;
  onAddSuggested: (path: string) => void;
  section: Section;
  onSection: (s: Section) => void;
  boards?: React.ReactNode;
  reviewRequests?: React.ReactNode;
  requestCount?: number;
};

export function FileTree({
  files,
  statuses,
  selected,
  onSelect,
  pending,
  recent,
  activePlan,
  onSelectPlan,
  page,
  setupProblems,
  onOpenPage,
  repos,
  suggestedRepos,
  activeRepo,
  onSelectRepo,
  onAddRepo,
  onAddSuggested,
  section,
  onSection,
  boards,
  reviewRequests,
  requestCount = 0,
}: Props) {
  const [filter, setFilter] = useState("");
  const visible = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return q ? files.filter((f) => f.rel.toLowerCase().includes(q)) : files;
  }, [files, filter]);
  const tree = useMemo(() => buildTree(visible), [visible]);
  const notionCount = Object.keys(statuses.notion ?? {}).length;
  const shareCount = Object.keys(statuses.share ?? {}).length;
  const waitingIds = useMemo(() => new Set(pending.map((r) => r.id)), [pending]);
  const waitingReviews = pending.filter((r) => r.kind === "plan" || (r.kind === "doc" && r.rel)).length;
  const groups = useMemo(() => {
    const seen = new Set(recent.map((r) => r.id));
    const extra = pending.filter((r) => !seen.has(r.id) && (r.kind === "plan" || (r.kind === "doc" && r.rel)));
    return groupReviews([...recent, ...extra]);
  }, [recent, pending]);
  const openGroups = groups.filter((g) => g.state === "open");
  const approvedGroups = groups.filter((g) => g.state === "approved").slice(0, 20);
  const dismissedGroups = groups.filter((g) => g.state === "dismissed").slice(0, 20);
  const groupProps = { waitingIds, selected, activePlan, onSelect, onSelectPlan };
  const waitingCode = repos.filter((r) => r.waiting).length;
  const current = sections.find((s) => s.id === section)!;

  return (
    <Sidebar collapsible="offcanvas">
      <div className="flex h-full min-h-0">
        <ActivityRail
          section={section}
          onSection={onSection}
          badges={{ reviews: waitingReviews, code: waitingCode + requestCount }}
          badgeNotes={{
            code: [
              requestCount > 0 && `${requestCount} ${requestCount === 1 ? "review request" : "review requests"} not opened yet`,
              waitingCode > 0 && `${waitingCode} ${waitingCode === 1 ? "project" : "projects"} where an agent is waiting for you`,
            ].filter((x) => x !== false),
          }}
          page={page}
          setupProblems={setupProblems}
          onOpenPage={onOpenPage}
        />
        <div className="flex min-w-0 flex-1 flex-col">
      <SidebarHeader className="drag-region gap-2 pt-12">
        <div className="grid gap-0.5 px-2">
          <span className="text-muted-foreground text-xs font-semibold tracking-wide uppercase">{current.label}</span>
          {current.hint && <span className="text-muted-foreground text-xs">{current.hint}</span>}
        </div>
        {section === "docs" && (
          <SidebarInput
            className="no-drag"
            placeholder="Filter docs…"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
        )}
      </SidebarHeader>
      <SidebarContent>
        {section === "boards" && boards}
        {section === "reviews" && groups.length === 0 && (
          <p className="text-muted-foreground px-4 py-2 text-xs">
            Nothing to review. Plans and docs your agents send show up here, and so do reviews you start.
          </p>
        )}
        {section === "reviews" && openGroups.length > 0 && (
          <ReviewGroupList label="Open" groups={openGroups} {...groupProps} />
        )}
        {section === "reviews" && approvedGroups.length > 0 && (
          <ReviewGroupList label="Approved" groups={approvedGroups} {...groupProps} />
        )}
        {section === "reviews" && dismissedGroups.length > 0 && (
          <Collapsible className="group/dismissed">
            <SidebarGroup>
              <CollapsibleTrigger asChild>
                <SidebarGroupLabel className="hover:text-sidebar-foreground cursor-pointer gap-1">
                  <ChevronRight className="transition-transform group-data-[state=open]/dismissed:rotate-90" />
                  Dismissed ({dismissedGroups.length})
                </SidebarGroupLabel>
              </CollapsibleTrigger>
              <CollapsibleContent>
                <ReviewGroupList groups={dismissedGroups} {...groupProps} bare />
              </CollapsibleContent>
            </SidebarGroup>
          </Collapsible>
        )}
        {section === "code" && reviewRequests}
        {section === "code" && (
        <SidebarGroup>
          <SidebarGroupLabel>Projects</SidebarGroupLabel>
          <SidebarGroupAction title="Add a project" onClick={onAddRepo}>
            <Plus />
            <span className="sr-only">Add a project</span>
          </SidebarGroupAction>
          <SidebarGroupContent>
            <SidebarMenu>
              {repos.map((r) => (
                <SidebarMenuItem key={r.path}>
                  <SidebarMenuButton
                    isActive={activeRepo === r.path}
                    onClick={() => onSelectRepo(r.path)}
                    title={`${r.path}${r.folder ? "\nPlain folder (not a git repo)" : r.branch ? `\nGit repo: ${r.branch} → ${r.base}` : "\nGit repo"}`}
                    className={r.error ? "opacity-50" : ""}
                  >
                    {r.folder ? <Folder /> : <FolderGit2 />}
                    <span className="truncate">{r.name}</span>
                    <span className="text-muted-foreground ml-auto flex shrink-0 items-center gap-1.5 text-xs">
                      {r.error ? r.error : r.changed > 0 ? r.changed : null}
                      {r.waiting && <WaitingDot />}
                    </span>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              ))}
              {repos.length === 0 && (
                <>
                  <SidebarMenuItem>
                    <SidebarMenuButton onClick={onAddRepo} className="text-muted-foreground">
                      <Plus />
                      <span>Add a project</span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                  <p className="text-muted-foreground px-2 py-1 text-xs">
                    A git repo or a plain folder. Projects also show up here when an agent sends its changes for review.
                  </p>
                </>
              )}
              {suggestedRepos.length > 0 && (
                <Collapsible className="group/sugg">
                  <CollapsibleTrigger asChild>
                    <SidebarMenuButton className="text-muted-foreground text-xs">
                      <ChevronRight className="transition-transform group-data-[state=open]/sugg:rotate-90" />
                      <span>Suggested ({suggestedRepos.length})</span>
                    </SidebarMenuButton>
                  </CollapsibleTrigger>
                  <CollapsibleContent>
                    <SidebarMenuSub className="mr-0 pr-0">
                      {suggestedRepos.map((p) => (
                        <SidebarMenuItem key={p}>
                          <SidebarMenuButton onClick={() => onAddSuggested(p)} title={`Add ${p}`}>
                            <Plus />
                            <span className="truncate">{p.split("/").pop()}</span>
                          </SidebarMenuButton>
                        </SidebarMenuItem>
                      ))}
                    </SidebarMenuSub>
                  </CollapsibleContent>
                </Collapsible>
              )}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        )}
        {section === "docs" && (
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              {tree.map((node) => (
                <TreeItem
                  key={node.path}
                  node={node}
                  statuses={statuses}
                  selected={selected}
                  onSelect={onSelect}
                  forceOpen={filter.trim() !== ""}
                />
              ))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
        )}
      </SidebarContent>
      {section === "docs" && (
        <SidebarFooter className="px-2 pb-3">
          <p className="text-muted-foreground px-2 text-xs">
            {files.length} docs · {notionCount} in Notion · {shareCount} shared
          </p>
        </SidebarFooter>
      )}
        </div>
      </div>
      <SidebarRail />
    </Sidebar>
  );
}

type ItemProps = {
  node: TreeNode;
  statuses: Statuses;
  selected: string | null;
  onSelect: (rel: string) => void;
  forceOpen: boolean;
};

function TreeItem({ node, statuses, selected, onSelect, forceOpen }: ItemProps) {
  if (!node.children) {
    return (
      <SidebarMenuItem>
        <SidebarMenuButton
          isActive={selected === node.path}
          onClick={() => onSelect(node.path)}
          title={node.path}
        >
          <FileText />
          <span className="truncate">{node.name.replace(/\.(md|markdown)$/i, "")}</span>
          <StatusIcons rel={node.path} statuses={statuses} />
        </SidebarMenuButton>
      </SidebarMenuItem>
    );
  }
  const containsSelected = !!selected && selected.startsWith(node.path + "/");
  return (
    <SidebarMenuItem>
      <Collapsible
        className="group/collapsible [&[data-state=open]>button>svg:first-child]:rotate-90"
        defaultOpen={containsSelected}
        open={forceOpen || undefined}
      >
        <CollapsibleTrigger asChild>
          <SidebarMenuButton>
            <ChevronRight className="transition-transform" />
            <Folder className="group-data-[state=open]/collapsible:hidden" />
            <FolderOpen className="hidden group-data-[state=open]/collapsible:block" />
            <span className="truncate">{node.name}</span>
          </SidebarMenuButton>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub className="mr-0 pr-0">
            {node.children.map((child) => (
              <TreeItem
                key={child.path}
                node={child}
                statuses={statuses}
                selected={selected}
                onSelect={onSelect}
                forceOpen={forceOpen}
              />
            ))}
          </SidebarMenuSub>
        </CollapsibleContent>
      </Collapsible>
    </SidebarMenuItem>
  );
}

function StatusIcons({ rel, statuses }: { rel: string; statuses: Statuses }) {
  const notion = statuses.notion?.[rel];
  const shared = statuses.share?.[rel];
  if (!notion && !shared) return null;
  return (
    <span className="ml-auto flex shrink-0 items-center gap-1">
      {shared && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Link2 className={shared.changed ? "text-warning" : "text-muted-foreground"} />
          </TooltipTrigger>
          <TooltipContent side="right">
            {shared.changed ? "Shared link is out of date" : "Shared by secret link"}
            {shared.sharedAt && ` · ${relativeTime(shared.sharedAt)}`}
          </TooltipContent>
        </Tooltip>
      )}
      {notion && (
        <Tooltip>
          <TooltipTrigger asChild>
            {notion.state === "synced" ? (
              <CircleCheck className="text-success" />
            ) : (
              <CircleDot className="text-warning" />
            )}
          </TooltipTrigger>
          <TooltipContent side="right">
            {notion.state === "synced" ? "Synced to Notion" : "Changed since the last Notion push"}
            {notion.syncedAt && ` · ${relativeTime(notion.syncedAt)}`}
          </TooltipContent>
        </Tooltip>
      )}
    </span>
  );
}

function WaitingDot() {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="relative ml-auto flex size-2 shrink-0">
          <span className="absolute inline-flex size-full animate-ping rounded-full bg-highlight opacity-75" />
          <span className="relative inline-flex size-2 rounded-full bg-highlight" />
        </span>
      </TooltipTrigger>
      <TooltipContent side="right">An agent is waiting for your review</TooltipContent>
    </Tooltip>
  );
}

function PlanState({ plan, waiting }: { plan: Review; waiting: boolean }) {
  if (waiting) return <WaitingDot />;
  const when = relativeTime(plan.decided || plan.created);
  const [Icon, label, cls] =
    plan.decision === Decision.Approved
      ? [CircleCheck, "Approved", "text-success"]
      : plan.decision === Decision.Changes
        ? [MessageSquare, "Changes requested", "text-muted-foreground"]
        : [CircleSlash, "Closed", "text-muted-foreground"];
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Icon className={`ml-auto shrink-0 ${cls}`} />
      </TooltipTrigger>
      <TooltipContent side="right">
        {label} · {when}
      </TooltipContent>
    </Tooltip>
  );
}

type GroupProps = {
  waitingIds: Set<string>;
  selected: string | null;
  activePlan: string | null;
  onSelect: (rel: string) => void;
  onSelectPlan: (id: string) => void;
};

function ReviewGroupList({
  label,
  groups,
  bare,
  ...props
}: GroupProps & { label?: string; groups: ReviewGroup[]; bare?: boolean }) {
  const menu = (
    <SidebarMenu>
      {groups.map((g) => (
        <ReviewGroupRow key={g.key} group={g} {...props} />
      ))}
    </SidebarMenu>
  );
  if (bare) return menu;
  return (
    <SidebarGroup>
      {label && <SidebarGroupLabel>{label}</SidebarGroupLabel>}
      <SidebarGroupContent>{menu}</SidebarGroupContent>
    </SidebarGroup>
  );
}

function ReviewGroupRow({
  group,
  waitingIds,
  selected,
  activePlan,
  onSelect,
  onSelectPlan,
}: GroupProps & { group: ReviewGroup }) {
  const { base, rounds } = group;
  const isDoc = group.kind === "doc";
  const openBase = () => (isDoc && base.rel ? onSelect(base.rel) : onSelectPlan(base.id));
  const active = isDoc ? selected === base.rel && activePlan === null : activePlan === base.id;
  const roundOf = (r: Review) => (isDoc ? 0 : r.round) || rounds.indexOf(r) + 1;
  const openRound = (r: Review) =>
    isDoc && base.rel && r === group.latest && group.state === "open" ? onSelect(base.rel) : onSelectPlan(r.id);
  const row = (
    <SidebarMenuButton isActive={active} onClick={openBase} title={isDoc ? base.rel : base.cwd}>
      {isDoc ? <FileText /> : <ListChecks />}
      <span className="truncate">{base.title}</span>
      {rounds.length > 1 && (
        <span className="text-muted-foreground ml-auto shrink-0 text-xs">round {roundOf(base)}</span>
      )}
      <PlanState plan={group.latest} waiting={waitingIds.has(group.latest.id)} />
    </SidebarMenuButton>
  );
  if (rounds.length < 2) return <SidebarMenuItem>{row}</SidebarMenuItem>;
  return (
    <Collapsible asChild className="group/rounds">
      <SidebarMenuItem>
        {row}
        <CollapsibleTrigger asChild>
          <SidebarMenuAction title="Show all rounds">
            <ChevronRight className="transition-transform group-data-[state=open]/rounds:rotate-90" />
          </SidebarMenuAction>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarMenuSub className="mr-0 pr-0">
            {[...rounds].reverse().map((r) => (
              <SidebarMenuSubItem key={r.id}>
                <SidebarMenuSubButton
                  asChild
                  isActive={activePlan === r.id}
                  className="cursor-pointer"
                >
                  <button type="button" onClick={() => openRound(r)}>
                    <span className="truncate">Round {roundOf(r)}</span>
                    <span className="text-muted-foreground ml-auto shrink-0 text-xs">
                      {decisionLabel(r, waitingIds.has(r.id))}
                    </span>
                  </button>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            ))}
          </SidebarMenuSub>
        </CollapsibleContent>
      </SidebarMenuItem>
    </Collapsible>
  );
}

function decisionLabel(r: Review, waiting: boolean): string {
  if (waiting) return "waiting";
  switch (r.decision) {
    case Decision.Approved:
      return "approved";
    case Decision.Changes:
      return "changes";
    case Decision.Dismissed:
      return "dismissed";
    default:
      return "open";
  }
}
