import { splitCode } from "@/lib/inline-code";

export function InlineCode({ text }: { text?: string }) {
  return (
    <>
      {splitCode(text ?? "").map((p, i) =>
        p.code ? (
          <code key={i} className="bg-muted text-foreground rounded px-1 py-px font-mono text-[0.9em] [overflow-wrap:anywhere]">
            {p.text}
          </code>
        ) : (
          p.text
        ),
      )}
    </>
  );
}
