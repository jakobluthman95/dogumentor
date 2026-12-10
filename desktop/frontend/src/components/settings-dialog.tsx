import { useEffect, useState } from "react";
import { useTheme } from "next-themes";
import { toast } from "sonner";
import { ArrowDownToLine, FolderOpen, GitBranch, Loader2, Palette, PersonStanding, RefreshCw, SlidersHorizontal } from "lucide-react";
import { Browser } from "@wailsio/runtime";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { BranchSettings } from "@/components/settings-view";
import { errorMessage, SetupService, type Locations } from "@/lib/api";
import { cn } from "@/lib/utils";
import { useUpdate } from "@/lib/use-update";
import { stepLabel, UpdateSteps } from "@/components/update-progress";

type Section = "code" | "a11y" | "appearance" | "general" | "updates";

const sections: { id: Section; label: string; icon: typeof GitBranch }[] = [
  { id: "code", label: "Code review", icon: GitBranch },
  { id: "a11y", label: "Accessibility", icon: PersonStanding },
  { id: "appearance", label: "Appearance", icon: Palette },
  { id: "general", label: "General", icon: SlidersHorizontal },
  { id: "updates", label: "Updates", icon: RefreshCw },
];

export function SettingsDialog({
  open,
  onOpenChange,
  onReposChanged,
  onRunSetup,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onReposChanged: () => void;
  onRunSetup: () => void;
}) {
  const [section, setSection] = useState<Section>("code");

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex h-[80vh] max-h-[760px] w-[92vw] max-w-4xl gap-0 overflow-hidden p-0 sm:max-w-4xl">
        <nav className="bg-muted/40 flex w-52 shrink-0 flex-col gap-0.5 border-r p-3">
          <DialogTitle className="px-2 pt-1 pb-3 text-base">Settings</DialogTitle>
          <DialogDescription className="sr-only">Dogumentor's settings</DialogDescription>
          {sections.map((s) => (
            <button
              key={s.id}
              type="button"
              onClick={() => setSection(s.id)}
              className={cn(
                "hover:bg-accent flex items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm",
                section === s.id && "bg-accent font-medium",
              )}
            >
              <s.icon className="text-muted-foreground size-4" />
              {s.label}
            </button>
          ))}
        </nav>
        <div className="min-w-0 flex-1 overflow-y-auto p-6">
          {section === "code" && <BranchSettings onReposChanged={onReposChanged} />}
          {section === "a11y" && <AccessibilitySettings />}
          {section === "appearance" && <AppearanceSettings />}
          {section === "general" && <GeneralSettings onRunSetup={onRunSetup} />}
          {section === "updates" && <UpdateSettings />}
        </div>
      </DialogContent>
    </Dialog>
  );
}

function AccessibilitySettings() {
  return (
    <section className="grid gap-3 text-sm">
      <h2 className="text-base font-semibold">Accessibility checks</h2>
      <p>
        Coming in a later release: code reviews will check the changed code for WCAG 2.1 and 2.2 problems and show them as
        comments on the lines.
      </p>
      <p className="text-muted-foreground">
        This is where you'll choose which WCAG version and level to check, and how each rule is enforced: off, as a note,
        or as a warning.
      </p>
    </section>
  );
}

function AppearanceSettings() {
  const { theme, setTheme } = useTheme();
  return (
    <section className="grid gap-4 text-sm">
      <h2 className="text-base font-semibold">Appearance</h2>
      <RadioGroup value={theme ?? "system"} onValueChange={setTheme} className="gap-3">
        {[
          ["system", "Match the system", "Light or dark, following macOS"],
          ["light", "Light", ""],
          ["dark", "Dark", ""],
        ].map(([value, label, hint]) => (
          <div key={value} className="flex items-start gap-2">
            <RadioGroupItem value={value} id={`theme-${value}`} className="mt-0.5" />
            <Label htmlFor={`theme-${value}`} className="grid gap-0.5 font-normal">
              {label}
              {hint && <span className="text-muted-foreground text-xs">{hint}</span>}
            </Label>
          </div>
        ))}
      </RadioGroup>
    </section>
  );
}

