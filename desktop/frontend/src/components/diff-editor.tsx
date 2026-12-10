import { useState } from "react";
import { DiffEditor, loader } from "@monaco-editor/react";
import * as monaco from "monaco-editor/editor/editor.api";
import "monaco-editor/languages/definitions/markdown/register";
import EditorWorker from "monaco-editor/editor/editor.worker?worker";
import { useTheme } from "next-themes";
import { editorTheme } from "@/lib/monaco-theme";
import { Columns2, Rows2 } from "lucide-react";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";

self.MonacoEnvironment = { getWorker: () => new EditorWorker() };
loader.config({ monaco });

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
      <div className="min-h-0 flex-1">
        <DiffEditor
          original={original}
          modified={modified}
          language="markdown"
          theme={editorTheme(resolvedTheme)}
          options={{
            readOnly: true,
            originalEditable: false,
            renderSideBySide: layout === "split",
            useInlineViewWhenSpaceIsLimited: false,
            wordWrap: "on",
            diffWordWrap: "on",
            minimap: { enabled: false },
            scrollBeyondLastLine: false,
            renderOverviewRuler: false,
            fontSize: 13,
            lineNumbersMinChars: 3,
            automaticLayout: true,
          }}
        />
      </div>
    </div>
  );
}
