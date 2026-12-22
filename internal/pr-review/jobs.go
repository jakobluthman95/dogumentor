package prreview

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// JobOpen is how long an agent review accepts progress and a verdict.
const JobOpen = 6 * time.Hour

// Job statuses.
const (
	Requested = "requested"
	Reviewing = "reviewing"
	Done      = "done"
	Cancelled = "cancelled"
)

// Review phases, as the agent reports them.
const (
	PhaseInstructions = "instructions"
	PhaseReview       = "review"
	PhaseVerdict      = "verdict"
)

// Job is an agent review the user started in the app: what to review, what
// Dogumentor's own checks found, the agent's steps as it goes, and its verdict.
type Job struct {
	ID        string `json:"id"`
	Root      string `json:"root"`
	Repo      string `json:"repo,omitempty"`
	PR        int    `json:"pr,omitempty"`
	Title     string `json:"title"`
	URL       string `json:"url,omitempty"`
	Base      string `json:"base"`
	MergeBase string `json:"mergeBase"`
	Commit    string `json:"commit"`
	Status    string `json:"status"`
	Phase     string `json:"phase,omitempty"`
	// Now is the file the agent says it is reviewing at the moment.
	Now       string    `json:"now,omitempty"`
	Requested time.Time `json:"requested"`
	Started   time.Time `json:"started,omitzero"`
	Finished  time.Time `json:"finished,omitzero"`
	Target    string    `json:"target,omitempty"`
	Agent     string    `json:"agent,omitempty"`
	// Note is what the user asked for in this review, if anything.
	Note string `json:"note,omitempty"`
	// Instructions are the review instruction files, from the base branch,
	// with the paths each applies to.
	Instructions []Instruction `json:"instructions"`
	// Yours are the user's own instructions for the repo, set in the app.
	Yours *YourInstructions `json:"yours,omitempty"`
	// Files are the changed files to review; Excluded are left out, with why.
	Files    []string        `json:"files"`
	Excluded []Excluded      `json:"excluded"`
	Context  string          `json:"context,omitempty"`
	Static   []StaticFinding `json:"static"`
	Steps    []Step          `json:"steps"`
	Verdict  *Verdict        `json:"verdict,omitempty"`
	// Branch is what was checked out, and Snapshot the version of each
	// reviewed file, so a later review knows what changed.
	Branch   string            `json:"branch,omitempty"`
	Snapshot map[string]string `json:"snapshot,omitempty"`
	// Previous is the branch's review before this one, and Round counts them.
	Previous string `json:"previous,omitempty"`
	Round    int    `json:"round,omitempty"`
	// Unchanged are changed files left out because the previous review
	// covered them as they are.
	Unchanged []string `json:"unchanged,omitempty"`
	// History is what earlier reviews found, and Carried their open findings
	// in unchanged files, which join this review's verdict.
	History []Past    `json:"history,omitempty"`
	Carried []Finding `json:"carried,omitempty"`
	// Checks are the questions for a person, this review's and earlier ones.
	Checks   []Check   `json:"checks,omitempty"`
	Approval *Approval `json:"approval,omitempty"`
}

// Instruction is one review instruction file and the paths it applies to
// ("" for the whole repo).
type Instruction struct {
	Path      string `json:"path"`
	AppliesTo string `json:"appliesTo,omitempty"`
}

// YourInstructions are the user's own instructions for the repo as they
// were when the review started: Path is the copy in the context folder.
type YourInstructions struct {
	Repo string `json:"repo"`
	Path string `json:"path"`
}

// Excluded is a changed file left out of the review, and why.
type Excluded struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Step is one thing the agent checked: where, what it looked at, why and
// how, and what came of it.
type Step struct {
	At        time.Time `json:"at"`
	File      string    `json:"file,omitempty"`
	StartLine int       `json:"startLine,omitempty"`
	EndLine   int       `json:"endLine,omitempty"`
	What      string    `json:"what"`
	Why       string    `json:"why"`
	How       string    `json:"how"`
	Outcome   string    `json:"outcome"`
	Note      string    `json:"note,omitempty"`
}

