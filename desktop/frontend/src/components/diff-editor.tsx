import { useMemo, useState } from "react";
import { MultiFileDiff, type FileDiffOptions } from "@pierre/diffs/react";
import { useTheme } from "next-themes";
import { Columns2, Rows2 } from "lucide-react";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { diffThemes, diffThemeType } from "@/lib/diff-theme";

type Props = {
  original: string;
  modified: string;
  originalLabel: string;
  modifiedLabel: string;
  note?: string;
};

export default function MarkdownDiff({ original, modified, originalLabel, modifiedLabel, note }: Props) {
  const { resolvedTheme } = useTheme();
  const [layout, setLayout] = useState<"split" | "inline">("split");
  const same = original === modified;
  const options = useMemo<FileDiffOptions<undefined, undefined>>(
    () => ({
      theme: diffThemes,
      themeType: diffThemeType(resolvedTheme),
      diffStyle: layout === "split" ? "split" : "unified",
      disableFileHeader: true,
      overflow: "wrap",
      expandUnchanged: true,
      lineDiffType: "word-alt",
    }),
    [resolvedTheme, layout],
  );

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center gap-3 border-b px-4 py-2 text-sm">
        <span className="text-muted-foreground">
          <span className="text-foreground font-medium">{originalLabel}</span> →{" "}
          <span className="text-foreground font-medium">{modifiedLabel}</span>
        </span>
        {same && <span className="text-muted-foreground">No differences</span>}
        <ToggleGroup
          type="single"
          size="sm"
          variant="outline"
          className="ml-auto"
          value={layout}
          onValueChange={(v) => v && setLayout(v as "split" | "inline")}
        >
          <ToggleGroupItem value="split" aria-label="Side by side">
            <Columns2 />
          </ToggleGroupItem>
          <ToggleGroupItem value="inline" aria-label="Inline">
            <Rows2 />
          </ToggleGroupItem>
        </ToggleGroup>
      </div>
      {note && <p className="text-muted-foreground border-b px-4 py-2 text-xs">{note}</p>}
      <div className="dgm-diff dgm-diff-doc min-h-0 flex-1 overflow-auto">
        <MultiFileDiff oldFile={{ name: "doc.md", contents: original }} newFile={{ name: "doc.md", contents: modified }} options={options} />
      </div>
    </div>
  );
}
