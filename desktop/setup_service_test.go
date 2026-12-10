package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/connect"
)

func TestHelpRendersEveryGuide(t *testing.T) {
	s := &SetupService{dir: t.TempDir(), plans: newPlans[*connect.Plan]()}
	topics := s.HelpTopics()
	if len(topics) == 0 {
		t.Fatal("no help topics")
	}
	for _, topic := range topics {
		page, err := s.Help(topic.Name)
		if err != nil {
			t.Fatalf("%s: %v", topic.Name, err)
		}
		if !strings.Contains(page.HTML, "<h1") || page.Title == "" {
			t.Errorf("%s rendered oddly: title %q", topic.Name, page.Title)
		}
	}
	if _, err := s.Help("../README"); err == nil {
		t.Error("Help should refuse paths")
	}
}

func TestChecksRunWithoutTheCLIStartup(t *testing.T) {
	s := &SetupService{dir: t.TempDir(), plans: newPlans[*connect.Plan]()}
	checks := s.Checks()
	names := map[string]bool{}
	for _, c := range checks {
		names[c.Name] = true
	}
	for _, want := range []string{"config", "docs", "skill"} {
		if !names[want] {
			t.Errorf("check %q missing from %+v", want, checks)
		}
	}
}

func TestPlainDropsTerminalEscapes(t *testing.T) {
	in := "\x1b[1mdiff --git a/x b/x\x1b[m\n\x1b[32m+\x1b[m\x1b[32m{\x1b[m\n\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\"
	if got := plain(in); got != "diff --git a/x b/x\n+{\nlink" {
		t.Fatalf("plain = %q", got)
	}
}

func TestPathLineIsAddedOnce(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/zsh")
	s := &SetupService{dir: t.TempDir(), plans: newPlans[*connect.Plan]()}
	if err := os.WriteFile(filepath.Join(home, ".zprofile"), []byte("export A=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if p, err := s.PlanPath(); err != nil || !strings.Contains(p.Diff, pathLine) {
		t.Fatalf("plan: %+v %v", p, err)
	}
	for i := 0; i < 2; i++ {
		if _, err := s.AddPath(); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(home, ".zprofile"))
	if strings.Count(string(b), pathLine) != 1 || !strings.HasPrefix(string(b), "export A=1\n") {
		t.Fatalf(".zprofile:\n%s", b)
	}
	if p, _ := s.PlanPath(); p.Diff != "" {
		t.Fatal("nothing to add the second time")
	}
}
