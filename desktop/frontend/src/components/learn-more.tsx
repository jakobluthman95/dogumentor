import { openHelp } from "@/lib/help";

export function LearnMore({ topic, anchor, children = "Learn more" }: { topic: string; anchor?: string; children?: string }) {
  return (
    <button
      type="button"
      className="hover:text-foreground underline underline-offset-2"
      onClick={() => openHelp(topic, anchor)}
    >
      {children}
    </button>
  );
}
