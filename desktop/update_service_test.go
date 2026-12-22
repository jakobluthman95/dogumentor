package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestChecksumFor(t *testing.T) {
	txt := "aaa  dogumentor_0.7.1_darwin_arm64.tar.gz\nABC123  Dogumentor-macos.zip\n"
	if got := checksumFor(strings.NewReader(txt), appZip); got != "abc123" {
		t.Fatalf("got %q", got)
	}
	if got := checksumFor(strings.NewReader("aaa  other.zip\n"), appZip); got != "" {
		t.Fatalf("got %q, want none", got)
	}
}

func TestAppBundleOf(t *testing.T) {
	got, err := appBundleOf("/Users/x/Applications/Dogumentor.app/Contents/MacOS/Dogumentor")
	if err != nil || got != "/Users/x/Applications/Dogumentor.app" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := appBundleOf("/Users/x/dev/dogumentor/desktop/bin/desktop"); err == nil {
		t.Fatal("a bare binary should not count as an app")
	}
}

func TestCheckFindsNewerRelease(t *testing.T) {
	var srv *httptest.Server
	hits := 0
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			hits++
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			fmt.Fprintf(w, `{"tag_name":"v0.7.1","html_url":"https://example/rel","assets":[
				{"name":"Dogumentor-macos.zip","browser_download_url":"%[1]s/zip"},
				{"name":"checksums.txt","browser_download_url":"%[1]s/sums"}]}`, srv.URL)
		case "/sums":
			fmt.Fprint(w, "deadbeef  Dogumentor-macos.zip\n")
		}
	}))
	defer srv.Close()

	s := &UpdateService{api: srv.URL + "/latest", client: srv.Client()}
	s.state.Current = "0.7.0-12-gabc-dirty"
	st, err := s.Check()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Available || st.Latest != "0.7.1" || s.sum != "deadbeef" || st.NotesURL != "https://example/rel" {
		t.Fatalf("unexpected state %+v (sum %q)", st, s.sum)
	}

	s.state.Current = "0.7.1"
	st, err = s.Check()
	if err != nil {
		t.Fatal(err)
	}
	if st.Available || hits != 2 {
		t.Fatalf("same version should not be offered; state %+v, hits %d", st, hits)
	}
}

func TestReplaceApp(t *testing.T) {
	root := t.TempDir()
	mk := func(dir, marker string) {
		bin := filepath.Join(dir, "Dogumentor.app", "Contents", "Resources", "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bin, "dgm"), []byte(marker), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	installed := filepath.Join(root, "Applications")
	mk(installed, "old")
	build := filepath.Join(root, "build")
	mk(build, "new")
	zip := filepath.Join(root, appZip)
	if out, err := exec.Command("ditto", "-c", "-k", "--keepParent", filepath.Join(build, "Dogumentor.app"), zip).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	b, _ := os.ReadFile(zip)
	sum := sha256.Sum256(b)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(b) }))
	defer srv.Close()
	s := &UpdateService{client: srv.Client()}
	app := filepath.Join(installed, "Dogumentor.app")
	dgm := filepath.Join(app, "Contents", "Resources", "bin", "dgm")

	if _, err := s.replaceApp(app, srv.URL, strings.Repeat("0", 64)); err == nil {
		t.Fatal("a wrong checksum should be refused")
	}
	if got, _ := os.ReadFile(dgm); string(got) != "old" {
		t.Fatalf("app changed after a refused update: %q", got)
	}

	work, err := s.replaceApp(app, srv.URL, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	if s.state.Step != "install" {
		t.Fatalf("last step %q, want install", s.state.Step)
	}
	if got, _ := os.ReadFile(dgm); string(got) != "new" {
		t.Fatalf("app not replaced: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(work, "old.app", "Contents", "Resources", "bin", "dgm")); string(got) != "old" {
		t.Fatalf("old app not kept aside: %q", got)
	}
}

func TestProgressWriter(t *testing.T) {
	var got []float64
	w := &progressWriter{total: 10, report: func(p float64) { got = append(got, p) }}
	w.Write(make([]byte, 4))
	w.Write(make([]byte, 6))
	if len(got) != 2 || got[0] != 0.4 || got[1] != 1 {
		t.Fatalf("got %v", got)
	}
	none := &progressWriter{report: func(float64) { t.Fatal("no size, no progress") }}
	none.Write(make([]byte, 3))
}

func TestCheckWhileReleaseIsUploading(t *testing.T) {
	sums := "aaa  dogumentor_0.7.1_darwin_arm64.tar.gz\n"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			fmt.Fprintf(w, `{"tag_name":"v0.7.1","assets":[
				{"name":"Dogumentor-macos.zip","browser_download_url":"%[1]s/zip"},
				{"name":"checksums.txt","browser_download_url":"%[1]s/sums"}]}`, srv.URL)
		case "/sums":
			fmt.Fprint(w, sums)
		}
	}))
	defer srv.Close()

	s := &UpdateService{api: srv.URL + "/latest", client: srv.Client()}
	s.state.Current = "0.7.0"
	st, _ := s.Check()
	if st.CanInstall || !strings.Contains(st.Blocked, "still being published") || s.nextCheck() != checkSoon {
		t.Fatalf("half-uploaded release: %+v, next %v", st, s.nextCheck())
	}

	sums += "beef  Dogumentor-macos.zip\n"
	st, _ = s.Check()
	if s.sum != "beef" || strings.Contains(st.Blocked, "still being published") || s.nextCheck() != checkEvery {
		t.Fatalf("checksum not picked up after a 304: %+v (sum %q)", st, s.sum)
	}
}
