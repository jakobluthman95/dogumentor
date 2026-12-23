package preview

import (
	"bufio"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/setup"
)

//go:embed host
var hostFiles embed.FS

// StartTimeout is how long a preview host may take to start.
const StartTimeout = 2 * time.Minute

// HostSpec says which app and version a host serves.
type HostSpec struct {
	Repo    string
	App     App
	Version string // old or new
	// Overlay maps absolute paths to their content in this version, for
	// the old version: every changed file as it was at the merge base.
	Overlay map[string]string
	// OverlayKey changes when the overlay does, so the host restarts.
	OverlayKey string
	Setup      string
	AppName    string
	GlobalCSS  string
}

// Running is a started host.
type Running struct {
	Port    int            `json:"port"`
	Timings map[string]int `json:"timings"`
	Routes  []string       `json:"routes"`
	Node    string         `json:"node"`
}

type proc struct {
	key   string
	repo  string
	ready chan struct{}
	err   error
	run   Running
	stdin io.WriteCloser
	cmd   *exec.Cmd
	log   *tail
}

// Hosts runs the preview hosts of the apps being reviewed.
type Hosts struct {
	mu    sync.Mutex
	procs map[string]*proc
}

// NewHosts makes an empty set of hosts.
func NewHosts() *Hosts { return &Hosts{procs: map[string]*proc{}} }

func slot(spec HostSpec) string { return spec.App.Dir + "\x00" + spec.Version }

func specKey(spec HostSpec) string {
	return slot(spec) + "\x00" + spec.OverlayKey + "\x00" + spec.Setup
}

// Ensure starts the host for spec, or reuses the running one, and waits
// until it serves pages.
func (h *Hosts) Ensure(ctx context.Context, spec HostSpec) (Running, error) {
	h.mu.Lock()
	p := h.procs[slot(spec)]
	if p != nil && p.key != specKey(spec) {
		h.stopLocked(p)
		p = nil
	}
	if p == nil {
		p = &proc{key: specKey(spec), repo: spec.Repo, ready: make(chan struct{}), log: &tail{}}
		h.procs[slot(spec)] = p
		go h.start(p, spec)
	}
	h.mu.Unlock()

	select {
	case <-p.ready:
	case <-ctx.Done():
		return Running{}, ctx.Err()
	}
	if p.err != nil {
		h.mu.Lock()
		if h.procs[slot(spec)] == p {
			delete(h.procs, slot(spec))
		}
		h.mu.Unlock()
		return Running{}, p.err
	}
	return p.run, nil
}

// StopAll stops every host, as the app quits.
func (h *Hosts) StopAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, p := range h.procs {
		h.stopLocked(p)
		delete(h.procs, k)
	}
}

func (h *Hosts) stopLocked(p *proc) {
	for k, q := range h.procs {
		if q == p {
			delete(h.procs, k)
		}
	}
	if p.stdin != nil {
		_ = p.stdin.Close()
	}
	if cmd := p.cmd; cmd != nil && cmd.Process != nil {
		go func() {
			done := make(chan struct{})
			go func() { _ = cmd.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				_ = cmd.Process.Kill()
			}
		}()
	}
}

// StopRepo stops the hosts of every app in repo: the app calls it once no
// preview or accessibility check there needs them.
func (h *Hosts) StopRepo(repo string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.procs {
		if p.repo == repo {
			h.stopLocked(p)
		}
	}
}

