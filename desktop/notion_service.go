package main

import (
	"path/filepath"

	"github.com/jakobluthman95/dogumentor/internal/notion"
)

type pushPlan = *notion.PushPlan

type NotionService struct {
	dir   string
	plans *plans[pushPlan]
}

type PushOptions struct {
	Parent   string   `json:"parent"`
	Private  bool     `json:"private"`
	Database string   `json:"database"`
	Title    string   `json:"title"`
	Props    []string `json:"props"`
}

type PushPlanView struct {
	ID          string   `json:"id"`
	Rel         string   `json:"rel"`
	Kind        string   `json:"kind"`
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Where       string   `json:"where"`
	Old         string   `json:"old"`
	New         string   `json:"new"`
	Notes       []string `json:"notes"`
	PropSummary []string `json:"propSummary"`
	Question    string   `json:"question"`
}

type PushResultView struct {
	URL      string   `json:"url"`
	Warnings []string `json:"warnings"`
	Problems []string `json:"problems"`
	Error    string   `json:"error"`
}

type DiffView struct {
	Old  string `json:"old"`
	New  string `json:"new"`
	Note string `json:"note"`
}

var pushKinds = map[notion.PushKind]string{
	notion.PushUpToDate: "up-to-date",
	notion.PushCreate:   "create",
	notion.PushContent:  "content",
	notion.PushProps:    "props",
}

// PlanPush runs every check for a push and returns what it would change,
// without writing anything.
func (s *NotionService) PlanPush(rel string, opts PushOptions) (PushPlanView, error) {
	p, err := notion.PlanPush(s.dir, filepath.FromSlash(rel), notion.PushOptions(opts))
	if err != nil {
		return PushPlanView{}, err
	}
	v := PushPlanView{
		Rel: filepath.ToSlash(p.Rel), Kind: pushKinds[p.Kind], URL: p.URL, Title: p.Title,
		Where: plain(p.Where), Old: p.Old, New: p.New, Notes: p.Notes,
		PropSummary: p.PropSummary, Question: plain(p.Question()),
	}
	if p.Kind != notion.PushUpToDate {
		v.ID = s.plans.put(p)
	}
	return v, nil
}

// ApplyPush writes a reviewed plan. title replaces the suggested title of a
// new page when set.
func (s *NotionService) ApplyPush(id, title string) (PushResultView, error) {
	p, err := s.plans.take(id)
	if err != nil {
		return PushResultView{}, err
	}
	if title != "" && p.Kind == notion.PushCreate {
		p.Title = title
	}
	res, err := notion.ApplyPush(s.dir, p)
	v := PushResultView{}
	if res != nil {
		v.URL = res.URL
		v.Problems = res.Problems
		for _, w := range res.Warnings {
			v.Warnings = append(v.Warnings, w.Code+": "+w.Message)
		}
	}
	if err != nil {
		if res == nil {
			return v, err
		}
		v.Error = err.Error()
	}
	notifyStatus()
	return v, nil
}

func (s *NotionService) Diff(rel string) (DiffView, error) {
	old, cur, note, err := notion.DiffSides(s.dir, filepath.FromSlash(rel))
	if err != nil {
		return DiffView{}, err
	}
	return DiffView{Old: string(old), New: string(cur), Note: note}, nil
}
