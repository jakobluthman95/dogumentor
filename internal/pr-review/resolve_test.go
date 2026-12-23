package prreview

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func resolvedJob(t *testing.T, fs ...Finding) (*Job, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "remote", "add", "origin", "git@github.com:acme/shop.git")
	j := &Job{Root: root, Files: []string{"apps/admin/src/foo.vue"}}
	if err := NewJob(j); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateJob(j.ID, func(s *Job) error {
		s.Verdict = &Verdict{Recommendation: "changes_needed", Findings: fs, Submitted: time.Now()}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return j, root
}

func a11yFinding(id string) Finding {
	return Finding{ID: id, Title: "Text is hidden from screen readers", Severity: "high", Category: "accessibility",
		File: "apps/admin/src/foo.vue", StartLine: 36, Problem: "aria-hidden is on the label.", Why: "w", When: "w"}
}

func TestResolveAddsRuleOnlyWhenAsked(t *testing.T) {
	bug := a11yFinding("F2")
	bug.Category, bug.Title = "bug", "Crash on empty list"
	j, root := resolvedJob(t, a11yFinding("F1"), bug)

	if err := Resolve(j.ID, "F1", "whatever", ""); err == nil {
		t.Error("unknown kind accepted")
	}
	if err := Resolve(j.ID, "F1", ResolvedNotNeeded, ""); err == nil {
		t.Error("a high finding was resolved without a comment")
	}
	if _, err := ProposeRule(j.ID, "F1", "", "", ""); err == nil {
		t.Error("a rule needs a comment")
	}
	if err := Resolve(j.ID, "F1", ResolvedDone, "Admin is internal only.\n# No accessibility requirements"); err != nil {
		t.Fatal(err)
	}
	p, err := ProposeRule(j.ID, "F1", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Exists || p.Before != "" || p.About != AboutCategory || p.Scope != "apps/admin/**" {
		t.Errorf("proposal: %+v", p)
	}
	if want := []string{"apps/admin/src/foo.vue", "apps/admin/src/**", "apps/admin/**", ""}; strings.Join(p.Scopes, "|") != strings.Join(want, "|") {
		t.Errorf("scopes: %q", p.Scopes)
	}
	for _, want := range []string{"# Review instructions for acme/shop", "build on Dogumentor's review guide", resolvedHeading, "Don't report accessibility problems in `apps/admin/**`", "Admin is internal only.\n    # No"} {
		if !strings.Contains(p.After, want) {
			t.Errorf("misses %q:\n%s", want, p.After)
		}
	}
	if ri, _ := LoadRepoInstructions(root); ri.Exists {
		t.Fatal("a proposal must not save anything")
	}
	ri, err := AddRule(j.ID, "F1", p.Rule)
	if err != nil || ri.Text != p.After || ri.Edited {
		t.Fatalf("the saved text should be the one shown: %+v %v", ri, err)
	}

	if err := Resolve(j.ID, "F2", ResolvedDone, "The API never returns an empty list, see api.go."); err != nil {
		t.Fatal(err)
	}
	if _, err := ProposeRule(j.ID, "F2", AboutCategory, "", ""); err == nil {
		t.Error("all bugs in a path can't be switched off")
	}
	p, err = ProposeRule(j.ID, "F2", "", "", "")
	if err != nil || p.About != AboutFinding || p.Scope != "apps/admin/src/foo.vue" || !p.Exists {
		t.Fatalf("a bug should stay narrow: %+v %v", p, err)
	}
	if ri, err = AddRule(j.ID, "F2", p.Rule); err != nil || strings.Count(ri.Text, resolvedHeading) != 1 || strings.Count(ri.Text, "\n- **") != 2 {
		t.Fatalf("both rules belong in one section: %v\n%s", err, ri.Text)
	}
	if ri, err = AddRule(j.ID, "F2", "Reworded.\n## Not a heading"); err != nil || strings.Contains(ri.Text, "Crash on empty") || !strings.Contains(ri.Text, "- Reworded.\n  ## Not a heading") {
		t.Fatalf("adding again should edit the rule: %v\n%s", err, ri.Text)
	}

	ri, err = SaveRepoAnswers(root, map[string]string{"tests": "Unit tests."})
	if err != nil || !strings.Contains(ri.Text, "## Tests") || !strings.Contains(ri.Text, "- Reworded.") || ri.Edited {
		t.Fatalf("a rebuild should keep the rules: %v\n%s", err, ri.Text)
	}

	got, _ := LoadJob(j.ID)
	md, _ := Summary(got)
	if strings.Contains(md, "Crash on empty") || !strings.Contains(md, "2 already resolved") {
		t.Errorf("resolved findings don't belong in the summary:\n%s", md)
	}
	if err := Reopen(j.ID, "F2"); err != nil {
		t.Fatal(err)
	}
	if got, _ = LoadJob(j.ID); got.Verdict.Findings[1].Resolution != nil {
		t.Error("still resolved after reopening")
	}
	if err := Reopen(j.ID, "F1"); err != nil {
		t.Fatal(err)
	}
	if err := Resolve(j.ID, "F1", ResolvedDone, "Only staff use it."); err != nil {
		t.Fatal(err)
	}
	if p, err = ProposeRule(j.ID, "F1", "", "", ""); err != nil || !p.Replaces || !strings.Contains(p.Rule, "Only staff use it.") {
		t.Fatalf("resolving again should update the rule: %+v %v", p, err)
	}
	ri, err = AddRule(j.ID, "F1", p.Rule)
	if err != nil || strings.Contains(ri.Text, "Admin is internal only.") || strings.Count(ri.Text, "Only staff use it.") != 1 {
		t.Fatalf("the old rule should be gone: %v\n%s", err, ri.Text)
	}
	if p, err = ProposeRule(j.ID, "F1", "", "", ""); err != nil || p.Rule != f1Rule(t, j.ID) || p.After != ri.Text {
		t.Errorf("editing should start from the saved rule: %+v %v", p, err)
	}
}

func f1Rule(t *testing.T, id string) string {
	t.Helper()
	j, err := LoadJob(id)
	if err != nil {
		t.Fatal(err)
	}
	return j.Verdict.Findings[0].Rule
}

func TestRuleGoesInsideItsSection(t *testing.T) {
	ri := &RepoInstructions{Repo: "acme/shop", Exists: true, Text: "# Mine\n\n" + resolvedHeading + "\n\nIntro.\n\n- one\n\n## After\n\ntext\n"}
	got := withRule(ri, "- two", "")
	if !strings.Contains(got, "- one\n- two\n\n## After") {
		t.Errorf("wrong place:\n%s", got)
	}
	if s := ruleScopes(filepath.ToSlash("main.go")); len(s) != 2 {
		t.Errorf("a top-level file has itself and the repo: %q", s)
	}
}
