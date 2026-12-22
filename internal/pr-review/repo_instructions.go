package prreview

import (
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

//go:embed repo-instructions.md.tmpl
var repoTemplate string

var repoTmpl = template.Must(template.New("repo").Parse(repoTemplate))

// RepoField is one gap in the instructions template: what to write in it,
// and what it changes in a review.
type RepoField struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Hint    string `json:"hint"`
	Effect  string `json:"effect"`
	Example string `json:"example"`
}

// RepoFields are the template's gaps, in the order they appear.
var RepoFields = []RepoField{
	{
		Key:     "about",
		Label:   "About the project",
		Hint:    "What the code does, who uses it, and the main tools and frameworks.",
		Effect:  "The agent uses this to judge how much a problem matters and to set the risk level. A payment service needs more care than an internal script.",
		Example: "A web shop: a TypeScript frontend and a REST API.\nUsed by customers and by our support team.",
	},
	{
		Key:     "focus",
		Label:   "What matters most",
		Hint:    "The few things a review must get right in this repo, most important first.",
		Effect:  "The agent checks these first and spends most of its time on them. A change that touches one is at least medium risk.",
		Example: "1. Existing features keep working for current users.\n2. No data is lost or shown to the wrong person.",
	},
	{
		Key:     "security",
		Label:   "Security and privacy",
		Hint:    "Sensitive data, permission rules, and things that must never happen.",
		Effect:  "Breaking one of these becomes a critical or high finding, so the verdict asks for changes. The finding names this section as its rule.",
		Example: "Never log passwords, tokens or personal data.\nEvery endpoint checks that the user may see what it returns.",
	},
	{
		Key:     "conventions",
		Label:   "Conventions and best practice",
		Hint:    "Patterns to follow, helpers to use, and things that aren't allowed.",
		Effect:  "A clear break becomes a finding that quotes your rule, so the author sees where it comes from. Small deviations that are the simplest option aren't reported.",
		Example: "Use the shared API client instead of calling fetch directly.\nReuse existing components before adding new ones.",
	},
	{
		Key:     "accessibility",
		Label:   "Accessibility",
		Hint:    "The standard you aim for, and rules for components.",
		Effect:  "The agent checks changed UI against it and reports breaks in the accessibility category.",
		Example: "WCAG 2.2 AA.\nEverything clickable works with the keyboard and has an accessible name.",
	},
	{
		Key:     "performance",
		Label:   "Performance",
		Hint:    "Limits, budgets, or code paths that run very often.",
		Effect:  "Without this, the agent reports only clear problems. With it, it also checks the limits you name.",
		Example: "Lists can have thousands of rows: no request or query per row.",
	},
	{
		Key:     "tests",
		Label:   "Tests",
		Hint:    "When a change needs tests, and what kind.",
		Effect:  "The agent reports missing tests only where this asks for them, so it doesn't ask for tests everywhere.",
		Example: "New business logic needs unit tests.\nText and styling changes don't.",
	},
	{
		Key:     "careful",
		Label:   "Areas that need extra care",
		Hint:    "Paths or modules where a mistake is costly, and why.",
		Effect:  "A change in one of these places is at least medium risk, and the verdict gets questions for a person to check.",
		Example: "src/auth/**: login for every user.\nmigrations/**: changes to production data can't be undone.",
	},
	{
		Key:     "ignore",
		Label:   "What not to report",
		Hint:    "Things the agent should leave alone, such as generated code or known trade-offs.",
		Effect:  "The agent doesn't report these, which keeps the verdict free of noise.",
		Example: "Files in generated/ are built by a script.\nlegacy/ is being replaced, so don't suggest changes there.",
	},
	{
		Key:     "blocking",
		Label:   "What should block a merge",
		Hint:    "What counts as a reason to ask for changes in this repo.",
		Effect:  "Sets how strict the verdict is. Problems like these are critical or high, so the recommendation is changes needed. Anything else is at most medium, so it can't block the merge on its own.",
		Example: "Anything that can lose data, lock users out, or show one user's data to another.",
	},
	{
		Key:     "extra",
		Label:   "Anything else",
		Hint:    "Other things the agent should know.",
		Effect:  "Added as you write it, at the end of the instructions.",
		Example: "The end-to-end tests sometimes time out in CI. That isn't caused by the change.",
	},
}

// RepoInstructions are the user's own agent review instructions for a repo.
type RepoInstructions struct {
	Repo    string            `json:"repo"`
	Path    string            `json:"path"`
	Text    string            `json:"text"`
	Exists  bool              `json:"exists"`
	Answers map[string]string `json:"answers"`
	// Edited: the text was changed by hand after it was built from the form.
	Edited  bool      `json:"edited"`
	Updated time.Time `json:"updated,omitzero"`
}

