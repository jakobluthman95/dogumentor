package review

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/docs"
)

const usage = `Usage:
  dgm review <doc>               open a doc for review in the desktop app and wait;
                                 prints the feedback
  dgm review plan <file|->       open a plan (Markdown) for review and wait; prints
                                 the decision and feedback
  dgm review code [--repo <dir>] [--base <ref>]
                                 open the changes in a repo (against its base branch)
                                 for code review and wait; prints the feedback
  dgm review inbox               print reviews sent from the app and mark them delivered
  dgm review show <id>           print one review's feedback (read-only)
  dgm review status              show whether the app runs and how many reviews wait

Claude Code only:
  dgm review plans <app|editor> [--session <id>]
                                 where this session shows its plans; outside a Claude
                                 Code command, pass the session ID with --session
  dgm review hook <plan|prompt>  hook entry points (read hook JSON on stdin)

Agents with MCP use dgm mcp instead (see dgm mcp --help).`

func Run(dir string, args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Println(usage)
		return nil
	}
	switch args[0] {
	case "plans":
		return plansCmd(dir, args[1:])
	case "status":
		return statusCmd(dir)
	case "inbox":
		return inboxCmd(dir)
	case "show":
		if len(args) != 2 {
			return errors.New("usage: dgm review show <id>")
		}
		return showCmd(dir, args[1])
	case "code":
		return codeCmd(dir, args[1:])
	case "plan":
		if len(args) != 2 {
			return errors.New("usage: dgm review plan <file|->")
		}
		return planCmd(dir, args[1])
	case "hook":
		if len(args) != 2 {
			return errors.New("usage: dgm review hook <plan|prompt>")
		}
		switch args[1] {
		case "plan":
			return PlanHook(dir, os.Stdin, os.Stdout)
		case "prompt":
			return PromptHook(dir, os.Stdin, os.Stdout, time.Now())
		}
		return fmt.Errorf("unknown hook %q", args[1])
	}
	if len(args) != 1 {
		return errors.New("usage: dgm review <doc>")
	}
	return docCmd(dir, args[0])
}

// ClaudeCodeLabel names Claude Code and the app it runs in, from the
// CLAUDE_CODE_ENTRYPOINT it sets for commands and hooks.
func ClaudeCodeLabel() string {
	switch ep := os.Getenv("CLAUDE_CODE_ENTRYPOINT"); {
	case ep == "claude-vscode":
		return "Claude Code (VS Code)"
	case ep == "cli":
		return "Claude Code (terminal)"
	case strings.Contains(ep, "desktop"):
		return "Claude Code (desktop app)"
	case strings.Contains(ep, "jetbrains"):
		return "Claude Code (JetBrains)"
	default:
		return "Claude Code"
	}
}

func shellClient() string {
	if os.Getenv("CLAUDE_CODE_SESSION_ID") != "" {
		return ClaudeCodeLabel()
	}
	return ""
}

func plansCmd(dir string, args []string) error {
	fs := flag.NewFlagSet("review plans", flag.ContinueOnError)
	session := fs.String("session", "", "Claude Code session ID (default $CLAUDE_CODE_SESSION_ID)")
	var where string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		where, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if where == "" && fs.NArg() == 1 {
		where = fs.Arg(0)
	}
	if where != PlansInApp && where != PlansInEditor {
		return errors.New("usage: dgm review plans <app|editor> [--session <id>]")
	}
	id := *session
	if id == "" {
		id = os.Getenv("CLAUDE_CODE_SESSION_ID")
	}
	if id == "" {
		return errors.New("no Claude Code session: run this from Claude Code (it sets CLAUDE_CODE_SESSION_ID), " +
			"or pass the session ID with --session <id>")
	}
	cwd, _ := os.Getwd()
	if err := UpdateSession(dir, id, func(s *Session) {
		s.Plans = where
		s.LastSeen = time.Now()
		if s.Cwd == "" {
			s.Cwd = cwd
		}
	}); err != nil {
		return err
	}
	if where == PlansInApp {
		fmt.Println("Plans in this session open in the Dogumentor app.")
		if err := EnsureApp(dir); err != nil {
			fmt.Fprintln(os.Stderr, "dgm:", err, "- plans will show in the editor until it runs.")
		}
	} else {
		fmt.Println("Plans in this session show in the editor.")
	}
	return nil
}

func statusCmd(dir string) error {
	if id := os.Getenv("CLAUDE_CODE_SESSION_ID"); id != "" {
		s, _ := GetSession(dir, id)
		where := s.Plans
		if where == "" {
			where = "not set (editor)"
		}
		fmt.Println("Plans in this Claude Code session:", where)
	}
	fmt.Println("Desktop app running:", Running(dir))
	fmt.Println("Reviews sent from the app, not yet picked up:", Waiting(dir, nil))
	return nil
}

func inboxCmd(dir string) error {
	var targets []string
	if id := os.Getenv("CLAUDE_CODE_SESSION_ID"); id != "" {
		targets = append(targets, TargetSession+id)
	}
	got := TakeInbox(dir, targets, time.Now())
	if len(got) == 0 {
		fmt.Println("No reviews waiting.")
		return nil
	}
	fmt.Print(InboxText(got))
	return nil
}

func showCmd(dir, id string) error {
	r, err := Load(dir, id)
	if err != nil {
		return fmt.Errorf("no review %s", id)
	}
	fmt.Print(Feedback(r))
	return nil
}

