package settings

import (
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
)

func TestUpdateSavesAndDedupes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s, err := Load()
	if err != nil || len(s.Repos) != 0 {
		t.Fatalf("fresh settings: %+v %v", s, err)
	}
	if _, err := Update(func(s *Settings) {
		s.Repos = append(s.Repos, "/b", "/a", "/b")
		s.BaseRules["/a"] = []codereview.Rule{{Pattern: "*x*", Base: "staging"}}
	}); err != nil {
		t.Fatal(err)
	}
	s, err = Load()
	if err != nil || len(s.Repos) != 2 || s.Repos[0] != "/a" || s.BaseRules["/a"][0].Base != "staging" {
		t.Fatalf("reloaded: %+v %v", s, err)
	}
}
