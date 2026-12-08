package setup

import (
	"bufio"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/term"
)

func runPublishing(t *testing.T, answers string, state term.Access, detail string, current map[string]string) (string, map[string]string) {
	t.Helper()
	old, oldOut := term.Stdin, os.Stdout
	term.Stdin = bufio.NewReader(strings.NewReader(answers))
	r, w, _ := os.Pipe()
	os.Stdout = w
	values := map[string]string{}
	for k, v := range current {
		values[k] = v
	}
	askPublishing(values, current, map[string]bool{}, publishing{
		name:     "Notion",
		question: "Connect Notion, so you can push docs to it later with dgm notion? (optional)",
		key:      "NOTION_API_TOKEN",
		intro:    "Notion: paste an integration token",
		cli:      "ntn",
		check:    func() (term.Access, string) { return state, detail },
	})
	w.Close()
	os.Stdout, term.Stdin = oldOut, old
	out, _ := io.ReadAll(r)
	return string(out), values
}

func TestInitAsksWhetherToPublishFirst(t *testing.T) {
	out, values := runPublishing(t, "n\n", term.NotSetUp, "not set up", map[string]string{})
	if !strings.Contains(out, "Connect Notion, so you can push docs to it later with dgm notion? (optional) [y/N]") {
		t.Fatalf("should ask whether to publish at all:\n%s", out)
	}
	if !strings.Contains(out, "Notion skipped. Run dgm init again any time to set it up.") || strings.Contains(out, "CLI instead") {
		t.Fatalf("answering no should skip without mentioning a fallback:\n%s", out)
	}
	if _, ok := values["NOTION_API_TOKEN"]; ok {
		t.Fatal("no token should be written when skipped")
	}

	out, _ = runPublishing(t, "\n", term.NotSetUp, "not set up", map[string]string{})
	if !strings.Contains(out, "Notion skipped") {
		t.Fatalf("enter should mean no:\n%s", out)
	}
}

func TestInitRecognisesAWorkingCLI(t *testing.T) {
	out, values := runPublishing(t, "n\n", term.AccessOK, "ntn CLI logged in", map[string]string{})
	if !strings.Contains(out, "Notion is already set up: ntn CLI logged in.") || !strings.Contains(out, "Use an API token instead? [y/N]") {
		t.Fatalf("a logged-in CLI should be reported, with a token only as an alternative:\n%s", out)
	}
	if strings.Contains(out, "Connect Notion,") || strings.Contains(out, "skipped") {
		t.Fatalf("should not ask whether to publish when it already works:\n%s", out)
	}
	if _, ok := values["NOTION_API_TOKEN"]; ok {
		t.Fatal("no token should be written")
	}
}
