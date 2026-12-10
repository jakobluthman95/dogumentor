package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var agentNamesAllowed = map[string]string{
	"internal/agents/agents.go":         "the list of agents",
	"internal/review/hooks.go":          "hook adapters per agent",
	"internal/connect/hooks.go":         "hook files per agent",
	"internal/mcpserve/install.go":      "MCP config per agent",
	"internal/mcpserve/plan.go":         "MCP config per agent",
	"internal/review/cli.go":            "hooks set up before agents were named",
	"internal/review/review.go":         "reviews saved by older versions",
	"internal/review/sessions.go":       "sessions saved by older versions",
	"internal/setup/doctor.go":          "mdv's old skill location",
	"contrib/hooks/dogumentor-guard.sh": "answers in each agent's format",
	"docs/guide/agents.md":              "what each agent gets",
	"README.md":                         "the list of supported agents",
}

func TestNoAgentIsTheDefault(t *testing.T) {
	name := regexp.MustCompile(`(?i)claude`)
	skipDirs := map[string]bool{".git": true, "node_modules": true, "bindings": true, "dist": true, "bin": true}
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(p)
		if !map[string]bool{".go": true, ".ts": true, ".tsx": true, ".md": true, ".sh": true, ".yml": true, ".yaml": true}[ext] {
			return nil
		}
		slash := filepath.ToSlash(p)
		if strings.HasSuffix(p, "_test.go") || strings.Contains(slash, "/tests/") {
			return nil
		}
		if _, ok := agentNamesAllowed[slash]; ok {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			if name.MatchString(line) {
				t.Errorf("%s:%d names one agent; use the agent list (internal/agents) or neutral wording:\n  %s", slash, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
