package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/ghcli"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/pr-review"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/settings"
)

const (
	EventPRsChanged = "prs:changed"
	// EventPROpen asks the UI to show a review request (its key), after
	// the user clicked its notification.
	EventPROpen = "prs:open"
)

// PRService finds the pull requests the user is asked to review, through
// the GitHub CLI only, and tells them about new ones. It checks nothing
// until gh is installed and logged in and a repo is watched; it looks at gh
// again at launch, when Settings asks, and after its login stops working.
type PRService struct {
	reviews *ReviewService

	mu       sync.Mutex
	gh       ghcli.Status
	kick     chan struct{}
	next     time.Time
	checking bool

	notifyOnce sync.Once
	notifier   *notifications.NotificationService
}

func newPRService(reviews *ReviewService) *PRService {
	return &PRService{reviews: reviews, kick: make(chan struct{}, 1)}
}

// RequestView is a review request with its import, if any.
type RequestView struct {
	prreview.Request
	Imported *prreview.Imported `json:"imported,omitempty"`
}

// Requests is everything the sidebar's Review requests section shows.
type Requests struct {
	GitHub   ghcli.Status         `json:"github"`
	Watching bool                 `json:"watching"`
	Checking bool                 `json:"checking"`
	Checked  time.Time            `json:"checked,omitzero"`
	Next     time.Time            `json:"next,omitzero"`
	Error    string               `json:"error,omitempty"`
	Requests []RequestView        `json:"requests"`
	Imported []*prreview.Imported `json:"imported"`
}

func (s *PRService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go s.loop(ctx)
	return nil
}

