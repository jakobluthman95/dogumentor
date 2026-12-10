import { History, Pencil, Send, Link2, Sparkles } from "lucide-react";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import type { Version } from "@/lib/api";
import { dateTime, relativeTime } from "@/lib/format";
import { cn } from "@/lib/utils";
import { LearnMore } from "@/components/learn-more";

const reasons: Record<string, { label: string; icon: typeof Pencil }> = {
  edit: { label: "Edited", icon: Pencil },
  "notion-push": { label: "Pushed to Notion", icon: Send },
  share: { label: "Shared", icon: Link2 },
  seed: { label: "First seen", icon: Sparkles },
};

type Props = {
  versions: Version[];
  selected: string | null;
  onSelect: (version: Version) => void;
  bare?: boolean;
};

const whyFew =
  "History starts when Dogumentor first opens a doc. A version is saved each time the file changes while the app is running; changes made while it's closed become one version.";

export function HistoryPanel({ versions, selected, onSelect, bare = false }: Props) {
  return (
    <div className="flex h-full flex-col">
      {!bare && (
        <div className="flex h-12 shrink-0 items-center gap-2 border-b px-4 text-sm font-medium">
          <History className="size-4" />
          History
        </div>
      )}
      {versions.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <History />
            </EmptyMedia>
            <EmptyTitle>No versions yet</EmptyTitle>
            <EmptyDescription>
              {whyFew} <LearnMore topic="app" anchor="reading" />
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ScrollArea className="min-h-0 flex-1">
          <ol className="grid gap-0.5 p-2">
            {versions.map((v, i) => {
              const reason = reasons[v.reason] ?? { label: v.reason, icon: Pencil };
              const Icon = reason.icon;
              return (
                <li key={v.id}>
                  <button
                    type="button"
                    onClick={() => onSelect(v)}
                    title={dateTime(v.time)}
                    className={cn(
                      "hover:bg-accent flex w-full items-start gap-3 rounded-md px-2 py-2 text-left text-sm",
                      selected === v.id && "bg-accent",
                    )}
                  >
                    <Icon className="text-muted-foreground mt-0.5 size-4 shrink-0" />
                    <span className="grid gap-0.5">
                      <span>
                        {reason.label}
                        {i === 0 && <span className="text-muted-foreground"> · latest</span>}
                      </span>
                      <span className="text-muted-foreground text-xs">
                        {relativeTime(v.time)} · {formatSize(v.size)}
                      </span>
                    </span>
                  </button>
                </li>
              );
            })}
          </ol>
          {versions.length <= 2 && <p className="text-muted-foreground px-4 pb-4 text-xs">{whyFew}</p>}
        </ScrollArea>
      )}
    </div>
  );
}

function formatSize(bytes: number) {
  return bytes < 1024 ? `${bytes} B` : `${(bytes / 1024).toFixed(1)} KB`;
}
