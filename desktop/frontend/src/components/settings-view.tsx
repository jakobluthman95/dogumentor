import { useEffect, useState } from "react";
import { toast } from "sonner";
import { ArrowRight, Loader2, Plus, Sparkles, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  CodeReviewService,
  errorMessage,
  type RepoStatus,
  type Rule,
} from "@/lib/api";
import { patternToText, textToPattern } from "@/lib/rule-text";
import { RepoInstructionsSummary } from "@/components/repo-review-instructions";

export function BranchSettings({
  onReposChanged,
}: {
  onReposChanged: () => void;
}) {
  const [repos, setRepos] = useState<RepoStatus[] | null>(null);

  const load = () => CodeReviewService.Repos().then((r) => setRepos(r ?? []));
  useEffect(() => {
    load();
  }, []);

  return (
    <div className="grid gap-6">
      <section className="grid gap-3 text-sm">
        <h2 className="text-base font-semibold">
          Which branch a code review compares with
        </h2>
        <p>
          A code review shows what your branch changes compared with the branch
          it will be merged into, its <b>base</b>, just like a pull request
          does. Dogumentor works out the base by itself, in this order:
        </p>
        <ol className="text-muted-foreground grid list-decimal gap-1 pl-5">
          <li>
            If the branch has an open pull request, the branch the pull request
            targets.
          </li>
          <li>
            If you picked a base in an earlier review of this branch, that one.
          </li>
          <li>
            Otherwise, the first rule below that matches the branch's name.
          </li>
          <li>
            If no rule matches, the repo's main branch (such as main or
            develop).
          </li>
        </ol>
        <p>
          <b>Rules are only needed</b> in repos where different kinds of
          branches merge into different places. For example, mobile
          branches may merge into <code>mobile/develop</code> and everything
          else into <code>main</code>. The rule for that is "branch name
          contains <code>mobile</code> → compare with{" "}
          <code>mobile/develop</code>".
        </p>
        <p className="text-muted-foreground">
          <b>Suggest rules</b> looks at the repo's merged pull requests to
          propose them. You can always pick a different base at the top of a
          review, and it's remembered for that branch.
        </p>
        <p className="text-muted-foreground">
          <b>Agent review instructions</b>, under each repo, tell agents how to
          review that repo: what matters most, what blocks a merge, and what to
          leave alone. They come before the repo's own instruction
          files and Dogumentor's review guide, which are used together.
        </p>
      </section>
      {!repos ? (
        <Loader2 className="text-muted-foreground animate-spin" />
      ) : repos.length === 0 ? (
        <p className="text-muted-foreground text-sm">
          Add a project in Code review (on the rail, ⌘3) first.
        </p>
      ) : (
        repos.map((r) => (
          <RepoRules
            key={r.path}
            repo={r}
            onSaved={load}
            onRemove={async () => {
              await CodeReviewService.RemoveRepo(r.path);
              load();
              onReposChanged();
            }}
          />
        ))
      )}
    </div>
  );
}

type Row = { text: string; base: string; seen?: number };

function RepoRules({
  repo,
  onSaved,
  onRemove,
}: {
  repo: RepoStatus;
  onSaved: () => void;
  onRemove: () => void;
}) {
  const [rows, setRows] = useState<Row[] | null>(null);
  const [suggesting, setSuggesting] = useState(false);
  const [dirty, setDirty] = useState(false);

  useEffect(() => {
    CodeReviewService.Rules(repo.path).then((r) =>
      setRows(
        (r ?? []).map((x) => ({
          text: patternToText(x.pattern),
          base: x.base,
          seen: x.seen,
        })),
      ),
    );
  }, [repo.path]);

  function edit(next: Row[]) {
    setRows(next);
    setDirty(true);
  }

  async function suggest() {
    setSuggesting(true);
    try {
      const found = (await CodeReviewService.SuggestRules(repo.path)) ?? [];
      const have = new Set((rows ?? []).map((r) => textToPattern(r.text)));
      const fresh = found.filter((r) => !have.has(r.pattern));
      if (fresh.length === 0)
        toast.info("No new rules found in the repo's merged pull requests.");
      else
        edit([
          ...(rows ?? []),
          ...fresh.map((r) => ({
            text: patternToText(r.pattern),
            base: r.base,
            seen: r.seen,
          })),
        ]);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setSuggesting(false);
    }
  }

  async function save() {
    const rules: Rule[] = (rows ?? [])
      .filter((r) => r.text.trim() && r.base.trim())
      .map((r) => ({
        pattern: textToPattern(r.text),
        base: r.base.trim(),
        seen: r.seen ?? 0,
      }));
    try {
      await CodeReviewService.SaveRules(repo.path, rules);
      setDirty(false);
      toast.success("Rules saved");
      onSaved();
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <section className="grid gap-3 rounded-lg border p-4 text-sm">
      <div className="flex items-start gap-2">
        <div className="grid min-w-0 gap-0.5">
          <span className="font-medium">{repo.name}</span>
          {repo.branch && (
            <span className="text-muted-foreground text-xs">
              Right now <code>{repo.branch}</code> is compared with{" "}
              <code>{repo.base}</code>
            </span>
          )}
        </div>
        <Button
          variant="ghost"
          size="sm"
          className="ml-auto"
          onClick={onRemove}
        >
          Remove from the list
        </Button>
      </div>
      {!rows ? (
        <Loader2 className="text-muted-foreground animate-spin" />
      ) : (
        <>
          {rows.length === 0 ? (
            <p className="text-muted-foreground">
              No rules, so every branch is compared with the main branch.
            </p>
          ) : (
            <div className="grid gap-2">
              <div className="text-muted-foreground grid grid-cols-[1fr_auto_1fr_auto] items-center gap-2 text-xs">
                <span>Branch name contains</span>
                <span />
                <span>Compare with</span>
                <span />
              </div>
              {rows.map((r, i) => (
                <div
                  key={i}
                  className="grid grid-cols-[1fr_auto_1fr_auto] items-center gap-2"
                >
                  <Input
                    className="h-8 font-mono text-xs"
                    placeholder="mobile"
                    value={r.text}
                    onChange={(e) =>
                      edit(
                        rows.map((x, j) =>
                          j === i ? { ...x, text: e.target.value } : x,
                        ),
                      )
                    }
                  />
                  <ArrowRight className="text-muted-foreground size-4" />
                  <Input
                    className="h-8 font-mono text-xs"
                    placeholder="mobile/develop"
                    value={r.base}
                    onChange={(e) =>
                      edit(
                        rows.map((x, j) =>
                          j === i ? { ...x, base: e.target.value } : x,
                        ),
                      )
                    }
                  />
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    onClick={() => edit(rows.filter((_, j) => j !== i))}
                    aria-label="Remove rule"
                  >
                    <Trash2 />
                  </Button>
                </div>
              ))}
            </div>
          )}
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => edit([...rows, { text: "", base: "" }])}
            >
              <Plus />
              Add rule
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={suggesting}
              onClick={suggest}
            >
              {suggesting ? <Loader2 className="animate-spin" /> : <Sparkles />}
              Suggest rules
            </Button>
            <Button
              size="sm"
              className="ml-auto"
              disabled={!dirty}
              onClick={save}
            >
              Save
            </Button>
          </div>
        </>
      )}
      <RepoInstructionsSummary root={repo.path} name={repo.name} />
    </section>
  );
}
