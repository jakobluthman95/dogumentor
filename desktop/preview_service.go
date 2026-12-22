package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/a11y"
	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/preview"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// PreviewInfo is how a changed file's preview stands.
type PreviewInfo struct {
	// Offered: the file is a UI file, or a preview exists for it.
	Offered bool `json:"offered"`
	// Status is none, ready, stale (written for an older version of the
	// file) or skipped (the agent found nothing worth previewing).
	Status  string   `json:"status"`
	Skipped string   `json:"skipped,omitempty"`
	Targets []string `json:"targets,omitempty"`
	Agent   string   `json:"agent,omitempty"`
}

func currentContent(root string, f codereview.FileChange) string {
	if f.Status == "deleted" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(root, f.Path))
	if err != nil {
		return ""
	}
	return string(b)
}

func isHTML(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".html" || ext == ".htm"
}

// PreviewInfo reports whether a file can be previewed: plain HTML, or a
// component of a Vite or Nuxt app.
func (s *CodeReviewService) PreviewInfo(root string, f codereview.FileChange) PreviewInfo {
	info := PreviewInfo{Offered: preview.Renderable(f.Path), Status: "none"}
	if !info.Offered || f.Status == "deleted" && !isHTML(f.Path) {
		return info
	}
	if isHTML(f.Path) {
		info.Status = "ready"
		return info
	}
	if _, err := preview.DetectApp(root, f.Path); err != nil {
		info.Status, info.Skipped = "skipped", err.Error()
		return info
	}
	info.Status = "ready"
	return info
}

func (s *CodeReviewService) hostSet() *preview.Hosts {
	s.hostsOnce.Do(func() { s.hosts = preview.NewHosts() })
	return s.hosts
}

// ServiceShutdown stops the preview servers as the app quits.
func (s *CodeReviewService) ServiceShutdown() error {
	if s.hosts != nil {
		s.hosts.StopAll()
	}
	return nil
}

// ClosePreviews stops the preview servers of root's apps. The app calls it
// once no preview or accessibility check in root uses them.
func (s *CodeReviewService) ClosePreviews(root string) {
	if s.hosts != nil {
		s.hosts.StopRepo(root)
	}
}

var overlayExts = map[string]bool{
	".vue": true, ".svelte": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".mts": true, ".cjs": true,
	".css": true, ".scss": true, ".sass": true, ".less": true, ".pcss": true, ".json": true,
}

// oldOverlay is every changed file as it was at the merge base, by its
// absolute path then, so the old version's preview builds from it.
func oldOverlay(root, mergeBase string, changes []codereview.FileChange) map[string]string {
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		real = root
	}
	out := map[string]string{}
	for _, c := range changes {
		if c.Status == "added" || c.Status == "untracked" || c.Binary || !overlayExts[strings.ToLower(filepath.Ext(c.Path))] {
			continue
		}
		old, _, err := codereview.Versions(root, mergeBase, c)
		if err != nil {
			continue
		}
		from := c.Path
		if c.OldPath != "" {
			from = c.OldPath
		}
		out[filepath.Join(real, filepath.FromSlash(from))] = old
	}
	return out
}

