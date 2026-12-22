import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { Events } from "@wailsio/runtime";
import { ExternalLink, GitPullRequest, GitPullRequestDraft, Import, Loader2, MoreHorizontal, RefreshCw, Settings, Trash2 } from "lucide-react";
import { Browser } from "@wailsio/runtime";
import {
  SidebarGroup,
  SidebarGroupAction,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuAction,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { errorMessage, GitHubState, PRService, type Imported, type RequestView } from "@/lib/api";
import { prOpenEvent, useReviewRequests } from "@/lib/use-review-requests";
import { relativeTime } from "@/lib/format";
import { cn } from "@/lib/utils";

type Item = { key: string; repo: string; number: number; title: string; author: string; base: string; url: string; draft: boolean; imported: Imported | null; waiting: boolean };

const keyOf = (repo: string, n: number) => `${repo.toLowerCase()}#${n}`;

export function ReviewRequests({
  activeRoot,
  onOpen,
  onOpenSettings,
}: {
  activeRoot: string | null;
  onOpen: (root: string) => void;
  onOpenSettings: () => void;
}) {
  const { data, reload } = useReviewRequests();
  const [busy, setBusy] = useState<string | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [ref, setRef] = useState("");
  const openRef = useRef<(key: string) => void>(() => {});

  const items: Item[] = [];
  const seen = new Set<string>();
  for (const r of (data?.requests ?? []) as RequestView[]) {
    const key = keyOf(r.repo, r.number);
    seen.add(key);
    items.push({ key, repo: r.repo, number: r.number, title: r.title, author: r.author, base: r.base, url: r.url, draft: r.draft, imported: r.imported ?? null, waiting: true });
  }
  for (const imp of (data?.imported ?? []).filter((x): x is Imported => !!x)) {
    const key = keyOf(imp.repo, imp.number);
    if (seen.has(key)) continue;
    items.push({ key, repo: imp.repo, number: imp.number, title: imp.title, author: imp.author, base: imp.base, url: imp.url, draft: imp.draft, imported: imp, waiting: false });
  }

  const unopened = (i: Item) => i.waiting && !i.imported;
  items.sort((a, b) => Number(unopened(b)) - Number(unopened(a)));

  async function open(item: Item) {
    if (item.imported) {
      onOpen(item.imported.worktree);
      return;
    }
    await importRef(`${item.repo}#${item.number}`);
  }

  async function importRef(r: string) {
    setBusy(r);
    try {
      const imp = await PRService.Import(r);
      if (imp) {
        toast.success(`Imported ${imp.repo}#${imp.number} into a worktree of its own`);
        onOpen(imp.worktree);
      }
      reload();
      return true;
    } catch (err) {
      toast.error(errorMessage(err));
      return false;
    } finally {
      setBusy(null);
    }
  }

  openRef.current = (key: string) => {
    const item = items.find((i) => i.key === key);
    if (item) void open(item);
  };
  useEffect(() => {
    const off = Events.On(prOpenEvent, (ev) => {
      const key = ev.data as string;
      if (key) openRef.current(key);
    });
    return () => off();
  }, []);

  async function update(item: Item) {
    if (!item.imported) return;
    try {
      await PRService.UpdateImport(item.repo, item.number, false);
      toast.success("Updated to the pull request's latest commit");
    } catch (err) {
      const msg = errorMessage(err);
      if (msg.includes("local changes") && window.confirm(msg + "\n\nDiscard the local changes and update?")) {
        await PRService.UpdateImport(item.repo, item.number, true).catch((e) => toast.error(errorMessage(e)));
      } else {
        toast.error(msg);
      }
    }
    reload();
  }

  async function remove(item: Item) {
    try {
      await PRService.RemoveImport(item.repo, item.number);
      toast.success("Removed the worktree; your own checkout is unchanged");
    } catch (err) {
      toast.error(errorMessage(err));
    }
    reload();
  }

  const gh = data?.github;
  const ghReady = gh?.state === GitHubState.Ready;
  const ghKnown = !!gh?.state;

  return (
    <SidebarGroup>
      <SidebarGroupLabel>Review requests</SidebarGroupLabel>
      {ghReady && (
        <SidebarGroupAction title="Import a pull request" onClick={() => setImportOpen(true)}>
          <Import />
          <span className="sr-only">Import a pull request</span>
        </SidebarGroupAction>
      )}
      <SidebarGroupContent>
        <SidebarMenu>
          {ghKnown && !ghReady ? (
            <>
              <SidebarMenuItem>
                <SidebarMenuButton onClick={onOpenSettings} className="text-muted-foreground" title={gh?.detail}>
                  <GitPullRequest className="opacity-50" />
                  <span className="truncate">Needs the GitHub CLI</span>
                  <Settings className="ml-auto opacity-60" />
                </SidebarMenuButton>
              </SidebarMenuItem>
              <p className="text-muted-foreground px-2 py-1 text-xs">
                Install <code>gh</code> and run <code>gh auth login</code>, then Check again in Settings.
              </p>
            </>
          ) : ghReady && !data?.watching ? (
            <SidebarMenuItem>
              <SidebarMenuButton onClick={onOpenSettings} className="text-muted-foreground">
                <Settings />
                <span>Choose repos to watch</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          ) : null}
          {items.map((item) => {
            const active = !!item.imported && activeRoot === item.imported.worktree;
            const loading = busy === `${item.repo}#${item.number}`;
            return (
              <SidebarMenuItem key={item.key}>
                <SidebarMenuButton
                  isActive={active}
                  onClick={() => open(item)}
                  disabled={loading}
                  className="h-auto py-1.5"
                  title={`${item.repo}#${item.number}: ${item.title}\nby ${item.author}, into ${item.base}${item.imported ? "" : "\nNot opened yet: click to import it into a worktree of its own"}`}
                >
                  {loading ? <Loader2 className="animate-spin" /> : item.draft ? <GitPullRequestDraft /> : <GitPullRequest />}
                  <span className="grid min-w-0">
                    <span className="flex min-w-0 items-center gap-1.5">
                      {unopened(item) && <span className="bg-primary size-2 shrink-0 rounded-full" />}
                      <span className={cn("truncate", unopened(item) && "font-semibold")}>{item.title}</span>
                      {unopened(item) && <span className="sr-only">, not opened yet</span>}
                    </span>
                    <span className="text-muted-foreground truncate text-xs">
                      {item.repo.split("/")[1]}#{item.number} · {item.author} → {item.base}
                      {!item.waiting && " · reviewed"}
                    </span>
                  </span>
                </SidebarMenuButton>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <SidebarMenuAction showOnHover>
                      <MoreHorizontal />
                      <span className="sr-only">More</span>
                    </SidebarMenuAction>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent side="right" align="start">
                    <DropdownMenuItem onClick={() => Browser.OpenURL(item.url)}>
                      <ExternalLink />
                      Open on GitHub
                    </DropdownMenuItem>
                    {item.imported ? (
                      <>
                        <DropdownMenuItem onClick={() => update(item)}>
                          <RefreshCw />
                          Update to latest commit
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => remove(item)}>
                          <Trash2 />
                          Remove worktree
                        </DropdownMenuItem>
                      </>
                    ) : (
                      <DropdownMenuItem onClick={() => open(item)}>
                        <Import />
                        Import and review
                      </DropdownMenuItem>
                    )}
                  </DropdownMenuContent>
                </DropdownMenu>
              </SidebarMenuItem>
            );
          })}
          {ghReady && data?.watching && items.length === 0 && (
            <p className="text-muted-foreground px-2 py-1 text-xs">No pull requests are waiting for your review.</p>
          )}
          {ghReady && data?.watching && (
            <p className="text-muted-foreground flex items-center gap-1 px-2 text-xs">
              {data.checking ? (
                "Checking…"
              ) : data.error ? (
                <span className="text-warning truncate" title={data.error}>
                  Last check failed
                </span>
              ) : data.checked ? (
                `Checked ${relativeTime(data.checked)}`
              ) : (
                "Not checked yet"
              )}
              <button
                type="button"
                className="hover:text-foreground ml-auto rounded p-0.5"
                aria-label="Check now"
                onClick={() => PRService.CheckNow()}
              >
                <RefreshCw className="size-3" />
              </button>
            </p>
          )}
        </SidebarMenu>
      </SidebarGroupContent>

      <Dialog open={importOpen} onOpenChange={setImportOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Import a pull request</DialogTitle>
            <DialogDescription>
              Paste its link, or owner/name#number. Dogumentor checks it out in a worktree of its own, made from your
              local clone under Projects, so your own checkout isn&apos;t touched.
            </DialogDescription>
          </DialogHeader>
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              if (await importRef(ref)) {
                setImportOpen(false);
                setRef("");
              }
            }}
          >
            <Input autoFocus placeholder="https://github.com/owner/name/pull/123" value={ref} onChange={(e) => setRef(e.target.value)} />
            <DialogFooter className="mt-4">
              <Button type="submit" disabled={!ref.trim() || !!busy}>
                {busy && <Loader2 className="animate-spin" />}
                Import
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </SidebarGroup>
  );
}
