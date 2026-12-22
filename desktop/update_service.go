package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/term"
	"github.com/jakobluthman95/dogumentor/internal/version"
)

const (
	EventUpdateChanged = "update:changed"
	updateRepoAPI      = "https://api.github.com/repos/jakobluthman95/dogumentor/releases/latest"
	appZip             = "Dogumentor-macos.zip"
	checkEvery         = 10 * time.Minute
	checkSoon          = time.Minute
)

// UpdateState is what the app knows about newer releases.
type UpdateState struct {
	Current    string `json:"current"`
	Latest     string `json:"latest"`
	Available  bool   `json:"available"`
	CanInstall bool   `json:"canInstall"`
	// Blocked says why an available release can't be installed from the app.
	Blocked    string `json:"blocked"`
	NotesURL   string `json:"notesUrl"`
	CheckedAt  string `json:"checkedAt"`
	Checking   bool   `json:"checking"`
	Installing bool   `json:"installing"`
	Error      string `json:"error"`
	// Step is the install step under way: download, verify, install, cli or restart.
	Step       string  `json:"step"`
	Progress   float64 `json:"progress"`
	FailedStep string  `json:"failedStep"`
	ManagesCLI bool    `json:"managesCli"`
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func (r *ghRelease) asset(name string) string {
	for _, a := range r.Assets {
		if a.Name == name {
			return a.URL
		}
	}
	return ""
}

type UpdateService struct {
	api    string
	client *http.Client

	mu      sync.Mutex
	state   UpdateState
	etag    string
	release *ghRelease
	sum     string
}

func newUpdateService() *UpdateService {
	s := &UpdateService{api: updateRepoAPI, client: &http.Client{Timeout: 5 * time.Minute}}
	if b := bundledCLI(); b != "" {
		s.state.Current = strings.TrimPrefix(cliVersion(b), "v")
	}
	return s
}

func (s *UpdateService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if s.state.Current == "" {
		return nil
	}
	go func() {
		t := time.NewTimer(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_, _ = s.Check()
				t.Reset(s.nextCheck())
			}
		}
	}()
	return nil
}

func (s *UpdateService) Status() UpdateState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *UpdateService) Check() (UpdateState, error) {
	s.mu.Lock()
	if s.state.Current == "" {
		s.mu.Unlock()
		return s.Status(), errors.New("this build of the app has no version, so it can't be updated")
	}
	if s.state.Checking || s.state.Installing {
		st := s.state
		s.mu.Unlock()
		return st, nil
	}
	s.state.Checking = true
	etag := s.etag
	s.mu.Unlock()
	s.changed()

	rel, newTag, err := s.fetchRelease(etag)
	var sum string
	if err == nil && rel != nil {
		sum, err = s.fetchChecksum(rel)
	} else if err == nil {
		s.mu.Lock()
		known, haveSum := s.release, s.sum != ""
		s.mu.Unlock()
		if known != nil && !haveSum {
			if sum, err = s.fetchChecksum(known); err == nil {
				rel = known
				newTag = etag
			}
		}
	}

	s.mu.Lock()
	s.state.Checking = false
	s.state.CheckedAt = time.Now().Format(time.RFC3339)
	if err != nil {
		s.state.Error = err.Error()
	} else {
		s.state.Error = ""
		if rel != nil {
			s.release, s.sum, s.etag = rel, sum, newTag
		}
		s.apply()
	}
	st := s.state
	s.mu.Unlock()
	s.changed()
	return st, err
}

