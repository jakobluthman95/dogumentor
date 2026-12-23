import { memo, useEffect, useMemo, useState } from "react";
import { PenTool, Plus } from "lucide-react";
import {
  SidebarGroup,
  SidebarGroupAction,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { BoardService, type BoardInfo, type BoardList as List } from "@/lib/api";
import { relativeTime } from "@/lib/format";

type Props = {
  list: List;
  selected: string | null;
  onSelect: (ref: string) => void;
  onNew: () => void;
};

export function BoardList({ list, selected, onSelect, onNew }: Props) {
  const groups = useMemo(() => {
    const m = new Map<string, BoardInfo[]>();
    for (const b of list.boards ?? []) {
      const i = b.ref.lastIndexOf("/");
      const folder = i < 0 ? "" : b.ref.slice(0, i);
      m.set(folder, [...(m.get(folder) ?? []), b]);
    }
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [list.boards]);
  const drafts = list.drafts ?? [];
  const empty = drafts.length === 0 && groups.length === 0;

  return (
    <>
      <SidebarGroup>
        <SidebarGroupLabel>{drafts.length > 0 ? "Unsaved" : "Whiteboards"}</SidebarGroupLabel>
        <SidebarGroupAction title="New whiteboard" onClick={onNew}>
          <Plus />
          <span className="sr-only">New whiteboard</span>
        </SidebarGroupAction>
        <SidebarGroupContent>
          <SidebarMenu>
            {drafts.map((b) => (
              <BoardItem key={b.ref} board={b} active={selected === b.ref} onSelect={onSelect} sub={relativeTime(b.modified)} />
            ))}
            {empty && (
              <>
                <SidebarMenuItem>
                  <SidebarMenuButton onClick={onNew} className="text-muted-foreground">
                    <Plus />
                    <span>New whiteboard</span>
                  </SidebarMenuButton>
                </SidebarMenuItem>
                <p className="text-muted-foreground px-2 py-1 text-xs">
                  Draw here, or ask your agent for a diagram. Boards you save go in the docs folder, next to your docs.
                </p>
              </>
            )}
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>
      {groups.map(([folder, boards]) => (
        <SidebarGroup key={folder}>
          <SidebarGroupLabel>{folder || "Docs folder"}</SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu>
              {boards.map((b) => (
                <BoardItem key={b.ref} board={b} active={selected === b.ref} onSelect={onSelect} sub={relativeTime(b.modified)} />
              ))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      ))}
    </>
  );
}

const BoardItem = memo(function BoardItem({
  board,
  active,
  onSelect,
  sub,
}: {
  board: BoardInfo;
  active: boolean;
  onSelect: (ref: string) => void;
  sub: string;
}) {
  const [thumb, setThumb] = useState("");
  useEffect(() => {
    let gone = false;
    BoardService.Thumb(board.ref).then((t) => !gone && setThumb(t));
    return () => {
      gone = true;
    };
  }, [board.ref, board.modified]);
  return (
    <SidebarMenuItem>
      <SidebarMenuButton isActive={active} onClick={() => onSelect(board.ref)} title={board.draft ? board.name : board.ref} className="h-auto py-1.5">
        {thumb ? (
          <img src={thumb} alt="" className="bg-background size-8 shrink-0 rounded border object-contain" />
        ) : (
          <span className="flex size-8 shrink-0 items-center justify-center rounded border">
            <PenTool className="text-muted-foreground size-3.5" />
          </span>
        )}
        <span className="grid min-w-0">
          <span className="truncate">{board.name}</span>
          <span className="text-muted-foreground truncate text-xs">{sub}</span>
        </span>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
});
