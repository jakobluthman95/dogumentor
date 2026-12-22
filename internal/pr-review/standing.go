package prreview

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/gitx"
)

// Where a branch stands with its agent review.
const (
	StandingNone     = "none"
	StandingWorking  = "working"
	StandingFindings = "findings"
	StandingChecks   = "checks"
	StandingReady    = "ready"
	StandingChanged  = "changed"
)

// Who an approval rests on: the agent, or the user who dealt with every
// finding.
const (
	ByAgent = "agent"
	ByUser  = "user"
)

// Check is a question only a person can answer. It follows along to later
// reviews of the branch until it's ticked.
type Check struct {
	Text string    `json:"text"`
	Done time.Time `json:"done,omitzero"`
}

// Approval records that a review has nothing left to deal with, and for
// which version of the code: Version is a hash of the reviewed files.
type Approval struct {
	At      time.Time `json:"at"`
	By      string    `json:"by"`
	Commit  string    `json:"commit"`
	Version string    `json:"version"`
}

// Past is a finding from an earlier review of the branch, with what came
// of it. Kind is "" when it was still open.
type Past struct {
	Title     string `json:"title"`
	Severity  string `json:"severity"`
	File      string `json:"file"`
	StartLine int    `json:"startLine"`
	Problem   string `json:"problem"`
	Kind      string `json:"kind,omitempty"`
	Comment   string `json:"comment,omitempty"`
}

// Standing is where a branch stands: its current review, and the files that
// changed since it.
type Standing struct {
	State   string   `json:"state"`
	Review  *Job     `json:"review"`
	Changed []string `json:"changed"`
}