// RenderPreview builds the old and new version of a changed file with its
// app's own build tools and returns the pages to show. Plain HTML files are
// shown as they are.
func (s *CodeReviewService) RenderPreview(root, mergeBase string, f codereview.FileChange, withContext bool) (*preview.Rendered, error) {
	old, now, err := codereview.Versions(root, mergeBase, f)
	if err != nil {
		return nil, err
	}
	if isHTML(f.Path) {
		return preview.Render(context.Background(), root, preview.HTMLDocument(f.Path, old, now), old, now, withContext)
	}
	app, err := preview.DetectApp(root, f.Path)
	if err != nil {
		return nil, err
	}
	changes, err := codereview.Changes(root, mergeBase)
	if err != nil {
		return nil, err
	}
	appName, _ := filepath.Rel(root, app.Dir)
	base := preview.HostSpec{Repo: root, App: app, Setup: preview.SetupFile(root, app), AppName: filepath.ToSlash(appName)}
	if app.Kind == "vite" {
		base.GlobalCSS = preview.FindGlobalCSS(app.Dir)
	}
	ctx, cancel := context.WithTimeout(context.Background(), preview.StartTimeout+10*time.Second)
	defer cancel()
	type result struct {
		run preview.Running
		err error
	}
	start := func(version string, overlay map[string]string, want bool) chan result {
		ch := make(chan result, 1)
		if !want {
			ch <- result{}
			return ch
		}
		spec := base
		spec.Version, spec.Overlay, spec.OverlayKey = version, overlay, preview.OverlayKey(overlay)
		go func() {
			r, err := s.hostSet().Ensure(ctx, spec)
			ch <- result{r, err}
		}()
		return ch
	}
	newCh := start("new", nil, now != "")
	overlay := oldOverlay(root, mergeBase, changes)
	oldCh := start("old", overlay, old != "")
	newRes, oldRes := <-newCh, <-oldCh
	if newRes.err != nil {
		return nil, newRes.err
	}
	if oldRes.err != nil {
		return nil, oldRes.err
	}

	hash := preview.Hash(old + "\x00" + now)
	setupCode, _ := os.ReadFile(base.Setup)
	oldSetup, newSetup := preview.PageSetupHashes(string(setupCode), overlay)
	page := func(r preview.Running, path, export, setup string) string {
		q := url.Values{"pv-file": {path}, "pv-framework": {app.Framework}, "pv-export": {export}, "pv-h": {hash}, "pv-s": {setup}}
		return fmt.Sprintf("http://127.0.0.1:%d/?%s", r.Port, q.Encode())
	}
	oldPath := f.Path
	if f.OldPath != "" {
		oldPath = f.OldPath
	}
	var exports []preview.Export
	inOld := map[string]bool{}
	if old != "" {
		for _, e := range preview.Exports(oldPath, old, app.Framework) {
			inOld[e.Name] = true
		}
	}
	inNew := map[string]bool{}
	if now != "" {
		exports = preview.Exports(f.Path, now, app.Framework)
		for _, e := range exports {
			inNew[e.Name] = true
		}
	}
	if old != "" {
		for _, e := range preview.Exports(oldPath, old, app.Framework) {
			if !inNew[e.Name] {
				exports = append(exports, e)
			}
		}
	}
	if len(exports) == 0 {
		return nil, fmt.Errorf("%s exports no component to preview", filepath.Base(f.Path))
	}
	var targets []preview.TargetView
	for _, e := range exports {
		t := preview.TargetView{Name: e.Label, Export: e.Name}
		if inOld[e.Name] {
			t.Old = page(oldRes.run, oldPath, e.Name, oldSetup)
		}
		if inNew[e.Name] {
			t.New = page(newRes.run, f.Path, e.Name, newSetup)
		}
		for _, c := range preview.LoadCases(root, preview.CasesKey(f.Path, e.Name)) {
			t.Cases = append(t.Cases, c.Name)
		}
		targets = append(targets, t)
	}
	appRel, _ := filepath.Rel(root, app.Dir)
	tool := map[string]string{"nuxt": "Nuxt", "vite": "Vite"}[app.Kind]
	node := newRes.run.Node
	if node == "" {
		node = oldRes.run.Node
	}
	note := fmt.Sprintf("Built by %s's own %s with Node %s.", filepath.ToSlash(appRel), tool, node)
	routes := newRes.run.Routes
	if len(routes) == 0 {
		routes = oldRes.run.Routes
	}
	return &preview.Rendered{Targets: targets, Flags: []preview.Flag{}, StyleNote: note, Routes: routes, SetupFile: base.Setup}, nil
}

// PreviewCases returns the saved starting states of a file's preview.
func (s *CodeReviewService) PreviewCases(root, path string) []preview.PreviewCase {
	return preview.LoadCases(root, path)
}

// SavePreviewCases stores the starting states of a file's preview.
func (s *CodeReviewService) SavePreviewCases(root, path string, cases []preview.PreviewCase) error {
	return preview.SaveCases(root, path, cases)
}

// PreviewRequest is the message that asks an agent for a preview document.
// The old version is saved to a file, so any agent can read it.
func (s *CodeReviewService) PreviewRequest(root, mergeBase string, f codereview.FileChange) (string, error) {
	oldFile, err := writeOldVersion(root, mergeBase, f)
	if err != nil {
		return "", err
	}
	if err := preview.Request(root, f.Path, time.Now()); err != nil {
		return "", err
	}
	where := "The file is new, so there's only a new version."
	if oldFile != "" {
		where = fmt.Sprintf("The old version (before the change) is at %s; the new version is the file itself.", oldFile)
	}
	return fmt.Sprintf("Dogumentor asks for a component preview of %s in %s. %s First tell the user in one sentence "+
		"that you're making the preview. Then compare the two versions, find the components that changed, and call "+
		"the Dogumentor preview_document tool (repo %q) with a preview document for them, as the dogumentor skill "+
		"describes under \"Component previews\". If nothing visible changed, save the document with skipped and a reason.",
		f.Path, root, where, root), nil
}

// writeOldVersion saves a file's old version where an agent can read it,
// and returns its path ("" for a new file).
func writeOldVersion(root, mergeBase string, f codereview.FileChange) (string, error) {
	old, _, err := codereview.Versions(root, mergeBase, f)
	if err != nil || old == "" {
		return "", err
	}
	dir := filepath.Join(setup.ConfigDir(), "previews", "old")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	oldFile := filepath.Join(dir, preview.Hash(root+"\x00"+f.Path)+filepath.Ext(f.Path))
	return oldFile, os.WriteFile(oldFile, []byte(old), 0o600)
}