function GeneralSettings({ onRunSetup }: { onRunSetup: () => void }) {
  const [loc, setLoc] = useState<Locations | null>(null);
  useEffect(() => {
    SetupService.Locations().then(setLoc);
  }, []);
  const reveal = (which: string) => SetupService.Reveal(which).catch((err) => toast.error(errorMessage(err)));

  return (
    <section className="grid gap-5 text-sm">
      <h2 className="text-base font-semibold">General</h2>
      {loc && (
        <>
          <Row title="Docs folder" path={loc.docsDir} onReveal={() => reveal("docs")}>
            Where your docs live. Change it with Run setup again below.
          </Row>
          <Row title="Settings file" path={loc.envFile} onReveal={() => reveal("config")}>
            {loc.envFileFound ? "Tokens and options for dgm and the app." : "Not created yet; dgm init creates it."}
          </Row>
          <Row title="App settings" path={loc.settingsFile} onReveal={() => reveal("config")}>
            The repos and folders listed in Code, and their base-branch rules.
          </Row>
        </>
      )}
      <div className="flex items-start gap-3 border-t pt-4">
        <div className="grid min-w-0 flex-1 gap-1">
          <span className="font-medium">Setup</span>
          <span className="text-muted-foreground text-xs">
            The first-start steps again: docs folder, command-line tool, agents and publishing.
          </span>
        </div>
        <Button variant="outline" size="sm" onClick={onRunSetup}>
          Run setup again
        </Button>
      </div>
    </section>
  );
}

function Row({ title, path, onReveal, children }: { title: string; path: string; onReveal: () => void; children: React.ReactNode }) {
  return (
    <div className="flex items-start gap-3">
      <div className="grid min-w-0 flex-1 gap-1">
        <span className="font-medium">{title}</span>
        <code className="text-muted-foreground truncate text-xs">{path}</code>
        <span className="text-muted-foreground text-xs">{children}</span>
      </div>
      <Button variant="outline" size="sm" onClick={onReveal}>
        <FolderOpen />
        Show in Finder
      </Button>
    </div>
  );
}

function UpdateSettings() {
  const { state, check, install } = useUpdate();
  const [checked, setChecked] = useState(false);
  if (!state) return <Loader2 className="text-muted-foreground animate-spin" />;

  const busy = state.checking || state.installing;
  const ago = state.checkedAt ? new Date(state.checkedAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) : null;

  return (
    <section className="grid gap-5 text-sm">
      <h2 className="text-base font-semibold">Updates</h2>
      {!state.current ? (
        <p className="text-muted-foreground">This build of the app has no version number, so it doesn't look for updates.</p>
      ) : (
        <>
          <div className="grid gap-1">
            <span>
              You have <b>v{state.current}</b>
              {state.latest && !state.available && " — the latest release."}
              {state.available && (
                <>
                  . <b>v{state.latest}</b> is out.
                </>
              )}
            </span>
            <span className="text-muted-foreground text-xs">
              Dogumentor looks for a new release every 10 minutes{ago && `, last at ${ago}`}. Updating also updates the dgm
              command the app installed, then restarts the app.
            </span>
            {state.error && <span className="text-destructive text-xs">{state.error}</span>}
            {checked && !busy && !state.error && !state.available && (
              <span className="text-muted-foreground text-xs">No newer release.</span>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={busy}
              onClick={async () => {
                await check();
                setChecked(true);
              }}
            >
              {state.checking ? <Loader2 className="animate-spin" /> : <RefreshCw />}
              Check for updates
            </Button>
            {state.available && (
              <Button size="sm" disabled={busy || !state.canInstall} onClick={install}>
                {state.installing ? <Loader2 className="animate-spin" /> : <ArrowDownToLine />}
                {state.installing ? stepLabel(state) : state.failedStep ? `Try v${state.latest} again` : `Install v${state.latest}`}
              </Button>
            )}
            {state.available && state.notesUrl && (
              <Button variant="link" size="sm" onClick={() => Browser.OpenURL(state.notesUrl)}>
                What's new
              </Button>
            )}
          </div>
          {(state.installing || state.failedStep) && (
            <div className="grid gap-2 rounded-lg border p-3">
              <UpdateSteps state={state} />
            </div>
          )}
          {state.available && !state.canInstall && (
            <p className="text-muted-foreground text-xs">
              This release can't be installed from the app (it has no checksum for the app yet, or this copy isn't in an
              Applications folder). Download it from the release page instead.
            </p>
          )}
        </>
      )}
    </section>
  );
}
