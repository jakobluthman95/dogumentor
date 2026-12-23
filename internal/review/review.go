// Package review stores reviews of plans and docs made in the desktop app,
// and carries them between agent hooks, the Dogumentor CLI and the app.
package review

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jakobluthman95/dogumentor/internal/history"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

type Kind string

const (
	Plan Kind = "plan"
	Doc  Kind = "doc"
	Code Kind = "code"
	// Board: a whiteboard the user sent to an agent from the app.
	Board Kind = "board"
	// Finding: a finding from an agent review the user wants an agent to fix.
	Finding Kind = "finding"
)

type Decision string

const (
	Open      Decision = ""
	Approved  Decision = "approved"
	Changes   Decision = "changes"
	Dismissed Decision = "dismissed"
)

type Origin string

const (
	// FromAgent reviews were asked for by an agent (plan hook, dgm review or
	// the MCP server); the agent is waiting for the decision.
	FromAgent Origin = "agent"
	// FromApp reviews were started in the app; the agent fetches them, or
	// they are delivered by the prompt hook or Orca.
	FromApp Origin = "app"

	legacyFromClaude Origin = "claude"
)

type Comment struct {
	ID      string `json:"id"`
	Quote   string `json:"quote"`
	Section string `json:"section"`
	Body    string `json:"body"`

	// Code review comments are anchored to lines of a file. Side is "new"
	// (the working tree) or "old" (the base). Code holds the quoted lines.
	File      string `json:"file,omitempty"`
	Side      string `json:"side,omitempty"`
	StartLine int    `json:"startLine,omitempty"`
	EndLine   int    `json:"endLine,omitempty"`
	Code      string `json:"code,omitempty"`
	// Author is empty for the user's own comments, or "github:<login>" for
	// comments pulled in from a pull request, with URL linking to them.
	Author string `json:"author,omitempty"`
	URL    string `json:"url,omitempty"`

	Attachments []Attachment `json:"attachments,omitempty"`
}

type Review struct {
	ID       string    `json:"id"`
	Kind     Kind      `json:"kind"`
	Origin   Origin    `json:"origin"`
	Rel      string    `json:"rel,omitempty"`
	Title    string    `json:"title"`
	Content  string    `json:"content"`
	Previous string    `json:"previous,omitempty"`
	PrevID   string    `json:"previousId,omitempty"`
	Round    int       `json:"round,omitempty"`
	Session  string    `json:"session,omitempty"`
	Agent    string    `json:"agent,omitempty"`
	Client   string    `json:"client,omitempty"`
	Cwd      string    `json:"cwd,omitempty"`
	Comments []Comment `json:"comments"`
	Note     string    `json:"note"`
	Decision Decision  `json:"decision"`
	Mode     string    `json:"mode,omitempty"`
	// Modes: the agent can switch its permission mode when a plan is approved.
	Modes   bool      `json:"modes,omitempty"`
	Target  string    `json:"target,omitempty"`
	Created time.Time `json:"created"`
	Decided time.Time `json:"decided,omitzero"`
	Sent    time.Time `json:"sent,omitzero"`

	// Code reviews: the repo, the base it was compared with, the commit, the
	// open PR if any, and the new side of each changed file as it was shown,
	// so the next round can show what changed since.
	Repo  string            `json:"repo,omitempty"`
	Base  string            `json:"base,omitempty"`
	Head  string            `json:"head,omitempty"`
	PR    int               `json:"pr,omitempty"`
	Files map[string]string `json:"files,omitempty"`
	// Folder: Repo isn't a git repo; Base describes its snapshot.
	Folder bool `json:"folder,omitempty"`
}

func Dir(docsDir string) string { return filepath.Join(docsDir, history.DataDir, "reviews") }

// SocketPath is where the app for a docs folder listens for review
// requests. It lives outside the docs folder because unix socket paths are
// limited to about 100 bytes.
func SocketPath(docsDir string) string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = os.TempDir()
		}
		base = filepath.Join(home, ".config")
	}
	sum := sha256.Sum256([]byte(filepath.Clean(docsDir)))
	return filepath.Join(base, "dogumentor", "desktop-"+hex.EncodeToString(sum[:4])+".sock")
}

func NewID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b)
}

func validID(id string) bool {
	return id != "" && !strings.ContainsAny(id, `/\.`)
}

