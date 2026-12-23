import { useEffect, useState } from "react";
import { useTheme } from "next-themes";
import { toast } from "sonner";
import { ArrowDownToLine, FolderOpen, GitBranch, GitPullRequest, Loader2, Palette, PersonStanding, RefreshCw, SlidersHorizontal } from "lucide-react";
import { Browser } from "@wailsio/runtime";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { BranchSettings } from "@/components/settings-view";
import { ReviewRequestSettings } from "@/components/review-request-settings";
import { CodeReviewService, errorMessage, SetupService, type Locations } from "@/lib/api";
import { cn } from "@/lib/utils";
import { useUpdate } from "@/lib/use-update";
import {
  axeRules,
  axeVersion,
  defaultLevel,
  loadA11y,
  previewRules,
  runs,
  saveA11y,
  wcagLabel,
  type A11ySettings,
  type RuleInfo,
  type RuleLevel,
  type WcagLevel,
  type WcagVersion,
} from "@/lib/a11y";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { stepLabel, UpdateSteps } from "@/components/update-progress";

export type SettingsSection = Section;
type Section = "code" | "requests" | "a11y" | "appearance" | "general" | "updates";

const sections: { id: Section; label: string; icon: typeof GitBranch }[] = [
  { id: "code", label: "Code review", icon: GitBranch },
  { id: "requests", label: "Review requests", icon: GitPullRequest },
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
  initialSection,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onReposChanged: () => void;
  onRunSetup: () => void;
  initialSection?: Section;
}) {
  const [section, setSection] = useState<Section>("code");
  useEffect(() => {
    if (open && initialSection) setSection(initialSection);
  }, [open, initialSection]);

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
          {section === "requests" && <ReviewRequestSettings />}
          {section === "a11y" && <AccessibilitySettings />}
          {section === "appearance" && <AppearanceSettings />}
          {section === "general" && <GeneralSettings onRunSetup={onRunSetup} />}
          {section === "updates" && <UpdateSettings />}
        </div>
      </DialogContent>
    </Dialog>
  );
}

type RuleFilter = "all" | "changed" | "running" | "code" | "preview";

