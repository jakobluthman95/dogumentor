package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/board"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/review"
)

// EventOpen asks the frontend to show a doc or a board an agent opened.
const EventOpen = "app:open"

// handleOpen serves agents' open_in_app requests on the socket.
func (s *ReviewService) handleOpen(w http.ResponseWriter, req *http.Request) {
	var in review.OpenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<16)).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ref, err := s.openRef(in)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	b, _ := json.Marshal(review.OpenRequest{Kind: in.Kind, Ref: ref})
	if app := application.Get(); app != nil {
		app.Event.Emit(EventOpen, string(b))
	}
	s.focus()
	writeJSON(w, struct{}{})
}

func (s *ReviewService) openRef(in review.OpenRequest) (string, error) {
	switch in.Kind {
	case review.OpenBoard:
		if !board.Exists(s.dir, in.Ref) {
			return "", errors.New("no board at " + in.Ref)
		}
		if board.IsDraft(in.Ref) {
			return in.Ref, nil
		}
		rel, err := board.CleanRel(in.Ref)
		return filepath.ToSlash(rel), err
	case review.OpenDoc:
		_, rel, err := docs.ResolveDoc(s.dir, in.Ref)
		if err != nil {
			return "", err
		}
		rel = filepath.ToSlash(rel)
		if !strings.EqualFold(filepath.Ext(rel), ".md") || strings.HasPrefix(rel, ".") || strings.Contains(rel, "/.") {
			return "", errors.New(rel + " isn't a doc the app shows")
		}
		return rel, nil
	default:
		return "", errors.New("unknown kind: doc or board")
	}
}