func (s *PRService) loop(ctx context.Context) {
	s.refreshGitHub(ctx)
	for {
		wait := s.poll(ctx)
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.kick:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// poll checks once when it can, and says how long to wait for the next.
// Without gh or a watched repo it waits for a kick (a day at most).
func (s *PRService) poll(ctx context.Context) time.Duration {
	const idle = 24 * time.Hour
	st, err := settings.Load()
	if err != nil || len(st.PRWatch.Repos) == 0 {
		s.setNext(time.Time{})
		return idle
	}
	s.mu.Lock()
	ready := s.gh.State == ghcli.Ready
	s.mu.Unlock()
	if !ready {
		s.setNext(time.Time{})
		return idle
	}
	s.setChecking(true)
	cctx, cancel := context.WithTimeout(ctx, time.Minute)
	reqs, err := prreview.Fetch(cctx, st.PRWatch)
	cancel()
	s.setChecking(false)
	if errors.Is(err, ghcli.ErrUnauthorized) {
		s.mu.Lock()
		s.gh = ghcli.Status{State: ghcli.LoggedOut, Checked: time.Now(), Detail: "the GitHub CLI's login stopped working: run gh auth login, then Check again in Settings"}
		s.mu.Unlock()
		prreview.Record(nil, err, time.Now())
		s.setNext(time.Time{})
		s.emit()
		return idle
	}
	_, fresh := prreview.Record(reqs, err, time.Now())
	if len(fresh) > 0 && st.PRWatch.Notifies() {
		s.notify(fresh)
	}
	wait := time.Duration(st.PRWatch.Interval()) * time.Minute
	s.setNext(time.Now().Add(wait))
	s.emit()
	return wait
}

func (s *PRService) setNext(t time.Time) {
	s.mu.Lock()
	s.next = t
	s.mu.Unlock()
}

func (s *PRService) setChecking(on bool) {
	s.mu.Lock()
	s.checking = on
	s.mu.Unlock()
	s.emit()
}

func (s *PRService) wake() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

func (s *PRService) emit() {
	if app := application.Get(); app != nil {
		app.Event.Emit(EventPRsChanged, "")
	}
}

func (s *PRService) refreshGitHub(ctx context.Context) ghcli.Status {
	st := ghcli.Check(ctx)
	s.mu.Lock()
	s.gh = st
	s.mu.Unlock()
	s.emit()
	return st
}

// GitHub is how the GitHub CLI stood at the last look.
func (s *PRService) GitHub() ghcli.Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gh
}

// CheckGitHub looks at the GitHub CLI again and, if it's ready, checks for
// review requests right away.
func (s *PRService) CheckGitHub() ghcli.Status {
	st := s.refreshGitHub(context.Background())
	s.wake()
	return st
}

// CheckNow checks for review requests right away.
func (s *PRService) CheckNow() { s.wake() }

// Watch returns which review requests are checked for.
func (s *PRService) Watch() settings.PRWatch {
	st, err := settings.Load()
	if err != nil {
		return settings.PRWatch{Repos: []settings.PRWatchRepo{}}
	}
	return st.PRWatch
}

// SaveWatch stores which review requests to check for, and checks now.
func (s *PRService) SaveWatch(w settings.PRWatch) error {
	var repos []settings.PRWatchRepo
	for _, r := range w.Repos {
		r.Repo = strings.Trim(strings.TrimSpace(r.Repo), "/")
		r.Repo = strings.TrimSuffix(strings.TrimPrefix(r.Repo, "https://github.com/"), ".git")
		if r.Repo == "" {
			continue
		}
		if strings.Count(r.Repo, "/") != 1 {
			return fmt.Errorf("%q isn't owner/name", r.Repo)
		}
		var bases []string
		for _, b := range r.Bases {
			if b = strings.TrimSpace(b); b != "" {
				bases = append(bases, b)
			}
		}
		r.Bases = bases
		if r.Bases == nil {
			r.Bases = []string{}
		}
		repos = append(repos, r)
	}
	if repos == nil {
		repos = []settings.PRWatchRepo{}
	}
	w.Repos = repos
	if _, err := settings.Update(func(st *settings.Settings) { st.PRWatch = w }); err != nil {
		return err
	}
	if len(repos) > 0 && w.Notifies() {
		go s.askToNotify()
	}
	s.wake()
	return nil
}

// WatchSuggestions are the GitHub repos of the projects listed for code
// review, as owner/name, for adding to the watch list.
func (s *PRService) WatchSuggestions() []string {
	st, _ := settings.Load()
	out := []string{}
	seen := map[string]bool{}
	if st == nil {
		return out
	}
	for _, root := range st.Repos {
		if !codereview.IsRepo(root) {
			continue
		}
		owner, name, err := codereview.GitHubRepo(root)
		if err != nil {
			continue
		}
		key := strings.ToLower(owner + "/" + name)
		if !seen[key] {
			seen[key] = true
			out = append(out, owner+"/"+name)
		}
	}
	return out
}

// Requests returns the review requests from the last check, and the
// imported pull requests.
func (s *PRService) Requests() Requests {
	st := prreview.LoadState()
	w := s.Watch()
	imports := prreview.Imports()
	byKey := map[string]*prreview.Imported{}
	for _, imp := range imports {
		byKey[imp.Key()] = imp
	}
	s.mu.Lock()
	out := Requests{GitHub: s.gh, Checking: s.checking, Next: s.next, Watching: len(w.Repos) > 0,
		Checked: st.Checked, Error: st.Error, Requests: []RequestView{}, Imported: imports}
	s.mu.Unlock()
	for _, r := range prreview.Filter(st.Requests, w) {
		out.Requests = append(out.Requests, RequestView{Request: r, Imported: byKey[r.Key()]})
	}
	return out
}

func (s *PRService) ready() error {
	s.mu.Lock()
	st := s.gh
	s.mu.Unlock()
	if st.State != ghcli.Ready {
		st = s.refreshGitHub(context.Background())
	}
	if st.State != ghcli.Ready {
		return errors.New("this needs the GitHub CLI: " + st.Detail)
	}
	return nil
}

func listedRepos() []string {
	st, err := settings.Load()
	if err != nil {
		return nil
	}
	return st.Repos
}

// Import checks out a pull request in a worktree of its own (see
// prreview.Import). ref is a review request's key, a PR link or owner/name#number.
func (s *PRService) Import(ref string) (*prreview.Imported, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	repo, number, err := prreview.ParseRef(ref)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var req *prreview.Request
	for _, r := range prreview.LoadState().Requests {
		if r.Key() == prreview.Key(repo, number) {
			req = &r
			break
		}
	}
	if req == nil {
		r, err := prreview.RequestFor(ctx, repo, number)
		if err != nil {
			return nil, err
		}
		req = &r
	}
	source, err := prreview.FindClone(listedRepos(), req.Repo)
	if err != nil {
		return nil, err
	}
	imp, err := prreview.Import(ctx, source, *req)
	s.emit()
	return imp, err
}

// UpdateImport fetches an imported pull request again. With discard set,
// local changes in its worktree (such as applied suggestions) are dropped.
func (s *PRService) UpdateImport(repo string, number int, discard bool) (*prreview.Imported, error) {
	imp, err := prreview.Update(context.Background(), repo, number, discard)
	s.emit()
	return imp, err
}

// RemoveImport deletes an imported pull request's worktree.
func (s *PRService) RemoveImport(repo string, number int) error {
	err := prreview.Remove(repo, number)
	s.emit()
	return err
}

// StaticChecks runs Dogumentor's own checks on a repo's changes.
func (s *PRService) StaticChecks(root, mergeBase string) ([]prreview.StaticFinding, error) {
	files, err := codereview.Changes(root, mergeBase)
	if err != nil {
		return nil, err
	}
	out := prreview.Static(root, mergeBase, files)
	if out == nil {
		out = []prreview.StaticFinding{}
	}
	return out, nil
}

// AgentReviewStart is a new agent review, the message for the agent, and
// how it was delivered ("" when the user has to paste it).
type AgentReviewStart struct {
	Job      *prreview.Job `json:"job"`
	Text     string        `json:"text"`
	Delivery string        `json:"delivery"`
}

// StartAgentReview runs the static checks, saves an agent review of root
// against base, and sends the request to target: an agent session or an
// agent in Orca. Any other target gets the text to paste into an agent.
// After an earlier review of the branch, the agent gets what became of its
// findings, and with onlyChanges it reviews only the files changed since.
func (s *PRService) StartAgentReview(root, base, note, target string, onlyChanges bool) (*AgentReviewStart, error) {
	root, err := codereview.Root(root)
	if err != nil {
		return nil, err
	}
	if base == "" {
		return nil, errors.New("pick the branch to compare with first")
	}
	mb, err := codereview.MergeBase(root, base)
	if err != nil {
		return nil, err
	}
	files, err := codereview.Changes(root, mb)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("there are no changes to review")
	}
	head, _ := codereviewHead(root)
	toReview, excluded := prreview.Split(files)
	if len(toReview) == 0 {
		return nil, errors.New("every changed file is a lock file, generated or binary, so there's nothing for an agent to review")
	}
	branch := codereview.Branch(root)
	j := &prreview.Job{Root: root, Branch: branch, Base: base, MergeBase: mb, Commit: head, Note: strings.TrimSpace(note), Target: target,
		Files: toReview, Excluded: excluded, Instructions: prreview.FindInstructions(root, mb, toReview),
		Static: prreview.Static(root, mb, files), Snapshot: prreview.Snapshot(root, toReview)}
	if prev := prreview.Latest(root, branch); prev != nil {
		var changed []string
		if onlyChanges {
			changed = prev.ChangedSince(toReview)
		}
		j.Follow(prev, changed)
	}
	j.Title = "Changes in " + branch
	if imp := prreview.ImportedAt(root); imp != nil {
		j.Repo, j.PR, j.Title, j.URL = imp.Repo, imp.Number, imp.Title, imp.URL
	} else if owner, name, err := codereview.GitHubRepo(root); err == nil {
		if pr, _ := codereview.FindPR(owner, name, codereview.Branch(root)); pr != nil {
			j.Repo, j.PR, j.Title, j.URL = owner+"/"+name, pr.Number, pr.Title, pr.URL
		}
	}
	if err := prreview.NewJob(j); err != nil {
		return nil, err
	}
	if err := prreview.WriteContext(context.Background(), j, files); err != nil {
		return nil, err
	}
	if _, err := prreview.WriteGuide(j); err != nil {
		return nil, err
	}
	if err := prreview.WriteYours(j); err != nil {
		return nil, err
	}
	if _, err := prreview.UpdateJob(j.ID, func(saved *prreview.Job) error { saved.Context, saved.Yours = j.Context, j.Yours; return nil }); err != nil {
		return nil, err
	}
	text := prreview.RequestText(j)
	out := &AgentReviewStart{Job: j, Text: text}
	if handle, ok := strings.CutPrefix(target, review.TargetOrca); ok {
		if err := review.OrcaSend(context.Background(), handle, text); err != nil {
			return out, nil
		}
		out.Delivery = "Sent to the agent in Orca."
	} else if sid, ok := strings.CutPrefix(target, review.TargetSession); ok {
		if err := review.SessionSend(context.Background(), sid, text); err == nil {
			out.Delivery = "Sent to the session; it starts right away (if it asks you to allow the message, allow it there)."
		}
	}
	return out, nil
}

