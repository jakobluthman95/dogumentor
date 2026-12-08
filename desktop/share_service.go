package main

import (
	"path/filepath"

	"github.com/jakobluthman95/dogumentor/internal/share"
)

type sharePlan = *share.SharePlan

type ShareService struct {
	dir   string
	plans *plans[sharePlan]
}

type SharePlanView struct {
	ID        string   `json:"id"`
	Rel       string   `json:"rel"`
	Kind      string   `json:"kind"`
	URL       string   `json:"url"`
	NewImages []string `json:"newImages"`
	Question  string   `json:"question"`
}

type ShareResultView struct {
	URL      string   `json:"url"`
	Problems []string `json:"problems"`
	Error    string   `json:"error"`
}

var shareKinds = map[share.ShareKind]string{
	share.ShareUnchanged: "unchanged",
	share.ShareCreate:    "create",
	share.ShareUpdate:    "update",
}

func (s *ShareService) PlanShare(rel string) (SharePlanView, error) {
	p, err := share.PlanShare(s.dir, filepath.FromSlash(rel))
	if err != nil {
		return SharePlanView{}, err
	}
	v := SharePlanView{
		Rel: filepath.ToSlash(p.Rel), Kind: shareKinds[p.Kind], URL: p.URL,
		NewImages: p.NewImages, Question: plain(p.Question()),
	}
	if p.Kind != share.ShareUnchanged {
		v.ID = s.plans.put(p)
	}
	return v, nil
}

func (s *ShareService) ApplyShare(id string) (ShareResultView, error) {
	p, err := s.plans.take(id)
	if err != nil {
		return ShareResultView{}, err
	}
	res, err := share.ApplyShare(s.dir, p)
	v := ShareResultView{}
	if res != nil {
		v.URL, v.Problems = res.URL, res.Problems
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

// Unshare deletes the gist the user confirmed (gistID) and forgets it.
func (s *ShareService) Unshare(rel, gistID string) (bool, error) {
	gone, err := share.Unshare(s.dir, filepath.FromSlash(rel), gistID)
	if err == nil {
		notifyStatus()
	}
	return gone, err
}