func Save(docsDir string, r *Review) error {
	if !validID(r.ID) {
		return fmt.Errorf("invalid review id %q", r.ID)
	}
	if r.Comments == nil {
		r.Comments = []Comment{}
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(Dir(docsDir), r.ID+".json"), b)
}

func Load(docsDir, id string) (*Review, error) {
	if !validID(id) {
		return nil, fmt.Errorf("invalid review id %q", id)
	}
	b, err := os.ReadFile(filepath.Join(Dir(docsDir), id+".json"))
	if err != nil {
		return nil, err
	}
	var r Review
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	if r.Origin == legacyFromClaude {
		r.Origin = FromAgent
	}
	return &r, nil
}

// List returns every stored review, newest first.
func List(docsDir string) ([]*Review, error) {
	entries, err := os.ReadDir(Dir(docsDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Review
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") || name == sessionsFile {
			continue
		}
		r, err := Load(docsDir, strings.TrimSuffix(name, ".json"))
		if err != nil {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}

func Delete(docsDir, id string) error {
	if !validID(id) {
		return fmt.Errorf("invalid review id %q", id)
	}
	_ = os.RemoveAll(filepath.Join(Dir(docsDir), id))
	err := os.Remove(filepath.Join(Dir(docsDir), id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// TakeInbox returns the reviews sent from the app that are waiting for one
// of targets (or for any agent) and marks them delivered, oldest first.
func TakeInbox(docsDir string, targets []string, now time.Time) []*Review {
	all, _ := List(docsDir)
	var out []*Review
	for i := len(all) - 1; i >= 0; i-- {
		r := all[i]
		if r.Origin != FromApp || r.Decision != Changes || !r.Sent.IsZero() {
			continue
		}
		if r.Target != "" && !slices.Contains(targets, r.Target) {
			continue
		}
		r.Sent = now
		if err := Save(docsDir, r); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out
}

// Waiting counts the reviews sent from the app that one of targets (or any
// agent) could take.
func Waiting(docsDir string, targets []string) int {
	all, _ := List(docsDir)
	n := 0
	for _, r := range all {
		if r.Origin == FromApp && r.Decision == Changes && r.Sent.IsZero() &&
			(r.Target == "" || slices.Contains(targets, r.Target)) {
			n++
		}
	}
	return n
}

// InboxText is the message an agent gets for reviews sent from the app.
func InboxText(reviews []*Review) string {
	if len(reviews) == 0 {
		return ""
	}
	parts := make([]string, len(reviews))
	for i, r := range reviews {
		parts[i] = Feedback(r)
	}
	return "Reviews the user sent from the Dogumentor desktop app. First tell the user in a sentence or two that you got " +
		"them and what you'll change, then address each comment; the docs are in the Dogumentor docs folder (dgm --dir " +
		"prints it).\n\n" + strings.Join(parts, "\n---\n\n")
}

// Target prefixes say how a review started in the app reaches its agent.
const (
	TargetSession = "session:" // an agent session, through its hooks
	TargetAgent   = "agent:"   // a running Dogumentor MCP server
	TargetOrca    = "orca:"    // an agent in Orca, delivered at once
)

// LinkPlan makes a plan the next round of the plan it revises: the newest
// plan from the same session (or agent connection, or app and folder) that
// the user sent back with changes in the last day and that has no later
// round yet.
func LinkPlan(docsDir string, r *Review, now time.Time) {
	if r.PrevID != "" {
		return
	}
	all, _ := List(docsDir)
	followed := map[string]bool{}
	for _, x := range all {
		if x.PrevID != "" {
			followed[x.PrevID] = true
		}
	}
	for _, prev := range all {
		if prev.Kind != Plan || prev.Origin == FromApp || prev.ID == r.ID {
			continue
		}
		if !sameAuthor(prev, r) {
			continue
		}
		if prev.Decision != Changes || followed[prev.ID] || now.Sub(prev.Decided) > 24*time.Hour {
			return
		}
		r.Previous = prev.Content
		r.PrevID = prev.ID
		r.Round = max(prev.Round, 1) + 1
		return
	}
}

func sameAuthor(a, b *Review) bool {
	switch {
	case a.Session != "" || b.Session != "":
		return a.Session == b.Session
	case a.Agent != "" && a.Agent == b.Agent:
		return true
	}
	return a.Cwd != "" && a.Cwd == b.Cwd && a.Client == b.Client
}

// Draft returns the open review started in the app for a doc.
func Draft(docsDir, rel string) *Review {
	all, _ := List(docsDir)
	for _, r := range all {
		if r.Kind == Doc && r.Origin == FromApp && r.Rel == rel && r.Decision == Open {
			return r
		}
	}
	return nil
}

// Feedback is the text the agent gets for a decided review.
func Feedback(r *Review) string {
	var b strings.Builder
	subject := "the plan"
	switch r.Kind {
	case Board:
		fmt.Fprintf(&b, "The user sent you the whiteboard %s from Dogumentor. Look at it with read_board (or dgm board show %s) before you answer.\n", r.Rel, r.Rel)
		if note := strings.TrimSpace(r.Note); note != "" {
			b.WriteString("\n## What they ask\n\n" + note + "\n")
		}
		return b.String()
	case Finding:
		fmt.Fprintf(&b, "The user asks you to fix a finding from a code review of %s in Dogumentor. Another agent found it.\n", r.Repo)
		b.WriteString("\n- Check first that it's right. If it isn't, change nothing and tell the user why.\n" +
			"- Fix the whole problem, also in other places the finding names, and nothing else.\n" +
			"- Don't commit or push, and don't open a review yourself: the user has your changes reviewed in Dogumentor.\n" +
			"- When you're done, tell the user in a sentence or two what you changed.\n")
		for i, c := range r.Comments {
			writeCodeComment(&b, i+1, c)
		}
		if note := strings.TrimSpace(r.Note); note != "" {
			b.WriteString("\n## From the user\n\n" + note + "\n")
		}
		return b.String()
	case Doc:
		subject = "the doc " + r.Rel + " (in the Dogumentor docs folder)"
	case Code:
		subject = "the code changes in " + r.Repo
		if r.Base != "" {
			subject += " (compared with " + r.Base + ")"
		}
	}
	switch r.Decision {
	case Approved:
		fmt.Fprintf(&b, "The user approved %s in Dogumentor.\n", subject)
	case Dismissed:
		fmt.Fprintf(&b, "The user closed the review of %s in Dogumentor without a decision.\n", subject)
	default:
		fmt.Fprintf(&b, "The user reviewed %s in Dogumentor and requested changes.\n", subject)
	}
	if len(r.Comments) > 0 {
		b.WriteString("\n## Comments\n")
		for i, c := range r.Comments {
			if c.File != "" {
				writeCodeComment(&b, i+1, c)
				writeImages(&b, c)
				continue
			}
			fmt.Fprintf(&b, "\n### %d.", i+1)
			if c.Section != "" {
				fmt.Fprintf(&b, " In \"%s\"", c.Section)
			}
			b.WriteString("\n\n")
			for _, line := range strings.Split(strings.TrimSpace(c.Quote), "\n") {
				b.WriteString("> " + line + "\n")
			}
			b.WriteString("\n" + strings.TrimSpace(c.Body) + "\n")
			writeImages(&b, c)
		}
	}
	if note := strings.TrimSpace(r.Note); note != "" {
		b.WriteString("\n## Overall\n\n" + note + "\n")
	}
	return b.String()
}

func writeImages(b *strings.Builder, c Comment) {
	if len(c.Attachments) == 0 {
		return
	}
	b.WriteString("\nImages the user attached (open them to see what they mean):\n")
	for _, a := range c.Attachments {
		fmt.Fprintf(b, "- %s: %s\n", a.Name, a.Path)
	}
}

func writeCodeComment(b *strings.Builder, n int, c Comment) {
	where := c.File
	if c.StartLine > 0 {
		where += fmt.Sprintf(":%d", c.StartLine)
		if c.EndLine > c.StartLine {
			where += fmt.Sprintf("-%d", c.EndLine)
		}
	}
	side := "new"
	if c.Side == "old" {
		side = "old, before the change"
	}
	fmt.Fprintf(b, "\n### %d. `%s` (%s)", n, where, side)
	if login, ok := strings.CutPrefix(c.Author, "github:"); ok {
		fmt.Fprintf(b, ", from @%s on the pull request", login)
	}
	b.WriteString("\n\n")
	if code := strings.TrimRight(c.Code, "\n"); code != "" {
		b.WriteString("```\n" + code + "\n```\n\n")
	}
	b.WriteString(strings.TrimSpace(c.Body) + "\n")
	if c.URL != "" {
		b.WriteString("(" + c.URL + ")\n")
	}
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}
