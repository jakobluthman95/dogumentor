package share

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyShareRefusesStalePlans(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "a.md")
	if err := os.WriteFile(doc, []byte("# A\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanShare(dir, "a.md")
	if err != nil || plan.Kind != ShareCreate {
		t.Fatalf("plan = %+v, %v", plan, err)
	}

	if err := os.WriteFile(doc, []byte("# A\n\nedited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyShare(dir, plan); err == nil || !strings.Contains(err.Error(), "changed since the share was reviewed") {
		t.Errorf("applied a plan for an edited doc: %v", err)
	}

	plan, _ = PlanShare(dir, "a.md")
	if err := (shareState{"a.md": {GistID: "g1", URL: "https://gist.github.com/x/g1"}}).save(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyShare(dir, plan); err == nil || !strings.Contains(err.Error(), "in the meantime") {
		t.Errorf("created a second gist: %v", err)
	}
	if _, err := Unshare(dir, "a.md", "other"); err == nil || !strings.Contains(err.Error(), "changed since it was reviewed") {
		t.Errorf("deleted a gist that was not confirmed: %v", err)
	}
}