// Verdict is the agent's conclusion, in the shape of Dogumentor's template:
// a recommendation, what the change does, how risky it is, the findings,
// and which files it reviewed.
type Verdict struct {
	Recommendation string       `json:"recommendation"`
	Reason         string       `json:"reason"`
	Overview       string       `json:"overview"`
	Risk           Risk         `json:"risk"`
	Findings       []Finding    `json:"findings"`
	Coverage       Coverage     `json:"coverage"`
	Static         []StaticNote `json:"static"`
	Submitted      time.Time    `json:"submitted"`
	// ByAuthor: the agent says it wrote some of the changes itself.
	ByAuthor bool `json:"byAuthor,omitempty"`
}

// Risk is how much care the change needs from people after this review.
type Risk struct {
	Level       string   `json:"level"`
	Reason      string   `json:"reason"`
	HumanChecks []string `json:"humanChecks"`
}

// Coverage is which of the files to review the agent reviewed or skipped.
type Coverage struct {
	Total    int        `json:"total"`
	Reviewed int        `json:"reviewed"`
	Skipped  []Excluded `json:"skipped"`
}

// Finding is one problem in the change: what is wrong, why it matters, the
// situation in which it goes wrong, and how to fix it.
type Finding struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Severity  string `json:"severity"`
	Category  string `json:"category"`
	File      string `json:"file"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	Problem   string `json:"problem"`
	Why       string `json:"why"`
	When      string `json:"when"`
	Fix       string `json:"fix"`
	Standard  string `json:"standard,omitempty"`
	// Changed: the lines are among those the change touched.
	Changed bool `json:"changed"`
	// Carried: an earlier review found it, in a file that hasn't changed since.
	Carried bool `json:"carried,omitempty"`
	// Code is the file's lines around the finding, from CodeStart, when the
	// verdict came in.
	CodeStart  int         `json:"codeStart"`
	Code       string      `json:"code"`
	Suggestion *Suggestion `json:"suggestion,omitempty"`
	// NoSuggestion is why the agent gave no suggestion.
	NoSuggestion string `json:"noSuggestion,omitempty"`
	// Asked is set once the user has asked an agent to fix the finding.
	Asked *Asked `json:"asked,omitempty"`
	// Resolution is set once the user has dealt with the finding.
	Resolution *Resolution `json:"resolution,omitempty"`
	// Rule is what the user added to the repo's review instructions because
	// of this finding. It stays when the finding is reopened, so resolving
	// it again updates the rule.
	Rule string `json:"rule,omitempty"`
}

// Asked is when the user asked an agent to fix a finding, and which one.
type Asked struct {
	At time.Time `json:"at"`
	To string    `json:"to"`
}

// Suggestion replaces the finding's lines with Replacement.
type Suggestion struct {
	Description string `json:"description"`
	Replacement string `json:"replacement"`
	// Original is the lines as they were when the verdict came in.
	Original string    `json:"original"`
	Applied  time.Time `json:"applied,omitzero"`
	// Before and After are the whole file around an applied suggestion, for undoing it.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// StaticNote is the agent's call on one of Dogumentor's static findings.
type StaticNote struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	Note    string `json:"note,omitempty"`
}

// What a verdict may use.
var (
	Recommendations = []string{"approve", "approve_with_suggestions", "needs_closer_look", "changes_needed"}
	RiskLevels      = []string{"low", "medium", "high"}
	Severities      = []string{"critical", "high", "medium", "low"}
	Categories      = []string{"bug", "security", "performance", "maintainability", "test", "style", "documentation", "dependency", "accessibility", "other"}
	Outcomes        = []string{"ok", "concern", "finding"}
)

const maxTitle = 80

func jobsDir() string { return filepath.Join(setup.ConfigDir(), "agent-reviews") }

func jobFile(id string) string { return filepath.Join(jobsDir(), id+".json") }

func validJobID(id string) bool { return id != "" && !strings.ContainsAny(id, `/\.`) }

func newJobID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "ar-" + time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b)
}

// NewJob saves a requested agent review.
func NewJob(j *Job) error {
	j.ID = newJobID()
	j.Status = Requested
	j.Requested = time.Now()
	if j.Steps == nil {
		j.Steps = []Step{}
	}
	if j.Static == nil {
		j.Static = []StaticFinding{}
	}
	if j.Instructions == nil {
		j.Instructions = []Instruction{}
	}
	if j.Files == nil {
		j.Files = []string{}
	}
	if j.Excluded == nil {
		j.Excluded = []Excluded{}
	}
	if err := os.MkdirAll(jobsDir(), 0o700); err != nil {
		return err
	}
	return writeJSON(jobFile(j.ID), j)
}

// LoadJob reads an agent review.
func LoadJob(id string) (*Job, error) {
	if !validJobID(id) {
		return nil, fmt.Errorf("invalid agent review id %q", id)
	}
	b, err := os.ReadFile(jobFile(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("no agent review %s", id)
		}
		return nil, err
	}
	var j Job
	if err := json.Unmarshal(b, &j); err != nil {
		return nil, err
	}
	return &j, nil
}

// Jobs lists the agent reviews of root, newest first.
func Jobs(root string) []*Job {
	entries, _ := os.ReadDir(jobsDir())
	var out []*Job
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() {
			continue
		}
		j, err := LoadJob(id)
		if err != nil || (root != "" && filepath.Clean(j.Root) != filepath.Clean(root)) {
			continue
		}
		out = append(out, j)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Requested.After(out[b].Requested) })
	return out
}

// UpdateJob changes an agent review under a file lock, so the agent and
// the app can both write it.
func UpdateJob(id string, fn func(*Job) error) (*Job, error) {
	if !validJobID(id) {
		return nil, fmt.Errorf("invalid agent review id %q", id)
	}
	lock, err := os.OpenFile(filepath.Join(jobsDir(), id+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	j, err := LoadJob(id)
	if err != nil {
		return nil, err
	}
	if err := fn(j); err != nil {
		return nil, err
	}
	return j, writeJSON(jobFile(id), j)
}

// DeleteJob removes an agent review.
func DeleteJob(id string) error {
	if !validJobID(id) {
		return fmt.Errorf("invalid agent review id %q", id)
	}
	_ = os.Remove(filepath.Join(jobsDir(), id+".lock"))
	_ = os.RemoveAll(ContextDir(id))
	err := os.Remove(jobFile(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// ErrNotRequested is returned for progress or a verdict on a review the
// user didn't start in the app.
var ErrNotRequested = errors.New("there's no open agent review with that id: Dogumentor only takes progress and verdicts for reviews the user started with Review with agent in the app")

func open(j *Job, now time.Time) error {
	if (j.Status != Requested && j.Status != Reviewing) || now.Sub(j.Requested) > JobOpen {
		return ErrNotRequested
	}
	return nil
}

// AddStep records one step of the agent's review.
func AddStep(id, agent string, s Step, now time.Time) (*Job, error) {
	return UpdateJob(id, func(j *Job) error {
		if err := open(j, now); err != nil {
			return err
		}
		s.What, s.Why, s.How = strings.TrimSpace(s.What), strings.TrimSpace(s.Why), strings.TrimSpace(s.How)
		if s.What == "" || s.Why == "" || s.How == "" {
			return errors.New("give what you checked, why, and how")
		}
		if s.Outcome == "" {
			s.Outcome = "ok"
		}
		if !contains(Outcomes, s.Outcome) {
			return fmt.Errorf("outcome must be one of %s", strings.Join(Outcomes, ", "))
		}
		if s.File != "" {
			rel, err := cleanRel(j.Root, s.File)
			if err != nil {
				return err
			}
			s.File = rel
			if s.EndLine < s.StartLine {
				s.EndLine = s.StartLine
			}
		}
		s.At = now
		if j.Status == Requested {
			j.Status, j.Started = Reviewing, now
		}
		if j.Phase != PhaseVerdict {
			j.Phase = PhaseReview
		}
		j.Now = ""
		if agent != "" {
			j.Agent = agent
		}
		j.Steps = append(j.Steps, s)
		return nil
	})
}

func cleanRel(root, p string) (string, error) {
	p = filepath.ToSlash(strings.TrimSpace(p))
	if filepath.IsAbs(p) {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return "", err
		}
		p = filepath.ToSlash(rel)
	}
	p = strings.TrimPrefix(p, "./")
	if p == "" || p == ".." || strings.HasPrefix(p, "../") || strings.Contains(p, "/../") {
		return "", fmt.Errorf("%s is outside the repo under review", p)
	}
	return p, nil
}

func readLines(root, rel string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	return strings.Split(string(b), "\n"), nil
}

const codeContext = 3

// SubmitVerdict checks a verdict against the template and the files, fills
// in the code of each finding, and closes the review. The error lists what
// to fix, so the agent can send it again.
func SubmitVerdict(id, agent string, v Verdict, now time.Time) (*Job, error) {
	var refused error
	j, err := UpdateJob(id, func(j *Job) error {
		if err := open(j, now); err != nil {
			return err
		}
		problems := checkVerdict(j, &v)
		if len(problems) > 0 {
			refused = errors.New("the verdict doesn't fit the template yet:\n- " + strings.Join(problems, "\n- "))
			j.Phase = PhaseVerdict
			if j.Status == Requested {
				j.Status, j.Started = Reviewing, now
			}
			return nil
		}
		if v.Findings == nil {
			v.Findings = []Finding{}
		}
		if v.Static == nil {
			v.Static = []StaticNote{}
		}
		if v.Risk.HumanChecks == nil {
			v.Risk.HumanChecks = []string{}
		}
		if v.Coverage.Skipped == nil {
			v.Coverage.Skipped = []Excluded{}
		}
		v.Submitted = now
		j.Verdict = &v
		j.Status, j.Finished = Done, now
		j.finish(now)
		if j.Started.IsZero() {
			j.Started = now
		}
		if agent != "" {
			j.Agent = agent
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	return j, nil
}

// SetPhase records which phase of the review the agent is in.
func SetPhase(id, agent, phase string, now time.Time) (*Job, error) {
	if phase != PhaseInstructions && phase != PhaseReview && phase != PhaseVerdict {
		return nil, fmt.Errorf("phase must be %s, %s or %s", PhaseInstructions, PhaseReview, PhaseVerdict)
	}
	return UpdateJob(id, func(j *Job) error {
		if err := open(j, now); err != nil {
			return err
		}
		if j.Status == Requested {
			j.Status, j.Started = Reviewing, now
		}
		if agent != "" {
			j.Agent = agent
		}
		j.Phase, j.Now = phase, ""
		return nil
	})
}

// SetReviewing records that the agent has read the instructions and is
// reviewing, with the file it is on, if any.
func SetReviewing(id, agent, file string, now time.Time) (*Job, error) {
	return UpdateJob(id, func(j *Job) error {
		if err := open(j, now); err != nil {
			return err
		}
		if file != "" {
			rel, err := cleanRel(j.Root, file)
			if err != nil {
				return err
			}
			file = rel
		}
		if j.Status == Requested {
			j.Status, j.Started = Reviewing, now
		}
		if agent != "" {
			j.Agent = agent
		}
		if j.Phase != PhaseVerdict {
			j.Phase, j.Now = PhaseReview, file
		}
		return nil
	})
}

// Unreported lists the files to review that no step names.
func (j *Job) Unreported() []string {
	seen := map[string]bool{}
	for _, s := range j.Steps {
		seen[s.File] = true
	}
	var out []string
	for _, f := range j.Files {
		if !seen[f] {
			out = append(out, f)
		}
	}
	return out
}

func checkVerdict(j *Job, v *Verdict) []string {
	var problems []string
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	if !contains(Recommendations, v.Recommendation) {
		bad("recommendation must be one of %s", strings.Join(Recommendations, ", "))
	}
	if strings.TrimSpace(v.Reason) == "" {
		bad("reason is empty: give the recommendation's reason in one sentence")
	}
	if strings.TrimSpace(v.Overview) == "" {
		bad("overview is empty: say in one or two sentences what the change does")
	}
	if !contains(RiskLevels, v.Risk.Level) {
		bad("risk.level must be one of %s", strings.Join(RiskLevels, ", "))
	}
	if strings.TrimSpace(v.Risk.Reason) == "" {
		bad("risk.reason is empty")
	}
	var checks []string
	for _, c := range v.Risk.HumanChecks {
		if c = strings.TrimSpace(c); c != "" {
			checks = append(checks, c)
		}
	}
	v.Risk.HumanChecks = checks
	if v.Risk.Level == "low" && len(checks) > 0 {
		bad("risk.human_checks must be empty when the risk is low")
	}
	if v.Recommendation == "needs_closer_look" && len(checks) == 0 {
		bad("needs_closer_look needs at least one question in risk.human_checks")
	}

	changed := changedLines(j)
	worst, titles := "", map[string]bool{}
	for i := range v.Findings {
		f := &v.Findings[i]
		label := fmt.Sprintf("finding %d", i+1)
		f.ID = fmt.Sprintf("F%d", i+1)
		f.Title = strings.TrimSpace(f.Title)
		switch {
		case f.Title == "":
			bad("%s has no title", label)
		case len([]rune(f.Title)) > maxTitle:
			bad("%s: the title is longer than %d characters", label, maxTitle)
		}
		if !contains(Severities, f.Severity) {
			bad("%s: severity must be one of %s", label, strings.Join(Severities, ", "))
		} else if worst == "" || severityRank(f.Severity) < severityRank(worst) {
			worst = f.Severity
		}
		if !contains(Categories, f.Category) {
			bad("%s: category must be one of %s", label, strings.Join(Categories, ", "))
		}
		for _, field := range [][2]string{{"problem", f.Problem}, {"why", f.Why}, {"when", f.When}} {
			if strings.TrimSpace(field[1]) == "" {
				bad("%s: %s is empty", label, field[0])
			}
		}
		if strings.TrimSpace(f.Fix) == "" && f.Suggestion == nil {
			bad("%s: say how to fix it in fix, or give a suggestion", label)
		}
		rel, err := cleanRel(j.Root, f.File)
		if err != nil {
			bad("%s: %v", label, err)
			continue
		}
		f.File = rel
		if titles[rel+"\x00"+f.Title] {
			bad("%s: another finding in %s has the same title", label, rel)
		}
		titles[rel+"\x00"+f.Title] = true
		lines, err := readLines(j.Root, rel)
		if err != nil {
			bad("%s: %v", label, err)
			continue
		}
		if f.EndLine == 0 {
			f.EndLine = f.StartLine
		}
		if f.StartLine < 1 || f.EndLine < f.StartLine || f.EndLine > len(lines) {
			bad("%s: lines %d-%d aren't in %s (it has %d lines)", label, f.StartLine, f.EndLine, rel, len(lines))
			continue
		}
		f.Changed = touches(changed[rel], f.StartLine, f.EndLine)
		f.CodeStart = max(1, f.StartLine-codeContext)
		f.Code = strings.Join(lines[f.CodeStart-1:min(len(lines), f.EndLine+codeContext)], "\n")
		if f.Suggestion != nil {
			f.Suggestion.Original = strings.Join(lines[f.StartLine-1:f.EndLine], "\n")
			f.Suggestion.Applied, f.Suggestion.Before, f.Suggestion.After = time.Time{}, "", ""
			if f.Suggestion.Replacement == f.Suggestion.Original {
				bad("%s: the suggestion's replacement is the same as the current lines", label)
			}
		}
	}
	serious := worst == "critical" || worst == "high"
	switch v.Recommendation {
	case "changes_needed":
		if !serious {
			bad("changes_needed needs at least one critical or high finding")
		}
	case "approve_with_suggestions":
		if len(v.Findings) == 0 {
			bad("approve_with_suggestions needs at least one finding; with none, use approve")
		} else if serious {
			bad("approve_with_suggestions is for low and medium findings only; with a critical or high one, use changes_needed")
		}
	case "approve":
		if serious {
			bad("a verdict with a critical or high finding can't approve")
		}
	}

	files := map[string]bool{}
	for _, f := range j.Files {
		files[f] = true
	}
	c := &v.Coverage
	if c.Total != len(j.Files) {
		bad("coverage.total is %d, but there are %d files to review (listed in the request)", c.Total, len(j.Files))
	}
	seen := map[string]bool{}
	for _, s := range c.Skipped {
		switch {
		case !files[s.Path]:
			bad("coverage.skipped: %s isn't one of the files to review", s.Path)
		case strings.TrimSpace(s.Reason) == "":
			bad("coverage.skipped: %s has no reason", s.Path)
		case seen[s.Path]:
			bad("coverage.skipped: %s is listed twice", s.Path)
		}
		seen[s.Path] = true
	}
	if c.Reviewed+len(c.Skipped) != len(j.Files) {
		bad("coverage: reviewed (%d) and skipped (%d) must add up to the %d files to review", c.Reviewed, len(c.Skipped), len(j.Files))
	}

	known := map[string]bool{}
	for _, s := range j.Static {
		known[s.ID] = true
	}
	for _, n := range v.Static {
		if !known[n.ID] {
			bad("static note %s doesn't match any of Dogumentor's findings", n.ID)
		}
		if n.Verdict != "confirmed" && n.Verdict != "dismissed" {
			bad("static note %s: verdict must be confirmed or dismissed", n.ID)
		}
	}
	return problems
}

func severityRank(s string) int {
	for i, x := range Severities {
		if x == s {
			return i
		}
	}
	return len(Severities)
}

// changedLines are the lines of each file that the change added or edited,
// in the new version.
func changedLines(j *Job) map[string]map[int]bool {
	out := map[string]map[int]bool{}
	if j.MergeBase == "" {
		return out
	}
	diff, err := gitx.Git(j.Root, "diff", "-U0", "--no-color", "--no-ext-diff", j.MergeBase, "--")
	if err != nil {
		return out
	}
	for _, l := range AddedLines(diff) {
		if out[l.File] == nil {
			out[l.File] = map[int]bool{}
		}
		out[l.File][l.Line] = true
	}
	return out
}

func touches(lines map[int]bool, from, to int) bool {
	for n := from; n <= to; n++ {
		if lines[n] {
			return true
		}
	}
	return false
}

// Applied is a suggestion written to its file: the file before and after,
// and the lines the replacement now takes, for the user to check.
type Applied struct {
	File      string `json:"file"`
	Before    string `json:"before"`
	After     string `json:"after"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

