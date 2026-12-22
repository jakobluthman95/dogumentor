package prreview

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

// How a finding was resolved.
const (
	ResolvedDone      = "resolved"
	ResolvedNotNeeded = "not_needed"
	// ResolvedApplied: the user applied the suggested change.
	ResolvedApplied = "applied"
)

// Resolution is the user's answer to a finding.
type Resolution struct {
	Kind    string    `json:"kind"`
	Comment string    `json:"comment,omitempty"`
	At      time.Time `json:"at"`
}

// Resolve marks a finding as dealt with. A critical or high one needs a
// comment, unless its suggestion was applied.
func Resolve(id, findingID, kind, comment string) error {
	if kind != ResolvedDone && kind != ResolvedNotNeeded {
		return fmt.Errorf("unknown way to resolve a finding: %q", kind)
	}
	_, err := UpdateJob(id, func(j *Job) error {
		f, err := verdictFinding(j, findingID)
		if err != nil {
			return err
		}
		comment = strings.TrimSpace(comment)
		applied := f.Suggestion != nil && !f.Suggestion.Applied.IsZero()
		if comment == "" && !applied && (f.Severity == "critical" || f.Severity == "high") {
			return fmt.Errorf("say why this %s finding is resolved", f.Severity)
		}
		f.Resolution = &Resolution{Kind: kind, Comment: comment, At: time.Now()}
		j.settle(time.Now())
		return nil
	})
	return err
}

// Reopen undoes Resolve. A rule already added to the repo's instructions stays.
func Reopen(id, findingID string) error {
	_, err := UpdateJob(id, func(j *Job) error {
		f, err := verdictFinding(j, findingID)
		if err != nil {
			return err
		}
		f.Resolution = nil
		j.settle(time.Now())
		return nil
	})
	return err
}

// What a rule keeps agents from reporting.
const (
	AboutFinding  = "finding"
	AboutCategory = "category"
)

// broadCategories may be switched off for a whole path. Bugs and security
// problems can only be dismissed one at a time.
var broadCategories = []string{"accessibility", "performance", "maintainability", "test", "style", "documentation", "dependency"}

// RuleProposal is a rule made from a resolved finding's comment, and the
// repo's instructions without and with it. Nothing is saved yet.
type RuleProposal struct {
	Repo   string `json:"repo"`
	Exists bool   `json:"exists"`
	// Replaces: the finding already has a rule there, which this one updates.
	Replaces bool   `json:"replaces"`
	Rule     string `json:"rule"`
	// About and Scope are what the rule covers; Scope is "" for the whole repo.
	About    string   `json:"about"`
	Scope    string   `json:"scope"`
	Scopes   []string `json:"scopes"`
	Category string   `json:"category"`
	// CanCategory: the finding's whole category may be left out.
	CanCategory bool   `json:"canCategory"`
	Before      string `json:"before"`
	After       string `json:"after"`
}

// ProposeRule suggests a rule for a resolved finding. With no about, it
// picks what the rule covers from the comment; rule is the user's own
// wording, if they changed it.
func ProposeRule(id, findingID, about, scope, rule string) (*RuleProposal, error) {
	j, f, err := commented(id, findingID)
	if err != nil {
		return nil, err
	}
	ri, err := LoadRepoInstructions(j.Root)
	if err != nil {
		return nil, err
	}
	p := &RuleProposal{Repo: ri.Repo, Exists: ri.Exists, Scopes: ruleScopes(f.File), Category: f.Category,
		CanCategory: slices.Contains(broadCategories, f.Category), Before: ri.Text}
	p.Replaces = hasRule(ri.Text, f.Rule)
	if about == "" {
		about, scope = guessRule(f, p.Scopes, p.CanCategory)
		if p.Replaces && strings.Contains(f.Rule, strings.Split(f.Resolution.Comment, "\n")[0]) {
			rule = f.Rule
			for _, a := range []string{AboutFinding, AboutCategory} {
				for _, s := range p.Scopes {
					if first, _, _ := strings.Cut(ruleText(f, a, s), "\n"); strings.HasPrefix(rule, first) {
						about, scope = a, s
					}
				}
			}
		}
	}
	if about != AboutFinding && (about != AboutCategory || !p.CanCategory) {
		return nil, fmt.Errorf("a rule can't cover %q for this finding", about)
	}
	if !slices.Contains(p.Scopes, scope) {
		return nil, fmt.Errorf("%q isn't a path of this finding", scope)
	}
	p.About, p.Scope = about, scope
	if p.Rule = tidyRule(rule); p.Rule == "" {
		p.Rule = ruleText(f, about, scope)
	}
	p.After = withRule(ri, p.Rule, f.Rule)
	return p, nil
}