type repoMeta struct {
	Repo    string            `json:"repo"`
	Answers map[string]string `json:"answers"`
	Built   string            `json:"built,omitempty"`
	Updated time.Time         `json:"updated"`
}

func repoInstructionsDir() string { return filepath.Join(setup.ConfigDir(), "review", "repos") }

var unsafeKey = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// RepoKey is the name a repo's instructions are kept under: owner/name for
// a repo on GitHub, so its project and every imported pull request share
// them, else the folder of its main worktree.
func RepoKey(root string) (label, file string, err error) {
	if owner, name, err := codereview.GitHubRepo(root); err == nil {
		label = owner + "/" + name
		return label, unsafeKey.ReplaceAllString(owner+"__"+name, "-"), nil
	}
	out, err := gitx.Git(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", errors.New("not a git repo")
	}
	main := filepath.Dir(strings.TrimSpace(string(out)))
	label = filepath.Base(main)
	return label, "local__" + unsafeKey.ReplaceAllString(label, "-") + "-" + hash(main), nil
}

func repoPaths(root string) (label, md, meta string, err error) {
	label, file, err := RepoKey(root)
	if err != nil {
		return "", "", "", err
	}
	dir := repoInstructionsDir()
	return label, filepath.Join(dir, file+".md"), filepath.Join(dir, file+".json"), nil
}

// LoadRepoInstructions reads the user's instructions for root's repo.
func LoadRepoInstructions(root string) (*RepoInstructions, error) {
	label, md, metaPath, err := repoPaths(root)
	if err != nil {
		return nil, err
	}
	ri := &RepoInstructions{Repo: label, Path: md, Answers: map[string]string{}}
	var meta repoMeta
	if b, err := os.ReadFile(metaPath); err == nil && json.Unmarshal(b, &meta) == nil {
		if meta.Answers != nil {
			ri.Answers = meta.Answers
		}
		ri.Updated = meta.Updated
	}
	b, err := os.ReadFile(md)
	if err != nil {
		return ri, nil
	}
	ri.Text = string(b)
	ri.Exists = strings.TrimSpace(ri.Text) != ""
	ri.Edited = ri.Exists && meta.Built != "" && meta.Built != hash(ri.Text)
	return ri, nil
}

// BuildRepoInstructions fills the template's gaps with the answers.
func BuildRepoInstructions(repo string, answers map[string]string) (string, error) {
	clean := map[string]string{}
	for _, f := range RepoFields {
		if v := strings.TrimSpace(answers[f.Key]); v != "" {
			clean[f.Key] = v
		}
	}
	if len(clean) == 0 {
		return "", errors.New("fill in at least one field")
	}
	var b strings.Builder
	if err := repoTmpl.Execute(&b, map[string]any{"Repo": repo, "Answers": clean}); err != nil {
		return "", err
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

// SaveRepoAnswers builds root's instructions from the form and saves both.
// The rules from resolved findings stay.
func SaveRepoAnswers(root string, answers map[string]string) (*RepoInstructions, error) {
	label, md, metaPath, err := repoPaths(root)
	if err != nil {
		return nil, err
	}
	text, err := BuildRepoInstructions(label, answers)
	if err != nil {
		return nil, err
	}
	current, err := LoadRepoInstructions(root)
	if err != nil {
		return nil, err
	}
	text = keepResolved(text, current.Text)
	keep := map[string]string{}
	for _, f := range RepoFields {
		if v := strings.TrimSpace(answers[f.Key]); v != "" {
			keep[f.Key] = v
		}
	}
	if err := saveRepo(md, metaPath, text, repoMeta{Repo: label, Answers: keep, Built: hash(text)}); err != nil {
		return nil, err
	}
	return LoadRepoInstructions(root)
}

// SaveRepoText saves instructions the user edited by hand.
func SaveRepoText(root, text string) (*RepoInstructions, error) {
	label, md, metaPath, err := repoPaths(root)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("the instructions are empty: remove them instead")
	}
	meta := repoMeta{Repo: label}
	if b, err := os.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(b, &meta)
	}
	meta.Repo = label
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := saveRepo(md, metaPath, text, meta); err != nil {
		return nil, err
	}
	return LoadRepoInstructions(root)
}

func saveRepo(md, metaPath, text string, meta repoMeta) error {
	if err := os.MkdirAll(filepath.Dir(md), 0o700); err != nil {
		return err
	}
	meta.Updated = time.Now()
	if err := os.WriteFile(md, []byte(text), 0o600); err != nil {
		return err
	}
	return writeJSON(metaPath, meta)
}

// RemoveRepoInstructions deletes the user's instructions for root's repo.
func RemoveRepoInstructions(root string) error {
	_, md, metaPath, err := repoPaths(root)
	if err != nil {
		return err
	}
	for _, p := range []string{md, metaPath} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