func (h *Hosts) start(p *proc, spec HostSpec) {
	fail := func(err error) {
		p.err = err
		close(p.ready)
	}
	dir, err := writeHostFiles()
	if err != nil {
		fail(err)
		return
	}
	node, version, err := FindNode(spec.App.Dir, spec.Repo)
	if err != nil {
		fail(err)
		return
	}
	cfg, err := os.CreateTemp(dir, "config-*.json")
	if err != nil {
		fail(err)
		return
	}
	defer os.Remove(cfg.Name())
	err = json.NewEncoder(cfg).Encode(map[string]any{
		"repo": spec.Repo, "app": spec.App.Dir, "kind": spec.App.Kind, "configFile": spec.App.ConfigFile,
		"framework": spec.App.Framework, "version": spec.Version, "overlay": spec.Overlay,
		"setup": spec.Setup, "globalCss": spec.GlobalCSS, "appName": spec.AppName,
	})
	cfg.Close()
	if err != nil {
		fail(err)
		return
	}

	r, w, err := os.Pipe()
	if err != nil {
		fail(err)
		return
	}
	cmd := exec.Command(node, filepath.Join(dir, "host.mjs"), cfg.Name())
	cmd.Dir = spec.App.Dir
	cmd.Env = hostEnv(spec, node)
	cmd.ExtraFiles = []*os.File{w}
	cmd.Stdout = p.log
	cmd.Stderr = p.log
	stdin, err := cmd.StdinPipe()
	if err != nil {
		fail(err)
		return
	}
	if err := cmd.Start(); err != nil {
		w.Close()
		r.Close()
		fail(fmt.Errorf("starting node: %w", err))
		return
	}
	w.Close()
	h.mu.Lock()
	p.cmd, p.stdin = cmd, stdin
	dropped := h.procs[slot(spec)] != p
	h.mu.Unlock()
	if dropped {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		r.Close()
		fail(errors.New("the preview server was stopped while starting"))
		return
	}

	msgs := make(chan map[string]any)
	go func() {
		defer close(msgs)
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
		for sc.Scan() {
			var m map[string]any
			if json.Unmarshal(sc.Bytes(), &m) == nil {
				msgs <- m
			}
		}
		r.Close()
	}()
	drain := func() {
		go func() {
			for range msgs {
			}
		}()
	}
	timeout := time.After(StartTimeout)
	for {
		select {
		case m, ok := <-msgs:
			if !ok {
				fail(fmt.Errorf("the preview server for %s stopped while starting%s", rel(spec.Repo, spec.App.Dir), p.log.lastLines(12)))
				return
			}
			switch m["type"] {
			case "ready":
				port, _ := m["port"].(float64)
				p.run = Running{Port: int(port), Timings: map[string]int{}, Node: version}
				if t, ok := m["timings"].(map[string]any); ok {
					for k, v := range t {
						if f, ok := v.(float64); ok {
							p.run.Timings[k] = int(f)
						}
					}
				}
				if rs, ok := m["routes"].([]any); ok {
					for _, r := range rs {
						if r, ok := r.(string); ok {
							p.run.Routes = append(p.run.Routes, r)
						}
					}
				}
				close(p.ready)
				drain()
				return
			case "error":
				msg, _ := m["message"].(string)
				drain()
				_ = cmd.Process.Kill()
				fail(fmt.Errorf("the preview server for %s couldn't start: %s", rel(spec.Repo, spec.App.Dir), msg))
				return
			}
		case <-timeout:
			drain()
			_ = cmd.Process.Kill()
			fail(fmt.Errorf("the preview server for %s didn't start within %s%s", rel(spec.Repo, spec.App.Dir), StartTimeout, p.log.lastLines(12)))
			return
		}
	}
}

func rel(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil && r != "." {
		return filepath.ToSlash(r)
	}
	return filepath.Base(p)
}

func hostEnv(spec HostSpec, node string) []string {
	env := []string{}
	for _, e := range os.Environ() {
		if strings.HasPrefix(e, "NODE_OPTIONS=") || strings.HasPrefix(e, "NODE_PATH=") || strings.HasPrefix(e, "NODE_ENV=") {
			continue
		}
		if strings.HasPrefix(e, "PATH=") {
			e = "PATH=" + filepath.Dir(node) + string(os.PathListSeparator) + strings.TrimPrefix(e, "PATH=")
		}
		env = append(env, e)
	}
	env = append(env, "NODE_ENV=development")
	if spec.App.Kind == "nuxt" {
		if dir := packageDir(spec.App.Dir, spec.Repo, "nuxt"); dir != "" {
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				env = append(env, "NODE_PATH="+filepath.Dir(real))
			}
		}
	}
	return env
}

// packageDir finds an installed package from dir up to root.
func packageDir(dir, root, name string) string {
	for {
		p := filepath.Join(dir, "node_modules", name)
		if fileExists(filepath.Join(p, "package.json")) {
			return p
		}
		if dir == root || dir == filepath.Dir(dir) {
			return ""
		}
		dir = filepath.Dir(dir)
	}
}

