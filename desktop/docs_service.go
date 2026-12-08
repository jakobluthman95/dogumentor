package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/notion"
	"github.com/jakobluthman95/dogumentor/internal/render"
	"github.com/jakobluthman95/dogumentor/internal/share"
)

type DocsService struct{ dir string }

type DocFile struct {
	Rel     string    `json:"rel"`
	ModTime time.Time `json:"modTime"`
}

type Doc struct {
	Rel   string `json:"rel"`
	Title string `json:"title"`
	HTML  string `json:"html"`
	Raw   string `json:"raw"`
}

type Statuses struct {
	Notion map[string]notion.PageStatus `json:"notion"`
	Share  map[string]share.Entry       `json:"share"`
	// Errors are state files that could not be read.
	Errors []string `json:"errors"`
}

func (s *DocsService) Dir() string { return s.dir }

// Files lists the Markdown files in the docs folder.
func (s *DocsService) Files() []DocFile {
	files := docs.MarkdownFiles(s.dir)
	out := make([]DocFile, 0, len(files))
	for _, f := range files {
		out = append(out, DocFile{Rel: filepath.ToSlash(f.Rel), ModTime: f.ModTime})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out
}

func (s *DocsService) path(rel string) (string, string, error) {
	return docs.ResolveDoc(s.dir, filepath.FromSlash(rel))
}

// Read returns a doc as raw Markdown and rendered HTML.
func (s *DocsService) Read(rel string) (Doc, error) {
	path, rel, err := s.path(rel)
	if err != nil {
		return Doc{}, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Doc{}, err
	}
	body := docs.StripFrontmatter(raw)
	html, err := render.ToHTML(body, filepath.ToSlash(rel))
	if err != nil {
		return Doc{}, err
	}
	return Doc{Rel: filepath.ToSlash(rel), Title: docs.Title(rel, body), HTML: string(html), Raw: string(raw)}, nil
}

// RenderMarkdown renders Markdown (an earlier version of rel) the same way
// Read does.
func (s *DocsService) RenderMarkdown(rel, md string) (string, error) {
	html, err := render.ToHTML(docs.StripFrontmatter([]byte(md)), rel)
	return string(html), err
}

func (s *DocsService) HighlightCSS() string { return render.HighlightCSS() }

func (s *DocsService) Statuses() Statuses {
	out := Statuses{Notion: map[string]notion.PageStatus{}, Share: map[string]share.Entry{}}
	if n, err := notion.Statuses(s.dir); err != nil {
		out.Errors = append(out.Errors, err.Error())
	} else {
		for rel, st := range n {
			out.Notion[filepath.ToSlash(rel)] = st
		}
	}
	if sh, err := share.Status(s.dir); err != nil {
		out.Errors = append(out.Errors, err.Error())
	} else {
		for rel, st := range sh {
			out.Share[filepath.ToSlash(rel)] = st
		}
	}
	return out
}

// Reveal shows the doc in Finder.
func (s *DocsService) Reveal(rel string) error {
	path, _, err := s.path(rel)
	if err != nil {
		return err
	}
	return exec.Command("open", "-R", path).Run()
}

// OpenInEditor opens the doc in VS Code when its CLI is installed, otherwise
// in the default editor for text files.
func (s *DocsService) OpenInEditor(rel string) error {
	path, _, err := s.path(rel)
	if err != nil {
		return err
	}
	if code, err := exec.LookPath("code"); err == nil {
		return exec.Command(code, path).Start()
	}
	if err := exec.Command("open", "-t", path).Run(); err != nil {
		return fmt.Errorf("could not open an editor: %w", err)
	}
	return nil
}
