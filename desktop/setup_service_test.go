package main

import (
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/mcpserve"
)

func TestHelpRendersEveryGuide(t *testing.T) {
	s := &SetupService{dir: t.TempDir(), plans: newPlans[*mcpserve.InstallPlan]()}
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
	s := &SetupService{dir: t.TempDir(), plans: newPlans[*mcpserve.InstallPlan]()}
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