function AccessibilitySettings() {
  const [a, setA] = useState<A11ySettings>(() => loadA11y());
  const [codeRules, setCodeRules] = useState<RuleInfo[]>([]);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<RuleFilter>("all");
  useEffect(() => {
    CodeReviewService.A11yRules().then((r) => setCodeRules((r ?? []).map((x) => ({ ...x, tags: [], source: "code" as const }))));
  }, []);
  const update = (next: A11ySettings) => {
    setA(next);
    saveA11y(next);
  };
  const setRule = (id: string, level: RuleLevel | "default") => {
    const rules = { ...a.rules };
    if (level === "default") delete rules[id];
    else rules[id] = level;
    update({ ...a, rules });
  };
  const all = [...codeRules, ...previewRules, ...axeRules];
  const q = query.trim().toLowerCase();
  const shown = all.filter((r) => {
    if (q && !`${r.id} ${r.help} ${r.description ?? ""} ${wcagLabel(r.tags)}`.toLowerCase().includes(q)) return false;
    switch (filter) {
      case "changed":
        return r.id in a.rules;
      case "running":
        return runs(r, a);
      case "code":
        return r.source === "code";
      case "preview":
        return r.source !== "code";
    }
    return true;
  });
  const groups: { title: string; note: string; rules: RuleInfo[] }[] = [
    { title: "In the code", note: "Checked on the changed lines of every UI file, without a preview.", rules: shown.filter((r) => r.source === "code") },
    { title: "In the preview, Dogumentor's own", note: "Checked on the rendered preview.", rules: shown.filter((r) => r.source === "preview") },
    { title: `In the preview, axe-core ${axeVersion}`, note: "Checked on the rendered preview, with the project's CSS.", rules: shown.filter((r) => r.source === "axe") },
  ];
  const option = (key: keyof A11ySettings, label: string, hint: string) => (
    <label className="flex items-start gap-2">
      <Checkbox className="mt-0.5" checked={a[key] as boolean} onCheckedChange={(v) => update({ ...a, [key]: v === true })} />
      <span className="grid gap-0.5">
        {label}
        <span className="text-muted-foreground text-xs">{hint}</span>
      </span>
    </label>
  );

  return (
    <section className="grid gap-5 text-sm">
      <div className="grid gap-1">
        <h2 className="text-base font-semibold">Accessibility checks</h2>
        <p className="text-muted-foreground">
          Code review checks the changed lines of UI files in two ways. <b>In the code</b>, always: names, labels, roles,
          ARIA and keyboard use, shown in the file's header. <b>In the preview</b>, when you open one: axe-core with your
          project's real CSS, which adds contrast and target size. Problems that were there before the change are listed
          apart from new ones.
        </p>
      </div>
      <div className="grid grid-cols-2 gap-4">
        <div className="grid gap-2">
          <span className="font-medium">WCAG version</span>
          <RadioGroup value={a.version} onValueChange={(v) => update({ ...a, version: v as WcagVersion })} className="flex gap-4">
            {(["2.1", "2.2"] as const).map((v) => (
              <div key={v} className="flex items-center gap-2">
                <RadioGroupItem value={v} id={`wcag-${v}`} />
                <Label htmlFor={`wcag-${v}`} className="font-normal">
                  WCAG {v}
                </Label>
              </div>
            ))}
          </RadioGroup>
        </div>
        <div className="grid gap-2">
          <span className="font-medium">Level</span>
          <RadioGroup value={a.level} onValueChange={(v) => update({ ...a, level: v as WcagLevel })} className="flex gap-4">
            {(["A", "AA", "AAA"] as const).map((v) => (
              <div key={v} className="flex items-center gap-2">
                <RadioGroupItem value={v} id={`level-${v}`} />
                <Label htmlFor={`level-${v}`} className="font-normal">
                  {v}
                </Label>
              </div>
            ))}
          </RadioGroup>
        </div>
      </div>
      <div className="grid gap-2">
        <span className="font-medium">Options</span>
        {option("bestPractice", "Best-practice rules", "axe rules that aren't WCAG requirements but often catch real problems, such as heading order.")}
        {option("experimental", "Experimental rules", "axe rules still being tested; expect more false alarms.")}
        {option("autoCheck", "Check previews when they open", "Otherwise press Check in the preview.")}
        {option("everyWidth", "Check previews at every width", "360, 768 and 1280 px, instead of only the width shown. Slower.")}
        {option("showExisting", "Show problems that were there before the change", "Listed apart from new ones. In previews, the old version is then checked too, but only when the new one has problems and only for the rules that found them. When this is off, every problem is listed and the old version isn't checked.")}
      </div>
      <div className="grid gap-2">
        <span className="font-medium">Rules</span>
        <p className="text-muted-foreground text-xs">
          Each rule is a warning or a note by default, depending on how serious its problems are, and axe rules run when
          they belong to the WCAG version and level above. Pick a level to override that: <b>off</b> never runs a rule,
          and a note or warning runs it at any level.
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <Input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search rules" aria-label="Search rules" className="h-8 max-w-60 text-xs" />
          <select
            aria-label="Show"
            value={filter}
            onChange={(e) => setFilter(e.target.value as RuleFilter)}
            className="bg-background h-8 rounded-md border px-2 text-xs"
          >
            <option value="all">All rules ({all.length})</option>
            <option value="running">Rules that run</option>
            <option value="changed">Rules you changed ({Object.keys(a.rules).length})</option>
            <option value="code">Code checks</option>
            <option value="preview">Preview checks</option>
          </select>
          {Object.keys(a.rules).length > 0 && (
            <Button variant="ghost" size="sm" className="ml-auto" onClick={() => update({ ...a, rules: {} })}>
              Reset all rules
            </Button>
          )}
        </div>
        {groups.map(
          (g) =>
            g.rules.length > 0 && (
              <div key={g.title} className="grid gap-1">
                <h3 className="mt-2 text-sm font-medium">{g.title}</h3>
                <p className="text-muted-foreground text-xs">{g.note}</p>
                <ul className="divide-y rounded-md border">
                  {g.rules.map((r) => (
                    <RuleRow key={r.id} rule={r} settings={a} onChange={(l) => setRule(r.id, l)} />
                  ))}
                </ul>
              </div>
            ),
        )}
        {shown.length === 0 && <p className="text-muted-foreground text-xs">No rules match.</p>}
      </div>
    </section>
  );
}

function RuleRow({ rule, settings, onChange }: { rule: RuleInfo; settings: A11ySettings; onChange: (l: RuleLevel | "default") => void }) {
  const set = settings.rules[rule.id];
  const running = runs(rule, settings);
  const wcag = wcagLabel(rule.tags);
  return (
    <li className={cn("grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-0.5 px-3 py-2", !running && "opacity-60")}>
      <div className="grid min-w-0 gap-0.5">
        <span className="flex flex-wrap items-center gap-1.5">
          <span className="text-sm">{rule.help}</span>
          {wcag && <Badge variant="secondary" className="h-4 px-1.5 text-[10px]">{wcag}</Badge>}
        </span>
        <span className="text-muted-foreground flex flex-wrap items-center gap-x-2 text-xs">
          <code>{rule.id}</code>
          <span>{rule.impact}</span>
          {!running && <span>{set === "off" ? "off" : "not run at this level"}</span>}
          {rule.url && (
            <button type="button" className="underline" onClick={() => Browser.OpenURL(rule.url!)}>
              About this rule
            </button>
          )}
        </span>
      </div>
      <select
        aria-label={`Level for ${rule.id}`}
        value={set ?? "default"}
        onChange={(e) => onChange(e.target.value as RuleLevel | "default")}
        className={cn("bg-background h-7 rounded-md border px-2 text-xs", set && "border-primary")}
      >
        <option value="default">Default ({defaultLevel(rule.impact)})</option>
        <option value="off">Off</option>
        <option value="note">Note</option>
        <option value="warning">Warning</option>
      </select>
    </li>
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
          {state.available && state.blocked && <p className="text-muted-foreground text-xs">{state.blocked}</p>}
        </>
      )}
    </section>
  );
}