// Apply writes a finding's suggestion into its file, if the lines are
// still as they were when the verdict came in.
func Apply(id, findingID string) (*Applied, error) {
	var out *Applied
	_, err := UpdateJob(id, func(j *Job) error {
		f, err := findFinding(j, findingID)
		if err != nil {
			return err
		}
		s := f.Suggestion
		if !s.Applied.IsZero() {
			return errors.New("that suggestion is already applied")
		}
		path := filepath.Join(j.Root, filepath.FromSlash(f.File))
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		before := string(b)
		lines := strings.Split(before, "\n")
		if f.EndLine > len(lines) || strings.Join(lines[f.StartLine-1:f.EndLine], "\n") != s.Original {
			return fmt.Errorf("%s changed since the review, so lines %d-%d aren't what the agent saw; apply it by hand", f.File, f.StartLine, f.EndLine)
		}
		repl := strings.Split(s.Replacement, "\n")
		next := append(append(append([]string{}, lines[:f.StartLine-1]...), repl...), lines[f.EndLine:]...)
		after := strings.Join(next, "\n")
		info, _ := os.Stat(path)
		mode := os.FileMode(0o644)
		if info != nil {
			mode = info.Mode().Perm()
		}
		if err := os.WriteFile(path, []byte(after), mode); err != nil {
			return err
		}
		s.Applied, s.Before, s.After = time.Now(), before, after
		j.moveSnapshot(f.File, before, after)
		if f.Resolution == nil {
			f.Resolution = &Resolution{Kind: ResolvedApplied, At: s.Applied}
		}
		j.settle(s.Applied)
		end := f.StartLine + len(repl) - 1
		if s.Replacement == "" {
			end = f.StartLine - 1
		}
		out = &Applied{File: f.File, Before: before, After: after, StartLine: f.StartLine, EndLine: end}
		return nil
	})
	return out, err
}

