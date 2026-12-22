package prreview

import (
	"errors"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/review"
)

// FixRequest is the message that asks an agent to fix a finding.
func FixRequest(j *Job, findingID, note string) (*review.Review, error) {
	f, err := verdictFinding(j, findingID)
	if err != nil {
		return nil, err
	}
	if f.Resolution != nil {
		return nil, errors.New("that finding is already resolved")
	}
	body := "**" + f.Title + "** (" + f.Severity + ")\n\n" + strings.TrimSpace(f.Problem) +
		"\n\n- Why it matters: " + oneLine(f.Why) + "\n- When it goes wrong: " + oneLine(f.When)
	if f.Fix != "" {
		body += "\n- Suggested fix: " + oneLine(f.Fix)
	}
	lines := strings.Split(f.Code, "\n")
	from, to := f.StartLine-f.CodeStart, f.EndLine-f.CodeStart+1
	code := ""
	if from >= 0 && from < to && to <= len(lines) {
		code = strings.Join(lines[from:to], "\n")
	}
	return &review.Review{
		ID: review.NewID(), Kind: review.Finding, Origin: review.FromApp, Title: f.Title,
		Repo: j.Root, Base: j.Base, Note: strings.TrimSpace(note), Created: time.Now(),
		Comments: []review.Comment{{ID: review.NewID(), File: f.File, Side: "new", StartLine: f.StartLine, EndLine: f.EndLine, Code: code, Body: body}},
	}, nil
}

// MarkAsked records that the user asked an agent to fix a finding.
func MarkAsked(id, findingID, to string) error {
	_, err := UpdateJob(id, func(j *Job) error {
		f, err := verdictFinding(j, findingID)
		if err == nil {
			f.Asked = &Asked{At: time.Now(), To: to}
		}
		return err
	})
	return err
}