func codereviewHead(root string) (string, error) {
	out, err := gitx.Git(root, "rev-parse", "HEAD")
	return strings.TrimSpace(string(out)), err
}

// RepoReviewInstructions is the user's own agent review instructions for
// root's repo, with the template's fields.
type RepoReviewInstructions struct {
	prreview.RepoInstructions
	Fields []prreview.RepoField `json:"fields"`
}

func withFields(ri *prreview.RepoInstructions, err error) (*RepoReviewInstructions, error) {
	if err != nil {
		return nil, err
	}
	return &RepoReviewInstructions{RepoInstructions: *ri, Fields: prreview.RepoFields}, nil
}

// RepoInstructions reads the user's agent review instructions for root's
// repo (shared by its project and imported pull requests).
func (s *PRService) RepoInstructions(root string) (*RepoReviewInstructions, error) {
	return withFields(prreview.LoadRepoInstructions(root))
}

// BuildRepoInstructions fills the instructions template with the form's
// answers and saves the result for root's repo.
func (s *PRService) BuildRepoInstructions(root string, answers map[string]string) (*RepoReviewInstructions, error) {
	return withFields(prreview.SaveRepoAnswers(root, answers))
}

// SaveRepoInstructions saves instructions edited by hand.
func (s *PRService) SaveRepoInstructions(root, text string) (*RepoReviewInstructions, error) {
	return withFields(prreview.SaveRepoText(root, text))
}

