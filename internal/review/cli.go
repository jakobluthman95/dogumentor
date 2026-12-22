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

	"github.com/jakobluthman95/dogumentor/internal/agents"
	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/preview"
)

const usage = `Usage:
  dgm review <doc>               open a doc for review in the desktop app and wait;
                                 prints the feedback
  dgm review plan <file|->       open a plan (Markdown) for review and wait; prints
                                 the decision and feedback
  dgm review code [--repo <dir>] [--base <ref>]
                                 open the changes in a repo (against its base branch)
                                 for code review and wait; prints the feedback. A folder
                                 that isn't a git repo is compared with its snapshot
  dgm review code --snapshot [--repo <dir>]
                                 save a plain folder's files as that snapshot
  dgm review inbox               print reviews sent from the app and mark them delivered
  dgm review watch [--session <id>]
                                 wait until a review is sent to this session (or to any
                                 agent), print it and exit; run it in the background to
                                 be woken when one arrives
  dgm review preview <file|-> [--repo <dir>]
                                 save a component preview document (JSON) the user asked
                                 for with Generate preview in the app, the same as the
                                 preview_document MCP tool
  dgm review show <id>           print one review's feedback (read-only)
  dgm review status              show whether the app runs and how many reviews wait

Agents with Dogumentor's hooks (dgm connect <agent> sets them up):
  dgm review plans <app|editor> [--agent <id>] [--session <id>]
                                 where plans show: for this session when the agent
                                 tells commands its session, else for the agent
  dgm review hook <plan|prompt|session> [--agent <id>]
                                 hook entry points (read the agent's hook JSON on stdin;
                                 without --agent, hooks set up before agents were named)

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
	case "watch":
		fs := flag.NewFlagSet("review watch", flag.ContinueOnError)
		session := fs.String("session", "", "the session to watch for (default: from the agent running this command)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return watchCmd(dir, *session, 2*time.Second, os.Stdout)
	case "preview":
		fs := flag.NewFlagSet("review preview", flag.ContinueOnError)
		repo := fs.String("repo", ".", "a folder inside the repo the file belongs to")
		if len(args) < 2 {
			return errors.New("usage: dgm review preview <file|-> [--repo <dir>]")
		}
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		return previewCmd(*repo, args[1], os.Stdout)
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
		fs := flag.NewFlagSet("review hook", flag.ContinueOnError)
		agent := fs.String("agent", "claude-code", "the agent calling the hook")
		if len(args) < 2 {
			return errors.New("usage: dgm review hook <plan|prompt|session> [--agent <id>]")
		}
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		return RunHook(dir, *agent, args[1], os.Stdin, os.Stdout, time.Now())
	}
	if len(args) != 1 {
		return errors.New("usage: dgm review <doc>")
	}
	return docCmd(dir, args[0])
}

func plansCmd(dir string, args []string) error {
	fs := flag.NewFlagSet("review plans", flag.ContinueOnError)
	session := fs.String("session", "", "the session ID (default: from the agent running this command)")
	agent := fs.String("agent", "", "set it for every session of this agent")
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
		return errors.New("usage: dgm review plans <app|editor> [--agent <id>] [--session <id>]")
	}
	id := *session
	if id == "" && *agent == "" {
		id = shellSession()
	}
	if id == "" {
		if *agent == "" {
			return fmt.Errorf("no session: this agent doesn't tell commands its session, so pass --agent <id> "+
				"to set it for all its sessions (agents with a plan hook: %s)", strings.Join(planHookAgents(), ", "))
		}
		if !HasHook(*agent, HookPlan) {
			return fmt.Errorf("%s has no plan hook, so its plans can't open in the app by themselves; "+
				"the agent sends them with review_plan (MCP) or dgm review plan instead", agentsLabel(*agent))
		}
		if err := SetAgentPlans(dir, *agent, where); err != nil {
			return err
		}
		if where == PlansInApp {
			fmt.Printf("Plans from %s open in the Dogumentor app.\n", agentsLabel(*agent))
			if err := EnsureApp(dir); err != nil {
				fmt.Fprintln(os.Stderr, "dgm:", err, "- plans will show in the agent until it runs.")
			}
		} else {
			fmt.Printf("Plans from %s show in the agent.\n", agentsLabel(*agent))
		}
		return nil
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
	if a, id := shellAgent(); id != "" {
		fmt.Printf("Plans in this %s session: %s\n", a.Label, PlansFor(dir, a.ID, id))
	}
	fmt.Println("Desktop app running:", Running(dir))
	fmt.Println("Reviews sent from the app, not yet picked up:", Waiting(dir, nil))
	return nil
}

func inboxCmd(dir string) error {
	var targets []string
	if id := shellSession(); id != "" {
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

func watchCmd(dir, session string, every time.Duration, out io.Writer) error {
	if session == "" {
		session = shellSession()
	}
	var targets []string
	if session != "" {
		targets = append(targets, TargetSession+session)
	}
	for {
		if Waiting(dir, targets) > 0 {
			if got := TakeInbox(dir, targets, time.Now()); len(got) > 0 {
				fmt.Fprint(out, InboxText(got))
				return nil
			}
		}
		time.Sleep(every)
	}
}

func previewCmd(repo, file string, out io.Writer) error {
	var data []byte
	var err error
	if file == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(file)
	}
	if err != nil {
		return err
	}
	var d preview.Document
	if err := json.Unmarshal(data, &d); err != nil {
		return fmt.Errorf("reading the preview document: %w", err)
	}
	root, err := codereview.Root(repo)
	if err != nil {
		if root, err = codereview.FolderRoot(repo); err != nil {
			return err
		}
	}
	if err := preview.Save(root, &d, time.Now()); err != nil {
		return err
	}
	cur, _ := os.ReadFile(filepath.Join(root, d.Path))
	n := 0
	for _, f := range preview.Check(root, &d, "", string(cur)) {
		if f.Version != "new" && f.Version != "context" {
			continue
		}
		if n == 0 {
			fmt.Fprintln(out, "Saved, but the new version's markup or the page context doesn't match the source here; fix these and save again:")
		}
		n++
		fmt.Fprintf(out, "- %s, line %d: %s\n", f.Target, f.Line, f.Message)
	}
	if n == 0 {
		fmt.Fprintln(out, "Saved. The user can open it with View preview in code review.")
	}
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
		Session: shellSession(),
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
		Session: shellSession(),
		Client:  shellClient(),
		Cwd:     cwd,
		Round:   1,
	}
	LinkPlan(dir, r, time.Now())
	fmt.Fprintln(os.Stderr, "Waiting for the user's review of the plan in the Dogumentor desktop app…")
	out, err := Request(dir, r)
	if err != nil {
		return err
	}
	fmt.Print(Feedback(out))
	return nil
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
	snap := fs.Bool("snapshot", false, "for a folder that isn't a git repo: save its files as the baseline and stop")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *snap {
		root, err := codereview.FolderRoot(*repo)
		if err != nil {
			return err
		}
		if _, err := codereview.Root(root); err == nil {
			return errors.New("this is a git repo: code review compares it with its base branch, no snapshot needed")
		}
		info, err := codereview.TakeSnapshot(root)
		if err != nil {
			return err
		}
		fmt.Printf("Saved a snapshot of %d files in %s; its code review now shows changes from here on.\n", info.Files, root)
		return nil
	}
	r, err := NewCodeReview(*repo, *base)
	if err != nil {
		return err
	}
	if *base != "" && !r.Folder {
		_ = codereview.RememberBase(r.Repo, codereview.Branch(r.Repo), *base)
	}
	r.Session = shellSession()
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

func planHookAgents() []string {
	var out []string
	for _, id := range HookAgents() {
		if HasHook(id, HookPlan) {
			out = append(out, id)
		}
	}
	return out
}

func agentsLabel(id string) string { return agents.Label(id) }