func docCmd(dir, arg string) error {
	path, rel, err := docs.ResolveDoc(dir, arg)
	if err != nil {
		return err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	r := &Review{
		Kind:    Doc,
		Rel:     filepath.ToSlash(rel),
		Title:   docs.Title(rel, content),
		Content: string(content),
		Session: os.Getenv("CLAUDE_CODE_SESSION_ID"),
		Client:  shellClient(),
		Cwd:     cwd,
	}
	fmt.Fprintf(os.Stderr, "Waiting for the user's review of %s in the Dogumentor desktop app…\n", r.Rel)
	out, err := Request(dir, r)
	if err != nil {
		return err
	}
	fmt.Print(Feedback(out))
	return nil
}

func planCmd(dir, arg string) error {
	var content []byte
	var err error
	if arg == "-" {
		content, err = io.ReadAll(os.Stdin)
	} else {
		content, err = os.ReadFile(arg)
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(content)) == "" {
		return errors.New("the plan is empty")
	}
	cwd, _ := os.Getwd()
	r := &Review{
		Kind:    Plan,
		Title:   PlanTitle(string(content)),
		Content: string(content),
		Session: os.Getenv("CLAUDE_CODE_SESSION_ID"),
		Client:  shellClient(),
		Cwd:     cwd,
		Round:   1,
	}
	fmt.Fprintln(os.Stderr, "Waiting for the user's review of the plan in the Dogumentor desktop app…")
	out, err := Request(dir, r)
	if err != nil {
		return err
	}
	fmt.Print(Feedback(out))
	return nil
}

type hookInput struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Prompt    string `json:"prompt"`
	ToolInput struct {
		Plan         string `json:"plan"`
		PlanFilePath string `json:"planFilePath"`
	} `json:"tool_input"`
}

func readHookInput(in io.Reader) (hookInput, error) {
	var h hookInput
	err := json.NewDecoder(in).Decode(&h)
	return h, err
}

// PlanHook handles Claude Code's PermissionRequest for ExitPlanMode. It
// writes nothing, leaving the editor's plan dialog in charge, unless the
// session chose the app and the app is reachable.
func PlanHook(dir string, in io.Reader, out io.Writer) error {
	h, err := readHookInput(in)
	if err != nil {
		return err
	}
	s, ok := GetSession(dir, h.SessionID)
	if !ok || s.Plans != PlansInApp || strings.TrimSpace(h.ToolInput.Plan) == "" {
		return nil
	}
	r := &Review{
		Kind:    Plan,
		Title:   PlanTitle(h.ToolInput.Plan),
		Content: h.ToolInput.Plan,
		Session: h.SessionID,
		Client:  ClaudeCodeLabel(),
		Cwd:     h.Cwd,
		Round:   1,
	}
	if prev := LastPlan(dir, h.SessionID); prev != nil && prev.Decision == Changes {
		r.Previous = prev.Content
		r.PrevID = prev.ID
		r.Round = prev.Round + 1
	}
	got, err := Request(dir, r)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dgm:", err, "- showing the plan in the editor instead.")
		return nil
	}
	var decision map[string]any
	switch got.Decision {
	case Approved:
		decision = map[string]any{"behavior": "allow"}
		if got.Mode != "" {
			decision["updatedPermissions"] = []map[string]any{
				{"type": "setMode", "mode": got.Mode, "destination": "session"},
			}
		}
	case Changes:
		decision = map[string]any{
			"behavior": "deny",
			"message": Feedback(got) + "\nRevise the plan to address every comment, then call " +
				"ExitPlanMode again so the user can review the new version.",
		}
	default:
		return nil
	}
	return json.NewEncoder(out).Encode(map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName": "PermissionRequest",
			"decision":      decision,
		},
	})
}

// PromptHook handles Claude Code's UserPromptSubmit: it records the session
// and hands it reviews sent from the app.
func PromptHook(dir string, in io.Reader, out io.Writer, now time.Time) error {
	h, err := readHookInput(in)
	if err != nil || h.SessionID == "" {
		return err
	}
	_ = UpdateSession(dir, h.SessionID, func(s *Session) {
		s.LastSeen = now
		s.Cwd = h.Cwd
		s.Client = ClaudeCodeLabel()
	})
	text := InboxText(TakeInbox(dir, []string{TargetSession + h.SessionID}, now))
	if text == "" {
		return nil
	}
	return json.NewEncoder(out).Encode(map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "UserPromptSubmit",
			"additionalContext": text,
		},
	})
}

// PlanTitle is the first heading of a plan, or "Plan".
func PlanTitle(plan string) string {
	for _, line := range strings.Split(plan, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			return strings.TrimSpace(strings.TrimLeft(line, "#"))
		}
	}
	return "Plan"
}

// LinkRound makes a code review the next round of the repo's last review
// when that one asked for changes.
func LinkRound(dir string, r *Review) {
	if prev := LastCode(dir, r.Repo); prev != nil && prev.Decision == Changes {
		r.PrevID = prev.ID
		r.Round = max(prev.Round, 1) + 1
	} else {
		r.Round = 1
	}
}

func codeCmd(dir string, args []string) error {
	fs := flag.NewFlagSet("review code", flag.ContinueOnError)
	repo := fs.String("repo", ".", "the repo to review")
	base := fs.String("base", "", "the branch to compare with (detected when empty)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	r, err := NewCodeReview(*repo, *base)
	if err != nil {
		return err
	}
	if *base != "" {
		_ = codereview.RememberBase(r.Repo, codereview.Branch(r.Repo), *base)
	}
	r.Session = os.Getenv("CLAUDE_CODE_SESSION_ID")
	r.Client = shellClient()
	LinkRound(dir, r)
	fmt.Fprintf(os.Stderr, "Waiting for the user's code review of %s (against %s) in the Dogumentor app…\n", r.Title, r.Base)
	out, err := Request(dir, r)
	if err != nil {
		return err
	}
	fmt.Print(Feedback(out))
	return nil
}
