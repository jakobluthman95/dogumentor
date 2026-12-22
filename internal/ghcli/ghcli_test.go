package ghcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeGH(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestCheckStates(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if st := Check(context.Background()); st.State != Missing {
		t.Fatalf("no gh: got %s", st.State)
	}
	fakeGH(t, `echo "To get started with GitHub CLI, please run:  gh auth login" >&2; exit 4`)
	if st := Check(context.Background()); st.State != LoggedOut {
		t.Fatalf("logged out: got %s (%s)", st.State, st.Detail)
	}
	fakeGH(t, `echo octocat`)
	st := Check(context.Background())
	if st.State != Ready || st.Login != "octocat" {
		t.Fatalf("ready: got %+v", st)
	}
}

func TestTokensAreLeftOut(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "secret")
	t.Setenv("GH_TOKEN", "secret")
	fakeGH(t, `/usr/bin/env`)
	out, err := Run(context.Background(), nil, "x")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "secret") {
		t.Fatalf("a token reached gh:\n%s", out)
	}
}
