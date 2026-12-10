export function Pre({ text, diff = false }: { text: string; diff?: boolean }) {
  return (
    <pre className="bg-muted max-h-80 max-w-full min-w-0 overflow-auto rounded-md p-3 font-mono text-xs leading-relaxed whitespace-pre">
      {diff
        ? text.split("\n").map((line, i) => (
            <div key={i} className={diffLineClass(line)}>
              {line || " "}
            </div>
          ))
        : text}
    </pre>
  );
}

function diffLineClass(line: string): string {
  if (/^(diff --git|index |--- |\+\+\+ )/.test(line)) return "text-muted-foreground";
  if (line.startsWith("@@")) return "text-info";
  if (line.startsWith("+")) return "bg-diff-add-bg text-diff-add";
  if (line.startsWith("-")) return "bg-diff-remove-bg text-diff-remove";
  return "";
}
