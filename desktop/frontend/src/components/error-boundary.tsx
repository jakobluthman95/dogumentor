import { Component, type ReactNode } from "react";
import { SetupService } from "@/lib/api";

// Messages that aren't problems: the browser's note that a layout
// observer skipped a round, and Monaco cancelling its own pending
// clipboard write when the next click comes.
const harmless = [/^ResizeObserver loop/, /^unhandled rejection: Canceled\b/];

function report(text: string) {
  if (harmless.some((re) => re.test(text.replace(/^error: /, "")))) return;
  try {
    SetupService.ReportError(text).catch(() => {});
  } catch {}
}

export function reportErrors() {
  window.addEventListener("error", (e) => report(`error: ${e.message}\n${e.error?.stack ?? `${e.filename}:${e.lineno}:${e.colno}`}`));
  window.addEventListener("unhandledrejection", (e) => {
    const r = e.reason;
    report(`unhandled rejection: ${r instanceof Error ? `${r.message}\n${r.stack}` : String(r)}`);
  });
}

type State = { error: Error | null; stack: string };

export class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { error: null, stack: "" };

  static getDerivedStateFromError(error: Error): Partial<State> {
    return { error };
  }

  componentDidCatch(error: Error, info: { componentStack?: string | null }) {
    const stack = info.componentStack ?? "";
    this.setState({ stack });
    report(`render error: ${error.message}\n${error.stack ?? ""}\ncomponents:${stack}`);
  }

  render() {
    const { error, stack } = this.state;
    if (!error) return this.props.children;
    const details = `${error.message}\n\n${error.stack ?? ""}\n\nComponents:${stack}`;
    return (
      <div className="bg-background text-foreground grid min-h-screen place-items-center p-8">
        <div className="grid max-w-xl gap-3 text-sm">
          <h1 className="text-lg font-semibold">Something went wrong in Dogumentor</h1>
          <p className="text-muted-foreground">
            The window hit an error and couldn't show the page. Your docs, reviews and comments are saved. The details are
            written to app.log in Dogumentor's settings folder.
          </p>
          <pre className="bg-muted max-h-64 overflow-auto rounded-md p-3 text-xs whitespace-pre-wrap">{details}</pre>
          <div className="flex gap-2">
            <button type="button" className="bg-primary text-primary-foreground rounded-md px-3 py-1.5" onClick={() => window.location.reload()}>
              Reload
            </button>
            <button type="button" className="rounded-md border px-3 py-1.5" onClick={() => navigator.clipboard?.writeText(details)}>
              Copy details
            </button>
          </div>
        </div>
      </div>
    );
  }
}
