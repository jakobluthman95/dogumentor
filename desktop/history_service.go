package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/history"
	"github.com/jakobluthman95/dogumentor/internal/notion"
)

type HistoryService struct{ dir string }

type Version struct {
	ID     string    `json:"id"`
	Time   time.Time `json:"time"`
	Reason string    `json:"reason"`
	Size   int64     `json:"size"`
}

// notionSnapshot is the ID of the last-push snapshot Dogumentor keeps for its Notion
// diffs, listed when the history has no push of its own yet.
const notionSnapshot = "notion-snapshot"

func (s *HistoryService) List(rel string) ([]Version, error) {
	rel = filepath.FromSlash(rel)
	versions, err := history.List(s.dir, rel)
	if err != nil {
		return nil, err
	}
	out := make([]Version, 0, len(versions)+1)
	hasPush := false
	for _, v := range versions {
		hasPush = hasPush || v.Reason == history.NotionPush
		out = append(out, Version{ID: v.ID, Time: v.Time, Reason: string(v.Reason), Size: v.Size})
	}
	if !hasPush {
		if v, ok := s.snapshotVersion(rel); ok {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *HistoryService) snapshotVersion(rel string) (Version, bool) {
	statuses, err := notion.Statuses(s.dir)
	if err != nil {
		return Version{}, false
	}
	st, ok := statuses[rel]
	if !ok {
		return Version{}, false
	}
	info, err := os.Stat(notion.SnapshotPath(s.dir, st.PageID))
	if err != nil {
		return Version{}, false
	}
	t, err := time.Parse(time.RFC3339, st.SyncedAt)
	if err != nil {
		t = info.ModTime()
	}
	return Version{ID: notionSnapshot, Time: t, Reason: string(history.NotionPush), Size: info.Size()}, true
}

// Get returns the content of a version. Notion snapshots hold the doc body
// only (no front matter).
func (s *HistoryService) Get(rel, id string) (string, error) {
	rel = filepath.FromSlash(rel)
	if id == notionSnapshot {
		statuses, err := notion.Statuses(s.dir)
		if err != nil {
			return "", err
		}
		b, err := os.ReadFile(notion.SnapshotPath(s.dir, statuses[rel].PageID))
		return string(b), err
	}
	b, err := history.Get(s.dir, rel, strings.TrimSpace(id))
	return string(b), err
}