// RemoveRepoInstructions deletes the user's instructions for root's repo.
func (s *PRService) RemoveRepoInstructions(root string) error {
	return prreview.RemoveRepoInstructions(root)
}

// GuideInfo is which review guide agents get.
type GuideInfo struct {
	Custom bool   `json:"custom"`
	Path   string `json:"path"`
}

// ReviewGuide says whether agents get the bundled review guide or the
// user's own copy.
func (s *PRService) ReviewGuide() GuideInfo {
	_, src := prreview.Guide()
	return GuideInfo{Custom: src != "bundled", Path: prreview.GuideOverride()}
}

// CustomizeGuide makes the user's own copy of the review guide, from the
// bundled one, if there is none yet, and opens it in the editor.
func (s *PRService) CustomizeGuide() error {
	p := prreview.GuideOverride()
	if _, err := os.Stat(p); err != nil {
		text, _ := prreview.Guide()
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			return err
		}
	}
	if code, err := exec.LookPath("code"); err == nil {
		return exec.Command(code, p).Start()
	}
	return exec.Command("open", "-t", p).Run()
}

// ResetGuide deletes the user's own copy, so agents get the bundled guide again.
func (s *PRService) ResetGuide() error {
	err := os.Remove(prreview.GuideOverride())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// AgentReviewSummary is the verdict as Markdown, for pasting into a pull
// request comment. Dogumentor never posts it.
func (s *PRService) AgentReviewSummary(id string) (string, error) {
	j, err := prreview.LoadJob(id)
	if err != nil {
		return "", err
	}
	return prreview.Summary(j)
}

// ReviewStanding says where the branch checked out in root stands with its
// agent review, compared with base.
func (s *PRService) ReviewStanding(root, base string) (*prreview.Standing, error) {
	root, err := codereview.Root(root)
	if err != nil {
		return nil, err
	}
	branch := codereview.Branch(root)
	if j := prreview.Working(root, branch, time.Now()); j != nil {
		return &prreview.Standing{State: prreview.StandingWorking, Review: j, Changed: []string{}}, nil
	}
	j := prreview.Latest(root, branch)
	if j == nil {
		return prreview.StandingOf(nil, nil), nil
	}
	mb, err := codereview.MergeBase(root, base)
	if err != nil {
		return nil, err
	}
	files, err := codereview.Changes(root, mb)
	if err != nil {
		return nil, err
	}
	toReview, _ := prreview.Split(files)
	return prreview.StandingOf(j, toReview), nil
}

// AskToFix sends a finding to an agent to fix, the way review comments are
// sent. label is how the app shows the target.
func (s *PRService) AskToFix(id, findingID, note, target, label string) (*SubmitResult, error) {
	j, err := prreview.LoadJob(id)
	if err != nil {
		return nil, err
	}
	r, err := prreview.FixRequest(j, findingID, note)
	if err != nil {
		return nil, err
	}
	if err := review.Save(s.reviews.dir, r); err != nil {
		return nil, err
	}
	res, err := s.reviews.Submit(r.ID, review.Changes, "", target)
	if err != nil {
		return nil, err
	}
	return res, prreview.MarkAsked(id, findingID, label)
}

// TickCheck marks one of a review's checks for a person as done or not.
func (s *PRService) TickCheck(id, text string, done bool) error {
	return prreview.TickCheck(id, text, done)
}

// AgentReviews lists a repo's agent reviews, newest first.
func (s *PRService) AgentReviews(root string) []*prreview.Job {
	out := prreview.Jobs(root)
	if out == nil {
		out = []*prreview.Job{}
	}
	return out
}

// AgentReview returns one agent review.
func (s *PRService) AgentReview(id string) (*prreview.Job, error) { return prreview.LoadJob(id) }

// AgentReviewText is the request message again, for copying.
func (s *PRService) AgentReviewText(id string) (string, error) {
	j, err := prreview.LoadJob(id)
	if err != nil {
		return "", err
	}
	return prreview.RequestText(j), nil
}

// CancelAgentReview stops an agent review from taking more steps.
func (s *PRService) CancelAgentReview(id string) error {
	_, err := prreview.UpdateJob(id, func(j *prreview.Job) error {
		if j.Status == prreview.Done {
			return errors.New("that review is already finished")
		}
		j.Status, j.Finished = prreview.Cancelled, time.Now()
		return nil
	})
	return err
}

// DeleteAgentReview removes an agent review.
func (s *PRService) DeleteAgentReview(id string) error { return prreview.DeleteJob(id) }

// ApplySuggestion writes a finding's suggested change into the worktree.
func (s *PRService) ApplySuggestion(id, findingID string) (*prreview.Applied, error) {
	return prreview.Apply(id, findingID)
}

// UndoSuggestion puts the file back as it was before the suggestion.
func (s *PRService) UndoSuggestion(id, findingID string) error { return prreview.Undo(id, findingID) }

// ResolveFinding marks a finding as dealt with ("resolved" or
// "not_needed"), with an optional comment.
func (s *PRService) ResolveFinding(id, findingID, kind, comment string) error {
	return prreview.Resolve(id, findingID, kind, comment)
}

// ReopenFinding undoes ResolveFinding.
func (s *PRService) ReopenFinding(id, findingID string) error { return prreview.Reopen(id, findingID) }

// ProposeRule shows how a resolved finding's comment would be added to the
// repo's review instructions, without saving anything.
func (s *PRService) ProposeRule(id, findingID, about, scope, rule string) (*prreview.RuleProposal, error) {
	return prreview.ProposeRule(id, findingID, about, scope, rule)
}

// AddRule saves the rule in the repo's review instructions.
func (s *PRService) AddRule(id, findingID, rule string) error {
	_, err := prreview.AddRule(id, findingID, rule)
	return err
}

func (s *PRService) notifierReady() *notifications.NotificationService {
	s.notifyOnce.Do(func() {
		n := notifications.New()
		if err := n.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
			log.Printf("dgm: desktop notifications are off: %v", err)
			return
		}
		n.OnNotificationResponse(func(res notifications.NotificationResult) {
			if res.Error != nil {
				return
			}
			key, _ := res.Response.UserInfo["key"].(string)
			s.reviews.focus()
			if app := application.Get(); app != nil {
				app.Event.Emit(EventPROpen, key)
			}
		})
		s.notifier = n
	})
	return s.notifier
}