func (s *UpdateService) apply() {
	if s.release == nil {
		return
	}
	s.state.Latest = strings.TrimPrefix(s.release.TagName, "v")
	s.state.NotesURL = s.release.HTMLURL
	s.state.Available = version.Compare(s.state.Latest, s.state.Current) > 0
	p, err := dgmCLI()
	s.state.ManagesCLI = err == nil && p == managedCLI()
	_, appErr := currentApp()
	s.state.Blocked = ""
	switch {
	case !s.state.Available:
	case s.sum == "" || s.release.asset(appZip) == "":
		s.state.Blocked = "v" + s.state.Latest + " is still being published (the app or its checksum isn't uploaded yet). Dogumentor checks again in a minute."
	case appErr != nil:
		s.state.Blocked = "This copy of Dogumentor isn't an installed app (" + appErr.Error() + "), so download the release from its page instead."
	}
	s.state.CanInstall = s.state.Available && s.state.Blocked == ""
}

func (s *UpdateService) nextCheck() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Available && !s.state.CanInstall && s.release != nil && (s.sum == "" || s.release.asset(appZip) == "") {
		return checkSoon
	}
	return checkEvery
}

func (s *UpdateService) fetchRelease(etag string) (*ghRelease, string, error) {
	req, err := http.NewRequest(http.MethodGet, s.api, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Dogumentor")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("couldn't reach GitHub: %w", err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNotModified:
		return nil, "", nil
	case http.StatusOK:
	default:
		return nil, "", fmt.Errorf("GitHub answered %s when asked for the latest release", res.Status)
	}
	var rel ghRelease
	if err := json.NewDecoder(res.Body).Decode(&rel); err != nil {
		return nil, "", fmt.Errorf("reading the latest release: %w", err)
	}
	return &rel, res.Header.Get("ETag"), nil
}

func (s *UpdateService) fetchChecksum(rel *ghRelease) (string, error) {
	url := rel.asset("checksums.txt")
	if url == "" || rel.asset(appZip) == "" {
		return "", nil
	}
	res, err := s.get(url)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	return checksumFor(res.Body, appZip), nil
}

func checksumFor(r io.Reader, name string) string {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

func (s *UpdateService) get(url string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Dogumentor")
	res, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", filepath.Base(url), err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("downloading %s: %s", filepath.Base(url), res.Status)
	}
	return res, nil
}

func currentApp() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return appBundleOf(exe)
}

func appBundleOf(exe string) (string, error) {
	app := filepath.Clean(filepath.Join(filepath.Dir(exe), "..", ".."))
	if filepath.Ext(app) != ".app" || filepath.Base(filepath.Dir(exe)) != "MacOS" {
		return "", errors.New("this copy of Dogumentor isn't an installed app, so it can't update itself")
	}
	return app, nil
}

// Install downloads the latest release, swaps it in for this app, updates
// the dgm copy the app manages and restarts the app.
func (s *UpdateService) Install() (string, error) {
	s.mu.Lock()
	if s.state.Installing {
		s.mu.Unlock()
		return "", errors.New("an update is already being installed")
	}
	rel, sum := s.release, s.sum
	if rel == nil || !s.state.Available {
		s.mu.Unlock()
		return "", errors.New("there's no newer release to install; check for updates first")
	}
	if sum == "" {
		s.mu.Unlock()
		return "", fmt.Errorf("release %s has no checksum for the app, so it can't be installed from here; download it from %s", rel.TagName, rel.HTMLURL)
	}
	s.state.Installing = true
	s.state.Error, s.state.FailedStep = "", ""
	p, err := dgmCLI()
	s.state.ManagesCLI = err == nil && p == managedCLI()
	s.mu.Unlock()

	note, err := s.install(rel, sum)
	if err != nil {
		s.mu.Lock()
		s.state.Installing = false
		s.state.FailedStep, s.state.Step = s.state.Step, ""
		s.state.Error = err.Error()
		s.mu.Unlock()
		s.changed()
		return "", err
	}
	s.step("restart")
	go func() {
		time.Sleep(1200 * time.Millisecond)
		if app := application.Get(); app != nil {
			app.Quit()
		}
	}()
	return note, nil
}