// AddRule saves a rule from ProposeRule in the repo's instructions, and
// creates them when there are none.
func AddRule(id, findingID, rule string) (*RepoInstructions, error) {
	j, f, err := commented(id, findingID)
	if err != nil {
		return nil, err
	}
	if rule = tidyRule(rule); rule == "" {
		return nil, errors.New("the rule is empty")
	}
	_, md, metaPath, err := repoPaths(j.Root)
	if err != nil {
		return nil, err
	}
	ri, err := LoadRepoInstructions(j.Root)
	if err != nil {
		return nil, err
	}
	var meta repoMeta
	if b, err := os.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(b, &meta)
	}
	text := withRule(ri, rule, f.Rule)
	meta.Repo = ri.Repo
	if !ri.Exists || (meta.Built != "" && !ri.Edited) {
		meta.Built = hash(text)
	}
	if err := saveRepo(md, metaPath, text, meta); err != nil {
		return nil, err
	}
	if _, err := UpdateJob(id, func(j *Job) error {
		f, err := verdictFinding(j, findingID)
		if err == nil {
			f.Rule = rule
		}
		return err
	}); err != nil {
		return nil, err
	}
	return LoadRepoInstructions(j.Root)
}

func commented(id, findingID string) (*Job, *Finding, error) {
	j, err := LoadJob(id)
	if err != nil {
		return nil, nil, err
	}
	f, err := verdictFinding(j, findingID)
	if err != nil {
		return nil, nil, err
	}
	if f.Resolution == nil || f.Resolution.Comment == "" {
		return nil, nil, errors.New("resolve the finding with a comment first")
	}
	return j, f, nil
}