// RequestPreview sends the preview request to an agent session or Orca
// terminal. Other targets can't be reached at once; the app offers the
// text for copying instead.
func (s *CodeReviewService) RequestPreview(root, mergeBase string, f codereview.FileChange, target string) (string, error) {
	text, err := s.PreviewRequest(root, mergeBase, f)
	if err != nil {
		return "", err
	}
	if handle, ok := strings.CutPrefix(target, review.TargetOrca); ok {
		if err := review.OrcaSend(context.Background(), handle, text); err != nil {
			return "", fmt.Errorf("orca couldn't deliver it: %w", err)
		}
		return "Asked the agent in Orca for a preview.", nil
	}
	if sid, ok := strings.CutPrefix(target, review.TargetSession); ok {
		in, live := review.InboxFor(sid)
		if !live {
			return "", errors.New("that session isn't running; copy the request and paste it into an agent instead")
		}
		if err := review.InboxDeliver(in, text); err != nil {
			return "", err
		}
		return "Asked the session for a preview. The button changes once it's saved.", nil
	}
	return "", errors.New("pick a running session or an agent in Orca, or copy the request")
}

// CheckA11y checks the changed lines of a UI file on its code: no preview
// or agent needed. Problems the old version had are marked existing.
func (s *CodeReviewService) CheckA11y(path, old, now string) []a11y.Finding {
	out := a11y.Check(path, old, now)
	if out == nil {
		return []a11y.Finding{}
	}
	return out
}

// A11yRules describes the code checks' rules.
func (s *CodeReviewService) A11yRules() []a11y.Rule { return a11y.Rules }

// OpenPreviewSetup opens an app's preview setup file in the editor.
func (s *CodeReviewService) OpenPreviewSetup(file string) error {
	dir := filepath.Join(setup.ConfigDir(), "previews", "setup") + string(filepath.Separator)
	if !strings.HasPrefix(filepath.Clean(file), dir) || !preview.SetupExists(file) {
		return errors.New("that isn't a preview setup file")
	}
	if code, err := exec.LookPath("code"); err == nil {
		return exec.Command(code, file).Start()
	}
	if err := exec.Command("open", "-t", file).Run(); err != nil {
		return fmt.Errorf("could not open an editor: %w", err)
	}
	return nil
}

// SetupRequest is the message that asks an agent to write an app's preview
// setup file, with the error the preview shows, if any.
func (s *CodeReviewService) SetupRequest(root, path, problem string) (string, error) {
	app, err := preview.DetectApp(root, path)
	if err != nil {
		return "", err
	}
	rel, _ := filepath.Rel(root, app.Dir)
	file := preview.SetupFile(root, app)
	var b strings.Builder
	fmt.Fprintf(&b, "Dogumentor previews components of %s on their own, outside the app (the component under review is %s). ", filepath.ToSlash(rel), path)
	fmt.Fprintf(&b, "Edit only this file so they render as they do in the app:\n\n%s\n\n", file)
	if app.Framework == "react" {
		b.WriteString("- `wrap(node)` returns `node` inside the providers the app puts around its root component (see the app's entry file, e.g. src/main.tsx).\n")
	} else {
		b.WriteString("- `install(app)` installs the Vue plugins the app's entry file installs (router, i18n, stores…).\n")
	}
	b.WriteString("- `container` is the classes of the element the component sits in, if the app's pages give it a width or padding.\n")
	b.WriteString("- For a custom theme system, export `setTheme(theme)` to handle \"light\", \"dark\", or `null` to restore the app default.\n")
	b.WriteString("- Import from the app with its own aliases or absolute paths. Don't change any file in the repository.\n")
	b.WriteString("Dogumentor reloads the preview when the file is saved.")
	if problem = strings.TrimSpace(problem); problem != "" {
		fmt.Fprintf(&b, "\n\nThe preview currently fails with:\n\n%s", problem)
	}
	return b.String(), nil
}

// RequestSetupFile sends the setup request to an agent: a session or Orca.
func (s *CodeReviewService) RequestSetupFile(root, path, problem, target string) (string, error) {
	text, err := s.SetupRequest(root, path, problem)
	if err != nil {
		return "", err
	}
	if handle, ok := strings.CutPrefix(target, review.TargetOrca); ok {
		if err := review.OrcaSend(context.Background(), handle, text); err != nil {
			return "", fmt.Errorf("orca couldn't deliver it: %w", err)
		}
		return "Asked the agent in Orca to write the setup file.", nil
	}
	if sid, ok := strings.CutPrefix(target, review.TargetSession); ok {
		in, live := review.InboxFor(sid)
		if !live {
			return "", errors.New("that session isn't running; copy the request and paste it into an agent instead")
		}
		if err := review.InboxDeliver(in, text); err != nil {
			return "", err
		}
		return "Asked the session to write the setup file. The preview reloads when it's saved.", nil
	}
	return "", errors.New("pick a running session or an agent in Orca, or copy the request")
}