func (s *PRService) askToNotify() {
	n := s.notifierReady()
	if n == nil {
		return
	}
	if ok, _ := n.CheckNotificationAuthorization(); !ok {
		if _, err := n.RequestNotificationAuthorization(); err != nil {
			log.Printf("dgm: notification permission: %v", err)
		}
	}
}

func (s *PRService) notify(fresh []prreview.Request) {
	n := s.notifierReady()
	if n == nil {
		return
	}
	if ok, _ := n.CheckNotificationAuthorization(); !ok {
		return
	}
	opt := notifications.NotificationOptions{ID: "dgm-pr-" + time.Now().Format("150405.000"), ThreadID: "review-requests"}
	if len(fresh) == 1 {
		r := fresh[0]
		opt.Title = fmt.Sprintf("Review requested: %s#%d", r.Repo, r.Number)
		opt.Subtitle = r.Title
		opt.Body = fmt.Sprintf("by %s, into %s", r.Author, r.Base)
		opt.Data = map[string]any{"key": r.Key()}
	} else {
		opt.Title = fmt.Sprintf("%d pull requests are waiting for your review", len(fresh))
		var names []string
		for _, r := range fresh[:min(3, len(fresh))] {
			names = append(names, fmt.Sprintf("%s#%d", r.Repo, r.Number))
		}
		opt.Body = strings.Join(names, ", ")
		opt.Data = map[string]any{"key": ""}
	}
	if err := n.SendNotification(opt); err != nil {
		log.Printf("dgm: notification: %v", err)
	}
}

// TestNotification sends a sample notification, so the user can see that
// notifications reach them.
func (s *PRService) TestNotification() error {
	n := s.notifierReady()
	if n == nil {
		return errors.New("desktop notifications aren't available in this build of the app")
	}
	ok, _ := n.CheckNotificationAuthorization()
	if !ok {
		if ok, _ = n.RequestNotificationAuthorization(); !ok {
			return errors.New("notifications are turned off for Dogumentor in System Settings → Notifications")
		}
	}
	return n.SendNotification(notifications.NotificationOptions{
		ID: "dgm-pr-test", Title: "Review requests are on", Body: "This is how Dogumentor tells you about a new review request.",
		Data: map[string]any{"key": ""},
	})
}