// ruleScopes lists the paths a rule about file can cover, narrowest first:
// the file, its folder, its app or top folder, and the whole repo ("").
func ruleScopes(file string) []string {
	out := []string{file}
	add := func(dir string) {
		if s := dir + "/**"; dir != "." && dir != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	add(path.Dir(file))
	parts := strings.Split(path.Dir(file), "/")
	if len(parts) > 1 && slices.Contains([]string{"apps", "packages", "services", "libs", "modules"}, parts[0]) {
		add(parts[0] + "/" + parts[1])
	} else {
		add(parts[0])
	}
	return append(out, "")
}

// guessRule starts narrow (this problem, this file) and widens only to a
// folder or category the comment names itself.
func guessRule(f *Finding, scopes []string, canCategory bool) (about, scope string) {
	about, scope = AboutFinding, f.File
	comment := strings.ToLower(f.Resolution.Comment)
	for _, s := range scopes {
		dir, folder := strings.CutSuffix(s, "/**")
		name := strings.ToLower(path.Base(dir))
		if folder && len(name) > 3 && (strings.Contains(comment, name) || strings.Contains(comment, strings.ReplaceAll(name, "-", " "))) {
			scope = s
		}
	}
	if canCategory && scope != f.File && strings.Contains(comment, f.Category[:min(len(f.Category), 8)]) {
		about = AboutCategory
	}
	return about, scope
}

func ruleText(f *Finding, about, scope string) string {
	in := "`" + scope + "`"
	if scope == "" {
		in = "the whole repo"
	}
	var b strings.Builder
	if about == AboutCategory {
		fmt.Fprintf(&b, "- **Don't report %s problems in %s.**\n", f.Category, in)
	} else {
		fmt.Fprintf(&b, "- **Don't report this problem in %s:** %s: %s\n", in, oneLine(f.Title), oneLine(f.Problem))
	}
	fmt.Fprintf(&b, "  - The user's reason: %s\n", strings.ReplaceAll(f.Resolution.Comment, "\n", "\n    "))
	fmt.Fprintf(&b, "  - Resolved on %s, from the finding \"%s\" in `%s:%d`.", f.Resolution.At.Format("2006-01-02"), oneLine(f.Title), f.File, f.StartLine)
	return tidyRule(b.String())
}

// tidyRule keeps a rule one list item, so no line of it can start a new
// section of the instructions.
func tidyRule(rule string) string {
	rule = strings.TrimSpace(strings.ReplaceAll(rule, "\r\n", "\n"))
	if rule == "" {
		return ""
	}
	lines := strings.Split(rule, "\n")
	if !strings.HasPrefix(lines[0], "- ") {
		lines[0] = "- " + lines[0]
	}
	for i := 1; i < len(lines); i++ {
		lines[i] = strings.TrimRight(lines[i], " \t")
		if lines[i] != "" && !strings.HasPrefix(lines[i], "  ") {
			lines[i] = "  " + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

const (
	resolvedHeading = "## Resolved findings"
	resolvedIntro   = "The user resolved these in earlier reviews and explained why. Don't report them again, in the same or other words. Report one only if the code has changed so that the user's reason no longer holds, and say what changed."
)

// withRule is the repo's instructions with the rule under "Resolved
// findings", in place of old if that's still there.
func withRule(ri *RepoInstructions, rule, old string) string {
	text := strings.TrimRight(ri.Text, "\n")
	if !ri.Exists {
		text = fmt.Sprintf("# Review instructions for %s\n\nThese build on Dogumentor's review guide and the repo's own instruction files, which still apply in full. When they disagree, these win.", ri.Repo)
	}
	if hasRule(text, old) {
		return strings.Replace(text+"\n", old+"\n", rule+"\n", 1)
	}
	lines := strings.Split(text, "\n")
	start, end := resolvedSection(lines)
	if start < 0 {
		return text + "\n\n" + resolvedHeading + "\n\n" + resolvedIntro + "\n\n" + rule + "\n"
	}
	last := end
	for last > start+1 && strings.TrimSpace(lines[last-1]) == "" {
		last--
	}
	added := strings.Split(rule, "\n")
	if prev := lines[last-1]; !strings.HasPrefix(prev, "- ") && !strings.HasPrefix(prev, "  ") {
		added = append([]string{""}, added...)
	}
	return strings.Join(slices.Concat(lines[:last], added, lines[last:]), "\n") + "\n"
}

func hasRule(text, rule string) bool {
	return rule != "" && strings.Contains(strings.TrimRight(text, "\n")+"\n", rule+"\n")
}

// resolvedSection finds the "Resolved findings" section: its heading's
// line and the line after its end, or -1.
func resolvedSection(lines []string) (start, end int) {
	start = -1
	fence := false
	for i, l := range lines {
		if strings.HasPrefix(l, "```") {
			fence = !fence
		}
		if fence {
			continue
		}
		if start >= 0 && (strings.HasPrefix(l, "# ") || strings.HasPrefix(l, "## ")) {
			return start, i
		}
		if start < 0 && strings.TrimSpace(l) == resolvedHeading {
			start = i
		}
	}
	return start, len(lines)
}

// keepResolved carries the "Resolved findings" section of the old text over
// to text, which was just built from the template.
func keepResolved(text, old string) string {
	lines := strings.Split(strings.TrimRight(old, "\n"), "\n")
	start, end := resolvedSection(lines)
	if start < 0 {
		return text
	}
	return strings.TrimRight(text, "\n") + "\n\n" + strings.TrimRight(strings.Join(lines[start:end], "\n"), "\n") + "\n"
}
