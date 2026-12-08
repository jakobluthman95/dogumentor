package guide

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestEveryGuideIsListedAndLoads(t *testing.T) {
	files, _ := filepath.Glob("../../docs/guide/*.md")
	if len(files) != len(Order) {
		t.Fatalf("%d guide files but %d topics in Order", len(files), len(Order))
	}
	for _, topic := range Topics() {
		if topic.Title == topic.Name || topic.Summary == "" {
			t.Errorf("topic %s has no title or summary: %+v", topic.Name, topic)
		}
	}
	if _, err := Get("../README"); err == nil {
		t.Error("Get should refuse paths")
	}
}

func TestLinksBetweenGuidesResolve(t *testing.T) {
	link := regexp.MustCompile(`\]\(([^)#]+\.md)(#[^)]*)?\)`)
	files, _ := filepath.Glob("../../docs/guide/*.md")
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, m := range link.FindAllStringSubmatch(string(b), -1) {
			target := m[1]
			if strings.HasPrefix(target, "http") {
				continue
			}
			if _, err := Get(target); err != nil {
				t.Errorf("%s links to %s, which isn't a guide", filepath.Base(f), target)
			}
		}
	}
}

func TestLinksAsTopics(t *testing.T) {
	got := linksAsTopics("See [Notion](notion.md#databases) and [docs](https://x.y/a.md).")
	if got != "See Notion (`dgm help notion`) and [docs](https://x.y/a.md)." {
		t.Fatal(got)
	}
}