// writeHostFiles puts the embedded host where node can run it, in a
// folder named after its content, so an update never runs old files.
func writeHostFiles() (string, error) {
	sum := sha256.New()
	_ = fs.WalkDir(hostFiles, "host", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := hostFiles.ReadFile(p)
			sum.Write([]byte(p))
			sum.Write(b)
		}
		return nil
	})
	dir := filepath.Join(setup.ConfigDir(), "previews", "host", hex.EncodeToString(sum.Sum(nil))[:12])
	if fileExists(filepath.Join(dir, "host.mjs")) {
		return dir, nil
	}
	err := fs.WalkDir(hostFiles, "host", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out := filepath.Join(dir, strings.TrimPrefix(p, "host"))
		if d.IsDir() {
			return os.MkdirAll(out, 0o700)
		}
		b, err := hostFiles.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(out, b, 0o600)
	})
	return dir, err
}

// FindNode picks the Node the project asks for in .nvmrc or .node-version
// (from nvm, fnm or Volta), or the node on PATH.
func FindNode(dir, root string) (string, string, error) {
	want := ""
	for d := dir; ; d = filepath.Dir(d) {
		for _, n := range []string{".nvmrc", ".node-version"} {
			if b, err := os.ReadFile(filepath.Join(d, n)); err == nil {
				want = strings.TrimPrefix(strings.TrimSpace(string(b)), "v")
				break
			}
		}
		if want != "" || d == root || d == filepath.Dir(d) {
			break
		}
	}
	home, _ := os.UserHomeDir()
	if want != "" && !strings.Contains(want, "/") {
		var candidates []string
		for _, pattern := range []string{
			filepath.Join(home, ".nvm", "versions", "node", "v*", "bin", "node"),
			filepath.Join(home, ".local", "share", "fnm", "node-versions", "v*", "installation", "bin", "node"),
			filepath.Join(home, "Library", "Application Support", "fnm", "node-versions", "v*", "installation", "bin", "node"),
			filepath.Join(home, ".volta", "tools", "image", "node", "*", "bin", "node"),
		} {
			m, _ := filepath.Glob(pattern)
			candidates = append(candidates, m...)
		}
		best, bestV := "", ""
		for _, c := range candidates {
			v := nodeVersionOf(c)
			if matchesVersion(v, want) && newerVersion(v, bestV) {
				best, bestV = c, v
			}
		}
		if best != "" {
			return best, "v" + bestV, nil
		}
	}
	for _, p := range []string{"node", "/opt/homebrew/bin/node", "/usr/local/bin/node"} {
		if path, err := exec.LookPath(p); err == nil {
			v := ""
			if out, err := exec.Command(path, "--version").Output(); err == nil {
				v = strings.TrimSpace(string(out))
			}
			if want != "" && !matchesVersion(strings.TrimPrefix(v, "v"), want) {
				v += fmt.Sprintf(" (the project asks for %s, which isn't installed)", want)
			}
			return path, v, nil
		}
	}
	return "", "", errors.New("Node.js isn't installed; previews run the project's own build tools with it")
}

func nodeVersionOf(bin string) string {
	for _, part := range strings.Split(filepath.ToSlash(bin), "/") {
		if v := strings.TrimPrefix(part, "v"); len(v) > 0 && v[0] >= '0' && v[0] <= '9' && strings.Count(v, ".") == 2 {
			return v
		}
	}
	return ""
}

func matchesVersion(v, want string) bool {
	if v == "" {
		return false
	}
	if want == "node" || strings.HasPrefix(want, "lts") {
		return true
	}
	return v == want || strings.HasPrefix(v, want+".")
}

func newerVersion(a, b string) bool {
	if b == "" {
		return true
	}
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x > y
		}
	}
	return len(pa) > len(pb)
}

// PageSetupHashes are the pv-s values of a preview's old and new page. They
// change when the setup file does, and the old one also when the old
// version's overlay does, so a stored check result goes out of date then.
func PageSetupHashes(setupCode string, overlay map[string]string) (old, now string) {
	return Hash(setupCode + "\x00" + OverlayKey(overlay)), Hash(setupCode)
}

// OverlayKey identifies an overlay by its files and content.
func OverlayKey(overlay map[string]string) string {
	keys := make([]string, 0, len(overlay))
	for k := range overlay {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	sum := sha256.New()
	for _, k := range keys {
		sum.Write([]byte(k + "\x00" + overlay[k] + "\x00"))
	}
	return hex.EncodeToString(sum.Sum(nil))[:16]
}

// tail keeps the last lines a host printed, for error messages.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, b...)
	if len(t.buf) > 32<<10 {
		t.buf = t.buf[len(t.buf)-16<<10:]
	}
	return len(b), nil
}

func (t *tail) lastLines(n int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(t.buf)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return ""
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return ":\n" + strings.Join(lines, "\n")
}