func (s *UpdateService) install(rel *ghRelease, sum string) (string, error) {
	app, err := currentApp()
	if err != nil {
		return "", err
	}
	work, err := s.replaceApp(app, rel.asset(appZip), sum)
	if err != nil {
		return "", err
	}

	note := "Updated to " + rel.TagName + "."
	if p, err := dgmCLI(); err == nil {
		if p == managedCLI() {
			s.step("cli")
			if err := copyCLI(filepath.Join(app, "Contents", "Resources", "bin", "dgm"), p); err != nil {
				note += " The dgm command couldn't be updated: " + err.Error()
			} else {
				note += " dgm in " + term.Tildify(p) + " too."
			}
		} else {
			note += " dgm in " + term.Tildify(p) + " wasn't installed by the app, so update it the way you installed it."
		}
	}

	script := fmt.Sprintf(`while kill -0 %d 2>/dev/null; do sleep 0.2; done; open %q; rm -rf %q`, os.Getpid(), app, work)
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return note + " Restart the app to use it.", nil
	}
	return note + " Restarting…", nil
}

// replaceApp downloads and checks the release zip and swaps it in for app.
// It returns the work folder holding the old app, to remove after restart.
func (s *UpdateService) replaceApp(app, zipURL, sum string) (string, error) {
	work, err := os.MkdirTemp(filepath.Dir(app), ".dogumentor-update-")
	if err != nil {
		return "", fmt.Errorf("can't write next to %s: %w", term.Tildify(app), err)
	}
	fail := func(err error) (string, error) {
		os.RemoveAll(work)
		return "", err
	}

	zip := filepath.Join(work, appZip)
	s.step("download")
	if err := s.download(zipURL, zip, sum); err != nil {
		return fail(err)
	}
	unpacked := filepath.Join(work, "new")
	if out, err := exec.Command("ditto", "-x", "-k", zip, unpacked).CombinedOutput(); err != nil {
		return fail(fmt.Errorf("unpacking the app: %v: %s", err, strings.TrimSpace(string(out))))
	}
	fresh := filepath.Join(unpacked, "Dogumentor.app")
	if _, err := os.Stat(filepath.Join(fresh, "Contents", "Resources", "bin", "dgm")); err != nil {
		return fail(errors.New("the downloaded app is incomplete (no dgm inside)"))
	}

	s.step("install")
	old := filepath.Join(work, "old.app")
	if err := os.Rename(app, old); err != nil {
		return fail(fmt.Errorf("moving the current app aside: %w", err))
	}
	if err := os.Rename(fresh, app); err != nil {
		_ = os.Rename(old, app)
		return fail(fmt.Errorf("putting the new app in place: %w", err))
	}
	return work, nil
}

func (s *UpdateService) download(url, dst, want string) error {
	res, err := s.get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	h := sha256.New()
	pw := &progressWriter{total: res.ContentLength, report: s.progress}
	_, err = io.Copy(io.MultiWriter(f, h, pw), res.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("downloading the app: %w", err)
	}
	s.step("verify")
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return errors.New("the downloaded app doesn't match the release's checksum, so it wasn't installed")
	}
	return nil
}

func (s *UpdateService) step(name string) {
	s.mu.Lock()
	s.state.Step, s.state.Progress = name, 0
	s.mu.Unlock()
	s.changed()
}

func (s *UpdateService) progress(p float64) {
	s.mu.Lock()
	s.state.Progress = p
	s.mu.Unlock()
	s.changed()
}

type progressWriter struct {
	total, done int64
	last        time.Time
	report      func(float64)
}

func (w *progressWriter) Write(b []byte) (int, error) {
	w.done += int64(len(b))
	if w.total > 0 && (time.Since(w.last) > 120*time.Millisecond || w.done >= w.total) {
		w.last = time.Now()
		w.report(min(1, float64(w.done)/float64(w.total)))
	}
	return len(b), nil
}

func (s *UpdateService) changed() {
	if app := application.Get(); app != nil {
		app.Event.Emit(EventUpdateChanged, "")
	}
}
