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
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarRail,
} from "@/components/ui/sidebar";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Decision, type DocFile, type RepoStatus, type Review, type Statuses } from "@/lib/api";
import { buildTree, type TreeNode } from "@/lib/tree";
import { relativeTime } from "@/lib/format";
import { ActivityRail, type Section } from "@/components/activity-rail";

type Props = {
  files: DocFile[];
  statuses: Statuses;
  selected: string | null;
  onSelect: (rel: string) => void;
  pending: Review[];
  plans: Review[];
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
};

export function FileTree({
  files,
  statuses,
  selected,
  onSelect,
  pending,
  plans,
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
}: Props) {
  const [filter, setFilter] = useState("");
  const visible = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return q ? files.filter((f) => f.rel.toLowerCase().includes(q)) : files;
  }, [files, filter]);
  const tree = useMemo(() => buildTree(visible), [visible]);
  const notionCount = Object.keys(statuses.notion ?? {}).length;
  const shareCount = Object.keys(statuses.share ?? {}).length;
  const waitingDocs = pending.filter((r) => r.kind === "doc" && r.rel);
  const waitingIds = new Set(pending.map((r) => r.id));
  const recentPlans = plans.slice(0, 12);
  const waitingPlans = plans.filter((p) => waitingIds.has(p.id)).length;
  const waitingCode = repos.filter((r) => r.waiting).length;
  const title = { docs: "Docs", reviews: "Reviews", code: "Code" }[section];

  return (
    <Sidebar collapsible="offcanvas">
      <div className="flex h-full min-h-0">
        <ActivityRail
          section={section}
          onSection={onSection}
          badges={{ reviews: waitingDocs.length + waitingPlans, code: waitingCode }}
          page={page}
          setupProblems={setupProblems}
          onOpenPage={onOpenPage}
        />
        <div className="flex min-w-0 flex-1 flex-col">
      <SidebarHeader className="drag-region gap-2 pt-12">
        <span className="text-muted-foreground px-2 text-xs font-semibold tracking-wide uppercase">{title}</span>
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
        {section === "reviews" && waitingDocs.length === 0 && recentPlans.length === 0 && (
          <p className="text-muted-foreground px-4 py-2 text-xs">
            Nothing to review. Plans and docs your agents send show up here, and so do reviews you start.
          </p>
        )}
        {section === "reviews" && (waitingDocs.length > 0 || recentPlans.length > 0) && (
          <SidebarGroup>
            <SidebarGroupLabel>Plans and docs</SidebarGroupLabel>
            <SidebarGroupContent>
              <SidebarMenu>
                {waitingDocs.map((r) => (
                  <SidebarMenuItem key={r.id}>
                    <SidebarMenuButton isActive={selected === r.rel} onClick={() => onSelect(r.rel!)} title={r.rel}>
                      <FileText />
                      <span className="truncate">{r.title}</span>
                      <WaitingDot />
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ))}
                {recentPlans.map((p) => (
                  <SidebarMenuItem key={p.id}>
                    <SidebarMenuButton isActive={activePlan === p.id} onClick={() => onSelectPlan(p.id)} title={p.cwd}>
                      <ListChecks />
                      <span className="truncate">{p.title}</span>
                      <PlanState plan={p} waiting={waitingIds.has(p.id)} />
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ))}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
        )}
        {section === "code" && (
        <SidebarGroup>
          <SidebarGroupLabel>Repos and folders</SidebarGroupLabel>
          <SidebarGroupAction title="Add a folder or repo" onClick={onAddRepo}>
            <Plus />
            <span className="sr-only">Add a folder or repo</span>
          </SidebarGroupAction>
          <SidebarGroupContent>
            <SidebarMenu>
              {repos.map((r) => (
                <SidebarMenuItem key={r.path}>
                  <SidebarMenuButton
                    isActive={activeRepo === r.path}
                    onClick={() => onSelectRepo(r.path)}
                    title={`${r.path}${r.folder ? "\nNot a git repo" : r.branch ? `\n${r.branch} → ${r.base}` : ""}`}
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
                <SidebarMenuItem>
                  <SidebarMenuButton onClick={onAddRepo} className="text-muted-foreground">
                    <Plus />
                    <span>Add a project to review code</span>
                  </SidebarMenuButton>
                </SidebarMenuItem>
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
