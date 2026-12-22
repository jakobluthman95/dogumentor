package prreview

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

var (
	recommendationLabel = map[string]string{
		"approve":                  "✅ Approve",
		"approve_with_suggestions": "💡 Approve with suggestions",
		"needs_closer_look":        "🔍 Needs a closer look",
		"changes_needed":           "🛑 Changes needed",
	}
	riskLabel     = map[string]string{"low": "🟢 Low", "medium": "🟡 Medium", "high": "🔴 High"}
	severityLabel = map[string]string{"critical": "🔴 Critical", "high": "🟠 High", "medium": "🟡 Medium", "low": "⚪ Low"}
)

// Summary renders a finished review as Markdown for a pull request comment.
func Summary(j *Job) (string, error) {
	v := j.Verdict
	if v == nil {
		return "", errors.New("the review has no verdict yet")
	}
	var b strings.Builder
	b.WriteString("## 🤖 Code review\n\n")
	if j.Approval != nil && j.Approval.By == ByUser {
		b.WriteString("**Recommendation:** ✅ Approve — every finding from the review has been dealt with.\n\n")
	} else {
		fmt.Fprintf(&b, "**Recommendation:** %s — %s\n\n", label(recommendationLabel, v.Recommendation), v.Reason)
	}
	fmt.Fprintf(&b, "**Risk:** %s — %s\n\n", label(riskLabel, v.Risk.Level), v.Risk.Reason)
	b.WriteString("### Overview\n\n" + strings.TrimSpace(v.Overview) + "\n\n")
	if len(j.Checks) > 0 {
		b.WriteString("### For a person to check\n\n")
		for _, c := range j.Checks {
			box := "- [ ] "
			if !c.Done.IsZero() {
				box = "- [x] "
			}
			b.WriteString(box + c.Text + "\n")
		}
		b.WriteString("\n")
	}
	var open []Finding
	for _, f := range v.Findings {
		if f.Resolution == nil {
			open = append(open, f)
		}
	}
	fmt.Fprintf(&b, "### Findings (%d)\n\n", len(open))
	if len(v.Findings) == 0 {
		b.WriteString("No findings.\n\n")
	} else if n := len(v.Findings) - len(open); n > 0 {
		fmt.Fprintf(&b, "%d already resolved and left out.\n\n", n)
	}
	for _, f := range sortedFindings(open) {
		where := fmt.Sprintf("%s:%d", f.File, f.StartLine)
		if f.EndLine > f.StartLine {
			where += fmt.Sprintf("-%d", f.EndLine)
		}
		fmt.Fprintf(&b, "#### %s · %s · `%s`\n\n**%s**\n\n%s\n\n", label(severityLabel, f.Severity), f.Category, where, f.Title, strings.TrimSpace(f.Problem))
		fmt.Fprintf(&b, "- **Why it matters:** %s\n- **When it goes wrong:** %s\n", oneLine(f.Why), oneLine(f.When))
		if f.Fix != "" {
			fmt.Fprintf(&b, "- **Fix:** %s\n", oneLine(f.Fix))
		}
		if f.Standard != "" {
			fmt.Fprintf(&b, "- **Rule:** %s\n", oneLine(f.Standard))
		}
		if s := f.Suggestion; s != nil {
			lang := strings.TrimPrefix(filepath.Ext(f.File), ".")
			fmt.Fprintf(&b, "\nSuggested change%s:\n\n```%s\n%s\n```\n", optional(": ", s.Description), lang, s.Replacement)
		}
		b.WriteString("\n")
	}
	var confirmed []string
	static := map[string]StaticFinding{}
	for _, s := range j.Static {
		static[s.ID] = s
	}
	for _, n := range v.Static {
		if s, ok := static[n.ID]; ok && n.Verdict == "confirmed" {
			where := s.File
			if s.Line > 0 {
				where = fmt.Sprintf("%s:%d", s.File, s.Line)
			}
			confirmed = append(confirmed, fmt.Sprintf("- %s `%s`%s", s.Message, where, optional(" — ", n.Note)))
		}
	}
	if len(confirmed) > 0 {
		b.WriteString("### Static checks\n\n" + strings.Join(confirmed, "\n") + "\n\n")
	}
	c := v.Coverage
	fmt.Fprintf(&b, "### Coverage\n\nReviewed %d of %d files.", c.Reviewed, c.Total)
	if len(j.Excluded) > 0 {
		fmt.Fprintf(&b, " %d generated or lock files left out.", len(j.Excluded))
	}
	if n := len(j.Unchanged); n > 0 {
		fmt.Fprintf(&b, " %d more reviewed earlier and unchanged since.", n)
	}
	b.WriteString("\n")
	for _, s := range c.Skipped {
		fmt.Fprintf(&b, "- Skipped `%s`: %s\n", s.Path, s.Reason)
	}
	commit := j.Commit
	if len(commit) > 9 {
		commit = commit[:9]
	}
	fmt.Fprintf(&b, "\n_Reviewed at %s%s, with Dogumentor._\n", commit, optional(" by ", j.Agent))
	if v.ByAuthor {
		b.WriteString("\n_The agent that reviewed this also wrote some of these changes._\n")
	}
	return b.String(), nil
}

func sortedFindings(fs []Finding) []Finding {
	out := append([]Finding(nil), fs...)
	for i := 1; i < len(out); i++ {
		for k := i; k > 0 && severityRank(out[k].Severity) < severityRank(out[k-1].Severity); k-- {
			out[k], out[k-1] = out[k-1], out[k]
		}
	}
	return out
}

func label(m map[string]string, k string) string {
	if l, ok := m[k]; ok {
		return l
	}
	return k
}

func optional(prefix, s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return ""
	}
	return prefix + s
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
