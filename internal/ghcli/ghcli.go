// Package ghcli runs the GitHub CLI with its own login. Review requests, PR
// import and agent PR reviews work only through gh: tokens in the
// environment (GITHUB_TOKEN, GH_TOKEN) are left out of its environment, so
// a token meant for dgm share never stands in for the user's gh login.
package ghcli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Features lists what needs the GitHub CLI, for setup and settings.
const Features = "review requests, PR import and agent PR reviews"

// State is how the GitHub CLI stands.
type State string

const (
	Missing    State = "missing"
	LoggedOut  State = "logged-out"
	Ready      State = "ready"
	CheckError State = "error"
)

// Status is the GitHub CLI's state, with the account it is logged in as.
type Status struct {
	State   State     `json:"state"`
	Login   string    `json:"login,omitempty"`
	Detail  string    `json:"detail"`
	Checked time.Time `json:"checked"`
}

// ErrUnauthorized means gh is installed but its login no longer works.
var ErrUnauthorized = errors.New("the GitHub CLI isn't logged in (run gh auth login)")

var lookPath = exec.LookPath

func env() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "GITHUB_TOKEN", "GH_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN":
			continue
		}
		out = append(out, kv)
	}
	return append(out, "GH_PROMPT_DISABLED=1", "NO_COLOR=1")
}

// Run runs gh with args and returns its standard output, also when gh
// fails (some commands, such as pr checks, print results and exit non-zero).
func Run(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	if _, err := lookPath("gh"); err != nil {
		return nil, errors.New("the GitHub CLI (gh) isn't installed")
	}
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Env = env()
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if unauthorized(msg) {
			return nil, ErrUnauthorized
		}
		if msg == "" {
			msg = err.Error()
		}
		return out, fmt.Errorf("gh %s: %s", strings.Join(args[:min(2, len(args))], " "), msg)
	}
	return out, nil
}

func unauthorized(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "http 401") || strings.Contains(m, "bad credentials") ||
		strings.Contains(m, "gh auth login") || strings.Contains(m, "not logged into")
}

// Check finds gh and makes one authenticated call to see who it's logged in as.
func Check(ctx context.Context) Status {
	now := time.Now()
	if _, err := lookPath("gh"); err != nil {
		return Status{State: Missing, Checked: now,
			Detail: "not installed: install it (brew install gh), then run gh auth login; needed for " + Features}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := Run(ctx, nil, "api", "user", "--jq", ".login")
	switch {
	case errors.Is(err, ErrUnauthorized):
		return Status{State: LoggedOut, Checked: now, Detail: "installed but not logged in: run gh auth login; needed for " + Features}
	case err != nil:
		return Status{State: CheckError, Checked: now, Detail: err.Error()}
	}
	login := strings.TrimSpace(string(out))
	return Status{State: Ready, Login: login, Checked: now, Detail: "logged in as " + login + "; " + Features + " are on"}
}