// fileVersion identifies a file's content in the working tree; "" when the
// file doesn't exist.
func fileVersion(root, rel string) string {
	p := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(p)
	if err != nil {
		return ""
	}
	if info.Mode()&os.ModeSymlink != 0 {
		to, _ := os.Readlink(p)
		return hash("link:" + to)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return contentVersion(string(b))
}

func contentVersion(s string) string { return hash(s) }

// Snapshot is the version of each file as it is now.
func Snapshot(root string, files []string) map[string]string {
	out := make(map[string]string, len(files))
	for _, f := range files {
		out[f] = fileVersion(root, f)
	}
	return out
}

func snapshotVersion(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		fmt.Fprintf(h, "%s\x00%s\x00", k, m[k])
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

// ChangedSince lists the files whose content isn't what the review covered.
// toReview are the branch's changed files now.
func (j *Job) ChangedSince(toReview []string) []string {
	out := []string{}
	for _, f := range toReview {
		if v, ok := j.Snapshot[f]; !ok || v != fileVersion(j.Root, f) {
			out = append(out, f)
		}
	}
	now := map[string]bool{}
	for _, f := range toReview {
		now[f] = true
	}
	for f, v := range j.Snapshot {
		if !now[f] && v != fileVersion(j.Root, f) {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

// moveSnapshot keeps a file Dogumentor itself wrote (an applied suggestion,
// or its undo) part of the reviewed version, unless someone else changed the
// file since the review.
func (j *Job) moveSnapshot(file, before, after string) {
	v, known := j.Snapshot[file]
	if !known {
		base, err := gitx.Git(j.Root, "show", j.MergeBase+":"+file)
		if j.Snapshot == nil || j.MergeBase == "" || err != nil || string(base) != before {
			return
		}
	} else if v != contentVersion(before) {
		return
	}
	j.Snapshot[file] = contentVersion(after)
}

func (j *Job) live(now time.Time) bool {
	return (j.Status == Requested || j.Status == Reviewing) && now.Sub(j.Requested) <= JobOpen
}

// left says what the user still has to deal with in a finished review.
func (j *Job) left() string {
	v := j.Verdict
	for _, f := range v.Findings {
		if f.Resolution == nil && (v.Recommendation != "approve" || f.Carried) {
			return StandingFindings
		}
	}
	if v.Recommendation == "needs_closer_look" {
		for _, c := range j.Checks {
			if c.Done.IsZero() {
				return StandingChecks
			}
		}
	}
	return StandingReady
}

// settle records the approval once nothing is left, and takes it back when
// something is open again.
func (j *Job) settle(now time.Time) {
	if j.Verdict == nil || j.left() != StandingReady {
		j.Approval = nil
		return
	}
	version := snapshotVersion(j.Snapshot)
	if j.Approval != nil && j.Approval.Version == version {
		return
	}
	by := ByAgent
	if j.Verdict.Recommendation != "approve" {
		by = ByUser
	}
	for _, f := range j.Verdict.Findings {
		if f.Carried {
			by = ByUser
		}
	}
	j.Approval = &Approval{At: now, By: by, Commit: j.Commit, Version: version}
}

func (j *Job) onBranch(branch string) bool {
	return j.Branch == branch || (j.Branch == "" && (j.PR > 0 || j.Title == "Changes in "+branch))
}

// Latest is the branch's newest review the agent finished, or nil.
func Latest(root, branch string) *Job {
	for _, j := range Jobs(root) {
		if j.onBranch(branch) && j.Status == Done && j.Verdict != nil {
			return j
		}
	}
	return nil
}

// Working is the review an agent is busy with on the branch, or nil.
func Working(root, branch string, now time.Time) *Job {
	for _, j := range Jobs(root) {
		if j.onBranch(branch) && j.live(now) {
			return j
		}
	}
	return nil
}

// StandingOf says where a finished review stands with the branch's changed
// files as they are now.
func StandingOf(j *Job, toReview []string) *Standing {
	if j == nil {
		return &Standing{State: StandingNone, Changed: []string{}}
	}
	s := &Standing{State: j.left(), Review: j, Changed: j.ChangedSince(toReview)}
	if len(s.Changed) > 0 && s.State != StandingFindings {
		s.State = StandingChanged
	}
	return s
}

// Follow makes j the next review of a branch after prev: it takes over the
// checks nobody has ticked and what became of the earlier findings. With
// changed set, the agent only reviews those files, and open findings in the
// others stay open.
func (j *Job) Follow(prev *Job, changed []string) {
	if prev == nil {
		return
	}
	j.Previous, j.Round = prev.ID, max(prev.Round, 1)+1
	for _, c := range prev.Checks {
		if c.Done.IsZero() {
			j.Checks = append(j.Checks, c)
		}
	}
	at := map[string]int{}
	for _, p := range prev.History {
		at[p.File+"\x00"+p.Title] = len(j.History)
		j.History = append(j.History, p)
	}
	for _, f := range prev.Verdict.Findings {
		p := Past{Title: f.Title, Severity: f.Severity, File: f.File, StartLine: f.StartLine, Problem: f.Problem}
		if f.Resolution != nil {
			p.Kind, p.Comment = f.Resolution.Kind, f.Resolution.Comment
		}
		if i, ok := at[p.File+"\x00"+p.Title]; ok {
			j.History[i] = p
		} else {
			j.History = append(j.History, p)
		}
	}
	if len(changed) == 0 {
		return
	}
	only := map[string]bool{}
	for _, f := range changed {
		only[f] = true
	}
	var files []string
	for _, f := range j.Files {
		if only[f] {
			files = append(files, f)
		} else {
			j.Unchanged = append(j.Unchanged, f)
		}
	}
	if len(files) == 0 {
		j.Unchanged = nil
		return
	}
	j.Files = files
	for _, f := range prev.Verdict.Findings {
		if f.Resolution == nil && !only[f.File] {
			f.Carried = true
			j.Carried = append(j.Carried, f)
		}
	}
}

// finish adds what earlier reviews left open to the verdict.
func (j *Job) finish(now time.Time) {
	for _, f := range j.Carried {
		f.ID = fmt.Sprintf("F%d", len(j.Verdict.Findings)+1)
		j.Verdict.Findings = append(j.Verdict.Findings, f)
	}
	j.Carried = nil
	seen := map[string]bool{}
	for _, c := range j.Checks {
		seen[strings.ToLower(oneLine(c.Text))] = true
	}
	for _, c := range j.Verdict.Risk.HumanChecks {
		if k := strings.ToLower(oneLine(c)); !seen[k] {
			seen[k] = true
			j.Checks = append(j.Checks, Check{Text: c})
		}
	}
	j.settle(now)
}

// TickCheck marks one of the checks for a person as done, or not done.
func TickCheck(id, text string, done bool) error {
	_, err := UpdateJob(id, func(j *Job) error {
		for i := range j.Checks {
			if j.Checks[i].Text != text {
				continue
			}
			j.Checks[i].Done = time.Time{}
			if done {
				j.Checks[i].Done = time.Now()
			}
			j.settle(time.Now())
			return nil
		}
		return errors.New("that check isn't part of the review")
	})
	return err
}

// historyMarkdown tells the agent what earlier reviews of the branch found
// and what the user decided; "" for a first review.
func historyMarkdown(j *Job) string {
	if j.Previous == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("# Earlier reviews of this branch\n\n")
	if len(j.Unchanged) > 0 {
		b.WriteString("This review covers only what changed since the last one: the files under \"To review\" in files.md. These were reviewed before and haven't changed. Read them when you need them, but don't review them again:\n\n")
		for _, f := range j.Unchanged {
			b.WriteString("- " + f + "\n")
		}
		b.WriteString("\n")
	}
	group := func(title, intro string, keep func(Past) bool) {
		first := true
		for _, p := range j.History {
			if !keep(p) {
				continue
			}
			if first {
				b.WriteString("## " + title + "\n\n" + intro + "\n\n")
				first = false
			}
			fmt.Fprintf(&b, "- **%s** (%s, `%s:%d`): %s\n", oneLine(p.Title), p.Severity, p.File, p.StartLine, oneLine(p.Problem))
			if p.Comment != "" {
				fmt.Fprintf(&b, "  - The user's reason: %s\n", oneLine(p.Comment))
			}
		}
		if !first {
			b.WriteString("\n")
		}
	}
	group("Resolved by the user", "The user has decided on these. Don't report them again, also not in other words, unless the code has changed so that the reason no longer holds. Then say what changed.",
		func(p Past) bool { return p.Kind == ResolvedDone || p.Kind == ResolvedNotNeeded })
	group("Fixed with the suggested change", "The user applied the reviewing agent's own suggestion. Report one again only if the fix is wrong or incomplete.",
		func(p Past) bool { return p.Kind == ResolvedApplied })
	only := map[string]bool{}
	for _, f := range j.Files {
		only[f] = true
	}
	group("Still open", "Check whether each of these is fixed now. If the problem is still there, report it again with the same title.",
		func(p Past) bool { return p.Kind == "" && only[p.File] })
	group("Open in files that haven't changed", "Dogumentor adds these to your verdict itself. Don't report them.",
		func(p Past) bool { return p.Kind == "" && !only[p.File] })
	if len(j.Checks) > 0 {
		b.WriteString("## Already waiting for a person to check\n\nDogumentor keeps showing these. Don't repeat them in the verdict's human checks.\n\n")
		for _, c := range j.Checks {
			b.WriteString("- " + oneLine(c.Text) + "\n")
		}
	}
	return b.String()
}
