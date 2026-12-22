import { useEffect, useState } from "react";
import { toast } from "sonner";
import { BellRing, FilePen, Loader2, Plus, RotateCcw, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { GitHubCliCard } from "@/components/github-cli-card";
import { errorMessage, PRService } from "@/lib/api";

type Row = { repo: string; bases: string };

export function ReviewRequestSettings() {
  const [rows, setRows] = useState<Row[] | null>(null);
  const [minutes, setMinutes] = useState("10");
  const [notify, setNotify] = useState(true);
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    PRService.Watch().then((w) => {
      setRows((w.repos ?? []).map((r) => ({ repo: r.repo, bases: (r.bases ?? []).join(", ") })));
      setMinutes(String(w.minutes || 10));
      setNotify(w.notify !== false);
    });
    PRService.WatchSuggestions().then((s) => setSuggestions(s ?? []));
  }, []);

  function edit(next: Row[]) {
    setRows(next);
    setDirty(true);
  }

  async function save() {
    setSaving(true);
    try {
      await PRService.SaveWatch({
        minutes: Math.max(2, Number(minutes) || 10),
        notify,
        repos: (rows ?? []).map((r) => ({
          repo: r.repo,
          bases: r.bases
            .split(",")
            .map((b) => b.trim())
            .filter(Boolean),
        })),
      });
      setDirty(false);
      toast.success("Saved. Dogumentor checks for review requests now.");
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  if (!rows) return <Loader2 className="text-muted-foreground animate-spin" />;
  const listed = new Set(rows.map((r) => r.repo.toLowerCase()));
  const unused = suggestions.filter((s) => !listed.has(s.toLowerCase()));

  return (
    <section className="grid gap-5 text-sm">
      <div className="grid gap-1">
        <h2 className="text-base font-semibold">Review requests</h2>
        <p className="text-muted-foreground">
          Dogumentor checks GitHub for pull requests that ask you for a review, only in the repos below and only for
          the branches they&apos;re to be merged into. New ones show under Code review and as a desktop notification.
        </p>
      </div>
      <GitHubCliCard />

      <div className="grid gap-2">
        <Label>Watched repos</Label>
        {rows.length === 0 && (
          <p className="text-muted-foreground text-xs">Nothing is checked until you add a repo.</p>
        )}
        {rows.map((r, i) => (
          <div key={i} className="flex items-center gap-2">
            <Input
              className="h-8 w-56"
              placeholder="owner/name"
              value={r.repo}
              aria-label="Repo"
              onChange={(e) => edit(rows.map((x, j) => (j === i ? { ...x, repo: e.target.value } : x)))}
            />
            <Input
              className="h-8 flex-1"
              placeholder="Any branch (or e.g. main, release/*)"
              value={r.bases}
              aria-label="Branches PRs are merged into"
              onChange={(e) => edit(rows.map((x, j) => (j === i ? { ...x, bases: e.target.value } : x)))}
            />
            <Button variant="ghost" size="icon-sm" aria-label="Remove" onClick={() => edit(rows.filter((_, j) => j !== i))}>
              <Trash2 />
            </Button>
          </div>
        ))}
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => edit([...rows, { repo: "", bases: "" }])}>
            <Plus />
            Add a repo
          </Button>
          {unused.map((s) => (
            <Button key={s} variant="ghost" size="sm" className="text-muted-foreground" onClick={() => edit([...rows, { repo: s, bases: "" }])}>
              <Plus />
              {s}
            </Button>
          ))}
        </div>
        <p className="text-muted-foreground text-xs">
          Branches are the ones a PR is to be merged into, separated by commas; <code>*</code> matches any part of a
          name. Leave them empty to include every PR in the repo.
        </p>
      </div>

      <div className="flex flex-wrap items-center gap-4">
        <div className="flex items-center gap-2">
          <Label htmlFor="pr-minutes">Check every</Label>
          <Input
            id="pr-minutes"
            type="number"
            min={2}
            className="h-8 w-20"
            value={minutes}
            onChange={(e) => {
              setMinutes(e.target.value);
              setDirty(true);
            }}
          />
          <span className="text-muted-foreground">minutes</span>
        </div>
        <label className="flex items-center gap-2">
          <Checkbox
            checked={notify}
            onCheckedChange={(v) => {
              setNotify(v === true);
              setDirty(true);
            }}
          />
          Desktop notification for each new request
        </label>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => PRService.TestNotification().catch((err) => toast.error(errorMessage(err)))}
        >
          <BellRing />
          Send a test
        </Button>
      </div>

      <div>
        <Button onClick={save} disabled={!dirty || saving}>
          {saving && <Loader2 className="animate-spin" />}
          Save
        </Button>
      </div>

      <ReviewGuideSettings />
    </section>
  );
}

function ReviewGuideSettings() {
  const [guide, setGuide] = useState<{ custom: boolean; path: string } | null>(null);
  const load = () => PRService.ReviewGuide().then(setGuide);
  useEffect(() => {
    load();
  }, []);

  return (
    <div className="grid gap-2 border-t pt-5">
      <h3 className="font-medium">Agent review guide</h3>
      <p className="text-muted-foreground">
        What agents follow when you start an Agent review: what to read first, what to look for, how to rate severity
        and risk, and the verdict&apos;s shape. It&apos;s used together with the repo&apos;s own instruction files.{" "}
        {guide?.custom ? (
          <>
            They get <b className="text-foreground">your own copy</b> at <code className="break-all">{guide.path}</code>.
          </>
        ) : (
          "They get the guide that comes with Dogumentor."
        )}{" "}
        The verdict&apos;s format is checked by Dogumentor, so keep the field names the same when you edit it.
      </p>
      <div className="flex gap-2">
        <Button
          variant="outline"
          size="sm"
          onClick={() => PRService.CustomizeGuide().then(load, (err) => toast.error(errorMessage(err)))}
        >
          <FilePen />
          {guide?.custom ? "Edit your guide" : "Customize the guide"}
        </Button>
        {guide?.custom && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() =>
              PRService.ResetGuide().then(() => {
                toast.success("Agents get the bundled guide again");
                load();
              }, (err) => toast.error(errorMessage(err)))
            }
          >
            <RotateCcw />
            Use the bundled guide
          </Button>
        )}
      </div>
    </div>
  );
}