// Undo puts a file back as it was before a suggestion was applied, if
// nothing else changed it since.
func Undo(id, findingID string) error {
	_, err := UpdateJob(id, func(j *Job) error {
		f, err := findFinding(j, findingID)
		if err != nil {
			return err
		}
		s := f.Suggestion
		if s.Applied.IsZero() {
			return errors.New("that suggestion isn't applied")
		}
		path := filepath.Join(j.Root, filepath.FromSlash(f.File))
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if hash(string(b)) != hash(s.After) {
			return fmt.Errorf("%s changed after the suggestion was applied; undo it by hand", f.File)
		}
		info, _ := os.Stat(path)
		if err := os.WriteFile(path, []byte(s.Before), info.Mode().Perm()); err != nil {
			return err
		}
		j.moveSnapshot(f.File, s.After, s.Before)
		s.Applied, s.Before, s.After = time.Time{}, "", ""
		if f.Resolution != nil && f.Resolution.Kind == ResolvedApplied {
			f.Resolution = nil
		}
		j.settle(time.Now())
		return nil
	})
	return err
}

func findFinding(j *Job, id string) (*Finding, error) {
	f, err := verdictFinding(j, id)
	if err == nil && f.Suggestion == nil {
		return nil, errors.New("that finding has no suggested change")
	}
	return f, err
}

func verdictFinding(j *Job, id string) (*Finding, error) {
	if j.Verdict == nil {
		return nil, errors.New("the review has no verdict yet")
	}
	for i := range j.Verdict.Findings {
		f := &j.Verdict.Findings[i]
		if f.ID == id {
			return f, nil
		}
	}
	return nil, fmt.Errorf("no finding %s", id)
}
