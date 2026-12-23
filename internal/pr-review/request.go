package prreview

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/setup"
	"github.com/jakobluthman95/dogumentor/skills"
)

// GuideOverride is where a user's own copy of the review guide goes.
func GuideOverride() string { return filepath.Join(setup.ConfigDir(), "review", "code-review.md") }

// Guide is the review guide agents follow: the user's own copy when there is
// one, else the one bundled with the skill.
func Guide() (text, source string) {
	if b, err := os.ReadFile(GuideOverride()); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		return string(b), GuideOverride()
	}
	b, _ := skills.FS.ReadFile("dogumentor/code-review.md")
	return string(b), "bundled"
}

// WriteGuide copies the review guide into the review's context folder, so
// any agent can read it, with or without the skill.
func WriteGuide(j *Job) (string, error) {
	text, _ := Guide()
	p := filepath.Join(ContextDir(j.ID), "code-review.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	return p, os.WriteFile(p, []byte(text), 0o600)
}

// WriteYours copies the user's own instructions for the repo, as they are
// now, into the review's context folder.
func WriteYours(j *Job) error {
	ri, err := LoadRepoInstructions(j.Root)
	if err != nil || !ri.Exists {
		return nil
	}
	p := filepath.Join(ContextDir(j.ID), "your-instructions.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p, []byte(ri.Text), 0o600); err != nil {
		return err
	}
	j.Yours = &YourInstructions{Repo: ri.Repo, Path: p}
	return nil
}

// PhaseOne is everything the agent must follow in this review, in the
// order that wins when two disagree.
func PhaseOne(j *Job) string {
	ctx := j.Context
	if ctx == "" {
		ctx = ContextDir(j.ID)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Instructions for review %s\n\nFollow these in this order. When two disagree, the earlier one wins.\n", j.ID)
	n := 0
	section := func(title string) {
		n++
		fmt.Fprintf(&b, "\n## %d. %s\n\n", n, title)
	}
	if note := strings.TrimSpace(j.Note); note != "" {
		section("From the user, for this review")
		b.WriteString(note + "\n")
	}
	if j.Yours != nil {
		if text, err := os.ReadFile(j.Yours.Path); err == nil && strings.TrimSpace(string(text)) != "" {
			section("The user's instructions for " + j.Yours.Repo)
			b.WriteString(strings.TrimSpace(demote(string(text))) + "\n")
		}
	}
	if j.Previous != "" {
		section("What the user decided in earlier reviews of this branch")
		fmt.Fprintf(&b, "%s lists the earlier findings and what came of each. Read it now: don't report a finding again that the user resolved, and check whether the open ones are fixed.\n", filepath.Join(ctx, "history.md"))
	}
	guide := filepath.Join(ctx, "code-review.md")
	if len(j.Instructions) == 0 {
		section("The review guide")
		fmt.Fprintf(&b, "%s says how to review, what to look for, how to report each step, and how to build the verdict. Read it now if you haven't. The repo has no instruction files of its own, so follow the conventions of the code around the change.\n", guide)
	} else {
		section("The repo's instruction files and the review guide, together")
		b.WriteString("Use these as one set of instructions, and check every file against both. A topic that only one of them covers still counts. If they contradict each other, the repo's files decide what the code should look like, and the guide decides how you review, report and build the verdict.\n\n")
		fmt.Fprintf(&b, "The review guide: %s. Read it now if you haven't.\n\n", guide)
		b.WriteString("The repo's files, copied from the base branch. Read each one, and follow it only for the paths it applies to:\n\n")
		for _, in := range j.Instructions {
			scope := "the whole repo"
			if in.AppliesTo != "" {
				scope = in.AppliesTo
			}
			fmt.Fprintf(&b, "- %s (applies to %s)\n", filepath.Join(ctx, "instructions", filepath.FromSlash(in.Path)), scope)
		}
	}
	b.WriteString("\n## Next\n\nRead files.md, pr.md")
	if j.PR > 0 {
		b.WriteString(", comments.md and checks.md")
	}
	fmt.Fprintf(&b, " in %s. Then call review_progress with phase \"review\" right away, before you open the changes, so the user sees that you've started. Report each check with review_progress as soon as you finish it. The user follows along live, so don't save them up for the end. When every file is done, call review_progress with phase \"verdict\", then submit_verdict.\n", ctx)
	return b.String()
}

func demote(md string) string {
	lines := strings.Split(md, "\n")
	fence := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fence = !fence
		}
		if !fence && strings.HasPrefix(l, "#") {
			lines[i] = "##" + l
		}
	}
	return strings.Join(lines, "\n")
}

// RequestText is the message that asks an agent to review a change and
// report through the Dogumentor tools.
func RequestText(j *Job) string {
	var b strings.Builder
	subject := "the changes in " + j.Root
	if j.PR > 0 {
		subject = fmt.Sprintf("pull request %s#%d (%q)", j.Repo, j.PR, j.Title)
	}
	ctx := j.Context
	if ctx == "" {
		ctx = ContextDir(j.ID)
	}
	fmt.Fprintf(&b, "Dogumentor asks you to review %s. The user started this review in the Dogumentor app and follows it there; they aren't waiting in this chat.\n\n", subject)
	fmt.Fprintf(&b, "Start by calling start_review with the review id: it hands you the instructions for this review, in the order to follow them. If you don't have that tool, read %s first", filepath.Join(ctx, "code-review.md"))
	if j.Yours != nil {
		fmt.Fprintf(&b, ", then the user's instructions in %s (they come before the repo's own and the guide)", j.Yours.Path)
	}
	b.WriteString(". Then follow the review guide step by step: it says what to read, what to look for, how to report each step with review_progress, and how to build the verdict for submit_verdict. Don't change any file, and don't post anything on GitHub.\n\n")
	fmt.Fprintf(&b, "- Review id: %s\n", j.ID)
	fmt.Fprintf(&b, "- Code: %s", j.Root)
	if j.PR > 0 {
		b.WriteString(" (a worktree of the pull request)")
	}
	fmt.Fprintf(&b, "\n- Compare with: git diff %s (the merge base with %s)\n", j.MergeBase, j.Base)
	fmt.Fprintf(&b, "- Context folder: %s (files.md, instructions.md, pr.md", ctx)
	if j.Yours != nil {
		b.WriteString(", your-instructions.md")
	}
	if j.Previous != "" {
		b.WriteString(", history.md")
	}
	if j.PR > 0 {
		b.WriteString(", comments.md, checks.md")
	}
	b.WriteString(")\n")
	fmt.Fprintf(&b, "- Files to review: %d", len(j.Files))
	if len(j.Excluded) > 0 {
		fmt.Fprintf(&b, " (%d more left out, listed in files.md)", len(j.Excluded))
	}
	b.WriteString("\n")
	if note := strings.TrimSpace(j.Note); note != "" {
		b.WriteString("\n## From the user, for this review\n\nThese come before all other instructions.\n\n" + note + "\n")
	}
	b.WriteString("\n## Dogumentor's static checks\n\n")
	if len(j.Static) == 0 {
		b.WriteString("Nothing found in the added lines.\n")
	} else {
		b.WriteString("Already shown to the user. Confirm or dismiss each one in the verdict's static list; don't repeat them as findings.\n\n")
		for _, s := range j.Static {
			where := s.File
			if s.Line > 0 {
				where = fmt.Sprintf("%s:%d", s.File, s.Line)
			}
			if where != "" {
				where = " " + where
			}
			fmt.Fprintf(&b, "- %s [%s, %s]%s: %s\n", s.ID, s.Severity, s.Rule, where, s.Message)
		}
	}
	return b.String()
}
