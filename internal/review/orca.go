package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

const orcaAppCLI = "/Applications/Orca.app/Contents/Resources/bin/orca"

// OrcaAgent is an agent running in an Orca terminal, which Dogumentor can message.
type OrcaAgent struct {
	SessionID string `json:"sessionId"`
	Agent     string `json:"agent"`
	Workspace string `json:"workspace"`
	Repo      string `json:"repo"`
	Title     string `json:"title"`
	Handle    string `json:"handle"`
}

// OrcaCLI returns the Orca CLI, or "" when Orca isn't installed.
func OrcaCLI() string {
	if p := os.Getenv("DGM_ORCA_CLI"); p != "" {
		return p
	}
	if _, err := os.Stat(orcaAppCLI); err == nil {
		return orcaAppCLI
	}
	if p, err := exec.LookPath("orca-ide"); err == nil {
		return p
	}
	return ""
}

func orcaJSON(ctx context.Context, args ...string) (json.RawMessage, error) {
	cli := OrcaCLI()
	if cli == "" {
		return nil, errors.New("orca is not installed")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, cli, append(args, "--json")...).Output()
	if err != nil {
		return nil, fmt.Errorf("orca %s: %w", strings.Join(args[:min(2, len(args))], " "), err)
	}
	var env struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(out, &env); err != nil {
		return nil, err
	}
	if !env.OK {
		return nil, fmt.Errorf("orca %s: %s", args[0], env.Error)
	}
	return env.Result, nil
}

// OrcaAgents lists the agents running in Orca terminals. Orca's chat agents
// can't be messaged from outside, so they are left out; they pick reviews
// up through pending_reviews or dgm review inbox.
func OrcaAgents(ctx context.Context) ([]OrcaAgent, error) {
	res, err := orcaJSON(ctx, "agent", "list")
	if err != nil {
		return nil, err
	}
	var list struct {
		Agents []struct {
			OrcaSessionID string `json:"orcaSessionId"`
			Kind          string `json:"kind"`
			Agent         string `json:"agent"`
			Workspace     string `json:"workspace"`
			Repo          string `json:"repo"`
			Title         string `json:"title"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(res, &list); err != nil {
		return nil, err
	}
	var out []OrcaAgent
	for _, a := range list.Agents {
		if a.Kind != "terminal" || a.OrcaSessionID == "" {
			continue
		}
		shown, err := orcaJSON(ctx, "agent", "show", a.OrcaSessionID)
		if err != nil {
			continue
		}
		handle := findTerminalHandle(shown)
		if handle == "" {
			continue
		}
		out = append(out, OrcaAgent{
			SessionID: a.OrcaSessionID,
			Agent:     a.Agent,
			Workspace: a.Workspace,
			Repo:      a.Repo,
			Title:     a.Title,
			Handle:    handle,
		})
	}
	return out, nil
}

// findTerminalHandle finds the terminal handle ("term_…") anywhere in
// Orca's description of an agent.
func findTerminalHandle(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	var walk func(any) string
	walk = func(v any) string {
		switch x := v.(type) {
		case string:
			if strings.HasPrefix(x, "term_") {
				return x
			}
		case map[string]any:
			for _, e := range x {
				if h := walk(e); h != "" {
					return h
				}
			}
		case []any:
			for _, e := range x {
				if h := walk(e); h != "" {
					return h
				}
			}
		}
		return ""
	}
	return walk(v)
}

// OrcaDeliver types a short note about the review into the agent's
// terminal and submits it.
func OrcaDeliver(ctx context.Context, handle string, r *Review) error {
	if !strings.HasPrefix(handle, "term_") {
		return fmt.Errorf("invalid Orca terminal handle %q", handle)
	}
	what := "a plan"
	if r.Kind == Doc {
		what = r.Rel
	}
	if r.Kind == Finding {
		return OrcaSend(ctx, handle, fmt.Sprintf("Please fix a code review finding I sent from Dogumentor. Run `dgm review show %s` "+
			"(or call the Dogumentor pending_reviews tool) to read it.", r.ID))
	}
	text := fmt.Sprintf("I left review comments on %s in Dogumentor. Run `dgm review show %s` (or call the Dogumentor "+
		"pending_reviews tool) to read them, then address each comment.", what, r.ID)
	return OrcaSend(ctx, handle, text)
}

// OrcaSend types text into an Orca terminal agent and submits it.
func OrcaSend(ctx context.Context, handle, text string) error {
	if !strings.HasPrefix(handle, "term_") {
		return fmt.Errorf("invalid Orca terminal handle %q", handle)
	}
	_, err := orcaJSON(ctx, "terminal", "send", "--terminal", handle, "--text", text, "--enter", "--wait-submit", "5")
	return err
}

var orcaCache struct {
	sync.Mutex
	agents  []OrcaAgent
	fetched time.Time
	busy    bool
}

// OrcaAgentsCached returns the last known Orca terminal agents and
// refreshes them in the background when they are older than 20 seconds.
func OrcaAgentsCached() []OrcaAgent {
	if OrcaCLI() == "" {
		return nil
	}
	orcaCache.Lock()
	defer orcaCache.Unlock()
	if !orcaCache.busy && time.Since(orcaCache.fetched) > 20*time.Second {
		orcaCache.busy = true
		go func() {
			agents, err := OrcaAgents(context.Background())
			orcaCache.Lock()
			defer orcaCache.Unlock()
			orcaCache.busy = false
			orcaCache.fetched = time.Now()
			if err == nil {
				orcaCache.agents = agents
			}
		}()
	}
	return slices.Clone(orcaCache.agents)
}
