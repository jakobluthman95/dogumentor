import { useEffect, useRef, useState, type MouseEvent } from "react";
import { Browser } from "@wailsio/runtime";
import { toast } from "sonner";
import { Loader2 } from "lucide-react";
import { cn } from "@/lib/utils";
import { errorMessage, SetupService, type HelpPage, type HelpTopic } from "@/lib/api";
import type { HelpTarget } from "@/lib/help";

export function HelpView({ target, onNavigate }: { target: HelpTarget; onNavigate: (t: HelpTarget) => void }) {
  const [topics, setTopics] = useState<HelpTopic[]>([]);
  const [page, setPage] = useState<HelpPage | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    SetupService.HelpTopics().then((t) => setTopics(t ?? []));
  }, []);

  useEffect(() => {
    SetupService.Help(target.topic)
      .then(setPage)
      .catch((err) => toast.error(errorMessage(err)));
  }, [target.topic]);

  useEffect(() => {
    if (!page || page.name !== target.topic) return;
    if (target.anchor) {
      document.getElementById(target.anchor)?.scrollIntoView({ behavior: "smooth", block: "start" });
    } else {
      scrollRef.current?.scrollTo({ top: 0 });
    }
  }, [page, target]);

  function onClick(e: MouseEvent<HTMLDivElement>) {
    const a = (e.target as HTMLElement).closest("a");
    if (!a) return;
    const href = a.getAttribute("href") ?? "";
    e.preventDefault();
    if (href.startsWith("#")) {
      document.getElementById(decodeURIComponent(href.slice(1)))?.scrollIntoView({ behavior: "smooth" });
    } else if (/^[a-z][a-z0-9+.-]*:/i.test(href)) {
      Browser.OpenURL(href);
    } else {
      const [file, anchor] = href.split("#");
      onNavigate({ topic: file.replace(/^.*\//, "").replace(/\.md$/, ""), anchor });
    }
  }

  return (
    <div className="flex min-h-0 flex-1">
      <nav className="w-56 shrink-0 overflow-y-auto border-r p-2">
        <p className="text-muted-foreground px-2 pt-1 pb-2 text-xs font-medium">Guides</p>
        <ul className="grid gap-0.5">
          {topics.map((t) => (
            <li key={t.name}>
              <button
                type="button"
                onClick={() => onNavigate({ topic: t.name })}
                className={cn(
                  "hover:bg-accent grid w-full gap-0.5 rounded-md px-2 py-1.5 text-left",
                  t.name === target.topic && "bg-accent",
                )}
              >
                <span className="text-sm">{t.title}</span>
                <span className="text-muted-foreground text-xs">{t.summary}</span>
              </button>
            </li>
          ))}
        </ul>
        <p className="text-muted-foreground px-2 pt-4 text-xs">
          In the terminal: <code>dgm help {target.topic}</code>
        </p>
      </nav>
      <div ref={scrollRef} className="min-h-0 flex-1 overflow-y-auto">
        {page ? (
          <article
            className="doc-prose prose prose-neutral dark:prose-invert mx-auto max-w-3xl px-8 py-10"
            onClick={onClick}
            dangerouslySetInnerHTML={{ __html: page.html }}
          />
        ) : (
          <div className="text-muted-foreground flex h-full items-center justify-center">
            <Loader2 className="animate-spin" />
          </div>
        )}
      </div>
    </div>
  );
}
